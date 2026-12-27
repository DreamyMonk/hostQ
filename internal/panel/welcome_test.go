package panel

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/ui"
)

func TestNewsIsShownOnce(t *testing.T) {
	a := updateTestApp(t)
	home := func(path string) string {
		w := httptest.NewRecorder()
		a.dashboard(w, httptest.NewRequest("GET", path, nil))
		return w.Body.String()
	}
	const slides, invite = `id="news"`, "Protect this server."
	if page := home("/"); !strings.Contains(page, slides) || !strings.Contains(page, invite) {
		t.Fatal("after an update, Home shows neither the news nor the way to Security setup")
	}
	if page := home("/"); !strings.Contains(page, slides) {
		t.Error("looking at Home is not the same as closing the slides")
	}
	w := httptest.NewRecorder()
	if a.news(w, httptest.NewRequest("POST", "/news", nil)); w.Code != http.StatusNoContent {
		t.Fatal(w.Code)
	}
	if strings.Contains(home("/"), slides) {
		t.Error("the slides come back")
	}
	if !strings.Contains(home("/?news=1"), slides) {
		t.Error("the slides cannot be opened again")
	}
	for seen, want := range map[string]bool{"v0.19.0": true, newsFor: false, "v99.0.0": false} {
		_ = a.saveWelcome(func(s *welcomeState) { s.News = seen })
		if got := strings.Contains(home("/"), slides); got != want {
			t.Errorf("seen %s: shown %v", seen, got)
		}
	}
	a.securitySetup(httptest.NewRecorder(), httptest.NewRequest("GET", "/security-setup", nil))
	if s := a.loadWelcome(); !s.Setup || s.News != "v99.0.0" && s.News != newsFor && s.News != "v0.19.0" {
		t.Errorf("%+v", s)
	}
	if strings.Contains(home("/"), invite) {
		t.Error("the invitation stays although Security setup was opened")
	}
	if newerVersion(newsFor, panelVersion) {
		t.Error("the slides are about a release that does not exist yet")
	}

	fresh := updateTestApp(t)
	if err := fresh.initAdmin(); err != nil {
		t.Fatal(err)
	}
	if len(fresh.showNews(httptest.NewRequest("GET", "/", nil), 0)) != 0 {
		t.Error("a new server starts with news about an older one")
	}
}

func TestSecuritySteps(t *testing.T) {
	a := updateTestApp(t)
	step := func(name string) SecStep {
		a.cache.invalidate("sites")
		for _, s := range a.securitySteps() {
			if s.Name == name {
				return s
			}
		}
		t.Fatalf("no step %q", name)
		return SecStep{}
	}
	if err := a.initAdmin(); err != nil {
		t.Fatal(err)
	}
	if s := step("Two-step login"); s.Done {
		t.Error("two-step login is off")
	}
	acc, _ := a.readAccount()
	acc.TOTPSecret = strings.Repeat("A", 16)
	if err := a.saveAccount(acc); err != nil {
		t.Fatal(err)
	}
	if s := step("Two-step login"); !s.Done {
		t.Error("two-step login is on")
	}

	add := func(domain, user string, locked bool) {
		root := filepath.Join(a.cfg.WebRoot, domain, "htdocs")
		_ = os.MkdirAll(root, 0755)
		_ = os.WriteFile(filepath.Join(root, "wp-load.php"), []byte("<?php"), 0644)
		_ = os.WriteFile(filepath.Join(root, "wp-config.php"), []byte("<?php"), 0644)
		m := SiteMeta{Domain: domain, Root: root, PHPVersion: "8.4", User: user, Locked: locked}
		if err := a.saveSiteMeta(m); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(a.cfg.NginxSitesDir, domain), []byte(a.renderSite(m, false, false)), 0644); err != nil {
			t.Fatal(err)
		}
	}
	add("one.com", "", false)
	if s := step("Separate websites"); s.Done || s.Href != "/site?domain=one.com&tab=nginx" || !strings.HasPrefix(s.State, "1 website ") {
		t.Errorf("%+v", s)
	}
	add("two.com", siteuser.Name("two.com"), true)
	if s := step("Separate websites"); s.Done || s.Href != "/sites" || len(s.Links) != 1 {
		t.Errorf("%+v", s)
	}
	if s := step("Lock code"); s.Done || len(s.Links) != 1 || s.Links[0].Name != "one.com" {
		t.Errorf("%+v", s)
	}
	add("one.com", siteuser.Name("one.com"), true)
	for _, name := range []string{"Separate websites", "Lock code", "Newest protection"} {
		if s := step(name); !s.Done || len(s.Links) != 0 {
			t.Errorf("%+v", s)
		}
	}
	if s := step("Backups in another place"); s.Done || len(s.Links) != 2 {
		t.Errorf("%+v", s)
	}
	for _, d := range []string{"one.com", "two.com"} {
		if err := a.saveBackupPolicy(BackupPolicy{Domain: d, Frequency: "daily", Keep: 7, Destination: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if s := step("Backups in another place"); !s.Done {
		t.Errorf("%+v", s)
	}
	_ = a.saveBackupPolicy(BackupPolicy{Domain: "one.com", Frequency: "daily", Keep: 7, Destination: "x", LastUploadErr: "refused"})
	if s := step("Backups in another place"); s.Done {
		t.Error("a copy that fails is no copy")
	}

	w := httptest.NewRecorder()
	a.securitySetup(w, httptest.NewRequest("GET", "/security-setup", nil))
	if n := strings.Count(w.Body.String(), `<section class="slide">`); n != len(a.securitySteps()) || strings.Count(w.Body.String(), "data-go>") != n {
		t.Errorf("%d slides", n)
	}
}

func TestSlidesHavePictures(t *testing.T) {
	for _, s := range newsSlides {
		if !ui.HasToolIcon(s.Icon) {
			t.Errorf("%s: no picture %q", s.Title, s.Icon)
		}
	}
}
