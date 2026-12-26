package panel

// Web-stack security check + explicit updater for Nginx and PHP.
//
// Background (researched 2026-12-25 from nginx.org/en/security_advisories.html
// and php.net/ChangeLog-8.php): nginx shipped ~40 CVE fixes in 2026, including
// heap overflows in ngx_http_rewrite_module that may allow code execution
// (CVE-2026-42945, CVE-2026-9256) and HTTP/2 / TLS 1.3 bugs that hit default
// configs. PHP's 19 Nov 2026 releases fixed RCE-class bugs in sessions, date,
// FPM and CGI PATH_INFO handling (CVE-2026-126714, -115560, -129496, -129291,
// -129538 …), and those of 17 Dec 2026 fixed more.
//
// The real fix for those is running patched packages, so this file does three
// things, none of them automatic:
//
//   1. stackReport()      read-only: installed vs. first-fixed versions, apt
//                         candidates, and risky directives found in the live
//                         Nginx config (`hostq security`, Security Updates page).
//   2. runSecurityUpdate  explicit only (`sudo hostq security-update` or the
//                         Apply button): apt upgrade of the installed nginx /
//                         PHP / OpenSSL packages, keeping existing config files.
//   3. hardening files    written by runSecurityUpdate: server_tokens off for
//                         Nginx, and a PHP-FPM ini that disables the PATH_INFO
//                         "fix" (CVE-2026-129538) and hides the PHP version.
//
// Nothing here runs on boot, on a timer, or pulls hostQ itself from GitHub:
// the operator decides when the stack is upgraded.

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/scripts"
)

// Minimum upstream versions that contain every security fix published up to
// 2026-12-25. Nginx: stable 1.30.9 / mainline 1.31.11 (09 Dec 2026). PHP: the
// 17 Dec 2026 releases.
const (
	nginxStableSafe   = "1.30.9"
	nginxMainlineSafe = "1.31.11"
	stackAdvisoryDate = "2026-12-25"
)

// nginxDistroSafe is, for the Nginx of an Ubuntu release, the first package
// revision whose changelog has the fix for every 2026 advisory that concerns
// that version. Ubuntu 26.04 is not here: CVE-2026-141135 was still open.
var nginxDistroSafe = map[string]int{
	"1.18.0-6ubuntu14.": 25, // 22.04
	"1.24.0-2ubuntu7.":  23, // 24.04
}

var phpMinSafe = map[string]string{
	"8.2": "8.2.37",
	"8.3": "8.3.38",
	"8.4": "8.4.29",
	"8.5": "8.5.14",
	"8.6": "8.6.1",
}

// phpSecurityEnds is when php.net stops shipping security fixes for a branch.
var phpSecurityEnds = map[string]string{
	"8.2": "2026-12-31",
	"8.3": "2027-12-31",
	"8.4": "2028-12-31",
	"8.5": "2029-12-31",
	"8.6": "2030-12-31",
}

// phpBranchesKnown is every PHP branch we look for on disk; anything not in
// phpMinSafe is past end of life.
var phpBranchesKnown = []string{"7.4", "8.0", "8.1", "8.2", "8.3", "8.4", "8.5", "8.6"}

const (
	nginxHardeningPath = "/etc/nginx/conf.d/hostq-hardening.conf"
	phpHardeningName   = "99-hostq-hardening.ini"
)

// StackItem is one row of the report: a component and how its version
// compares to the first release with all fixes.
type StackItem struct {
	Name      string
	Installed string // upstream version actually running, e.g. 1.24.0
	Package   string // full distro package version, e.g. 1.24.0-2ubuntu7.5
	Candidate string // apt candidate if newer than Package, else ""
	MinSafe   string
	Level     string // ok | warn | bad
	Status    string // short verdict
	Note      string
	Sites     int // sites using this PHP branch
}

// StackFinding is a risky directive in the live Nginx config.
type StackFinding struct {
	File   string
	Line   int
	Text   string
	Risk   string
	CVEs   string
	Level  string // warn | bad
	Advice string
}

type StackReport struct {
	Checked    time.Time
	Supported  bool // false when not on a Debian/Ubuntu box (dev, Windows)
	Items      []StackItem
	Findings   []StackFinding
	Hardening  []StackItem // hardening files present or missing
	Bad, Warn  int
	Advisory   string
	UpdateHint string
}

// ---- version helpers (pure, tested) ----------------------------------------

