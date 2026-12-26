package panel

import (
	"archive/zip"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestPlansFitTheServer(t *testing.T) {
	sizes := map[string][]int{"512 MB": {460, 512, 699}, "1 GB": {700, 957, 1024, 1399}, "2 GB": {1400, 1960, 2048}, "4 GB": {2800, 3900, 4096, 5999}, "8 GB or more": {6000, 7900, 8192, 16000, 64000}}
	uses := [][]phpUse{
		{{Version: "8.4", Sites: 1}},
		{{Version: "8.3", Admin: true}, {Version: "8.4", Sites: 3}},
	}
	for tier, mems := range sizes {
		for _, mem := range mems {
			for _, cpus := range []int{0, 1, 2, 8} {
				for _, php := range uses {
					for _, extra := range []bool{false, true} {
						p := makePlan(tuneInput{MemMB: mem, CPUs: cpus, PHP: php, Redis: extra, Apache: extra && mem >= 700})
						name := fmt.Sprintf("%d MB, %d cores, %d PHP, extra %v", mem, cpus, len(php), extra)
						if p.Tier != tier {
							t.Errorf("%s: tier %s, want %s", name, p.Tier, tier)
						}
						if p.TotalMB() > mem {
							t.Errorf("%s: %d MB is more than there is: %+v", name, p.TotalMB(), p)
						}
						for what, v := range map[string]int{"pool": p.BufferPoolMB, "connections": p.MaxConnections - 29, "tmp": p.TmpTableMB, "worker": p.WorkerMB, "reserve": p.ReserveMB} {
							if v < 1 {
								t.Errorf("%s: %s is %d", name, what, v)
							}
						}
						for _, s := range p.PHP {
							if s.Workers < 1 || s.OPcacheMB < 8 {
								t.Errorf("%s: PHP %s got %+v", name, s.Version, s)
							}
						}
						if extra && p.RedisMB < 1 {
							t.Errorf("%s: Redis has no limit", name)
						}
						if p.Workers() > 20*maxInt(cpus, 1) {
							t.Errorf("%s: %d workers", name, p.Workers())
						}
					}
				}
			}
		}
	}
}

func TestCompiledCodeGrowsWithTheWebsites(t *testing.T) {
	for _, c := range []struct{ mem, sites, least int }{{957, 1, 64}, {957, 3, 88}, {957, 5, 136}, {957, 9, 224}, {1980, 10, 256}, {3900, 15, 376}, {480, 3, 64}} {
		p := makePlan(tuneInput{MemMB: c.mem, CPUs: 1, PHP: []phpUse{{Version: "8.4", Sites: c.sites}}})
		if s := p.PHP[0]; s.OPcacheMB < c.least || s.OPcacheMB > c.mem/4 || s.Workers < 3 || p.TotalMB() > c.mem {
			t.Errorf("%d MB with %d websites: %+v", c.mem, c.sites, s)
		}
	}
	if s := makePlan(tuneInput{MemMB: 957, CPUs: 1, PHP: []phpUse{{Version: "8.4", Admin: true, Sites: 0}}}).PHP[0]; s.OPcacheMB != 16 {
		t.Errorf("phpMyAdmin alone gets %d MB", s.OPcacheMB)
	}
}

func TestPlanOfOneGB(t *testing.T) {
	p := makePlan(tuneInput{MemMB: 957, CPUs: 1, PHP: []phpUse{{Version: "8.4", Sites: 3}, {Version: "8.3", Admin: true}}})
	site, _ := p.share("8.4")
	pma, _ := p.share("8.3")
	if site.Workers < 4 || pma.Workers > 3 || site.Workers <= pma.Workers || p.BufferPoolMB != 128 {
		t.Fatalf("%+v", p)
	}
	// Many PHP versions on a tiny server: everybody gets one, and it says so.
	many := makePlan(tuneInput{MemMB: 460, CPUs: 1, Redis: true, PHP: []phpUse{{Version: "8.2", Sites: 1}, {Version: "8.3", Sites: 1}, {Version: "8.4", Sites: 1}, {Version: "8.5", Sites: 1}}})
	if many.Workers() != 4 || many.FreeMB() >= 0 {
		t.Fatalf("%d workers, %d MB free", many.Workers(), many.FreeMB())
	}
	// A server that needed more connections before keeps them.
	if p := makePlan(tuneInput{MemMB: 957, CPUs: 1, PeakConnections: 90}); p.MaxConnections != 100 {
		t.Fatal(p.MaxConnections)
	}
	// Nothing known about PHP must not give an empty plan.
	if p := makePlan(tuneInput{MemMB: 957}); p.Workers() < 1 {
		t.Fatal(p)
	}
}

func TestConfigFilesHaveNoEmptyValues(t *testing.T) {
	for _, mem := range []int{460, 957, 1960, 3900, 7900} {
		p := makePlan(tuneInput{MemMB: mem, CPUs: 1, Redis: true, Apache: true, PHP: []phpUse{{Version: "8.4", Sites: 2}, {Version: "8.3", Admin: true}}})
		none := map[string]bool{}
		for _, text := range []string{p.phpPoolConf("8.4", false), p.phpPoolConf("8.3", false), p.phpPoolConf("8.2", false), p.phpIni("8.4", none), p.mariadbConf(none), p.nginxConf(none), p.apacheConf(), p.redisConf("allkeys-lru", p.RedisMB)} {
			if !strings.Contains(text, tuneMark) {
				t.Errorf("not marked as hostQ's: %s", text)
			}
			if bad := regexp.MustCompile(`(?m)(=\s*$|%!|-\d+M|\s0M|max_children = 0|Workers 0|ServerLimit 0|memory 0)`).FindString(text); bad != "" {
				t.Errorf("%d MB: %q in\n%s", mem, bad, text)
			}
		}
		pool := p.phpPoolConf("8.4", false)
		if mem < 2800 != strings.Contains(pool, "pm = ondemand") {
			t.Errorf("%d MB: %s", mem, pool)
		}
	}
	p := makePlan(tuneInput{MemMB: 957})
	if text := p.phpPoolConf("8.4", true); strings.Contains(text, "[") {
		t.Errorf("the operator's own pool was changed: %s", text)
	}
	if text := p.mariadbConf(map[string]bool{"innodb_buffer_pool_size": true}); strings.Contains(text, "innodb_buffer_pool_size") || !strings.Contains(text, "max_connections") {
		t.Error(text)
	}
	// Database users are made for localhost, and some apps connect to 127.0.0.1.
	if strings.Contains(p.mariadbConf(map[string]bool{}), "skip_name_resolve") || strings.Contains(p.mariadbConf(map[string]bool{}), "flush_log") {
		t.Error("a setting that can break websites or lose orders")
	}
}

func TestOwnSettingsAreFound(t *testing.T) {
	main := "user www-data;\nevents { worker_connections 768; }\nhttp {\n  # gzip_types text/plain;\n  gzip on; log_format x '$a; { keepalive_timeout';\n  map $a $b { default 1; open_file_cache 2; }\n  server { fastcgi_buffers 4 4k; }\n}\n"
	got := httpDirectives(main, false)
	for name, want := range map[string]bool{"gzip": true, "log_format": true, "map": true, "server": true, "gzip_types": false, "keepalive_timeout": false, "open_file_cache": false, "fastcgi_buffers": false, "worker_connections": false, "user": false} {
		if got[name] != want {
			t.Errorf("%s: %v", name, got[name])
		}
	}
	if got := httpDirectives("gzip_types a b;\nserver { gzip off; }", true); !got["gzip_types"] || got["gzip"] {
		t.Error(got)
	}
	keys := iniKeys("[client]\nmax_connections=1\n[mysqld]\ninnodb-buffer-pool-size = 1G\n#tmp_table_size=1\n", "mysqld")
	if !keys["innodb_buffer_pool_size"] || keys["max_connections"] || keys["tmp_table_size"] {
		t.Error(keys)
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
	if s := readServer(redisMainFile); !strings.HasSuffix(s, redisInclude+"\n") || !strings.Contains(readServer(redisTuneFile), "allkeys-lru") {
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
		if fileExists(onServer(bad.file)) {
			t.Errorf("%s: the bad file is still there", bad.part)
		}
		if bad.part == "Nginx" && readServer(nginxMainFile) != main {
			t.Error("nginx.conf was not put back")
		}
		if bad.part == "Nginx" && called(calls, "systemctl reload nginx") {
			t.Error("Nginx was reloaded with settings it refused")
		}
		// The others are not held back by it.
		if bad.part != "Nginx" && !fileExists(onServer(nginxTuneFile)) {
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
	if rep := a.untuneServer(); rep.Failed || fileExists(onServer(modulesTuneFile)) || !called(calls, "sysctl -q -w net.netfilter.nf_conntrack_max=8192") {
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
	if fileExists(onServer(redisTuneFile)) || fileExists(onServer(sysctlTuneFile)) {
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

func TestSharedFilesAreCached(t *testing.T) {
	a := updateTestApp(t)
	w := httptest.NewRecorder()
	a.monitoring(w, httptest.NewRequest("GET", "/monitoring", nil))
	page := w.Body.String()
	for _, f := range []*panelAsset{styleFile, codeFile} {
		if strings.Count(page, f.url()) != 1 {
			t.Errorf("%s is on the page %d times", f.name, strings.Count(page, f.url()))
		}
		if strings.Contains(string(f.body), "{{") {
			t.Errorf("%s holds an unfinished template", f.name)
		}
	}
	for _, fn := range []string{"function toast(", "function openPalette(", "hqActions", "function follow(", "'X-HostQ-Job'", "function hqConfirm("} {
		if !strings.Contains(string(codeFile.body), fn) || strings.Contains(page, fn) {
			t.Errorf("%s is not in the shared file only", fn)
		}
	}
	h := gzipMiddleware(securityHeaders(http.HandlerFunc(serveAsset)))
	get := func(path string, head ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		for i := 0; i < len(head); i += 2 {
			r.Header.Set(head[i], head[i+1])
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w = get(styleFile.url(), "Accept-Encoding", "gzip")
	if w.Code != 200 || w.Header().Get("Content-Encoding") != "gzip" || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") || w.Body.Len() != len(styleFile.gz) {
		t.Error(w.Code, w.Header(), w.Body.Len())
	}
	if again := get(styleFile.url(), "Accept-Encoding", "gzip", "If-None-Match", w.Header().Get("ETag")); again.Code != 304 {
		t.Error(again.Code)
	}
	if old := get("/assets/0000/panel.css"); old.Code != 200 || strings.Contains(old.Header().Get("Cache-Control"), "immutable") {
		t.Error("a page from before an update must get the styles, and not keep them")
	}
	if get("/assets/x/other.css").Code != 404 {
		t.Error("unknown files must not be found")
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
