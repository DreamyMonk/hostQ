package panel

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// MalfixReport is the persistent integrity-check result for a WP install.
type MalfixReport struct {
	Domain        string              `json:"domain"`
	Path          string              `json:"path"`
	When          string              `json:"when"`
	Took          string              `json:"took"`
	CoreOK        bool                `json:"core_ok"`
	CoreFailed    []string            `json:"core_failed"`
	PluginsFailed map[string][]string `json:"plugins_failed"`
	Notes         []string            `json:"notes,omitempty"` // what could not be checked
	Summary       string              `json:"summary"`
}

var coreFailRe = regexp.MustCompile(`(?i)file (?:(?:doesn't|does not) verify against checksum|should not exist):\s*(.+)`)

// parseCoreCheck reads `wp core verify-checksums`. Only the success message of a
// command that worked counts as verified.
func parseCoreCheck(out string, err error) (ok bool, failed []string) {
	for _, m := range coreFailRe.FindAllStringSubmatch(out, -1) {
		failed = append(failed, strings.TrimSpace(m[1]))
	}
	return err == nil && len(failed) == 0 && strings.Contains(strings.ToLower(out), "verifies against checksums"), failed
}

// parsePluginCheck reads `wp plugin verify-checksums --format=json`, which prints
// a list when files differ, and messages before and after it.
func parsePluginCheck(out string, err error) (failed map[string][]string, note string) {
	failed = map[string][]string{}
	if i := strings.Index(out, "[{"); i >= 0 {
		var rows []struct {
			Plugin  string `json:"plugin_name"`
			File    string `json:"file"`
			Message string `json:"message"`
		}
		if json.NewDecoder(strings.NewReader(out[i:])).Decode(&rows) == nil {
			for _, r := range rows {
				failed[r.Plugin] = append(failed[r.Plugin], r.File+" ("+strings.ToLower(r.Message)+")")
			}
		}
	}
	skipped := strings.Count(strings.ToLower(out), "could not retrieve the checksums")
	switch {
	case skipped > 0:
		note = certs.Plural(skipped, "plugin") + " could not be checked (not from wordpress.org)"
	case err != nil && len(failed) == 0:
		note = "plugins not checked: " + lastLine(out, err.Error())
	}
	return failed, note
}

func (a *App) runMalfix(site Site) (report MalfixReport) {
	gently(func() { report = a.checkWordPressFiles(site) })
	return report
}

func (a *App) checkWordPressFiles(site Site) MalfixReport {
	start := time.Now()
	report := MalfixReport{
		Domain:        site.Domain,
		Path:          site.Root,
		When:          start.Format(time.RFC3339),
		PluginsFailed: map[string][]string{},
	}
	if wp, ok := a.siteWP(site); ok {
		site.Root, report.Path = wp, wp
	} else if _, err := os.Stat(filepath.Join(site.Root, "wp-config.php")); err != nil {
		report.Summary = "Not a WordPress install."
		report.Took = time.Since(start).Round(time.Millisecond).String()
		_ = a.saveMalfixReport(report)
		return report
	}

	out, err := wpExec(site.Root, "core", "verify-checksums")
	report.CoreOK, report.CoreFailed = parseCoreCheck(out, err)
	if !report.CoreOK && len(report.CoreFailed) == 0 {
		report.Notes = append(report.Notes, "WordPress itself could not be checked: "+lastLine(out, "no answer"))
	}
	out, err = wpExec(site.Root, "plugin", "verify-checksums", "--all", "--format=json")
	var note string
	if report.PluginsFailed, note = parsePluginCheck(out, err); note != "" {
		report.Notes = append(report.Notes, note)
	}
	// wordpress.org has no checksums for themes.
	report.Notes = append(report.Notes, "themes cannot be checked")

	report.Summary = malfixSummary(report)
	report.Took = time.Since(start).Round(time.Millisecond).String()
	_ = a.saveMalfixReport(report)
	return report
}

func malfixSummary(r MalfixReport) string {
	parts := []string{}
	if !r.CoreOK || len(r.CoreFailed) > 0 {
		if len(r.CoreFailed) > 0 {
			parts = append(parts, itoa(len(r.CoreFailed))+" core file(s) altered")
		} else {
			parts = append(parts, "core integrity unverified")
		}
	} else {
		parts = append(parts, "core OK")
	}
	if n := len(r.PluginsFailed); n > 0 {
		parts = append(parts, itoa(n)+" plugin(s) altered")
	}
	return strings.Join(append(parts, r.Notes...), " · ")
}

func (a *App) malfixReportPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "malfix", domain+".json")
}

