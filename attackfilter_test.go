package main

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// filterSays does what Nginx does with the maps.
func filterSays(t *testing.T, address, agent string) string {
	t.Helper()
	path, args, _ := strings.Cut(address, "?")
	path, _ = url.PathUnescape(path)
	match := func(name, text string) string {
		_, block, ok := strings.Cut(filterRules, "$"+name+" {\n")
		if !ok {
			t.Fatal("no map", name)
		}
		block, _, _ = strings.Cut(block, "\n}")
		for _, m := range regexp.MustCompile(`(?m)^    "~\*(.+)" (\w+);$`).FindAllStringSubmatch(block, -1) {
			if regexp.MustCompile("(?i)" + strings.ReplaceAll(m[1], `\\`, `\`)).MatchString(text) {
				return m[2]
			}
		}
		return ""
	}
	for _, v := range [][2]string{{"hostq_probe", path}, {"hostq_probe_tool", agent}, {"hostq_probe_args", args}} {
		if kind := match(v[0], v[1]); kind != "" {
			return kind
		}
	}
	return ""
}

func TestAttackFilterRules(t *testing.T) {
	for address, want := range map[string]string{
		"/?id=1%27%20UNION%20SELECT%20user%20FROM%20wp_users--": "sql", "/?id=1/**/union/**/select": "sql", "/?id=1)+union+all+select+1": "sql",
		"/?a=1+and+sleep(5)": "sql", "/?u=%27+or+%271%27=%271": "sql", "/?u=x%27+OR+1=1": "sql", "/?t=information_schema.tables": "sql",
		"/?x=<script>alert(1)</script>": "script", "/?x=%3CsCrIpT%3E": "script", "/?x=%22%3E%3Cimg+src=x+onerror=1": "script", "/?x=%3Csvg/onload=1": "script",
		"/?f=../../../../etc/passwd": "path", "/?f=..%2f..%2fx": "path", `/?f=..\..\x`: "path", "/?f=/var/www/wp-config.php": "path", "/?f=%2e%2e%2f%2e%2e%2f": "path",
		"/?c=php://input": "code", "/?c=%3C?php+system": "code", "/?x=${jndi:ldap://x}": "code",
		"/.env": "file", "/.git/config": "file", "/shop/.env.bak": "file", "/wp-config.php.bak": "file", "/wp-config.php~": "file", "/backup.sql": "file", "/db.sql.gz": "file", "/nginx.conf": "file",
	} {
		if got := filterSays(t, address, "Mozilla/5.0"); got != want {
			t.Errorf("%s is %q, not %q", address, got, want)
		}
	}
	if filterSays(t, "/", "sqlmap/1.8") != "tool" {
		t.Error("sqlmap is welcome")
	}
	for _, address := range []string{"/", "/?s=bread+and+butter", "/?s=select+the+best+from+our+menu", "/?s=union+station", "/?s=western+union+select+service", "/?s=script", "/?s=O%27Brien",
		"/?s=rock+%27n%27+roll", "/?s=sleep+(8+hours)", "/?redirect_to=https%3A%2F%2Fexample.com%2Fwp-admin%2F", "/?utm_source=google&utm_campaign=order+by+phone&gclid=abc", "/wp-json/wp/v2/posts?per_page=10&_fields=id,title",
		"/wp-admin/admin.php?page=wc-settings&tab=checkout&section=cod", "/wp-admin/post.php?post=1&action=elementor", "/wp-admin/load-scripts.php?c=0&load%5Bchunk_0%5D=jquery-core,jquery-migrate&ver=6.9",
		"/wp-admin/theme-editor.php?file=functions.php&theme=twentytwentyfive", "/?filter_color=red&min_price=5&max_price=50&orderby=price", "/wp-config.php", "/environment/", "/.well-known/acme-challenge/abc", "/manual.pdf", "/?onload=1",
		"/my-account/?password-reset=true", "/?s=on+error+%3D+what", "/embed/?url=https%3A%2F%2Fwww.youtube.com%2Fwatch%3Fv%3Dabc", "/wp-admin/customize.php?url=http%3A%2F%2Fexample.com%2F%3Fp%3D1", "/?s=a..b..c", "/?data=1&zip=10115"} {
		if got := filterSays(t, address, "Mozilla/5.0 (Windows NT 10.0) Chrome/140"); got != "" {
			t.Errorf("%s was refused as %s", address, got)
		}
	}
}

func filterTest(t *testing.T) (*App, func(ip string, n int)) {
	a := siteTestApp(t)
	oldPath, oldLog, oldAsk := filterPath, filterLog, searchEngine
	dir := t.TempDir()
	filterPath, filterLog = filepath.Join(dir, "none", "filter.conf"), filepath.Join(dir, "filter.log")
	searchEngine = func(ip string) bool { return ip == "198.51.100.66" }
	filtering.offset, filtering.tries, filtering.recent, filtering.admins = 0, map[string]*filterTry{}, map[string][]int{}, map[string]time.Time{}
	t.Cleanup(func() {
		filterPath, filterLog, searchEngine = oldPath, oldLog, oldAsk
		filtering.tries, filtering.recent, filtering.admins = map[string]*filterTry{}, map[string][]int{}, map[string]time.Time{}
	})
	return a, func(ip string, n int) {
		f, err := os.OpenFile(filterLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		for ; n > 0; n-- {
			_, _ = f.WriteString("2026-12-26T15:00:00+00:00\t" + ip + "\tone.com\tsql\tGET /?id=1\n")
		}
	}
}

func TestAttackFilterBlocks(t *testing.T) {
	a, tries := filterTest(t)
	now := time.Now()
	look := func() map[string]filterBlock {
		t.Helper()
		if err := a.filterLook(now); err != nil {
			t.Fatal(err)
		}
		on := map[string]filterBlock{}
		for _, b := range a.loadFilter().Blocks {
			if now.Before(b.Until) {
				on[b.Addr] = b
			}
		}
		return on
	}
	tries("8.8.4.4", 9)
	tries("2001:4860:1:2::1", 5)
	tries("2001:4860:1:2::ffff", 5)
	tries("198.51.100.66", 50) // a search engine
	tries("127.0.0.1", 50)
	tries("10.0.0.5", 50)
	tries("173.245.48.9", 50) // Cloudflare
	tries("1.2.3.4; } x", 50)
	if on := look(); len(on) != 1 || on["2001:4860:1:2::/64"].Kind != "sql" {
		t.Fatalf("blocked %v", on)
	}
	tries("8.8.4.4", 1)
	now = now.Add(time.Minute)
	on := look()
	if b := on["8.8.4.4/32"]; b.Until.Sub(now) != filterFirst || b.Site != "one.com" {
		t.Fatalf("blocked %v", on)
	}
	conf := filterConf(a.loadFilter(), now)
	if !strings.Contains(conf, "default 0;\n    2001:4860:1:2::/64 1;\n    8.8.4.4/32 1;\n}\n") {
		t.Error("Nginx does not hear of it", conf[len(conf)-200:])
	}
	// It ends by itself, and the second time is longer.
	now = now.Add(2 * time.Hour)
	if on = look(); len(on) != 0 || strings.Contains(filterConf(a.loadFilter(), now), "8.8.4.4") {
		t.Errorf("still blocked %v", on)
	}
	tries("8.8.4.4", 10)
	if b := look()["8.8.4.4/32"]; b.Until.Sub(now) != filterAgain || b.Times != 2 {
		t.Errorf("second time %v", b)
	}
	if attackProblems()["attack one.com"].Title == "" {
		t.Error("nobody is told of an attack")
	}
	// The website can free it, another one cannot.
	if a.unblock(Site{Domain: "two.com"}, "8.8.4.4/32") == nil || a.unblock(Site{Domain: "one.com"}, "8.8.4.4/32") != nil {
		t.Error("the wrong website may free an address")
	}
	// Slow tries are not an attack.
	for i := 0; i < 5; i++ {
		tries("9.9.9.9", 5)
		now = now.Add(filterWindow + time.Minute)
		if on := look(); len(on) != 0 {
			t.Errorf("blocked %v", on)
		}
	}
	now = now.Add(8 * 24 * time.Hour)
	if look(); len(a.loadFilter().Blocks) != 0 {
		t.Error("old blocks are kept for ever")
	}
}

func TestAttackFilterSparesTheAdministrator(t *testing.T) {
	a, tries := filterTest(t)
	now := time.Now()
	tries("8.8.4.4", 20)
	if err := a.filterLook(now); err != nil || len(a.loadFilter().Blocks) != 1 {
		t.Fatal("not blocked", err)
	}
	knowAdmin("8.8.4.4", now)
	if err := a.filterLook(now); err != nil || len(a.loadFilter().Blocks) != 0 {
		t.Error("the administrator stays blocked", err)
	}
	tries("8.8.4.4", 50)
	if err := a.filterLook(now.Add(time.Minute)); err != nil || len(a.loadFilter().Blocks) != 0 {
		t.Error("the administrator was blocked", err)
	}
}

func TestAttackFilterLines(t *testing.T) {
	_, _ = filterTest(t)
	on := WebRules{Filter: true}
	if filterLines(on, "") != "" {
		t.Error("names a map that does not exist")
	}
	put(t, filterPath, filterConf(filterState{}, time.Now()))
	if filterLines(WebRules{}, "") != "" {
		t.Error("on without being asked")
	}
	old := loginLimitPath
	defer func() { loginLimitPath = old }()
	loginLimitPath = filterPath
	for _, free := range []bool{true, false} {
		on.FreeLogins = free
		if s := guardRules(SiteMeta{Root: "/var/www/one.com/htdocs"}, on, "") + filterLines(on, ""); strings.Count(s, "limit_req_status") != 1 || strings.Count(s, "return 403") != 2 {
			t.Errorf("free %v:\n%s", free, s)
		}
	}
	if s := filterLines(on, "limit_req_status 503;"); strings.Contains(s, "limit_req") {
		t.Error("gets in the way of the operator's own limit")
	}
}
