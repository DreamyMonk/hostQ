package panel

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Per-site PHP value overrides — persisted at
// /etc/hostq/sites/<domain>.php.ini. writeNginxSite collects every non-
// blank, non-comment line and emits one fastcgi_param PHP_VALUE inside the
// site's .php location, so changes apply on the next Nginx reload without
// editing the system-wide php.ini.

// managedPHPKeys is the curated set the friendly form exposes. The order
// is what gets rendered in the UI.
var managedPHPKeys = []struct {
	Key   string
	Label string
	Hint  string
}{
	{"upload_max_filesize", "Upload max filesize", "Max size of a single uploaded file. Example: 64M"},
	{"post_max_size", "POST max size", "Max size of an HTTP POST body (form + uploads). Set ≥ upload_max_filesize. Example: 64M"},
	{"memory_limit", "Memory limit", "Per-request memory budget. Example: 256M"},
	{"max_execution_time", "Max execution time", "Seconds before PHP kills a script. Example: 300"},
	{"max_input_time", "Max input time", "Seconds to spend parsing the request body. Example: 60"},
	{"max_input_vars", "Max input vars", "Hard cap on POST/GET variables. Example: 3000"},
	{"date.timezone", "Default timezone", "IANA name. Example: UTC, Europe/Berlin, Asia/Kolkata"},
	{"display_errors", "Display errors", "On (dev) / Off (prod)"},
	{"file_uploads", "File uploads", "On / Off"},
	{"allow_url_fopen", "allow_url_fopen", "On / Off — required by some plugins, security risk if not needed"},
}

func (a *App) sitePHPIniPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "sites", domain+".php.ini")
}

func (a *App) loadSitePHPIni(domain string) string {
	data, _ := os.ReadFile(a.sitePHPIniPath(domain))
	return string(data)
}

func (a *App) saveSitePHPIni(domain, content string) error {
	p := a.sitePHPIniPath(domain)
	if strings.TrimSpace(content) == "" {
		_ = os.Remove(p)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	return system.WriteFileAtomic(p, []byte(content), 0644)
}

var phpIniLineRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*\s*=[^$]*$`)

// setSitePHPIni applies PHP settings, or leaves the old ones when Nginx refuses:
// a bad line that stays saved would make every later change fail too.
// phpSaved says what saving did. Apache hands requests to PHP itself, without
// these settings.
func phpSaved(site Site) string {
	if site.Backend == "apache" {
		return "Saved, but this website runs through Apache. Only the web server's upload limit follows this page. Put PHP settings in a .user.ini file in the website folder."
	}
	return "PHP settings saved."
}

func (a *App) setSitePHPIni(site Site, content string) error {
	for _, line := range phpIniLines(content) {
		if !phpIniLineRe.MatchString(line) {
			return fmt.Errorf("this line cannot be used: %s", line)
		}
	}
	old := a.loadSitePHPIni(site.Domain)
	if err := a.saveSitePHPIni(site.Domain, content); err != nil {
		return err
	}
	err := a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion)
	if err != nil {
		_ = a.saveSitePHPIni(site.Domain, old)
	}
	return err
}

// parseSitePHPIni returns a key→value map. Comments and section headers
// are skipped; values are stripped of any wrapping quotes.
func parseSitePHPIni(content string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		i := strings.Index(line, "=")
		if i <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:i])
		v := strings.TrimSpace(line[i+1:])
		v = strings.Trim(v, `"'`)
		out[k] = v
	}
	return out
}

// buildSitePHPIniFromForm merges the managed form values with the existing
// raw INI, overwriting just the managed keys. Anything else the user typed
// in via the full editor is preserved.
func buildSitePHPIniFromForm(existing string, form map[string]string) string {
	current := parseSitePHPIni(existing)
	for _, m := range managedPHPKeys {
		v := strings.TrimSpace(form[m.Key])
		if v == "" {
			delete(current, m.Key)
		} else {
			current[m.Key] = v
		}
	}
	keys := make([]string, 0, len(current))
	for k := range current {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("; hostQ — per-site PHP overrides for this domain.\n")
	b.WriteString("; Applied via fastcgi_param PHP_VALUE in the site's nginx vhost.\n")
	for _, k := range keys {
		b.WriteString(k)
		b.WriteString("=")
		b.WriteString(current[k])
		b.WriteString("\n")
	}
	return b.String()
}

func phpIniLines(raw string) []string {
	kept := []string{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		kept = append(kept, line)
	}
	return kept
}

// renderPHPValueBlock returns the contents of `fastcgi_param PHP_VALUE "..."`
// (with the opening indent + leading newline) to splice into the .php
// location. Empty string means that there is nothing to set. own are lines of
// hostQ, which may use variables of Nginx.
func renderPHPValueBlock(rawIni string, own ...string) string {
	kept := phpIniLines(rawIni)
	for _, line := range own {
		// The website's own choice wins.
		if _, chosen := parseSitePHPIni(rawIni)[strings.SplitN(line, "=", 2)[0]]; line != "" && !chosen {
			kept = append(kept, line)
		}
	}
	if len(kept) == 0 {
		return ""
	}
	// Nginx gives up after 60 seconds, however long PHP may take.
	wait := ""
	if n, _ := strconv.Atoi(parseSitePHPIni(rawIni)["max_execution_time"]); n > 60 {
		if n > 3600 {
			n = 3600
		}
		wait = fmt.Sprintf("\n        fastcgi_read_timeout %ds;", n+10)
	}
	return wait + "\n        fastcgi_param PHP_VALUE \"" + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(strings.Join(kept, "\n")) + "\";"
}

var (
	sizeRe      = regexp.MustCompile(`(?i)^(\d{1,6})([kmg]?)$`)
	bodyLimitRe = regexp.MustCompile(`(?mi)^\s*client_max_body_size\s+(\d{1,12}[kmg]?)\s*;`)
)

// sizeMB reads sizes such as 64M or 2G. No limit is -1.
func sizeMB(s string) int {
	m := sizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	switch {
	case n == 0:
		return -1
	case strings.EqualFold(m[2], "g"):
		return n * 1024
	case strings.EqualFold(m[2], "m"):
		return n
	}
	return 0
}

// nginxBodyLimit returns what the operator allows for the whole server, in MB.
func nginxBodyLimit() int {
	files, _ := filepath.Glob("/etc/nginx/conf.d/*.conf")
	max := 0
	for _, p := range append(files, "/etc/nginx/nginx.conf") {
		data, _ := os.ReadFile(p)
		for _, m := range bodyLimitRe.FindAllStringSubmatch(string(data), -1) {
			if n := sizeMB(m[1]); n < 0 {
				return -1
			} else if n > max {
				max = n
			}
		}
	}
	return max
}

// bodyLimit is the largest upload Nginx lets through. Its own default is 1 MB,
// which made the PHP upload settings useless. server is the limit for all sites.
func bodyLimit(rawIni string, server int) string {
	mb := sizeMB(parseSitePHPIni(rawIni)["post_max_size"])
	if mb < 0 || server < 0 {
		return "0"
	}
	for _, n := range []int{128, server} {
		if n > mb {
			mb = n
		}
	}
	return strconv.Itoa(mb) + "m"
}
