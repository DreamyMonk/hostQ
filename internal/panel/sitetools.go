package panel

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

// Tools of one website that its owner may use too: scheduled tasks, PHP,
// databases and WordPress. Everything runs as the website's own user, or as
// www-data for a website that has none; never as root.

const (
	maxSiteCrons = 10
	maxSiteDBs   = 10
)

// siteTool answers the forms of these tools for the administrator.
func (a *App) siteTool(w http.ResponseWriter, r *http.Request) {
	site, ok := a.findSite(strings.ToLower(strings.TrimSpace(r.FormValue("domain"))))
	if r.Method != http.MethodPost || !ok {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	a.runSiteTool(w, r, site, false)
}

type toolResult struct {
	msg  string
	note map[string]string // passwords, shown once
	site string            // where to go on, when this website is gone
}

// runSiteTool does the work. The caller has checked that the website may be used.
func (a *App) runSiteTool(w http.ResponseWriter, r *http.Request, site Site, customer bool) {
	action := r.FormValue("action")
	tab, work := "", (func(*http.Request, Site, bool, string) (toolResult, error))(nil)
	switch {
	case strings.HasPrefix(action, "run-"):
		tab, work = "app", a.runTool
	case strings.HasPrefix(action, "type-"):
		tab, work = "overview", a.typeTool
	case site.App != "" && onlyForPHP(action):
		tab, work = "app", func(*http.Request, Site, bool, string) (toolResult, error) {
			return toolResult{}, errors.New("this is only for websites with PHP, and this one is an app")
		}
	case strings.HasPrefix(action, "cron-"):
		tab, work = "cron", a.cronTool
	case strings.HasPrefix(action, "php-"):
		tab, work = "php", a.phpTool
	case strings.HasPrefix(action, "db-") && customer: // the administrator has databaseAction
		tab, work = "database", a.dbTool
	case strings.HasPrefix(action, "app-"):
		tab, work = "overview", a.appTool
	case strings.HasPrefix(action, "sftp-"):
		tab, work = "sftp", a.filesTool
	case strings.HasPrefix(action, "guard-"):
		tab, work = "nginx", a.guardTool
	case strings.HasPrefix(action, "smart-"):
		tab, work = "cache", a.smartTool
	case action == "hint-hide":
		tab, work = "overview", a.hintTool
	case strings.HasPrefix(action, "pic-"):
		tab, work = "cache", a.webpTool
	case strings.HasPrefix(action, "redis-"):
		tab, work = "cache", a.redisTool
	case strings.HasPrefix(action, "cf-"):
		tab, work = "cloudflare", a.cfTool
	case strings.HasPrefix(action, "git-"):
		tab, work = "git", a.gitTool
	case strings.HasPrefix(action, "web-"):
		tab, work = "nginx", a.webTool
	case strings.HasPrefix(action, "wp-"):
		tab, work = "wordpress", a.wpTool
	default:
		http.Error(w, "Your account cannot do this.", http.StatusForbidden)
		return
	}
	res, err := work(r, site, customer, action)
	back := "/site?domain=" + queryEscape(site.Domain) + "&tab=" + tab
	if v := r.FormValue("part"); tab == "wordpress" && (v == "themes" || v == "users" || v == "tools") {
		back += "&part=" + v
	} else if strings.HasPrefix(action, "wp-speed-") {
		back += "&part=speed"
	} else if strings.HasPrefix(action, "wp-copy-") {
		if back += "&part=copy"; res.site != "" {
			back = "/site?domain=" + queryEscape(res.site) + "&tab=wordpress&part=copy"
		}
	}
	who, status := site.Domain, "success"
	if c, ok := customerOf(r); ok {
		who += " by " + c.Username
	}
	if err != nil {
		status, res.msg = "failure", "Failed: "+err.Error()
		w.Header().Set(resultHeader, "failed")
		if strings.HasPrefix(action, "type-") {
			back = "/site?domain=" + queryEscape(site.Domain) + "&tab=type"
		}
	}
	a.audit("site."+action, status, who)
	if len(res.note) > 0 && err == nil {
		back += "&note=" + keepSecretNote(res.note)
	}
	http.Redirect(w, r, back+"&output="+queryEscape(res.msg), http.StatusSeeOther)
}

var errUnknownAction = errors.New("unknown action")

// ---- Scheduled tasks -----------------------------------------------------------

// siteRunsAs names the user of a website's tasks.
func (a *App) siteRunsAs(domain string) string {
	if m, ok := a.loadSiteMeta(domain); ok && m.User != "" {
		return m.User
	}
	return distro.Here.WebUser
}

// siteCrons lists the tasks of a website. A customer sees only those that run
// as the website's own user.
func (a *App) siteCrons(domain string, customer bool) []CronJob {
	own := []CronJob{}
	for _, job := range a.listCronJobs() {
		if job.Source == "managed" && (job.User == siteuser.Name(domain) || !customer && cronJobOf(job, domain)) {
			own = append(own, job)
		}
	}
	return own
}

func (a *App) cronPrefix(domain string) string {
	return "cd " + siteFolder(a.cfg.WebRoot, domain) + " && "
}

func (a *App) cronTab(site Site, data map[string]any) {
	customer := data["Customer"] != nil
	jobs := a.siteCrons(site.Domain, customer)
	for i := range jobs {
		jobs[i].Command = strings.TrimPrefix(jobs[i].Command, a.cronPrefix(site.Domain))
	}
	data["Jobs"], data["RunsAs"], data["MaxCrons"] = jobs, a.siteRunsAs(site.Domain), maxSiteCrons
}

func (a *App) cronTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	jobs := a.siteCrons(site.Domain, customer)
	switch action {
	case "cron-add":
		if customer && len(jobs) >= maxSiteCrons {
			return res, fmt.Errorf("a website can have %d tasks. Delete one first", maxSiteCrons)
		}
		job, err := cronJobFrom(r)
		if err != nil {
			return res, err
		}
		if job.User = a.siteRunsAs(site.Domain); customer && job.User != siteuser.Name(site.Domain) {
			return res, errNotReady
		}
		// In the website's folder, so that commands can use short paths.
		job.Command = a.cronPrefix(site.Domain) + job.Command
		return toolResult{msg: "Task added."}, a.addCronJob(job)
	case "cron-delete":
		id := r.FormValue("id")
		for _, job := range jobs {
			if job.ID == id {
				return toolResult{msg: "Task deleted."}, dropCronJobs(func(j CronJob) bool { return j.ID == id && j.User == job.User })
			}
		}
		return res, errors.New("this task no longer exists")
	}
	return res, errUnknownAction
}

