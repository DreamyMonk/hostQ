package panel

import (
	"archive/zip"
	"crypto/sha1"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/assets"
	"github.com/DreamyMonk/hostQ/internal/system"
)

func copySites(t *testing.T) (a *App, live, copied string) {
	t.Helper()
	a = siteTestApp(t)
	wpTestSite(t, a)
	addTestSite(t, a, SiteMeta{Domain: "staging.one.com", Test: &TestCopy{Of: "one.com", DB: "hostq_staging", User: "test", Password: "visitor", When: time.Now()}})
	live, copied = filepath.Join(a.cfg.WebRoot, "one.com", "htdocs"), filepath.Join(a.cfg.WebRoot, "staging.one.com", "htdocs")
	put(t, filepath.Join(copied, "wp-load.php"), "<?php")
	put(t, filepath.Join(copied, "wp-config.php"), "<?php define('DB_NAME', 'hostq_staging');")
	a.cache.invalidate()
	return a, live, copied
}

func TestTheCopyAsksForAPassword(t *testing.T) {
	a, _, _ := copySites(t)
	m, _ := a.loadSiteMeta("staging.one.com")
	if strings.Contains(a.renderSite(m, false, false), "look.conf") {
		t.Error("Nginx would stop, because the file is not there")
	}
	if err := a.saveTestPassword("staging.one.com", "test", "visitor"); err != nil {
		t.Fatal(err)
	}
	conf := a.renderSite(m, false, false)
	for _, want := range []string{"auth_basic $hostq_test;", "auth_basic_user_file " + a.testPasswordPath("staging.one.com"), "include " + a.testKeyPath("staging.one.com")} {
		if !strings.Contains(conf, want) {
			t.Errorf("lacks %s", want)
		}
	}
	if strings.Contains(conf, "remote_addr") || strings.Contains(conf, lookKey("staging.one.com")) || !strings.Contains(text(a.testKeyPath("staging.one.com")), lookKey("staging.one.com")) {
		t.Error("another website of the server gets in")
	}
	if strings.Contains(conf, "visitor") {
		t.Error("everybody on the server can read the password")
	}
	if m, _ := a.loadSiteMeta("one.com"); strings.Contains(a.renderSite(m, false, false), "auth_basic $") {
		t.Error("the live website asks for a password")
	}
	if err := a.saveTestPassword("staging.one.com", "test", "visitor"); err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSpace(text(a.testPasswordPath("staging.one.com")))
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "test:{SSHA}"))
	if err != nil || len(raw) != 28 {
		t.Fatalf("%q %v", line, err)
	}
	if sum := sha1.Sum(append([]byte("visitor"), raw[20:]...)); string(sum[:]) != string(raw[:20]) {
		t.Error("Nginx would not know the password")
	}
}

func TestSettingsOfTheCopy(t *testing.T) {
	old := "<?php define('WP_HOME','https://www.one.com'); define('X', \"/var/www/one.com/htdocs/x\"); // mail@one.com\ndefine('SMTP','mail.one.com'); define('A','one.com.au'); $h = ['one.com','one.com'];"
	got := retarget(old, quotedHosts([]string{"one.com", "www.one.com"}), "staging.one.com", "/var/www/one.com", "/var/www/staging.one.com")
	want := "<?php define('WP_HOME','https://staging.one.com'); define('X', \"/var/www/staging.one.com/htdocs/x\"); // mail@one.com\ndefine('SMTP','mail.one.com'); define('A','one.com.au'); $h = ['staging.one.com','staging.one.com'];"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	for text, network := range map[string]bool{"define( 'MULTISITE', true );": true, "// define('MULTISITE', true);": false, "define('WP_ALLOW_MULTISITE', true);": false} {
		if multisiteRe.MatchString(text) != network {
			t.Errorf("%s: %v", text, !network)
		}
	}
}

func TestRulesOfTheCopy(t *testing.T) {
	r := rulesForCopy(WebRules{HSTS: true, NoXMLRPC: true, Rules: "location /x { return 404; }", Redirects: []WebRedirect{{From: "/a", To: "/b"}, {From: "/shop", To: "https://one.com/shop"}}})
	if r.HSTS || !r.NoXMLRPC || r.Rules == "" || len(r.Redirects) != 1 || r.Redirects[0].To != "/b" {
		t.Errorf("%+v", r)
	}
}

