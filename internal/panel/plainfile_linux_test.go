//go:build linux

package panel

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

// inTime fails when fn waits for ever, as reading a pipe does.
func inTime(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Errorf("%s: the panel hangs", what)
	}
}

// A website can put a pipe, or a link to an endless device, where hostQ expects
// one of its files.
func TestOddFilesOfAWebsite(t *testing.T) {
	for _, kind := range []string{"pipe", "device"} {
		t.Run(kind, func(t *testing.T) {
			a := siteTestApp(t)
			odd := func(name string) string {
				p := filepath.Join(a.cfg.WebRoot, "one.com", kind, name)
				_ = os.MkdirAll(filepath.Dir(p), 0755)
				var err error
				if kind == "pipe" {
					err = syscall.Mkfifo(p, 0644)
				} else {
					err = os.Symlink("/dev/zero", p)
				}
				if err != nil {
					t.Fatal(err)
				}
				return p
			}
			index := odd("index.html")
			inTime(t, "website page", func() {
				if siteIsBlank(filepath.Dir(index)) {
					t.Error("this is not the starter page")
				}
			})
			env := odd(".env")
			inTime(t, "settings file", func() {
				if _, err := a.readSmall(env); err == nil {
					t.Error("it was read")
				}
			})
			inTime(t, "Laravel settings", func() {
				if editLaravelEnv(env, map[string]string{"APP_DEBUG": "false"}) == nil {
					t.Error("it was changed")
				}
			})
			inTime(t, "file editor", func() {
				if saveEditedFile(env, "x") == nil {
					t.Error("it was replaced")
				}
			})
		})
	}
}

// The file is checked after it was opened, so swapping it in between is no use.
func TestFileSwappedAfterTheListing(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.txt")
	put(t, p, "x")
	listed, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(p)
	if err := syscall.Mkfifo(p, 0644); err != nil {
		t.Fatal(err)
	}
	inTime(t, "backup or scan", func() {
		if f, err := openRegular(p, listed); err == nil {
			f.Close()
			t.Error("the pipe was opened")
		}
	})
}

func TestTunerSkipsOddSettings(t *testing.T) {
	a, _, _ := tuneServerForTest(t)
	site, _ := a.findSite("one.com")
	env := filepath.Join(filepath.Dir(site.Root), ".env")
	if err := os.MkdirAll(filepath.Dir(env), 0755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(env, 0644); err != nil {
		t.Fatal(err)
	}
	inTime(t, "tuner", func() { _ = a.redisPolicy() })
}

func TestSmallFilesOnly(t *testing.T) {
	dir := t.TempDir()
	p, link := filepath.Join(dir, "a"), filepath.Join(dir, "link")
	put(t, p, "text")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	if data, err := readPlain(link); err != nil || string(data) != "text" {
		t.Errorf("a link to a file gives %q, %v", data, err)
	}
	f, _, err := openPlain(link)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if real, _ := filepath.EvalSymlinks(p); siteuser.OpenedPath(f) != real {
		t.Errorf("the open file is at %s, not %s", siteuser.OpenedPath(f), real)
	}
	if err := os.Truncate(p, maxPlain+1); err != nil {
		t.Fatal(err)
	}
	if _, err := readPlain(p); err == nil {
		t.Error("a huge file was read")
	}
}
