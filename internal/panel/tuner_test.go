package panel

import (
	"archive/zip"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/tuner"
)

func TestCompiledCodeGrowsWithTheWebsites(t *testing.T) {
	for _, c := range []struct{ mem, sites, least int }{{957, 1, 64}, {957, 3, 88}, {957, 5, 136}, {957, 9, 224}, {1980, 10, 256}, {3900, 15, 376}, {480, 3, 64}} {
		p := tuner.Make(tuner.Input{MemMB: c.mem, CPUs: 1, PHP: []tuner.PHPUse{{Version: "8.4", Sites: c.sites}}})
		if s := p.PHP[0]; s.OPcacheMB < c.least || s.OPcacheMB > c.mem/4 || s.Workers < 3 || p.TotalMB() > c.mem {
			t.Errorf("%d MB with %d websites: %+v", c.mem, c.sites, s)
		}
	}
	if s := tuner.Make(tuner.Input{MemMB: 957, CPUs: 1, PHP: []tuner.PHPUse{{Version: "8.4", Admin: true, Sites: 0}}}).PHP[0]; s.OPcacheMB != 16 {
		t.Errorf("phpMyAdmin alone gets %d MB", s.OPcacheMB)
	}
}

// tuneServerForTest is a small Debian server made of files. The programs on it
// always succeed, unless fail names one.
func tuneServerForTest(t *testing.T) (a *App, calls *[]string, fail map[string]error) {
	t.Helper()
	a = siteTestApp(t)
	oldRoot, oldRun, oldWait, oldFPM := tuneRoot, tuneRun, tuneWait, phpFPMDir
	t.Cleanup(func() { tuneRoot, tuneRun, tuneWait, phpFPMDir = oldRoot, oldRun, oldWait, oldFPM })
	tuneRoot, tuneWait = t.TempDir(), 0
	phpFPMDir = onServer("/usr/sbin")
	for name, body := range map[string]string{
		"/proc/meminfo":                           "MemTotal:  980000 kB\nMemAvailable: 400000 kB\n",
		"/proc/sys/vm/swappiness":                 "60\n",
		"/proc/sys/net/core/somaxconn":            "4096\n",
		"/etc/nginx/nginx.conf":                   "include /etc/nginx/modules-enabled/*.conf;\nevents {\n\tworker_connections 768;\n}\nhttp {\n\tgzip on;\n}\n",
		"/etc/nginx/snippets/hostq-pma.conf":      "fastcgi_pass unix:/run/php/php8.3-fpm.sock;",
		"/etc/mysql/mariadb.conf.d/50-server.cnf": "[mysqld]\nbind-address = 127.0.0.1\n",
		"/etc/redis/redis.conf":                   "bind 127.0.0.1\n# maxmemory <bytes>\n",
		"/usr/bin/redis-server":                   "",
	} {
		put(t, onServer(name), body)
	}
	for _, v := range []string{"8.2", "8.3", "8.4"} {
		put(t, onServer("/etc/php/"+v+"/fpm/pool.d/www.conf"), "[www]\nlisten = /run/php/php"+v+"-fpm.sock\npm = dynamic\npm.max_children = 5\n;pm.max_requests = 500\n")
		put(t, onServer("/usr/sbin/php-fpm"+v), "")
	}
	calls, fail = &[]string{}, map[string]error{}
	stopped := map[string]bool{}
	tuneRun = func(name string, args ...string) (string, error) {
		line := name + " " + strings.Join(args, " ")
		*calls = append(*calls, line)
		if err := fail[line]; err != nil {
			return "", err
		}
		switch {
		case strings.HasPrefix(line, "systemctl disable --now "):
			stopped[args[2]] = true
		case strings.HasPrefix(line, "systemctl enable --now "):
			delete(stopped, args[2])
		case strings.HasPrefix(line, "systemctl is-active "):
			if stopped[args[1]] {
				return "inactive", errors.New("exit 3")
			}
			return "active", nil
		case strings.HasPrefix(line, "redis-cli CONFIG"):
			return "OK", nil
		}
		return "", nil
	}
	addTestSite(t, a, SiteMeta{Domain: "one.com", PHPVersion: "8.4"})
	return a, calls, fail
}

