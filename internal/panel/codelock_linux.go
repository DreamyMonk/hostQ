//go:build linux

package panel

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// The file rights of a locked website. Everything is done on open files, never by
// name, because the website could swap a folder for a link meanwhile.

const (
	aclAccess  = "system.posix_acl_access"
	aclDefault = "system.posix_acl_default"
)

// readerOf finds the second user of a locked website.
func readerOf(path string) (siteRunner, bool) {
	top := siteTop(path)
	if top == "" {
		return siteRunner{}, false
	}
	return lookupRunner(readerName(filepath.Base(top)))
}

// relock sets the rights again after hostQ changed files of a locked website. It
// does nothing for others.
func relock(path string) {
	if _, ok := readerOf(path); ok {
		if err := setCodeLock(siteTop(path), true); err != nil {
			log.Printf("lock of %s: %v", siteTop(path), err)
		}
	}
}

type codeLock struct {
	on     bool
	owner  siteRunner
	reader siteRunner
	err    error
}

// setCodeLock sets the rights of all files of a website. Turning it off needs no
// second user, because that one may be gone already.
func setCodeLock(top string, on bool) error {
	owner, ok := runnerOf(top)
	if !ok || !owner.Own {
		return errors.New("the website has no user of its own")
	}
	l := codeLock{on: on, owner: owner}
	if on {
		if l.reader, ok = readerOf(top); !ok {
			return errors.New("the website's second user is missing")
		}
	}
	real, err := filepath.EvalSymlinks(top)
	if err != nil {
		return err
	}
	dir, err := openSafeDir(real)
	if err != nil {
		return err
	}
	defer dir.Close()
	if on {
		// Nginx enters through the group, the reader through this entry.
		err = setACL(int(dir.Fd()), aclAccess, 07, 05, 0, map[int]uint16{l.reader.UID: 05})
	} else {
		err = dropACL(int(dir.Fd()), aclAccess)
	}
	if err != nil {
		return err
	}
	l.walk(dir, "", false)
	if !on && l.err == nil {
		return chownTree(real, owner)
	}
	return l.err
}

func (l *codeLock) note(err error) {
	if err != nil && l.err == nil && !os.IsNotExist(err) {
		l.err = err
	}
}

// walk goes through a folder. open tells that PHP may write here.
func (l *codeLock) walk(dir *safeDir, rel string, open bool) {
	entries, err := dir.ReadDir(-1)
	l.note(err)
	for _, e := range entries {
		name := filepath.Join(rel, e.Name())
		switch {
		case e.IsDir():
			if strings.Count(name, "/") >= maxDepth {
				l.note(fmt.Errorf("a folder has more than %d others inside each other", maxDepth))
				continue
			}
			sub, err := dir.Child(e.Name())
			if err != nil {
				l.note(errors.Unwrap(err))
				continue
			}
			inside := open || openFolderRe.MatchString(name)
			l.set(int(sub.Fd()), inside)
			l.walk(sub, name, inside)
			sub.Close()
		case e.Type().IsRegular():
			fd, err := syscall.Openat(int(dir.Fd()), e.Name(), syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
			if err != nil {
				if err != syscall.ELOOP { // a link by now
					l.note(err)
				}
				continue
			}
			l.set(fd, open)
			syscall.Close(fd)
		}
	}
}

func (l *codeLock) set(fd int, open bool) {
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		l.note(err)
		return
	}
	isDir := st.Mode&syscall.S_IFMT == syscall.S_IFDIR
	mine := int(st.Uid) == l.owner.UID || l.on && int(st.Uid) == l.reader.UID
	if l.on && !mine || !isDir && st.Nlink > 1 && !mine {
		return // it belongs to somebody else, so its rights are not ours to change
	}
	mode := uint32(st.Mode & 0777)
	switch {
	case !l.on:
		l.note(dropACL(fd, aclAccess))
		if isDir {
			l.note(dropACL(fd, aclDefault))
		}
		if want := mode &^ 0022; want != mode {
			l.note(syscall.Fchmod(fd, want))
		}
	case open:
		both := uint16(06)
		if isDir {
			both = 07
		}
		users := map[int]uint16{l.owner.UID: both, l.reader.UID: both}
		own, others := uint16(mode>>6&7)|both, uint16(mode&5)
		l.note(setACL(fd, aclAccess, own, others, others, users))
		if isDir {
			l.note(setACL(fd, aclDefault, 07, 05, 05, users))
		}
	default:
		if int(st.Uid) != l.owner.UID {
			l.note(syscall.Fchown(fd, l.owner.UID, l.owner.GID))
			st.Gid = uint32(l.owner.GID)
		}
		want, need := mode&^0022, uint32(04)
		if isDir {
			need = 05
		}
		if mode&need != need { // closed for others, so the reader gets in as the group
			if int(st.Gid) != l.reader.GID {
				l.note(syscall.Fchown(fd, -1, l.reader.GID))
			}
			want |= need << 3
		}
		if want != mode {
			l.note(syscall.Fchmod(fd, want))
		}
	}
}

