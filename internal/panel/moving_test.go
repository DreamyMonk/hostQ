package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/oldserver"
)

func TestSettingsGetTheNewDatabase(t *testing.T) {
	ch := dbChange{"old_db", "new_db", "old_user", "new_user", "p4ss"}
	wp := "<?php\ndefine( 'DB_NAME', 'old_db' );\r\ndefine('DB_USER', \"old_user\");\ndefine( \"DB_PASSWORD\", 'it\\'s' );\ndefine( 'DB_HOST', 'localhost' );\n"
	got, ok := swapDatabase(wp, ch)
	want := "<?php\ndefine( 'DB_NAME', 'new_db' );\r\ndefine('DB_USER', 'new_user');\ndefine( \"DB_PASSWORD\", 'p4ss' );\ndefine( 'DB_HOST', 'localhost' );\n"
	if !ok || got != want {
		t.Errorf("%v:\n%s", ok, got)
	}
	got, ok = swapDatabase("A=1\nDB_DATABASE=old_db\nDB_USERNAME=x\nDB_PASSWORD=\"y z\"\nREDIS_DB=2\n", ch)
	if !ok || got != "A=1\nDB_DATABASE=new_db\nDB_USERNAME=new_user\nDB_PASSWORD=p4ss\nREDIS_DB=2\n" {
		t.Errorf("%v:\n%s", ok, got)
	}
	if _, ok = swapDatabase("DB_DATABASE=another\n", ch); ok {
		t.Error("this file is about another database")
	}
}

// The old server may have been hacked: it must not reach more here than a customer.
func TestSettingsOfAStranger(t *testing.T) {
	keep, left := safePHPIni("; note\nmemory_limit=200M\nauto_prepend_file=/etc/passwd\nupload_max_filesize = 99G\ndisplay_errors=On\n")
	if keep != "memory_limit = 200M\ndisplay_errors = On\n" || len(left) != 2 {
		t.Errorf("%q, %q", keep, left)
	}
	for text, ok := range map[string]bool{
		"": true, `{"redirects":[{"from":"/a","to":"/b"}],"hsts":true}`: true, `{"blocked":["203.0.113.7"]}`: true,
		`{"redirects":[{"from":"/a; }","to":"/b"}]}`: false, `{"blocked":["1.2.3.4; allow all"]}`: false,
		`{"rules":"location /x { alias /etc/; }"}`: false, "no json": false,
	} {
		if _, got := safeWebRules(text); got != ok {
			t.Errorf("%s: %v", text, got)
		}
	}
	for name, taken := range map[string]bool{"mysql": true, "PhpMyAdmin": true, "shop": true, "Shop": true, "free": false} {
		if takenName(name, []string{"shop"}) != taken {
			t.Error(name)
		}
	}
}

func TestRightsOfMovedFiles(t *testing.T) {
	for old, want := range map[os.FileMode]os.FileMode{0644: 0644, 0640: 0644, 0600: 0600, 0777: 0775, 0750: 0755, 0000: 0400, 0664: 0664} {
		if got := movedMode(old); got != want {
			t.Errorf("%o became %o, not %o", old, got, want)
		}
	}
}

func TestACopyWaitsUntilItIsLive(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "mine.com"})
	for _, d := range []string{"mine.com", "left.com"} {
		put(t, filepath.Join(a.cfg.WebRoot, d, "htdocs", "index.html"), "x")
	}
	site := func(d, state string, ours bool) MoveSite {
		return MoveSite{Site: oldserver.Site{Domain: d, PHP: "8.1"}, State: state, Ours: ours}
	}
	if err := a.editMove(func(m *Move) {
		*m = Move{ID: "abc123", Address: "203.0.113.5", Port: 22, Connected: true, Busy: true, Until: time.Now(), Sites: []MoveSite{
			site("copied.com", moveCopied, true), site("live.com", moveLive, true), site("half.com", moveCopying, true), site("mine.com", "", false), site("left.com", "", false), site("new.com", "", false)}}
	}); err != nil {
		t.Fatal(err)
	}
	a = &App{cfg: a.cfg, cache: newMemCache(), tpl: a.tpl} // the panel was restarted
	for d, waits := range map[string]bool{"copied.com": true, "half.com": true, "live.com": false, "mine.com": false, "unknown.com": false} {
		if a.notLiveYet(d) != waits {
			t.Errorf("%s waits: %v", d, !waits)
		}
	}
	m := a.moveNow()
	if m.Busy || m.site("half.com").State != moveFailed {
		t.Errorf("nothing runs after a restart: %+v", m.site("half.com"))
	}
	for d, free := range map[string]bool{"new.com": true, "mine.com": false, "left.com": false} {
		if why := a.copyBlocked(*m.site(d)); (why == "") != free {
			t.Errorf("%s: %q", d, why)
		}
	}
	for _, d := range []string{"mine.com", "left.com", "live.com", "unknown.com"} {
		if a.copyWebsites([]string{d}) == nil {
			t.Errorf("%s was copied", d)
		}
	}
	if err := a.startMove("203.0.113.9", 22); err == nil {
		t.Error("two moves at a time")
	}

	w := httptest.NewRecorder()
	a.moving(w, httptest.NewRequest(http.MethodGet, "/move", nil))
	for _, want := range []string{"copied.com", "DNS is changed", "already has a website with this name", "Live here"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%q is not on the page", want)
		}
	}

	a.forgetMoved("copied.com")
	if a.notLiveYet("copied.com") {
		t.Error("the website was deleted here")
	}
	r := httptest.NewRequest(http.MethodPost, "/move", strings.NewReader(url.Values{"action": {"live"}, "domain": {"new.com"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	if a.moving(w, r); w.Header().Get(resultHeader) != "failed" {
		t.Error("a website that is not here cannot go live")
	}
}

func TestTasksUseThePHPOfHere(t *testing.T) {
	system := distro.Here
	t.Cleanup(func() { distro.Here = system })
	distro.Here = distro.RHEL
	for old, want := range map[string]string{
		"/usr/bin/php8.4 /a/php8.3.txt": "php84 /a/php8.3.txt", "cd /x && php7.4 a.php": "cd /x && php84 a.php", "php a.php": "php a.php", "php84": "php84",
	} {
		if got := phpOfHere(old, "8.4"); got != want {
			t.Errorf("%q became %q, not %q", old, got, want)
		}
	}
	if got := phpOfHere("php7.4 a", ""); got != "php7.4 a" {
		t.Error(got)
	}
}
