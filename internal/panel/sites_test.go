package panel

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// addTestSite writes a website the way hostQ would, without Nginx.
func addTestSite(t *testing.T, a *App, m SiteMeta) {
	t.Helper()
	if m.PHPVersion == "" {
		m.PHPVersion = "8.1"
	}
	if m.Root == "" {
		m.Root = filepath.Join(a.cfg.WebRoot, m.Domain, "htdocs")
	}
	if err := os.WriteFile(filepath.Join(a.cfg.NginxSitesDir, m.Domain), []byte(a.renderSite(m, false, false)), 0644); err != nil {
		t.Fatal(err)
	}
	if err := a.saveSiteMeta(m); err != nil {
		t.Fatal(err)
	}
	a.cache.invalidate("sites")
}

func siteTestApp(t *testing.T) *App {
	a := updateTestApp(t)
	dir := t.TempDir()
	backupsWas, asideWas := siteBackupDir, quarantineDir
	siteBackupDir, quarantineDir = filepath.Join(dir, "backups"), filepath.Join(dir, "quarantine")
	t.Cleanup(func() { siteBackupDir, quarantineDir = backupsWas, asideWas })
	a.cfg.WebRoot = filepath.Join(dir, "www")
	a.cfg.NginxSitesDir = filepath.Join(dir, "nginx", "sites-available")
	for _, d := range []string{a.cfg.WebRoot, a.cfg.NginxSitesDir, filepath.Join(dir, "nginx", "sites-enabled")} {
		if err := os.MkdirAll(d, 0755); err != nil {
			t.Fatal(err)
		}
	}
	return a
}

