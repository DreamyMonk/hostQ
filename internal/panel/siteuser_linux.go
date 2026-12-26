//go:build linux

package panel

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// siteRunner is the account a website's code and files belong to: a user of its
// own (see separate.go), else www-data.
type siteRunner struct {
	Name     string
	UID, GID int
	Own      bool
}

func lookupRunner(name string) (siteRunner, bool) {
	u, err := user.Lookup(name)
	if err != nil {
		return siteRunner{}, false
	}
	uid, err1 := strconv.Atoi(u.Uid)
	gid, err2 := strconv.Atoi(u.Gid)
	return siteRunner{Name: name, UID: uid, GID: gid, Own: name != "www-data"}, err1 == nil && err2 == nil && uid > 0
}

// runnerOf tells whose rights to use in a folder. It goes by the owner of the
// website's top folder: that is in the web root, where only root can create or
// give away folders, so a website cannot claim another one's user.
func runnerOf(path string) (siteRunner, bool) {
	if info, err := os.Stat(siteTop(path)); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid != 0 {
			if u, err := user.LookupId(strconv.Itoa(int(st.Uid))); err == nil && strings.HasPrefix(u.Username, siteUserPrefix) {
				return lookupRunner(u.Username)
			}
		}
	}
	return lookupRunner("www-data")
}

// fileOwner is runnerOf for the file manager: folders that belong to another
// ordinary user, such as a deploy account, are edited with that user's rights.
func fileOwner(path string) (siteRunner, bool) {
	run, ok := runnerOf(path)
	if top := siteTop(path); top != "" && !run.Own {
		for _, p := range []string{top, filepath.Join(top, "htdocs")} {
			info, err := os.Stat(p)
			if err != nil {
				continue
			}
			if st, isStat := info.Sys().(*syscall.Stat_t); isStat && st.Uid != 0 {
				gid := int(st.Gid)
				if gid == 0 {
					gid = run.GID
				}
				return siteRunner{UID: int(st.Uid), GID: gid}, gid > 0
			}
		}
	}
	return run, ok
}

// asWebUser makes cmd run as the owner of the website it starts in. It reports
// false when that is not possible; the command must then not be run on website
// files as root.
func asWebUser(cmd *exec.Cmd) bool {
	if os.Geteuid() != 0 {
		return true
	}
	run, ok := runnerOf(cmd.Dir)
	if !ok {
		return false
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(run.UID), Gid: uint32(run.GID)}}
	if reader, locked := readerOf(cmd.Dir); locked && run.Own {
		cmd.SysProcAttr.Credential.Groups = []uint32{uint32(reader.GID)}
	}
	return true
}

// runnerName is empty for www-data.
func runnerName(path string) string {
	if run, ok := runnerOf(path); ok && run.Own {
		return run.Name
	}
	return ""
}

func chownToWebUser(path string) {
	if run, ok := lookupRunner("www-data"); ok {
		_ = os.Lchown(path, run.UID, run.GID)
	}
}

func chownToRunner(path, name string) {
	if run, ok := lookupRunner(name); ok {
		_ = os.Lchown(path, run.UID, run.GID)
	}
}

// asFileOwner runs fn with only the file rights of the website that path is in.
// A link that a website swaps in at the last moment then leads nowhere the
// website could not go itself. Only the calling thread changes, and it is thrown
// away afterwards, so nothing else in the panel loses its rights.
func asFileOwner(path string, fn func()) error {
	if os.Geteuid() != 0 {
		fn()
		return nil
	}
	run, ok := fileOwner(path)
	if !ok {
		return errNoWebUser
	}
	// The owner of a locked website keeps some files in the group of its reader.
	if reader, locked := readerOf(path); locked && run.Own {
		return withRights(run.UID, run.GID, fn, reader.GID)
	}
	return withRights(run.UID, run.GID, fn)
}

// asFolderOwner does the same for a folder outside the websites that hostQ itself
// gave to one of them.
func asFolderOwner(dir string, fn func()) error {
	if os.Geteuid() != 0 {
		fn()
		return nil
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || st.Uid == 0 || st.Gid == 0 {
		return errNoWebUser
	}
	return withRights(int(st.Uid), int(st.Gid), fn)
}

func withRights(uid, gid int, fn func(), groups ...int) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread() // never unlocked: the thread ends with this goroutine
		var err error
		defer func() {
			if p := recover(); p != nil {
				noteCrash("file work", p)
				err = errors.New("hostQ crashed while doing this. The administrator can report it under Send a report")
			}
			done <- err
		}()
		if err = dropFileRights(uid, gid, groups...); err == nil {
			fn()
		}
	}()
	return <-done
}

func dropFileRights(uid, gid int, groups ...int) error {
	more, list := make([]uint32, 0, 1), uintptr(0)
	for _, g := range groups {
		more = append(more, uint32(g))
	}
	if len(more) > 0 {
		list = uintptr(unsafe.Pointer(&more[0]))
	}
	if _, _, e := syscall.RawSyscall(syscall.SYS_SETGROUPS, uintptr(len(more)), list, 0); e != 0 {
		return e
	}
	runtime.KeepAlive(more)
	for _, s := range []struct {
		call uintptr
		id   int
	}{{syscall.SYS_SETFSGID, gid}, {syscall.SYS_SETFSUID, uid}} {
		// These calls report no error, only the old value. Asking again with an
		// invalid one shows whether the change was made.
		syscall.RawSyscall(s.call, uintptr(s.id), 0, 0)
		if now, _, _ := syscall.RawSyscall(s.call, ^uintptr(0), 0, 0); int(now) != s.id {
			return errors.New("the file rights could not be changed")
		}
	}
	return nil
}

