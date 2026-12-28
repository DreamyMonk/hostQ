package panel

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Extensions of PHP on Rocky Linux. There is no phpenmod: each package puts one file
// into the folder that PHP reads, such as "50-redis.ini". An extension is switched
// off by a mark in front of the line that loads it. Without the file, the next update
// of the package would bring it back.

const extOffMark = ";hostQ-off "

var (
	extFileRe = regexp.MustCompile(`^\d{2}-([a-z0-9_]+)\.ini$`)
	extLoadRe = regexp.MustCompile(`(?m)^[ \t]*(?:zend_)?extension[ \t]*=`)
	extOffRe  = regexp.MustCompile(`(?m)^` + extOffMark)
)

// rockyExtFiles gives the file of each extension, and which ones are loaded.
func rockyExtFiles(dir string) (files map[string]string, enabled map[string]bool) {
	files, enabled = map[string]string{}, map[string]bool{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		m := extFileRe.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		path := filepath.Join(dir, e.Name())
		text, err := os.ReadFile(path)
		if on := extLoadRe.Match(text); err == nil && (on || extOffRe.Match(text)) {
			files[m[1]] = path
			enabled[m[1]] = on
		}
	}
	return files, enabled
}

func setRockyExt(dir, name string, on bool) error {
	files, enabled := rockyExtFiles(dir)
	path := files[name]
	if path == "" {
		return errors.New("the extension " + name + " is not installed")
	}
	if enabled[name] == on {
		return nil
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	changed := strings.ReplaceAll("\n"+string(text), "\n"+extOffMark, "\n")[1:]
	if !on {
		changed = extLoadRe.ReplaceAllStringFunc(string(text), func(line string) string { return extOffMark + line })
	}
	return system.WriteFileAtomic(path, []byte(changed), 0644)
}
