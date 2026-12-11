package main

// A tune package: a ZIP named after the tune identifier whose entries are enciphered with BFCodec.
// Some newer packages ship their entries in the clear, which is detected by parsing "info" first.

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type pkgRef struct {
	Path   string // .rb file, or the outer .zip the package is nested in
	Inner  string // entry name inside the outer archive, empty for a plain .rb
	Size   int64
	Mod    int64
}

func (r pkgRef) Key() string {
	if r.Inner == "" {
		return r.Path
	}
	return r.Path + "::" + r.Inner
}

func (r pkgRef) Display() string {
	if r.Inner == "" {
		return filepath.Base(r.Path)
	}
	return filepath.Base(r.Path) + " › " + r.Inner
}

type openPkg struct {
	ref    pkgRef
	zr     *zip.Reader
	closer io.Closer
	keyIdx int // -1 when the entries are plaintext
	key    []byte
}

func (o *openPkg) Close() {
	if o.closer != nil {
		_ = o.closer.Close()
		o.closer = nil
	}
}

func (o *openPkg) find(name string) *zip.File {
	for _, f := range o.zr.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}

func (o *openPkg) has(name string) bool { return o.find(name) != nil }

func (o *openPkg) raw(name string) ([]byte, error) {
	f := o.find(name)
	if f == nil {
		return nil, fmt.Errorf("包内没有 %s", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func (o *openPkg) read(name string) ([]byte, error) {
	if o.keyIdx >= 0 {
		if data, ok := decCacheGet(o.ref, name); ok {
			return data, nil
		}
	}
	raw, err := o.raw(name)
	if err != nil {
		return nil, err
	}
	if o.keyIdx < 0 {
		return raw, nil
	}
	plain, err := bfDecipher(o.key, raw)
	if err != nil {
		return nil, err
	}
	decCachePut(o.ref, name, plain)
	return plain, nil
}

func openPackage(ref pkgRef) (*openPkg, error) {
	var zr *zip.Reader
	var closer io.Closer
	if ref.Inner == "" {
		cl, err := zip.OpenReader(ref.Path)
		if err != nil {
			return nil, fmt.Errorf("不是有效的 .rb 包: %w", err)
		}
		zr = &cl.Reader
		closer = cl
	} else {
		stamp, _ := pkgStamp(ref)
		var data []byte
		cached := false
		if stamp != "" {
			if b, ok := innerGet(stamp); ok {
				data, cached = b, true
			}
		}
		if !cached {
			cl, err := zip.OpenReader(ref.Path)
			if err != nil {
				return nil, fmt.Errorf("无法打开压缩包: %w", err)
			}
			f := cl.File
			var target *zip.File
			for _, e := range f {
				if e.Name == ref.Inner {
					target = e
					break
				}
			}
			if target == nil {
				cl.Close()
				return nil, fmt.Errorf("压缩包内没有 %s", ref.Inner)
			}
			rc, err := target.Open()
			if err != nil {
				cl.Close()
				return nil, err
			}
			data, err = io.ReadAll(rc)
			rc.Close()
			cl.Close()
			if err != nil {
				return nil, err
			}
			if stamp != "" && len(data) > 0 {
				innerPut(stamp, data)
			}
		}
		rr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, fmt.Errorf("内嵌包损坏: %w", err)
		}
		zr = rr
	}

	o := &openPkg{ref: ref, zr: zr, closer: closer, keyIdx: -1}
	rawInfo, err := o.raw("info")
	if err != nil {
		o.Close()
		return nil, err
	}
	if _, err := parsePlist(rawInfo); err == nil {
		return o, nil
	}
	for i := 0; i < len(rbKeys); i++ {
		plain, err := bfDecipher(rbKeys[i], rawInfo)
		if err != nil {
			continue
		}
		if _, err := parsePlist(plain); err != nil {
			continue
		}
		o.keyIdx = i
		o.key = rbKeys[i]
		return o, nil
	}
	o.Close()
	return nil, errors.New("无法解密 info（密钥不匹配或未知加密）")
}

func (o *openPkg) info() (*Plist, Info, error) {
	raw, err := o.read("info")
	if err != nil {
		return nil, Info{}, err
	}
	p, err := parsePlist(raw)
	if err != nil {
		return nil, Info{}, err
	}
	return p, infoFromPlist(p), nil
}

type zipAdd struct {
	name string
	data []byte
}

// rebuildZip copies every entry of src into w, substituting the named entries and appending the
// extra ones at the end. Unchanged entries are copied as raw compressed bytes, so nothing is
// recompressed and the archive stays byte comparable where it was not edited.
func rebuildZip(w io.Writer, src *zip.Reader, replace map[string][]byte, remove map[string]bool, appends []zipAdd) error {
	zw := zip.NewWriter(w)
	written := make(map[string]bool)
	for _, f := range src.File {
		name := f.Name
		if remove[name] {
			continue
		}
		if data, ok := replace[name]; ok {
			h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: time.Now()}
			h.SetMode(f.Mode())
			ww, err := zw.CreateHeader(h)
			if err != nil {
				return err
			}
			if _, err := ww.Write(data); err != nil {
				return err
			}
			written[name] = true
			continue
		}
		if err := copyRawEntry(zw, f); err != nil {
			return fmt.Errorf("复制 %s 失败: %w", name, err)
		}
		written[name] = true
	}
	for _, a := range appends {
		if written[a.name] {
			continue
		}
		h := &zip.FileHeader{Name: a.name, Method: zip.Deflate, Modified: time.Now()}
		ww, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		if _, err := ww.Write(a.data); err != nil {
			return err
		}
		written[a.name] = true
	}
	return zw.Close()
}

func copyRawEntry(zw *zip.Writer, f *zip.File) error {
	h := f.FileHeader
	h.Extra = nil
	h.Flags &^= 0x0008 // sizes are known, so no data descriptor
	h.NonUTF8 = false
	ww, err := zw.CreateRaw(&h)
	if err != nil {
		return err
	}
	rc, err := f.OpenRaw()
	if err != nil {
		return err
	}
	_, err = io.Copy(ww, rc)
	return err
}

func backupStamp() string {
	return time.Now().Format("20060102-150405")
}

// savePackageInfo rewrites a package with the edited metadata and stores the previous "info" as an
// in-archive backup (info.bak, plus a timestamped copy under backup/).
func savePackageInfo(ref pkgRef, plain []byte, stamp string) (string, error) {
	o, err := openPackage(ref)
	if err != nil {
		return "", err
	}

	oldRaw, err := o.raw("info")
	if err != nil {
		o.Close()
		return "", err
	}
	keyIdx := o.keyIdx
	newRaw := plain
	if keyIdx >= 0 {
		newRaw = bfEncipher(o.key, plain)
	}

	// Collect the existing history so the oldest copies can be pruned.
	var history []string
	for _, f := range o.zr.File {
		if strings.HasPrefix(f.Name, "backup/") && strings.HasSuffix(f.Name, ".bak") {
			history = append(history, f.Name)
		}
	}
	sort.Strings(history)
	remove := make(map[string]bool)
	for len(history) >= 10 {
		remove[history[0]] = true
		history = history[1:]
	}

	appends := []zipAdd{
		{name: "info.bak", data: oldRaw},
		{name: "backup/info_" + stamp + ".bak", data: oldRaw},
	}
	replace := map[string][]byte{"info": newRaw}
	// An existing info.bak is rewritten rather than duplicated.
	remove["info.bak"] = true
	remove["backup/info_"+stamp+".bak"] = true

	var buf bytes.Buffer
	err = rebuildZip(&buf, o.zr, replace, remove, appends)
	o.Close()
	if err != nil {
		return "", err
	}
	newPkg := buf.Bytes()

	if ref.Inner == "" {
		if err := verifyPackageBytes(newPkg, keyIdx); err != nil {
			return "", err
		}
		tmp := ref.Path + ".tmp"
		if err := os.WriteFile(tmp, newPkg, 0o644); err != nil {
			return "", err
		}
		if err := os.Rename(tmp, ref.Path); err != nil {
			_ = os.Remove(tmp)
			return "", err
		}
		return "info.bak", nil
	}

	// Nested: replace the inner package inside the outer archive.
	outer, err := zip.OpenReader(ref.Path)
	if err != nil {
		return "", err
	}
	tmp := ref.Path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		outer.Close()
		return "", err
	}
	err = rebuildZip(f, &outer.Reader, map[string][]byte{ref.Inner: newPkg}, nil, nil)
	outer.Close()
	cerr := f.Close()
	if err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if cerr != nil {
		_ = os.Remove(tmp)
		return "", cerr
	}
	if err := verifyOuterNested(tmp, ref.Inner, keyIdx); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, ref.Path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return "info.bak", nil
}

