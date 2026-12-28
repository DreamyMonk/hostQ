package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRockyApacheSettings(t *testing.T) {
	dir := t.TempDir()
	conf := filepath.Join(dir, "conf", "httpd.conf")
	put(t, conf, "Listen 80\nUser apache\nIncludeOptional conf.d/*.conf\n")
	for i := 0; i < 2; i++ { // the second time must not lose the first version
		if err := prepareRockyApache(dir); err != nil {
			t.Fatal(err)
		}
	}
	now, _ := os.ReadFile(conf)
	old, _ := os.ReadFile(conf + ".hostq-orig")
	if !strings.Contains(string(old), "User apache") || listensPublicly(string(now)) {
		t.Errorf("old: %q", old)
	}
	for _, want := range []string{"\nUser nginx\n", "Include ports.conf", "sites-enabled/*.conf", "Define APACHE_LOG_DIR"} {
		if !strings.Contains(string(now), want) {
			t.Errorf("%q is missing", want)
		}
	}
	for _, no := range []string{"Include conf.d", "IncludeOptional conf.d", "mod_info", "mod_status", "mod_proxy_http"} {
		if strings.Contains(string(now), no) {
			t.Errorf("%q should not be used", no)
		}
	}
}

func TestLinkApacheSite(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "sites-available", "a.com.conf"), "x")
	_ = os.MkdirAll(filepath.Join(dir, "sites-enabled"), 0755)
	link := filepath.Join(dir, "sites-enabled", "a.com.conf")
	for i := 0; i < 2; i++ {
		if err := linkApacheSite(dir, "a.com.conf", true); err != nil {
			t.Skip(err) // Windows without the right to make links
		}
	}
	if data, err := os.ReadFile(link); err != nil || string(data) != "x" {
		t.Error(err)
	}
	if err := linkApacheSite(dir, "a.com.conf", false); err != nil {
		t.Error(err)
	}
	if err := linkApacheSite(dir, "a.com.conf", false); err != nil {
		t.Error("twice:", err)
	}
	if _, err := os.Lstat(link); err == nil {
		t.Error("still there")
	}
}
