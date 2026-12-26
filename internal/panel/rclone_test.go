package panel

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestRcloneTooOld(t *testing.T) {
	for version, want := range map[string]bool{
		"rclone v1.53.3-DEV": true, "rclone v1.58.1": true, "rclone v1.59.0": false, "rclone v1.60.1-DEV": false,
		"rclone v1.76.1": false, "rclone v2.0.0": false, "": false, "command not found": false,
	} {
		if rcloneTooOld(version) != want {
			t.Errorf("%q: %v", version, !want)
		}
	}
	if rcloneTooOld("rclone v" + rcloneRelease) {
		t.Error("the release that hostQ installs is too old itself")
	}
}

func TestDownloadIsChecked(t *testing.T) {
	body := []byte("package")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/good" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	defer server.Close()
	sum := sha256.Sum256(body)
	good, path := hex.EncodeToString(sum[:]), filepath.Join(t.TempDir(), "x.deb")
	for _, c := range []struct{ page, sum, say string }{{"/good", strings.Repeat("0", 64), "checksum"}, {"/gone", good, "404"}} {
		if err := fetchChecked(server.URL+c.page, c.sum, path); err == nil || !strings.Contains(err.Error(), c.say) || system.PathTaken(path) {
			t.Errorf("%s: %v, file kept: %v", c.page, err, system.PathTaken(path))
		}
	}
	if err := fetchChecked(server.URL+"/good", good, path); err != nil || text(path) != "package" {
		t.Error(err)
	}
}

func TestOldRcloneIsOfferedAnUpdate(t *testing.T) {
	a := updateTestApp(t)
	for version, want := range map[string]bool{"rclone v1.53.3-DEV": true, "rclone v1.60.1-DEV": false} {
		var page bytes.Buffer
		if err := a.tpl.ExecuteTemplate(&page, "backupstorage", map[string]any{"Rclone": true, "Version": version, "TooOld": rcloneTooOld(version)}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(page.String(), `value="rclone-update"`) != want || want && !strings.Contains(page.String(), "version "+rcloneRelease) {
			t.Errorf("%s: the button is shown: %v", version, !want)
		}
	}
}