func called(calls *[]string, line string) bool {
	for _, c := range *calls {
		if c == line {
			return true
		}
	}
	return false
}

func serverFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	_ = filepath.Walk(tuneRoot, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && !strings.Contains(p, "hostq"+string(os.PathSeparator)+"tuning-") {
			files[p] = text(p)
		}
		return nil
	})
	return files
}

func TestTuneAndUndo(t *testing.T) {
	a, calls, _ := tuneServerForTest(t)
	before := serverFiles(t)
	if a.tuneNotice() == "" {
		t.Error("an untuned server is not mentioned")
	}
	rep, err := a.tuneServer()
	if err != nil || rep.Failed {
		t.Fatal(err, rep)
	}
	state, ok := a.tuneState()
	if !ok || state.MemMB != 957 || strings.Join(state.StoppedPHP, " ") != "8.2" || state.Sysctl["vm.swappiness"] != "60" {
		t.Fatalf("%+v", state)
	}
	if !called(calls, "systemctl disable --now php8.2-fpm") || called(calls, "systemctl disable --now php8.3-fpm") || called(calls, "systemctl disable --now php8.4-fpm") {
		t.Error("the wrong PHP versions were switched off")
	}
	if a.tuneNotice() != "" {
		t.Error(a.tuneNotice())
	}
	if s := readServer(nginxMainFile); !strings.Contains(s, "worker_connections 2048;") {
		t.Error(s)
	}
	if s := readServer(nginxTuneFile); !strings.Contains(s, "gzip_types ") || strings.Contains(s, "gzip on;") {
		t.Error("gzip is on already, and Nginx refuses it twice:\n" + s)
	}
	if s := readServer(redisStore.Config); !strings.HasSuffix(s, redisStore.include()+"\n") || !strings.Contains(readServer(redisStore.Tuning), "allkeys-lru") {
		t.Error(s)
	}
	if readServer("/etc/php/8.4/fpm/pool.d/www.conf") != before[onServer("/etc/php/8.4/fpm/pool.d/www.conf")] {
		t.Error("a packaged file was changed")
	}
	// A second run finds nothing to do, so nothing restarts.
	*calls = nil
	if rep, err := a.tuneServer(); err != nil || strings.Contains(rep.String(), ": tuned") {
		t.Error(err, rep)
	}
	if called(calls, "systemctl restart mariadb") {
		t.Error("the database was restarted for nothing")
	}
	// The droplet got more memory.
	put(t, onServer("/proc/meminfo"), "MemTotal: 2007000 kB\n")
	if !strings.Contains(a.tuneNotice(), "changed") {
		t.Error("a new size is not noticed")
	}
	if rep, err := a.tuneServer(); err != nil || rep.Failed || !strings.Contains(readServer(mariadbTuneFile), "innodb_buffer_pool_size = 384M") {
		t.Error(err, rep, readServer(mariadbTuneFile))
	}
	put(t, onServer("/proc/meminfo"), before[onServer("/proc/meminfo")])

	if rep := a.untuneServer(); rep.Failed {
		t.Fatal(rep)
	}
	after := serverFiles(t)
	for p, want := range before {
		if after[p] != want {
			t.Errorf("%s is not as it was:\n%s", p, after[p])
		}
		delete(after, p)
	}
	for p := range after {
		t.Errorf("%s was left behind", p)
	}
	if !called(calls, "systemctl enable --now php8.2-fpm") || !called(calls, "sysctl -q -w vm.swappiness=60") {
		t.Error("not everything was put back")
	}
	if _, ok := a.tuneState(); ok {
		t.Error("still counts as tuned")
	}
}