// ---- PHP -----------------------------------------------------------------------

func (a *App) phpTab(site Site, customer bool, data map[string]any) {
	data["PHPVersions"] = a.offeredPHP(site.PHPVersion, customer)
	data["PHPIniValues"] = parseSitePHPIni(a.loadSitePHPIni(site.Domain))
	data["PHPManagedKeys"] = managedPHPKeys
	m, _ := a.loadSiteMeta(site.Domain)
	_, enabled := phpExtFiles(site.PHPVersion)
	loaded := []string{}
	for n := range enabled {
		loaded = append(loaded, n)
	}
	sort.Strings(loaded)
	on := map[string]bool{}
	for _, n := range m.Extensions {
		on[n] = true
	}
	data["ExtLoaded"], data["ExtChoices"], data["ExtOn"], data["OwnUser"] = loaded, a.choosableExtensions(site.PHPVersion), on, m.User != ""
}

func (a *App) phpTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		now, ok := a.findSite(site.Domain) // changed while this request waited
		if !ok {
			err = errors.New("the website was not found")
			return
		}
		switch action {
		case "php-version":
			v := r.FormValue("version")
			if v != noPHP && !hasWord(a.offeredPHP(now.PHPVersion, customer), v) {
				err = errors.New("this PHP version is not available")
				return
			}
			res.msg, err = site.Domain+" now runs on PHP "+v+".", a.switchPHP(site.Domain, v)
			if v == noPHP {
				res.msg = site.Domain + " does not use PHP any more."
			}
		case "php-settings":
			old := a.loadSitePHPIni(site.Domain)
			was, form := parseSitePHPIni(old), map[string]string{}
			for _, k := range managedPHPKeys {
				v := strings.TrimSpace(r.FormValue("php_" + k.Key))
				if v != was[k.Key] || strings.ContainsAny(v, "\r\n") {
					check := adminPHPValue
					if customer {
						check = checkPHPValue
					}
					if err = check(k.Key, v); err != nil {
						return
					}
				}
				form[k.Key] = v
			}
			res.msg, err = phpSaved(now), a.setSitePHPIni(now, buildSitePHPIniFromForm(old, form))
		case "php-ext":
			_ = r.ParseForm()
			res.msg, err = "Extensions saved for "+site.Domain+".", a.setSiteExtensions(now, r.Form["ext"])
		default:
			err = errUnknownAction
		}
	})
	return res, err
}

// ---- Databases of a customer ----------------------------------------------------

// customerDBs lists the databases that the operator or hostQ linked to a website.
// Names in the website's own settings do not count: the customer writes those.
func (a *App) customerDBs(domain string) []DatabaseInfo {
	linked, out := a.siteAttachedDBs(domain), []DatabaseInfo{}
	for _, db := range a.listDatabases() {
		if linked[db.Name] && db.Name != "phpmyadmin" {
			out = append(out, db)
		}
	}
	return out
}

