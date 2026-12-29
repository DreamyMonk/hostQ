package panel

import (
	"archive/zip"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// More pages that customers with website tools share with the administrator:
// domains, Site Doctor, the malware scan, and getting a backup back. Everything
// about the server itself is left out of them.

const (
	maxCustomerAliases = 20
	maxQuarantine      = 200 * mb
	customerScanGap    = time.Minute
)

// toolPaths are the forms, besides /site-tool, that need website tools.
func needsTools(path, action string) bool {
	switch path {
	case "/site-tool", "/site-doctor", "/security":
		return true
	case "/site-action":
		return action == "wp-login" || strings.HasPrefix(action, "alias-") || strings.HasPrefix(action, "backend-")
	case "/backups":
		return action == "restore"
	}
	return false
}

// customerError hides what an error says about the server.
func (a *App) customerError(err error) error {
	if err == nil {
		return nil
	}
	text := a.hidePaths(err.Error())
	for _, s := range []string{"nginx", "/etc/", "/var/", "/run/", "/usr/", "systemctl", "exit status"} {
		if strings.Contains(text, s) {
			return errors.New("this did not work. Ask your hosting provider for help")
		}
	}
	return errors.New(text)
}

// hidePaths leaves only the part of a path that the customer knows.
func (a *App) hidePaths(s string) string {
	for _, root := range []string{a.cfg.WebRoot, filepath.ToSlash(a.cfg.WebRoot)} {
		if root != "" {
			s = strings.ReplaceAll(s, root, "")
		}
	}
	return s
}

// nameTaken refuses names that belong to the panel or to websites of others.
func (a *App) nameTaken(c Customer, domain string) bool {
	related := func(other string) bool {
		return other != "" && (domain == other || strings.HasSuffix(domain, "."+other) || strings.HasSuffix(other, "."+domain))
	}
	if related(a.loadPanelHostState().Hostname) {
		return true
	}
	for _, s := range a.listSites() {
		if c.owns(s.Domain) {
			continue
		}
		for _, name := range append([]string{s.Domain}, a.loadAliases(s.Domain)...) {
			if related(strings.TrimPrefix(name, "www.")) {
				return true
			}
		}
	}
	return false
}

var errNameTaken = errors.New("this name cannot be used here. Ask your hosting provider")

// customerAlias adds or removes a second name of a website. The caller holds the
// configuration lock.
func (a *App) customerAlias(c Customer, site Site, action, alias string) (string, error) {
	alias = strings.ToLower(strings.TrimSpace(alias))
	msg := alias + " was removed."
	if action == "alias-add" {
		if len(a.loadAliases(site.Domain)) >= maxCustomerAliases {
			return "", errors.New("a website can have 20 more names. Remove one first")
		}
		if a.nameTaken(c, strings.TrimPrefix(alias, "www.")) {
			return "", errNameTaken
		}
		if err := a.addAlias(site.Domain, alias); err != nil {
			return "", err
		}
		msg = alias + " now opens this website, once its DNS points to this server."
	} else if err := a.removeAlias(site.Domain, alias); err != nil {
		return "", err
	}
	if err := a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion); err != nil {
		if action == "alias-add" {
			_ = a.removeAlias(site.Domain, alias) // or every later change would fail too
		}
		return "", a.customerError(err)
	}
	return msg, nil
}

// certNames reads the names in a certificate.
func certNames(data []byte) []string {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil
	}
	return cert.DNSNames
}

var letsEncryptLive = "/etc/letsencrypt/live"

// namesWithoutHTTPS lists the added names that the certificate does not cover.
func (a *App) namesWithoutHTTPS(site Site) []string {
	aliases := a.loadAliases(site.Domain)
	if !site.SSL || len(aliases) == 0 {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(letsEncryptLive, site.Domain, "fullchain.pem"))
	if err != nil {
		return nil // a certificate from somewhere else
	}
	have, missing := certNames(data), []string{}
	for _, n := range aliases {
		if !system.Has(have, n) {
			missing = append(missing, n)
		}
	}
	return missing
}

// mayExtendCert allows a new certificate only when it would cover more: every
// request counts towards a limit of Let's Encrypt.
func (a *App) mayExtendCert(site Site) error {
	missing := a.namesWithoutHTTPS(site)
	if len(missing) == 0 {
		return errors.New("HTTPS is already on")
	}
	reach := certs.Hostnames(site.Domain, missing, net.LookupHost)
	for _, n := range missing {
		if system.Has(reach, n) {
			return nil
		}
	}
	return errors.New(strings.Join(missing, ", ") + " does not point to this server yet. Change its DNS first, then try again")
}