func TestFailedPartGoesBack(t *testing.T) {
	for _, bad := range []struct{ line, part, file string }{
		{"nginx -t", "Nginx", nginxTuneFile},
		{"php-fpm8.4 -t", "PHP 8.4", "/etc/php/8.4/fpm/pool.d/zz-hostq-tuning.conf"},
		{mysqlBin() + " -N -B -e SELECT 1", "MariaDB", mariadbTuneFile},
	} {
		a, calls, fail := tuneServerForTest(t)
		fail[bad.line] = errors.New("no good")
		main := readServer(nginxMainFile)
		rep, err := a.tuneServer()
		if err != nil || !rep.Failed || !strings.Contains(rep.String(), bad.part+": failed") {
			t.Fatalf("%s: %v %s", bad.part, err, rep)
		}
		if system.FileExists(onServer(bad.file)) {
			t.Errorf("%s: the bad file is still there", bad.part)
		}
		if bad.part == "Nginx" && readServer(nginxMainFile) != main {
			t.Error("nginx.conf was not put back")
		}
		if bad.part == "Nginx" && called(calls, "systemctl reload nginx") {
			t.Error("Nginx was reloaded with settings it refused")
		}
		// The others are not held back by it.
		if bad.part != "Nginx" && !system.FileExists(onServer(nginxTuneFile)) {
			t.Error("Nginx was not tuned")
		}
	}
}

// The firewall's table of connections must not turn visitors away.
func TestRoomForConnections(t *testing.T) {
	a, calls, _ := tuneServerForTest(t)
	put(t, onServer("/proc/sys/net/netfilter/nf_conntrack_max"), "8192\n")
	put(t, onServer("/proc/sys/net/netfilter/nf_conntrack_tcp_timeout_time_wait"), "120\n")
	if rep, err := a.tuneServer(); err != nil || rep.Failed {
		t.Fatal(err, rep)
	}
	if s := readServer(sysctlTuneFile); !strings.Contains(s, "nf_conntrack_max = 65536") || !strings.Contains(s, "time_wait = 30") || !strings.Contains(readServer(modulesTuneFile), "\nnf_conntrack\n") {
		t.Error(s, readServer(modulesTuneFile))
	}
	if !called(calls, "sysctl -q -w net.netfilter.nf_conntrack_max=65536") {
		t.Error(*calls)
	}
	if rep := a.untuneServer(); rep.Failed || system.FileExists(onServer(modulesTuneFile)) || !called(calls, "sysctl -q -w net.netfilter.nf_conntrack_max=8192") {
		t.Error("not undone", rep)
	}
	put(t, onServer("/proc/sys/net/netfilter/nf_conntrack_max"), "262144\n")
	for _, kv := range sysctlWanted() {
		if strings.HasSuffix(kv[0], "_max") {
			t.Error("a bigger table was made smaller")
		}
	}
}

func TestOperatorsSettingsWin(t *testing.T) {
	a, _, _ := tuneServerForTest(t)
	put(t, onServer("/etc/mysql/mariadb.conf.d/60-mine.cnf"), "[mariadbd]\ninnodb-buffer-pool-size=200M\n")
	put(t, onServer("/etc/redis/redis.conf"), "maxmemory 50mb\n")
	put(t, onServer("/etc/php/8.4/fpm/pool.d/www.conf"), "[www]\nlisten = /run/php/php8.4-fpm.sock\npm = static\npm.max_children = 9\n")
	put(t, onServer("/etc/php/8.2/fpm/pool.d/app.conf"), "[app]\nlisten = 127.0.0.1:9000\n")
	put(t, onServer("/etc/sysctl.d/99-mine.conf"), "vm.swappiness=30\n")
	put(t, onServer("/etc/nginx/conf.d/mine.conf"), "fastcgi_buffer_size 128k;\n")
	rep, err := a.tuneServer()
	if err != nil || rep.Failed {
		t.Fatal(err, rep)
	}
	for file, not := range map[string]string{mariadbTuneFile: "innodb_buffer_pool_size", "/etc/php/8.4/fpm/pool.d/zz-hostq-tuning.conf": "max_children", nginxTuneFile: "fastcgi_buffer"} {
		if s := readServer(file); s == "" || strings.Contains(s, not) {
			t.Errorf("%s: %s", file, s)
		}
	}
	if system.FileExists(onServer(redisStore.Tuning)) || system.FileExists(onServer(sysctlTuneFile)) {
		t.Error("a limit of the operator was replaced")
	}
	if s, _ := a.tuneState(); len(s.StoppedPHP) > 0 {
		t.Error("a PHP version with a pool of its own was switched off")
	}
}

