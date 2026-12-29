//go:build !linux

package panel

import (
	"sync"

	"github.com/DreamyMonk/hostQ/internal/system"
)

var configMu sync.Mutex

// lockConfig is lock_linux.go's without the file (development builds).
func (a *App) lockConfig() (unlock func()) { configMu.Lock(); return configMu.Unlock }

// lockHeld treats an existing file as a held lock (development builds only).
func lockHeld(path string) bool { return system.FileExists(path) }

func dpkgBusy() bool { return false }

func (a *App) tryLock(string) (func(), bool) { return func() {}, true }

func (a *App) waitLock(string) func() { return func() {} }
