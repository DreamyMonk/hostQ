package main

import (
	"os"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) php(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.phpAction(w, r)
		return
	}
	a.render(w, "php", map[string]any{
		"Title": "PHP Versions",
		"PHP":   a.listPHP(),
		"Sites": a.listSites(),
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
		units = append(units, "php"+version+"-fpm")
	}
	states := unitStates(units)
	for _, version := range versions {
		service := "php" + version + "-fpm"
		status := states[service]
		if status != "active" && (status == "" || !fileExists(filepath.Join(phpFPMDir, "php-fpm"+version))) {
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
	var err error
	if _, statErr := os.Stat("/usr/sbin/php-fpm" + version); statErr != nil {
		err = errors.New("PHP " + version + " is not installed. Install it on the Services page first")
	} else if err = startPHP(version); err == nil {
		err = a.writeNginxSite(site.Domain, site.Root, site.Cache, version)
		a.retunePHP()
	}
	if err != nil {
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
