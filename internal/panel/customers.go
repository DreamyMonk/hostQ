package panel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/cloudflare"
	"github.com/DreamyMonk/hostQ/internal/system"
	"golang.org/x/crypto/bcrypt"
)

// Customer logins. A customer never reaches an admin handler: requireAuth sends
// every request of a customer session to customerPortal, which knows a short
// list of pages and actions and refuses the rest. A new admin page is therefore
// closed to customers without anybody having to remember it.
//
// File manager, WordPress, PHP, tasks and databases need the Tools right, and a
// website with its own Linux user: see customertools.go.

type Customer struct {
	Username     string   `json:"username"`
	PasswordHash string   `json:"passwordHash"`
	TOTPSecret   string   `json:"totpSecret,omitempty"` // two-step login, see twostep.go
	Sites        []string `json:"sites"`
	Created      string   `json:"created"`
	// Tools: files, databases, WordPress, PHP and scheduled tasks.
	Tools bool `json:"tools,omitempty"`
	// Apache: may switch websites to Apache, whose .htaccess files are powerful.
	Apache bool `json:"apache,omitempty"`
	Apps   bool `json:"apps,omitempty"` // may turn websites into apps
	// Limits of each website; 0 is no limit. See limits.go.
	DiskMB    int `json:"diskMB,omitempty"`
	TrafficGB int `json:"trafficGB,omitempty"` // per calendar month
	// MaxSites is how many websites the customer may create; Made names them.
	MaxSites int      `json:"maxSites,omitempty"`
	Made     []string `json:"made,omitempty"`
}

// DiskGB is the disk limit as the form shows it.
func (c Customer) DiskGB() string {
	if c.DiskMB == 0 {
		return ""
	}
	return strconv.FormatFloat(float64(c.DiskMB)/1024, 'f', -1, 64)
}

const (
	customerSessionTag = "cust."
	customerMinPass    = 10
	customerBackupGap  = time.Hour
	customerCertGap    = 15 * time.Minute
)

var (
	customersMu    sync.Mutex
	customerNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)
)

func (c Customer) owns(domain string) bool {
	for _, d := range c.Sites {
		if d == domain && d != "" {
			return true
		}
	}
	return false
}

func (a *App) customersPath() string { return filepath.Join(a.cfg.DataDir, "customers.json") }

// readCustomers returns an error for a damaged file, so that saving never
// replaces accounts that could not be read.
func (a *App) readCustomers() ([]Customer, error) {
	data, err := os.ReadFile(a.customersPath())
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list []Customer
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, errors.New("customers.json is damaged: " + err.Error())
	}
	return list, nil
}

func (a *App) findCustomer(name string) (Customer, bool) {
	list, err := a.readCustomers()
	if err != nil {
		return Customer{}, false
	}
	for _, c := range list {
		if c.Username == name {
			return c, true
		}
	}
	return Customer{}, false
}

// updateCustomers changes the list under a lock and saves it.
func (a *App) updateCustomers(change func([]Customer) ([]Customer, error)) error {
	customersMu.Lock()
	defer customersMu.Unlock()
	list, err := a.readCustomers()
	if err != nil {
		return err
	}
	if list, err = change(list); err != nil {
		return err
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Username < list[j].Username })
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	return system.WriteFileAtomic(a.customersPath(), data, 0600)
}

func (a *App) editCustomer(name string, edit func(*Customer) error) error {
	return a.updateCustomers(func(list []Customer) ([]Customer, error) {
		for i := range list {
			if list[i].Username == name {
				return list, edit(&list[i])
			}
		}
		return nil, errors.New("there is no customer called " + name)
	})
}

// forgetCustomerSite takes a deleted website away from its customers, so that a
// later website with the same name does not become theirs.
func (a *App) forgetCustomerSite(domain string) {
	if list, err := a.readCustomers(); err != nil || len(list) == 0 {
		return
	}
	err := a.updateCustomers(func(list []Customer) ([]Customer, error) {
		for i := range list {
			list[i].Sites = without(list[i].Sites, domain)
			list[i].Made = without(list[i].Made, domain)
		}
		return list, nil
	})
	if err != nil {
		a.audit("customer.site-removed", "failure", domain+": "+err.Error())
	}
}

