package main

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	if a.checksForUpdates() {
		go releases.refresh(releasesKeep) // it only looks, never installs
	}
	sites := a.listSites()
	services := a.listServices()
	a.render(w, "dashboard", map[string]any{
		"Title":    "Home",
		"Sites":    sites,
		"Services": services,
		"Stats":    a.systemStats(),
		"Stack":    stackPeek(a),
		"NoSwap":   swapMissing(),
		"Untuned":  a.tuneNotice(),
		"Direct":   r.TLS != nil && a.loadPanelHostState().Hostname == "",
	})
}

func (a *App) sites(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.FormValue("action") == "refresh-all" {
		a.refreshSites(w, r)
		return
	}
	if r.Method == http.MethodPost {
		domain := strings.ToLower(strings.TrimSpace(r.FormValue("domain")))
		if !domainRe.MatchString(domain) {
			a.render(w, "sites", map[string]any{"Title": "Websites & Domains", "Sites": a.listSites(), "Error": "Invalid domain"})
			return
		}
		defer a.lockConfig()()
		if err := a.checkNewSite(domain); err != nil {
			w.Header().Set(resultHeader, "failed")
			http.Redirect(w, r, "/sites?output="+queryEscape("Failed: "+err.Error()), http.StatusSeeOther)
			return
		}
		root := filepath.Join(a.cfg.WebRoot, domain, "htdocs")
		err := a.makeSiteFolder(root)
		if err == nil {
			if e := asFileOwner(root, func() { err = writeBlankSite(root, domain) }); e != nil {
				err = e
			}
		}
		if err != nil {
			log.Printf("starter page for %s: %v", domain, err)
		}
		if err := a.writeNginxSite(domain, root, false, defaultPHPVersion()); err != nil {
			a.audit("site.create", "failure", domain)
			http.Redirect(w, r, "/sites?output="+queryEscape("Failed: Nginx did not accept the new site: "+err.Error()), http.StatusSeeOther)
			return
		}
		a.audit("site.create", "success", domain)
		http.Redirect(w, r, "/sites?output="+queryEscape(domain+" is ready."), http.StatusSeeOther)
		return
	}
	sites := a.listSites()
	a.render(w, "sites", map[string]any{"Title": "Websites & Domains", "Sites": sites, "OldConfigs": oldConfigs(sites)})
}

// refreshSites rewrites every website's Nginx configuration with the current
// version of hostQ. Suspended websites stay suspended.
func (a *App) refreshSites(w http.ResponseWriter, r *http.Request) {
	var results []RebuildResult
	a.withConfigLock(func() {
		// Only websites that exist now: settings of one that was removed by hand
		// may still be around.
		a.cache.invalidate("sites")
		metas := []SiteMeta{}
		for _, s := range a.listSites() {
			if m, ok := a.siteMetaOf(s.Domain); ok {
				metas = append(metas, m)
			}
		}
		results = a.rebuildSites(metas, false)
	})
	a.cache.invalidate("sites")
	failed := []string{}
	for _, res := range results {
		if !res.OK {
			failed = append(failed, res.Domain+": "+res.Err)
		}
	}
	msg, status := "Every website now uses the current settings.", "success"
	if len(failed) > 0 {
		msg, status = "Failed for "+strings.Join(failed, "; ")+". Those websites keep their old settings and still work.", "failure"
		w.Header().Set(resultHeader, "failed")
	}
	a.audit("site.refresh-all", status, fmt.Sprintf("%d websites", len(results)))
	http.Redirect(w, r, "/sites?output="+queryEscape(msg), http.StatusSeeOther)
}

// docrootRe accepts a relative path under the site's parent like "htdocs",
// "public", "public_html", "www", "src/public", etc. Use it through
// cleanDocroot, which also refuses "." and "..".
var docrootRe = regexp.MustCompile(`^[a-zA-Z0-9._][a-zA-Z0-9._-]*(/[a-zA-Z0-9._-]+)*$`)

