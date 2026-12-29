package panel

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Faults that a review of the commands for Ubuntu found.

func TestBareAddressLeadsToThePanel(t *testing.T) {
	plain := defaultAnswer("127.0.0.1:8090")
	if strings.Contains(plain, "302") || !strings.Contains(plain, "return 404") || defaultAnswer("[::1]:8090") != plain || defaultAnswer("localhost:1") != plain {
		t.Errorf("a closed panel is shown to visitors: %s", plain)
	}
	open := defaultAnswer("0.0.0.0:8090")
	if !strings.Contains(open, `return 302 https://$host:8090$request_uri;`) || !strings.Contains(open, "return 404") {
		t.Errorf("open: %s", open)
	}
	installer := text("../../install.sh")
	for _, conf := range []string{installer, text("pma.go")} {
		if n := len(defaultAnswerRe.FindAllString(conf, -1)); n < 1 {
			t.Error("the answer of the default website is not found")
		}
	}
	conf := "    location / {\n" + asPage + plain + "\n    }\n"
	moved := conf
	for _, addr := range []string{"0.0.0.0:8090", "0.0.0.0:8090", "[::]:9000", "127.0.0.1:9000"} {
		moved = defaultAnswerRe.ReplaceAllLiteralString(moved, asPage+defaultAnswer(addr))
		if want := "    location / {\n" + asPage + defaultAnswer(addr) + "\n    }\n"; moved != want {
			t.Errorf("%s:\n%s", addr, moved)
		}
	}
	if moved != conf {
		t.Error("a closed panel is still named")
	}
	link := strings.Index(installer, "sites-enabled/00-hostq-default")
	if gone := strings.Index(installer, "rm -f /etc/nginx/sites-enabled/default"); gone < 0 || link < gone {
		t.Error("two default websites at once: Nginx refuses that")
	}
}