// setACL gives further users rights to an open file. The numbers are the usual
// ones: 4 read, 2 write, 1 open a folder.
func setACL(fd int, name string, owner, group, others uint16, users map[int]uint16) error {
	const none = 0xffffffff
	data := []byte{2, 0, 0, 0} // the version of the format
	add := func(tag, perm uint16, id uint32) {
		entry := make([]byte, 8)
		binary.LittleEndian.PutUint16(entry, tag)
		binary.LittleEndian.PutUint16(entry[2:], perm)
		binary.LittleEndian.PutUint32(entry[4:], id)
		data = append(data, entry...)
	}
	ids, mask := []int{}, group
	for id, perm := range users {
		ids, mask = append(ids, id), mask|perm
	}
	sort.Ints(ids)
	add(0x01, owner, none)
	for _, id := range ids {
		add(0x02, users[id], uint32(id))
	}
	add(0x04, group, none)
	add(0x10, mask, none)
	add(0x20, others, none)
	attr, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	if _, _, e := syscall.Syscall6(syscall.SYS_FSETXATTR, uintptr(fd), uintptr(unsafe.Pointer(attr)), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0, 0); e != 0 {
		if e == syscall.EOPNOTSUPP {
			return errors.New("the disk of this server does not support access lists")
		}
		return e
	}
	return nil
}

// shareFolder lets one more user write to a folder that hostQ made; "" ends that.
func shareFolder(path, name string) error {
	dir, err := openSafeDir(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	run, ok := lookupRunner(name)
	if name == "" || !ok {
		return dropACL(int(dir.Fd()), aclAccess)
	}
	return setACL(int(dir.Fd()), aclAccess, 07, 0, 0, map[int]uint16{run.UID: 07})
}

func dropACL(fd int, name string) error {
	attr, err := syscall.BytePtrFromString(name)
	if err != nil {
		return err
	}
	if _, _, e := syscall.Syscall(syscall.SYS_FREMOVEXATTR, uintptr(fd), uintptr(unsafe.Pointer(attr)), 0); e != 0 && e != syscall.ENODATA && e != syscall.EOPNOTSUPP {
		return e
	}
	return nil
}

// checkCodeLock tries as the second user what the website has to be able to do,
// and what it must not, before anything is switched over.
func checkCodeLock(reader, wp, config string) error {
	run, ok := lookupRunner(reader)
	if !ok {
		return errNoWebUser
	}
	cmd := exec.Command("sh", "-c", `
test -r "$1/index.php" && test -r "$1/wp-includes/version.php" && test -r "$2" || { echo "PHP could not read the website"; exit 1; }
test -w "$1/wp-content/uploads" && test -w "$1/wp-content/cache" || { echo "PHP could not save uploads"; exit 1; }
for p in "$1" "$1/index.php" "$2" "$1/wp-content" "$1/wp-content/plugins" "$1/wp-content/themes" "$1/wp-includes"; do
	test ! -w "$p" || { echo "$p could still be changed"; exit 1; }
done`, "sh", wp, config)
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uint32(run.UID), Gid: uint32(run.GID)}}
	if out, err := cmd.CombinedOutput(); err != nil {
		return system.CommandError(out, err)
	}
	return nil
}