// upstreamVersion strips a Debian epoch and revision: "1:8.3.37-1+ubuntu…" →
// "8.3.37", "1.24.0-2ubuntu7.5" → "1.24.0".
func upstreamVersion(pkg string) string {
	v := strings.TrimSpace(pkg)
	if i := strings.Index(v, ":"); i >= 0 {
		v = v[i+1:]
	}
	if i := strings.IndexAny(v, "-~+"); i >= 0 {
		v = v[:i]
	}
	return v
}

func parseVer(v string) []int {
	out := []int{}
	for _, p := range strings.Split(upstreamVersion(v), ".") {
		n, err := strconv.Atoi(strings.TrimFunc(p, func(r rune) bool { return r < '0' || r > '9' }))
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}

// cmpVer compares two dotted versions numerically (-1, 0, 1).
func cmpVer(a, b string) int {
	x, y := parseVer(a), parseVer(b)
	for i := 0; i < len(x) || i < len(y); i++ {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			if p < q {
				return -1
			}
			return 1
		}
	}
	return 0
}

// nginxUpstreamFixed reports whether an upstream nginx version contains every
// fix up to the advisory date: 1.30.x ≥ 1.30.9, 1.31.x ≥ 1.31.11, or ≥ 1.32.
func nginxUpstreamFixed(v string) bool {
	p := parseVer(v)
	if len(p) < 2 || p[0] != 1 {
		return len(p) > 0 && p[0] > 1
	}
	switch {
	case p[1] >= 32:
		return true
	case p[1] == 31:
		return cmpVer(v, nginxMainlineSafe) >= 0
	case p[1] == 30:
		return cmpVer(v, nginxStableSafe) >= 0
	}
	return false
}

// isDistroBuild is true for Ubuntu/Debian archive packages, which backport
// security fixes without changing the upstream version number.
func isDistroBuild(pkgVer string) bool {
	return strings.Contains(pkgVer, "ubuntu") || regexp.MustCompile(`\+deb\d+u`).MatchString(pkgVer)
}

// distroNginxFixed reports whether Ubuntu's own package has every known fix.
func distroNginxFixed(pkgVer string) bool {
	for prefix, first := range nginxDistroSafe {
		if rest := strings.TrimPrefix(pkgVer, prefix); rest != pkgVer {
			n, err := strconv.Atoi(rest)
			return err == nil && n >= first
		}
	}
	return false
}

// ---- system probes ---------------------------------------------------------

func dpkgVersion(pkg string) string {
	out, err := exec.Command("dpkg-query", "-W", "-f=${Version}", pkg).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// aptCandidate returns the version apt would install, "" if unknown.
func aptCandidate(pkg string) string {
	out, err := exec.Command("apt-cache", "policy", pkg).Output()
	if err != nil {
		return ""
	}
	return parseAptCandidate(string(out))
}

func parseAptCandidate(policy string) string {
	for _, line := range strings.Split(policy, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Candidate:") {
			c := strings.TrimSpace(strings.TrimPrefix(line, "Candidate:"))
			if c == "(none)" {
				return ""
			}
			return c
		}
	}
	return ""
}

func nginxRunningVersion() string {
	out, err := exec.Command("nginx", "-v").CombinedOutput()
	if err != nil && len(out) == 0 {
		return ""
	}
	m := regexp.MustCompile(`nginx/([0-9.]+)`).FindStringSubmatch(string(out))
	if len(m) < 2 {
		return ""
	}
	return m[1]
}

