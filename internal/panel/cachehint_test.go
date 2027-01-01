package panel

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestHintsAboutCaching(t *testing.T) {
	a := siteTestApp(t)
	old := smartDir
	defer func() { smartDir = old }()
	smartDir = filepath.Join(t.TempDir(), "notes")
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	addTestSite(t, a, SiteMeta{Domain: "one.com", Root: root, Cache: true})
	row := func() (HealthRow, bool) {
		a.cache.invalidate()
		site, _ := a.findSite("one.com")
		m, _ := a.loadSiteMeta("one.com")
		return a.cachingRow(site, m)
	}
	post := func(action, hint string) string {
		r := httptest.NewRequest("POST", "/site-tool", strings.NewReader("domain=one.com&action="+action+"&hint="+hint))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.siteTool(w, r)
		return w.Header().Get(resultHeader)
	}
	if _, ok := row(); ok {
		t.Error("a website without WordPress gets a hint")
	}
	put(t, filepath.Join(root, "wp-load.php"), "<?php")
	put(t, filepath.Join(root, "wp-config.php"), "<?php")
	if r, _ := row(); r.Hint != hintSmart || r.Level != "tip" || r.Do != "smart-on" {
		t.Errorf("%+v", r)
	}
	if post("smart-on", "") != "" {
		t.Fatal("turning it on")
	}
	if r, ok := row(); !ok || r.Level != "ok" || r.Hint != "" {
		t.Errorf("%+v", r)
	}
	plugin := filepath.Join(root, "wp-content", "mu-plugins", "hostq-cache.php")
	put(t, plugin, "<?php // an old one, from a backup")
	a.refreshSmartPlugins()
	if r, _ := row(); r.Level != "ok" {
		t.Errorf("an old plugin is not replaced: %+v", r)
	}
	if err := os.Remove(plugin); err != nil {
		t.Fatal(err)
	}
	a.refreshSmartPlugins()
	if r, _ := row(); system.FileExists(plugin) || r.Hint != hintPlugin || r.Level != "warn" {
		t.Errorf("a deleted plugin: %+v", r)
	}
	// The overview of a website that is switched on has the button and the X.
	put(t, a.enabledLinkPath("one.com"), "")
	a.cache.invalidate()
	a.cache.set("certs", []CertInfo{}, time.Hour)
	a.cache.set("answer:one.com", 200, time.Hour)
	w := httptest.NewRecorder()
	a.siteManager(w, httptest.NewRequest("GET", "/site?domain=one.com&tab=overview", nil))
	for _, want := range []string{`value="smart-on">Put it back`, `value="hint-hide"`, `value="` + hintPlugin + `"`, "Do not show this again"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("the overview lacks %s", want)
		}
	}
	if post("hint-hide", "nonsense") != "failed" {
		t.Error("an unknown hint was taken")
	}
	if post("hint-hide", hintPlugin) != "" || post("hint-hide", hintPlugin) != "" {
		t.Error("closing it")
	}
	if r, ok := row(); ok {
		t.Errorf("closed for good, and here it is: %+v", r)
	}
	if m, _ := a.loadSiteMeta("one.com"); len(m.Hidden) != 1 || !m.Smart || !m.Cache {
		t.Errorf("%+v", m)
	}
	// Somebody puts it back. If it goes missing once more, that is news.
	if post("smart-on", "") != "" {
		t.Fatal("putting it back")
	}
	_ = os.Remove(plugin)
	if r, _ := row(); r.Hint != hintPlugin {
		t.Errorf("%+v", r)
	}
}