// ---- Site Doctor ---------------------------------------------------------------

// customerFixes are the repairs that only touch the website itself.
var customerFixes = map[string]bool{"check": true, "db-login": true, "plugin-off": true, "debug-on": true, "debug-off": true, "laravel-debug-off": true, "permalinks": true,
	"address": true, "maintenance": true, "php-preset": true, "permissions": true, "password": true}

// customerReport leaves out what is about the server.
func (a *App) customerReport(r DoctorReport) DoctorReport {
	checks := []DoctorCheck{}
	for _, c := range r.Checks {
		if c.Server {
			continue
		}
		c.Text, c.Detail = a.hidePaths(c.Text), a.hidePaths(c.Detail)
		fixes, dropped := []DoctorFix{}, false
		for _, f := range c.Fixes {
			f.Link = strings.Replace(f.Link, "/backups?site="+f.site(), "/site?domain="+f.site()+"&tab=backups", 1)
			if f.Link == "" && !customerFixes[f.Action] {
				dropped = true
				continue
			}
			fixes = append(fixes, f)
		}
		if dropped {
			c.Text += " Ask your hosting provider for help."
		}
		c.Fixes = fixes
		checks = append(checks, c)
	}
	r.Checks = checks
	return r
}

// site is the website that a link to its backups names.
func (f DoctorFix) site() string {
	if i := strings.Index(f.Link, "/backups?site="); i == 0 {
		return strings.TrimPrefix(f.Link, "/backups?site=")
	}
	return ""
}

// ---- Malware scan --------------------------------------------------------------

// customerScan runs the scan, or takes one of the files it found out of the
// website. Files are named by their place in the website, and only findings count.
func (a *App) customerScan(site Site, action, rel string) (string, error) {
	report, _ := a.loadScanReport(site.Domain)
	if action == "scan" {
		if report != nil {
			if when, err := time.Parse(time.RFC3339, report.When); err == nil && time.Since(when) < customerScanGap {
				return "", errors.New("the last scan was less than a minute ago")
			}
		}
		now, err := a.runSiteScan(site)
		if err == errScanBusy {
			return "", err
		}
		if err != nil || now.Failed != "" {
			return "", errors.New("the files of the website could not be read. Ask your hosting provider")
		}
		return now.words(), nil
	}
	abs := ""
	if report != nil {
		for _, f := range report.Findings {
			if f.Path == rel {
				abs = filepath.Join(site.Root, filepath.FromSlash(f.Path))
			}
		}
	}
	if abs == "" || !a.canMutateWebPath(abs) {
		return "", errors.New("this file is not in the last scan. Scan again")
	}
	known := abs
	for _, f := range report.Findings {
		if f.Path == rel {
			known = f.AbsPath
		}
	}
	switch action {
	case "quarantine":
		info, err := os.Lstat(abs)
		if err != nil {
			return "", errors.New("this file no longer exists. Scan again")
		}
		if info.Size()+folderSize(a.quarantinePath(site.Domain)) > maxQuarantine {
			return "", errors.New("there is no room to keep more files aside. Download the file if you need it, then delete it")
		}
		if _, err := a.quarantineFile(site.Domain, abs); err != nil {
			return "", a.customerError(err)
		}
		a.removeFinding(site.Domain, known)
		return rel + " was taken out of the website. Your hosting provider can put it back.", nil
	case "delete":
		var err error
		if e := siteuser.AsFileOwner(abs, func() { err = os.Remove(abs) }); e != nil {
			err = e
		}
		if err != nil {
			return "", a.customerError(err)
		}
		a.removeFinding(site.Domain, known)
		return rel + " was deleted.", nil
	}
	return "", errUnknownAction
}

// ---- Backups -------------------------------------------------------------------