func phpRunningVersion(branch string) string {
	bin := "php" + branch
	if _, err := exec.LookPath(bin); err != nil {
		bin = "php-fpm" + branch
		if _, err := exec.LookPath(bin); err != nil {
			return ""
		}
		out, err := exec.Command(bin, "-v").Output()
		if err != nil {
			return ""
		}
		m := regexp.MustCompile(`PHP ([0-9.]+)`).FindStringSubmatch(string(out))
		if len(m) < 2 {
			return ""
		}
		return m[1]
	}
	out, err := exec.Command(bin, "-r", "echo PHP_VERSION;").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// ---- report ----------------------------------------------------------------

var (
	stackCacheMu sync.Mutex
	stackCached  *StackReport
)

// cachedStackReport returns a report at most `maxAge` old. dpkg/apt-cache cost
// a few hundred ms, too much for every dashboard render.
func (a *App) cachedStackReport(maxAge time.Duration) StackReport {
	stackCacheMu.Lock()
	defer stackCacheMu.Unlock()
	if stackCached != nil && time.Since(stackCached.Checked) < maxAge {
		return *stackCached
	}
	r := a.stackReport()
	stackCached = &r
	return r
}

var stackRefreshing sync.Mutex

// peekStackReport returns the cached report without blocking. When there is
// none (or it is older than an hour) it starts one refresh in the background,
// so page renders never wait on dpkg/apt-cache.
func (a *App) peekStackReport() (StackReport, bool) {
	stackCacheMu.Lock()
	var rep StackReport
	ok := stackCached != nil
	if ok {
		rep = *stackCached
	}
	stale := !ok || time.Since(rep.Checked) > time.Hour
	stackCacheMu.Unlock()
	if stale && stackRefreshing.TryLock() {
		go func() {
			defer stackRefreshing.Unlock()
			r := a.stackReport()
			stackCacheMu.Lock()
			stackCached = &r
			stackCacheMu.Unlock()
		}()
	}
	return rep, ok
}

func invalidateStackReport() {
	stackCacheMu.Lock()
	stackCached = nil
	stackCacheMu.Unlock()
}

func (a *App) stackReport() StackReport {
	rep := StackReport{
		Checked:    time.Now(),
		Advisory:   stackAdvisoryDate,
		UpdateHint: "Upgrades are never automatic. Apply them from this page or with: sudo hostq security-update",
	}
	if _, err := exec.LookPath("dpkg-query"); err != nil {
		return rep // not a Debian/Ubuntu host (dev box) — nothing to inspect
	}
	rep.Supported = true

	// Nginx.
	if run := nginxRunningVersion(); run != "" {
		pkg := dpkgVersion("nginx")
		if pkg == "" {
			pkg = dpkgVersion("nginx-core")
		}
		cand := aptCandidate("nginx")
		it := StackItem{Name: "Nginx", Installed: run, Package: pkg,
			MinSafe: nginxStableSafe + " stable / " + nginxMainlineSafe + " mainline"}
		if cand != "" && pkg != "" && cand != pkg {
			it.Candidate = cand
		}
		switch {
		case nginxUpstreamFixed(run):
			it.Level, it.Status = "ok", "Patched"
			it.Note = "Contains every nginx.org fix up to " + stackAdvisoryDate + "."
		case it.Candidate != "":
			it.Level, it.Status = "bad", "Security update available"
			it.Note = "A newer package is available from your apt sources. Apply updates to install it."
		case distroNginxFixed(pkg):
			it.Level, it.Status = "ok", "Patched by Ubuntu"
			it.MinSafe = pkg
			it.Note = "Ubuntu keeps the number " + run + " and adds the fixes to it. This package has every one that concerns it up to " + stackAdvisoryDate + "."
		case isDistroBuild(pkg):
			it.Level, it.Status = "warn", "Distro build"
			it.Note = "Ubuntu/Debian backport security fixes into " + run + " without changing the version. " +
				"It is current for your apt sources, but fixes for nginx's 2026 advisories depend on your distro shipping them."
		default:
			it.Level, it.Status = "bad", "Outdated"
			it.Note = "Upstream " + run + " predates fixes for CVE-2026-42945 / CVE-2026-9256 (rewrite module heap overflows) and later advisories."
		}
		rep.Items = append(rep.Items, it)
	}

	// PHP, one row per installed branch.
	usage := map[string]int{}
	for _, s := range a.listSites() {
		usage[s.PHPVersion]++
	}
	for _, br := range phpBranchesKnown {
		run := phpRunningVersion(br)
		if run == "" {
			continue
		}
		pkg := dpkgVersion("php" + br + "-fpm")
		if pkg == "" {
			pkg = dpkgVersion("php" + br + "-cli")
		}
		cand := aptCandidate("php" + br + "-fpm")
		it := StackItem{Name: "PHP " + br, Installed: run, Package: pkg, Sites: usage[br]}
		if cand != "" && pkg != "" && cand != pkg {
			it.Candidate = cand
		}
		min, supported := phpMinSafe[br]
		it.MinSafe = min
		switch {
		case !supported:
			it.Level, it.Status = "bad", "End of life"
			it.MinSafe = "—"
			it.Note = "PHP " + br + " no longer receives security fixes. Move its sites to PHP 8.4 or 8.5."
		case cmpVer(run, min) >= 0:
			it.Level, it.Status = "ok", "Patched"
			it.Note = "Includes the fixes of 19 Nov and 17 Dec 2026."
		case it.Candidate != "" && cmpVer(upstreamVersion(it.Candidate), min) >= 0:
			it.Level, it.Status = "bad", "Security update available"
			it.Note = "Update to " + upstreamVersion(it.Candidate) + ", which has the security fixes up to 17 Dec 2026."
		default:
			it.Level, it.Status = "bad", "Vulnerable"
			it.Note = "Below " + min + " and no fixed package in your apt sources."
			if oldPHPSource(aptLists) {
				it.Note = "Below " + min + ". This server still gets PHP from a source that was shut down on 20 Nov 2026. " +
					"Apply updates: that changes it to the maintainer's new one, packages.sury.org, and installs the fixes."
			}
		}
		if end := phpSecurityEnds[br]; end != "" && it.Level == "ok" && end <= "2027-01-31" {
			it.Level, it.Status = "warn", "Patched · support ends "+end
			it.Note = "PHP " + br + " stops getting security fixes on " + end + ". Plan to move its sites to PHP 8.4 or 8.5."
		}
		rep.Items = append(rep.Items, it)
	}

	// OpenSSL (TLS for both Nginx and PHP's openssl ext).
	for _, pkg := range []string{"openssl"} {
		if v := dpkgVersion(pkg); v != "" {
			it := StackItem{Name: "OpenSSL", Installed: upstreamVersion(v), Package: v, MinSafe: "latest from apt"}
			if c := aptCandidate(pkg); c != "" && c != v {
				it.Candidate = c
				it.Level, it.Status = "warn", "Update available"
				it.Note = "A newer OpenSSL package is available."
			} else {
				it.Level, it.Status = "ok", "Current"
				it.Note = "Matches the newest package in your apt sources."
			}
			rep.Items = append(rep.Items, it)
		}
	}

	rep.Findings = scanNginxRisks(nginxConfFiles())
	rep.Hardening = hardeningStatus()

	for _, it := range rep.Items {
		switch it.Level {
		case "bad":
			rep.Bad++
		case "warn":
			rep.Warn++
		}
	}
	for _, f := range rep.Findings {
		if f.Level == "bad" {
			rep.Bad++
		} else {
			rep.Warn++
		}
	}
	for _, h := range rep.Hardening {
		if h.Level != "ok" {
			rep.Warn++
		}
	}
	return rep
}

func nginxConfFiles() []string {
	files := []string{"/etc/nginx/nginx.conf"}
	for _, g := range []string{"/etc/nginx/conf.d/*.conf", "/etc/nginx/sites-enabled/*", "/etc/nginx/snippets/*.conf"} {
		m, _ := filepath.Glob(g)
		sort.Strings(m)
		files = append(files, m...)
	}
	return files
}

type riskRule struct {
	re     *regexp.Regexp
	risk   string
	cves   string
	level  string
	advice string
}

// Directives that put a config in scope for specific 2026 nginx advisories.
// Upgrading fixes all of them; these flag where the exposure is.
var nginxRiskRules = []riskRule{
	{regexp.MustCompile(`^\s*underscores_in_headers\s+on\b`), "underscores_in_headers on (buffer overflow when proxying to FastCGI)", "CVE-2026-141132", "bad", "Remove it unless an app really sends underscore headers."},
	{regexp.MustCompile(`^\s*ssl_early_data\s+on\b`), "TLS 1.3 early data enabled (CPU exhaustion)", "CVE-2026-132779", "warn", "Turn ssl_early_data off."},
	{regexp.MustCompile(`^\s*(listen\s+[^;]*\bquic\b|http3\s+on\b)`), "HTTP/3 (QUIC) enabled — six 2026 advisories (use-after-free, heap overflow)", "CVE-2026-141135, -121810, -95101, -90439, -42530, -40460", "bad", "Disable HTTP/3 until nginx is on a fixed release."},
	{regexp.MustCompile(`^\s*ssl_ocsp\s+(on|leaf)\b`), "ssl_ocsp client-cert checking (use-after-free in resolver)", "CVE-2026-40701, CVE-2026-141135", "warn", "Upgrade nginx; disable ssl_ocsp if not required."},
	{regexp.MustCompile(`^\s*mp4$`), "ngx_http_mp4_module in use (buffer overflow via crafted file)", "CVE-2026-141138, CVE-2026-32647", "bad", "Remove the mp4 directive or upgrade nginx."},
	{regexp.MustCompile(`^\s*ignore_invalid_headers\s+off\b`), "ignore_invalid_headers off (heap overflow proxying to HTTP/2 or gRPC)", "CVE-2026-42055", "warn", "Leave ignore_invalid_headers at its default (on)."},
	{regexp.MustCompile(`^\s*dav_methods\b`), "WebDAV methods enabled (overflow with COPY/MOVE + alias)", "CVE-2026-27654", "warn", "Remove dav_methods unless WebDAV is required."},
	{regexp.MustCompile(`^\s*ssi\s+on\b`), "SSI enabled (use-after-free with crafted backend response)", "CVE-2026-56434, CVE-2026-97205", "warn", "Disable ssi unless required."},
}

var (
	reAliasLine    = regexp.MustCompile(`^\s*alias\s+`)
	reTryFilesLine = regexp.MustCompile(`^\s*try_files\s+`)
	reServerTokens = regexp.MustCompile(`^\s*server_tokens\s+off\b`)
)

// scanNginxRisks walks the given config files for risky directives. Commented
// lines are skipped. alias + try_files in the same file is reported once per
// file (CVE-2026-125283 needs them combined).
func scanNginxRisks(files []string) []StackFinding {
	out := []StackFinding{}
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		n := 0
		aliasLine, tryFiles := 0, false
		for sc.Scan() {
			n++
			line := sc.Text()
			if i := strings.Index(line, "#"); i >= 0 {
				line = line[:i]
			}
			// A line can hold several statements ("location /x { alias …; try_files …; }"),
			// so match each statement on its own.
			for _, stmt := range strings.FieldsFunc(line, func(r rune) bool { return r == ';' || r == '{' || r == '}' }) {
				stmt = strings.TrimSpace(stmt)
				if stmt == "" {
					continue
				}
				for _, r := range nginxRiskRules {
					if r.re.MatchString(stmt) {
						out = append(out, StackFinding{File: f, Line: n, Text: stmt, Risk: r.risk, CVEs: r.cves, Level: r.level, Advice: r.advice})
					}
				}
				if reAliasLine.MatchString(stmt) && aliasLine == 0 {
					aliasLine = n
				}
				if reTryFilesLine.MatchString(stmt) {
					tryFiles = true
				}
			}
		}
		fh.Close()
		if aliasLine > 0 && tryFiles {
			out = append(out, StackFinding{File: f, Line: aliasLine, Text: "alias … + try_files", Risk: "alias combined with try_files (buffer overflow)", CVEs: "CVE-2026-125283", Level: "warn", Advice: "Use root instead of alias in that location, or upgrade nginx."})
		}
	}
	return out
}

