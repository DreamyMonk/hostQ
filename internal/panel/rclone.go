package panel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/DreamyMonk/hostQ/internal/remote"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Ubuntu 22.04 has rclone 1.53. Cloudflare R2 needs 1.59 and answers older
// versions with "401 Unauthorized". Only such an old version is replaced, by the
// installer or when an administrator presses the button, never by itself. Newer
// Ubuntu versions keep their own package and its security updates.

// updateRclone replaces an rclone that is too old and says what it did.
func (a *App) updateRclone() (string, error) {
	have := remote.RcloneVersion()
	if have == "" {
		return "", errors.New("rclone is not installed. Install it on the Services page")
	}
	if !remote.RcloneTooOld(have) {
		return have + " is new enough.", nil
	}
	sum := remote.RcloneSums[runtime.GOARCH]
	if sum == "" {
		return "", fmt.Errorf("there is no tested rclone package for this processor (%s)", runtime.GOARCH)
	}
	dir, err := os.MkdirTemp("", "hostq-rclone-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	deb := filepath.Join(dir, "rclone.deb")
	url := fmt.Sprintf("https://downloads.rclone.org/v%s/rclone-v%s-linux-%s.deb", remote.RcloneRelease, remote.RcloneRelease, runtime.GOARCH)
	if err := remote.FetchChecked(url, sum, deb); err != nil {
		return "", err
	}
	if out, err := aptInstall(deb); err != nil {
		return "", errors.New("the new rclone was not installed: " + system.Tail(string(out), 240))
	}
	now := remote.RcloneVersion()
	if now == "" || remote.RcloneTooOld(now) {
		return "", fmt.Errorf("rclone is still too old (%s)", now)
	}
	a.audit("rclone.update", "success", now)
	return now + " is installed. Cloudflare R2 works with it.", nil
}