func TestQueuesInRedisAreKept(t *testing.T) {
	a, _, _ := tuneServerForTest(t)
	site, _ := a.findSite("one.com")
	put(t, filepath.Join(filepath.Dir(site.Root), ".env"), "QUEUE_CONNECTION=\"redis\"\n")
	if got := a.redisPolicy(); got != "volatile-lru" {
		t.Fatal(got)
	}
}

func TestSwitchedOffPHPStartsForAWebsite(t *testing.T) {
	a, calls, _ := tuneServerForTest(t)
	if _, err := a.tuneServer(); err != nil {
		t.Fatal(err)
	}
	if err := startPHP("8.2"); err != nil || !called(calls, "systemctl enable --now php8.2-fpm") {
		t.Error(err, *calls)
	}
	*calls = nil
	addTestSite(t, a, SiteMeta{Domain: "two.com", PHPVersion: "8.2"})
	a.cache.invalidate()
	a.retunePHP()
	if s := readServer("/etc/php/8.2/fpm/pool.d/zz-hostq-tuning.conf"); !strings.Contains(s, "max_children") || !called(calls, "systemctl reload-or-restart php8.4-fpm") {
		t.Error("the memory was not shared again:", s)
	}
}

func TestNewWebsiteGetsRoomForItsCode(t *testing.T) {
	a, _, _ := tuneServerForTest(t)
	if _, err := a.tuneServer(); err != nil {
		t.Fatal(err)
	}
	a.retunePHP()
	was := readServer("/etc/php/8.4/fpm/conf.d/99-hostq-tuning.ini")
	for _, d := range []string{"n1.com", "n2.com", "n3.com", "n4.com", "n5.com"} {
		addTestSite(t, a, SiteMeta{Domain: d, PHPVersion: "8.4"})
	}
	a.cache.invalidate()
	a.retunePHP()
	if now := readServer("/etc/php/8.4/fpm/conf.d/99-hostq-tuning.ini"); now == was {
		t.Error("five more websites, and the same room:", now)
	}
}

// The rule for cookies, as Nginx reads it.
func TestOnlyAnonymousVisitorsGetStoredPages(t *testing.T) {
	pattern := func(before string) *regexp.Regexp {
		i := strings.Index(cacheRules, before) + len(before)
		return regexp.MustCompile(cacheRules[i : i+strings.Index(cacheRules[i:], `") {`)])
	}
	harmless := pattern(`$http_cookie !~ "`)
	for cookie, stored := range map[string]bool{
		"":                                     true,
		"_ga=GA1.2.3; _gid=1":                  true,
		"_ga_ABC=1;_fbp=fb.1; cmplz_banner=x":  true,
		"sbjs_current=typ%3Dtypein; tk_ai=abc": true,
		"PHPSESSID=abc":                        false,
		"_ga=1; my_shop_login=7":               false,
		"wordpress_logged_in_12=bob":           false,
		"woocommerce_items_in_cart=1; _ga=2":   false,
		"laravel_session=1":                    false,
		"x_ga=1":                               false,
		"comment_author_1=bob":                 false,
		"_ga=1; =odd; session=2":               false,
	} {
		if harmless.MatchString(cookie) != stored {
			t.Errorf("%q: stored should be %v", cookie, stored)
		}
	}
	private := regexp.MustCompile("(?i)" + pattern(`$request_uri ~* "`).String())
	for uri, skip := range map[string]bool{"/": false, "/shop/": false, "/cart/": true, "/en/checkout/pay?x=1": true, "/my-account": true, "/wp-admin/post.php": true, "/wp-login.php?a=1": true, "/cartoons/": false, "/blog/?next=/login": false, "/administration/": false} {
		if private.MatchString(uri) != skip {
			t.Errorf("%s: skip should be %v", uri, skip)
		}
	}
}