func nginxHasServerTokensOff() bool {
	for _, f := range nginxConfFiles() {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if i := strings.Index(line, "#"); i >= 0 {
				line = line[:i]
			}
			if reServerTokens.MatchString(line) {
				return true
			}
		}
	}
	return false
}

func installedFPMBranches() []string {
	out := []string{}
	for _, br := range phpBranchesKnown {
		if _, err := os.Stat("/etc/php/" + br + "/fpm/conf.d"); err == nil {
			out = append(out, br)
		}
	}
	return out
}

func hardeningStatus() []StackItem {
	out := []StackItem{}
	if _, err := os.Stat("/etc/nginx"); err == nil {
		it := StackItem{Name: "Nginx: hide version (server_tokens off)"}
		if nginxHasServerTokensOff() {
			it.Level, it.Status = "ok", "On"
		} else {
			it.Level, it.Status = "warn", "Off"
			it.Note = "Nginx advertises its exact version, which makes targeting known CVEs trivial."
		}
		out = append(out, it)
	}
	for _, br := range installedFPMBranches() {
		it := StackItem{Name: "PHP " + br + "-FPM: hardening ini"}
		if _, err := os.Stat(filepath.Join("/etc/php", br, "fpm/conf.d", phpHardeningName)); err == nil {
			it.Level, it.Status = "ok", "On"
			it.Note = "cgi.fix_pathinfo=0, expose_php=Off, strict sessions"
		} else {
			it.Level, it.Status = "warn", "Off"
			it.Note = "cgi.fix_pathinfo=0 removes the PATH_INFO code path behind CVE-2026-129538."
		}
		out = append(out, it)
	}
	return out
}

