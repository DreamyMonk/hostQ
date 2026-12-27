package system

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// PathTaken also counts a link that leads nowhere, unlike FileExists.
func PathTaken(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func WriteStream(dst string, in io.Reader, mode os.FileMode) error {
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	return err
}

func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	return WriteStream(dst, in, 0644)
}

// WriteFileAtomic writes data to a sibling temp file, fsyncs it, and renames it
// over path. rename(2) is atomic on the same filesystem, so a concurrent reader
// (or Nginx) sees either the complete old file or the complete new one — never
// a half-written or truncated file.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".hostq-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	// Best-effort cleanup if we bail before the rename.
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func FileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func Env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
