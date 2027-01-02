package panel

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

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	if a.checksForUpdates() {
		go releases.refresh(releasesKeep) // it only looks, never installs
	}
	sites := a.listSites()
	services := a.listServices()
	trouble, repaired := a.serverTrouble(time.Now())
	offline, ip := 0, ""
	for _, s := range sites {
		if !s.Enabled {
			offline++
		}
	}
	if ips := certs.PublicIPs(); len(ips) > 0 {
		ip = ips[0]
	}
	osName, _ := os.ReadFile("/etc/os-release")
	a.render(w, "dashboard", map[string]any{
		"IP":       ip,
		"OS":       parseOSName(string(osName)),
		"Offline":  offline,
		"Trouble":  trouble,
		"Repaired": repaired,
		"Title":    "Home",
		"Sites":    sites,
		"Services": services,
		"Stats":    a.systemStats(),
		"Stack":    stackPeek(a),
		"NoSwap":   swapMissing(),
		"Untuned":  a.tuneNotice(),
		"Limits":   a.limitNotice(),
		"Crashes":  len(crashList()),
		"News":     a.showNews(r, oldConfigs(sites)),
		"SetupNew": !a.loadWelcome().Setup,
		"Direct":   r.TLS != nil && a.loadPanelHostState().Hostname == "",
	})
}

