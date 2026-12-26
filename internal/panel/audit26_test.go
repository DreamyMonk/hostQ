package panel

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTheRightPasswordAloneIsNoSession(t *testing.T) {
	a := updateTestApp(t)
	step := a.stepCookie(time.Now(), "", a.adminTag())
	parts := strings.Split(step.Value, ".")
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(step)
	if _, ok := a.passwordWasRight(r, &Account{Username: "admin", TOTPSecret: "A"}, time.Now()); !ok {
		t.Fatal("the cookie does not work for its own purpose")
	}
	for _, payload := range []string{"step:" + parts[0] + ":" + a.adminTag(), "step:only the password was right:" + parts[0] + ":" + a.adminTag()} {
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(&http.Cookie{Name: "hostq_session", Value: base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + parts[1]})
		if a.verifySession(r) {
			t.Error("the second step can be skipped")
		}
	}
}

func TestWrongCodesAreCountedForAllAddresses(t *testing.T) {
	var s twoStepState
	now := time.Now()
	for i := 0; i < wrongCodesMax; i++ {
		if s.tooMany(now) {
			t.Fatalf("refused after %d wrong codes", i)
		}
		s.wrong(now)
	}
	if !s.tooMany(now) || s.tooMany(now.Add(time.Hour)) {
		t.Error("the limit must hold for an hour")
	}
	l := &loginLimiter{seen: map[string]loginCount{}}
	for i := 0; i < loginTries; i++ {
		l.try("203.0.113.7", now)
	}
	if !l.firstRefusal("203.0.113.7") || l.firstRefusal("203.0.113.7") {
		t.Error("a refusal belongs into the activity log once")
	}
}

func TestLinksStayInTheirWebsite(t *testing.T) {
	a := siteTestApp(t)
	one, two := filepath.Join(a.cfg.WebRoot, "one.com"), filepath.Join(a.cfg.WebRoot, "two.com")
	put(t, filepath.Join(one, "htdocs", "index.php"), "1")
	put(t, filepath.Join(two, "htdocs", "index.php"), "2")
	for name, to := range map[string]string{"other": filepath.Join(two, "htdocs"), "all": a.cfg.WebRoot, "own": filepath.Join(one, "htdocs")} {
		if err := os.Symlink(to, filepath.Join(one, name)); err != nil {
			t.Skip("links need extra rights here: ", err)
		}
		_, err := a.realPath(filepath.Join(one, name))
		if (err == nil) != (name == "own") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := a.pinFolder(filepath.Join(one, "other", "new")); err == nil || fileExists(filepath.Join(two, "htdocs", "new")) {
		t.Error("a folder was made in the other website")
	}
}

func TestSettingsFilesAreNoWebsites(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	for _, d := range []string{"one.com.web", "one.com.aliases", "free.com.dbs", "one.com.PREV"} {
		if a.checkNewSite(d) == nil {
			t.Errorf("%s could be added", d)
		}
	}
	for _, d := range []string{"example.web", "aliases.com", "web.one.net"} {
		if err := a.checkNewSite(d); err != nil {
			t.Errorf("%s: %v", d, err)
		}
	}
	// A website that an older release let somebody add keeps its record.
	addTestSite(t, a, SiteMeta{Domain: "one.com.web", User: siteUserName("one.com.web")})
	if a.saveWebRules("one.com", WebRules{Headers: true}) == nil {
		t.Error("the record of another website was replaced")
	}
	if m, ok := a.loadSiteMeta("one.com.web"); !ok || m.User == "" {
		t.Error("the website lost its user")
	}
	put(t, a.siteMetaPath("one.com"), `{"headers":true}`)
	if err := a.writeNginxSite("one.com", "/var/www/one.com/htdocs", false, "8.3"); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Errorf("a damaged record: %v", err)
	}
}