// customerTag ties a session to the current password and second step: changing
// one signs the customer out everywhere.
func (a *App) customerTag(c Customer) string {
	hash := c.PasswordHash
	if c.TOTPSecret != "" {
		hash += ":" + c.TOTPSecret
	}
	return customerSessionTag + a.sign("customer:" + c.Username + ":" + hash)[:32]
}

// sessionCustomer reads a session that verifySession has already accepted.
// isCustomer is true for every customer session, valid only while the account
// exists with the same password. An invalid one must never count as the admin.
func (a *App) sessionCustomer(r *http.Request) (c Customer, isCustomer, valid bool) {
	fields := sessionFields(r)
	if len(fields) < 3 || !strings.HasPrefix(fields[2], customerSessionTag) {
		return Customer{}, false, false
	}
	c, ok := a.findCustomer(fields[0])
	return c, true, ok && fields[2] == a.customerTag(c)
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	return string(hash), err
}

// customers serves the admin page /customers.
func (a *App) customers(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{"Title": "Customers", "Sites": a.listSites()}
	if r.Method == http.MethodPost {
		name := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
		action := r.FormValue("action")
		password, err := a.customerAction(action, name, r)
		if err != nil {
			a.audit("customer."+action, "failure", name)
			w.Header().Set(resultHeader, "failed")
			http.Redirect(w, r, "/customers?output="+queryEscape("Failed: "+err.Error()), http.StatusSeeOther)
			return
		}
		a.audit("customer."+action, "success", name)
		defer a.syncFileUsers()
		if password == "" {
			msg := "Saved for " + name + "."
			if action == "delete" {
				msg = name + " can no longer sign in. The websites are kept."
			} else if action == "2fa-off" {
				msg = "Two-step login is off for " + name + ". The password is enough now, until " + name + " sets it up again."
			} else if c, ok := a.findCustomer(name); ok && c.Tools {
				if failed := a.prepareTools(c.Sites); len(failed) > 0 {
					w.Header().Set(resultHeader, "failed")
					msg = "Saved, but these websites could not get their own user, so their tools stay closed: " + strings.Join(failed, "; ")
				}
			}
			http.Redirect(w, r, "/customers?output="+queryEscape(msg), http.StatusSeeOther)
			return
		}
		if c, ok := a.findCustomer(name); ok && c.Tools && action == "create" {
			if failed := a.prepareTools(c.Sites); len(failed) > 0 {
				data["Error"] = "The login works, but these websites could not get their own user, so their tools stay closed: " + strings.Join(failed, "; ")
			}
		}
		// Shown once, on this page only: never in an address or a log.
		data["NewUser"], data["NewPass"], data["Host"] = name, password, r.Host
	}
	list, err := a.readCustomers()
	if err != nil {
		data["Error"] = err.Error()
	}
	uses := map[string]SiteUse{}
	for _, c := range list {
		for _, d := range c.Sites {
			uses[d] = a.siteUse(d)
		}
		if c.Tools {
			data["Tools"] = true
		}
	}
	data["Customers"], data["Uses"] = list, uses
	if data["Tools"] != nil {
		data["OpenFolders"], data["Redis"] = a.keepFoldersShut(), unitActive(store().unit())
	}
	a.render(w, "customers", data)
}