func verifyPackageBytes(data []byte, keyIdx int) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return fmt.Errorf("写入校验失败: %w", err)
	}
	for _, f := range zr.File {
		if f.Name != "info" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		if keyIdx >= 0 {
			raw, err = bfDecipher(rbKeys[keyIdx], raw)
			if err != nil {
				return err
			}
		}
		if _, err := parsePlist(raw); err != nil {
			return fmt.Errorf("写入校验失败: %w", err)
		}
		return nil
	}
	return errors.New("写入校验失败: info 丢失")
}

func verifyOuterNested(path, inner string, keyIdx int) error {
	cl, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer cl.Close()
	for _, f := range cl.File {
		if f.Name != inner {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return err
		}
		return verifyPackageBytes(data, keyIdx)
	}
	return errors.New("写入校验失败: 内嵌包丢失")
}

// listRbEntries returns the .rb entries of an outer archive.
func listRbEntries(zipPath string) ([]pkgRef, error) {
	cl, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	var out []pkgRef
	for _, f := range cl.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if !strings.EqualFold(filepath.Ext(f.Name), ".rb") {
			continue
		}
		out = append(out, pkgRef{
			Path:  zipPath,
			Inner: f.Name,
			Size:  int64(f.UncompressedSize64),
			Mod:   f.Modified.Unix(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Inner < out[j].Inner })
	return out, nil
}