// ---- hardening writers -----------------------------------------------------

const phpHardeningIni = `; hostQ security hardening (managed by hostq security-update).
; cgi.fix_pathinfo=0 removes the PATH_INFO correction code path
; (CVE-2026-129538); Nginx already passes SCRIPT_FILENAME and PATH_INFO.
expose_php = Off
cgi.fix_pathinfo = 0
session.use_strict_mode = 1
session.use_only_cookies = 1
session.cookie_httponly = 1
`

// ensureNginxHardening writes conf.d/hostq-hardening.conf with
// `server_tokens off;` unless some other file already sets server_tokens off.
// The change is kept only if `nginx -t` passes.
func ensureNginxHardening(w io.Writer) error {
	if _, err := os.Stat("/etc/nginx/conf.d"); err != nil {
		return nil
	}
	if _, err := os.Stat(nginxHardeningPath); err == nil {
		return nil
	}
	if nginxHasServerTokensOff() {
		fmt.Fprintln(w, "nginx: server_tokens already off")
		return nil
	}
	conf := "# hostQ security hardening (managed by hostq security-update).\n# Hide the exact nginx version from responses and error pages.\nserver_tokens off;\n"
	if err := writeFileAtomic(nginxHardeningPath, []byte(conf), 0644); err != nil {
		return err
	}
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		_ = os.Remove(nginxHardeningPath)
		return fmt.Errorf("nginx -t rejected hardening, removed it: %s", strings.TrimSpace(tail(string(out), 300)))
	}
	fmt.Fprintln(w, "nginx: wrote "+nginxHardeningPath+" (server_tokens off)")
	return nil
}

