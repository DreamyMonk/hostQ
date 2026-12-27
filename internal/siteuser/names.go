// Package siteuser does file work with the rights of the website it belongs to. The
// panel runs as root, and a website could swap a folder for a link at any moment,
// so work inside a website always goes through this package.
package siteuser

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

const readerPrefix = "hqr-"

// OpenFolderRe finds the folders that a locked website may still change.
var OpenFolderRe = regexp.MustCompile(`(?:^|/)wp-content/(?:` + OpenFolders + `)$`)

const OpenFolders = `uploads|files|blogs\.dir|cache|et-cache|litespeed|wpo-cache|wflogs|updraft|ai1wm-backups|webp-express|gallery`

func ReaderName(domain string) string {
	return readerPrefix + strings.TrimPrefix(Name(domain), Prefix)
}

func Add(name string) error {
	if _, ok := LookupRunner(name); ok {
		return nil
	}
	if out, err := exec.Command("useradd", "--system", "--user-group", "--no-create-home", "--home-dir", "/nonexistent", "--shell", "/usr/sbin/nologin", name).CombinedOutput(); err != nil {
		return fmt.Errorf("the website's user could not be made: %w", system.CommandError(out, err))
	}
	return nil
}

func Drop(name string) {
	if _, ok := LookupRunner(name); ok {
		_ = exec.Command("pkill", "-KILL", "-u", name).Run()
		_ = exec.Command("userdel", name).Run()
	}
}

// OnCrash is told about a panic in file work. The panel sets it.
var OnCrash = func(where string, p any) {}

const Prefix = "hqs-"

var WebRoot = system.Env("WEB_ROOT", "/var/www")

// Top returns the folder of the website that path is in, directly in the web
// root, or "" for a path outside.
func Top(path string) string { return TopFolder(WebRoot, path) }

func TopFolder(root, path string) string {
	root = filepath.Clean(root)
	rel, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return ""
	}
	return filepath.Join(root, strings.SplitN(rel, string(os.PathSeparator), 2)[0])
}

func Name(domain string) string {
	sum := sha256.Sum256([]byte(domain))
	return Prefix + hex.EncodeToString(sum[:])[:12]
}

// MaxDepth is far more than any website needs. Every level costs an open folder.
const MaxDepth = 200

var ErrNoWebUser = errors.New("the www-data user is missing on this server")

// Owner gives another path the owner of this folder.
func (d *Dir) Owner() func(string) { return OwnerOf(d.Path + "/.") }
