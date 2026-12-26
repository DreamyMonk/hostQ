//go:build !linux

package panel

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

// Development builds only: the panel runs on Linux.

type siteRunner struct {
	Name     string
	UID, GID int
	Own      bool
}

const noFollow = 0

var folderRunsAs = func(string, string) bool { return true }

func openedPath(*os.File) string { return "" }

type safeDir struct {
	*os.File
	Path string
}

func openSafeDir(path string) (*safeDir, error) {
	f, err := os.Open(path)
	return &safeDir{f, path}, err
}

func (d *safeDir) Child(name string) (*safeDir, error) {
	return openSafeDir(filepath.Join(d.Path, name))
}

func lookupRunner(string) (siteRunner, bool)  { return siteRunner{}, false }
func chownTree(string, siteRunner) error      { return errNoWebUser }
func giveToSite(string) error                 { return nil }
func runnerName(string) string                { return "" }
func groupOf(os.FileInfo) int                 { return -1 }
func shutFolder(string) bool                  { return true }
func chownToRunner(string, string)            {}
func asFileOwner(_ string, fn func()) error   { fn(); return nil }
func asFolderOwner(_ string, fn func()) error { fn(); return nil }
func shareFolder(_, _ string) error           { return nil }
func relock(string)                           {}
func setCodeLock(string, bool) error          { return errNoWebUser }
func checkCodeLock(_, _, _ string) error      { return nil }
func readerOf(string) (siteRunner, bool)      { return siteRunner{}, false }
func asPanel(fn func())                       { fn() }
func gently(fn func())                        { fn() }
func goLast()                                 {}
func asWebUser(*exec.Cmd) bool                { return true }
func chownToWebUser(string)                   {}
func killTogether(context.Context, *exec.Cmd) {}
func madeByRoot(string) bool                  { return true }
func ownerOf(string) func(string)             { return func(string) {} }
func (a *App) tryLock(string) (func(), bool)  { return func() {}, true }
