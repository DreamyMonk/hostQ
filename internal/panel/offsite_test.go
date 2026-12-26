package panel

import (
	"strings"
	"testing"
)

func TestINISectionsPreserveOtherRemotes(t *testing.T) {
	conf := "[hq_a]\ntype = drive\ntoken = {\"access_token\":\"refreshed-by-rclone\"}\n\n[hq_b]\ntype = s3\n"
	out := setINISection(conf, "hq_c", map[string]string{"type": "s3", "access_key_id": "AKIAEXAMPLE1"})
	if !strings.Contains(out, `refreshed-by-rclone`) || !strings.Contains(out, "[hq_b]") || !strings.Contains(out, "access_key_id = AKIAEXAMPLE1") {
		t.Fatalf("add lost data:\n%s", out)
	}
	out = setINISection(out, "hq_b", map[string]string{"type": "s3", "region": "auto"})
	if strings.Count(out, "[hq_b]") != 1 || !strings.Contains(out, "region = auto") {
		t.Fatalf("replace failed:\n%s", out)
	}
	out = removeINISection(out, "hq_a")
	if strings.Contains(out, "hq_a") || !strings.Contains(out, "[hq_c]") {
		t.Fatalf("remove failed:\n%s", out)
	}
}

func TestBuildRemoteR2(t *testing.T) {
	d, kv, err := buildRemote(DestInput{Type: "r2", Name: "Offsite R2", AccessKey: "abcdef0123456789", SecretKey: "secretSECRET0123456789/+=", Bucket: "site-backups", AccountID: "0123456789abcdef0123456789ABCDEF"}, "id1")
	if err != nil {
		t.Fatal(err)
	}
	if kv["provider"] != "Cloudflare" || kv["endpoint"] != "https://0123456789abcdef0123456789abcdef.r2.cloudflarestorage.com" || kv["region"] != "auto" {
		t.Fatalf("bad R2 section: %v", kv)
	}
	if d.Folder != "hostq-backups" || d.basePath() != "hq_id1:site-backups/hostq-backups" || d.sitePath("example.com") != "hq_id1:site-backups/hostq-backups/example.com" {
		t.Fatalf("bad paths: %q %q", d.basePath(), d.sitePath("example.com"))
	}
	if strings.Contains(d.Endpoint, "secret") {
		t.Fatal("secret leaked into stored record")
	}
}

func TestBuildRemoteS3CompatibleAndValidation(t *testing.T) {
	_, kv, err := buildRemote(DestInput{Type: "s3", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "bk", Endpoint: "https://s3.wasabisys.com"}, "x")
	if err == nil {
		t.Fatal("2-char bucket should be rejected")
	}
	_, kv, err = buildRemote(DestInput{Type: "s3", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket", Endpoint: "https://s3.wasabisys.com"}, "x")
	if err != nil || kv["provider"] != "Other" || kv["endpoint"] != "https://s3.wasabisys.com" || kv["region"] != "us-east-1" {
		t.Fatalf("s3-compatible: %v %v", kv, err)
	}
	bad := []DestInput{
		{Type: "s3", AccessKey: "AKIAEXAMPLE123\nx = y", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket"}, // config injection
		{Type: "s3", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket", Folder: "../etc"},
		{Type: "s3", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket", Endpoint: "http://plain.example.com"},
		{Type: "r2", AccessKey: "AKIAEXAMPLE123", SecretKey: "abcdefghij1234567890", Bucket: "my-bucket", AccountID: "nothex"},
		{Type: "ftp"},
	}
	for i, in := range bad {
		if _, _, err := buildRemote(in, "x"); err == nil {
			t.Errorf("case %d should fail: %+v", i, in)
		}
	}
}

func TestBuildRemoteOAuth(t *testing.T) {
	pasted := "Paste the following into your remote machine --->\n{\"access_token\":\"ya29.x\",\"token_type\":\"Bearer\",\n \"refresh_token\":\"1//r\",\"expiry\":\"2026-12-12T21:00:00Z\"}\n<---End paste"
	d, kv, err := buildRemote(DestInput{Type: "gdrive", Token: pasted}, "g1")
	if err != nil {
		t.Fatal(err)
	}
	if kv["type"] != "drive" || strings.Contains(kv["token"], "\n") || !strings.HasPrefix(kv["token"], "{") {
		t.Fatalf("bad drive section: %v", kv)
	}
	if d.basePath() != "hq_g1:hostq-backups" {
		t.Fatalf("drive base: %s", d.basePath())
	}
	if _, _, err := buildRemote(DestInput{Type: "gdrive", Token: `{"access_token":"only"}`}, "g2"); err == nil {
		t.Fatal("token without refresh_token must be rejected")
	}

	orig := oneDriveLookup
	defer func() { oneDriveLookup = orig }()
	oneDriveLookup = func(access string) (string, string, error) {
		if access != "ya29.x" {
			t.Fatalf("lookup got %q", access)
		}
		return "b!abc", "personal", nil
	}
	_, kv, err = buildRemote(DestInput{Type: "onedrive", Token: pasted, Folder: "Backups/hostQ"}, "o1")
	if err != nil || kv["drive_id"] != "b!abc" || kv["drive_type"] != "personal" || kv["type"] != "onedrive" {
		t.Fatalf("onedrive: %v %v", kv, err)
	}
}

func TestBackupNamePattern(t *testing.T) {
	if !reBackupName.MatchString("example.com-2026-12-12-031500.zip") {
		t.Fatal("valid name rejected")
	}
	for _, n := range []string{"../x.zip", "example.com-2026-12-12-031500.zip/../../etc", "x.sh"} {
		if reBackupName.MatchString(n) {
			t.Fatalf("%q should be rejected", n)
		}
	}
}