// siteAdd renders the mode-picker page (Blank vs Install WordPress) and
// handles the create + optional WP install in one shot.
func (a *App) siteAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		a.render(w, "siteadd", map[string]any{"Title": "Add website"})
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.FormValue("domain")))
	domain = strings.TrimPrefix(domain, "www.")
	if !domainRe.MatchString(domain) {
		a.render(w, "siteadd", map[string]any{"Title": "Add website", "Error": "Invalid domain", "Domain": r.FormValue("domain")})
		return
	}
	docroot, ok := cleanDocroot(r.FormValue("docroot"))
	if !ok {
		a.render(w, "siteadd", map[string]any{"Title": "Add website", "Error": "Invalid document root", "Domain": domain})
		return
	}
	mode := r.FormValue("mode")
	if mode != "wordpress" && mode != "laravel" {
		mode = "blank"
	} else {
		installMu.Lock()
		defer installMu.Unlock()
	}
	unlock := a.lockConfig()
	locked := true
	release := func() {
		if locked {
			locked = false
			unlock()
		}
	}
	defer release()
	if err := a.checkNewSite(domain); err != nil {
		a.render(w, "siteadd", map[string]any{"Title": "Add website", "Error": err.Error(), "Domain": domain})
		return
	}
	root := filepath.Join(a.cfg.WebRoot, domain, docroot)
	_ = os.MkdirAll(root, 0755)

	if mode == "laravel" {
		// Laravel one-shot: composer scaffold + DB + .env + key. The web
		// docroot becomes <root>/public, wired inside installLaravel.
		release()
		out, err := a.installLaravel(LaravelInstallParams{
			Domain:     domain,
			ProjectDir: root,
			PHPVersion: defaultPHPVersion(),
		})
		if err != nil {
			a.render(w, "siteadd", map[string]any{"Title": "Add website", "Error": "Laravel install failed", "Domain": domain, "Output": out})
			return
		}
		a.audit("site.create", "success", domain)
		http.Redirect(w, r, "/site?domain="+domain+"&output="+queryEscape("Site created and Laravel installed."), http.StatusSeeOther)
		return
	}

	if mode == "blank" {
		if err := writeBlankSite(root, domain); err != nil {
			log.Printf("starter page for %s: %v", domain, err)
		}
		msg := domain + " is ready. Point its DNS to this server, then install SSL."
		if err := a.writeNginxSite(domain, root, false, defaultPHPVersion()); err != nil {
			a.audit("site.create", "failure", domain)
			a.render(w, "siteadd", map[string]any{"Title": "Add website", "Error": "Nginx did not accept the new site: " + err.Error(), "Domain": domain})
			return
		}
		a.audit("site.create", "success", domain)
		http.Redirect(w, r, "/site?domain="+domain+"&output="+queryEscape(msg), http.StatusSeeOther)
		return
	}

	// WordPress one-shot: create the site shell, then run wp-cli through the
	// shared installer (DB + core + config) and surface its log on the WP
	// page if anything fails.
	if err := a.writeNginxSite(domain, root, false, defaultPHPVersion()); err != nil {
		a.audit("site.create", "failure", domain)
		a.render(w, "siteadd", map[string]any{"Title": "Add website", "Error": "Nginx did not accept the new site: " + err.Error(), "Domain": domain})
		return
	}
	a.audit("site.create", "success", domain)
	wpTitle := strings.TrimSpace(r.FormValue("wp_title"))
	if wpTitle == "" {
		wpTitle = domain
	}
	release()
	out, err := a.installWordPress(WPInstallParams{
		Domain:     domain,
		Root:       root,
		Title:      wpTitle,
		AdminUser:  safeName(r.FormValue("wp_user")),
		AdminPass:  strings.TrimSpace(r.FormValue("wp_pass")),
		AdminEmail: strings.TrimSpace(r.FormValue("wp_email")),
	})
	if err != nil {
		http.Redirect(w, r, "/wordpress?output="+queryEscape(out), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/site?domain="+domain+"&output="+queryEscape("Site created and WordPress installed."), http.StatusSeeOther)
}

func (a *App) siteManager(w http.ResponseWriter, r *http.Request) {
	domain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("domain")))
	site, ok := a.findSite(domain)
	if !ok {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	tab := strings.TrimSpace(r.URL.Query().Get("tab"))
	if tab == "" {
		tab = "overview"
	}
	if tab == "tools" {
		tab = "database"
	}
	if tab == "backups" {
		target := "/backups?site=" + queryEscape(site.Domain)
		if out := r.URL.Query().Get("output"); out != "" {
			target += "&output=" + queryEscape(out)
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	data := map[string]any{
		"Title":    site.Domain,
		"Site":     site,
		"Tab":      tab,
		"Output":   r.URL.Query().Get("output"),
	}
	addSecretNote(r, data)
	if tab == "overview" {
		if root, ok := a.siteWP(site); ok {
			data["WPOnSite"] = WordPressInfo{Domain: site.Domain, Path: root, Version: a.wpVersion(root)}
		}
		// Same idea for Laravel apps rooted under this site.
		var siteLaravel *LaravelInfo
		for _, l := range a.listLaravel() {
			if l.Domain == site.Domain {
				lv := l
				siteLaravel = &lv
				break
			}
		}
		data["LaravelOnSite"] = siteLaravel
		health := a.siteHealth(site)
		data["Health"], data["Summary"] = health, summarize(site, health, a.siteAnswer(site))
	}
	switch tab {
	case "database":
		dbs := a.listDatabasesForSite(site.Domain)
		data["Databases"] = dbs
		data["DBPrefix"] = dbPrefixForSite(site.Domain)
		// Build the "attach existing" dropdown: every DB on the server that
		// isn't already linked to this site.
		shown := map[string]bool{}
		for _, db := range dbs {
			shown[db.Name] = true
		}
		available := []DatabaseInfo{}
		for _, db := range a.listDatabases() {
			if !shown[db.Name] {
				available = append(available, db)
			}
		}
		data["AttachableDBs"] = available
		data["AttachedDBs"] = a.siteAttachedDBs(site.Domain)
	case "wordpress":
		installs := a.listWordPress()
		filtered := []WordPressInfo{}
		for _, w := range installs {
			if w.Domain == site.Domain {
				filtered = append(filtered, w)
			}
		}
		data["Installs"] = filtered
		if len(filtered) > 0 {
			data["WPManage"] = &filtered[0]
			data["WPUsers"] = a.listWPUsers(filtered[0].Path)
			if report, err := a.loadMalfixReport(site.Domain); err == nil {
				data["Malfix"] = report
			}
		}
	case "ssl":
		data["Certificates"] = a.listCertificates()
		data["SSLResult"] = sslResultFor(site.Domain)
		data["NeedEmail"] = !letsEncryptAccount()
	case "php":
		data["PHP"] = a.listPHP()
		data["PHPExtensions"] = phpExtensions(site.PHPVersion)
		raw := a.loadSitePHPIni(site.Domain)
		data["PHPIniRaw"] = raw
		data["PHPIniValues"] = parseSitePHPIni(raw)
		data["PHPManagedKeys"] = managedPHPKeys
	case "security":
		if report, err := a.loadScanReport(site.Domain); err == nil {
			data["Scan"] = report
		}
	case "nginx":
		data["NginxExtra"] = a.loadExtraNginx(site.Domain)
		if m, ok := a.loadSiteMeta(site.Domain); ok {
			data["OwnUser"] = m.User
		}
		if vhost, err := os.ReadFile(filepath.Join(a.cfg.NginxSitesDir, site.Domain)); err == nil {
			data["NginxVhost"] = string(vhost)
		}
	case "doctor":
		a.doctorPage(site, data)
	case "cron":
		own := []CronJob{}
		for _, job := range a.listCronJobs() {
			if cronJobOf(job, site.Domain) {
				own = append(own, job)
			}
		}
		data["Jobs"] = own
	case "analytics":
		data["Analytics"] = a.siteAnalytics(site.Domain, 7)
	case "cache":
		data["RedisStats"] = a.redisStats()
		data["FastCGICacheDir"] = "/var/cache/nginx/hostq-fastcgi"
	case "domains":
		data["Aliases"] = a.loadAliases(site.Domain)
	}
	a.render(w, "site", data)
}

func (a *App) siteAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	domain := strings.TrimSpace(r.FormValue("domain"))
	action := r.FormValue("action")
	switch action {
	case "backup", "wp-login", "purge-cache": // slow, and none of them changes the configuration
	default:
		defer a.lockConfig()()
		a.cache.invalidate("sites", "answer:"+domain)
	}
	site, ok := a.findSite(domain)
	if !ok {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	// suspend records whether the site is meant to be offline, so that no
	// later change or repair puts it back online.
	suspend := func(off bool) error {
		m, _ := a.siteMetaOf(domain)
		m.Suspended = off
		return a.saveSiteMeta(m)
	}
	// done sends the user back to where they clicked, with the outcome.
	done := func(tab, ok string, err error) {
		a.cache.invalidate("sites")
		status := "success"
		if err != nil {
			status = "failure"
			ok = "Failed: " + err.Error()
			w.Header().Set(resultHeader, "failed")
		}
		a.audit("site."+action, status, domain)
		http.Redirect(w, r, "/site?domain="+domain+"&tab="+tab+"&output="+queryEscape(ok), http.StatusSeeOther)
	}
	switch action {
	case "separate", "join":
		on := action == "separate"
		msg := domain + " now runs as its own user. Other websites cannot read its files."
		if !on {
			msg = domain + " runs as www-data again, like the other websites."
		}
		err := a.separateSite(site, on)
		a.retunePHP()
		done("nginx", msg, err)
	case "enable":
		link := a.enabledLinkPath(domain)
		_ = os.Remove(link)
		err := os.Symlink(filepath.Join(a.cfg.NginxSitesDir, domain), link)
		if err == nil {
			if err = testAndReloadNginx(); err != nil {
				_ = os.Remove(link) // a broken site must not stop the others
			} else {
				err = suspend(false)
			}
		}
		done("overview", domain+" is online.", err)
		return
	case "disable":
		err := suspend(true)
		if err == nil {
			err = os.Remove(a.enabledLinkPath(domain))
		}
		if err == nil || os.IsNotExist(err) {
			err = testAndReloadNginx()
		}
		done("overview", domain+" is suspended. Its files are kept.", err)
		return
	case "cache-on":
		done("cache", "Page cache is on.", a.writeNginxSite(site.Domain, site.Root, true, site.PHPVersion))
		return
	case "cache-off":
		done("cache", "Page cache is off.", a.writeNginxSite(site.Domain, site.Root, false, site.PHPVersion))
		return
	case "refresh-vhost":
		done("logs", "Nginx config refreshed. New errors will show up here.", a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion))
		return
	case "backend-apache":
		if !apacheInstalled() {
			http.Redirect(w, r, "/site?domain="+domain+"&tab=nginx&output="+queryEscape("Install Apache on the Services page first."), http.StatusSeeOther)
			return
		}
		if err := a.ensureApacheHybrid(); err != nil {
			http.Redirect(w, r, "/site?domain="+domain+"&tab=nginx&output="+queryEscape("Apache setup failed: "+err.Error()), http.StatusSeeOther)
			return
		}
		// Both halves must succeed before the site counts as switched;
		// otherwise put it back on Nginx and say what went wrong. FastCGI cache
		// is an Nginx-FastCGI concept, so it is forced off for Apache.
		m, _ := a.siteMetaOf(site.Domain)
		err := a.writeApacheSite(m)
		if err == nil {
			if err = a.setSiteBackend(domain, "apache"); err == nil {
				err = a.writeNginxSite(site.Domain, site.Root, false, site.PHPVersion)
			}
		}
		if err != nil {
			_ = a.setSiteBackend(domain, "nginx")
			a.removeApacheSite(domain)
			_ = a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion)
			a.audit("site.backend-apache", "failure", domain)
			http.Redirect(w, r, "/site?domain="+domain+"&tab=nginx&output="+queryEscape("Could not switch to Apache, so the site stays on Nginx: "+err.Error()), http.StatusSeeOther)
			return
		}
		a.cache.invalidate("sites")
		a.audit("site.backend-apache", "success", domain)
		http.Redirect(w, r, "/site?domain="+domain+"&tab=nginx&output="+queryEscape("Switched "+domain+" to the Apache backend — .htaccess is now active."), http.StatusSeeOther)
		return
	case "backend-nginx":
		// Nginx takes over first. Without its Apache vhost, a site that Nginx still
		// sends to Apache would show another website.
		err := a.setSiteBackend(domain, "nginx")
		if err == nil {
			if err = a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion); err != nil {
				_ = a.setSiteBackend(domain, "apache")
				err = fmt.Errorf("the site stays on Apache: %w", err)
			} else {
				a.removeApacheSite(domain)
			}
		}
		done("nginx", "Switched "+domain+" back to the Nginx backend.", err)
		return
	case "permissions":
		err := a.fixModes(filepath.Join(a.cfg.WebRoot, domain), "755", "644")
		done("doctor", "Permissions fixed: folders 755, files 644, owned by the website.", err)
		return
	case "php-save-managed":
		_ = r.ParseForm()
		form := map[string]string{}
		for _, m := range managedPHPKeys {
			form[m.Key] = r.FormValue("php_" + m.Key)
		}
		content := buildSitePHPIniFromForm(a.loadSitePHPIni(domain), form)
		done("php", "PHP settings saved.", a.setSitePHPIni(site, content))
		return
	case "php-save-full":
		content := r.FormValue("ini")
		done("php", "PHP settings saved.", a.setSitePHPIni(site, content))
		return
	case "alias-add":
		alias := strings.ToLower(strings.TrimSpace(r.FormValue("alias")))
		err := a.addAlias(domain, alias)
		if err == nil {
			if err = a.writeNginxSite(domain, site.Root, site.Cache, site.PHPVersion); err != nil {
				_ = a.removeAlias(domain, alias) // or every later change would fail too
			}
		}
		done("domains", alias+" added.", err)
		return
	case "alias-remove":
		alias := strings.ToLower(strings.TrimSpace(r.FormValue("alias")))
		err := a.removeAlias(domain, alias)
		if err == nil {
			err = a.writeNginxSite(domain, site.Root, site.Cache, site.PHPVersion)
		}
		done("domains", alias+" removed.", err)
		return
	case "wp-login":
		a.siteWPLogin(w, r, site)
		return
	case "purge-cache":
		tab := "overview"
		if r.FormValue("back") == "cache" {
			tab = "cache"
		}
		msg, err := a.purgeSiteCache(site)
		done(tab, msg, err)
		return
	case "backup":
		path, err := a.createSiteBackup(site)
		done("backups", "Backup created: "+filepath.Base(path), err)
		return
	case "delete":
		msg, err := a.deleteSite(site)
		status := "success"
		if err != nil {
			msg, status = domain+" was removed from hostQ, but the cleanup failed: "+err.Error(), "failure"
			w.Header().Set(resultHeader, "failed")
		}
		a.audit("site.delete", status, domain)
		http.Redirect(w, r, "/sites?output="+queryEscape(msg), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/site?domain="+domain, http.StatusSeeOther)
}

// testAndReloadNginx reloads Nginx only if the whole config is valid.
func testAndReloadNginx() error {
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		return commandError(out, err)
	}
	if out, err := exec.Command("systemctl", "reload", "nginx").CombinedOutput(); err != nil {
		return commandError(out, err)
	}
	return nil
}