func (a *App) customerAction(action, name string, r *http.Request) (password string, err error) {
	switch action {
	case "create":
		if !customerNameRe.MatchString(name) {
			return "", errors.New("a username has 2 to 32 characters: small letters, numbers, dots, dashes and underscores")
		}
		if acc, err := a.readAccount(); err != nil || strings.EqualFold(acc.Username, name) {
			return "", errors.New("that username belongs to the administrator")
		}
		made := Customer{Username: name, Created: time.Now().Format("2006-01-02")}
		if err := readLimits(r, &made); err != nil {
			return "", err
		}
		if made.Sites, err = a.pickedSites(r, true); err != nil {
			return "", err
		}
		password = randomToken()[:20]
		made.PasswordHash, err = hashPassword(password)
		if err != nil {
			return "", err
		}
		return password, a.updateCustomers(func(list []Customer) ([]Customer, error) {
			for _, c := range list {
				if c.Username == name {
					return nil, errors.New(name + " already exists")
				}
			}
			return append(list, made), nil
		})
	case "sites":
		return "", a.editCustomer(name, func(c *Customer) (err error) {
			if err = readLimits(r, c); err == nil {
				var picked []string
				if picked, err = a.pickedSites(r, c.MaxSites > 0); err == nil {
					c.Sites = keepOrder(c.Sites, picked)
				}
			}
			return err
		})
	case "password":
		password = randomToken()[:20]
		hash, err := hashPassword(password)
		if err != nil {
			return "", err
		}
		return password, a.editCustomer(name, func(c *Customer) error { c.PasswordHash = hash; return nil })
	case "2fa-off": // the way back in for a customer who lost the phone
		return "", a.editCustomer(name, func(c *Customer) error { c.TOTPSecret = ""; return nil })
	case "delete":
		return "", a.updateCustomers(func(list []Customer) ([]Customer, error) {
			for i, c := range list {
				if c.Username == name {
					return append(list[:i], list[i+1:]...), nil
				}
			}
			return nil, errors.New("there is no customer called " + name)
		})
	}
	return "", errors.New("unknown action")
}

// keepOrder returns the picked websites in the order the customer got them. New
// ones go last, so the start page of the customer stays the same.
func keepOrder(had, picked []string) []string {
	out := []string{}
	for _, list := range [][]string{had, picked} {
		for _, d := range list {
			if system.Has(picked, d) && !system.Has(out, d) {
				out = append(out, d)
			}
		}
	}
	return out
}

func (a *App) pickedSites(r *http.Request, none bool) ([]string, error) {
	_ = r.ParseForm()
	sites := []string{}
	for _, d := range r.Form["site"] {
		if _, ok := a.findSite(d); !ok {
			return nil, errors.New("there is no website called " + d)
		}
		sites = append(sites, d)
	}
	if len(sites) == 0 && !none {
		return nil, errors.New("choose at least one website, or let the customer create some")
	}
	return sites, nil
}

// SiteHealth feeds the overview of one website.
type SiteHealth struct {
	LastBackup string // "" when there is none
	BackupOld  bool   // none, or older than eight days
	CertDays   int
	HasCert    bool
	Paused     bool // offline because its traffic is used up
}

func (a *App) siteHealth(site Site) SiteHealth {
	h := SiteHealth{BackupOld: true}
	if list := a.listBackups(site.Domain); len(list) > 0 {
		last := list[0].Taken
		for _, b := range list {
			if b.Taken.After(last) {
				last = b.Taken
			}
		}
		h.BackupOld = time.Since(last) > 8*24*time.Hour
		h.LastBackup = last.Format("Jan 2, 15:04")
	}
	if site.SSL {
		for _, c := range a.listCertificates() {
			if c.Domain == site.Domain {
				h.HasCert, h.CertDays = true, c.Days
			}
		}
	}
	return h
}

// customerSite returns a website only when it exists and is this customer's.
func (a *App) customerSite(c Customer, domain string) (Site, bool) {
	if !c.owns(domain) {
		return Site{}, false
	}
	return a.findSite(domain)
}

// sitesOf lists the websites of a customer, the one they had first at the top.
func (a *App) sitesOf(c Customer) []Site {
	own := []Site{}
	for _, d := range c.Sites {
		if s, ok := a.findSite(d); ok {
			own = append(own, s)
		}
	}
	return own
}

func (a *App) renderCustomer(w http.ResponseWriter, c Customer, view string, data map[string]any) {
	own := a.sitesOf(c)
	data["Tools"], data["SitesLeft"] = c.Tools, c.SitesLeft()
	if c.Apps {
		data["AppKinds"] = a.appKinds()
	}
	data["View"], data["Customer"], data["PaletteSites"] = view, c.Username, own
	if view == "c-siteadd" {
		kinds, _ := data["AppKinds"].([]AppRuntime)
		data["Types"] = typeChoices(kinds, true)
	}
	if site, ok := data["Site"].(Site); ok {
		data["Kept"] = a.keptPages(site, true)
	}
	// The password and "Add website" pages keep the menu of the website that was
	// open before.
	if _, inSite := data["Site"].(Site); !inSite && len(own) > 0 {
		back, _ := data["Back"].(string)
		if !c.owns(back) {
			back = own[0].Domain
		}
		data["Back"] = back
	}
	if err := a.writePage(w, data); err != nil {
		http.Error(w, "This page could not be shown.", http.StatusInternalServerError)
	}
}