// asPanel runs fn with the panel's own rights, also from inside asFileOwner.
func asPanel(fn func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	<-done
}

// safeDir is an open folder. Its path keeps pointing at that folder, whatever is
// renamed or replaced meanwhile.
type safeDir struct {
	*os.File
	Path string
}

func newSafeDir(fd int, name string) *safeDir {
	return &safeDir{os.NewFile(uintptr(fd), name), fmt.Sprintf("/proc/self/fd/%d", fd)}
}

const noFollow = syscall.O_NOFOLLOW

// openedPath is where an open file really is.
func openedPath(f *os.File) string {
	real, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", f.Fd()))
	if err != nil {
		return "/" // unknown, so never inside a website
	}
	return real
}

const safeDirFlags = syscall.O_RDONLY | syscall.O_DIRECTORY | syscall.O_NOFOLLOW | syscall.O_CLOEXEC

// openSafeDir opens a folder without following a link anywhere in its path.
func openSafeDir(path string) (*safeDir, error) {
	fd, err := syscall.Open("/", safeDirFlags, 0)
	if err != nil {
		return nil, err
	}
	dir := newSafeDir(fd, "/")
	for _, part := range strings.Split(strings.Trim(filepath.Clean(path), "/"), "/") {
		if part == "" {
			continue
		}
		next, err := dir.Child(part)
		dir.Close()
		if err != nil {
			return nil, err
		}
		dir = next
	}
	return dir, nil
}

func (d *safeDir) Child(name string) (*safeDir, error) {
	fd, err := syscall.Openat(int(d.Fd()), name, safeDirFlags, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: name, Err: err}
	}
	return newSafeDir(fd, name), nil
}

// giveToSite makes a file or folder tree belong to the website it is in. real
// must be free of links.
func giveToSite(real string) error {
	run, ok := runnerOf(real)
	if !ok {
		return errNoWebUser
	}
	defer relock(real)
	return chownTree(real, run)
}

func chownTree(real string, run siteRunner) error {
	dir, err := openSafeDir(filepath.Dir(real))
	if err != nil {
		return err
	}
	defer dir.Close()
	cmd := exec.Command("chown", "-hR", fmt.Sprintf("%d:%d", run.UID, run.GID), "./"+filepath.Base(real))
	cmd.Dir = dir.Path
	out, err := cmd.CombinedOutput()
	closeTop(real, run)
	if err != nil {
		return system.CommandError(out, err)
	}
	return nil
}

// closeTop keeps other websites out of a website with its own user. Nginx gets
// in through the group.
func closeTop(path string, run siteRunner) {
	top := siteTop(path)
	web, ok := lookupRunner("www-data")
	if !run.Own || !ok || top == "" {
		return
	}
	if real, err := filepath.EvalSymlinks(top); err == nil {
		_ = os.Chown(real, run.UID, web.GID)
		_ = os.Chmod(real, 0750)
	}
}

// killTogether also ends the programs that cmd started when its time is up.
// One of them could otherwise keep the panel waiting for ever.
func killTogether(ctx context.Context, cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	go func() {
		<-ctx.Done()
		if ctx.Err() == context.DeadlineExceeded && cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
	}()
}

// madeByRoot reports whether only root can have put path where it is.
func madeByRoot(path string) bool {
	for _, p := range []string{path, filepath.Dir(path)} {
		info, err := os.Lstat(p)
		if err != nil {
			return false
		}
		st, ok := info.Sys().(*syscall.Stat_t)
		if !ok || st.Uid != 0 || info.IsDir() && info.Mode().Perm()&0022 != 0 {
			return false
		}
	}
	return true
}

// ownerOf returns a function that gives another path the same owner.
func ownerOf(path string) func(string) {
	info, err := os.Lstat(path)
	if err != nil {
		return func(string) {}
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return func(string) {}
	}
	return func(p string) { _ = os.Lchown(p, int(st.Uid), int(st.Gid)) }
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

// folderRunsAs reports whether a website's folder really belongs to its own user.
// Tests replace it: they have no such users.
var folderRunsAs = func(top, name string) bool { return name != "" && runnerName(top) == name }

// shutFolder closes the top folder of a website that runs as www-data for the
// users of separated websites. Nginx and PHP get in as www-data. It reports
// false for a folder it must leave alone, because another account uses it.
func shutFolder(top string) bool {
	web, ok := lookupRunner("www-data")
	real, err := filepath.EvalSymlinks(top)
	if !ok || err != nil {
		return ok // a folder that is gone is not open
	}
	info, err := os.Lstat(real)
	if err != nil || !info.IsDir() {
		return err != nil
	}
	mode := info.Mode().Perm()
	st, ok := info.Sys().(*syscall.Stat_t)
	switch {
	case mode&0007 == 0:
		return true
	case !ok:
		return false
	case int(st.Uid) == web.UID:
		return os.Chmod(real, mode&^0007|0500) == nil
	case int(st.Gid) == web.GID:
		return os.Chmod(real, mode&^0007|0050) == nil
	case st.Uid == 0:
		return os.Chown(real, 0, web.GID) == nil && os.Chmod(real, mode&^0007|0050) == nil
	}
	return false
}

// groupOf tells the group of a file.
func groupOf(info os.FileInfo) int {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return int(st.Gid)
	}
	return -1
}
