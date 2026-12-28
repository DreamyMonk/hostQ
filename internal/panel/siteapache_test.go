package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

func TestEveryApacheHasItsOwnAddress(t *testing.T) {
	seen := map[string]int{}
	for _, uid := range []int{1, 255, 256, 999, 65535, 65536, 1<<22 - 1} {
		at, err := siteApacheAddress(uid)
		if err != nil || !strings.HasPrefix(at, "127.") || !strings.HasSuffix(at, ":488") || seen[at] != 0 || !apacheListenRe.MatchString("Listen "+at) {
			t.Errorf("%d: %q, %v", uid, at, err)
		}
		seen[at] = uid
	}
	for _, uid := range []int{0, -1, 1 << 22} {
		if at, err := siteApacheAddress(uid); err == nil {
			t.Errorf("%d: %q", uid, at)
		}
	}
}

func TestSiteApacheSettings(t *testing.T) {
	old := tuneRoot
	tuneRoot = t.TempDir()
	defer func() { tuneRoot = old }()
	for _, m := range []string{"proxy_fcgi", "rewrite", "fcgid", "cgi", "cgid", "proxy_http"} {
		put(t, onServer("/mods/mod_"+m+".so"), "")
	}
	user := siteuser.Name("one.com")
	text := siteApacheText(user, "127.64.3.231:488", "/mods", renderApacheVhost("127.64.3.231:488", "one.com", "www.one.com", "/var/www/one.com/htdocs", "/run/php/x.sock"))
	for _, want := range []string{"\nUser " + user + "\nGroup " + user + "\n", "\nListen 127.64.3.231:488\n", "<VirtualHost 127.64.3.231:488>", "LoadModule rewrite_module /mods/mod_rewrite.so\n", "proxy:unix:/run/php/x.sock"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing", want)
		}
	}
	// A file .htaccess could use these to start programs or to ask other servers.
	for _, bad := range []string{"LoadModule cgi", "LoadModule fcgid", "LoadModule proxy_http", "%!", "Include"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q is there", bad)
		}
	}
	unit := siteApacheService("one.com", user)
	shared := distro.Here.Unit("apache2") + ".service"
	for _, want := range []string{"PartOf=" + shared + "\n", "ReloadPropagatedFrom=" + shared + "\n", "WantedBy=multi-user.target " + shared + "\n", "/hostq-sites/" + user + ".conf -DFOREGROUND\n", "RuntimeDirectory=hostq-apache-" + user + "\n"} {
		if !strings.Contains(unit, want) {
			t.Errorf("%q is missing in\n%s", want, unit)
		}
	}
	if strings.Contains(unit, "%!") {
		t.Error(unit)
	}
}

// Nginx must never send visitors to an Apache that does not know the website.
func TestNginxAsksTheRightApache(t *testing.T) {
	a := siteTestApp(t)
	old := tuneRoot
	tuneRoot = t.TempDir()
	defer func() { tuneRoot = old }()
	m := SiteMeta{Domain: "one.com", Root: filepath.Join(a.cfg.WebRoot, "one.com", "htdocs"), PHPVersion: "8.4", User: siteuser.Name("one.com")}
	addTestSite(t, a, m)
	if err := a.setSiteBackend("one.com", "apache"); err != nil {
		t.Fatal(err)
	}
	asks := func(m SiteMeta) string {
		conf := a.renderSite(m, false, false)
		_, rest, _ := strings.Cut(conf, "proxy_pass http://")
		at, _, _ := strings.Cut(rest, ";")
		return at
	}
	if got := asks(m); got != apacheBackendAddr {
		t.Errorf("without its own Apache: %q", got)
	}
	put(t, siteApacheConf(m.User), "# x\nListen 127.64.3.231:488\n")
	if got := asks(m); got != "127.64.3.231:488" {
		t.Errorf("with its own Apache: %q", got)
	}
	shared := m
	shared.User = ""
	if got := asks(shared); got != apacheBackendAddr {
		t.Errorf("without its own user: %q", got)
	}
	if got := siteApacheUsers(); len(got) != 1 || got[0] != m.User {
		t.Error(got)
	}

	// The other one goes, whichever it is.
	put(t, sharedApacheFile("one.com"), "x")
	a.tidyApache(m)
	if _, err := os.Stat(sharedApacheFile("one.com")); err == nil || apacheAddress(m) == apacheBackendAddr {
		t.Error("the shared Apache still has the website, or its own is gone")
	}
	a.tidyApache(shared)
	if len(siteApacheUsers()) != 0 {
		t.Error("its own Apache is still there")
	}
	put(t, siteApacheConf(m.User), "x")
	a.removeSiteUser("one.com")
	if len(siteApacheUsers()) != 0 {
		t.Error("the website is gone, its Apache is not")
	}
}

func TestOnlyItsOwnApacheReachesThePHP(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", PHPVersion: "8.4", User: siteuser.Name("one.com")}
	line := func(m SiteMeta) string {
		_, rest, _ := strings.Cut(a.poolFor(m), "listen.owner = ")
		owner, _, _ := strings.Cut(rest, "\n")
		return owner
	}
	if got := line(m); got != distro.Here.WebUser {
		t.Errorf("with Nginx: %q", got)
	}
	if err := a.setSiteBackend("one.com", "apache"); err != nil {
		t.Fatal(err)
	}
	if got := line(m); got != m.User {
		t.Errorf("with Apache: %q", got)
	}
	withApache := a.poolFor(m)
	if err := a.setSiteBackend("one.com", "nginx"); err != nil {
		t.Fatal(err)
	}
	if !sameButOwner(withApache, a.poolFor(m)) {
		t.Error("the switch to Apache reloads PHP, which cuts off visitors")
	}
	other := m
	other.NoPrograms = true
	if sameButOwner(withApache, a.poolFor(other)) {
		t.Error("another PHP setting is not noticed")
	}
	_ = a.setSiteBackend("one.com", "apache")
	m.Locked = true
	if got := line(m); got != siteuser.ReaderName("one.com") {
		t.Errorf("with locked code: %q", got)
	}
}

func TestApacheNeedsItsOwnUser(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com", Root: filepath.Join(a.cfg.WebRoot, "one.com", "htdocs"), PHPVersion: "8.4"})
	site, _ := a.findSite("one.com")
	if err := a.setBackend(site, "apache"); err == nil || !strings.Contains(err.Error(), "own user") || a.siteBackend("one.com") == "apache" {
		t.Errorf("a website without its own user went to Apache: %v", err)
	}
}
