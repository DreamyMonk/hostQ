// Package stack knows which versions of Nginx and PHP have known security holes, and
// checks what is installed against it.
package stack

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

const nginxHardeningPath = "/etc/nginx/conf.d/hostq-hardening.conf"

const phpHardeningName = "99-hostq-hardening.ini"

func NginxConfFiles() []string {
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

var reAliasLine = regexp.MustCompile(`^\s*alias\s+`)

var reTryFilesLine = regexp.MustCompile(`^\s*try_files\s+`)

var reServerTokens = regexp.MustCompile(`^\s*server_tokens\s+off\b`)

// ScanNginxRisks walks the given config files for risky directives. Commented
// lines are skipped. alias + try_files in the same file is reported once per
// file (CVE-2026-125283 needs them combined).
func ScanNginxRisks(files []string) []Finding {
	out := []Finding{}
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
						out = append(out, Finding{File: f, Line: n, Text: stmt, Risk: r.risk, CVEs: r.cves, Level: r.level, Advice: r.advice})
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
			out = append(out, Finding{File: f, Line: aliasLine, Text: "alias … + try_files", Risk: "alias combined with try_files (buffer overflow)", CVEs: "CVE-2026-125283", Level: "warn", Advice: "Use root instead of alias in that location, or upgrade nginx."})
		}
	}
	return out
}

func nginxHasServerTokensOff() bool {
	for _, f := range NginxConfFiles() {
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

func HardeningStatus() []Item {
	out := []Item{}
	if _, err := os.Stat("/etc/nginx"); err == nil {
		it := Item{Name: "Nginx: hide version (server_tokens off)"}
		if nginxHasServerTokensOff() {
			it.Level, it.Status = "ok", "On"
		} else {
			it.Level, it.Status = "warn", "Off"
			it.Note = "Nginx advertises its exact version, which makes targeting known CVEs trivial."
		}
		out = append(out, it)
	}
	for _, br := range InstalledFPMBranches() {
		it := Item{Name: "PHP " + br + "-FPM: hardening ini"}
		if _, err := os.Stat(filepath.Join(distro.Here.PHPSettings(br), phpHardeningName)); err == nil {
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

const phpHardeningIni = `; hostQ security hardening (managed by hostq security-update).
; cgi.fix_pathinfo=0 removes the PATH_INFO correction code path
; (CVE-2026-129538); Nginx already passes SCRIPT_FILENAME and PATH_INFO.
expose_php = Off
cgi.fix_pathinfo = 0
session.use_strict_mode = 1
session.use_only_cookies = 1
session.cookie_httponly = 1
`

// EnsureNginxHardening writes conf.d/hostq-hardening.conf with
// `server_tokens off;` unless some other file already sets server_tokens off.
// The change is kept only if `nginx -t` passes.
func EnsureNginxHardening(w io.Writer) error {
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
	if err := system.WriteFileAtomic(nginxHardeningPath, []byte(conf), 0644); err != nil {
		return err
	}
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		_ = os.Remove(nginxHardeningPath)
		return fmt.Errorf("nginx -t rejected hardening, removed it: %s", strings.TrimSpace(system.Tail(string(out), 300)))
	}
	fmt.Fprintln(w, "nginx: wrote "+nginxHardeningPath+" (server_tokens off)")
	return nil
}

// EnsurePHPHardening writes the hardening ini for every installed FPM branch,
// keeping it only if `php-fpmX.Y -t` passes. Returns branches changed.
func EnsurePHPHardening(w io.Writer) []string {
	changed := []string{}
	for _, br := range InstalledFPMBranches() {
		path := filepath.Join(distro.Here.PHPSettings(br), phpHardeningName)
		if data, err := os.ReadFile(path); err == nil && string(data) == phpHardeningIni {
			continue
		}
		if err := system.WriteFileAtomic(path, []byte(phpHardeningIni), 0644); err != nil {
			fmt.Fprintf(w, "php%s: could not write hardening ini: %v\n", br, err)
			continue
		}
		if _, err := exec.LookPath(distro.Here.PHPDaemon(br)); err == nil {
			if out, err := exec.Command(distro.Here.PHPDaemon(br), "-t").CombinedOutput(); err != nil {
				_ = os.Remove(path)
				fmt.Fprintf(w, "php%s: config test failed, hardening removed: %s\n", br, strings.TrimSpace(system.Tail(string(out), 200)))
				continue
			}
		}
		fmt.Fprintf(w, "php%s: wrote %s\n", br, path)
		changed = append(changed, br)
	}
	return changed
}
