//go:build !linux

package panel

import "sync"

var configMu sync.Mutex

// lockConfig is lock_linux.go's without the file (development builds).
func (a *App) lockConfig() (unlock func()) { configMu.Lock(); return configMu.Unlock }

// lockHeld treats an existing file as a held lock (development builds only).
func lockHeld(path string) bool { return fileExists(path) }

func dpkgBusy() bool { return false }
