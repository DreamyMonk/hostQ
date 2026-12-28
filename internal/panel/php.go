package panel

import (
	"net/http"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

func (a *App) php(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		if r.FormValue("action") != "" {
			a.phpPolicyAction(w, r)
			return
		}
		a.phpAction(w, r)
		return
	}
	policy, installed := a.phpPolicy(), []string{}
	for _, v := range phpVersions {
		if phpInstalled(v) {
			installed = append(installed, v)
		}
	}
	ver := r.URL.Query().Get("v")
	if !phpInstalled(ver) {
		ver = a.newSitePHP()
	}
	hidden := map[string]bool{}
	for _, v := range policy.Hidden {
		hidden[v] = true
	}
	uses, sites := map[string]int{}, []Site{}
	for _, s := range a.listSites() {
		if s.App == "" {
			uses[s.PHPVersion]++
			sites = append(sites, s)
		}
	}
	a.render(w, "php", map[string]any{
		"Title":     "PHP",
		"PHP":       a.listPHP(),
		"Sites":     sites,
		"Installed": installed,
		"Hidden":    hidden,
		"Default":   policy.Default,
		"Auto":      defaultPHPVersion(),
		"Uses":      uses,
		"ExtFor":    ver,
		"Exts":      a.phpExtRows(ver),
	})
}

func (a *App) listPHP() []PHPInfo {
	if v, ok := a.cache.get("php"); ok {
		return v.([]PHPInfo)
	}
	versions := []string{"8.2", "8.3", "8.4", "8.5"}
	out := []PHPInfo{}
	units := []string{}
	for _, version := range versions {
		units = append(units, distro.Here.PHPUnit(version))
	}
	states := unitStates(units)
	for _, version := range versions {
		service := distro.Here.PHPUnit(version)
		status := states[service]
		if status != "active" && (status == "" || !system.FileExists(phpDaemonPath(version))) {
			status = "missing"
		}
		out = append(out, PHPInfo{Version: version, Service: service, Status: status})
	}
	a.cache.set("php", out, 10*time.Second)
	return out
}

func (a *App) phpAction(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.FormValue("domain"))
	version := strings.TrimSpace(r.FormValue("version"))
	if !domainRe.MatchString(domain) || !phpVersionRe.MatchString(version) {
		http.Redirect(w, r, "/php?output="+queryEscape("Invalid domain or PHP version."), http.StatusSeeOther)
		return
	}
	defer a.lockConfig()()
	a.cache.invalidate("sites")
	site, ok := a.findSite(domain)
	if !ok {
		http.Redirect(w, r, "/php?output="+queryEscape("Invalid domain: "+domain+" is not on this server."), http.StatusSeeOther)
		return
	}
	msg, status := domain+" now runs on PHP "+version+".", "success"
	if err := a.switchPHP(domain, version); err != nil {
		msg, status = "PHP was not switched, so "+domain+" stays on "+site.PHPVersion+": "+err.Error(), "failure"
		w.Header().Set(resultHeader, "failed")
	}
	a.audit("php.switch", status, domain+"="+version)
	back := "/php?output="
	if r.FormValue("from") == "site" {
		back = "/site?domain=" + domain + "&tab=php&output="
	}
	http.Redirect(w, r, back+queryEscape(msg), http.StatusSeeOther)
}