// ensurePHPHardening writes the hardening ini for every installed FPM branch,
// keeping it only if `php-fpmX.Y -t` passes. Returns branches changed.
func ensurePHPHardening(w io.Writer) []string {
	changed := []string{}
	for _, br := range installedFPMBranches() {
		path := filepath.Join("/etc/php", br, "fpm/conf.d", phpHardeningName)
		if data, err := os.ReadFile(path); err == nil && string(data) == phpHardeningIni {
			continue
		}
		if err := writeFileAtomic(path, []byte(phpHardeningIni), 0644); err != nil {
			fmt.Fprintf(w, "php%s: could not write hardening ini: %v\n", br, err)
			continue
		}
		if _, err := exec.LookPath("php-fpm" + br); err == nil {
			if out, err := exec.Command("php-fpm"+br, "-t").CombinedOutput(); err != nil {
				_ = os.Remove(path)
				fmt.Fprintf(w, "php%s: config test failed, hardening removed: %s\n", br, strings.TrimSpace(tail(string(out), 200)))
				continue
			}
		}
		fmt.Fprintf(w, "php%s: wrote %s\n", br, path)
		changed = append(changed, br)
	}
	return changed
}

// runHarden applies only the hardening files (no package changes), then
// reloads nginx and restarts PHP-FPM if their config tests pass.
func (a *App) runHarden(w io.Writer) {
	if err := ensureNginxHardening(w); err != nil {
		fmt.Fprintln(w, "nginx hardening skipped: "+err.Error())
	} else if isNginxActive() {
		if out, err := exec.Command("nginx", "-t").CombinedOutput(); err == nil {
			_ = runLogged(w, "systemctl", "reload", "nginx")
		} else {
			fmt.Fprintln(w, "nginx -t failed, not reloading: "+strings.TrimSpace(tail(string(out), 300)))
		}
	}
	for _, br := range ensurePHPHardening(w) {
		restartPHP(w, br)
	}
	invalidateStackReport()
}

// ---- explicit updater ------------------------------------------------------

var reStackPkg = regexp.MustCompile(`^(nginx|nginx-[a-z0-9-]+|libnginx-mod-[a-z0-9.-]+|php\d\.\d-[a-z0-9-]+|php\d\.\d|php-common|openssl|libssl3|libssl3t64)$`)

// stackPackages lists installed packages the updater is allowed to upgrade.
func stackPackages() []string {
	out, err := exec.Command("dpkg-query", "-W", "-f=${binary:Package}\t${db:Status-Abbrev}\n").Output()
	if err != nil {
		return nil
	}
	return filterStackPackages(string(out))
}

func filterStackPackages(dpkgOut string) []string {
	pkgs := []string{}
	for _, line := range strings.Split(dpkgOut, "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) < 2 || !strings.HasPrefix(parts[1], "ii") {
			continue
		}
		name := parts[0]
		if i := strings.Index(name, ":"); i >= 0 { // strip :amd64
			name = name[:i]
		}
		if reStackPkg.MatchString(name) {
			pkgs = append(pkgs, name)
		}
	}
	sort.Strings(pkgs)
	return pkgs
}

