package main

// A tiny append-only log next to the audio cache. Handy when something behaves
// differently on someone else's machine: the last few hundred lines tell the story.

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	logMu   sync.Mutex
	logFile *os.File
	logPath string
	logSize int64
)

func logInit() {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "RBManager")
	_ = os.MkdirAll(dir, 0o755)
	logPath = filepath.Join(dir, "rbmanager.log")
	if st, err := os.Stat(logPath); err == nil && st.Size() > 512*1024 {
		_ = os.Remove(logPath)
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	logFile = f
	uilog("---- start ----")
}

func uilog(format string, args ...any) {
	if logFile == nil {
		return
	}
	logMu.Lock()
	defer logMu.Unlock()
	line := time.Now().Format("15:04:05.000") + " " + fmt.Sprintf(format, args...) + "\n"
	n, _ := logFile.WriteString(line)
	logSize += int64(n)
	_ = logFile.Sync()
}
