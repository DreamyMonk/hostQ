package panel

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// The website tools of a customer: files, databases, WordPress, PHP and
// scheduled tasks. They work only on a website that has its own Linux user, and
// with the rights of that user, so a customer can never do more than the
// website's own code already can.

type customerKey struct{}

// customerOf returns the customer whose request this is.
func customerOf(r *http.Request) (Customer, bool) {
	c, ok := r.Context().Value(customerKey{}).(Customer)
	return c, ok
}

// page shows a page that the administrator and customers share.
func (a *App) page(w http.ResponseWriter, r *http.Request, view string, data map[string]any) {
	if c, ok := customerOf(r); ok {
		a.renderCustomer(w, c, view, data)
		return
	}
	a.render(w, view, data)
}

var errNotReady = errors.New("this website is not ready for its tools yet. Ask your hosting provider")

// toolSite returns a website that this customer may use tools on.
func (a *App) toolSite(c Customer, domain string) (Site, error) {
	site, ok := a.customerSite(c, domain)
	if !ok || !c.Tools {
		return Site{}, errors.New("your account cannot do this")
	}
	m, _ := a.loadSiteMeta(domain)
	if !site.Enabled && !m.Paused {
		return Site{}, errors.New("this website is suspended. Ask your hosting provider")
	}
	if !a.ownUser(domain) {
		return Site{}, errNotReady
	}
	return site, nil
}

// ownUser reports whether a website runs as its own Linux user, both in its
// settings and on the disk.
func (a *App) ownUser(domain string) bool {
	m, ok := a.loadSiteMeta(domain)
	name := siteuser.Name(domain)
	return ok && m.User == name && siteuser.FolderRunsAs(siteFolder(a.cfg.WebRoot, domain), name)
}

// prepareTools gives websites their own user and closes the folders of the
// others. It returns what went wrong.
func (a *App) prepareTools(domains []string) (failed []string) {
	for _, d := range domains {
		a.withConfigLock(func() {
			a.cache.invalidate("sites")
			site, ok := a.findSite(d)
			if !ok || a.ownUser(d) {
				return
			}
			if err := a.separateSite(site); err != nil {
				failed = append(failed, d+": "+err.Error())
			}
		})
	}
	a.retunePHP()
	a.keepFoldersShut()
	return failed
}

func (a *App) anyTools() bool {
	list, _ := a.readCustomers()
	for _, c := range list {
		if c.Tools {
			return true
		}
	}
	return false
}

// keepFoldersShut closes every website folder for the users of other websites
// while a customer has tools. It returns the folders it must not touch, because
// another account of the server uses them.
func (a *App) keepFoldersShut() (open []string) {
	if !a.anyTools() {
		return nil
	}
	entries, _ := os.ReadDir(a.cfg.WebRoot)
	for _, e := range entries {
		if e.IsDir() || e.Type()&os.ModeSymlink != 0 {
			if !siteuser.ShutFolder(filepath.Join(a.cfg.WebRoot, e.Name())) {
				open = append(open, e.Name())
			}
		}
	}
	return open
}

// ---- Files -------------------------------------------------------------------

// ownPath checks a path that a customer sent. below refuses the website's top
// folder itself.
func (a *App) ownPath(domain, path string, below bool) (string, error) {
	p := webPath(path)
	if p != "/"+domain && !strings.HasPrefix(p, "/"+domain+"/") || below && p == "/"+domain {
		return "", errors.New("this is outside your website")
	}
	top, err := filepath.EvalSymlinks(siteFolder(a.cfg.WebRoot, domain))
	if err != nil {
		return "", errors.New("the website folder was not found")
	}
	// Deleting or renaming a link does not follow it, so the folder it is in counts.
	check := a.safeWebPath(p)
	if below {
		check = filepath.Dir(check)
	}
	for ; ; check = filepath.Dir(check) {
		if real, err := filepath.EvalSymlinks(check); err == nil {
			if real != top && !strings.HasPrefix(real, top+string(os.PathSeparator)) {
				return "", errors.New("this link leads out of your website")
			}
			return p, nil
		}
		if filepath.Dir(check) == check {
			return "", errors.New("this is outside your website")
		}
	}
}

