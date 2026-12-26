package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Ubuntu 22.04 has rclone 1.53. Cloudflare R2 needs 1.59 and answers older
// versions with "401 Unauthorized". Only such an old version is replaced, by the
// installer or when an administrator presses the button, never by itself. Newer
// Ubuntu versions keep their own package and its security updates.

const (
	rcloneRelease  = "1.76.1"
	rcloneMaxBytes = 100 << 20
)

// rcloneSums are the SHA-256 values that rclone.org and GitHub both publish for
// the packages of rcloneRelease.
var rcloneSums = map[string]string{
	"amd64": "4518e2fe43af85d241153f03e85e0fc16f52d89c07425fc500cfa23b8b59d108",
	"arm64": "9265560cfed1f2aad3f1db645cc807df1d635e7d0db276343f1f5d3dd94b9163",
}

var rcloneVersionRe = regexp.MustCompile(`(?m)^rclone v(\d+)\.(\d+)\S*`)

// rcloneVersion returns the first line of "rclone version", or "".
func rcloneVersion() string {
	out, _ := exec.Command("rclone", "version").Output()
	return rcloneVersionRe.FindString(string(out))
}

// rcloneTooOld is false when the version is not known.
func rcloneTooOld(version string) bool {
	m := rcloneVersionRe.FindStringSubmatch(version)
	if m == nil {
		return false
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return major < 1 || major == 1 && minor < 59
}

// updateRclone replaces an rclone that is too old and says what it did.
func (a *App) updateRclone() (string, error) {
	have := rcloneVersion()
	if have == "" {
		return "", errors.New("rclone is not installed. Install it on the Services page")
	}
	if !rcloneTooOld(have) {
		return have + " is new enough.", nil
	}
	sum := rcloneSums[runtime.GOARCH]
	if sum == "" {
		return "", fmt.Errorf("there is no tested rclone package for this processor (%s)", runtime.GOARCH)
	}
	dir, err := os.MkdirTemp("", "hostq-rclone-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	deb := filepath.Join(dir, "rclone.deb")
	url := fmt.Sprintf("https://downloads.rclone.org/v%s/rclone-v%s-linux-%s.deb", rcloneRelease, rcloneRelease, runtime.GOARCH)
	if err := fetchChecked(url, sum, deb); err != nil {
		return "", err
	}
	if out, err := aptInstall(deb); err != nil {
		return "", errors.New("the new rclone was not installed: " + system.Tail(string(out), 240))
	}
	now := rcloneVersion()
	if now == "" || rcloneTooOld(now) {
		return "", fmt.Errorf("rclone is still too old (%s)", now)
	}
	a.audit("rclone.update", "success", now)
	return now + " is installed. Cloudflare R2 works with it.", nil
}

// fetchChecked downloads a file and keeps it only if it is exactly the one that
// hostQ was tested with.
func fetchChecked(url, sum, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("the download failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("the download failed: the server answered %s", resp.Status)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, hash), io.LimitReader(resp.Body, rcloneMaxBytes))
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil && hex.EncodeToString(hash.Sum(nil)) != sum {
		err = errors.New("its checksum is wrong, so it was not used")
	}
	if err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("the download failed: %w", err)
	}
	return nil
}
