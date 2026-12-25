//go:build linux

package main

import (
	"os"
	"path/filepath"
	"sync"
	"syscall"
)

var configMu sync.Mutex

// lockConfig keeps everything else that changes websites waiting: other
// requests, and commands such as hostq rebuild. Read a website's settings after
// taking it, or somebody else's change is lost. It must not be taken twice.
func (a *App) lockConfig() (unlock func()) {
	configMu.Lock()
	_ = os.MkdirAll(a.cfg.DataDir, 0700)
	f, err := os.OpenFile(filepath.Join(a.cfg.DataDir, "nginx-config.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return configMu.Unlock
	}
	// The lock ends with the file, also when the process dies.
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() { f.Close(); configMu.Unlock() }
}

// lockHeld reports whether another process holds an flock on path.
func lockHeld(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != nil {
		return err == syscall.EWOULDBLOCK
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}
