package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSeparatedWebsiteUsesItsOwnPHP(t *testing.T) {
	a := updateTestApp(t)
	user := siteUserName("one.example")
	if len(user) > 32 || user == siteUserName("two.example") || !strings.HasPrefix(user, siteUserPrefix) {
		t.Fatalf("bad user name %q", user)
	}
	m := SiteMeta{Domain: "one.example", Root: "/var/www/one.example/htdocs", PHPVersion: "8.3"}
	if conf := a.renderSite(m, false, false); !strings.Contains(conf, "fastcgi_pass unix:/run/php/php8.3-fpm.sock;") {
		t.Error("a normal website uses the shared PHP")
	}
	m.User = user
	sock := "/run/php/" + user + "-8.3.sock"
	if conf := a.renderSite(m, false, false); !strings.Contains(conf, "fastcgi_pass unix:"+sock+";") {
		t.Error("Nginx must use the website's own PHP")
	}
	pool := poolConf(m.Domain, m.PHPVersion, m.User)
	for _, want := range []string{"user = " + user + "\n", "listen = " + sock + "\n", "listen.owner = www-data\n", "listen.mode = 0660\n", "pm = ondemand\n"} {
		if !strings.Contains(pool, want) {
			t.Errorf("no %q in the pool", want)
		}
	}
	m.User = "root"
	if err := a.ensurePool(m); err == nil {
		t.Error("only the website's own user may be used")
	}
}

func TestSiteTop(t *testing.T) {
	old := webRootDir
	webRootDir = filepath.FromSlash("/var/www")
	defer func() { webRootDir = old }()
	for in, want := range map[string]string{
		"/var/www/one.example/htdocs/a": "/var/www/one.example", "/var/www/one.example": "/var/www/one.example",
		"/var/www": "", "/": "", "/var/www2/x": "", "/var/www/../etc": "",
	} {
		if got := siteTop(filepath.FromSlash(in)); got != filepath.FromSlash(want) {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