// customerPortal is everything a customer can reach.
func (a *App) customerPortal(w http.ResponseWriter, r *http.Request, c Customer) {
	r = r.WithContext(context.WithValue(r.Context(), customerKey{}, c))
	output, back := r.URL.Query().Get("output"), r.URL.Query().Get("site")
	switch p := r.URL.Path; {
	case p == "/files" || p == "/file-edit" || p == "/api/dirs":
		a.customerFiles(w, r, c)
		return
	case (p == "/phpmyadmin" || strings.HasPrefix(p, "/phpmyadmin/")) && a.pma != nil && a.mayUsePMA(c):
		a.pma(w, r)
		return
	case p == "/backups" && r.Method == http.MethodGet && r.URL.Query().Get("download") != "":
		a.customerDownload(w, r, c)
		return
	case r.Method == http.MethodPost:
		a.customerPost(w, r, c)
		return
	}
	switch r.URL.Path {
	case "/pma-login":
		a.customerPMA(w, r, c)
	case "/sites/add":
		if c.SitesLeft() == 0 {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		a.renderCustomer(w, c, "c-siteadd", map[string]any{"Title": "Add website", "Output": output, "Back": back})
	case "/":
		// The first website is the start page. There is no list of websites: the
		// one in the header is enough.
		if own := a.sitesOf(c); len(own) > 0 {
			to := "/site?domain=" + own[0].Domain
			if output != "" {
				to += "&output=" + queryEscape(output)
			}
			http.Redirect(w, r, to, http.StatusSeeOther)
			return
		}
		a.renderCustomer(w, c, "c-home", map[string]any{"Title": "Welcome", "Output": output})
	case "/account":
		data := map[string]any{"Title": "Password & Login", "Output": output, "Back": back, "Min": customerMinPass, "StepOn": c.TOTPSecret != ""}
		stepSetup(data, twoStepOf(c.Username), c.Username, r.Host)
		a.renderCustomer(w, c, "c-account", data)
	case "/site":
		site, ok := a.customerSite(c, r.URL.Query().Get("domain"))
		if !ok {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		tab := r.URL.Query().Get("tab")
		if tab == "app" && site.App == "" {
			tab = "type"
		}
		data := map[string]any{"Title": site.Domain, "Site": site, "Output": output, "Use": a.siteUse(site.Domain), "Customer": c.Username}
		_, toolErr := a.toolSite(c, site.Domain)
		data["ToolsOK"] = toolErr == nil
		switch tab {
		case "app", "git", "type", "database", "wordpress", "php", "cron", "domains", "doctor", "security", "nginx", "cloudflare", "sftp":
			if !c.Tools {
				http.Redirect(w, r, "/site?domain="+site.Domain, http.StatusSeeOther)
				return
			}
			if toolErr != nil {
				data["NotReady"] = toolErr.Error()
				break
			}
			addSecretNote(r, data)
			switch tab {
			case "app":
				a.appTab(site, data)
			case "git":
				a.gitTab(site, data)
			case "type":
				a.typeTab(r, site, data)
			case "database":
				data["Databases"], data["DBPrefix"], data["MaxDBs"] = a.customerDBs(site.Domain), dbPrefixForSite(site.Domain), maxSiteDBs
				data["PMA"] = pmaInstalled()
			case "wordpress":
				data["Part"] = r.URL.Query().Get("part")
				a.wpTab(site, data)
			case "php":
				a.phpTab(site, true, data)
			case "cron":
				a.cronTab(site, data)
			default:
				a.customerToolTab(r, site, tab, data)
			}
		case "ssl":
			data["Ready"] = letsEncryptAccount()
			if res := certs.ResultFor(site.Domain); res != nil {
				shown := *res
				shown.Log = "" // names other parts of the server
				data["SSLResult"] = &shown
			}
			data["Health"], data["NoHTTPS"] = a.siteHealth(site), a.namesWithoutHTTPS(site)
		case "backups":
			data["Backups"] = a.listBackups(site.Domain)
			data["Policy"] = a.backupPolicy(site.Domain)
		case "analytics":
			data["Analytics"] = a.siteAnalytics(site.Domain, 7)
		case "cache", "usage", "logs":
			if tab == "cache" {
				data["Smart"], data["Redis"] = a.smartUse(site), a.redisUse(site)
				data["WebP"], data["WebPCF"] = a.webpUse(site.Domain), a.loadCF(site.Domain).On()
			}
		default:
			tab = "overview"
			health := a.siteHealth(site)
			data["Health"], data["Summary"] = health, a.summary(site, health, toolErr == nil && c.Tools)
			if toolErr == nil {
				_, data["HasWP"] = a.siteWP(site)
				data["Blank"] = siteIsBlank(site.Root)
				a.typeTab(r, site, data)
			}
		}
		data["Tab"] = tab
		a.renderCustomer(w, c, "c-site", data)
	case "/api/metrics", "/api/site-logs":
		if _, ok := a.customerSite(c, r.URL.Query().Get("domain")); !ok {
			http.Error(w, "unknown site", http.StatusNotFound)
			return
		}
		if r.URL.Path == "/api/metrics" {
			a.apiMetrics(w, r)
			return
		}
		a.apiSiteLogs(w, r)
	case "/site-picture":
		a.sitePicture(w, r)
	case "/api/activity":
		a.apiActivity(w, r)
	case "/api/job":
		a.apiJob(w, r) // the id is a random secret known only to who started it
	default:
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func (a *App) customerPost(w http.ResponseWriter, r *http.Request, c Customer) {
	action := r.FormValue("action")
	if r.URL.Path == "/account" {
		if strings.HasPrefix(action, "2fa-") {
			a.customerTwoStep(w, r, c)
			return
		}
		a.customerPassword(w, r, c)
		return
	}
	if r.URL.Path == "/sites/add" && c.SitesLeft() > 0 {
		domain, note, err := a.customerAddSite(c, r)
		if err != nil {
			w.Header().Set(resultHeader, "failed")
			http.Redirect(w, r, "/sites/add?output="+queryEscape("Failed: "+err.Error()), http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/site?domain="+domain+"&output="+queryEscape(note), http.StatusSeeOther)
		return
	}
	site, ok := a.customerSite(c, r.FormValue("domain"))
	if !ok {
		http.Error(w, "This website is not in your account.", http.StatusForbidden)
		return
	}
	if needsTools(r.URL.Path, action) {
		if _, err := a.toolSite(c, site.Domain); err != nil {
			http.Error(w, "This is not possible: "+err.Error(), http.StatusForbidden)
			return
		}
		switch {
		case action == "wp-login":
			a.siteWPLogin(w, r, site)
			return
		case r.URL.Path == "/site-doctor":
			if !customerFixes[action] {
				http.Error(w, "Your account cannot do this.", http.StatusForbidden)
				return
			}
			a.doctorWork(w, r, site)
			return
		case r.URL.Path == "/site-tool":
			a.runSiteTool(w, r, site, true)
			return
		}
	}
	if !site.Enabled {
		http.Error(w, "This website is suspended. Ask your hosting provider.", http.StatusForbidden)
		return
	}
	who := site.Domain + " by " + c.Username
	finish := func(tab, okMsg string, err error) {
		status := "success"
		if err != nil {
			status, okMsg = "failure", "Failed: "+err.Error()
			w.Header().Set(resultHeader, "failed")
		}
		a.audit("customer.site."+action, status, who)
		http.Redirect(w, r, "/site?domain="+site.Domain+"&tab="+tab+"&output="+queryEscape(okMsg), http.StatusSeeOther)
	}
	if tab, msg, err, ok := a.customerToolPost(c, site, r.URL.Path, action, r.Form); ok {
		finish(tab, msg, err)
		return
	}
	switch r.URL.Path + " " + action {
	case "/site-action cache-on", "/site-action cache-off", "/site-action refresh-vhost":
		defer a.lockConfig()()
		a.cache.invalidate("sites")
		if site, ok = a.customerSite(c, site.Domain); !ok || !site.Enabled {
			http.Error(w, "This website is not available.", http.StatusForbidden)
			return
		}
		if err := cacheFits(site); action == "cache-on" && err != nil {
			finish("cache", "", err)
			return
		}
		tab, msg, cache := "cache", "Page cache is on.", true
		switch action {
		case "cache-off":
			msg, cache = "Page cache is off.", false
		case "refresh-vhost":
			tab, msg, cache = "logs", "Done. New errors will show up here.", site.Cache
		}
		err := a.writeNginxSite(site.Domain, site.Root, cache, site.PHPVersion)
		a.cache.invalidate("sites")
		if err != nil {
			a.audit("customer.site.nginx", "failure", who+": "+err.Error())
			err = errors.New("the setting was not changed. Ask your hosting provider for help")
		}
		finish(tab, msg, err)
	case "/site-action purge-cache":
		msg, err := a.purgeSiteCache(site)
		if err != nil {
			a.audit("customer.site.purge", "failure", who+": "+err.Error())
			var no *cloudflare.Error
			if !errors.As(err, &no) {
				err = errors.New("the cache was not cleared. Ask your hosting provider for help")
			}
		} else {
			msg = "Cache cleared."
		}
		finish("cache", msg, err)
	case "/ssl issue":
		if site.SSL {
			// Repeats use up Let's Encrypt's limit.
			if err := a.mayExtendCert(site); err != nil {
				finish("ssl", "", err)
				return
			}
		}
		if !letsEncryptAccount() {
			finish("ssl", "", errors.New("your hosting provider has to set up HTTPS on this server first"))
			return
		}
		// Every refusal counts towards a limit that all websites here share.
		if last := certs.ResultFor(site.Domain); last != nil && !last.OK && time.Since(last.When) < customerCertGap {
			finish("ssl", "", errors.New("the last try failed a moment ago. Fix what it says, wait 15 minutes, then try again"))
			return
		}
		if _, err := exec.LookPath("certbot"); err != nil {
			finish("ssl", "", errors.New("free certificates are not installed on this server. Ask your administrator to enable them"))
			return
		}
		var res certs.Result
		lookup := a.lookUpNames(site.Domain)
		res = a.issueCert(site.Domain, "", lookup)
		a.cache.invalidate("certs", "sites")
		certs.SetResult(res)
		status := "success"
		if !res.OK {
			status = "failure"
			w.Header().Set(resultHeader, "failed")
		}
		a.audit("customer.site.ssl", status, who)
		http.Redirect(w, r, "/site?domain="+site.Domain+"&tab=ssl", http.StatusSeeOther)
	case "/backups create":
		if !a.backupAllowed(site.Domain) {
			finish("backups", "", errors.New("a backup was made less than an hour ago"))
			return
		}
		path, err := a.createSiteBackup(site)
		if err != nil {
			a.audit("customer.site.backup", "failure", who+": "+err.Error())
			finish("backups", "", errors.New("the backup was not made. Ask your hosting provider for help"))
			return
		}
		if a.backupPolicy(site.Domain).Destination != "" {
			a.copyOffsite(site.Domain, path)
		}
		finish("backups", "Backup created.", nil)
	default:
		http.Error(w, "Your account cannot do this.", http.StatusForbidden)
	}
}

// backupAllowed keeps customers from filling the disk by pressing the button.
func (a *App) backupAllowed(domain string) bool {
	entries, _ := os.ReadDir(a.backupRoot(domain))
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) < customerBackupGap {
			return false
		}
	}
	return true
}

func (a *App) customerPassword(w http.ResponseWriter, r *http.Request, c Customer) {
	fail := func(msg string) {
		w.Header().Set(resultHeader, "failed")
		http.Redirect(w, r, "/account?output="+queryEscape("Failed: "+msg), http.StatusSeeOther)
	}
	current, next := r.FormValue("current"), r.FormValue("new")
	if bcrypt.CompareHashAndPassword([]byte(c.PasswordHash), []byte(current)) != nil {
		a.audit("customer.own-password", "failure", c.Username)
		fail("the current password is wrong")
		return
	}
	if len(next) < customerMinPass || len(next) > 72 {
		fail("the new password needs 10 to 72 characters")
		return
	}
	hash, err := hashPassword(next)
	if err == nil {
		err = a.editCustomer(c.Username, func(cc *Customer) error { cc.PasswordHash = hash; return nil })
	}
	if err != nil {
		fail("the password was not saved")
		return
	}
	a.audit("customer.own-password", "success", c.Username)
	// The old session ends with the old password.
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