// commandError prefers what a command printed over its bare exit status.
func commandError(out []byte, err error) error {
	if s := strings.TrimSpace(tail(string(out), 400)); s != "" {
		return errors.New(s)
	}
	return err
}

// extraNginxPath is where per-site custom Nginx directives are persisted.
// The file is included from inside every hostQ-managed server block so
// rewrite rules survive any panel action that re-renders the vhost (cache
// toggle, PHP switch, SSL install, WordPress install).
func (a *App) extraNginxPath(domain string) string {
	if !domainRe.MatchString(domain) {
		return ""
	}
	return filepath.Join(a.cfg.DataDir, "sites", domain+".extra.conf")
}

func (a *App) loadExtraNginx(domain string) string {
	if p := a.extraNginxPath(domain); p != "" {
		data, _ := os.ReadFile(p)
		return string(data)
	}
	return ""
}

func (a *App) saveExtraNginx(domain, content string) error {
	p := a.extraNginxPath(domain)
	if p == "" {
		return fmt.Errorf("invalid domain")
	}
	cleaned := sanitizeExtraNginx(content)
	if cleaned == "" {
		_ = os.Remove(p)
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	return writeFileAtomic(p, []byte(cleaned), 0644)
}

// sanitizeExtraNginx makes a user-pasted snippet safe to include inside a
// hostQ-managed server block. It (1) peels off an outer `server { ... }`
// wrapper if the user pasted a full vhost, and (2) drops top-level
// directives that would duplicate what writeNginxSite already emits
// (listen, server_name, root, index, ssl_*).
func sanitizeExtraNginx(content string) string {
	s := strings.TrimSpace(content)
	if s == "" {
		return ""
	}
	s = unwrapOuterServer(s)
	s = stripTopLevelDirectives(s, map[string]bool{
		"listen":              true,
		"server_name":         true,
		"root":                true,
		"index":               true,
		"ssl_certificate":     true,
		"ssl_certificate_key": true,
		"ssl_dhparam":         true,
		"ssl_protocols":       true,
		"ssl_ciphers":         true,
		"ssl_session_cache":   true,
		"ssl_session_timeout": true,
	})
	return strings.TrimSpace(s)
}

// hasUserLocationSlash returns true if the (already-sanitised) extra config
// declares its own `location / { ... }` so writeNginxSite can skip the
// panel default.
var locationSlashRe = regexp.MustCompile(`(?m)^\s*location\s+/\s*\{`)

func hasUserLocationSlash(extra string) bool {
	if strings.TrimSpace(extra) == "" {
		return false
	}
	return locationSlashRe.MatchString(extra)
}

// unwrapOuterServer returns the body of a single top-level `server { ... }`
// block when the input starts with one; otherwise returns the input as-is.
func unwrapOuterServer(s string) string {
	trim := strings.TrimSpace(s)
	if !strings.HasPrefix(trim, "server") {
		return s
	}
	// find the opening brace
	rest := strings.TrimSpace(strings.TrimPrefix(trim, "server"))
	if !strings.HasPrefix(rest, "{") {
		return s
	}
	open := strings.Index(s, "{")
	if open < 0 {
		return s
	}
	depth, end := 0, -1
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 || end <= open+1 {
		return s
	}
	return strings.TrimSpace(s[open+1 : end])
}

// stripTopLevelDirectives removes lines that start (at brace depth 0) with one
// of the named directives. Lines inside nested blocks (location { ... }, if {},
// etc.) are kept untouched so user rewrite logic survives.
func stripTopLevelDirectives(s string, names map[string]bool) string {
	var b strings.Builder
	depthBefore := 0
	for _, line := range strings.Split(s, "\n") {
		drop := false
		trimmed := strings.TrimSpace(line)
		if depthBefore == 0 && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			// Extract the directive name (first token, may include trailing ; or {).
			tok := trimmed
			for _, sep := range []string{" ", "\t", ";", "{"} {
				if i := strings.Index(tok, sep); i >= 0 {
					tok = tok[:i]
				}
			}
			if names[tok] {
				drop = true
			}
		}
		if !drop {
			b.WriteString(line)
			b.WriteByte('\n')
		}
		for _, c := range line {
			if c == '{' {
				depthBefore++
			} else if c == '}' {
				depthBefore--
			}
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// siteNginx renders the per-site custom Nginx editor and handles its actions.
// "save" persists the custom block and re-renders the vhost; if nginx -t
// refuses it, the file is rolled back so the running config keeps working.
// "flush" purges the shared FastCGI cache directory and reloads Nginx.
func (a *App) siteNginx(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.FormValue("domain")))
	defer a.lockConfig()()
	a.cache.invalidate("sites")
	site, ok := a.findSite(domain)
	if !ok {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	action := r.FormValue("action")
	output, tab := "", "nginx"
	switch action {
	case "save":
		content := r.FormValue("nginx")
		prev := a.loadExtraNginx(domain)
		if err := a.saveExtraNginx(domain, content); err != nil {
			output = "save failed: " + err.Error()
			break
		}
		// writeNginxSite now validates the generated vhost with `nginx -t` and
		// only reloads on success. If the custom snippet is bad it returns the
		// error, so restore the previous snippet and regenerate to return both
		// the include file and the live vhost to the last good state.
		if err := a.writeNginxSite(domain, site.Root, site.Cache, site.PHPVersion); err != nil {
			_ = a.saveExtraNginx(domain, prev)
			_ = a.writeNginxSite(domain, site.Root, site.Cache, site.PHPVersion)
			output = "nginx -t failed; rolled back. " + err.Error()
			a.audit("nginx.save", "failure", domain)
		} else {
			output = "Custom Nginx config saved and reloaded."
			a.audit("nginx.save", "success", domain)
		}
	case "flush":
		tab = "cache"
		_ = os.RemoveAll("/var/cache/nginx/hostq-fastcgi")
		_ = os.MkdirAll("/var/cache/nginx/hostq-fastcgi", 0755)
		_ = exec.Command("chown", "-R", "www-data:www-data", "/var/cache/nginx/hostq-fastcgi").Run()
		_ = exec.Command("systemctl", "reload", "nginx").Run()
		output = "The stored pages of all websites were cleared."
		a.audit("nginx.flush", "success", domain)
	default:
		output = "Unknown nginx action: " + action
	}
	http.Redirect(w, r, "/site?domain="+domain+"&tab="+tab+"&output="+queryEscape(output), http.StatusSeeOther)
}

func (a *App) findSite(domain string) (Site, bool) {
	for _, site := range a.listSites() {
		if site.Domain == domain {
			return site, true
		}
	}
	return Site{}, false
}

func (a *App) listSites() []Site {
	if v, ok := a.cache.get("sites"); ok {
		return v.([]Site)
	}
	sites := []Site{}
	entries, err := os.ReadDir(a.cfg.NginxSitesDir)
	if err != nil {
		return sites
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		// Skip hostQ sidecars (.prev rollback copies, temp files, hidden) so a
		// rollback snapshot never shows up as a phantom duplicate site.
		if isSidecarName(entry.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.cfg.NginxSitesDir, entry.Name()))
		if err != nil {
			continue
		}
		text := string(data)
		if !strings.Contains(text, "hostQ managed") {
			continue
		}
		domain := firstMatch(text, `hostQ managed - ([^\n]+)`)
		root := firstMatch(text, `root\s+([^;]+);`)
		phpVersion := firstMatch(text, `php(\d\.\d)-fpm`)
		if phpVersion == "" {
			// Apache-backed vhosts proxy to Apache instead of php-fpm, so the
			// socket line is absent — fall back to the header comment.
			phpVersion = firstMatch(text, `hostQ php: (\d\.\d)`)
		}
		backend := firstMatch(text, `hostQ backend: (\w+)`)
		if domain == "" {
			domain = entry.Name()
		}
		if phpVersion == "" {
			phpVersion = defaultPHPVersion()
		}
		if backend == "" {
			backend = "nginx"
		}
		_, enabledErr := os.Stat(a.enabledLinkPath(entry.Name()))
		hue, letter := siteIdentity(domain)
		sites = append(sites, Site{
			Domain: domain, Root: root, Enabled: enabledErr == nil, PHPVersion: phpVersion,
			Backend: backend, OldConfig: !strings.Contains(text, "# hostQ config: "+siteConfigVersion+"\n"),
			SSL:     strings.Contains(text, "ssl_certificate") && (a.certExists(domain) || ownCertificate(text) != nil),
			Cache:   strings.Contains(text, "hostQ fastcgi cache: on"),
			HeroHue: hue, HeroLetter: letter,
		})
		if size := int64(metrics.size(domain)); size > 0 {
			last := &sites[len(sites)-1]
			last.SizeBytes, last.SizeHuman = size, humanSize(size)
		}
	}
	sort.Slice(sites, func(i, j int) bool { return sites[i].Domain < sites[j].Domain })
	a.cache.set("sites", sites, 3*time.Second)
	return sites
}

// siteIdentity derives a stable colour hue and avatar letter from a domain so
// every surface (site cards, the manager hero) shows the same visual identity
// without needing screenshots or stored assets.
func siteIdentity(domain string) (hue int, letter string) {
	h := 0
	for _, b := range []byte(domain) {
		h = (h*31 + int(b)) & 0xffff
	}
	letter = domain
	if letter != "" {
		letter = strings.ToUpper(letter[:1])
	}
	return h % 360, letter
}

func firstMatch(text, expr string) string {
	match := regexp.MustCompile(expr).FindStringSubmatch(text)
	if len(match) > 1 {
		return strings.TrimSpace(match[1])
	}
	return ""
}

// siteConfigVersion goes up when a release changes what every website's
// configuration has to contain. The Websites page then offers to refresh them.
const siteConfigVersion = "4"

// writeNginxSite changes a website's settings. The caller holds lockConfig.
func (a *App) writeNginxSite(domain, root string, cache bool, phpVersion string) error {
	if !phpVersionRe.MatchString(phpVersion) {
		phpVersion = defaultPHPVersion()
	}
	m, _ := a.loadSiteMeta(domain)
	m.Domain, m.Root, m.Cache, m.PHPVersion = domain, root, cache, phpVersion
	return a.applySite(m, a.hasCert(domain), false)
}

// applySite publishes a website's configuration through the safe path (atomic
// write, `nginx -t`, automatic rollback, reload only on success; see
// nginxsafe.go) and records the settings once Nginx has accepted them.
func (a *App) applySite(m SiteMeta, ssl, relink bool) error {
	started := unitWasOff(m.PHPVersion)
	if err := startPHP(m.PHPVersion); err != nil {
		log.Printf("%s: %v", m.Domain, err)
	}
	if m.User != "" {
		if err := a.ensurePool(m); err != nil {
			return err
		}
	}
	if a.siteBackend(m.Domain) == "apache" && apacheInstalled() {
		// Keep the Apache vhost in sync on every render (alias/PHP/root change).
		if err := a.writeApacheSite(m); err != nil {
			log.Printf("%s: apache vhost: %v", m.Domain, err)
		}
	}
	err := a.applyNginxConf(m.Domain, []byte(a.renderSite(m, ssl, a.sslOverIPv6(m.Domain))), relink)
	a.cache.invalidate("sites")
	if err != nil {
		log.Printf("%s: %v", m.Domain, err)
		return err
	}
	m.Updated = time.Now().Format(time.RFC3339)
	if err := a.saveSiteMeta(m); err != nil {
		return fmt.Errorf("the website works, but its settings were not recorded: %w", err)
	}
	if m.User != "" {
		a.dropPools(m.Domain, m.PHPVersion)
	}
	if started {
		a.retunePHP()
	}
	return nil
}

var ownBodyLimitRe = regexp.MustCompile(`(?m)^\s*client_max_body_size\s`)
var ownDotRuleRe = regexp.MustCompile(`(?m)^\s*location\s+~\*?\s+"?\S*/\\\.`)

// listenOn returns the listen lines for a port. Without the IPv6 one, visitors
// and Let's Encrypt coming over IPv6 end up at the default site.
func listenOn(port string, v6 bool) string {
	s := "    listen " + port + ";\n"
	if v6 {
		s += "    listen [::]:" + port + ";\n"
	}
	return s
}

func hasIPv6() bool {
	data, err := os.ReadFile("/proc/net/if_inet6")
	return err == nil && len(data) > 0
}

var listens443 = regexp.MustCompile(`(?m)^\s*listen\s+(?:[^\s;]*:)?443\b`)

// sslOverIPv6 reports whether a website may answer HTTPS on IPv6. The first one
// that does gets the IPv6 visitors of every website that does not, with the
// wrong certificate. So it is all of them or none. Configurations in rewriting
// are about to be written and do not count.
func (a *App) sslOverIPv6(rewriting ...string) bool {
	if !hasIPv6() {
		return false
	}
	dir := filepath.Dir(a.enabledLinkPath("x"))
	entries, _ := os.ReadDir(dir)
next:
	for _, e := range entries {
		for _, name := range rewriting {
			if e.Name() == name {
				continue next
			}
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err == nil && listens443.Match(data) && !bytes.Contains(data, []byte("[::]:443")) {
			return false
		}
	}
	return true
}

// harmlessCookies do not change what a page shows: visitor statistics, adverts,
// cookie notices, and the protection of Cloudflare and Stripe.
const harmlessCookies = `_ga|_gid|_gat|_gcl_|_gac_|__utm|_fbp|_fbc|_clck|_clsk|_pk_|_hj|_uet|_ttp|_tt_|_pin_unauth|_scid|_ym_|__hs|hubspotutk|tk_ai|sbjs_|__cf|cf_clearance|_cfuvid|__stripe_|cookieyes|cookielawinfo|viewed_cookie_policy|cookie_notice_accepted|cmplz_|moove_gdpr|borlabs-cookie|OptanonConsent|OptanonAlertBoxClosed|CookieConsent|euconsent|wordpress_test_cookie`

// cacheRules decide who gets a stored page. A visitor with any other cookie may
// be logged in or have a full basket: that page is made for them alone, so it
// is neither stored nor answered from the store. This way it is also safe for
// websites whose cookies nobody here has heard of.
const cacheRules = `    set $hostq_skip "";
    if ($http_cookie !~ "^(?:(?:` + harmlessCookies + `)[^=;]*=[^;]*(?:; *|$))*$") { set $hostq_skip 1; }
    if ($http_authorization) { set $hostq_skip 1; }
    if ($request_uri ~* "^[^?]*/(?:wp-admin|wp-login\.php|wp-cron\.php|wp-json|xmlrpc\.php|cart|basket|checkout|my-account|account|login|logout|register|admin|order|orders)(?:[/?]|$)") { set $hostq_skip 1; }
    if ($args ~* "(?:^|&)(?:add-to-cart|remove_item|wc-ajax|wc-api|preview|_wpnonce|customize_changeset_uuid|token)=") { set $hostq_skip 1; }
`

// staticRules let browsers keep files that seldom change. They come after the
// website's own rules, which therefore win. A file whose address has a version,
// as WordPress and Laravel give them, is kept longest.
const staticRules = `    set $hostq_age 1d;
    if ($args) { set $hostq_age 30d; }
    location ~* \.(?:css|js|mjs)$ { expires $hostq_age; try_files $uri /index.php?$query_string; }
    location ~* \.(?:jpe?g|png|gif|webp|avif|svg|ico|woff2?|ttf|otf|eot|mp4|webm|mp3)$ { expires 7d; try_files $uri /index.php?$query_string; }
`

// ownStaticRe finds rules that staticRules could get in the way of: a folder that
// is served in another way, times of the operator's own, or a file of rules.
var ownStaticRe = regexp.MustCompile(`(?m)^[^#\n]*\b(?:location\s+["'/]|expires\s|include\s)`)

// renderSite builds the Nginx configuration of a website.
func (a *App) renderSite(m SiteMeta, hasSSL, ssl6 bool) string {
	domain, root, cache, phpVersion := m.Domain, m.Root, m.Cache, m.PHPVersion
	// Web backend: "apache" means Nginx front-proxies dynamic requests to the
	// site's loopback Apache vhost (which handles PHP + .htaccess); "nginx"
	// (default) means Nginx talks to php-fpm directly. Read from disk so no
	// caller has to thread the choice through.
	backend := a.siteBackend(domain)
	cacheBlock := ""
	if cache {
		cacheBlock = `
        fastcgi_cache HOSTQ_FASTCGI;
        fastcgi_cache_valid 200 301 302 10m;
        fastcgi_cache_bypass $hostq_skip;
        fastcgi_no_cache $hostq_skip;
        fastcgi_cache_lock on;
        fastcgi_cache_use_stale error timeout updating http_500 http_503;
        fastcgi_cache_background_update on;
        add_header X-hostQ-Cache $upstream_cache_status always;`
	}
	extraInclude := ""
	if extraPath := a.extraNginxPath(domain); extraPath != "" {
		if data, err := os.ReadFile(extraPath); err == nil && len(strings.TrimSpace(string(data))) > 0 {
			extraInclude = fmt.Sprintf("    # hostQ custom rules for %s\n    include %s;\n", domain, extraPath)
		}
	}
	extra := a.loadExtraNginx(domain)
	// If the user supplies their own `location /` block in extra.conf, suppress
	// the panel default so nginx doesn't reject "duplicate location" and so
	// the user can choose, e.g., $uri.php fallback over /index.php front
	// controller. Anything more nuanced (regex location overrides, etc.) the
	// user can paste freely.
	defaultLocationSlash := "    location / { try_files $uri $uri/ /index.php?$query_string; }\n"
	if hasUserLocationSlash(extra) {
		defaultLocationSlash = "    # location / is overridden by the site's custom Nginx config.\n"
	}
	limits, dotRule := "", ""
	if backend == "apache" || !ownBodyLimitRe.MatchString(extra) {
		limits = "    client_max_body_size " + bodyLimit(a.loadSitePHPIni(domain), nginxBodyLimit()) + ";\n"
	}
	// Hidden files hold passwords (.env) and source code (.git).
	if backend == "apache" || !ownDotRuleRe.MatchString(extra) {
		dotRule = "    location ~ /\\.(?!well-known(?:/|$)) { deny all; }\n"
	}
	accessLog := limits + fmt.Sprintf("    access_log /var/log/nginx/%s.access.log combined;\n    error_log /var/log/nginx/%s.error.log;\n", domain, domain)
	accessLog += dotRule
	// Per-site PHP_VALUE overrides — populated from /etc/hostq/sites/<domain>.php.ini
	// when the operator edits the PHP overrides on the PHP tab. Empty → no extra
	// fastcgi_param line is emitted, keeping the vhost output identical to before.
	phpValueBlock := renderPHPValueBlock(a.loadSitePHPIni(domain))
	if cache && backend != "apache" {
		accessLog += cacheRules
	}
	static := ""
	if !ownStaticRe.MatchString(extra) {
		static = staticRules
	}
	siteBody := fmt.Sprintf(`%s    root %s;
    index index.php index.html;
%s    location ~ \.php$ {
        include snippets/fastcgi-php.conf;
        fastcgi_pass unix:%s;
        fastcgi_param SCRIPT_FILENAME $realpath_root$fastcgi_script_name;
        include fastcgi_params;%s%s
    }
%s%s`, accessLog, root, defaultLocationSlash, phpSocket(phpVersion, m.User), cacheBlock, phpValueBlock, extraInclude, static)

	// Apache backend: hand the whole site to the loopback Apache vhost so its
	// .htaccess rules apply. Nginx proxies everything, keeping TLS and the
	// panel front-door intact. Per-site PHP overrides, the FastCGI cache and
	// the custom Nginx include are all Nginx-FastCGI concepts — and the
	// include could collide with this single `location /` — so we deliberately
	// omit them here. Rewrite rules live in .htaccess in this mode.
	if backend == "apache" {
		siteBody = fmt.Sprintf(`%s    root %s;
    location / {
        proxy_pass http://%s;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
`, accessLog, root, apacheBackendAddr)
	}

	cacheLabel := "off"
	if cache {
		cacheLabel = "on"
	}

	// Preserve SSL across rewrites: if a Let's Encrypt cert exists for the
	// domain, emit a 443 server block ourselves and 301 the 80 block. Prior
	// versions only wrote port 80, so any panel action that called this
	// helper (cache toggle, PHP switch, WordPress install) silently wiped
	// the SSL config certbot had injected.
	// Aliases — extra hostnames the user attached via the Domains tab. They
	// land in server_name on every block so the existing vhost serves them
	// too (no extra docroot, no extra cert — alias semantics).
	aliasSuffix := ""
	if aliases := a.loadAliases(domain); len(aliases) > 0 {
		aliasSuffix = " " + strings.Join(aliases, " ")
	}
	v6 := hasIPv6()
	sslLabel := "off"
	port80 := fmt.Sprintf(`server {
%s    server_name %s www.%s%s;
%s}
`, listenOn("80", v6), domain, domain, aliasSuffix, siteBody)
	port443 := ""
	if hasSSL {
		sslLabel = "on"
		cert, key := a.siteCert(domain)
		sslIncludes := ""
		if _, err := os.Stat("/etc/letsencrypt/options-ssl-nginx.conf"); err == nil {
			sslIncludes += "    include /etc/letsencrypt/options-ssl-nginx.conf;\n"
		}
		if _, err := os.Stat("/etc/letsencrypt/ssl-dhparams.pem"); err == nil {
			sslIncludes += "    ssl_dhparam /etc/letsencrypt/ssl-dhparams.pem;\n"
		}
		port80 = fmt.Sprintf(`server {
%s    server_name %s www.%s%s;
    return 301 https://$host$request_uri;
}
`, listenOn("80", v6), domain, domain, aliasSuffix)
		port443 = fmt.Sprintf(`server {
%s    server_name %s www.%s%s;
    ssl_certificate %s;
    ssl_certificate_key %s;
%s%s}
`, listenOn("443 ssl http2", ssl6), domain, domain, aliasSuffix, cert, key, sslIncludes, siteBody)
	}
	return fmt.Sprintf("# hostQ managed - %s\n# hostQ config: %s\n# hostQ backend: %s\n# hostQ php: %s\n# hostQ fastcgi cache: %s\n# hostQ ssl: %s\n%s%s",
		domain, siteConfigVersion, backend, phpVersion, cacheLabel, sslLabel, port80, port443)
}
