package remote

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestINISectionsPreserveOtherRemotes(t *testing.T) {
	conf := "[hq_a]\ntype = drive\ntoken = {\"access_token\":\"refreshed-by-rclone\"}\n\n[hq_b]\ntype = s3\n"
	out := SetINISection(conf, "hq_c", map[string]string{"type": "s3", "access_key_id": "AKIAEXAMPLE1"})
	if !strings.Contains(out, `refreshed-by-rclone`) || !strings.Contains(out, "[hq_b]") || !strings.Contains(out, "access_key_id = AKIAEXAMPLE1") {
		t.Fatalf("add lost data:\n%s", out)
	}
	out = SetINISection(out, "hq_b", map[string]string{"type": "s3", "region": "auto"})
	if strings.Count(out, "[hq_b]") != 1 || !strings.Contains(out, "region = auto") {
		t.Fatalf("replace failed:\n%s", out)
	}
	out = RemoveINISection(out, "hq_a")
	if strings.Contains(out, "hq_a") || !strings.Contains(out, "[hq_c]") {
		t.Fatalf("remove failed:\n%s", out)
	}
}

func TestBuildRemoteR2(t *testing.T) {
	d, kv, err := Build(Input{Type: "r2", Name: "Offsite R2", AccessKey: "abcdef0123456789", SecretKey: "secretSECRET0123456789/+=", Bucket: "site-backups", AccountID: "0123456789abcdef0123456789ABCDEF"}, "id1")
	if err != nil {
		t.Fatal(err)
	}
	if kv["provider"] != "Cloudflare" || kv["endpoint"] != "https://0123456789abcdef0123456789abcdef.r2.cloudflarestorage.com" || kv["region"] != "auto" {
		t.Fatalf("bad R2 section: %v", kv)
	}
	if d.Folder != "hostq-backups" || d.BasePath() != "hq_id1:site-backups/hostq-backups" || d.SitePath("example.com") != "hq_id1:site-backups/hostq-backups/example.com" {
		t.Fatalf("bad paths: %q %q", d.BasePath(), d.SitePath("example.com"))
	}
	if strings.Contains(d.Endpoint, "secret") {
		t.Fatal("secret leaked into stored record")
	}
}

func TestBuildRemoteS3CompatibleAndValidation(t *testing.T) {
	_, kv, err := Build(Input{Type: "s3", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "bk", Endpoint: "https://s3.wasabisys.com"}, "x")
	if err == nil {
		t.Fatal("2-char bucket should be rejected")
	}
	_, kv, err = Build(Input{Type: "s3", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket", Endpoint: "https://s3.wasabisys.com"}, "x")
	if err != nil || kv["provider"] != "Other" || kv["endpoint"] != "https://s3.wasabisys.com" || kv["region"] != "us-east-1" {
		t.Fatalf("s3-compatible: %v %v", kv, err)
	}
	bad := []Input{
		{Type: "s3", AccessKey: "AKIAEXAMPLE123\nx = y", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket"}, // config injection
		{Type: "s3", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket", Folder: "../etc"},
		{Type: "s3", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket", Endpoint: "http://plain.example.com"},
		{Type: "r2", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket", AccountID: "nothex"},
		{Type: "ftp"},
	}
	for i, in := range bad {
		if _, _, err := Build(in, "x"); err == nil {
			t.Errorf("case %d should fail: %+v", i, in)
		}
	}
}

func TestBuildRemoteOAuth(t *testing.T) {
	pasted := "Paste the following into your remote machine --->\n{\"access_token\":\"ya29.x\",\"token_type\":\"Bearer\",\n \"refresh_token\":\"1//r\",\"expiry\":\"2026-12-12T21:00:00Z\"}\n<---End paste"
	d, kv, err := Build(Input{Type: "gdrive", Token: pasted}, "g1")
	if err != nil {
		t.Fatal(err)
	}
	if kv["type"] != "drive" || strings.Contains(kv["token"], "\n") || !strings.HasPrefix(kv["token"], "{") {
		t.Fatalf("bad drive section: %v", kv)
	}
	if d.BasePath() != "hq_g1:hostq-backups" {
		t.Fatalf("drive base: %s", d.BasePath())
	}
	if _, _, err := Build(Input{Type: "gdrive", Token: `{"access_token":"only"}`}, "g2"); err == nil {
		t.Fatal("token without refresh_token must be rejected")
	}

	orig := OneDriveLookup
	defer func() { OneDriveLookup = orig }()
	OneDriveLookup = func(access string) (string, string, error) {
		if access != "ya29.x" {
			t.Fatalf("lookup got %q", access)
		}
		return "b!abc", "personal", nil
	}
	_, kv, err = Build(Input{Type: "onedrive", Token: pasted, Folder: "Backups/hostQ"}, "o1")
	if err != nil || kv["drive_id"] != "b!abc" || kv["drive_type"] != "personal" || kv["type"] != "onedrive" {
		t.Fatalf("onedrive: %v %v", kv, err)
	}
}

func TestBackupNamePattern(t *testing.T) {
	if !BackupNameRe.MatchString("example.com-2026-12-12-031500.zip") {
		t.Fatal("valid name rejected")
	}
	for _, n := range []string{"../x.zip", "example.com-2026-12-12-031500.zip/../../etc", "x.sh"} {
		if BackupNameRe.MatchString(n) {
			t.Fatalf("%q should be rejected", n)
		}
	}
}

func TestRcloneTooOld(t *testing.T) {
	for version, want := range map[string]bool{
		"rclone v1.53.3-DEV": true, "rclone v1.58.1": true, "rclone v1.59.0": false, "rclone v1.60.1-DEV": false,
		"rclone v1.76.1": false, "rclone v2.0.0": false, "": false, "command not found": false,
	} {
		if RcloneTooOld(version) != want {
			t.Errorf("%q: %v", version, !want)
		}
	}
	if RcloneTooOld("rclone v" + RcloneRelease) {
		t.Error("the release that hostQ installs is too old itself")
	}
}

func text(path string) string {
	data, _ := os.ReadFile(path)
	return string(data)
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
		if err := FetchChecked(server.URL+c.page, c.sum, path); err == nil || !strings.Contains(err.Error(), c.say) || system.PathTaken(path) {
			t.Errorf("%s: %v, file kept: %v", c.page, err, system.PathTaken(path))
		}
	}
	if err := FetchChecked(server.URL+"/good", good, path); err != nil || text(path) != "package" {
		t.Error(err)
	}
}