func (a *App) sites(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost && r.FormValue("action") == "refresh-all" {
		a.refreshSites(w, r)
		return
	}
	if r.Method == http.MethodPost && r.FormValue("action") == "separate-all" {
		a.separateAll(w, r)
		return
	}
	sites := a.listSites()
	shared := 0
	if len(sites) > 1 { // one website alone has nobody to hide from
		shared = len(a.sharedSites())
	}
	a.render(w, "sites", map[string]any{"Title": "Websites & Domains", "Sites": a.withManagers(sites), "OldConfigs": oldConfigs(sites), "Shared": shared})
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
	show := func(data map[string]any) {
		data["Title"], data["Customers"], data["Manager"] = "Add website", a.customerNames(), r.FormValue("manager")
		a.render(w, "siteadd", data)
	}
	if r.Method != http.MethodPost {
		show(map[string]any{})
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.FormValue("domain")))
	domain = strings.TrimPrefix(domain, "www.")
	if !domainRe.MatchString(domain) {
		show(map[string]any{"Error": "Invalid domain", "Domain": r.FormValue("domain")})
		return
	}
	docroot, ok := cleanDocroot(r.FormValue("docroot"))
	if !ok {
		show(map[string]any{"Error": "Invalid document root", "Domain": domain})
		return
	}
	manager, err := a.pickedManager(r.FormValue("manager"))
	if err != nil {
		show(map[string]any{"Error": err.Error(), "Domain": domain})
		return
	}
	mode := r.FormValue("mode")
	app, php := "", a.emptySitePHP() // app is node or python
	if _, ok := a.appRuntime(mode); ok {
		app, mode = mode, "blank"
	} else if kind := strings.SplitN(mode, ":", 2)[0]; kind == typeNode || kind == typePython {
		name := map[string]string{typeNode: "Node.js", typePython: "Python"}[kind] // turned off meanwhile
		show(map[string]any{"Error": name + " is not installed. An administrator can install it on the page Services.", "Domain": domain})
		return
	} else if mode == "static" {
		mode, php = "blank", noPHP
	} else if mode != "wordpress" && mode != "laravel" {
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
		show(map[string]any{"Error": err.Error(), "Domain": domain})
		return
	}
	root := filepath.Join(a.cfg.WebRoot, domain, docroot)
	if err := a.makeSiteFolder(root); err != nil {
		a.audit("site.create", "failure", domain)
		show(map[string]any{"Error": "The website folder could not be made: " + err.Error(), "Domain": domain})
		return
	}

	if mode == "laravel" {
		// Laravel one-shot: composer scaffold + DB + .env + key. The web
		// docroot becomes <root>/public, wired inside installLaravel.
		release()
		out, err := a.installLaravel(LaravelInstallParams{
			Domain:     domain,
			ProjectDir: root,
			PHPVersion: a.newSitePHP(),
		})
		if err != nil {
			show(map[string]any{"Error": "Laravel install failed", "Domain": domain, "Output": out})
			return
		}
		a.audit("site.create", "success", domain)
		http.Redirect(w, r, "/site?domain="+domain+"&output="+queryEscape("Site created and Laravel installed."+a.giveToManager(domain, manager)), http.StatusSeeOther)
		return
	}

	if mode == "blank" {
		var err error
		if e := siteuser.AsFileOwner(root, func() { err = writeBlankSite(root, domain) }); e != nil {
			err = e
		}
		if err != nil {
			log.Printf("starter page for %s: %v", domain, err)
		}
		msg := domain + " is ready. Point its DNS to this server, then install SSL."
		if err := a.writeNginxSite(domain, root, false, php); err != nil {
			a.audit("site.create", "failure", domain)
			show(map[string]any{"Error": "Nginx did not accept the new site: " + err.Error(), "Domain": domain})
			return
		}
		a.audit("site.create", "success", domain)
		msg += a.separateNew(domain) + a.giveToManager(domain, manager)
		if app != "" {
			a.cache.invalidate("sites")
			site, _ := a.findSite(domain)
			_, err := a.turnIntoApp(site, app)
			release()
			if err == nil {
				err = a.appIsUp(domain)
			}
			if err != nil {
				msg = "Failed: " + domain + " was made, but its app does not run: " + err.Error()
			}
			a.audit("site.app", map[bool]string{true: "success", false: "failure"}[err == nil], domain)
		}
		http.Redirect(w, r, "/site?domain="+domain+"&output="+queryEscape(msg), http.StatusSeeOther)
		return
	}

	// WordPress one-shot: create the site shell, then run wp-cli through the
	// shared installer (DB + core + config) and surface its log on the WP
	// page if anything fails.
	if err := a.writeNginxSite(domain, root, false, php); err != nil {
		a.audit("site.create", "failure", domain)
		show(map[string]any{"Error": "Nginx did not accept the new site: " + err.Error(), "Domain": domain})
		return
	}
	a.audit("site.create", "success", domain)
	note := a.separateNew(domain) + a.giveToManager(domain, manager) // before WordPress, which then belongs to that user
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
	http.Redirect(w, r, "/site?domain="+domain+"&output="+queryEscape("Site created and WordPress installed."+note), http.StatusSeeOther)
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
	if tab == "app" && site.App == "" {
		tab = "type"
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
		"Title":  site.Domain,
		"Site":   a.withManagers([]Site{site})[0],
		"Tab":    tab,
		"Output": r.URL.Query().Get("output"),
		"Use":    a.siteUse(site.Domain),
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
		data["LaravelOnSite"], data["Blank"] = siteLaravel, siteIsBlank(site.Root)
		a.typeTab(r, site, data)
		health := a.siteHealth(site)
		data["Health"], data["Summary"] = health, a.summary(site, health, true)
		if ips := certs.PublicIPs(); len(ips) > 0 {
			data["IP"] = ips[0]
		}
		if names, err := databaseNames(); err == nil {
			data["DBNames"] = a.databasesOf(site, names)
		}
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
		data["AttachableDBs"], data["DBLogins"] = available, dbLogins(append(available, dbs...))
		data["AttachedDBs"] = a.siteAttachedDBs(site.Domain)
	case "wordpress":
		data["Part"] = r.URL.Query().Get("part")
		a.wpTab(site, data)
		if report, err := a.loadMalfixReport(site.Domain); err == nil {
			data["Malfix"] = report
		}
	case "ssl":
		data["Certificates"] = a.listCertificates()
		data["SSLResult"] = certs.ResultFor(site.Domain)
		data["NeedEmail"] = !letsEncryptAccount()
	case "app":
		a.appTab(site, data)
	case "git":
		a.gitTab(site, data)
	case "type":
		a.typeTab(r, site, data)
	case "php":
		data["PHP"] = a.listPHP()
		a.phpTab(site, false, data)
		data["PHPIniRaw"] = a.loadSitePHPIni(site.Domain)
	case "security":
		if report, err := a.loadScanReport(site.Domain); err == nil {
			data["Scan"] = report
		}
	case "nginx":
		a.webTab(r, site, data)
		data["NginxExtra"] = a.loadExtraNginx(site.Domain)
		if m, ok := a.loadSiteMeta(site.Domain); ok {
			data["OwnUser"] = m.User
		}
		if vhost, err := os.ReadFile(filepath.Join(a.cfg.NginxSitesDir, site.Domain)); err == nil {
			data["NginxVhost"] = string(vhost)
		}
	case "sftp":
		a.filesTab(r, site, data)
	case "cloudflare":
		a.cfTab(r, site, false, data)
	case "doctor":
		a.doctorPage(site, data)
	case "cron":
		a.cronTab(site, data)
	case "analytics":
		data["Analytics"] = a.siteAnalytics(site.Domain, 7)
	case "cache":
		data["Smart"] = a.smartUse(site)
		data["WebP"], data["WebPCF"] = a.webpUse(site.Domain), a.loadCF(site.Domain).On()
		data["Redis"] = a.redisUse(site)
		data["FastCGICacheDir"] = "/var/cache/nginx/hostq-fastcgi"
	case "domains":
		data["Aliases"] = a.loadAliases(site.Domain)
	}
	a.render(w, "site", data)
}