func pathDomain(p string) string {
	return strings.SplitN(strings.Trim(webPath(p), "/"), "/", 2)[0]
}

// treeSize measures files and folders without following links.
var treeSize = func(path string) int64 {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, _ := exec.CommandContext(ctx, "du", "-sk", path).Output()
	f := strings.Fields(string(out))
	if len(f) == 0 {
		return 0
	}
	kb, _ := strconv.ParseInt(f[0], 10, 64)
	return kb * 1024
}

// customerFiles lets a customer use the file manager inside one own website.
func (a *App) customerFiles(w http.ResponseWriter, r *http.Request, c Customer) {
	refuse := func(err error) {
		if r.Method == http.MethodPost || r.URL.Path == "/api/dirs" {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		http.Redirect(w, r, "/?output="+queryEscape(err.Error()), http.StatusSeeOther)
	}
	upload := strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data")
	if r.Method == http.MethodPost && r.URL.Path == "/api/dirs" {
		refuse(errors.New("your account cannot do this"))
		return
	}
	// Nothing of an upload is read before it is known whose it is and how much
	// room is left.
	q := r.URL.Query()
	path := q.Get("path")
	if r.Method == http.MethodPost && !upload {
		r.Body = http.MaxBytesReader(w, r.Body, 4*fileEditMaxBytes)
		if err := r.ParseForm(); err != nil {
			refuse(errors.New("this form is too large"))
			return
		}
		path = r.FormValue("path")
	}
	download := strings.TrimSpace(q.Get("download"))
	if path == "" && download != "" {
		path = webPath(filepath.Dir(webPath(download)))
	}
	domain := pathDomain(path)
	site, err := a.toolSite(c, domain)
	if err != nil {
		refuse(err)
		return
	}
	own := func(p string, below bool) {
		if err == nil {
			_, err = a.ownPath(site.Domain, p, below)
		}
	}
	own(path, r.URL.Path == "/file-edit")
	if download != "" && r.URL.Path == "/files" {
		own(download, true)
	}
	if err != nil {
		refuse(err)
		return
	}
	switch {
	case r.URL.Path == "/api/dirs":
		a.apiDirs(w, r)
	case r.URL.Path == "/file-edit" && r.Method == http.MethodPost:
		if err := a.roomFor(site.Domain, int64(len(r.FormValue("content")))); err != nil {
			w.Header().Set(resultHeader, "failed")
			http.Redirect(w, r, "/file-edit?path="+url.QueryEscape(path)+"&output="+queryEscape("Failed: "+err.Error()), http.StatusSeeOther)
			return
		}
		a.fileEditSave(w, r)
	case r.URL.Path == "/file-edit":
		a.fileEdit(w, r)
	case r.Method != http.MethodPost:
		a.files(w, r)
	case upload:
		a.customerUpload(w, r, site, path)
	default:
		if err := a.customerFileForm(r, site); err != nil {
			w.Header().Set(resultHeader, "failed")
			http.Redirect(w, r, "/files?path="+url.QueryEscape(webPath(path))+"&output="+queryEscape("Failed: "+err.Error()), http.StatusSeeOther)
			return
		}
		a.fileAction(w, r)
	}
}

// customerFileForm checks every path in a form of the file manager.
func (a *App) customerFileForm(r *http.Request, site Site) error {
	action, copied := r.PostForm.Get("action"), int64(0)
	copies := action == "copy" || action == "bulk-copy"
	for _, t := range r.PostForm["target"] {
		p, err := a.ownPath(site.Domain, t, true)
		if err != nil {
			return err
		}
		if copies {
			copied += treeSize(a.safeWebPath(p))
		}
	}
	switch action {
	case "mkdir", "touch", "delete", "chmod", "writable", "bulk-writable", "bulk-delete", "bulk-chmod":
	case "rename":
		if strings.ContainsAny(r.PostForm.Get("dest"), `/\`) {
			return errors.New("a name cannot contain a slash")
		}
	case "move", "copy", "bulk-move", "bulk-copy":
		if _, err := a.ownPath(site.Domain, r.PostForm.Get("dest"), !strings.HasPrefix(action, "bulk-")); err != nil {
			return err
		}
	default:
		return errors.New("your account cannot do this")
	}
	if copies || action == "touch" || action == "mkdir" {
		return a.roomFor(site.Domain, copied)
	}
	return nil
}

func (a *App) customerUpload(w http.ResponseWriter, r *http.Request, site Site, path string) {
	back := func(err error) {
		w.Header().Set(resultHeader, "failed")
		http.Redirect(w, r, "/files?path="+url.QueryEscape(webPath(path))+"&output="+queryEscape("Failed: "+err.Error()), http.StatusSeeOther)
	}
	if err := a.roomFor(site.Domain, system.Max(r.ContentLength, 0)); err != nil {
		back(err)
		return
	}
	if left, err := a.diskLeft(site.Domain); err != nil {
		back(err)
		return
	} else if left >= 0 {
		r.Body = http.MaxBytesReader(w, r.Body, left)
	}
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		back(errors.New("the upload was cut off. It may be larger than the space that is left"))
		return
	}
	// This request is a copy, so the server does not clean up after it.
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	r.Form = url.Values{"path": {path}}
	a.fileUpload(w, r)
}

// ---- New websites ------------------------------------------------------------

// checkCustomerName refuses names that would let a customer stand in for another
// website, or get at what an earlier one left behind.
func (a *App) checkCustomerName(c Customer, domain string) error {
	if a.nameTaken(c, domain) {
		return errNameTaken
	}
	for _, s := range a.listSites() {
		if dbPrefixForSite(s.Domain) == dbPrefixForSite(domain) {
			return errNameTaken
		}
	}
	left := errors.New("files, a backup or a database of an earlier website with this name are still here. Ask your hosting provider")
	if system.PathTaken(siteFolder(a.cfg.WebRoot, domain)) || len(a.listBackups(domain)) > 0 {
		return left
	}
	names, err := databaseNames()
	if err != nil {
		return nil // no database server, so no database either
	}
	prefix := dbPrefixForSite(domain)
	for _, n := range names {
		if n == prefix || strings.HasPrefix(n, prefix+"_") {
			return left
		}
	}
	return nil
}

func (c Customer) SitesLeft() int {
	if n := c.MaxSites - len(c.Made); c.Tools && n > 0 {
		return n
	}
	return 0
}

// customerAddSite makes a website for a customer, with its own user from the
// start.
func (a *App) customerAddSite(c Customer, r *http.Request) (domain, note string, err error) {
	domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(r.FormValue("domain"))), "www.")
	if !domainRe.MatchString(domain) {
		return "", "", errors.New("that is not a domain name. It looks like example.com")
	}
	wp := WPInstallParams{Domain: domain, Title: strings.TrimSpace(r.FormValue("wp_title")), AdminUser: safeName(r.FormValue("wp_user")),
		AdminPass: strings.TrimSpace(r.FormValue("wp_pass")), AdminEmail: strings.TrimSpace(r.FormValue("wp_email"))}
	wantWP := r.FormValue("mode") == "wordpress"
	if wantWP {
		if err := checkWPInput(&wp); err != nil {
			return "", "", err
		}
	}
	wantLaravel, wantApp, php := r.FormValue("mode") == "laravel", "", a.emptySitePHP()
	if r.FormValue("mode") == "static" {
		php = noPHP
	}
	if run, ok := a.appRuntime(r.FormValue("mode")); ok && c.Apps {
		wantApp = run.Kind
	}
	if tool := map[bool]string{true: "wp"}[wantWP] + map[bool]string{true: "composer"}[wantLaravel]; tool != "" && missingProgram(tool) != "" {
		return "", "", errors.New(missingProgram(tool) + " is not installed on this server. Ask your administrator to enable it")
	}
	a.withConfigLock(func() {
		if err = a.checkNewSite(domain); err != nil {
			err = errors.New(domain + " is already in use on this server")
			return
		}
		if err = a.checkCustomerName(c, domain); err != nil {
			return
		}
		// Counted first, so that two clicks cannot make one website too many.
		err = a.editCustomer(c.Username, func(now *Customer) error {
			if now.SitesLeft() == 0 {
				return errors.New("your account has no more new websites left")
			}
			now.Made, now.Sites = append(now.Made, domain), append(now.Sites, domain)
			return nil
		})
		if err != nil {
			return
		}
		root := filepath.Join(siteFolder(a.cfg.WebRoot, domain), "htdocs")
		site := Site{Domain: domain, Root: root}
		if err = a.makeSiteFolder(root); err == nil {
			if e := siteuser.AsFileOwner(root, func() { err = writeBlankSite(root, domain) }); e != nil {
				err = e
			}
		}
		if err == nil {
			err = a.writeNginxSite(domain, root, false, php)
		}
		if err == nil {
			a.cache.invalidate("sites")
			err = a.separateSite(site)
		}
		if err != nil {
			a.audit("customer.site-create", "failure", domain+" by "+c.Username+": "+err.Error())
			_, _ = a.deleteSite(site)
			go func() { _ = a.emptyTrash() }()
			err = errors.New("the website was not made. Ask your hosting provider for help")
		}
	})
	if err != nil {
		return "", "", err
	}
	a.audit("customer.site-create", "success", domain+" by "+c.Username)
	note = domain + " is ready. Point its DNS to this server, then install HTTPS."
	if wantWP {
		installMu.Lock()
		defer installMu.Unlock()
		if out, e := a.installWordPress(wp); e != nil {
			log.Printf("WordPress for %s: %s", domain, out)
			note = "Failed: " + domain + " was made, but WordPress was not installed. Open WordPress on its page to try again."
		} else {
			note = domain + " is ready, with WordPress. Point its DNS to this server, then install HTTPS."
		}
	}
	if wantApp != "" {
		a.withConfigLock(func() {
			a.cache.invalidate("sites")
			site, _ := a.findSite(domain)
			_, err = a.turnIntoApp(site, wantApp)
		})
		if err == nil {
			err = a.appIsUp(domain)
		}
		note = domain + " is ready, with a small app. Point its DNS to this server, then install HTTPS."
		if err != nil {
			log.Printf("app for %s: %v", domain, err)
			note = "Failed: " + domain + " was made, but its app does not run. Open its overview to try again."
			err = nil
		}
	}
	if wantLaravel {
		a.cache.invalidate("sites")
		site, _ := a.findSite(domain)
		if _, e := a.appTool(r, site, true, "app-laravel"); e != nil {
			note = "Failed: " + domain + " was made, but Laravel was not installed. Try again on its overview, or ask your administrator."
		} else {
			note = domain + " is ready, with Laravel. Point its DNS to this server, then install HTTPS."
		}
	}
	return domain, note, nil
}

func checkWPInput(p *WPInstallParams) error {
	if p.Title == "" {
		p.Title = p.Domain
	}
	switch {
	case p.AdminUser == "":
		return errors.New("choose a username for WordPress")
	case len(p.AdminPass) < 10 || strings.ContainsAny(p.AdminPass, "\r\n"):
		return errors.New("the WordPress password needs at least 10 characters")
	case !strings.Contains(p.AdminEmail, "@"):
		return errors.New("type an email address for WordPress")
	}
	return nil
}

// readLimits reads the limits in the customer form. An empty field is no limit.
func readLimits(r *http.Request, c *Customer) error {
	num := func(field, what string, max float64) (float64, error) {
		v := strings.TrimSpace(strings.Replace(r.FormValue(field), ",", ".", 1))
		if v == "" {
			return 0, nil
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || !(n >= 0 && n <= max) {
			return 0, fmt.Errorf("%s must be a number from 0 to %.0f", what, max)
		}
		return n, nil
	}
	disk, err := num("disk_gb", "disk space", 100000)
	if err != nil {
		return err
	}
	traffic, err := num("traffic_gb", "traffic", 1000000)
	if err != nil {
		return err
	}
	sites, err := num("max_sites", "the number of new websites", 1000)
	if err != nil {
		return err
	}
	if traffic > 0 && traffic < 1 {
		traffic = 1
	}
	c.DiskMB, c.TrafficGB, c.MaxSites = int(disk*1024+0.5), int(traffic), int(sites)
	c.Apache = r.FormValue("apache") == "1"
	c.Apps = r.FormValue("apps") == "1"
	c.Tools = r.FormValue("tools") == "1" || c.MaxSites > 0 || c.Apache || c.Apps
	return nil
}
