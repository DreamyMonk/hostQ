package panel

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestOnlyChangedPagesAreCleared(t *testing.T) {
	re := pageMatcher([]string{"one.com", "www.one.com"}, []string{"/", "/news/hello/", "/caf%c3%a9"})
	for key, want := range map[string]bool{
		"httpsGETone.com/On":                    true,
		"httpGETwww.one.com/":                   true,
		"httpsHEADone.com/?utm_source=x":        true,
		"httpsGETone.com/page/2/On":             true,
		"httpsGETone.com/feed/Off":              true,
		"httpsGETone.com/news/hello/On":         true,
		"httpsGETone.com/news/helloOff":         true,
		"httpsGETone.com/news/hello/?a=1On":     true,
		"httpsGETone.com/news/hello/feed/":      true,
		"httpsGETone.com/news/hello/2/On":       true,
		"httpsGETone.com/CAF%C3%A9/On":          true,
		"httpsGETone.com/news/hello-2/On":       false,
		"httpsGETone.com/news/On":               false,
		"httpsGETone.com/about/On":              false,
		"httpsGETtwo.com/On":                    false,
		"httpsGETnotone.com/news/hello/":        false,
		"httpsGETone.com.evil.net/news/hello/":  false,
		"httpsGETtwo.com/?x=GETone.com/news/on": false,
	} {
		if re.MatchString(key) != want {
			t.Errorf("%s: not %v", key, want)
		}
	}
	all := pageMatcher([]string{"one.com"}, nil)
	if !all.MatchString("httpsGETone.com/about/On") || all.MatchString("httpsGETtwo.com/about/On") || all.MatchString("httpsGETone.com.au/") {
		t.Error("whole website")
	}
}

func TestSmartClearing(t *testing.T) {
	a := siteTestApp(t)
	oldCache, oldDir := fastcgiCacheDir, smartDir
	defer func() { fastcgiCacheDir, smartDir = oldCache, oldDir }()
	fastcgiCacheDir, smartDir = filepath.Join(t.TempDir(), "pages"), filepath.Join(t.TempDir(), "notes")
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	addTestSite(t, a, SiteMeta{Domain: "one.com", Root: root, Cache: true})
	site, _ := a.findSite("one.com")
	if a.smartUse(site).Fits || a.setSmart(site, true) == nil {
		t.Error("works without WordPress")
	}
	put(t, filepath.Join(root, "wp-load.php"), "<?php")
	put(t, filepath.Join(root, "wp-config.php"), "<?php")
	if err := a.setSmart(site, true); err != nil {
		t.Fatal(err)
	}
	plugin := filepath.Join(root, "wp-content", "mu-plugins", "hostq-cache.php")
	data, _ := os.ReadFile(plugin)
	if u := a.smartUse(site); !u.On || u.Missing || !strings.Contains(string(data), "/notes/one.com';") || strings.Contains(string(data), "{{") {
		t.Error(u, "plugin not in place")
	}

	page := func(name, key string) string {
		p := filepath.Join(fastcgiCacheDir, "a", "bc", name)
		put(t, p, "\x05\x00binary\nKEY: "+key+"\nStatus: 200\r\n\r\nhello")
		return p
	}
	front, post, other, foreign := page("1", "httpsGETone.com/On"), page("2", "httpsGETone.com/hello/On"), page("3", "httpsGETone.com/other/On"), page("4", "httpsGETtwo.com/hello/On")
	left := func() string {
		s := ""
		for i, p := range []string{front, post, other, foreign} {
			if system.FileExists(p) {
				s += itoa(i + 1)
			}
		}
		return s
	}
	work, now := map[string]*smartWork{}, time.Now()
	put(t, filepath.Join(smartFolder("one.com"), "x.tmp"), "all\n")
	a.smartRound(site, work, now)
	if left() != "1234" || len(work) != 0 {
		t.Error("an unfinished note counts:", left())
	}
	put(t, filepath.Join(smartFolder("one.com"), "x.go"), "/hello/\n/\nrubbish\n../../etc\n")
	a.smartRound(site, work, now)
	if left() != "34" {
		t.Error("not only the changed pages:", left())
	}
	if w := work["one.com"]; w == nil || len(w.paths) != 2 || system.FileExists(filepath.Join(smartFolder("one.com"), "x.go")) {
		t.Error("note not taken")
	}
	put(t, filepath.Join(smartFolder("one.com"), "y.go"), "all\n")
	a.smartRound(site, work, now)
	if left() != "4" {
		t.Error("whole website:", left())
	}

	put(t, plugin, "<?php // changed")
	if !a.smartUse(site).Missing {
		t.Error("a changed plugin is not noticed")
	}
	if err := a.setSmart(site, false); err != nil || system.FileExists(plugin) || system.FileExists(smartFolder("one.com")) || a.smartUse(site).On {
		t.Error("off leaves something behind", err)
	}
}

func TestTooManyNotesClearTheWebsite(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < smartNotes+5; i++ {
		put(t, filepath.Join(dir, fmt.Sprint(i)+".go"), "/a"+fmt.Sprint(i)+"/\n")
	}
	w := &smartWork{paths: map[string]bool{}}
	if !takeNotes(dir, w) || !w.all || w.list() != nil {
		t.Error("not the whole website")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Error(len(left), "notes left")
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.go"), 0755); err != nil {
		t.Fatal(err)
	}
	if takeNotes(dir, &smartWork{paths: map[string]bool{}}) {
		t.Error("a folder is no note")
	}
}

func TestChangedPagesAreOpenedAgain(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com", Cache: true})
	site, _ := a.findSite("one.com")
	got := a.fillPages(site, []string{"/hello/", "/", "/cart/"}, func(string) string { return `<a href="/more/">` }, func() bool { return true })
	sort.Strings(got)
	if strings.Join(got, " ") != "/ /hello/" {
		t.Error(got)
	}
}

func TestSharedWebsitesAreShown(t *testing.T) {
	a := siteTestApp(t)
	show := func() string {
		w := httptest.NewRecorder()
		a.sites(w, httptest.NewRequest("GET", "/sites", nil))
		return w.Body.String()
	}
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	if strings.Contains(show(), "separate-all") {
		t.Error("a single website has nobody to hide from")
	}
	addTestSite(t, a, SiteMeta{Domain: "two.com", User: siteuser.Name("two.com")})
	if s := show(); !strings.Contains(s, "separate-all") || !strings.Contains(s, "1 website uses") {
		t.Error("shared website not shown")
	}
	r := httptest.NewRequest("POST", "/sites", strings.NewReader(url.Values{"action": {"separate-all"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.sites(w, r)
	if w.Code != 303 || !strings.Contains(w.Header().Get("Location"), "one.com") {
		t.Error("no answer about one.com:", w.Header())
	}
}
