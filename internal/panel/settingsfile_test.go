package panel

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exportedSite(t *testing.T, a *App, domain string) FileSite {
	t.Helper()
	for _, s := range a.settingsFile().Websites {
		if s.Domain == domain {
			return s
		}
	}
	t.Fatalf("%s is not in the file", domain)
	return FileSite{}
}

func TestNoSecretsInTheSettingsFile(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "app.com", "htdocs")
	addTestSite(t, a, SiteMeta{Domain: "app.com", Root: root, App: &SiteApp{Kind: "node", Version: "24", Start: "node server.js", Env: []string{"DB_PASS=verysecret", "MODE=live"}, MemMB: 256}})
	addTestSite(t, a, SiteMeta{Domain: "copy.com", Root: filepath.Join(a.cfg.WebRoot, "copy.com", "htdocs"), Test: &TestCopy{}})
	if err := a.updateCustomers(func([]Customer) ([]Customer, error) {
		return []Customer{{Username: "anna", PasswordHash: "hash-of-anna", TOTPSecret: "TOTPTOTP", Sites: []string{"app.com"}, Tools: true, DiskMB: 2048}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	f := a.settingsFile()
	text := string(f.text())
	for _, secret := range []string{"verysecret", "hash-of-anna", "TOTPTOTP", "MODE=live", "copy.com"} {
		if strings.Contains(text, secret) {
			t.Errorf("%s is in the file:\n%s", secret, text)
		}
	}
	s := exportedSite(t, a, "app.com")
	if s.App == nil || strings.Join(s.App.Settings, " ") != "DB_PASS MODE" || s.Folder != "htdocs" {
		t.Errorf("%+v %+v", s, s.App)
	}
	back, err := readSettingsFile(text)
	if err != nil || len(back.People) != 1 || back.People[0].DiskMB != 2048 {
		t.Errorf("%+v %v", back, err)
	}
}

func TestWhatASettingsFileWouldDo(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "here.com", Root: filepath.Join(a.cfg.WebRoot, "here.com", "htdocs")})
	for _, bad := range []string{"", "x", "[]", "{}", `{"websites":[]}`, `{"hostq_settings":99}`} {
		if _, err := readSettingsFile(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	p := a.planSettings(SettingsFile{Format: 1, Websites: []FileSite{
		{Domain: "here.com", Folder: "htdocs", PHP: "8.4"}, {Domain: "new.com", Folder: "htdocs", PHP: "7.9"},
		{Domain: "../../etc", Folder: "htdocs"}, {Domain: "Big.com", Folder: "htdocs"}, {Domain: "out.com", Folder: "../here.com"},
	}, People: []FileCustomer{{Username: "Bad Name"}}})
	made := []string{}
	for _, s := range p.Sites {
		if s.Not == "" {
			made = append(made, s.Domain)
		}
	}
	if p.New != 1 || strings.Join(made, " ") != "new.com" || strings.Join(p.Missing, " ") != "PHP 7.9" || p.People[0].Not == "" {
		t.Errorf("%+v", p)
	}
}

func TestBadPartsOfASettingsFileAreLeftOut(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", Root: filepath.Join(a.cfg.WebRoot, "one.com", "htdocs"), User: "web-one"}
	addTestSite(t, a, m)
	told := []string{}
	tell := func(f string, args ...any) { told = append(told, f) }
	a.bringGit(FileSite{Domain: "one.com", Git: &FileGit{Repo: "ext::sh -c id"}}, tell)
	a.bringTasks(FileSite{Domain: "one.com", Tasks: []FileTask{{"a", "99 * * * *", "id"}, {"b", "* * * *", "id"}, {"c", "* * * * *", ""}}}, tell)
	a.bringBackups(FileSite{Domain: "one.com", Backups: &FileBackups{Every: "weekly", Keep: 9999, Hour: 77, MaxLoad: "x", Storage: "Gone"}}, tell)
	if got, _ := a.siteMetaOf("one.com"); got.Git != nil || len(told) != 5 {
		t.Errorf("%+v %q", got.Git, told)
	}
	if p := a.backupPolicy("one.com"); p.Frequency != "weekly" || p.Keep != 365 || p.Hour != 23 || p.MaxLoad != "" || p.Destination != "" {
		t.Errorf("%+v", p)
	}
	a.bringGit(FileSite{Domain: "one.com", Git: &FileGit{Repo: "git@github.com:me/app.git", Branch: "main", Web: "public", Steps: []string{"npm ci", "npm run build"}, Auto: true}}, tell)
	if s := exportedSite(t, a, "one.com"); s.Git == nil || s.Git.Web != "public" || len(s.Git.Steps) != 2 || !s.Git.Auto || s.Backups.Keep != 365 {
		t.Errorf("%+v", s)
	}
}

func TestExportPage(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "here.com", Root: filepath.Join(a.cfg.WebRoot, "here.com", "htdocs")})
	w := httptest.NewRecorder()
	a.settingsPage(w, httptest.NewRequest("GET", "/export?get=file", nil))
	file := w.Body.String()
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Disposition"), "hostq-settings-") || !strings.Contains(file, `"here.com"`) {
		t.Fatalf("%d %s", w.Code, file)
	}
	post := func(form url.Values) string {
		r := httptest.NewRequest("POST", "/export", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.settingsPage(w, r)
		return w.Body.String()
	}
	file = strings.ReplaceAll(file, "here.com", "other.com")
	if b := post(url.Values{"text": {file}, "action": {"check"}}); !strings.Contains(b, `name="site" value="other.com"`) || !strings.Contains(b, "Make them here") {
		t.Errorf("%s", b)
	}
	if b := post(url.Values{"text": {"nonsense"}}); !strings.Contains(b, "not a settings file") {
		t.Errorf("%s", b)
	}
	if _, err := os.Stat(filepath.Join(a.cfg.WebRoot, "other.com")); err == nil {
		t.Error("looking at a file made a website")
	}
}

func TestDatabaseLoginOfAWebsite(t *testing.T) {
	for text, want := range map[string]string{
		"<?php\ndefine( 'DB_NAME', 'shop' );\ndefine('DB_USER', \"u\");\ndefine( 'DB_PASSWORD', 'a\\'b\\\\c$' );": `shop u a'b\c$`,
		"define('DB_NAME','d');\ndefine('DB_USER','u');\ndefine('DB_PASSWORD',\"a$b\");":                          "d u ",
		"DB_CONNECTION=mysql\nDB_DATABASE=d\r\nDB_USERNAME=u\r\nDB_PASSWORD=\"x y#1\"\r\n":                        "d u x y#1",
		"DB_DATABASE=d\nDB_USERNAME=u\nDB_PASSWORD='a$b'\n":                                                       "d u a$b",
		"DB_DATABASE=d\nDB_USERNAME=u\nDB_PASSWORD=${SECRET}\n":                                                   "d u ",
		"DB_DATABASE=d\nDB_USERNAME=u\nDB_PASSWORD=\n":                                                            "d u ",
	} {
		db, user, pass := dbLogin(text)
		if got := db + " " + user + " " + pass; got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}
