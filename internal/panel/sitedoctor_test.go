package panel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// TestMain lets a copy of the test program play WP-CLI: see fakeWP.
func TestMain(m *testing.M) {
	exe, _ := os.Executable()
	if strings.TrimSuffix(filepath.Base(exe), ".exe") == "wp" {
		dir := filepath.Dir(exe)
		args := strings.Join(os.Args[1:], " ")
		stdin := ""
		if strings.Contains(args, "--prompt=") {
			b, _ := io.ReadAll(os.Stdin)
			stdin = string(b)
		}
		f, _ := os.OpenFile(filepath.Join(dir, "calls"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		fmt.Fprintf(f, "%s <%s\n", args, strings.TrimSpace(stdin))
		f.Close()
		answers := map[string]string{}
		data, _ := os.ReadFile(filepath.Join(dir, "answers"))
		_ = json.Unmarshal(data, &answers)
		for part, answer := range answers {
			if strings.Contains(args, part) {
				if strings.HasPrefix(answer, "!") {
					fmt.Println(answer[1:])
					os.Exit(1)
				}
				if p, text, ok := strings.Cut(answer, "\n"); ok && strings.HasPrefix(p, ">") {
					_ = os.WriteFile(p[1:], []byte(text), 0644)
					continue
				}
				if strings.HasPrefix(answer, "@") {
					b, _ := os.ReadFile(answer[1:])
					answer = string(b)
				}
				fmt.Println(answer)
			}
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeWP puts a WP-CLI in the PATH that answers from a list. An answer that
// starts with ! is an error, one with @ is the text of that file, and one with > puts
// its other lines into that file. calls returns what it was asked.
func fakeWP(t *testing.T, answers map[string]string) (calls func() string) {
	t.Helper()
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "wp"
	if runtime.GOOS == "windows" {
		name = "wp.exe"
	}
	program, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), program, 0755); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(answers)
	put(t, filepath.Join(dir, "answers"), string(data))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() string { return text(filepath.Join(dir, "calls")) }
}

func wpTestSite(t *testing.T, a *App) (Site, string) {
	t.Helper()
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(root, "wp-load.php"), "<?php")
	put(t, filepath.Join(root, "wp-config.php"), "<?php define('DB_NAME', 'hostq_one_com'); define('DB_USER', 'hostq_one_com');")
	put(t, filepath.Join(root, "wp-includes", "version.php"), "<?php\n$wp_version = '6.9.1';")
	site, ok := a.findSite("one.com")
	if !ok {
		t.Fatal("no site")
	}
	return site, root
}

func TestPHPErrorsAreExplained(t *testing.T) {
	line := `2026/12/24 10:11:12 [error] 99#99: *5 FastCGI sent in stderr: "PHP message: PHP Fatal error:  Uncaught Error: Call to undefined function foo_bar() in /var/www/one.com/htdocs/wp-content/plugins/bad-plugin/main.php:12`
	e, ok := phpErrorOf(line)
	if !ok || e.Kind != "plugin" || e.Slug != "bad-plugin" || !strings.Contains(e.Meaning, "missing") || e.When.Hour() != 10 {
		t.Errorf("%+v", e)
	}
	e, ok = phpErrorOf(`[24-Dec-2026 09:00:00 UTC] PHP Fatal error:  Allowed memory size of 134217728 bytes exhausted (tried to allocate 20480 bytes) in /var/www/one.com/htdocs/wp-includes/x.php on line 9`)
	if !ok || !e.Limit || e.Kind != "" || e.When.UTC().Hour() != 9 {
		t.Errorf("%+v", e)
	}
	if e, _ := phpErrorOf(`PHP Parse error:  syntax error, unexpected token "}" in /x/wp-content/themes/shop/functions.php on line 4`); e.Kind != "theme" || e.Slug != "shop" || !strings.Contains(e.Meaning, "typing mistake") {
		t.Errorf("%+v", e)
	}
	if e, _ := phpErrorOf(`PHP Fatal error: Uncaught Exception: login failed password=hunter2 in /x/a.php:1`); strings.Contains(e.Raw, "hunter2") {
		t.Error("a password is shown: " + e.Raw)
	}
	// A folder name must never become an option of WP-CLI.
	if e, _ := phpErrorOf(`PHP Fatal error: x in /x/wp-content/plugins/--all/a.php:1`); e.Slug != "" {
		t.Errorf("slug %q", e.Slug)
	}
	if _, ok := phpErrorOf(`PHP Warning:  Undefined variable $x in /x/a.php on line 1`); ok {
		t.Error("a warning counts as an error")
	}
}

func TestWordPressAddresses(t *testing.T) {
	a := siteTestApp(t)
	for _, c := range []struct {
		ssl                          bool
		home, siteurl, wantH, wantSU string
		problem                      bool
	}{
		{true, "https://one.com", "https://one.com", "", "", false},
		{true, "https://www.one.com", "https://www.one.com/wp", "", "", false},
		{true, "http://one.com", "http://one.com", "https://one.com", "https://one.com", true},
		{true, "https://www.one.com", "https://one.com/wp", "https://www.one.com", "https://www.one.com/wp", true},
		{true, "https://one.com", "http://one.com", "https://one.com", "https://one.com", true},
		{true, "https://old.net", "https://old.net", "https://one.com", "https://one.com", true},
		{false, "https://one.com", "https://one.com", "", "", true}, // needs a certificate, not a new address
		{false, "http://one.com", "http://one.com", "", "", false},
		{true, "", "", "", "", true},
	} {
		problem, h, s := a.addressProblem(Site{Domain: "one.com", SSL: c.ssl}, c.home, c.siteurl)
		if (problem != "") != c.problem || h != c.wantH || s != c.wantSU {
			t.Errorf("%s %s: %q %q %q", c.home, c.siteurl, problem, h, s)
		}
	}
}

func TestRedirectLoopsAreFound(t *testing.T) {
	web := map[string]string{
		"https://one.com/": "https://www.one.com/", "https://www.one.com/": "https://one.com/",
		"http://two.com/": "https://two.com/", "https://two.com/": "/start", "https://two.com/start": "",
	}
	ask := func(u *url.URL) (int, string) {
		if to := web[u.String()]; to != "" {
			return 301, to
		}
		return 200, ""
	}
	if _, loop, _ := followRedirects("https://one.com/", ask); !loop {
		t.Error("the loop was not found")
	}
	if code, loop, last := followRedirects("http://two.com/", ask); loop || code != 200 || last != "https://two.com/start" {
		t.Error(code, loop, last)
	}
}

func TestPHPPresets(t *testing.T) {
	ini, ok := withPreset("date.timezone=UTC\nmemory_limit=64M\n", "shop")
	got := parseSitePHPIni(ini)
	if !ok || got["memory_limit"] != "256M" || got["upload_max_filesize"] != "128M" || got["date.timezone"] != "UTC" {
		t.Errorf("%v", got)
	}
	if _, ok := withPreset("", "nope"); ok {
		t.Error("unknown preset accepted")
	}
	block := renderPHPValueBlock(ini)
	if !strings.Contains(block, "fastcgi_read_timeout 310s;") {
		t.Error("Nginx would still give up after a minute: " + block)
	}
	if strings.Contains(renderPHPValueBlock("memory_limit=64M"), "fastcgi_read_timeout") {
		t.Error("a timeout nobody asked for")
	}
}

func TestCleanUpKeepsLiveFiles(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"syslog", "syslog.1", "syslog.2.gz", "one.com.access.log", "one.com.access.log.1", "backup.zip", "dpkg.log.old", "v1.2"} {
		put(t, filepath.Join(dir, f), "1234567890")
	}
	if err := os.MkdirAll(filepath.Join(dir, "folder.1"), 0755); err != nil {
		t.Fatal(err)
	}
	files, size := rotatedLogs(dir)
	names := []string{}
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	if got := strings.Join(names, " "); got != "dpkg.log.old one.com.access.log.1 syslog.1 syslog.2.gz v1.2" && got != "dpkg.log.old one.com.access.log.1 syslog.1 syslog.2.gz" || size < 40 {
		t.Errorf("%s (%d)", got, size)
	}
}

func TestSiteDoctorReportAndFixes(t *testing.T) {
	a := siteTestApp(t)
	site, root := wpTestSite(t, a)
	put(t, filepath.Join(root, ".maintenance"), "<?php $upgrading = 1;")
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(filepath.Join(root, ".maintenance"), old, old)
	calls := fakeWP(t, map[string]string{
		"option get home": "http://old.net", "option get siteurl": "http://old.net",
		"user list --role=administrator": "1\n7", "user get 7": "anna",
	})
	r := DoctorReport{WP: root}
	a.wpChecks(site, &r, true, 0, func(c DoctorCheck) { r.Checks = append(r.Checks, c) }, func(string) {})
	fixes := ""
	for _, c := range r.Checks {
		for _, f := range c.Fixes {
			fixes += f.Action + " "
		}
	}
	if fixes != "maintenance address " {
		t.Errorf("fixes offered: %s", fixes)
	}
	if _, _, err := a.doctorFix(site, "address", ""); err != nil {
		t.Fatal(err)
	}
	if c := calls(); !strings.Contains(c, "option update siteurl http://one.com") || !strings.Contains(c, "option update home http://one.com") {
		t.Error(c)
	}
	if _, _, err := a.doctorFix(site, "plugin-off", "--all"); err == nil {
		t.Error("--all was accepted as a plugin")
	}
	if _, _, err := a.doctorFix(site, "plugin-off", "bad-plugin"); err != nil || !strings.Contains(calls(), "plugin deactivate bad-plugin") {
		t.Error(err)
	}
	// Only an administrator's password, and never on the command line.
	if _, _, err := a.doctorFix(site, "password", "3"); err == nil {
		t.Error("a user who is no administrator got a new password")
	}
	_, secrets, err := a.doctorFix(site, "password", "7")
	if err != nil || secrets["NewUser"] != "anna" || len(secrets["NewPass"]) < 16 {
		t.Fatal(err, secrets)
	}
	for _, line := range strings.Split(calls(), "\n") {
		if i := strings.LastIndex(line, " <"); i >= 0 && strings.Contains(line[:i], secrets["NewPass"]) {
			t.Error("the password was on the command line")
		}
	}
	if !strings.Contains(calls(), "--prompt=user_pass <"+secrets["NewPass"]) {
		t.Error("WP-CLI did not get the password")
	}
	if _, err := exec.LookPath("sh"); err == nil {
		if _, _, err := a.doctorFix(site, "maintenance", ""); err != nil || system.FileExists(filepath.Join(root, ".maintenance")) {
			t.Error("the maintenance file is still there: ", err)
		}
	}
	if _, _, err := a.doctorFix(site, "rm -rf", ""); err == nil {
		t.Error("an unknown fix ran")
	}
}

func TestDatabaseLoginOfAnotherSiteIsRefused(t *testing.T) {
	a := siteTestApp(t)
	site, root := wpTestSite(t, a)
	addTestSite(t, a, SiteMeta{Domain: "two.com"})
	for _, config := range []string{
		"define('DB_NAME', 'hostq_two_com'); define('DB_USER', 'hostq_two_com');",
		"define('DB_NAME', 'hostq_one_com'); define('DB_USER', 'root');",
		"define('DB_NAME', 'hostq_one_com'); define('DB_USER', 'hostq_two_com');",
		"define('DB_NAME', 'mysql'); define('DB_USER', 'root');",
	} {
		put(t, filepath.Join(root, "wp-config.php"), "<?php "+config)
		if db, user, err := a.siteDBLogin(site, root); err == nil {
			t.Errorf("%s: would change %s on %s", config, user, db)
		}
	}
}

func TestOneTimeSignIn(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("needs sh")
	}
	a := siteTestApp(t)
	site, root := wpTestSite(t, a)
	fakeWP(t, map[string]string{"user list --role=administrator": "4\n9", "option get siteurl": "http://www.one.com"})
	address, err := a.wpLoginURL(site, "")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(address)
	name := strings.TrimPrefix(u.Path, "/")
	php := text(filepath.Join(root, name))
	if u.Host != "www.one.com" || len(name) < 50 || !strings.Contains(php, "get_user_by( 'id', 4 )") {
		t.Fatalf("%s\n%s", address, php)
	}
	if strings.Index(php, "unlink( __FILE__ )") > strings.Index(php, "wp-load.php") {
		t.Error("the file has to delete itself first")
	}
	// A second one replaces it.
	if _, err := a.wpLoginURL(site, "9"); err != nil || system.FileExists(filepath.Join(root, name)) {
		t.Error("the unused sign-in is still there", err)
	}
	if _, err := a.wpLoginURL(site, "5"); err == nil {
		t.Error("somebody who is no administrator can be signed in")
	}
	fakeWP(t, map[string]string{"user list --role=administrator": "4", "option get siteurl": "https://evil.test"})
	if address, err := a.wpLoginURL(site, ""); err == nil {
		t.Error("the sign-in leaves for " + address)
	}
}

