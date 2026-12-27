//go:build !linux

package siteuser

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
)

type Runner struct {
	Name     string
	UID, GID int
	Own      bool
}

const NoFollow = 0

var FolderRunsAs = func(string, string) bool { return true }

func OpenedPath(*os.File) string { return "" }

type Dir struct {
	*os.File
	Path string
}

func OpenDir(path string) (*Dir, error) {
	f, err := os.Open(path)
	return &Dir{f, path}, err
}

func (d *Dir) Child(name string) (*Dir, error) {
	return OpenDir(filepath.Join(d.Path, name))
}

func LookupRunner(string) (Runner, bool) { return Runner{}, false }

func ChownTree(string, Runner) error { return ErrNoWebUser }

func Give(string) error { return nil }

func RunnerName(string) string { return "" }

func GroupOf(os.FileInfo) int { return -1 }

func ShutFolder(string) bool { return true }

func ChownToRunner(string, string) {}

func AsFileOwner(_ string, fn func()) error { fn(); return nil }

func AsFolderOwner(_ string, fn func()) error { fn(); return nil }

func ShareFolder(_, _ string) error { return nil }

func Relock(string) {}

func SetCodeLock(string, bool) error { return ErrNoWebUser }

func CheckCodeLock(_, _, _ string) error { return nil }

func ReaderOf(string) (Runner, bool) { return Runner{}, false }

func AsPanel(fn func()) { fn() }

func AsWebUser(*exec.Cmd) bool { return true }

func ChownToWebUser(string) {}

func KillTogether(context.Context, *exec.Cmd) {}

func MadeByRoot(string) bool { return true }

func OwnerOf(string) func(string) { return func(string) {} }
