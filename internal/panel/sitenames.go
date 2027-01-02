package panel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// nameOwner says what already answers to a host name on this server, or "".
// Nginx only warns about a name that is used twice and serves one of the two,
// so a duplicate would quietly take over somebody's website.
func (a *App) nameOwner(name, except string) string {
	name = strings.ToLower(name)
	for _, s := range a.listSites() {
		if s.Domain == except {
			continue
		}
		if name == s.Domain || name == "www."+s.Domain {
			return "the website " + s.Domain
		}
		for _, alias := range a.loadAliases(s.Domain) {
			if name == alias {
				return "the website " + s.Domain + ", which has it as an extra name"
			}
		}
	}
	if host := a.loadPanelHostState().Hostname; host != "" && name == host {
		return "the control panel"
	}
	return ""
}

// settingsOf returns the website whose settings files the record of a website with
// this name would replace: example.com.web.json holds the web rules of
// example.com. It is "" for ordinary names.
func settingsOf(domain string) string {
	for _, end := range []string{".web", ".aliases", ".dbs", ".prev"} {
		if name := strings.TrimSuffix(strings.ToLower(domain), end); name != strings.ToLower(domain) && domainRe.MatchString(name) {
			return name
		}
	}
	return ""
}

// checkNewSite refuses names that are in use. Adding a website again used to
// reset it, and with Laravel it deleted its files.
func (a *App) checkNewSite(domain string) error {
	if owner := settingsOf(domain); owner != "" {
		return fmt.Errorf("%s cannot be used: hostQ keeps settings of %s under this name", domain, owner)
	}
	a.cache.invalidate("sites")
	for _, name := range []string{domain, "www." + domain} {
		if owner := a.nameOwner(name, ""); owner != "" {
			return fmt.Errorf("%s already belongs to %s", name, owner)
		}
	}
	// A configuration somebody wrote by hand is not ours to replace.
	if data, err := os.ReadFile(filepath.Join(a.cfg.NginxSitesDir, domain)); err == nil && !isBlankConf(data) {
		return fmt.Errorf("Nginx already has a configuration for %s that hostQ did not write", domain)
	}
	return nil
}

func (a *App) checkAlias(domain, alias string) error {
	if alias == domain || alias == "www."+domain {
		return errors.New(alias + " already opens this website")
	}
	if !domainRe.MatchString(alias) {
		return errors.New("that is not a valid domain name")
	}
	if owner := a.nameOwner(alias, domain); owner != "" {
		return fmt.Errorf("%s already belongs to %s", alias, owner)
	}
	return nil
}

// cleanDocroot accepts a folder below the website's own folder.
func cleanDocroot(docroot string) (string, bool) {
	docroot = strings.Trim(strings.TrimSpace(docroot), "/")
	if docroot == "" {
		return "htdocs", true
	}
	for _, part := range strings.Split(docroot, "/") {
		if part == "." || part == ".." {
			return "", false
		}
	}
	return docroot, docrootRe.MatchString(docroot)
}

// deleteSite takes a website offline and removes everything that would come
// back with a later website of the same name. Backups and databases are kept.
func (a *App) deleteSite(site Site) (string, error) {
	domain := site.Domain
	finished, busy := workOnFiles(domain)
	if busy != nil {
		return "", busy
	}
	defer finished()
	if c := a.loadCF(domain); c.On() { // nobody would turn these off later
		if !c.AttackUntil.IsZero() {
			_, _ = a.cfAttackOff(domain, c)
		}
		if c.Edge {
			_ = c.DropEdgeRule(domain)
		}
	}
	a.dropFileUsers(domain) // before the website's user, whose number they share
	_ = os.Remove(a.enabledLinkPath(domain))
	live := filepath.Join(a.cfg.NginxSitesDir, domain)
	_ = os.Remove(live)
	_ = os.Remove(live + ".prev")
	if m, ok := a.loadSiteMeta(domain); ok {
		a.dropGit(m)
	}
	a.removeSiteMeta(domain)
	a.forgetCustomerSite(domain)
	a.forgetMoved(domain)
	_ = os.Remove(filepath.Join(a.nginxConfBackupDir(), domain))
	a.removeApacheSite(domain)
	_ = a.setSiteBackend(domain, "nginx")
	for _, p := range []string{a.siteAliasesPath(domain), a.sitePHPIniPath(domain), a.extraNginxPath(domain), a.webRulesPath(domain), a.ownRulesPath(domain), a.wafHitsPath(domain), wafLog(domain), a.siteDBLinksPath(domain), a.cfPath(domain), a.movedCertPath(domain, "crt"), a.movedCertPath(domain, "key"), a.appInstallLog(domain), a.scanReportPath(domain), a.malfixReportPath(domain), a.picturePath(domain), a.speedPath(domain), a.updatesPath(domain), a.testPasswordPath(domain), a.testKeyPath(domain)} {
		_ = os.Remove(p)
	}
	a.cache.invalidate("sites")

	a.writeNoWebsite()
	err := testAndReloadNginx()
	_ = os.RemoveAll(onServer(pageStore(domain)))
	a.dropLogs(domain) // or they would show up in a later website of the same name
	note := " Its databases and backups were kept."
	folder := filepath.Join(a.cfg.WebRoot, domain)
	for _, other := range a.listSites() {
		if other.Root == folder || strings.HasPrefix(other.Root, folder+string(os.PathSeparator)) {
			return domain + " was deleted, but its files were kept: " + other.Domain + " uses the same folder.", err
		}
	}
	if a.inWebRoot(folder) {
		if e := a.throwAway(folder); err == nil {
			err = e
		}
	}
	if !system.PathTaken(folder) {
		a.removeSiteUser(domain)
	}
	if site.Root != "" && !strings.HasPrefix(site.Root, folder+string(os.PathSeparator)) && system.FileExists(site.Root) {
		note += " Its files are in " + site.Root + " and were kept."
	}
	if a.certExists(domain) {
		// A mail server or a hand-written configuration may still use it.
		note += " Its certificate was kept. You can delete it on the SSL/TLS Certificates page."
	}
	return domain + " was deleted." + note, err
}