func TestNamesInUseAreRefused(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	addTestSite(t, a, SiteMeta{Domain: "two.com"})
	if err := a.addAlias("one.com", "extra.net"); err != nil {
		t.Fatal(err)
	}
	if err := a.savePanelHostState(PanelHostState{Hostname: "panel.net"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.cfg.NginxSitesDir, "byhand.com"), []byte("server { listen 80; }"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"one.com", "www.one.com", "extra.net", "panel.net", "byhand.com"} {
		if a.checkNewSite(d) == nil {
			t.Errorf("%s could be added as a new website", d)
		}
	}
	if err := a.checkNewSite("new.com"); err != nil {
		t.Errorf("new.com refused: %v", err)
	}
	for _, d := range []string{"two.com", "www.two.com", "panel.net", "one.com", "www.one.com", "bad_name"} {
		if a.addAlias("one.com", d) == nil {
			t.Errorf("%s could be added as an extra name of one.com", d)
		}
	}
	if err := a.addAlias("one.com", "extra.net"); err != nil {
		t.Errorf("adding the same name twice: %v", err)
	}
	if a.addAlias("two.com", "extra.net") == nil {
		t.Error("two websites share an extra name")
	}
}

func TestDomainAndFolderNames(t *testing.T) {
	for _, d := range []string{"x.com", "a-b.example.co.uk", "shop.xn--p1ai", "xn--80ak6aa92e.com"} {
		if !domainRe.MatchString(d) {
			t.Errorf("%s refused", d)
		}
	}
	for _, d := range []string{"", "com", "a..com", "-a.com", "a-.com", ".a.com", "a.com.", "a.c", "a b.com", "a.com/x", "a_b.com", "1.2.3.4"} {
		if domainRe.MatchString(d) {
			t.Errorf("%q accepted", d)
		}
	}
	for in, want := range map[string]string{"": "htdocs", "/public/": "public", "src/public": "src/public"} {
		if got, ok := cleanDocroot(in); !ok || got != want {
			t.Errorf("cleanDocroot(%q) = %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"..", "a/../..", "a/./b", "a//b", "a b", "a;b"} {
		if got, ok := cleanDocroot(in); ok {
			t.Errorf("cleanDocroot(%q) accepted as %q", in, got)
		}
	}
}

func TestSiteConfiguration(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.1"}
	conf := a.renderSite(m, true, true)
	for _, want := range []string{"# hostQ config: " + siteConfigVersion + "\n", "client_max_body_size 128m;", `location ~ /\.(?!well-known`, "listen 443 ssl http2;", "listen [::]:443 ssl http2;"} {
		if !strings.Contains(conf, want) {
			t.Errorf("missing %q in:\n%s", want, conf)
		}
	}
	if strings.Index(conf, `location ~ /\.`) > strings.Index(conf, `location ~ \.php$`) {
		t.Error("the rule for hidden files has to come before the PHP one")
	}
	if c := a.renderSite(m, true, false); strings.Contains(c, "[::]:443") {
		t.Error("IPv6 HTTPS although it was not asked for")
	}
	if c := a.renderSite(m, false, false); strings.Contains(c, "443") || strings.Contains(c, "ssl_certificate") {
		t.Error("HTTP-only configuration mentions HTTPS")
	}
	// The site's own rules win: Nginx refuses the same setting twice.
	if err := a.saveExtraNginx("one.com", "client_max_body_size 1g;\nlocation ~ /\\.git { return 404; }"); err != nil {
		t.Fatal(err)
	}
	if c := a.renderSite(m, false, false); strings.Contains(c, "client_max_body_size") || strings.Contains(c, "(?!well-known") {
		t.Errorf("own rules doubled:\n%s", c)
	}
	addTestSite(t, a, SiteMeta{Domain: "two.com"})
	p := filepath.Join(a.cfg.NginxSitesDir, "old.com")
	if err := os.WriteFile(p, []byte("# hostQ managed - old.com\nserver { root /var/www/old.com; }"), 0644); err != nil {
		t.Fatal(err)
	}
	a.cache.invalidate("sites")
	if n := oldConfigs(a.listSites()); n != 1 {
		t.Errorf("%d old configurations, want 1", n)
	}
}

func TestSuspendedSiteStaysOffline(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", Suspended: true}
	addTestSite(t, a, m)
	a.ensureEnabledLink("one.com")
	if system.PathTaken(a.enabledLinkPath("one.com")) {
		t.Error("a repair put a suspended website back online")
	}
	if got, ok := a.siteMetaOf("one.com"); !ok || !got.Suspended {
		t.Error("the suspension is lost when settings are read back")
	}
}

func TestCustomerCannotChangeSuspendedSite(t *testing.T) {
	a, c := customerTestApp(t)
	a.cache.set("sites", []Site{{Domain: "mine.com"}}, time.Hour)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	for _, action := range []string{"cache-on", "ssl", "backup", "restore"} {
		w, _ := ask(a, cookie, http.MethodPost, "/", url.Values{"domain": {"mine.com"}, "site": {"mine.com"}, "action": {action}})
		if w.Code != http.StatusForbidden && w.Code != http.StatusNotFound {
			t.Errorf("%s on a suspended website: status %d", action, w.Code)
		}
	}
}

func TestPHPSettingsCannotLeaveTheirPlace(t *testing.T) {
	got := renderPHPValueBlock("; note\nerror_log = \"a\\b\"\n[section]\nmemory_limit = 256M\n")
	if !strings.Contains(got, `error_log = \"a\\b\"`) || !strings.Contains(got, "memory_limit = 256M") || strings.Contains(got, "section") {
		t.Errorf("got %s", got)
	}
	for _, ok := range []string{"memory_limit = 256M", "opcache.enable=1", `date.timezone = "Asia/Kolkata"`} {
		if !phpIniLineRe.MatchString(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"memory_limit", "a = $document_root", "= 5", "; }"} {
		if phpIniLineRe.MatchString(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
	if bodyLimit("", 1024) != "1024m" || bodyLimit("", -1) != "0" {
		t.Error("the limit for the whole server is lowered")
	}
	for ini, want := range map[string]string{"": "128m", "post_max_size = 64M": "128m", "post_max_size = 512M": "512m", "post_max_size = 2G": "2048m", "post_max_size = junk": "128m"} {
		if got := bodyLimit(ini, 0); got != want {
			t.Errorf("bodyLimit(%q) = %s, want %s", ini, got, want)
		}
	}
}

func TestCronSchedules(t *testing.T) {
	for _, f := range [][5]string{{"", "", "", "", ""}, {"0", "23", "31", "12", "7"}, {"*/5", "1-5", "1,15", "*", "1-5"}, {"0-30/10", "", "", "", ""}} {
		if cleanCronSchedule(f[0], f[1], f[2], f[3], f[4]) == "" {
			t.Errorf("%v refused", f)
		}
	}
	for _, f := range [][5]string{{"60", "", "", "", ""}, {"", "24", "", "", ""}, {"", "", "0", "", ""}, {"", "", "", "13", ""}, {"", "", "", "", "8"}, {"*/0", "", "", "", ""}, {"5-1", "", "", "", ""}, {"5/2", "", "", "", ""}, {"1,", "", "", "", ""}, {"* *", "", "", "", ""}} {
		if got := cleanCronSchedule(f[0], f[1], f[2], f[3], f[4]); got != "" {
			t.Errorf("%v accepted as %s", f, got)
		}
	}
	jobs := []CronJob{{ID: "1", Name: "n", Schedule: "*/5 1-5 * * *", User: "root", Source: "managed", Command: `date +%F  >  "/tmp/a  b" # hostq: is great`}}
	text := renderCronJobs(jobs)
	if !strings.Contains(text, `date +\%F  >`) {
		t.Errorf("percent sign not escaped:\n%s", text)
	}
	if got := parseCronJobs(text, "managed"); len(got) != 1 || got[0] != jobs[0] {
		t.Errorf("came back as %+v", got)
	}
}

func TestWordPressCheckIsHonest(t *testing.T) {
	bad := "Warning: File doesn't verify against checksum: wp-login.php\nWarning: File should not exist: wp-x.php\nError: WordPress installation doesn't verify against checksums."
	if ok, failed := parseCoreCheck(bad, errors.New("exit 1")); ok || len(failed) != 2 || failed[0] != "wp-login.php" {
		t.Errorf("ok=%v failed=%v", ok, failed)
	}
	good := "Success: WordPress installation verifies against checksums."
	if ok, _ := parseCoreCheck(good, nil); !ok {
		t.Error("a clean installation counts as altered")
	}
	if ok, _ := parseCoreCheck("", errors.New("no wp")); ok {
		t.Error("a check that did not run counts as clean")
	}
	out := "Warning: Could not retrieve the checksums for version 1.0 of plugin mine, skipping.\n" +
		`[{"plugin_name":"akismet","file":"a.php","message":"Checksum does not match"},{"plugin_name":"akismet","file":"b.php","message":"File was added"}]` + "\nError: Only verified 1 of 3 plugins."
	failed, note := parsePluginCheck(out, errors.New("exit 1"))
	if len(failed["akismet"]) != 2 || !strings.Contains(note, "1 plugin could not") {
		t.Errorf("failed=%v note=%q", failed, note)
	}
	if failed, note := parsePluginCheck("PHP Fatal error", errors.New("exit 255")); len(failed) != 0 || note == "" {
		t.Errorf("a check that did not run looks clean: %v %q", failed, note)
	}
}

func TestScannerReadsWholeCodeFiles(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	files := map[string]string{
		"uploads/x.php": "<?php echo 1;",
		"big.php":       "<?php\n" + strings.Repeat("// filler\n", 40000) + "eval(base64_decode('x'));",
		"old.php":       `<?php preg_replace("/x/e", $a, $b);`,
		"fine.php":      `<?php preg_replace('/[aeiou]+/', '-', $name); preg_replace("/a\/e/i", "", $x);`,
	}
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	found := map[string]string{}
	report, err := a.runSiteScan(Site{Domain: "one.com", Root: root})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range report.Findings {
		found[f.Path] += f.Rule + " "
	}
	for name, rule := range map[string]string{"uploads/x.php": "php.in.uploads ", "big.php": "eval.encoded ", "old.php": "preg.e_modifier ", "fine.php": ""} {
		if found[name] != rule {
			t.Errorf("%s: found %q, want %q", name, found[name], rule)
		}
	}
}

func TestFirewallCannotLockOut(t *testing.T) {
	public := []int{80, 443}
	all := "ufw allow 80,443/tcp\n"
	for _, c := range []struct {
		rules string
		want  []int
		fails bool
	}{
		{all + "ufw allow 22/tcp\n", nil, false},
		{all, []int{22}, false},
		{all + "ufw allow out 22/tcp\n", []int{22}, false},
		{all + "ufw allow in on wg0 to any port 22 proto tcp\n", []int{22}, false},
		{all + "ufw allow in on wg0\n", []int{22}, false},
		{all + "ufw allow from 203.0.113.9\n", []int{22}, false},
		{all + "ufw allow from 203.0.113.0/24 to any port 22 proto tcp\n", nil, false},
		{all + "ufw allow from 198.51.100.1 to any port 22 proto tcp\n", nil, true},
		{"ufw allow 22/tcp\nufw allow from 198.51.100.0/24 to any port 80,443 proto tcp\n", nil, false},
	} {
		got, err := portsToOpen(parseUFWRules(c.rules), public, []int{22}, "203.0.113.9")
		if (err != nil) != c.fails || len(got) != len(c.want) || len(got) > 0 && got[0] != c.want[0] {
			t.Errorf("%q: got %v %v, want %v", c.rules, got, err, c.want)
		}
	}
	// A rule for one network card does not replace the one that everybody uses.
	rules := parseUFWRules("ufw allow 22/tcp\nufw allow in on wg0 to any port 22 proto tcp\nufw allow out 22/tcp\n")
	if got := lastOpener(rules, 0, []int{22}); got != 22 {
		t.Errorf("the only public SSH rule could be removed (%d)", got)
	}
	if rules[2].Target != "22/tcp" || rules[2].opens(22) {
		t.Errorf("outgoing rule read as %+v", rules[2])
	}
}

func TestPanelVhostFollowsTheIPv6Rule(t *testing.T) {
	a := siteTestApp(t)
	if c := a.panelProxyVhost("panel.net", true, false); strings.Contains(c, "[::]:443") || !strings.Contains(c, "listen 443 ssl http2;") {
		t.Errorf("got:\n%s", c)
	}
	if c := a.panelProxyVhost("panel.net", true, true); !strings.Contains(c, "[::]:443") {
		t.Error("no IPv6 although every website has it")
	}
}