func TestSlowExpressionsAreRefused(t *testing.T) {
	for _, s := range []string{`a*a*[bc]`, `^a*a*` + strings.Repeat("a", 250) + "b", `(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)b`,
		`a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?b`, `x|a*a*b`, `^x|a*a*b`, `a{1,900}a{1,900}b`, `[^/]*[^/]*/`, `.*.*x.*.*y.*.*zzzzzzzzz`, `/(.*)/x`, `^a*a*` + strings.Repeat("a", 50) + "b"} {
		if _, err := buildNginxRules(`if ($args ~ "` + s + `") { return 403; }`); err == nil {
			t.Errorf("%.60s: accepted, cost %g", s, expressionCost(s))
		}
	}
	for _, s := range []string{`^/(.*)/(.*)/(.*)$`, `/shop/(.*)/index`, `^/([^/]+)/([^/]+)/([^/]+)/?$`, `/([^/]+)/([^/]+)/([^/]+)/$`, `(.*)\.php$`, `\.(jpg|jpeg|png|gif|webp|svg|ico|css|js|woff|woff2)$`,
		`^/(en|de|fr|es|it)/(.*)$`, `(ahrefs|semrush|mj12bot|dotbot|petalbot)`, `^https?://([a-z0-9-]+)\.example\.com`, `(?i)^/old/(.+)$`, `^/product-([0-9]+)-(.*)\.html$`, `^/[0-9]{4}/[0-9]{2}/(.+)$`} {
		if _, err := buildNginxRules(`if ($request_uri ~ "` + s + `") { return 403; }`); err != nil {
			t.Errorf("%s: %v, cost %g", s, err, expressionCost(s))
		}
	}
	for in, ok := range map[string]bool{`/x?/$arg_f =404`: false, `/x? /y`: false, `/a.html /b.html?$args`: true, `$uri /index.php?q=$uri&$args`: true} {
		if _, err := buildNginxRules("location /x/ { try_files " + in + "; }"); (err == nil) != ok {
			t.Errorf("try_files %s: %v", in, err)
		}
	}
}

func TestOldRulesAreCheckedAgain(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	addTestSite(t, a, SiteMeta{Domain: "two.com"})
	put(t, a.webRulesPath("one.com"), `{"rules":"location /x/ { try_files /x?/$arg_f =404; }"}`)
	put(t, a.ownRulesPath("one.com"), "location /x/ { }\n")
	if err := a.saveWebRules("two.com", WebRules{Rules: "expires 1d;"}); err != nil {
		t.Fatal(err)
	}
	a.recheckRules()
	if s := text(a.ownRulesPath("one.com")); strings.Contains(s, "location /x/") || !strings.HasPrefix(s, "#") || strings.Count(s, "\n") != 1 {
		t.Errorf("still on: %s", s)
	}
	if a.loadWebRules("one.com").Rules == "" || !strings.Contains(text(a.ownRulesPath("two.com")), "expires 1d;") {
		t.Error("something else was changed")
	}
}

func TestOutputOfAWebsiteIsLimited(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs sh")
	}
	dir := t.TempDir()
	cmd, cancel, _ := webCommand(20*time.Second, dir, "sh", "-c", "head -c 9000000 /dev/zero; echo late >&2")
	defer cancel()
	if out, err := siteOutput(cmd, true); err != nil || len(out) != outputMax {
		t.Errorf("%d bytes, %v", len(out), err)
	}
	cmd, cancel, _ = webCommand(20*time.Second, dir, "sh", "-c", "setsid sleep 15 & echo done")
	defer cancel()
	began := time.Now()
	if out, err := siteOutput(cmd, false); err != nil || string(out) != "done\n" || time.Since(began) > 10*time.Second {
		t.Errorf("%q, %v after %s", out, err, time.Since(began))
	}
}

func TestNginxChecksThePanel(t *testing.T) {
	a := updateTestApp(t)
	if _, err := (&panelCert{dir: a.cfg.DataDir}).get(nil); err != nil {
		t.Fatal(err)
	}
	c := a.panelProxyVhost("panel.example.com", false, false)
	for _, want := range []string{"proxy_pass https://127.0.0.1:", "proxy_ssl_verify on;", "proxy_ssl_trusted_certificate ", a.panelPrint()} {
		if want == "" || !strings.Contains(c, want) {
			t.Errorf("no %q", want)
		}
	}
	// The visitor's side counts, not that Nginx speaks HTTPS with the panel.
	for proto, want := range map[string]bool{"http": false, "https": true, "": true} {
		r := httptest.NewRequest("GET", "https://panel.example.com/", nil)
		r.RemoteAddr = "127.0.0.1:5000"
		r.Header.Set("X-Forwarded-Proto", proto)
		if isHTTPS(r) != want {
			t.Errorf("%q: %v", proto, !want)
		}
	}
}