func TestRealPackages(t *testing.T) {
	list := "nginx\tinstall ok installed\nnginx-core\tinstall ok installed\nnginx-common\tinstall ok installed\nnginx-light\tdeinstall ok config-files\nmariadb-server-10.6\tinstall ok installed\nmariadb-server-core-10.6\tinstall ok installed\n"
	for name, want := range map[string][]string{"nginx": {"nginx-core"}, "mariadb-server": {"mariadb-server-10.6"}, "redis-server": nil} {
		if got := realPackages(name, list); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSocketPorts(t *testing.T) {
	if got := socketPorts("Listen=0.0.0.0:2222 (Stream)\nListen=[::]:2222 (Stream)\nListen=/run/x (Stream)\n"); !reflect.DeepEqual(got, []int{2222}) {
		t.Error(got)
	}
}

func TestPanelPort(t *testing.T) {
	a := updateTestApp(t)
	t.Setenv("HOSTQ_ADDR", "0.0.0.0:9443")
	a.cfg.Addr = "0.0.0.0:9443"
	if got := a.panelPort(); got != 9443 {
		t.Error(got)
	}
}

func TestApacheSaysWhatItCannotDo(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(root, "index.php"), "<?php")
	if err := a.setSiteBackend("one.com", "apache"); err != nil {
		t.Fatal(err)
	}
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	site, ok := a.findSite("one.com")
	if !ok || site.Backend != "apache" {
		t.Fatalf("%v %+v", ok, site)
	}
	r := httptest.NewRequest("POST", "/site-action", strings.NewReader(url.Values{"domain": {"one.com"}, "action": {"cache-on"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.siteAction(w, r)
	if to, _ := url.QueryUnescape(w.Header().Get("Location")); w.Header().Get(resultHeader) != "failed" || !strings.Contains(to, "only with Nginx") {
		t.Errorf("%v %s", w.Header(), to)
	}
	if !strings.Contains(phpSaved(site), ".user.ini") || phpSaved(Site{}) != "PHP settings saved." {
		t.Error(phpSaved(site))
	}
}

// One wrong click must not delete a website.
func TestDeleteNeedsTheName(t *testing.T) {
	a := siteTestApp(t)
	home := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs", "index.html")
	put(t, home, "home")
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	remove := func(typed string) string {
		r := httptest.NewRequest("POST", "/site-action", strings.NewReader(url.Values{"domain": {"one.com"}, "action": {"delete"}, "typed": {typed}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.siteAction(w, r)
		return w.Header().Get("Location")
	}
	for _, wrong := range []string{"", "one", "two.com", "www.one.com"} {
		if to := remove(wrong); !system.PathTaken(home) || !strings.Contains(to, "Failed") {
			t.Fatalf("typing %q: %s", wrong, to)
		}
	}
	if remove("One.com "); system.PathTaken(home) {
		t.Error("the right name does not delete the website")
	}
}

func TestStyleSheetsAreCompressedOnce(t *testing.T) {
	a := siteTestApp(t)
	was := staticZipPath
	defer func() { staticZipPath = was }()
	staticZipPath = filepath.Join(t.TempDir(), "zone.conf")
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4"}
	if s := a.renderSite(m, false, false); strings.Contains(s, "HOSTQ_STATIC") || !strings.Contains(s, staticZipLocation) {
		t.Error("the store is used before Nginx knows it")
	}
	put(t, staticZipPath, staticZipConf)
	s := a.renderSite(m, false, false)
	for _, want := range []string{"proxy_cache HOSTQ_STATIC;", "$uri$is_args$args$hostq_gz", "server_name one.com.hostq-files;", "deny all;"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.Contains(s, staticZipLocation) || strings.Count(s, "{") != strings.Count(s, "}") || strings.Index(s, "server_name one.com www.one.com") > strings.Index(s, "hostq-files") {
		t.Error("the website's configuration is not in order")
	}
	m.User = "hqs-1"
	if s = a.renderSite(m, false, false); strings.Count(s, "disable_symlinks if_not_owner") != 2 {
		t.Error("links can leave the folder of a separated website")
	}
	// Only where Nginx does not send the file itself.
	off := regexp.MustCompile(`(?s)location ~\*? (\S+) \{\n\s+(?:expires \S+;\s+)?disable_symlinks off;.*?(fastcgi_pass|proxy_pass)`).FindAllStringSubmatch(s, -1)
	if len(off) != 2 || strings.Count(s, "disable_symlinks off;") != 2 {
		t.Errorf("links are allowed in the wrong places: %q", off)
	}
	put(t, a.ownRulesPath("one.com"), "location ~ \\.css$ { expires 1h; }")
	if s = a.renderSite(m, false, false); strings.Contains(s, "hostq-files") {
		t.Error("the website's own rules do not win")
	}
}

func TestStoredPagesAreCompressedOnce(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4", Cache: true}
	was := staticZipPath
	defer func() { staticZipPath = was }()
	staticZipPath = filepath.Join(t.TempDir(), "zone.conf")
	if s := a.renderSite(m, false, false); strings.Contains(s, "hostq_zip") || !strings.Contains(s, `$host$request_uri";`) {
		t.Error("used before Nginx knows it")
	}
	put(t, staticZipPath, staticZipConf)
	on := a.renderSite(m, false, false)
	for _, want := range []string{zipRemember, `fastcgi_param PHP_VALUE "zlib.output_compression=$hostq_zipped";`, `$hostq_page$hostq_zipped";`, "wp-content/advanced-cache.php) { set $hostq_zip Off; }", `if ($hostq_skip) { set $hostq_zip Off; }`} {
		if !strings.Contains(on, want) {
			t.Errorf("missing %s", want)
		}
	}
	if strings.LastIndex(on, "set $hostq_skip 1;") > strings.Index(on, "if ($hostq_skip) {") {
		t.Error("compression is decided before it is known who may get a stored page")
	}
	if err := a.saveSitePHPIni("one.com", "memory_limit = 128M\nzlib.output_compression = Off\n"); err != nil {
		t.Fatal(err)
	}
	if s := a.renderSite(m, false, false); strings.Contains(s, "compression=$hostq_zipped") || strings.Count(s, "PHP_VALUE") != 1 {
		t.Error("the website's own choice does not win")
	}
	m.Cache = false
	if s := a.renderSite(m, false, false); strings.Contains(s, "hostq_zip") {
		t.Error("compression without the page cache")
	}
}

func TestPhpMyAdminUsesThePHPOfTheWebsites(t *testing.T) {
	a := siteTestApp(t)
	for d, v := range map[string]string{"one.com": "8.5", "two.com": "8.5", "three.com": "8.2"} {
		addTestSite(t, a, SiteMeta{Domain: d, PHPVersion: v})
	}
	if got := strings.Join(a.pmaVersions(), " "); !strings.HasPrefix(got, "8.5 8.2 ") || len(a.pmaVersions()) != 4 {
		t.Error(got)
	}
}

func TestHowLongPagesAreKept(t *testing.T) {
	a := siteTestApp(t)
	for min, want := range map[int]string{0: " 10m;", 1: " 1m;", 5: " 5m;", -3: " 10m;", 999: " 10m;"} {
		if s := a.renderSite(SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4", Cache: true, CacheMin: min}, false, false); !strings.Contains(s, "fastcgi_cache_valid 200 301 302"+want) {
			t.Errorf("%d minutes: not%s", min, want)
		}
	}
	addTestSite(t, a, SiteMeta{Domain: "one.com", Cache: true, CacheMin: 1})
	addTestSite(t, a, SiteMeta{Domain: "two.com", Cache: true})
	one, _ := a.findSite("one.com")
	two, _ := a.findSite("two.com")
	if one.CacheMin != 1 || two.CacheMin != 10 {
		t.Error(one.CacheMin, two.CacheMin)
	}
}

func TestLaravelDoesNotShowItsErrors(t *testing.T) {
	a := siteTestApp(t)
	dir := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(dir, "artisan"), "")
	put(t, filepath.Join(dir, "public", "index.php"), "")
	addTestSite(t, a, SiteMeta{Domain: "one.com", Root: filepath.Join(dir, "public")})
	site, _ := a.findSite("one.com")
	env := filepath.Join(dir, ".env")
	for line, open := range map[string]bool{"APP_DEBUG=true": true, "APP_DEBUG = \"true\"": true, "APP_DEBUG=(true)": true, "APP_DEBUG=false": false, "#APP_DEBUG=true": false, "MY_APP_DEBUG=true": false, "": false} {
		put(t, env, "APP_NAME=x\n"+line+"\nDB_PASSWORD=p\n")
		if got := a.laravelDebug(site) != ""; got != open {
			t.Errorf("%q: %v", line, got)
		}
	}
	put(t, env, "APP_NAME=x\nAPP_DEBUG=true\nDB_PASSWORD=p\n")
	if err := a.hideLaravelErrors(site); err != nil || text(env) != "APP_NAME=x\nAPP_DEBUG=false\nDB_PASSWORD=p\n" {
		t.Errorf("%v %q", err, text(env))
	}
}

func TestWordPressInAFolder(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(root, "index.html"), "home")
	for _, name := range []string{"wp-config.php", "wp-load.php"} {
		put(t, filepath.Join(root, "blog", name), "<?php")
	}
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	site, _ := a.findSite("one.com")
	if got := a.checkWordPressFiles(site); got.Summary == "Not a WordPress install." || got.Path != filepath.Join(root, "blog") {
		t.Errorf("%+v", got)
	}
	remove := func(typed string) {
		r := httptest.NewRequest("POST", "/wordpress", strings.NewReader(url.Values{"domain": {"one.com"}, "action": {"delete"}, "typed": {typed}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		a.wordpress(httptest.NewRecorder(), r)
	}
	for _, wrong := range []string{"", "one", "two.com"} {
		if remove(wrong); !system.PathTaken(filepath.Join(root, "blog", "wp-config.php")) {
			t.Fatalf("deleted after typing %q", wrong)
		}
	}
	remove(" One.com ")
	if left, _ := os.ReadDir(filepath.Join(root, "blog")); len(left) != 0 || text(filepath.Join(root, "index.html")) != "home" {
		t.Errorf("%d files of WordPress are left, or the rest of the website is gone", len(left))
	}
}