func TestPurgeKeepsOtherSites(t *testing.T) {
	for _, tool := range []string{"sh", "grep", "xargs"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("needs " + tool)
		}
	}
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	site, _ := a.findSite("one.com")
	before := fastcgiCacheDir
	defer func() { fastcgiCacheDir = before }()
	fastcgiCacheDir = filepath.ToSlash(t.TempDir())
	page := func(name, key string) string {
		p := filepath.Join(fastcgiCacheDir, "a", name)
		put(t, p, "\x05\x00\xff\xfebinary\nKEY: "+key+"\nHTTP/1.1 200\n\nbody https://one.com/")
		return p
	}
	gone := []string{page("1", "httpsGETone.com/"), page("2", "httpGETwww.one.com/shop?x=1")}
	kept := []string{page("3", "httpsGETtwo.com/"), page("4", "httpsGETnot-one.com/"), page("5", "httpsGETonexcom/")}
	if _, err := a.purgeSiteCache(site); err != nil {
		t.Fatal(err)
	}
	for _, p := range gone {
		if system.FileExists(p) {
			t.Errorf("%s is still stored", filepath.Base(p))
		}
	}
	for _, p := range kept {
		if !system.FileExists(p) {
			t.Errorf("%s of another website was deleted", filepath.Base(p))
		}
	}
}

