package main

// Thin wrapper around the Android Debug Bridge. The app talks to a phone over
// USB or wireless debugging by spawning the standard adb.exe; nothing is
// bundled, so the user's existing platform-tools installation is reused.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type adbDevice struct {
	Serial  string
	State   string
	Model   string
	Product string
	Device  string
}

func (d adbDevice) label() string {
	if d.Model != "" {
		return strings.ReplaceAll(d.Model, "_", " ")
	}
	if d.Product != "" {
		return d.Product
	}
	return d.Serial
}

var (
	adbOnce sync.Once
	adbPath string
)

// findAdb looks next to the exe first (so the tool stays portable), then in the
// usual Android SDK locations and finally on PATH.
func findAdb() string {
	adbOnce.Do(func() {
		var cands []string
		if env := strings.TrimSpace(os.Getenv("ADB")); env != "" {
			cands = append(cands, env)
		}
		if env := strings.TrimSpace(os.Getenv("ADB_EXE")); env != "" {
			cands = append(cands, env)
		}
		if exe, err := os.Executable(); err == nil {
			dir := filepath.Dir(exe)
			cands = append(cands,
				filepath.Join(dir, "adb.exe"),
				filepath.Join(dir, "adb", "adb.exe"),
				filepath.Join(dir, "platform-tools", "adb.exe"),
				filepath.Join(dir, "tools", "adb.exe"),
			)
		}
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			cands = append(cands, filepath.Join(la, "Android", "Sdk", "platform-tools", "adb.exe"))
		}
		if up := os.Getenv("USERPROFILE"); up != "" {
			cands = append(cands, filepath.Join(up, "AppData", "Local", "Android", "Sdk", "platform-tools", "adb.exe"))
		}
		cands = append(cands,
			`C:\platform-tools\adb.exe`,
			`D:\platform-tools\adb.exe`,
			`E:\platform-tools\adb.exe`,
		)
		for _, c := range cands {
			if c == "" {
				continue
			}
			if st, err := os.Stat(c); err == nil && !st.IsDir() {
				adbPath = c
				return
			}
		}
		if p, err := exec.LookPath("adb"); err == nil {
			adbPath = p
			return
		}
		if p, err := exec.LookPath("adb.exe"); err == nil {
			adbPath = p
		}
	})
	return adbPath
}

func adbCommandContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return context.WithTimeout(context.Background(), timeout)
}

func adbRun(exe string, timeout time.Duration, args ...string) (string, string, error) {
	if exe == "" {
		exe = findAdb()
	}
	if exe == "" {
		return "", "", errors.New("未找到 adb.exe")
	}
	ctx, cancel := adbCommandContext(timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return out.String(), errb.String(), errors.New("adb 命令超时")
	}
	return out.String(), errb.String(), err
}

func adbDevices(exe string) ([]adbDevice, error) {
	out, errs, err := adbRun(exe, 15*time.Second, "devices", "-l")
	if err != nil {
		msg := strings.TrimSpace(errs + " " + out)
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	var list []adbDevice
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "List of devices") || strings.HasPrefix(line, "*") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		d := adbDevice{Serial: fields[0], State: fields[1]}
		for _, f := range fields[2:] {
			switch {
			case strings.HasPrefix(f, "model:"):
				d.Model = strings.TrimPrefix(f, "model:")
			case strings.HasPrefix(f, "product:"):
				d.Product = strings.TrimPrefix(f, "product:")
			case strings.HasPrefix(f, "device:"):
				d.Device = strings.TrimPrefix(f, "device:")
			}
		}
		list = append(list, d)
	}
	return list, nil
}

func adbConnect(exe, addr string) (string, error) {
	out, errs, err := adbRun(exe, 20*time.Second, "connect", addr)
	msg := strings.TrimSpace(out + " " + errs)
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		return msg, errors.New(msg)
	}
	low := strings.ToLower(msg)
	if strings.Contains(low, "failed") || strings.Contains(low, "cannot") || strings.Contains(low, "unable") {
		return msg, errors.New(msg)
	}
	return msg, nil
}

func adbPair(exe, addr, code string) (string, error) {
	out, errs, err := adbRun(exe, 30*time.Second, "pair", addr, code)
	msg := strings.TrimSpace(out + " " + errs)
	if err != nil {
		if msg == "" {
			msg = err.Error()
		}
		return msg, errors.New(msg)
	}
	if !strings.Contains(strings.ToLower(msg), "success") {
		return msg, errors.New(msg)
	}
	return msg, nil
}

func adbShell(exe, serial, command string, timeout time.Duration) (string, error) {
	args := []string{}
	if serial != "" {
		args = append(args, "-s", serial)
	}
	args = append(args, "shell", command)
	out, errs, err := adbRun(exe, timeout, args...)
	if err != nil {
		msg := strings.TrimSpace(errs)
		if msg == "" {
			msg = strings.TrimSpace(out)
		}
		if msg == "" {
			msg = err.Error()
		}
		return out, errors.New(msg)
	}
	return out, nil
}