func runLogged(w io.Writer, name string, args ...string) error {
	fmt.Fprintf(w, "\n$ %s %s\n", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=a")
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}

// aptUpdate reads the package lists. Its lock has no waiting time of its own, so
// this tries again while another program holds it.
func aptUpdate(w io.Writer) error {
	for try := 1; ; try++ {
		var said bytes.Buffer
		err := runLogged(io.MultiWriter(w, &said), "apt-get", "update")
		if err == nil || try == 20 || !strings.Contains(said.String(), "Could not get lock") {
			return err
		}
		fmt.Fprintln(w, "Another program is updating the system. Waiting…")
		time.Sleep(15 * time.Second)
	}
}

const aptLists = "/etc/apt/sources.list.d"

var reOldPHPSource = regexp.MustCompile(`(?m)^\s*(?:deb|URIs:)\s.*ondrej/php/ubuntu`)

// oldPHPSource is true while the server gets PHP from the Launchpad PPA that was
// frozen on 20 Nov 2026. `apt-get update` even fails with it on servers that
// used it before, because its label changed.
func oldPHPSource(dir string) bool {
	for _, g := range []string{"*.list", "*.sources"} {
		files, _ := filepath.Glob(filepath.Join(dir, g))
		for _, f := range files {
			if data, err := os.ReadFile(f); err == nil && reOldPHPSource.Match(data) {
				return true
			}
		}
	}
	return false
}

// phpSourceScript is shared with install.sh.
var phpSourceScript = scripts.PHPSource

// switchPHPSource replaces the frozen PPA by the maintainer's new source. A
// failure leaves the old one, and the update goes on with what there is.
func switchPHPSource(w io.Writer) {
	if !oldPHPSource(aptLists) {
		return
	}
	fmt.Fprintln(w, "\n== PHP source ==")
	cmd := exec.Command("bash", "-c", strings.ReplaceAll(phpSourceScript, "\r\n", "\n"), "hostq-php-source", "switch")
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(w, "The PHP source was not changed: "+err.Error())
	}
}

var rePHPBranch = regexp.MustCompile(`(?m)^php(\d+\.\d+)(?:-|$)`)

// newPHPPins are apt preferences that keep out every PHP version of which nothing
// is installed. `available` has one package name on each line.
func newPHPPins(installed []string, available string) string {
	seen := map[string]bool{}
	for _, m := range rePHPBranch.FindAllStringSubmatch(strings.Join(installed, "\n"), -1) {
		seen[m[1]] = true
	}
	pins := []string{}
	for _, m := range rePHPBranch.FindAllStringSubmatch(available, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			pins = append(pins, "Package: php"+m[1]+"*\nPin: release *\nPin-Priority: -1\n")
		}
	}
	sort.Strings(pins)
	return strings.Join(pins, "\n")
}

// upgradeWithoutNewPHP runs apt-get so that it does not bring a new PHP version.
// Packages like php-mysql, which phpMyAdmin needs, always want the newest one.
// The preferences are for this one command; the server keeps its own.
func upgradeWithoutNewPHP(w io.Writer, pkgs, args []string) error {
	names, err := exec.Command("apt-cache", "pkgnames", "php").Output()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "hostq-apt-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	own, _ := os.ReadFile("/etc/apt/preferences")
	_, err = f.WriteString(string(own) + "\n\n" + newPHPPins(pkgs, string(names)))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return runLogged(w, "apt-get", append([]string{"-o", "Dir::Etc::Preferences=" + f.Name()}, args...)...)
}

