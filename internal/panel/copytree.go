package panel

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

// treeCopy brings the files of one website into another one on this server. Both can
// change their files meanwhile, so every folder stays open while hostQ is in it, as for
// a backup.
type treeCopy struct {
	a        *App
	from, to string
	skip     func(rel string) bool                   // stays as it is on both sides
	keep     func(rel string, info os.FileInfo) bool // is not replaced when it is there already
	change   func(rel string, data []byte) []byte    // nil for files that go over as they are
	links    map[string]string                       // made at the end, so that no file is written through one
	lost     int                                     // links that lead out of the website
}

func (c *treeCopy) run() error {
	dir, err := siteuser.OpenDir(c.from)
	if err != nil {
		return err
	}
	c.links = map[string]string{}
	if err := c.folder(dir, ""); err != nil {
		return err
	}
	for rel, to := range c.links {
		if err := c.a.putEntry(strings.NewReader(to), c.here(rel), true, 0, time.Time{}); err == errLinkLeads {
			c.lost++
		} else if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
	}
	return nil
}

func (c *treeCopy) here(rel string) string { return filepath.Join(c.to, filepath.FromSlash(rel)) }

func (c *treeCopy) folder(dir *siteuser.Dir, prefix string) error {
	defer dir.Close()
	if strings.Count(prefix, "/") > siteuser.MaxDepth {
		return fmt.Errorf("a folder has more than %d others inside each other", siteuser.MaxDepth)
	}
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		rel := path.Join(prefix, name)
		if c.skip(rel) {
			continue
		}
		if err := c.entry(dir, name, rel); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
	}
	return nil
}

func (c *treeCopy) entry(dir *siteuser.Dir, name, rel string) error {
	p := filepath.Join(dir.Path, name)
	info, err := os.Lstat(p)
	if err != nil {
		if goneMeanwhile(err) {
			return nil
		}
		return err
	}
	switch {
	case info.IsDir():
		sub, err := dir.Child(name)
		if err != nil {
			if now, e := os.Lstat(p); e != nil || !now.IsDir() {
				return nil
			}
			return err
		}
		made, err := c.a.pinFolder(c.here(rel))
		if err != nil {
			sub.Close()
			return err
		}
		made.Close()
		if err := c.folder(sub, rel); err != nil {
			return err
		}
		return nil
	case info.Mode()&os.ModeSymlink != 0:
		to, err := os.Readlink(p)
		if err != nil {
			return nil
		}
		if _, err := os.Lstat(c.here(rel)); err == nil && c.keep != nil && c.keep(rel, info) {
			return nil
		}
		if in := strings.TrimPrefix(to, c.from+string(os.PathSeparator)); in != to {
			to = filepath.Join(c.to, in)
		}
		if len(c.links) >= 100000 {
			return fmt.Errorf("the website has too many links")
		}
		c.links[rel] = to
		return nil
	case !info.Mode().IsRegular():
		return nil
	}
	if now, err := os.Lstat(c.here(rel)); err == nil && now.Mode().IsRegular() {
		if c.keep != nil && c.keep(rel, info) {
			return nil
		}
		if now.Size() == info.Size() && now.ModTime().Equal(info.ModTime()) && (info.Size() > 1<<20 || sameText(p, info, c.here(rel), now)) {
			return nil
		}
	}
	src, err := openRegular(p, info)
	if err != nil {
		if goneMeanwhile(err) {
			return nil
		}
		return err
	}
	defer src.Close()
	in := io.Reader(io.LimitReader(src, info.Size()))
	if c.change != nil && info.Size() < 1<<20 {
		if data, err := io.ReadAll(in); err != nil {
			return err
		} else if changed := c.change(rel, data); changed != nil {
			in = strings.NewReader(string(changed))
		} else {
			in = strings.NewReader(string(data))
		}
	}
	return c.a.putEntry(in, c.here(rel), false, movedMode(info.Mode()), info.ModTime())
}

// sameText: two versions of a small file can have the same size and the same time.
func sameText(one string, oneInfo os.FileInfo, two string, twoInfo os.FileInfo) bool {
	read := func(p string, info os.FileInfo) []byte {
		f, err := openRegular(p, info)
		if err != nil {
			return nil
		}
		defer f.Close()
		data, err := io.ReadAll(io.LimitReader(f, 2<<20))
		if err != nil {
			return nil
		}
		return data
	}
	a, b := read(one, oneInfo), read(two, twoInfo)
	return a != nil && b != nil && bytes.Equal(a, b)
}

// dropOthers removes what is in a folder of the website to and not in the one of from.
// An empty part is the whole website.
func (c *treeCopy) dropOthers(part string) error {
	if info, err := os.Lstat(filepath.Join(c.from, filepath.FromSlash(part))); err != nil || !info.IsDir() {
		return nil // nothing to compare with
	}
	var err error
	if e := siteuser.AsFileOwner(c.to, func() { err = c.dropIn(part) }); e != nil {
		return e
	}
	return err
}

func (c *treeCopy) dropIn(part string) error {
	list, err := os.ReadDir(c.here(part))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range list {
		rel := path.Join(part, e.Name())
		if c.skip(rel) {
			continue
		}
		var there os.FileInfo
		var err error
		// The owner of this website may not look into the other one.
		siteuser.AsPanel(func() { there, err = os.Lstat(filepath.Join(c.from, filepath.FromSlash(rel))) })
		switch {
		case err != nil && !os.IsNotExist(err):
			return err
		case err != nil || there.Mode().Type() != e.Type():
			if err := os.RemoveAll(c.here(rel)); err != nil {
				return err
			}
		case e.IsDir():
			if err := c.dropIn(rel); err != nil {
				return err
			}
		}
	}
	return nil
}
