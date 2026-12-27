package remote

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
	"regexp"
	"strconv"
	"time"
)

func RcloneInstalled() bool {
	_, err := exec.LookPath("rclone")
	return err == nil
}

const RcloneRelease = "1.76.1"

const rcloneMaxBytes = 100 << 20

// RcloneSums are the SHA-256 values that rclone.org and GitHub both publish for
// the packages of rcloneRelease.
var RcloneSums = map[string]string{
	"amd64": "4518e2fe43af85d241153f03e85e0fc16f52d89c07425fc500cfa23b8b59d108",
	"arm64": "9265560cfed1f2aad3f1db645cc807df1d635e7d0db276343f1f5d3dd94b9163",
}

var rcloneVersionRe = regexp.MustCompile(`(?m)^rclone v(\d+)\.(\d+)\S*`)

// RcloneVersion returns the first line of "rclone version", or "".
func RcloneVersion() string {
	out, _ := exec.Command("rclone", "version").Output()
	return rcloneVersionRe.FindString(string(out))
}

// RcloneTooOld is false when the version is not known.
func RcloneTooOld(version string) bool {
	m := rcloneVersionRe.FindStringSubmatch(version)
	if m == nil {
		return false
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return major < 1 || major == 1 && minor < 59
}

// FetchChecked downloads a file and keeps it only if it is exactly the one that
// hostQ was tested with.
func FetchChecked(url, sum, path string) error {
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