func TestFilesOfTheCopy(t *testing.T) {
	a, live, copied := copySites(t)
	in := func(root string, p string) string { return filepath.Join(root, filepath.FromSlash(p)) }
	put(t, in(live, "wp-content/plugins/shop/shop.php"), "1")
	put(t, in(live, "wp-content/object-cache.php"), "live Redis")
	put(t, in(live, "wp-content/mu-plugins/hostq-cache.php"), "live")
	put(t, in(live, "wp-content/mu-plugins/own.php"), "own")
	put(t, in(live, "blog/wp-config.php"), "another database")
	put(t, in(live, ".user.ini"), "auto_prepend_file='"+filepath.ToSlash(live)+"/x.php'")
	put(t, in(copied, "wp-content/plugins/tried/tried.php"), "old try")
	put(t, in(copied, "wp-content/mu-plugins/hostq-copy.php"), "quiet")
	folder := func(d string) string { return filepath.ToSlash(filepath.Join(a.cfg.WebRoot, d)) }
	c := &treeCopy{a: a, from: live, to: copied, skip: ownFiles("."), change: retargetFiles([]string{"one.com"}, "staging.one.com", folder("one.com"), folder("staging.one.com"))}
	if err := c.dropOthers(""); err != nil {
		t.Fatal(err)
	}
	if err := c.run(); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{"wp-content/plugins/shop/shop.php": "1", "wp-content/object-cache.php": "", "wp-content/mu-plugins/hostq-cache.php": "", "wp-content/mu-plugins/own.php": "own",
		"blog/wp-config.php": "", "wp-content/plugins/tried/tried.php": "", "wp-content/mu-plugins/hostq-copy.php": "quiet", "wp-config.php": "<?php define('DB_NAME', 'hostq_staging');",
		".user.ini": "auto_prepend_file='" + filepath.ToSlash(copied) + "/x.php'"} {
		if got := text(in(copied, p)); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
}

func TestPuttingTheCodeLive(t *testing.T) {
	a, live, copied := copySites(t)
	in := func(root string, p string) string { return filepath.Join(root, filepath.FromSlash(p)) }
	for p, s := range map[string]string{"wp-content/plugins/shop/shop.php": "1", "wp-content/plugins/shop/old.php": "1", "wp-content/plugins/gone/a.php": "1", "wp-content/uploads/a.jpg": "live", "wp-content/uploads/new.jpg": "order",
		".htaccess": "live rules", "wp-content/mu-plugins/hostq-cache.php": "live", "own/page.html": "live", "wp-content/object-cache.php": "redis", "data/stock.csv": "today", "blog/wp-load.php": "new", "blog/wp-content/plugins/x.php": "new", "wp-content/languages/de.mo": "1"} {
		put(t, in(live, p), s)
	}
	for p, s := range map[string]string{"wp-content/plugins/shop/shop.php": "2", "wp-content/plugins/new/a.php": "2", "wp-content/uploads/a.jpg": "copy", "wp-content/uploads/b.jpg": "copy", "wp-content/themes/t/style.css": "url(http://staging.one.com/x)",
		".htaccess": "copy rules", "wp-content/mu-plugins/hostq-copy.php": "quiet", "data/stock.csv": "old", "data/new.csv": "copy", "blog/wp-load.php": "old", "blog/wp-content/plugins/gone.php": "old", "wp-content/languages/de.mo": "2", "wp-content/db.php": "copy"} {
		put(t, in(copied, p), s)
	}
	fakeWP(t, map[string]string{})
	from, err := a.placeOf("staging.one.com")
	if err != nil {
		t.Fatal(err)
	}
	to, err := a.placeOf("one.com")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := a.testCopyOf("one.com")
	home := &url.URL{Scheme: "https", Host: "one.com", Path: "/"}
	if err := a.bringLive(m, from, to, ".", false, "", "", home, home); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]string{"wp-content/plugins/shop/shop.php": "2", "wp-content/plugins/shop/old.php": "", "wp-content/plugins/gone/a.php": "", "wp-content/plugins/new/a.php": "2", "wp-content/uploads/a.jpg": "live", "wp-content/uploads/new.jpg": "order",
		"wp-content/uploads/b.jpg": "copy", ".htaccess": "live rules", "wp-content/mu-plugins/hostq-cache.php": "live", "wp-content/mu-plugins/hostq-copy.php": "", "own/page.html": "live", "wp-content/object-cache.php": "redis",
		"data/stock.csv": "today", "data/new.csv": "copy", "blog/wp-load.php": "new", "blog/wp-content/plugins/gone.php": "", "wp-content/languages/de.mo": "2", "wp-content/db.php": ""} {
		if got := text(in(live, p)); got != want {
			t.Errorf("%s: %q, want %q", p, got, want)
		}
	}
	if !strings.Contains(text(filepath.Join(live, "wp-config.php")), "hostq_one_com") {
		t.Error("the live website uses the database of the copy")
	}
}

