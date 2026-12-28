package panel

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

// Websites can be hacked, and the panel is root. These helpers keep a website's
// own links and programs from reaching the rest of the server.

func (a *App) inWebRoot(path string) bool {
	root := filepath.Clean(a.cfg.WebRoot)
	clean := filepath.Clean(path)
	return clean != root && strings.HasPrefix(clean, root+string(os.PathSeparator))
}

// staysInWebRoot follows symbolic links and reports whether path really is
// inside the web root. Parts that do not exist yet are fine.
func (a *App) staysInWebRoot(path string) bool {
	root, err := filepath.EvalSymlinks(filepath.Clean(a.cfg.WebRoot))
	if err != nil {
		return true // no web root, so there is nothing to follow
	}
	for p := filepath.Clean(path); ; p = filepath.Dir(p) {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return real == root || strings.HasPrefix(real, root+string(os.PathSeparator)) || a.movedSite(real)
		}
		if _, err := os.Lstat(p); err == nil {
			return false // a link to nowhere: writing would create its target
		}
		if filepath.Dir(p) == p {
			return false
		}
	}
}

// movedSite reports whether a path is in a website folder that the operator put
// on another disk, with a link in the web root. Websites cannot make such links.
func (a *App) movedSite(real string) bool {
	entries, _ := os.ReadDir(a.cfg.WebRoot)
	for _, e := range entries {
		link := filepath.Join(a.cfg.WebRoot, e.Name())
		if e.Type()&os.ModeSymlink == 0 || !siteuser.MadeByRoot(link) {
			continue
		}
		if to, err := filepath.EvalSymlinks(link); err == nil && filepath.Dir(to) != to && (real == to || strings.HasPrefix(real, to+string(os.PathSeparator))) {
			return true
		}
	}
	return false
}

// readableWebPath is safeWebPath for reading: links that leave the web root
// lead back to the root.
func (a *App) readableWebPath(reqPath string) string {
	if full := a.safeWebPath(reqPath); a.staysInWebRoot(full) {
		return full
	}
	return filepath.Clean(a.cfg.WebRoot)
}

// canRemoveWebPath also allows a link that leaves the web root: removing or
// renaming it does not touch its target.
func (a *App) canRemoveWebPath(path string) bool {
	return a.inWebRoot(path) && a.staysInWebRoot(filepath.Dir(filepath.Clean(path))) && !blockedFileName(filepath.Base(path))
}

// mkdirOwned creates a folder and its parents with the owner of the folder they
// are in, so that the website can use them.
func mkdirOwned(dir string) error {
	if info, err := os.Stat(dir); err == nil && info.IsDir() {
		return nil
	}
	parent := filepath.Dir(dir)
	if parent != dir {
		if err := mkdirOwned(parent); err != nil {
			return err
		}
	}
	if err := os.Mkdir(dir, 0755); err != nil && !os.IsExist(err) {
		return err
	}
	siteuser.OwnerOf(parent)(dir)
	return nil
}

// openRegular opens a plain file that a directory listing described. It refuses
// links, pipes and anything swapped in since then.
func openRegular(path string, listed os.FileInfo) (*os.File, error) {
	if !listed.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	f, now, err := openPlain(path)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(listed, now) {
		f.Close()
		return nil, os.ErrInvalid
	}
	return f, nil
}

// openPlain opens a file that a website can replace at any time, so it looks at
// what it has opened. Opening a pipe would otherwise wait for ever, and a link
// to a device such as /dev/zero never ends.
func openPlain(path string) (*os.File, os.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = os.ErrInvalid
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

const maxPlain = 4 << 20 // far more than any settings file or page edited by hand

// readPlain reads a small file of a website.
func readPlain(path string) ([]byte, error) {
	f, _, err := openPlain(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readPlainFrom(f)
}

func readPlainFrom(f *os.File) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(f, maxPlain+1))
	if err == nil && len(data) > maxPlain {
		return nil, errors.New("this file is too large")
	}
	return data, err
}

// webHomeOf is the home folder for the programs of a website's user (WP-CLI and
// Composer caches). It is outside every website.
func webHomeOf(name string) string {
	if name == "" {
		return "/var/cache/hostq/web"
	}
	return "/var/cache/hostq/web-" + name
}

func webHome(name string) string {
	dir := webHomeOf(name)
	if err := os.MkdirAll(dir, 0755); err == nil {
		if name == "" {
			name = distro.Here.WebUser
		}
		siteuser.ChownToRunner(dir, name)
	}
	return dir
}

const (
	outputMax   = 4 << 20         // kept of what a program says; the rest is dropped
	outputGrace = 5 * time.Second // for programs that outlive the one we started
)

// headBuffer keeps the beginning of what is written to it.
type headBuffer struct {
	mu   sync.Mutex
	data []byte
}

func (b *headBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if room := outputMax - len(b.data); room >= len(p) {
		b.data = append(b.data, p...)
	} else if room > 0 {
		b.data = append(b.data, p[:room]...)
	}
	return len(p), nil
}

func (b *headBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.data...)
}

// siteOutput runs a program of webCommand and returns what it said. Unlike
// CombinedOutput it cannot fill the memory, and it does not wait for a program
// that the website left behind and that keeps the output open.
func siteOutput(cmd *exec.Cmd, withErrors bool) ([]byte, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = w
	if withErrors {
		cmd.Stderr = w
	}
	err = cmd.Start()
	w.Close()
	if err != nil {
		r.Close()
		return nil, err
	}
	out, read := &headBuffer{}, make(chan struct{})
	go func() {
		_, _ = io.Copy(out, r)
		close(read)
	}()
	err = cmd.Wait()
	timer := time.NewTimer(outputGrace)
	defer timer.Stop()
	select {
	case <-read:
	case <-timer.C:
	}
	r.Close()
	return out.Bytes(), err
}

// webCommand prepares a program that runs a website's own code. It runs as the
// user of the website that dir is in, never as root, without the panel's
// environment.
func webCommand(timeout time.Duration, dir, name string, args ...string) (cmd *exec.Cmd, cancel func(), ok bool) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	cmd = exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	home := webHome(siteuser.RunnerName(dir))
	cmd.Env = []string{
		"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
		"HOME=" + home, "LANG=C.UTF-8", "TMPDIR=" + diskTemp,
		"WP_CLI_CACHE_DIR=" + home + "/wp-cli",
		"WP_CLI_DISABLE_AUTO_CHECK_UPDATE=1",
		"COMPOSER_HOME=" + home + "/composer", "COMPOSER_NO_INTERACTION=1",
	}
	ok = siteuser.AsWebUser(cmd)
	siteuser.KillTogether(ctx, cmd)
	return cmd, cancel, ok
}