// dropLogs removes the logs of a website, also the older ones, and the earlier versions
// of its settings.
func (a *App) dropLogs(domain string) {
	for _, kind := range []string{"access", "error", "apache"} {
		if path := siteLogPath(domain, kind); domainRe.MatchString(domain) {
			found, _ := filepath.Glob(path + "*")
			for _, f := range found {
				_ = os.Remove(f)
			}
		}
	}
	_ = os.RemoveAll(a.confHistoryDir(domain))
}

// certUsers finds configurations, other than the two hostQ can rewrite, that name
// a certificate.
func (a *App) certUsers(cert string) []string {
	enabled := filepath.Dir(a.enabledLinkPath("x"))
	files := []string{}
	for _, pattern := range []string{enabled + "/*", "/etc/nginx/nginx.conf", "/etc/nginx/conf.d/*", "/etc/nginx/snippets/*", distro.Here.ApacheDir + "/sites-enabled/*",
		"/etc/postfix/main.cf", "/etc/dovecot/dovecot.conf", "/etc/dovecot/conf.d/*"} {
		found, _ := filepath.Glob(pattern)
		files = append(files, found...)
	}
	users := []string{}
	for _, p := range files {
		name := filepath.Base(p)
		if filepath.Dir(p) == filepath.Clean(enabled) && (name == cert || name == "hostq-panel" && a.loadPanelHostState().Hostname == cert) {
			continue
		}
		if data, err := os.ReadFile(p); err == nil && strings.Contains(string(data), "/etc/letsencrypt/live/"+cert+"/") {
			users = append(users, name)
		}
	}
	return users
}

// deleteCert takes a certificate out of Nginx before deleting it. Nginx refuses
// its whole configuration when one certificate is missing, and at the next
// restart every website would stay offline.
func (a *App) deleteCert(cert string) certs.Result {
	res := certs.Result{Domain: cert, Title: "The certificate was not deleted"}
	if users := a.certUsers(cert); len(users) > 0 {
		res.Reason = "It is still used by " + strings.Join(users, ", ") + "."
		res.Steps = []string{"Take the certificate out of that Nginx configuration first."}
		return res
	}
	m, isSite := a.siteMetaOf(cert)
	isPanel := a.loadPanelHostState().Hostname == cert
	putBack := func() {
		if isSite {
			_ = a.applySite(m, true, false)
		}
		if isPanel {
			_ = a.applyPanelVhost(cert, true)
		}
	}
	var err error
	if isSite {
		err = a.applySite(m, false, false)
	}
	if err == nil && isPanel {
		if err = a.applyPanelVhost(cert, false); err != nil {
			putBack()
		}
	}
	if err != nil {
		res.Reason = "Nginx did not accept the website without it, so nothing was changed."
		res.Log = err.Error()
		return res
	}
	out, err := runCertbot("delete", "--cert-name", cert)
	res.Log = out
	if err != nil {
		if a.certExists(cert) {
			putBack()
		}
		res.Reason, res.Steps = certs.Explain(cert, out, "")
		return res
	}
	if isPanel {
		st := a.loadPanelHostState()
		st.SSL = false
		_ = a.savePanelHostState(st)
	}
	res.OK, res.Title = true, "Certificate deleted"
	res.Reason = "The certificate for " + cert + " was removed. The address now works over HTTP only."
	return res
}

// siteMetaOf returns the stored settings of a website that exists.
func (a *App) siteMetaOf(domain string) (SiteMeta, bool) {
	site, ok := a.findSite(domain)
	if !ok {
		return SiteMeta{}, false
	}
	m, _ := a.loadSiteMeta(domain)
	m.Domain, m.Root, m.Cache = site.Domain, site.Root, site.Cache
	if site.PHPVersion != "" {
		m.PHPVersion = site.PHPVersion
	}
	return m, true
}

// oldConfigs counts websites whose Nginx configuration an older hostQ wrote.
func oldConfigs(sites []Site) int {
	n := 0
	for _, s := range sites {
		if s.OldConfig {
			n++
		}
	}
	return n
}