func TestTheLiveWebsiteComesBack(t *testing.T) {
	a, live, _ := copySites(t)
	in := func(p string) string { return filepath.Join(live, filepath.FromSlash(p)) }
	put(t, in("wp-config.php"), "<?php") // no database
	put(t, in("wp-content/plugins/shop/shop.php"), "1")
	a.cache.invalidate()
	site, _ := a.findSite("one.com")
	backup, err := a.createSiteBackup(site)
	if err != nil {
		t.Fatal(err)
	}
	put(t, in("wp-content/plugins/shop/shop.php"), "2")
	put(t, in("wp-content/plugins/shop/lib/deep/new.php"), "2")
	put(t, in("wp-content/mu-plugins/breaks.php"), "2")
	put(t, in("wp-content/uploads/order.pdf"), "an order that came meanwhile")
	if err := a.takeBack(site, backup, "files", "."); err != nil {
		t.Fatal(err)
	}
	for p, there := range map[string]bool{"wp-content/plugins/shop/lib": false, "wp-content/mu-plugins/breaks.php": false, "wp-content/uploads/order.pdf": true, "wp-content/plugins/shop": true} {
		if system.PathTaken(in(p)) != there {
			t.Errorf("%s: %v", p, !there)
		}
	}
	if text(in("wp-content/plugins/shop/shop.php")) != "1" {
		t.Error("the new code stays")
	}
}

func TestTheWebFolderOfAnAppComesBack(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "app", "public")
	addTestSite(t, a, SiteMeta{Domain: "one.com", Root: root})
	put(t, filepath.Join(filepath.Dir(root), "composer.json"), "{}")
	for _, p := range []string{"wp-load.php", "wp-admin/a.php", "wp-content/plugins/shop/shop.php"} {
		put(t, filepath.Join(root, filepath.FromSlash(p)), "1")
	}
	a.cache.invalidate()
	site, _ := a.findSite("one.com")
	backup, err := a.createSiteBackup(site)
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(root, "wp-admin", "b.php"), "2")
	if _, files, _ := namesInBackup(backup); files != "files/public" {
		t.Fatalf("this test is about another folder: %s", files)
	}
	if err := a.takeBack(site, backup, "files", "."); err != nil {
		t.Fatal(err)
	}
	for p, there := range map[string]bool{"wp-admin/a.php": true, "wp-content/plugins/shop/shop.php": true, "wp-admin/b.php": false} {
		if system.PathTaken(filepath.Join(root, filepath.FromSlash(p))) != there {
			t.Errorf("%s: %v", p, !there)
		}
	}
	if err := a.takeBack(site, backup, "files", "wordpress"); err == nil {
		t.Error("looks for WordPress where it is not, and deletes")
	}
}

func TestTablesThatStayLive(t *testing.T) {
	mine := []string{"wp_options", "wp_posts", "wp_actionscheduler_actions", "wp_forms", "wp_blog_options", "wp_blog_posts", "wp_mailpoet_sending_queues", "own"}
	there := []string{"wp_options", "wp_posts", "wp_actionscheduler_actions", "wp_blog_options", "wp_blog_posts"}
	if got := strings.Join(liveTables(mine, there, "wp_"), " "); got != "wp_actionscheduler_actions wp_blog_options wp_blog_posts" {
		t.Error(got)
	}
	if got := strings.Join(liveTables(mine, there, "wp_blog_"), " "); got != "wp_options wp_posts wp_actionscheduler_actions wp_forms wp_mailpoet_sending_queues" {
		t.Error(got)
	}
}

