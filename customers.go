package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Customer logins. A customer never reaches an admin handler: requireAuth sends
// every request of a customer session to customerPortal, which knows a short
// list of pages and actions and refuses the rest. A new admin page is therefore
// closed to customers without anybody having to remember it.
//
// File manager, WordPress and database tools are left out on purpose. They run
// as root on files that the site itself can change (symlinks, wp-config.php),
// so they need one Linux user per site before a customer may use them.

type Customer struct {
	Username     string   `json:"username"`
	PasswordHash string   `json:"passwordHash"`
	Sites        []string `json:"sites"`
	Created      string   `json:"created"`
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
	return writeFileAtomic(a.customersPath(), data, 0600)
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
			kept := []string{}
			for _, d := range list[i].Sites {
				if d != domain {
					kept = append(kept, d)
				}
			}
			list[i].Sites = kept
		}
		return list, nil
	})
	if err != nil {
		a.audit("customer.site-removed", "failure", domain+": "+err.Error())
	}
}

// customerTag ties a session to the current password: changing the password
// signs the customer out everywhere.
func (a *App) customerTag(c Customer) string {
	return customerSessionTag + a.sign("customer:" + c.Username + ":" + c.PasswordHash)[:32]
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
		if password == "" {
			msg := "Websites saved for " + name + "."
			if action == "delete" {
				msg = name + " can no longer sign in. The websites are kept."
			}
			http.Redirect(w, r, "/customers?output="+queryEscape(msg), http.StatusSeeOther)
			return
		}
		// Shown once, on this page only: never in an address or a log.
		data["NewUser"], data["NewPass"], data["Host"] = name, password, r.Host
	}
	list, err := a.readCustomers()
	if err != nil {
		data["Error"] = err.Error()
	}
	data["Customers"] = list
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
		sites, err := a.pickedSites(r)
		if err != nil {
			return "", err
		}
		password = randomToken()[:20]
		hash, err := hashPassword(password)
		if err != nil {
			return "", err
		}
		return password, a.updateCustomers(func(list []Customer) ([]Customer, error) {
			for _, c := range list {
				if c.Username == name {
					return nil, errors.New(name + " already exists")
				}
			}
			return append(list, Customer{Username: name, PasswordHash: hash, Sites: sites, Created: time.Now().Format("2006-01-02")}), nil
		})
	case "sites":
		sites, err := a.pickedSites(r)
		if err != nil {
			return "", err
		}
		return "", a.editCustomer(name, func(c *Customer) error { c.Sites = sites; return nil })
	case "password":
		password = randomToken()[:20]
		hash, err := hashPassword(password)
		if err != nil {
			return "", err
		}
		return password, a.editCustomer(name, func(c *Customer) error { c.PasswordHash = hash; return nil })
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

func (a *App) pickedSites(r *http.Request) ([]string, error) {
	_ = r.ParseForm()
	sites := []string{}
	for _, d := range r.Form["site"] {
		if _, ok := a.findSite(d); !ok {
			return nil, errors.New("there is no website called " + d)
		}
		sites = append(sites, d)
	}
	if len(sites) == 0 {
		return nil, errors.New("choose at least one website")
	}
	return sites, nil
}

// SiteHealth feeds the overview of one website.
type SiteHealth struct {
	LastBackup string // "" when there is none
	BackupOld  bool   // none, or older than eight days
	CertDays   int
	HasCert    bool
}

func (a *App) siteHealth(site Site) SiteHealth {
	h := SiteHealth{BackupOld: true}
	if list := a.listBackups(site.Domain); len(list) > 0 {
		h.LastBackup = list[0].Created
		if t, err := time.ParseInLocation("2006-01-02 15:04", list[0].Created, time.Local); err == nil {
			h.BackupOld = time.Since(t) > 8*24*time.Hour
			h.LastBackup = t.Format("Jan 2, 15:04")
		}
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

func (a *App) renderCustomer(w http.ResponseWriter, c Customer, view string, data map[string]any) {
	own := []Site{}
	for _, s := range a.listSites() {
		if c.owns(s.Domain) {
			own = append(own, s)
		}
	}
	data["View"], data["Customer"], data["PaletteSites"], data["Sites"] = view, c.Username, own, own
	if err := a.writePage(w, data); err != nil {
		http.Error(w, "This page could not be shown.", http.StatusInternalServerError)
	}
}

// customerPortal is everything a customer can reach.
func (a *App) customerPortal(w http.ResponseWriter, r *http.Request, c Customer) {
	output := r.URL.Query().Get("output")
	if r.Method == http.MethodPost {
		a.customerPost(w, r, c)
		return
	}
	switch r.URL.Path {
	case "/":
		a.renderCustomer(w, c, "c-home", map[string]any{"Title": "Your websites", "Output": output})
	case "/account":
		a.renderCustomer(w, c, "c-account", map[string]any{"Title": "Password", "Output": output, "Min": customerMinPass})
	case "/site":
		site, ok := a.customerSite(c, r.URL.Query().Get("domain"))
		if !ok {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		tab := r.URL.Query().Get("tab")
		data := map[string]any{"Title": site.Domain, "Site": site, "Output": output}
		switch tab {
		case "ssl":
			data["Ready"] = letsEncryptAccount()
			if res := sslResultFor(site.Domain); res != nil {
				shown := *res
				shown.Log = "" // names other parts of the server
				data["SSLResult"] = &shown
			}
			data["Health"] = a.siteHealth(site)
		case "backups":
			data["Backups"] = a.listBackups(site.Domain)
			data["Policy"] = a.backupPolicy(site.Domain)
		case "analytics":
			data["Analytics"] = a.siteAnalytics(site.Domain, 7)
		case "cache", "usage", "logs":
		default:
			tab = "overview"
			health := a.siteHealth(site)
			data["Health"], data["Summary"] = health, summarize(site, health, a.siteAnswer(site))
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
	case "/api/job":
		a.apiJob(w, r) // the id is a random secret known only to who started it
	default:
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func (a *App) customerPost(w http.ResponseWriter, r *http.Request, c Customer) {
	action := r.FormValue("action")
	if r.URL.Path == "/account" {
		a.customerPassword(w, r, c)
		return
	}
	site, ok := a.customerSite(c, r.FormValue("domain"))
	if !ok {
		http.Error(w, "This website is not in your account.", http.StatusForbidden)
		return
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
	switch r.URL.Path + " " + action {
	case "/site-action cache-on", "/site-action cache-off", "/site-action refresh-vhost":
		defer a.lockConfig()()
		a.cache.invalidate("sites")
		if site, ok = a.customerSite(c, site.Domain); !ok || !site.Enabled {
			http.Error(w, "This website is not available.", http.StatusForbidden)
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
			err = errors.New("the cache was not cleared. Ask your hosting provider for help")
		} else {
			msg = "Cache cleared."
		}
		finish("cache", msg, err)
	case "/ssl issue":
		if site.SSL {
			finish("ssl", "HTTPS is already on.", nil) // repeats use up Let's Encrypt's limit
			return
		}
		if !letsEncryptAccount() {
			finish("ssl", "", errors.New("your hosting provider has to set up HTTPS on this server first"))
			return
		}
		// Every refusal counts towards a limit that all websites here share.
		if last := sslResultFor(site.Domain); last != nil && !last.OK && time.Since(last.When) < customerCertGap {
			finish("ssl", "", errors.New("the last try failed a moment ago. Fix what it says, wait 15 minutes, then try again"))
			return
		}
		var res SSLResult
		a.withConfigLock(func() { res = a.issueCert(site.Domain, "") })
		a.cache.invalidate("certs", "sites")
		setSSLResult(res)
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
