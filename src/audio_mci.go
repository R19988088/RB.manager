package main

// Playback through MCI: Windows' own MPEG-4 decoder handles the .m4a the packages store.
// Every call here happens on the UI thread, which owns a message pump (MCI's MPEG
// device expects one); the decrypt+extract half runs on a worker goroutine instead.

import (
	"fmt"
	"strconv"
	"strings"
	"unsafe"
)

type mciPlayer struct {
	alias  string
	open   bool
	length int
}

func mciText(code uintptr) string {
	buf := make([]uint16, 256)
	ok, _, _ := pMciGetErrorStringW.Call(code, uintptr(unsafe.Pointer(&buf[0])), 256)
	if ok == 0 || buf[0] == 0 {
		return fmt.Sprintf("MCI 错误 %d", int32(code))
	}
	return utf16ToString(buf)
}

func mciSend(cmd string) (string, error) {
	buf := make([]uint16, 512)
	r, _, _ := pMciSendStringW.Call(uintptr(unsafe.Pointer(utf16Ptr(cmd))),
		uintptr(unsafe.Pointer(&buf[0])), 512, 0)
	if r != 0 {
		return "", fmt.Errorf("%s", mciText(r))
	}
	return utf16ToString(buf), nil
}

func (p *mciPlayer) aliasName() string {
	if p.alias == "" {
		return "rbmaudio"
	}
	return p.alias
}

// Open loads a file into the MCI device. Returns a readable error.
func (p *mciPlayer) Open(path string) error {
	p.Close()
	alias := p.aliasName()
	cmd := fmt.Sprintf(`open "%s" type mpegvideo alias %s`, path, alias)
	if _, err := mciSend(cmd); err != nil {
		// Some builds of the MPEG device reject the type hint; retry without it.
		if _, err2 := mciSend(fmt.Sprintf(`open "%s" alias %s`, path, alias)); err2 != nil {
			return fmt.Errorf("%s", err.Error())
		}
	}
	p.open = true
	_, _ = mciSend("set " + alias + " time format milliseconds")
	if s, err := mciSend("status " + alias + " length"); err == nil {
		p.length, _ = strconv.Atoi(strings.TrimSpace(s))
	}
	_, _ = mciSend("setaudio " + alias + " volume to 1000")
	return nil
}

func (p *mciPlayer) Close() {
	if p.open || p.alias != "" {
		_, _ = mciSend("close " + p.aliasName())
	}
	p.open = false
	p.length = 0
}

func (p *mciPlayer) Length() int { return p.length }

func (p *mciPlayer) Play() error {
	if !p.open {
		return fmt.Errorf("音频还没打开")
	}
	_, err := mciSend("play " + p.aliasName() + " from 0")
	if err != nil {
		_, err = mciSend("play " + p.aliasName())
	}
	return err
}

func (p *mciPlayer) PlayFrom(ms int) error {
	if !p.open {
		return fmt.Errorf("音频还没打开")
	}
	if ms < 0 {
		ms = 0
	}
	_, err := mciSend(fmt.Sprintf("play %s from %d", p.aliasName(), ms))
	return err
}

func (p *mciPlayer) Resume() error {
	if !p.open {
		return fmt.Errorf("音频还没打开")
	}
	_, err := mciSend("play " + p.aliasName())
	return err
}

func (p *mciPlayer) Pause() {
	if !p.open {
		return
	}
	_, _ = mciSend("pause " + p.aliasName())
}

func (p *mciPlayer) Seek(ms int) {
	if !p.open {
		return
	}
	if ms < 0 {
		ms = 0
	}
	if p.length > 0 && ms > p.length {
		ms = p.length
	}
	_, _ = mciSend(fmt.Sprintf("seek %s to %d", p.aliasName(), ms))
}

func (p *mciPlayer) Position() int {
	if !p.open {
		return 0
	}
	s, err := mciSend("status " + p.aliasName() + " position")
	if err != nil {
		return 0
	}
	v, _ := strconv.Atoi(strings.TrimSpace(s))
	return v
}

func (p *mciPlayer) Mode() string {
	if !p.open {
		return "stopped"
	}
	s, err := mciSend("status " + p.aliasName() + " mode")
	if err != nil {
		return "stopped"
	}
	return strings.TrimSpace(s)
}