func TestTheBackupHoldsTheDatabase(t *testing.T) {
	for text, want := range map[string]bool{`{"databases":"a shop"}`: true, `{"databases":"shop2"}`: false, `{"databases":"shop","missing":"shop"}`: false, `{}`: false} {
		p := filepath.Join(t.TempDir(), "b.zip")
		f, _ := os.Create(p)
		zw := zip.NewWriter(f)
		_ = addZipBytes(zw, "manifest.json", []byte(text))
		_ = zw.Close()
		_ = f.Close()
		if backupHolds(p, "shop") != want {
			t.Errorf("%s: %v", text, !want)
		}
	}
}

func TestACopyThatIsNotAllowed(t *testing.T) {
	a, live, _ := copySites(t)
	site, _ := a.findSite("one.com")
	if _, err := a.makeTestCopy(site, "other.one.com"); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("a second copy: %v", err)
	}
	if m, ok := a.loadSiteMeta("staging.one.com"); !ok || m.Test == nil {
		t.Error("a refused copy deleted the first one")
	}
	copied, _ := a.findSite("staging.one.com")
	if _, err := a.makeTestCopy(copied, "x.one.com"); err == nil {
		t.Error("a copy of a copy")
	}
	put(t, filepath.Join(live, "wp-config.php"), "<?php require 'secret.php';")
	if _, err := a.placeOf("one.com"); err == nil {
		t.Error("would use the live database")
	}
	// The copy says that it uses the live database, for example after a restore.
	put(t, filepath.Join(live, "wp-config.php"), "<?php define('DB_NAME', 'hostq_staging');")
	if _, err := a.putLive("one.com", true, 99); err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Errorf("%v", err)
	}
	r := httptest.NewRequest(http.MethodPost, "/site-tool", nil)
	if _, err := a.copyTool(r, site, true, "wp-copy-delete"); err == nil {
		t.Error("a customer may do it")
	}
}

func TestCopyPage(t *testing.T) {
	a, live, _ := copySites(t)
	fakeWP(t, map[string]string{"eval": `HOSTQ-NEWS{"orders":2,"comments":1,"users":0,"pages":0}`})
	for _, d := range []string{"one.com", "staging.one.com"} {
		a.cache.set(wpStateKey(d), WPState{Path: live, Version: "6.9"}, time.Hour)
		w := httptest.NewRecorder()
		a.siteManager(w, httptest.NewRequest("GET", "/site?domain="+d+"&tab=wordpress&part=copy", nil))
		for _, want := range []string{"visitor", "2 new or changed orders and 1 comment", "form entries", "wp-copy-code", "wp-copy-all", `name="seen" value="3"`, "wp-copy-delete"} {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s lacks %s", d, want)
			}
		}
	}
	w := httptest.NewRecorder()
	a.siteManager(w, httptest.NewRequest("GET", "/site?domain=staging.one.com", nil))
	if !strings.Contains(w.Body.String(), "Test copy of one.com") {
		t.Error("nothing says that it is a copy")
	}
	if asked := a.runWPCron(func(host, _ string, _ bool, _ time.Duration) (int, string, error) {
		if host == "staging.one.com" {
			t.Error("starts the planned tasks of the copy")
		}
		return 200, "", nil
	}); asked != 0 && runtime.GOOS == "windows" {
		t.Logf("asked %d", asked)
	}
}

func TestTheWebsiteIsClosedForAnHourAtMost(t *testing.T) {
	a := siteTestApp(t)
	_, root := wpTestSite(t, a)
	if err := closeForNow(root, "www.one.com"); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, ".maintenance")
	if s := text(p); !strings.Contains(s, "$upgrading = ") || strings.Contains(s, "time()") || strings.Contains(s, lookKey("one.com")) {
		t.Errorf("%q", s)
	}
	if dropMaintenance(root); system.PathTaken(p) {
		t.Error("stays closed")
	}
	if _, err := os.Stat(root); err != nil || !strings.Contains(assets.CopyPlugin, "pre_wp_mail") {
		t.Error("the plugin lets emails go")
	}
}