// ownDBUser checks that a database user reaches nothing but this website's
// databases, so that a customer may have its password.
func (a *App) ownDBUser(domain, user string) error {
	no := errors.New("this user cannot be changed here. Ask your hosting provider")
	if !dbUserRe.MatchString(user) || systemDBUsers[strings.ToLower(user)] {
		return no
	}
	mine := map[string]bool{}
	for _, db := range a.customerDBs(domain) {
		mine[db.Name] = true
	}
	out, err := runSQL("SELECT DISTINCT REPLACE(Db, '\\\\', '') FROM mysql.db WHERE User=" + sqlString(user) + ";")
	if err != nil {
		return err
	}
	found := false
	for _, db := range strings.Fields(out) {
		if !mine[db] {
			return no
		}
		found = true
	}
	if !found {
		return no
	}
	out, err = runSQL("SELECT (SELECT COUNT(*) FROM information_schema.USER_PRIVILEGES WHERE GRANTEE LIKE " + sqlString("'"+strings.ReplaceAll(user, "_", `\_`)+"'@%") +
		" AND PRIVILEGE_TYPE<>'USAGE') + (SELECT COUNT(*) FROM mysql.tables_priv WHERE User=" + sqlString(user) + ");")
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "0" {
		return no
	}
	return nil
}

func (a *App) dbTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	mine := a.customerDBs(site.Domain)
	owns := func(name string) bool {
		for _, db := range mine {
			if db.Name == name {
				return true
			}
		}
		return false
	}
	switch action {
	case "db-create":
		if len(mine) >= maxSiteDBs {
			return res, fmt.Errorf("a website can have %d databases. Delete one first", maxSiteDBs)
		}
		if err := a.roomFor(site.Domain, 0); err != nil {
			return res, err
		}
		names, err := databaseNames()
		if err != nil {
			return res, errors.New("the database server did not answer. Try again")
		}
		db := dbPrefixForSite(site.Domain)
		if part := strings.TrimPrefix(safeDBName(r.FormValue("name")), "hostq_"); part != "" {
			db = db + "_" + part
		}
		if len(db) > 64 {
			return res, errors.New("choose a shorter name")
		}
		db = freeDBName(db, names)
		user, password := dbUserFor(db), randomToken()[:24]
		if taken, err := dbUserExists(user); err != nil || taken {
			return res, errors.New("choose another name")
		}
		if _, err := runSQL(createDBSQL(db) + setUserSQL(user, password) + grantSQL(db, user) + "FLUSH PRIVILEGES;"); err != nil {
			return res, errors.New("the database was not made. Try again, or ask your hosting provider")
		}
		a.rememberCred(user, password, site.Domain)
		return toolResult{msg: "Database made.", note: map[string]string{"Created": db, "User": user, "Password": password}}, a.attachDBToSite(site.Domain, db)
	case "db-delete":
		db := r.FormValue("db")
		if !owns(db) {
			return res, errors.New("this database is not in your account")
		}
		if a.sharedWith(site.Domain, db) != "" {
			return res, errors.New("another website uses this database too. Ask your hosting provider")
		}
		return toolResult{msg: "Database " + db + " deleted."}, a.dropDatabase(db)
	case "db-password":
		user := r.FormValue("user")
		if err := a.ownDBUser(site.Domain, user); err != nil {
			return res, err
		}
		password := randomToken()[:24]
		if _, err := runSQL(fmt.Sprintf("ALTER USER %s@'localhost' IDENTIFIED BY %s;", sqlString(user), sqlString(password))); err != nil {
			return res, errors.New("the password was not changed. Ask your hosting provider")
		}
		a.rememberCred(user, password, site.Domain)
		return toolResult{msg: "New password set. Put it in the settings of your website too, or it cannot reach its database.",
			note: map[string]string{"DBUser": user, "DBPass": password}}, nil
	}
	return res, errUnknownAction
}

// customerPMA signs a customer in to phpMyAdmin with a user of their own database.
func (a *App) customerPMA(w http.ResponseWriter, r *http.Request, c Customer) {
	site, err := a.toolSite(c, r.URL.Query().Get("domain"))
	if err == nil {
		err = a.ownDBUser(site.Domain, r.URL.Query().Get("user"))
	}
	if err != nil {
		http.Redirect(w, r, "/?output="+queryEscape("Failed: "+err.Error()), http.StatusSeeOther)
		return
	}
	a.pmaLogin(w, r)
}

// mayUsePMA lets a customer reach phpMyAdmin, which has its own login.
func (a *App) mayUsePMA(c Customer) bool {
	for _, d := range c.Sites {
		if _, err := a.toolSite(c, d); err == nil && len(a.siteAttachedDBs(d)) > 0 {
			return true
		}
	}
	return false
}