// adbCat streams a remote file to a local path without loading it in memory.
func adbCat(exe, serial, remote, local string, timeout time.Duration) error {
	if exe == "" {
		exe = findAdb()
	}
	if exe == "" {
		return errors.New("未找到 adb.exe")
	}
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return err
	}
	tmp := local + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	ctx, cancel := adbCommandContext(timeout)
	defer cancel()
	args := []string{}
	if serial != "" {
		args = append(args, "-s", serial)
	}
	args = append(args, "exec-out", "cat", remote)
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.Stdout = f
	var errb bytes.Buffer
	cmd.Stderr = &errb
	err = cmd.Run()
	cerr := f.Close()
	if ctx.Err() == context.DeadlineExceeded {
		_ = os.Remove(tmp)
		return errors.New("读取手机文件超时")
	}
	if err != nil {
		_ = os.Remove(tmp)
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	if cerr != nil {
		_ = os.Remove(tmp)
		return cerr
	}
	if st, err := os.Stat(tmp); err != nil || st.Size() == 0 {
		_ = os.Remove(tmp)
		return errors.New("读取到的文件为空")
	}
	return os.Rename(tmp, local)
}

func adbCatBytes(exe, serial, remote string, timeout time.Duration) ([]byte, error) {
	tmp, err := os.CreateTemp("", "rbphone-*")
	if err != nil {
		return nil, err
	}
	path := tmp.Name()
	tmp.Close()
	defer os.Remove(path)
	if err := adbCat(exe, serial, remote, path, timeout); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// adbCatRunAs reads a file inside /data/data/com.reflectbeat through run-as
// (works when the game is debuggable).
func adbCatRunAs(exe, serial, pkg, remote string, timeout time.Duration) ([]byte, error) {
	rel := remote
	if strings.HasPrefix(rel, "/data/data/"+pkg+"/") {
		rel = strings.TrimPrefix(rel, "/data/data/"+pkg+"/")
	}
	args := []string{}
	if serial != "" {
		args = append(args, "-s", serial)
	}
	args = append(args, "exec-out", "run-as", pkg, "cat", rel)
	out, errs, err := adbRun(exe, timeout, args...)
	if err != nil {
		msg := strings.TrimSpace(errs)
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	if len(out) == 0 {
		return nil, errors.New("run-as 读取为空")
	}
	return []byte(out), nil
}

// adbCatRoot reads a file through su (works on rooted devices).
func adbCatRoot(exe, serial, remote string, timeout time.Duration) ([]byte, error) {
	out, err := adbShell(exe, serial, "su -c "+shellQuote("cat "+shellQuote(remote)), timeout)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("su 读取为空")
	}
	return []byte(out), nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func adbPush(exe, serial, local, remote string) error {
	if exe == "" {
		exe = findAdb()
	}
	if exe == "" {
		return errors.New("未找到 adb.exe")
	}
	args := []string{}
	if serial != "" {
		args = append(args, "-s", serial)
	}
	args = append(args, "push", local, remote)
	out, errs, err := adbRun(exe, 30*time.Second, args...)
	if err != nil {
		msg := strings.TrimSpace(errs)
		if msg == "" {
			msg = strings.TrimSpace(out)
		}
		if msg == "" {
			msg = err.Error()
		}
		return errors.New(msg)
	}
	return nil
}

func adbListFiles(exe, serial, root string, timeout time.Duration) ([]string, error) {
	// Repacked builds keep each imported pack as a directory with a
	// manifest.json; original builds keep a single .rb archive. Accept both.
	cmd := "find " + shellQuote(root) + ` -type f \( -name '*.rb' -o -name 'manifest.json' \) 2>/dev/null | head -n 4000`
	out, err := adbShell(exe, serial, cmd, timeout)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "/") {
			continue
		}
		paths = append(paths, line)
	}
	return paths, nil
}

func adbStatBatch(exe, serial string, paths []string) map[string][2]int64 {
	res := map[string][2]int64{}
	for start := 0; start < len(paths); start += 40 {
		end := start + 40
		if end > len(paths) {
			end = len(paths)
		}
		var b strings.Builder
		b.WriteString("stat -c '%n|%s|%Y'")
		for _, p := range paths[start:end] {
			b.WriteString(" ")
			b.WriteString(shellQuote(p))
		}
		b.WriteString(" 2>/dev/null")
		out, err := adbShell(exe, serial, b.String(), 30*time.Second)
		// stat exits non-zero when some of the paths do not exist. Its stdout
		// still contains valid rows for the ones that do, so parse it instead
		// of discarding the whole batch.
		if err != nil && strings.TrimSpace(out) == "" {
			continue
		}
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
			if line == "" {
				continue
			}
			parts := strings.Split(line, "|")
			if len(parts) < 3 {
				continue
			}
			size, err1 := parseInt64(parts[len(parts)-2])
			mod, err2 := parseInt64(parts[len(parts)-1])
			if err1 != nil || err2 != nil {
				continue
			}
			name := strings.Join(parts[:len(parts)-2], "|")
			res[name] = [2]int64{size, mod}
		}
	}
	return res
}

func parseInt64(s string) (int64, error) {
	var n int64
	_, err := fmt.Sscan(strings.TrimSpace(s), &n)
	return n, err
}