// runSecurityUpdate upgrades the installed web-stack packages in place and
// applies the hardening files. Existing config files are always kept
// (--force-confold), so hostQ's nginx.conf / php.ini edits survive.
func (a *App) runSecurityUpdate(w io.Writer) error {
	if _, err := exec.LookPath("apt-get"); err != nil {
		return fmt.Errorf("apt-get not found — security updates need Ubuntu or Debian")
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("must run as root (sudo hostq security-update)")
	}
	fmt.Fprintf(w, "hostQ security update — %s\n", time.Now().Format(time.RFC1123))
	switchPHPSource(w)
	if err := aptUpdate(w); err != nil {
		return fmt.Errorf("apt-get update failed: %w", err)
	}
	pkgs := stackPackages()
	if len(pkgs) == 0 {
		fmt.Fprintln(w, "No nginx/PHP/OpenSSL packages installed.")
	} else {
		args := append([]string{"-o", aptWait, "install", "-y", "--only-upgrade",
			"-o", "Dpkg::Options::=--force-confdef",
			"-o", "Dpkg::Options::=--force-confold"}, pkgs...)
		err := upgradeWithoutNewPHP(w, pkgs, args)
		if err != nil { // the fixes matter more than one PHP version too many
			err = runLogged(w, "apt-get", args...)
		}
		if err != nil {
			return fmt.Errorf("package upgrade failed: %w", err)
		}
	}

	fmt.Fprintln(w, "\n== Hardening ==")
	if err := ensureNginxHardening(w); err != nil {
		fmt.Fprintln(w, "nginx hardening skipped: "+err.Error())
	}
	ensurePHPHardening(w)

	fmt.Fprintln(w, "\n== Reload ==")
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		fmt.Fprintln(w, "nginx -t FAILED — not reloading:\n"+strings.TrimSpace(string(out)))
	} else if isNginxActive() {
		if err := runLogged(w, "systemctl", "reload", "nginx"); err != nil {
			fmt.Fprintln(w, "nginx reload failed: "+err.Error())
		}
	}
	for _, br := range installedFPMBranches() {
		bin := "php-fpm" + br
		if _, err := exec.LookPath(bin); err != nil {
			continue
		}
		if out, err := exec.Command(bin, "-t").CombinedOutput(); err != nil {
			fmt.Fprintf(w, "%s -t FAILED — not restarting: %s\n", bin, strings.TrimSpace(tail(string(out), 200)))
			continue
		}
		restartPHP(w, br)
	}

	invalidateStackReport()
	rep := a.stackReport()
	fmt.Fprintln(w, "\n== Result ==")
	printStackReport(w, rep)
	a.audit("security.update", "success", fmt.Sprintf("%d packages, %d issues left", len(pkgs), rep.Bad))
	return nil
}

func printStackReport(w io.Writer, rep StackReport) {
	fmt.Fprintf(w, "hostQ web-stack security (advisories through %s)\n", rep.Advisory)
	if !rep.Supported {
		fmt.Fprintln(w, "  not a Debian/Ubuntu host — nothing to check")
		return
	}
	mark := map[string]string{"ok": "✓", "warn": "!", "bad": "✗"}
	for _, it := range rep.Items {
		line := fmt.Sprintf("  %s %-10s %-10s %s", mark[it.Level], it.Name, it.Installed, it.Status)
		if it.Candidate != "" {
			line += " → " + it.Candidate
		}
		fmt.Fprintln(w, line)
		if it.Note != "" && it.Level != "ok" {
			fmt.Fprintln(w, "      "+it.Note)
		}
	}
	for _, h := range rep.Hardening {
		fmt.Fprintf(w, "  %s %s: %s\n", mark[h.Level], h.Name, h.Status)
	}
	for _, f := range rep.Findings {
		fmt.Fprintf(w, "  %s %s:%d %s [%s]\n      %s\n", mark[f.Level], f.File, f.Line, f.Risk, f.CVEs, f.Advice)
	}
	fmt.Fprintf(w, "\n%d critical, %d warnings. %s\n", rep.Bad, rep.Warn, rep.UpdateHint)
}

// ---- background job for the panel -----------------------------------------

type secJob struct {
	mu       sync.Mutex
	running  bool
	started  time.Time
	finished time.Time
	err      string
}

var stackJob secJob

func (a *App) secJobLog() string { return filepath.Join(a.cfg.DataDir, "security-update.log") }

// startSecurityUpdate runs the updater in the background so a long apt run
// (or nginx restarting under the reverse proxy) can't cut the HTTP request.
func (a *App) startSecurityUpdate() bool {
	stackJob.mu.Lock()
	if stackJob.running {
		stackJob.mu.Unlock()
		return false
	}
	stackJob.running, stackJob.started, stackJob.err = true, time.Now(), ""
	stackJob.mu.Unlock()
	go func() {
		f, err := os.Create(a.secJobLog())
		var w io.Writer = io.Discard
		if err == nil {
			w = f
			defer f.Close()
		}
		var runErr error
		a.withConfigLock(func() { runErr = a.runSecurityUpdate(w) })
		if runErr != nil {
			fmt.Fprintln(w, "\nERROR: "+runErr.Error())
			a.audit("security.update", "failure", runErr.Error())
		}
		stackJob.mu.Lock()
		stackJob.running, stackJob.finished = false, time.Now()
		if runErr != nil {
			stackJob.err = runErr.Error()
		}
		stackJob.mu.Unlock()
	}()
	return true
}

// stackPeek is the template-facing form of peekStackReport: nil until the
// first background check has finished.
func stackPeek(a *App) any {
	if rep, ok := a.peekStackReport(); ok && rep.Supported {
		return rep
	}
	return nil
}
