package panel

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/stack"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Minimum upstream versions that contain every security fix published up to
// 2026-12-25. Nginx: stable 1.30.9 / mainline 1.31.11 (09 Dec 2026). PHP: the
// 17 Dec 2026 releases.

// ---- version helpers (pure, tested) ----------------------------------------

// ---- system probes ---------------------------------------------------------

// ---- report ----------------------------------------------------------------

var (
	stackCacheMu sync.Mutex
	stackCached  *stack.Report
)

// cachedStackReport returns a report at most `maxAge` old. dpkg/apt-cache cost
// a few hundred ms, too much for every dashboard render.
func (a *App) cachedStackReport(maxAge time.Duration) stack.Report {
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
func (a *App) peekStackReport() (stack.Report, bool) {
	stackCacheMu.Lock()
	var rep stack.Report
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

func (a *App) stackReport() stack.Report {
	rep := stack.Report{
		Checked:    time.Now(),
		Advisory:   stack.AdvisoryDate,
		UpdateHint: "Upgrades are never automatic. Apply them from this page or with: " + distro.AsRoot("hostq security-update"),
	}
	if _, err := exec.LookPath("dpkg-query"); err != nil && !distro.Here.UsesDNF() {
		return rep // the computer of a developer: nothing to inspect
	}
	rep.Supported = true

	// Nginx.
	if run := stack.NginxRunningVersion(); run != "" {
		pkg := stack.DpkgVersion("nginx")
		if pkg == "" {
			pkg = stack.DpkgVersion("nginx-core")
		}
		cand := stack.AptCandidate("nginx")
		it := stack.Item{Name: "Nginx", Installed: run, Package: pkg,
			MinSafe: stack.NginxStableSafe + " stable / " + stack.NginxMainlineSafe + " mainline"}
		if cand != "" && pkg != "" && cand != pkg {
			it.Candidate = cand
		}
		switch {
		case stack.NginxUpstreamFixed(run):
			it.Level, it.Status = "ok", "Patched"
			it.Note = "Contains every nginx.org fix up to " + stack.AdvisoryDate + "."
		case it.Candidate != "":
			it.Level, it.Status = "bad", "Security update available"
			it.Note = "A newer package is available from the package sources of this server. Apply updates to install it."
		case stack.DistroNginxFixed(pkg):
			it.Level, it.Status = "ok", "Patched by Ubuntu"
			it.MinSafe = pkg
			it.Note = "Ubuntu keeps the number " + run + " and adds the fixes to it. This package has every one that concerns it up to " + stack.AdvisoryDate + "."
		case stack.IsDistroBuild(pkg):
			it.Level, it.Status = "warn", "Distro build"
			it.Note = map[bool]string{false: "Ubuntu/Debian", true: "Rocky Linux and AlmaLinux"}[distro.Here.UsesDNF()] + " backport security fixes into " + run + " without changing the version. " +
				"It is current for your package sources, but fixes for nginx's 2026 advisories depend on your distro shipping them."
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
	for _, br := range stack.PHPBranchesKnown {
		run := stack.PHPRunningVersion(br)
		if run == "" {
			continue
		}
		pkg := stack.DpkgVersion("php" + br + "-fpm")
		if pkg == "" {
			pkg = stack.DpkgVersion("php" + br + "-cli")
		}
		cand := stack.AptCandidate("php" + br + "-fpm")
		it := stack.Item{Name: "PHP " + br, Installed: run, Package: pkg, Sites: usage[br]}
		if cand != "" && pkg != "" && cand != pkg {
			it.Candidate = cand
		}
		min, supported := stack.PHPMinSafe[br]
		it.MinSafe = min
		switch {
		case !supported:
			it.Level, it.Status = "bad", "End of life"
			it.MinSafe = "—"
			it.Note = "PHP " + br + " no longer receives security fixes. Move its sites to PHP 8.4 or 8.5."
		case stack.CompareVersions(run, min) >= 0:
			it.Level, it.Status = "ok", "Patched"
			it.Note = "Includes the fixes of 19 Nov and 17 Dec 2026."
		case it.Candidate != "" && stack.CompareVersions(stack.UpstreamVersion(it.Candidate), min) >= 0:
			it.Level, it.Status = "bad", "Security update available"
			it.Note = "Update to " + stack.UpstreamVersion(it.Candidate) + ", which has the security fixes up to 17 Dec 2026."
		default:
			it.Level, it.Status = "bad", "Vulnerable"
			it.Note = "Below " + min + " and no fixed package in the package sources of this server."
			if stack.OldPHPSource(stack.AptLists) {
				it.Note = "Below " + min + ". This server still gets PHP from a source that was shut down on 20 Nov 2026. " +
					"Apply updates: that changes it to the maintainer's new one, packages.sury.org, and installs the fixes."
			}
		}
		if end := stack.PHPSecurityEnds[br]; end != "" && it.Level == "ok" && end <= "2027-01-31" {
			it.Level, it.Status = "warn", "Patched · support ends "+end
			it.Note = "PHP " + br + " stops getting security fixes on " + end + ". Plan to move its sites to PHP 8.4 or 8.5."
		}
		rep.Items = append(rep.Items, it)
	}

	// OpenSSL (TLS for both Nginx and PHP's openssl ext).
	for _, pkg := range []string{"openssl"} {
		if v := stack.DpkgVersion(pkg); v != "" {
			it := stack.Item{Name: "OpenSSL", Installed: stack.UpstreamVersion(v), Package: v, MinSafe: "the newest package"}
			if c := stack.AptCandidate(pkg); c != "" && c != v {
				it.Candidate = c
				it.Level, it.Status = "warn", "Update available"
				it.Note = "A newer OpenSSL package is available."
			} else {
				it.Level, it.Status = "ok", "Current"
				it.Note = "Matches the newest package of this server."
			}
			rep.Items = append(rep.Items, it)
		}
	}

	rep.Findings = stack.ScanNginxRisks(stack.NginxConfFiles())
	rep.Hardening = stack.HardeningStatus()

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

// ---- hardening writers -----------------------------------------------------

// runHarden applies only the hardening files (no package changes), then
// reloads nginx and restarts PHP-FPM if their config tests pass.
func (a *App) runHarden(w io.Writer) {
	if err := stack.EnsureNginxHardening(w); err != nil {
		fmt.Fprintln(w, "nginx hardening skipped: "+err.Error())
	} else if isNginxActive() {
		if out, err := exec.Command("nginx", "-t").CombinedOutput(); err == nil {
			_ = stack.RunLogged(w, "systemctl", "reload", "nginx")
		} else {
			fmt.Fprintln(w, "nginx -t failed, not reloading: "+strings.TrimSpace(system.Tail(string(out), 300)))
		}
	}
	for _, br := range stack.EnsurePHPHardening(w) {
		restartPHP(w, br)
	}
	invalidateStackReport()
}

// ---- explicit updater ------------------------------------------------------

// runSecurityUpdate upgrades the installed web-stack packages in place and
// applies the hardening files. Existing config files are always kept
// (--force-confold), so hostQ's nginx.conf / php.ini edits survive. The packages take
// minutes, so only the settings wait for the configuration lock.
func (a *App) runSecurityUpdate(w io.Writer) error {
	dnf := distro.Here.UsesDNF()
	if _, err := exec.LookPath("apt-get"); err != nil && !dnf {
		return fmt.Errorf("apt-get not found — security updates need Ubuntu or Debian")
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("must run as root (%s)", distro.AsRoot("hostq security-update"))
	}
	fmt.Fprintf(w, "hostQ security update — %s\n", time.Now().Format(time.RFC1123))
	if !dnf {
		stack.SwitchPHPSource(w)
		if err := stack.AptUpdate(w); err != nil {
			return fmt.Errorf("apt-get update failed: %w", err)
		}
	}
	pkgs := stack.Packages()
	if len(pkgs) == 0 {
		fmt.Fprintln(w, "No nginx/PHP/OpenSSL packages installed.")
	} else if dnf { // it keeps changed settings by itself
		if err := stack.RunLogged(w, "dnf", append([]string{"-y", "--refresh", "upgrade"}, pkgs...)...); err != nil {
			return fmt.Errorf("package upgrade failed: %w", err)
		}
	} else {
		args := append([]string{"-o", system.AptWait, "install", "-y", "--only-upgrade",
			"-o", "Dpkg::Options::=--force-confdef",
			"-o", "Dpkg::Options::=--force-confold"}, pkgs...)
		err := stack.UpgradeWithoutNewPHP(w, pkgs, args)
		if err != nil { // the fixes matter more than one PHP version too many
			err = stack.RunLogged(w, "apt-get", args...)
		}
		if err != nil {
			return fmt.Errorf("package upgrade failed: %w", err)
		}
	}

	defer a.lockConfig()()
	fmt.Fprintln(w, "\n== Hardening ==")
	if err := stack.EnsureNginxHardening(w); err != nil {
		fmt.Fprintln(w, "nginx hardening skipped: "+err.Error())
	}
	stack.EnsurePHPHardening(w)

	fmt.Fprintln(w, "\n== Reload ==")
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		fmt.Fprintln(w, "nginx -t FAILED — not reloading:\n"+strings.TrimSpace(string(out)))
	} else if isNginxActive() {
		if err := stack.RunLogged(w, "systemctl", "reload", "nginx"); err != nil {
			fmt.Fprintln(w, "nginx reload failed: "+err.Error())
		}
	}
	for _, br := range stack.InstalledFPMBranches() {
		bin := distro.Here.PHPDaemon(br)
		if _, err := exec.LookPath(bin); err != nil {
			continue
		}
		if out, err := exec.Command(bin, "-t").CombinedOutput(); err != nil {
			fmt.Fprintf(w, "%s -t FAILED — not restarting: %s\n", bin, strings.TrimSpace(system.Tail(string(out), 200)))
			continue
		}
		restartPHP(w, br)
	}

	invalidateStackReport()
	rep := a.stackReport()
	fmt.Fprintln(w, "\n== Result ==")
	stack.PrintReport(w, rep)
	a.audit("security.update", "success", fmt.Sprintf("%d packages, %d issues left", len(pkgs), rep.Bad))
	return nil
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
		runErr := a.runSecurityUpdate(w)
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
