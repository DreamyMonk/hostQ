package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

func (a *App) wordpress(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.wordpressAction(w, r)
		return
	}
	if d := strings.TrimSpace(r.URL.Query().Get("manage")); d != "" { // the address of older versions
		http.Redirect(w, r, "/site?domain="+url.QueryEscape(d)+"&tab=wordpress", http.StatusSeeOther)
		return
	}
	a.render(w, "wordpress", map[string]any{
		"Title":    "WordPress",
		"Installs": a.listWordPress(),
		"Output":   r.URL.Query().Get("output"),
		"Site":     strings.TrimSpace(r.URL.Query().Get("site")),
	})
}

func (a *App) listWordPress() []WordPressInfo {
	installs := []WordPressInfo{}
	a.walkApps("wp-config.php", func(domain, root string) {
		if !system.FileExists(filepath.Join(root, "wp-load.php")) && !system.FileExists(filepath.Join(root, "wp-settings.php")) {
			return // a stray copy, not an install
		}
		installs = append(installs, WordPressInfo{
			Domain: domain, Path: root, Status: "installed",
			Version: wpValue(root, "core", "version"),
			SiteURL: wpValue(root, "option", "get", "siteurl"),
		})
	})
	sort.Slice(installs, func(i, j int) bool { return installs[i].Domain < installs[j].Domain })
	return installs
}

// walkApps finds apps below the web root by a file that each of them has.
func (a *App) walkApps(marker string, found func(domain, root string)) {
	_ = filepath.Walk(a.cfg.WebRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil {
			return nil
		}
		if info.IsDir() {
			// Large trees that never hold an app of their own.
			switch info.Name() {
			case "vendor", "node_modules", "wp-includes", "wp-content", ".git":
				return filepath.SkipDir
			}
			return nil
		}
		if info.Name() != marker || !info.Mode().IsRegular() {
			return nil
		}
		root := filepath.Dir(path)
		if rel, err := filepath.Rel(a.cfg.WebRoot, root); err == nil && rel != "." {
			found(strings.Split(rel, string(os.PathSeparator))[0], root)
		}
		return nil
	})
}

// wpCommand prepares WP-CLI. It loads the website's wp-config.php, so it runs
// as www-data like the website itself: a hacked site must not become root.
func wpCommand(timeout time.Duration, path string, args ...string) (*exec.Cmd, func(), bool) {
	full := append([]string{"--path=" + path, "--skip-themes", "--skip-plugins", "--no-color"}, args...)
	return webCommand(timeout, path, "wp", full...)
}

// wpForgetLinks makes WordPress build its link rules again on the next visit.
// "rewrite flush" would build them here, without the plugins and the theme, and
// the pages of a shop would be gone.
var wpForgetLinks = []string{"option", "update", "rewrite_rules", ""}

// wpExec runs WP-CLI for an action and returns everything it said.
func wpExec(path string, args ...string) (string, error) { return wpSecret(path, "", "", args...) }

// wpSecret is wpExec with one more option whose value nobody else may see. On
// the command line every website of the server could read it, so WP-CLI asks for
// it and gets it through standard input. Its answer can repeat the value.
func wpSecret(path, option, secret string, args ...string) (string, error) {
	if option != "" {
		args = append(args, "--prompt="+option)
	}
	cmd, cancel, ok := wpCommand(10*time.Minute, path, args...)
	defer cancel()
	if !ok {
		return "", siteuser.ErrNoWebUser
	}
	if option != "" {
		if secret == "" || strings.ContainsAny(secret, "\r\n") {
			return "", errors.New("a password must be one line")
		}
		cmd.Stdin = strings.NewReader(secret + "\n")
	}
	out, err := siteOutput(cmd, true)
	text := strings.TrimSpace(string(out))
	if secret != "" {
		text = strings.ReplaceAll(text, secret, "[hidden]")
	}
	if low := strings.ToLower(text); err != nil && (strings.Contains(low, "permission denied") || strings.Contains(low, "could not create") || strings.Contains(low, "not writable") || strings.Contains(low, "could not copy")) {
		text += "\nSome files of this website do not belong to it. Use Fix permissions on the website, then try again."
	}
	return text, err
}

