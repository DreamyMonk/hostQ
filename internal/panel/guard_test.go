package panel

import (
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestProgramsInUploadsAreBlocked(t *testing.T) {
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs"}
	pattern := func(m SiteMeta) *regexp.Regexp {
		return regexp.MustCompile("(?i)" + system.FirstMatch(guardRules(m, WebRules{}, ""), `location ~\* "([^"]+)" \{ deny all; \}`))
	}
	locked, laravel := m, m
	locked.Locked, laravel.Root = true, "/var/www/one.com/htdocs/public"
	for _, c := range []struct {
		m    SiteMeta
		uri  string
		want bool
	}{
		{m, "/wp-content/uploads/2026/12/x.php", true},
		{m, "/blog/wp-content/uploads/x.PHP7", true},
		{m, "/wp-content/uploads/x.phtml", true},
		{m, "/wp-content/uploads/x.php/a.jpg", true},
		{m, "/wp-content/uploads/a.jpg", false},
		{m, "/wp-content/uploads/php/manual.pdf", false},
		{m, "/wp-content/plugins/uploads/x.php", false},
		{m, "/wp-content/cache/x.php", false},
		{locked, "/wp-content/cache/x.php", true},
		{m, "/storage/x.php", false},
		{laravel, "/storage/x.php", true},
		{laravel, "/index.php", false},
		{m, "/wp-login.php", false},
	} {
		if pattern(c.m).MatchString(c.uri) != c.want {
			t.Errorf("%s: not %v", c.uri, c.want)
		}
	}
	if s := guardRules(m, WebRules{UploadPHP: true}, ""); s != "" {
		t.Error("the switch does nothing:", s)
	}
	if s := guardRules(locked, WebRules{UploadPHP: true}, ""); s == "" {
		t.Error("a locked website may run what it saved")
	}
}

func TestWordPressLoginLimit(t *testing.T) {
	old := loginLimitPath
	defer func() { loginLimitPath = old }()
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4"}
	loginLimitPath = filepath.Join(t.TempDir(), "limit.conf")
	if strings.Contains(a.renderSite(m, false, false), "limit_req") {
		t.Error("names a zone that does not exist")
	}
	put(t, loginLimitPath, loginLimitConf)
	if s := a.renderSite(m, false, false); strings.Count(s, loginRules) != 1 || strings.Index(s, "limit_req") > strings.Index(s, "location / {") {
		t.Error("no limit")
	}
	if strings.Contains(guardRules(m, WebRules{FreeLogins: true}, "")+guardRules(m, WebRules{}, "limit_req_status 503;"), "limit_req") {
		t.Error("cannot be turned off")
	}
}

func TestProtectionSwitches(t *testing.T) {
	r := func(v url.Values) WebRules {
		req := httptest.NewRequest("POST", "/", strings.NewReader(v.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := WebRules{}
		if _, err := changeWebRules(&w, req, "web-save"); err != nil {
			t.Fatal(err)
		}
		return w
	}
	if w := r(url.Values{"guarduploads": {"1"}, "guardlogins": {"1"}}); w.UploadPHP || w.FreeLogins {
		t.Error("on is off", w)
	}
	if w := r(url.Values{}); !w.UploadPHP || !w.FreeLogins {
		t.Error("off is on", w)
	}
}

func TestPoolProtections(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", PHPVersion: "8.4", User: siteuser.Name("one.com")}
	plain := a.poolFor(m)
	if strings.Contains(plain, "disable_functions") || !strings.Contains(plain, "\nuser = "+m.User+"\n") {
		t.Error(plain)
	}
	m.NoPrograms, m.Locked = true, true
	s, reader := a.poolFor(m), siteuser.ReaderName("one.com")
	if !strings.Contains(s, "\nuser = "+reader+"\ngroup = "+reader+"\nlisten = "+phpSocket("8.4", m.User)+"\n") || !strings.HasSuffix(s, noProgramsLine) {
		t.Error(s)
	}
	if reader == m.User || !strings.HasPrefix(reader, "hqr-") || len(reader) > 31 {
		t.Error(reader)
	}
}

func TestLockCodeNeedsWordPressAndItsOwnUser(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	addTestSite(t, a, SiteMeta{Domain: "one.com", Root: root})
	site, _ := a.findSite("one.com")
	if err := a.setLock(site, true); err == nil || !strings.Contains(err.Error(), "WordPress") {
		t.Error(err)
	}
	if a.setPrograms(site, true) == nil {
		t.Error("a shared pool cannot be changed for one website")
	}
	put(t, filepath.Join(root, "wp-load.php"), "<?php")
	put(t, filepath.Join(root, "wp-config.php"), "<?php")
	if err := a.setLock(site, true); err == nil || !strings.Contains(err.Error(), "own user") {
		t.Error(err)
	}
	if m, _ := a.loadSiteMeta("one.com"); m.Locked {
		t.Error("counts as locked")
	}
	for _, dir := range []string{"wp-content/uploads", "sub/wp-content/cache", "htdocs/wp-content/uploads"} {
		if !siteuser.OpenFolderRe.MatchString(dir) {
			t.Error(dir, "is closed")
		}
	}
	for _, dir := range []string{"wp-content", "wp-content/plugins", "wp-content/plugins/uploads", "xwp-content/uploads", "wp-content/uploads2"} {
		if siteuser.OpenFolderRe.MatchString(dir) {
			t.Error(dir, "is open")
		}
	}
}

func TestApacheUploadsCannotMakePrograms(t *testing.T) {
	conf := renderApacheVhost(apacheBackendAddr, "one.com", "www.one.com", "/var/www/one.com/htdocs", "/run/x.sock")
	s := guardApache(conf, "/var/www/one.com/htdocs")
	if !strings.Contains(s, `<Directory "/var/www/one.com/htdocs/wp-content/uploads">`) || strings.Count(s, "<FilesMatch") != 1 {
		t.Error(s)
	}
	if guardApache(conf, "") != conf || guardApache(conf, "/a\"b") != conf {
		t.Error("a strange folder is written")
	}
}