func (a *App) saveMalfixReport(report MalfixReport) error {
	dir := filepath.Join(a.cfg.DataDir, "malfix")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(report, "", "  ")
	return os.WriteFile(a.malfixReportPath(report.Domain), data, 0600)
}

func (a *App) loadMalfixReport(domain string) (*MalfixReport, error) {
	data, err := os.ReadFile(a.malfixReportPath(domain))
	if err != nil {
		return nil, err
	}
	var r MalfixReport
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, err
	}
	if r.PluginsFailed == nil {
		r.PluginsFailed = map[string][]string{}
	}
	return &r, nil
}

var wpVersionRe = regexp.MustCompile(`^\d+(\.\d+){1,3}([.-][A-Za-z0-9]+)*$`)

// repairCore downloads the installed version of WordPress again over the site,
// without wp-content (so themes, plugins and uploads stay). wp-config.php is not
// part of the download. Taking the latest version instead would be an update.
func (a *App) repairCore(site Site) (string, error) {
	if wp, ok := a.siteWP(site); ok {
		site.Root = wp
	}
	args := []string{"core", "download", "--force", "--skip-content"}
	info := wpValue(site.Root, "core", "version", "--extra")
	version := system.FirstMatch(info, `WordPress version:\s*(\S+)`)
	if !wpVersionRe.MatchString(version) {
		return "The installed version could not be read.", errors.New("unknown version")
	}
	args = append(args, "--version="+version)
	if locale := system.FirstMatch(info, `Package language:\s*(\S+)`); localeRe.MatchString(locale) {
		args = append(args, "--locale="+locale)
	}
	out, err := wpExec(site.Root, args...)
	return cleanWPOutput(out), err
}

func (a *App) repairPlugin(site Site, slug string) (string, error) {
	if !pluginSlugRe.MatchString(slug) {
		return "Invalid plugin name.", errors.New("invalid name")
	}
	if wp, ok := a.siteWP(site); ok {
		site.Root = wp
	}
	args := []string{"plugin", "install", slug, "--force"}
	if v := wpValue(site.Root, "plugin", "get", slug, "--field=version"); wpVersionRe.MatchString(v) {
		args = append(args, "--version="+v)
	}
	out, err := wpExec(site.Root, args...)
	return cleanWPOutput(out), err
}

var localeRe = regexp.MustCompile(`^[a-z]{2,3}(_[A-Za-z]+)*$`)

var pluginSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Malfix HTTP handler
func (a *App) malfix(w http.ResponseWriter, r *http.Request) {
	domain := strings.ToLower(strings.TrimSpace(r.FormValue("domain")))
	site, ok := a.findSite(domain)
	if !ok {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/site?domain="+domain+"&tab=wordpress", http.StatusSeeOther)
		return
	}
	action := r.FormValue("action")
	slug := strings.ToLower(strings.TrimSpace(r.FormValue("slug")))
	output := ""
	auditTarget := domain
	switch action {
	case "scan":
		report := a.runMalfix(site)
		output = "Integrity scan: " + report.Summary + " · " + report.Took
		a.audit("malfix.scan", "success", domain)
	case "repair-core", "repair-plugin", "repair-all":
		var b strings.Builder
		var failed error
		run := func(what string, fix func() (string, error)) {
			out, err := fix()
			if err != nil {
				failed = err
				b.WriteString("Failed: " + what + ". ")
			}
			b.WriteString(lastLine(out, "Done.") + "\n")
		}
		plugin := func(s string) { run("plugin "+s, func() (string, error) { return a.repairPlugin(site, s) }) }
		switch action {
		case "repair-core":
			run("WordPress", func() (string, error) { return a.repairCore(site) })
		case "repair-plugin":
			plugin(slug)
			auditTarget = domain + "/" + slug
		default:
			report, err := a.loadMalfixReport(domain)
			if err != nil {
				fresh := a.runMalfix(site)
				report = &fresh
			}
			if !report.CoreOK {
				run("WordPress", func() (string, error) { return a.repairCore(site) })
			}
			for s := range report.PluginsFailed {
				plugin(s)
			}
		}
		// Check again: files that somebody added stay, and have to be shown.
		report := a.runMalfix(site)
		status := "success"
		if failed != nil {
			status = "failure"
			w.Header().Set(resultHeader, "failed")
		}
		a.audit("malfix."+action, status, auditTarget)
		output = b.String() + "Checked again: " + report.Summary
	default:
		output = "Unknown action."
	}
	http.Redirect(w, r, "/site?domain="+domain+"&tab=wordpress&output="+queryEscape(output), http.StatusSeeOther)
}