// wpRun is wpExec for logs shown after an action, without PHP's warnings.
func wpRun(path string, args ...string) string {
	out, err := wpExec(path, args...)
	if out == "" && err != nil {
		return err.Error()
	}
	return cleanWPOutput(out)
}

// wpValue runs wp-cli capturing stdout only and returns it trimmed. Stderr
// noise (PHP warnings like "Cannot load Zend OPcache") is discarded so the
// result is safe to display inline as a value.
func wpValue(path string, args ...string) string {
	cmd, cancel, ok := wpCommand(20*time.Second, path, args...)
	defer cancel()
	if !ok {
		return ""
	}
	out, _ := siteOutput(cmd, false)
	return strings.TrimSpace(cleanWPOutput(string(out)))
}

// cleanWPOutput drops the PHP/Zend warning + notice lines that some hosts
// emit on every CLI invocation. They pollute version checks and search-replace
// previews; nobody wants to see them in the panel.
func cleanWPOutput(s string) string {
	lines := strings.Split(s, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		l := strings.TrimSpace(line)
		if l == "" {
			continue
		}
		low := strings.ToLower(l)
		if strings.HasPrefix(low, "php warning") ||
			strings.HasPrefix(low, "php notice") ||
			strings.HasPrefix(low, "php deprecated") ||
			strings.HasPrefix(low, "warning:") ||
			strings.HasPrefix(low, "notice:") ||
			strings.HasPrefix(low, "deprecated:") ||
			strings.HasPrefix(low, "cannot load") ||
			strings.HasPrefix(low, "stack trace:") ||
			strings.HasPrefix(low, "#") && strings.Contains(low, "include(") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func (a *App) listWPUsers(path string) []WordPressUser {
	out := wpValue(path, "user", "list", "--fields=ID,user_login,user_email,roles", "--format=json")
	var rows []struct {
		ID    json.Number `json:"ID"`
		Login string      `json:"user_login"`
		Email string      `json:"user_email"`
		Roles string      `json:"roles"`
	}
	users := []WordPressUser{}
	if i := strings.Index(out, "["); i >= 0 {
		_ = json.Unmarshal([]byte(out[i:]), &rows)
	}
	for _, u := range rows {
		users = append(users, WordPressUser{ID: u.ID.String(), Login: u.Login, Email: u.Email, Roles: u.Roles})
	}
	return users
}

func (a *App) wordpressAction(w http.ResponseWriter, r *http.Request) {
	action := r.FormValue("action")
	if action == "install" || action == "" {
		a.wordpressInstall(w, r)
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.FormValue("domain")))
	if !domainRe.MatchString(domain) {
		http.Redirect(w, r, "/wordpress?output="+queryEscape("Invalid domain"), http.StatusSeeOther)
		return
	}
	// Locate install path
	site, ok := a.findSite(domain)
	root := ""
	if wp, found := a.siteWP(site); ok && found {
		root = wp // perhaps a folder of the website, such as blog
	} else if ok {
		root = site.Root
	} else {
		root = filepath.Join(a.cfg.WebRoot, domain, "htdocs")
	}
	if _, err := os.Stat(filepath.Join(root, "wp-config.php")); err != nil {
		http.Redirect(w, r, "/wordpress?output="+queryEscape("No WordPress install at "+root), http.StatusSeeOther)
		return
	}

	output := ""
	auditTag := "wordpress." + action
	auditStatus := "success"
	redirect := "/site?domain=" + domain + "&tab=wordpress&"
	switch action {
	case "delete":
		if !typedName(r, domain) {
			output, auditStatus = "Failed: "+errTypeName.Error(), "failure"
			break
		}
		// Remove WP files + drop the matching database. Keep nginx vhost.
		if !a.canMutateWebPath(root) {
			output = "Refusing to delete: path not under web root."
			auditStatus = "failure"
			break
		}
		// The database is the one wp-config.php names, and only if it is this
		// website's: the file is the website's and could name any database.
		config, _ := a.readSmall(filepath.Join(root, "wp-config.php"))
		dbNote := " Its database was kept: delete it on the Databases page if nothing else uses it."
		if m := wpConfigDBRe.FindSubmatch(config); m != nil && ok {
			for _, db := range a.listDatabasesForSite(domain) {
				if db.Name != string(m[1]) {
					continue
				}
				if other := a.sharedWith(domain, db.Name); other != "" {
					dbNote = " Its database " + db.Name + " was kept, because " + other + " uses it too."
				} else if !a.ownsDatabase(domain, db.Name) {
					continue // only named in wp-config.php, not made by hostQ
				} else if err := a.dropDatabase(db.Name); err != nil {
					auditStatus = "failure"
					dbNote = " Its database was not deleted: " + err.Error()
				} else {
					dbNote = " Database " + db.Name + " was deleted."
				}
			}
		}
		// Only the contents go. The folder stays, so the site can be reused.
		var err error
		if e := siteuser.AsFileOwner(root, func() {
			var entries []os.DirEntry
			entries, err = os.ReadDir(root)
			for _, entry := range entries {
				if e := os.RemoveAll(filepath.Join(root, entry.Name())); err == nil {
					err = e
				}
			}
		}); e != nil {
			err = e
		}
		output = "WordPress was removed from " + root + "." + dbNote
		if err != nil {
			auditStatus = "failure"
			output = "Failed: not every file could be deleted: " + err.Error() + "." + dbNote
		}
		redirect = "/site?domain=" + domain + "&"
	default:
		output = "Unknown action: " + action
		auditStatus = "failure"
	}

	a.audit(auditTag, auditStatus, domain)
	if auditStatus == "failure" {
		w.Header().Set(resultHeader, "failed")
	}
	http.Redirect(w, r, redirect+"output="+queryEscape(output), http.StatusSeeOther)
}

// WPInstallParams collects everything installWordPress needs. Exposed as a
// struct so the "one-click WordPress" path on Site → Add can reuse the exact
// same install logic the WordPress page uses.
type WPInstallParams struct {
	Domain     string
	Root       string // docroot; defaults to <WebRoot>/<Domain>/htdocs
	Title      string
	AdminUser  string
	AdminPass  string
	AdminEmail string
}

// installWordPress provisions the DB, runs wp-cli, rewrites the vhost, and
// fixes file ownership. Returns the combined log so the caller can surface it.
func (a *App) installWordPress(p WPInstallParams) (string, error) {
	if !domainRe.MatchString(p.Domain) || p.Title == "" || p.AdminUser == "" || p.AdminPass == "" || !strings.Contains(p.AdminEmail, "@") {
		return "Invalid WordPress install input", fmt.Errorf("invalid input")
	}
	fail := func(what string, err error) (string, error) {
		a.audit("wordpress.install", "failure", p.Domain)
		return what + ": " + err.Error(), err
	}
	// An existing website keeps its folder and PHP version.
	php, scheme := a.newSitePHP(), "http"
	a.cache.invalidate("sites")
	site, existed := a.findSite(p.Domain)
	if !existed {
		if err := a.checkNewSite(p.Domain); err != nil {
			return fail("WordPress was not installed", err)
		}
	} else {
		if site.App != "" {
			return fail("WordPress was not installed", errors.New("this website is an app"))
		}
		p.Root = site.Root
		if !site.NoPHP {
			php = site.PHPVersion
		} else if len(installedPHP()) == 0 {
			return fail("WordPress was not installed", errors.New("WordPress needs PHP. Install a version on the Services page first"))
		}
		if site.SSL {
			scheme = "https"
		}
	}
	if p.Root == "" {
		p.Root = filepath.Join(a.cfg.WebRoot, p.Domain, "htdocs")
	}
	if !a.canMutateWebPath(p.Root) {
		return fail("WordPress was not installed", errors.New("the website folder is outside the web root"))
	}
	if system.PathTaken(filepath.Join(p.Root, "wp-config.php")) {
		return fail("WordPress was not installed", errors.New("this website already has WordPress"))
	}
	// WP-CLI runs as the website's user, so the folder has to be the website's.
	if err := a.ownSiteFolder(p.Root); err != nil {
		return fail("WordPress was not installed", err)
	}
	dbName, dbUser, dbPass, err := a.newSiteDatabase(p.Domain)
	if err != nil {
		return fail("Database setup failed", err)
	}
	logs := []string{"Database ready: " + dbName}
	steps := []struct {
		what, option, secret string
		args                 []string
	}{
		{"Download WordPress", "", "", []string{"core", "download", "--force"}},
		{"Write wp-config.php", "dbpass", dbPass, []string{"config", "create", "--dbname=" + dbName, "--dbuser=" + dbUser, "--dbhost=localhost", "--force"}},
		{"Install WordPress", "admin_password", p.AdminPass, []string{"core", "install", "--url=" + scheme + "://" + p.Domain, "--title=" + p.Title, "--admin_user=" + p.AdminUser, "--admin_email=" + p.AdminEmail, "--skip-email"}},
	}
	for _, step := range steps {
		out, err := wpSecret(p.Root, step.option, step.secret, step.args...)
		logs = append(logs, step.what, cleanWPOutput(out))
		if err != nil {
			_, _ = fail(step.what, err)
			// Nothing uses the new database yet, and without wp-config.php the
			// install can simply be repeated.
			_ = siteuser.AsFileOwner(p.Root, func() { _ = os.Remove(filepath.Join(p.Root, "wp-config.php")) })
			_ = a.dropDatabase(dbName)
			return strings.Join(append(logs, "Failed: "+err.Error()), "\n"), err
		}
	}
	defer a.lockConfig()()
	a.cache.invalidate("sites")
	if now, ok := a.findSite(p.Domain); ok {
		php = now.PHPVersion // changed during the install
	} else if existed {
		return fail("WordPress was not installed", errors.New("the website was deleted meanwhile"))
	}
	if err := a.publishWordPress(p.Domain, p.Root, php); err != nil {
		return fail("WordPress is installed, but Nginx did not accept the website", err)
	}
	if !existed {
		if warning := a.separateNew(p.Domain); warning != "" {
			logs = append(logs, "Warning:"+warning)
		}
	}
	a.closeSecrets(p.Domain)
	a.cache.invalidate("sites")
	if now, ok := a.findSite(p.Domain); ok && now.Cache {
		if err := a.setSmart(now, true); err != nil {
			logs = append(logs, "Warning: no smart clearing: "+err.Error())
		}
	}
	if site.Cache { // the page from before must not stay
		if _, err := a.purgeSiteCache(site); err != nil {
			logs = append(logs, "Warning: "+err.Error())
		}
	}
	a.audit("wordpress.install", "success", p.Domain)
	logs = append(logs, "WordPress installed for "+p.Domain)
	return strings.Join(logs, "\n"), nil
}

// publishWordPress turns the page cache on for a new WordPress: without it a small
// server makes about ten pages a second, with it thousands. A page is kept for
// one minute only, so that people soon see what they changed. The caller holds
// lockConfig.
func (a *App) publishWordPress(domain, root, php string) error {
	m, _ := a.loadSiteMeta(domain)
	if m.Cache || a.siteBackend(domain) == "apache" { // Apache websites have no page cache
		return a.writeNginxSite(domain, root, m.Cache, php)
	}
	was := m
	m.NoPHP = false
	m.Domain, m.Root, m.PHPVersion, m.Cache, m.CacheMin = domain, root, php, true, 1
	err := a.applySite(m, a.hasCert(domain), false)
	if err == nil {
		return nil
	}
	log.Printf("%s: no page cache: %v", domain, err)
	was.Domain, was.Root, was.PHPVersion = domain, root, php
	return a.applySite(was, a.hasCert(domain), false)
}

// installMu lets one app installer run at a time. Installers take the
// configuration lock only at the end, so that other websites need not wait.
var installMu sync.Mutex

func (a *App) wordpressInstall(w http.ResponseWriter, r *http.Request) {
	installMu.Lock()
	defer installMu.Unlock()
	out, err := a.installWordPress(WPInstallParams{
		Domain:     strings.ToLower(strings.TrimSpace(r.FormValue("domain"))),
		Title:      strings.TrimSpace(r.FormValue("title")),
		AdminUser:  safeName(r.FormValue("admin_user")),
		AdminPass:  strings.TrimSpace(r.FormValue("admin_pass")),
		AdminEmail: strings.TrimSpace(r.FormValue("admin_email")),
	})
	if err != nil {
		w.Header().Set(resultHeader, "failed")
	}
	http.Redirect(w, r, "/wordpress?output="+queryEscape(out), http.StatusSeeOther)
}