func TestSummaryIsCalmForNewSites(t *testing.T) {
	site := Site{Domain: "new.com", Enabled: true}
	s := summarize(site, SiteHealth{BackupOld: true}, 200)
	if s.Level != "ok" || s.Trouble || len(s.Rows) != 2 || s.Attention() != 2 || s.Rows[0].Tab != "ssl" || s.Rows[1].Tab != "backups" {
		t.Errorf("%+v", s)
	}
	if s := summarize(site, SiteHealth{}, 502); s.Level != "bad" || !s.Trouble {
		t.Errorf("%+v", s)
	}
	if s := summarize(site, SiteHealth{}, 0); s.Level != "bad" {
		t.Errorf("%+v", s)
	}
}

// Every tab of a website draws, and customers see nothing of the server.
func TestWebsiteTabsAndCustomerMenus(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	a.cache.set("certs", []CertInfo{}, time.Hour)
	a.cache.set("answer:one.com", 200, time.Hour)
	a.cache.set("doctor:one.com", DoctorReport{When: time.Now(), Checks: []DoctorCheck{{Level: "bad", Title: "T", Text: "x", Detail: "d", Fixes: []DoctorFix{permissionsFix}}, {Level: "ok", Title: "Fine"}}}, time.Hour)
	for _, tab := range []string{"overview", "domains", "ssl", "cache", "doctor", "logs", "analytics", "usage", "database", "wordpress", "php", "nginx", "cron", "security"} {
		w := httptest.NewRecorder()
		a.siteManager(w, httptest.NewRequest("GET", "/site?domain=one.com&tab="+tab, nil))
		body := w.Body.String()
		if w.Code != http.StatusOK || !strings.Contains(body, "</html>") {
			t.Fatalf("%s: %d ends in %q", tab, w.Code, system.Shorten(body[len(body)-min(len(body), 200):], 200))
		}
		// The menu holds this website only, with one page marked.
		menu := body[strings.Index(body, `<div class="side-scroll">`):strings.Index(body, `<div class="side-foot">`)]
		if n := strings.Count(menu, `aria-current="page"`); n != 1 || !strings.Contains(menu, "Site Doctor") || strings.Contains(menu, "/firewall") {
			t.Errorf("%s: the menu is wrong, %d active", tab, n)
		}
		if strings.Contains(body, "sec-bad") || strings.Contains(body, "Not secure") {
			t.Errorf("%s alarms about a new website", tab)
		}
	}
	cust, c := customerTestApp(t)
	cust.cache.set("answer:mine.com", 200, time.Hour)
	host, _ := os.Hostname()
	cookie := cust.signedSession(c.Username, cust.customerTag(c))
	for _, path := range []string{"/", "/account", "/site?domain=mine.com", "/site?domain=mine.com&tab=cache", "/site?domain=mine.com&tab=logs"} {
		w, _ := ask(cust, cookie, "GET", path, nil)
		for _, no := range []string{"/services", "/php", "/security-updates", "/firewall", "/updates", "/audit", "/files", "/site-doctor", "wp-login", "Server Admin", host} {
			if no != "" && strings.Contains(w.Body.String(), no) && !strings.Contains("Your websites", no) {
				t.Errorf("a customer sees %q on %s", no, path)
			}
		}
	}
}

func TestBreadcrumbsUseSlashes(t *testing.T) {
	a := siteTestApp(t)
	put(t, filepath.Join(a.cfg.WebRoot, "one.com", "a", "b.txt"), "x")
	w := httptest.NewRecorder()
	a.files(w, httptest.NewRequest("GET", "/files?path=/one.com/a", nil))
	if body := w.Body.String(); strings.Contains(body, `\one.com`) || strings.Contains(body, `%5cone`) || !strings.Contains(body, `href="/files?path=/one.com"`) && !strings.Contains(body, `href="/files?path=%2fone.com"`) {
		t.Error("the breadcrumb is wrong")
	}
	for in, want := range map[string]string{"": "/", "/": "/", "a//b/": "/a/b", "/../../x": "/x", "/one.com/./a": "/one.com/a"} {
		if got := webPath(in); got != want {
			t.Errorf("webPath(%q) = %q", in, got)
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