// customerBackup finds a backup that a customer may have. A backup also holds the
// databases that the website's own settings name, and the customer writes those:
// one with a database of somebody else stays with the administrator.
func (a *App) customerBackup(site Site, name string) (string, error) {
	for _, b := range a.listBackups(site.Domain) {
		if b.Name != name {
			continue
		}
		zr, err := zip.OpenReader(b.Path)
		if err != nil {
			return "", errors.New("this backup cannot be read. Ask your hosting provider")
		}
		defer zr.Close()
		names := strings.Fields(readManifest(zr.File)["databases"])
		if len(names) == 0 {
			for _, f := range zr.File {
				if f.Name == "database.sql" {
					names = []string{""} // an old backup that does not say whose it is
				}
			}
		}
		for _, db := range names {
			if !a.ownsDatabase(site.Domain, db) || a.ownedElsewhere(site.Domain, db) {
				return "", errors.New("this backup holds a database that is not only this website's. Ask your hosting provider")
			}
		}
		return b.Path, nil
	}
	return "", errors.New("this backup no longer exists")
}

func (a *App) ownedElsewhere(domain, db string) bool {
	for _, s := range a.listSites() {
		if s.Domain != domain && a.ownsDatabase(s.Domain, db) {
			return true
		}
	}
	return false
}

func (a *App) customerDownload(w http.ResponseWriter, r *http.Request, c Customer) {
	q := r.URL.Query()
	domain := q.Get("site")
	site, err := a.toolSite(c, domain)
	path := ""
	if err == nil {
		path, err = a.customerBackup(site, q.Get("download"))
	}
	if err != nil {
		to := "/"
		if c.owns(domain) {
			to = "/site?domain=" + domain + "&tab=backups&output=" + queryEscape("Failed: "+err.Error())
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
		return
	}
	a.audit("customer.site.backup-download", "success", domain+" by "+c.Username)
	a.downloadBackup(w, r, site, filepath.Base(path))
}

// customerRestore puts the files of a backup back. A database is restored with
// the rights of root, so that stays with the administrator.
func (a *App) customerRestore(site Site, name string) error {
	path, err := a.customerBackup(site, name)
	if err == nil {
		err = a.roomFor(site.Domain, 0)
	}
	if err == nil {
		err = a.customerError(a.restoreBackup(site, path, "files"))
	}
	return err
}

// ---- Pages and forms -----------------------------------------------------------

// customerToolTab fills the pages of this file.
func (a *App) customerToolTab(r *http.Request, site Site, tab string, data map[string]any) {
	switch tab {
	case "nginx":
		a.webTab(r, site, data)
	case "sftp":
		a.filesTab(r, site, data)
	case "cloudflare":
		a.cfTab(r, site, true, data)
	case "domains":
		data["Aliases"], data["NoHTTPS"] = a.loadAliases(site.Domain), a.namesWithoutHTTPS(site)
	case "doctor":
		data["Presets"] = phpPresets
		_, data["HasWP"] = a.siteWP(site)
		if v, ok := a.cache.get("doctor:" + site.Domain); ok {
			data["Report"] = a.customerReport(v.(DoctorReport))
		}
	case "security":
		if report, err := a.loadScanReport(site.Domain); err == nil {
			data["Scan"] = report
		}
	}
}

// customerToolPost answers the forms of this file. ok is false for others.
func (a *App) customerToolPost(c Customer, site Site, path, action string, form url.Values) (tab, msg string, err error, ok bool) {
	switch {
	case path == "/site-action" && (action == "alias-add" || action == "alias-remove"):
		a.withConfigLock(func() {
			a.cache.invalidate("sites")
			now, found := a.customerSite(c, site.Domain)
			if !found {
				err = errors.New("the website was not found")
				return
			}
			msg, err = a.customerAlias(c, now, action, form.Get("alias"))
		})
		a.cache.invalidate("sites")
		return "domains", msg, err, true
	case path == "/site-action" && (action == "backend-apache" || action == "backend-nginx"):
		a.withConfigLock(func() {
			a.cache.invalidate("sites")
			if now, found := a.customerSite(c, site.Domain); found {
				msg, err = a.customerBackend(c, now, strings.TrimPrefix(action, "backend-"))
			} else {
				err = errors.New("the website was not found")
			}
		})
		a.cache.invalidate("sites")
		return "nginx", msg, err, true
	case path == "/security":
		msg, err = a.customerScan(site, action, form.Get("rel"))
		return "security", msg, err, true
	case path == "/backups" && action == "restore":
		err, more := a.customerRestore(site, form.Get("name")), ""
		if path, e := a.customerBackup(site, form.Get("name")); err == nil && e == nil {
			more = a.notInBackup(site, path)
		}
		return "backups", "The files of the backup are back" + more + ".", err, true
	}
	return "", "", nil, false
}