var errTypeName = errors.New("nothing was deleted. Type the name of the website to confirm")

// typedName reports whether the person typed the name of the website that they are
// about to delete, so that one wrong click cannot do it.
func typedName(r *http.Request, domain string) bool {
	return domain != "" && strings.EqualFold(strings.TrimSpace(r.FormValue("typed")), domain)
}

func (a *App) siteAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	domain := strings.TrimSpace(r.FormValue("domain"))
	action, unlock := r.FormValue("action"), func() {}
	switch action {
	case "backup", "wp-login", "purge-cache", "permissions": // slow, and none of them changes the configuration
	default:
		unlock = a.lockConfig()
		defer func() { unlock() }()
		a.cache.invalidate("sites", "answer:"+domain)
	}
	site, ok := a.findSite(domain)
	if !ok {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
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
	case "separate":
		err := a.separateSite(site)
		a.retunePHP()
		done("nginx", domain+" now runs as its own user. Other websites cannot read its files.", err)
		return
	case "enable":
		msg := domain + " is online."
		m, _ := a.siteMetaOf(domain)
		err := a.setOffline(domain, false, false)
		if err == nil && m.Paused {
			err = a.letTrafficGoOn(domain, time.Now())
			msg += " Its traffic limit counts again next month."
		}
		done("overview", msg, err)
		return
	case "disable":
		done("overview", domain+" is suspended. Its files are kept.", a.setOffline(domain, true, false))
		return
	case "cache-on":
		if err := cacheFits(site); err != nil {
			done("cache", "", err)
			return
		}
		done("cache", "Page cache is on.", a.writeNginxSite(site.Domain, site.Root, true, site.PHPVersion))
		return
	case "cache-off":
		done("cache", "Page cache is off.", a.writeNginxSite(site.Domain, site.Root, false, site.PHPVersion))
		return
	case "refresh-vhost":
		done("logs", "Nginx config refreshed. New errors will show up here.", a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion))
		return
	case "backend-apache":
		done("nginx", "Switched "+domain+" to Apache. Its .htaccess files work now.", a.setBackend(site, "apache"))
		return
	case "backend-nginx":
		said := "Switched " + domain + " back to Nginx."
		if wafInApache() && a.wafOn(domain) {
			said += " ModSecurity does not check it any more, because that needs Apache on this server."
		}
		done("nginx", said, a.setBackend(site, "nginx"))
		return
	case "permissions":
		finished, err := workOnFiles(domain)
		if err == nil {
			err = a.fixModes(filepath.Join(a.cfg.WebRoot, domain), "755", fileModeOf(site))
			finished()
		}
		done("doctor", "Permissions fixed: folders 755, files 644, owned by the website.", err)
		return
	case "php-save-full":
		content := r.FormValue("ini")
		done("php", phpSaved(site), a.setSitePHPIni(site, content))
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
		if v := r.FormValue("back"); v == "cache" || v == "cloudflare" {
			tab = v
		}
		msg, err := a.purgeSiteCache(site)
		done(tab, msg, err)
		return
	case "backup":
		path, err := a.createSiteBackup(site)
		done("backups", "Backup created: "+filepath.Base(path), err)
		return
	case "delete":
		if !typedName(r, domain) {
			done("overview", "", errTypeName)
			return
		}
		msg, err := a.deleteSite(site)
		if errors.Is(err, errFilesBusy) {
			done("overview", "", err)
			return
		}
		unlock() // the files can take minutes, and nobody else has to wait for them
		unlock = func() {}
		if e := a.emptyTrashSoon(10 * time.Second); err == nil {
			err = e
		}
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
		return system.CommandError(out, err)
	}
	if out, err := exec.Command("systemctl", "reload", "nginx").CombinedOutput(); err != nil {
		return system.CommandError(out, err)
	}
	return nil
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
	return system.WriteFileAtomic(p, []byte(cleaned), 0644)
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
		if err := clearAllPages(); err != nil {
			output = "The stored pages were not cleared: " + err.Error()
			a.audit("nginx.flush", "failure", domain)
			break
		}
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
		domain := system.FirstMatch(text, `hostQ managed - ([^\n]+)`)
		root := system.FirstMatch(text, `root\s+([^;]+);`)
		phpVersion := system.FirstMatch(text, `php(\d\.\d)-fpm`)
		if phpVersion == "" {
			// Apache-backed vhosts proxy to Apache instead of php-fpm, so the
			// socket line is absent — fall back to the header comment.
			phpVersion = system.FirstMatch(text, `hostQ php: (\d\.\d)`)
		}
		backend := system.FirstMatch(text, `hostQ backend: (\w+)`)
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
		kept, _ := a.loadSiteMeta(domain)
		sites = append(sites, Site{
			CacheMin: kept.cacheMinutes(), NoPHP: kept.NoPHP,
			Domain: domain, Root: root, Enabled: enabledErr == nil, PHPVersion: phpVersion,
			Backend: backend, OldConfig: !strings.Contains(text, "# hostQ config: "+siteConfigVersion+"\n") || kept.User != "" && strings.Contains(text, "proxy_pass http://"+apacheBackendAddr+";"),
			SSL:     strings.Contains(text, "ssl_certificate") && (a.certExists(domain) || ownCertificate(text) != nil),
			Cache:   strings.Contains(text, "hostQ fastcgi cache: on"),
			HeroHue: hue, HeroLetter: letter,
		})
		last := &sites[len(sites)-1]
		if kept.Test != nil {
			last.TestOf = kept.Test.Of
		}
		if kept.App != nil {
			last.App = kept.App.name()
		}
		if !kept.usesPHP() {
			last.PHPVersion = ""
		} else {
			_, last.WP = a.siteWP(*last)
		}
		if size := int64(metrics.size(domain)); size > 0 {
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

// siteConfigVersion goes up when a release changes what every website's
// configuration has to contain. The Websites page then offers to refresh them.
const siteConfigVersion = "10"

// writeNginxSite changes a website's settings. The caller holds lockConfig.
func (a *App) writeNginxSite(domain, root string, cache bool, phpVersion string) error {
	m, err := a.knownMeta(domain)
	if err != nil {
		return err
	}
	switch {
	case phpVersion == noPHP:
		m.NoPHP = true
	case phpVersionRe.MatchString(phpVersion):
		m.PHPVersion, m.NoPHP = phpVersion, false
	case m.usesPHP():
		m.PHPVersion = defaultPHPVersion()
	}
	if !phpVersionRe.MatchString(m.PHPVersion) {
		m.PHPVersion = defaultPHPVersion()
	}
	m.Domain, m.Root, m.Cache = domain, root, cache && m.usesPHP()
	return a.applySite(m, a.hasCert(domain), false)
}

// applySite publishes a website's configuration through the safe path (atomic
// write, `nginx -t`, automatic rollback, reload only on success; see
// nginxsafe.go) and records the settings once Nginx has accepted them.
func (a *App) applySite(m SiteMeta, ssl, relink bool) error {
	before, known := a.loadSiteMeta(m.Domain)
	share := !known || before.php() != m.php() || before.appMB() != m.appMB() || m.usesPHP() && unitWasOff(m.PHPVersion)
	if m.usesPHP() {
		if err := startPHP(m.PHPVersion); err != nil {
			log.Printf("%s: %v", m.Domain, err)
		}
	}
	if m.User != "" {
		ready := a.ensurePool
		if !m.usesPHP() {
			ready = a.ensureUser
		}
		if err := ready(m); err != nil {
			return err
		}
	}
	if m.App != nil {
		if err := a.readyApp(m); err != nil {
			return err
		}
	}
	if a.siteBackend(m.Domain) == "apache" && apacheInstalled() {
		// Keep the Apache vhost in sync on every render (alias/PHP/root change).
		if err := a.writeApacheSite(m); err != nil {
			log.Printf("%s: apache vhost: %v", m.Domain, err)
			if m.User != "" { // Nginx would ask an Apache that does not know the website
				return fmt.Errorf("Apache did not accept the website: %w", err)
			}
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
	a.tidyApache(m)
	if !m.Cache {
		_ = os.RemoveAll(onServer(pageStore(m.Domain)))
	}
	if m.User != "" {
		a.dropPools(m.Domain, m.php())
		if m.App == nil {
			dropSiteApp(m.User)
		}
	}
	if share { // another number of websites needs another share of the memory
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

// zipRules decide whether PHP compresses a page. Only the pages of WordPress
// itself: another program may compress its own, and so do cache plugins, which
// all put advanced-cache.php there. Compressed twice, a page would be unreadable.
// $hostq_zipped adds that the program is /index.php, see staticZipConf.
const zipRules = `    set $hostq_zip Off;
    if (-f $document_root/wp-includes/version.php) { set $hostq_zip On; }
    if (!-d $document_root/wp-content) { set $hostq_zip Off; }
    if (-f $document_root/wp-content/advanced-cache.php) { set $hostq_zip Off; }
    if ($http_accept_encoding !~* "\bgzip\b(?!\s*;\s*q=0)") { set $hostq_zip Off; }
    if ($hostq_skip) { set $hostq_zip Off; }
`

// zipRemember keeps the answers to the questions in zipRules for one second, also
// "there is no such file". Nginx would look for it at every visit. A page that is
// compressed too much in that second is not used any longer: its key is another one.
const zipRemember = `    open_file_cache_errors on;
    open_file_cache_valid 1s;
`

// storeCompressed lets PHP compress a page that is going to be stored. Nginx would
// compress it again for every visitor, which takes most of the time that a stored
// page costs. PHP leaves out pages that name their own length, such as downloads.
const storeCompressed = "zlib.output_compression=$hostq_zipped"

// staticRules let browsers keep files that seldom change. They come after the
// website's own rules, which therefore win. A file whose address has a version,
// as WordPress and Laravel give them, is kept longest.
const staticRules = `    set $hostq_age 1d;
    if ($args) { set $hostq_age 30d; }
` + staticZipLocation + `    location ~* \.(?:jpe?g|png|gif|webp|avif|svg|ico|woff2?|ttf|otf|eot|mp4|webm|mp3)$ { expires 7d; try_files $uri /index.php?$query_string; }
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
	if !m.usesPHP() {
		cache, phpVersion = false, noPHP
	}
	if m.App != nil {
		backend = "app"
	}
	cacheBlock := ""
	if cache {
		cacheBlock = `
        fastcgi_cache ` + pageZone(domain) + `;
        fastcgi_cache_key "$scheme$request_method$host$request_uri";
        open_file_cache off; # or a cleared page is served some seconds longer
        fastcgi_cache_valid 200 301 302 ` + itoa(m.cacheMinutes()) + `m;
        fastcgi_cache_bypass $hostq_skip;
        fastcgi_no_cache $hostq_skip;
        fastcgi_cache_lock on;
        fastcgi_cache_use_stale error timeout updating http_500 http_503;
        fastcgi_cache_background_update on;
        add_header X-hostQ-Cache $upstream_cache_status always;`
	}
	if cache && system.FileExists(staticZipPath) {
		cacheBlock = strings.Replace(cacheBlock, `$request_uri";`, `$request_uri$hostq_zipped";`, 1)
		// The key says already who gets a compressed page. Without this, each kind
		// of browser would get stored pages of its own.
		cacheBlock = strings.Replace(cacheBlock, "fastcgi_no_cache $hostq_skip;", "fastcgi_no_cache $hostq_skip $hostq_varies;\n        fastcgi_ignore_headers Vary;", 1)
	}
	if cache && backend != "apache" {
		cacheBlock = withoutAdverts(cacheBlock)
	}
	edgeMap := ""
	if cache && backend != "apache" && a.loadCF(domain).Edge {
		cacheBlock += "\n        add_header Cloudflare-CDN-Cache-Control " + cfEdgeVar(domain) + ";"
		edgeMap = cfEdgeMap(domain)
	}
	extraInclude := ""
	if extraPath := a.extraNginxPath(domain); extraPath != "" {
		if data, err := os.ReadFile(extraPath); err == nil && len(strings.TrimSpace(string(data))) > 0 {
			extraInclude = fmt.Sprintf("    # hostQ custom rules for %s\n    include %s;\n", domain, extraPath)
		}
	}
	extra, own := a.loadExtraNginx(domain), ""
	if data, err := os.ReadFile(a.ownRulesPath(domain)); err == nil {
		own = strings.ReplaceAll(string(data), `"`, "")
		extraInclude += "    include " + a.ownRulesPath(domain) + ";\n"
	}
	// If the user supplies their own `location /` block in extra.conf, suppress
	// the panel default so nginx doesn't reject "duplicate location" and so
	// the user can choose, e.g., $uri.php fallback over /index.php front
	// controller. Anything more nuanced (regex location overrides, etc.) the
	// user can paste freely.
	defaultLocationSlash := "    location / { try_files $uri $uri/ /index.php?$query_string; }\n"
	if m.NoPHP {
		defaultLocationSlash = "    location / { try_files $uri $uri/ =404; }\n"
	}
	if hasUserLocationSlash(extra) || hasUserLocationSlash(own) {
		defaultLocationSlash = "    # location / is overridden by the site's custom Nginx config.\n"
	}
	limits, dotRule := "", ""
	if backend != "nginx" || !ownBodyLimitRe.MatchString(extra) {
		limits = "    client_max_body_size " + bodyLimit(a.loadSitePHPIni(domain), nginxBodyLimit()) + ";\n"
	}
	// Hidden files hold passwords (.env) and source code (.git).
	if backend != "nginx" || !ownDotRuleRe.MatchString(extra) {
		dotRule = "    location ~ /\\.(?!well-known(?:/|$)) { deny all; }\n"
	}
	acme := ""
	if !namesAcme(extra) && !namesAcme(own) {
		otherwise := "        try_files $uri /index.php?$query_string;\n"
		switch {
		case backend == "apache":
			otherwise = passOnRules(apacheAddress(m), false)
		case backend == "app":
			otherwise = passOnRules(appAddress(m.App.Port), true)
		case m.NoPHP:
			otherwise = "        try_files $uri =404;\n"
		}
		acme = acmeRules(otherwise)
	}
	accessLog := a.keepSession() + acme + limits + fmt.Sprintf("    access_log /var/log/nginx/%s.access.log combined;\n    error_log /var/log/nginx/%s.error.log;\n", domain, domain)
	accessLog += dotRule + a.testLines(m)
	web := a.loadWebRules(domain)
	accessLog += guardRules(m, web, extra+own) + filterLines(web, extra+own) + wafLines(web, domain)
	php := "unix:" + phpSocket(phpVersion, m.User)
	if m.usesPHP() && waveFits(web, backend, extra+own) {
		accessLog += waveLines(phpSocket(phpVersion, m.User)) + waveLimit(extra+own)
		php = "$hostq_php"
	}
	if m.User != "" {
		// Nginx can read every website. A link that this website makes to a file
		// of another one must therefore not work.
		accessLog += "    disable_symlinks if_not_owner from=" + siteFolder(a.cfg.WebRoot, domain) + ";\n"
	}
	// Per-site PHP_VALUE overrides — populated from /etc/hostq/sites/<domain>.php.ini
	// when the operator edits the PHP overrides on the PHP tab. Empty → no extra
	// fastcgi_param line is emitted, keeping the vhost output identical to before.
	zip := ""
	if cache && backend != "apache" && system.FileExists(staticZipPath) {
		zip = storeCompressed
	}
	phpValueBlock := renderPHPValueBlock(a.loadSitePHPIni(domain), zip)
	if cache && backend != "apache" {
		accessLog += cacheRules
		if zip != "" {
			accessLog += zipRules
			if !strings.Contains(extra+own, "open_file_cache") {
				accessLog += zipRemember
			}
		}
	}
	accessLog += web.nginx(hasSSL)
	if cache {
		// A header of its own makes a block forget those of the server.
		for _, line := range web.headerLines(hasSSL) {
			cacheBlock += "\n        " + line
		}
	}
	static := ""
	if !ownStaticRe.MatchString(extra) && !ownStaticRe.MatchString(own) {
		static = staticRules
		if m.WebP && a.webpFits(m) {
			static = webpRules(root, a.webpDir(domain), web.headerLines(hasSSL)) + static
		}
	}
	fileServer := ""
	if backend == "nginx" {
		var on bool
		if static, on = withStaticZip(static, domain); on {
			guard := ""
			if m.User != "" {
				guard = "    disable_symlinks if_not_owner from=" + siteFolder(a.cfg.WebRoot, domain) + ";\n"
			}
			fileServer = staticZipServer(domain, root, guard)
		}
	}
	links := ""
	if m.User != "" {
		// PHP opens the file itself, as the user of the website. Following the whole
		// path here once more would only make stored pages slower.
		links = "        disable_symlinks off;\n"
	}
	siteBody := fmt.Sprintf(`%s    root %s;
    index index.php index.html;
%s    location ~ \.php$ {
%s        include snippets/fastcgi-php.conf;
        fastcgi_pass %s;
        fastcgi_param SCRIPT_FILENAME $realpath_root$fastcgi_script_name;
        include fastcgi_params;%s%s
    }
%s%s`, accessLog, root, defaultLocationSlash, links, php, cacheBlock, phpValueBlock, extraInclude, static)
	if m.NoPHP { // and nobody may read the code of a program that lies there
		siteBody = fmt.Sprintf("%s    root %s;\n    index index.html;\n%s    location ~* \\.(?:php[0-9]?|phtml|phar)(?:/|$) { return 404; }\n%s%s", accessLog, root, defaultLocationSlash, extraInclude, static)
	}

	// Apache backend: hand the whole site to the loopback Apache vhost so its
	// .htaccess rules apply. Nginx proxies everything, keeping TLS and the
	// panel front-door intact. Per-site PHP overrides, the FastCGI cache and
	// the custom Nginx include are all Nginx-FastCGI concepts — and the
	// include could collide with this single `location /` — so we deliberately
	// omit them here. Rewrite rules live in .htaccess in this mode.
	switch backend {
	case "apache":
		siteBody = accessLog + "    root " + root + ";\n" + passOn(apacheAddress(m), false)
	case "app": // in the same way. Nginx opens no file: they are the code of the app
		siteBody = accessLog + "    root " + root + ";\n" + passOn(appAddress(m.App.Port), true)
	}

	cacheLabel, store := "off", ""
	if cache {
		cacheLabel = "on"
		if backend == "nginx" {
			store = a.pageStoreLine(domain)
		}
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
`, listenOn("80", v6)+a.tunnelListen(false), domain, domain, aliasSuffix, siteBody)
	port443 := ""
	if hasSSL {
		sslLabel = "on"
		cert, key := a.siteCert(domain)
		port80 = toHTTPS(listenOn("80", v6), domain+" www."+domain+aliasSuffix)
		port443 = fmt.Sprintf(`server {
%s    server_name %s www.%s%s;
    ssl_certificate %s;
    ssl_certificate_key %s;
%s%s}
`, listenOn("443 ssl http2", ssl6)+a.tunnelListen(true), domain, domain, aliasSuffix, cert, key, tlsLines(), siteBody)
	}
	return fmt.Sprintf("# hostQ managed - %s\n# hostQ config: %s\n# hostQ backend: %s\n# hostQ php: %s\n# hostQ fastcgi cache: %s\n# hostQ ssl: %s\n%s%s%s%s%s",
		domain, siteConfigVersion, backend, phpVersion, cacheLabel, sslLabel, store, port80, port443, fileServer, edgeMap)
}
