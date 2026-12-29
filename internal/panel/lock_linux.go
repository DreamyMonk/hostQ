//go:build linux

package panel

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

// dpkgBusy reports whether software is being installed or updated.
func dpkgBusy() bool {
	for _, path := range []string{"/var/lib/dpkg/lock-frontend", "/var/lib/dpkg/lock", "/usr/lib/sysimage/rpm/.rpm.lock"} {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		l := syscall.Flock_t{Type: syscall.F_WRLCK}
		err = syscall.FcntlFlock(f.Fd(), syscall.F_GETLK, &l)
		f.Close()
		if err == nil && l.Type != syscall.F_UNLCK {
			return true
		}
	}
	return false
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

// tryLock takes an exclusive lock without waiting. The lock ends with release
// or with the process.
func (a *App) tryLock(name string) (release func(), ok bool) {
	_ = os.MkdirAll(a.cfg.DataDir, 0700)
	f, err := os.OpenFile(filepath.Join(a.cfg.DataDir, name), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return func() {}, true
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		f.Close()
		return nil, false
	}
	return func() { f.Close() }, true
}

// waitLock takes a lock on a file and waits for it.
func (a *App) waitLock(name string) (unlock func()) {
	_ = os.MkdirAll(a.cfg.DataDir, 0700)
	f, err := os.OpenFile(filepath.Join(a.cfg.DataDir, name), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return func() {}
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() { f.Close() }
}
