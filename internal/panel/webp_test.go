package panel

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSmallerPicturesInNginx(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	m := SiteMeta{Domain: "one.com", Root: root, PHPVersion: "8.4"}
	if s := a.renderSite(m, false, false); strings.Contains(s, "hostq_webp") {
		t.Error("on without being asked")
	}
	m.WebP = true
	s := a.renderSite(m, true, false)
	for _, want := range []string{`if (!-f $request_filename) { set $hostq_webp ""; }`, `if ($http_cf_ray)`, "try_files $uri$hostq_webp @hostq_picture;", "add_header Vary Accept;"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Index(s, "@hostq_picture") > strings.Index(s, webpPlainLocation) || strings.Count(s, "{") != strings.Count(s, "}") {
		t.Error("the plain rule for pictures comes first")
	}
	put(t, a.ownRulesPath("one.com"), "location /files/ { expires 1h; }\n")
	if s = a.renderSite(m, false, false); strings.Contains(s, "hostq_webp") || a.webpFits(m) {
		t.Error("own rules for files do not win")
	}
	_ = os.Remove(a.ownRulesPath("one.com"))
	if !a.webpFits(m) {
		t.Error("does not come back")
	}
	m.Root = "/srv/elsewhere"
	if s = a.renderSite(m, false, false); strings.Contains(s, "hostq_webp") || a.webpFits(m) {
		t.Error("copies outside the website's folder")
	}
}

func TestSmallerPicturesReport(t *testing.T) {
	u, err := parseWebP("ok 3 1000000 400000 2")
	if err != nil || u.Files != 3 || u.Saved != 60 || u.Left != 2 {
		t.Error(u, err)
	}
	for _, bad := range []string{"", "nogd", "nodir", "PHP Fatal error"} {
		if _, err := parseWebP(bad); err == nil {
			t.Error("no error for", bad)
		}
	}
	if u, err = parseWebP("ok 0 0 0 0"); err != nil || u.Saved != 0 {
		t.Error(u, err)
	}
}

func TestWebPScriptIsValidPHP(t *testing.T) {
	php, err := exec.LookPath("php")
	if err != nil {
		t.Skip("no PHP here; checked on the test server")
	}
	f := filepath.Join(t.TempDir(), "x.php")
	if err := os.WriteFile(f, []byte("<?php"+webpScript), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(php, "-l", f).CombinedOutput(); err != nil {
		t.Error(string(out))
	}
}
