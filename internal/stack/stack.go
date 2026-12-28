package stack

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
)

const NginxStableSafe = "1.30.9"

const NginxMainlineSafe = "1.31.11"

const AdvisoryDate = "2026-12-25"

// nginxDistroSafe is, for the Nginx of an Ubuntu release, the first package
// revision whose changelog has the fix for every 2026 advisory that concerns
// that version. Ubuntu 26.04 is not here: CVE-2026-141135 was still open.
var nginxDistroSafe = map[string]int{
	"1.18.0-6ubuntu14.": 25, // 22.04
	"1.24.0-2ubuntu7.":  23, // 24.04
}

// Item is one row of the report: a component and how its version
// compares to the first release with all fixes.
type Item struct {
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
type Finding struct {
	File   string
	Line   int
	Text   string
	Risk   string
	CVEs   string
	Level  string // warn | bad
	Advice string
}

type Report struct {
	Checked    time.Time
	Supported  bool // false when not on a Debian/Ubuntu box (dev, Windows)
	Items      []Item
	Findings   []Finding
	Hardening  []Item // hardening files present or missing
	Bad, Warn  int
	Advisory   string
	UpdateHint string
}

// UpstreamVersion strips a Debian epoch and revision: "1:8.3.37-1+ubuntu…" →
// "8.3.37", "1.24.0-2ubuntu7.5" → "1.24.0".
func UpstreamVersion(pkg string) string {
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
	for _, p := range strings.Split(UpstreamVersion(v), ".") {
		n, err := strconv.Atoi(strings.TrimFunc(p, func(r rune) bool { return r < '0' || r > '9' }))
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}

// CompareVersions compares two dotted versions numerically (-1, 0, 1).
func CompareVersions(a, b string) int {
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

// NginxUpstreamFixed reports whether an upstream nginx version contains every
// fix up to the advisory date: 1.30.x ≥ 1.30.9, 1.31.x ≥ 1.31.11, or ≥ 1.32.
func NginxUpstreamFixed(v string) bool {
	p := parseVer(v)
	if len(p) < 2 || p[0] != 1 {
		return len(p) > 0 && p[0] > 1
	}
	switch {
	case p[1] >= 32:
		return true
	case p[1] == 31:
		return CompareVersions(v, NginxMainlineSafe) >= 0
	case p[1] == 30:
		return CompareVersions(v, NginxStableSafe) >= 0
	}
	return false
}

// IsDistroBuild is true for packages of the system itself, which get security fixes
// without changing the upstream version number.
func IsDistroBuild(pkgVer string) bool {
	return strings.Contains(pkgVer, "ubuntu") || regexp.MustCompile(`\+deb\d+u|\.el\d+(?:_\d+(?:\.\d+)?)?$`).MatchString(pkgVer)
}

// DistroNginxFixed reports whether Ubuntu's own package has every known fix.
func DistroNginxFixed(pkgVer string) bool {
	for prefix, first := range nginxDistroSafe {
		if rest := strings.TrimPrefix(pkgVer, prefix); rest != pkgVer {
			n, err := strconv.Atoi(rest)
			return err == nil && n >= first
		}
	}
	return false
}

func DpkgVersion(pkg string) string {
	if distro.Here.UsesDNF() {
		return distro.Here.Installed(pkg)[pkg]
	}
	out, err := exec.Command("dpkg-query", "-W", "-f=${Version}", pkg).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// AptCandidate returns the version that an update would install, "" if unknown.
func AptCandidate(pkg string) string {
	if distro.Here.UsesDNF() {
		out, _ := exec.Command("dnf", append([]string{"-q", "repoquery", "--latest-limit=1", "--qf", "%{version}-%{release}\n"}, distro.Here.Packages(pkg)...)...).Output()
		return strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	}
	out, err := exec.Command("apt-cache", "policy", pkg).Output()
	if err != nil {
		return ""
	}
	return ParseAptCandidate(string(out))
}

func ParseAptCandidate(policy string) string {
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

func NginxRunningVersion() string {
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

var reStackPkg = regexp.MustCompile(`^(nginx|nginx-[a-z0-9-]+|libnginx-mod-[a-z0-9.-]+|php\d\.\d-[a-z0-9-]+|php\d\.\d|php-common|openssl|libssl3|libssl3t64)$`)

var reStackRPM = regexp.MustCompile(`(?m)^(?:nginx|nginx-[a-z0-9-]+|php\d\d-[a-z0-9-]+|openssl|openssl-libs)$`)

// Packages lists installed packages the updater is allowed to upgrade.
func Packages() []string {
	if distro.Here.UsesDNF() {
		out, _ := exec.Command("rpm", "-qa", "--qf", "%{NAME}\n").Output()
		pkgs := reStackRPM.FindAllString(string(out), -1)
		sort.Strings(pkgs)
		return pkgs
	}
	out, err := exec.Command("dpkg-query", "-W", "-f=${binary:Package}\t${db:Status-Abbrev}\n").Output()
	if err != nil {
		return nil
	}
	return FilterPackages(string(out))
}

func FilterPackages(dpkgOut string) []string {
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

func RunLogged(w io.Writer, name string, args ...string) error {
	fmt.Fprintf(w, "\n$ %s %s\n", name, strings.Join(args, " "))
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_MODE=a")
	cmd.Stdout, cmd.Stderr = w, w
	return cmd.Run()
}

// AptUpdate reads the package lists. Its lock has no waiting time of its own, so
// this tries again while another program holds it.
func AptUpdate(w io.Writer) error {
	for try := 1; ; try++ {
		var said bytes.Buffer
		err := RunLogged(io.MultiWriter(w, &said), "apt-get", "update")
		if err == nil || try == 20 || !strings.Contains(said.String(), "Could not get lock") {
			return err
		}
		fmt.Fprintln(w, "Another program is updating the system. Waiting…")
		time.Sleep(15 * time.Second)
	}
}

const AptLists = "/etc/apt/sources.list.d"

func PrintReport(w io.Writer, rep Report) {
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
