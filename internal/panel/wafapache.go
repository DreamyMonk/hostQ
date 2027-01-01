package panel

import (
	"bufio"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Rocky Linux and AlmaLinux have no package of ModSecurity for Nginx, but one for
// Apache. There it is for websites that run on Apache, and each Apache reads the rules
// by itself. That version is older: it cannot write JSON, so its log is read here.

const (
	wafApacheOwasp = "/usr/share/mod_modsecurity_crs/rules"
	wafApacheSetup = "/etc/httpd/modsecurity.d/crs-setup.conf"
	wafPageRule    = "9900003" // writes the page into the log, which has no address otherwise
)

func wafInApache() bool { return distro.Here.UsesDNF() }

func wafApacheReady() bool {
	return system.FileExists(onServer(distro.Here.ApacheModules+"/mod_security2.so")) && system.FileExists(onServer(wafApacheOwasp))
}

// wafFits tells whether ModSecurity can check this website.
func (a *App) wafFits(domain string) bool {
	if !wafInApache() {
		return true
	}
	m, ok := a.loadSiteMeta(domain)
	return ok && m.User != "" && a.siteBackend(domain) == "apache"
}

// wafOn tells whether it does so now.
func (a *App) wafOn(domain string) bool {
	return a.loadWebRules(domain).WAF != "" && a.wafFits(domain)
}

// reloadWAFSites is for websites that had it on before it was installed again: their
// Apache runs without it until it reads its settings once more.
func (a *App) reloadWAFSites() error {
	for _, domain := range a.sitesOn(wafID) {
		m, _ := a.loadSiteMeta(domain)
		if out, err := exec.Command("systemctl", "reload", siteApacheUnit(m.User)).CombinedOutput(); err != nil {
			return system.CommandError(out, err)
		}
	}
	return nil
}

// wafApache is for the Apache of one website. Apache also starts with it when
// somebody removed the package by hand. Its error log does not get what was found,
// because that has what visitors typed.
func wafApache(web WebRules, domain string) string {
	engine := wafEngine(web.WAF)
	if engine == "" || !wafApacheReady() {
		return ""
	}
	modules := distro.Here.ApacheModules
	return `<IfFile "` + modules + `/mod_security2.so">
LoadModule unique_id_module ` + modules + `/mod_unique_id.so
LoadModule security2_module ` + modules + `/mod_security2.so
</IfFile>
<IfModule security2_module>
LogLevel security2:emerg
SecRuleEngine ` + engine + `
SecAuditLog ` + filepath.ToSlash(wafLog(domain)) + `
SecTmpDir /tmp
SecDataDir /tmp
SecPcreMatchLimit 100000
SecPcreMatchLimitRecursion 100000
` + wafLimits + wafSkips + wafExceptions(web) + `IncludeOptional ` + wafApacheSetup + `
` + wafMethods + `IncludeOptional ` + wafApacheOwasp + `/*.conf
SecRule TX:BLOCKING_INBOUND_ANOMALY_SCORE "@ge 5" "id:` + wafPageRule + `,phase:5,pass,t:none,nolog,auditlog,msg:'page',logdata:'%{REQUEST_FILENAME}'"
</IfModule>
`
}

var (
	wafPartRe = regexp.MustCompile(`^--[0-9a-f]+-([A-Z])--$`)
	// Quotes that a visitor sent have a backslash in front, so they do not match.
	wafRuleRe = regexp.MustCompile(` \[id "(\d{1,9})"\]`)
	wafDataRe = regexp.MustCompile(` \[data "((?:[^"\\]|\\.)*)"\]`)
)

// readWAFLog reads both kinds of logs: a line of JSON for each request, or parts
// with a heading.
func readWAFLog(r io.Reader) (found []WAFHit) {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 1<<20)
	page, engine, ids := "", "", []string{}
	for lines.Scan() {
		line := lines.Text()
		if strings.HasPrefix(line, "{") {
			if h, ok := readWAFLine(lines.Bytes()); ok {
				found = append(found, h)
			}
			continue
		}
		if part := wafPartRe.FindStringSubmatch(line); part != nil {
			if part[1] == "A" {
				page, engine, ids = "", "", nil
			} else if part[1] == "Z" && page != "" {
				if h, ok := wafHit(page, engine, ids); ok {
					found = append(found, h)
				}
			}
			continue
		}
		if strings.HasPrefix(line, "Engine-Mode: ") {
			engine = strings.Trim(strings.TrimPrefix(line, "Engine-Mode: "), `"`)
		}
		if !strings.HasPrefix(line, "Message: ") {
			continue
		}
		if id := wafRuleRe.FindStringSubmatch(line); id == nil {
			continue
		} else if id[1] != wafPageRule {
			ids = append(ids, id[1])
		} else if data := wafDataRe.FindStringSubmatch(line); data != nil {
			page = data[1]
		}
	}
	return found
}