func TestSiteConfigCacheAndStaticFiles(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4", Cache: true}
	conf := a.renderSite(m, false, false)
	for want, times := range map[string]int{"set $hostq_skip": 5, "fastcgi_cache_bypass $hostq_skip;": 1, "fastcgi_no_cache $hostq_skip;": 1, "fastcgi_cache_lock on;": 1, "expires 7d;": 1, "expires $hostq_age;": 1} {
		if n := strings.Count(conf, want); n != times {
			t.Errorf("%s: %d times", want, n)
		}
	}
	if strings.Count(conf, "{") != strings.Count(conf, "}") {
		t.Error("the braces do not match")
	}
	m.Cache = false
	if c := a.renderSite(m, false, false); strings.Contains(c, "hostq_skip") {
		t.Error("cache rules without a cache")
	}
	for extra, static := range map[string]bool{
		"location /app/ { proxy_pass http://127.0.0.1:3000; }": false,
		"location / { try_files $uri =404; }":                  false,
		"expires 1y;":                                          false,
		"include /etc/nginx/mine.conf;":                        false,
		"location ~* \\.webp$ { add_header X-A 1; }":           true,
		"location = /x { return 204; }":                        true,
		"add_header X-Frame-Options DENY;":                     true,
	} {
		if err := a.saveExtraNginx("one.com", extra); err != nil {
			t.Fatal(err)
		}
		if c := a.renderSite(m, false, false); strings.Contains(c, "expires 7d;") != static {
			t.Errorf("%q: static rules should be %v", extra, static)
		}
	}
}

func TestVisitorsAreCountedOnce(t *testing.T) {
	old := nginxLogDir
	nginxLogDir = t.TempDir()
	defer func() { nginxLogDir = old }()
	day := time.Now().UTC().Format("02/Jan/2006")
	before := time.Now().UTC().AddDate(0, 0, -1).Format("02/Jan/2006")
	lines := ""
	for _, x := range [][2]string{{"1.1.1.1", day}, {"1.1.1.1", day}, {"2.2.2.2", day}, {"1.1.1.1", before}} {
		lines += x[0] + ` - - [` + x[1] + `:10:00:00 +0000] "GET / HTTP/1.1" 200 100 "-" "x"` + "\n"
	}
	put(t, filepath.Join(nginxLogDir, "one.com.access.log"), lines)
	got := readAnalytics("one.com", 7)
	if got.TotalHits != 4 || got.UniqueHits != 2 || got.Days[6].Unique != 2 || got.Days[5].Unique != 1 || got.TotalBytes != 400 {
		t.Fatalf("%+v", got)
	}
}

func TestPhotosAreNotCompressedAgain(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(root, "a.JPG"), strings.Repeat("x", 5000))
	put(t, filepath.Join(root, "a.php"), strings.Repeat("x", 5000))
	zipPath := filepath.Join(t.TempDir(), "x.zip")
	gently(func() {
		if err := a.writeBackup(zipPath, Site{Domain: "one.com", Root: root}, nil, ""); err != nil {
			t.Error(err)
		}
	})
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	found := 0
	for _, f := range zr.File {
		if want, ok := map[string]uint16{"files/a.JPG": zip.Store, "files/a.php": zip.Deflate}[f.Name]; ok {
			found++
			if f.Method != want || f.UncompressedSize64 != 5000 {
				t.Errorf("%s: method %d, %d bytes", f.Name, f.Method, f.UncompressedSize64)
			}
		}
	}
	if found != 2 {
		t.Error(found, "files")
	}
}

func TestPerformancePage(t *testing.T) {
	a, _, _ := tuneServerForTest(t)
	get := func() string {
		w := httptest.NewRecorder()
		a.performance(w, httptest.NewRequest("GET", "/performance", nil))
		return w.Body.String()
	}
	page := get()
	for _, want := range []string{"Not tuned yet", "MariaDB", "PHP 8.4", "Only for phpMyAdmin", "background:var(--c-purple)", `value="tune"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Contains(page, "ZgotmplZ") || strings.Contains(page, `value="undo"`) {
		t.Error("a refused value, or an undo with nothing to undo")
	}
	post := func(action string) string {
		r := httptest.NewRequest("POST", "/performance", strings.NewReader("action="+action))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.performance(w, r)
		return w.Header().Get(resultHeader)
	}
	if post("tune") != "" || !strings.Contains(get(), "Tuned for") || !strings.Contains(get(), `value="undo"`) {
		t.Error("tuning from the page")
	}
	if post("nonsense") != "failed" {
		t.Error("an unknown action did not fail")
	}
	if post("undo") != "" || !strings.Contains(get(), "Not tuned yet") {
		t.Error("undo from the page")
	}
}
