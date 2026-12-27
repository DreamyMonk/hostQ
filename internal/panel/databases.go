package panel

import (
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func (a *App) databases(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.databaseAction(w, r)
		return
	}
	siteFilter := strings.TrimSpace(r.URL.Query().Get("site"))
	all := a.listDatabases()
	data := map[string]any{
		"Title":     "Databases",
		"Databases": a.listDatabasesForSite(siteFilter),
		"Site":      siteFilter,
		"DBLogins":  dbLogins(all),
	}
	addSecretNote(r, data)
	a.render(w, "databases", data)
}

// dbLogins lists the users of these databases, each once.
func dbLogins(dbs []DatabaseInfo) []string {
	names := []string{}
	for _, db := range dbs {
		for _, u := range db.Users {
			if safeDBUser(u.Login) == u.Login && !system.Has(names, u.Login) {
				names = append(names, u.Login)
			}
		}
	}
	sort.Strings(names)
	return names
}

// listDatabases returns all panel-managed databases.
func (a *App) listDatabases() []DatabaseInfo {
	names, _ := databaseNames()
	dbs := []DatabaseInfo{}
	for _, name := range names {
		dbs = append(dbs, DatabaseInfo{Name: name, Users: a.listDBUsers(name)})
	}
	sort.Slice(dbs, func(i, j int) bool { return dbs[i].Name < dbs[j].Name })
	return dbs
}

// listDatabasesForSite returns every database the panel can associate with
// the given site. A DB is matched when any of these is true:
//   - its name matches the auto-derived hostq_<domain_underscored> prefix
//     (covers DBs created through the per-site Database tab),
//   - it appears in /etc/hostq/sites/<domain>.dbs.json (explicitly attached
//     through "Attach existing database"),
//   - it's referenced by a config file in the site's docroot we know how to
//     parse (wp-config.php, .env, config.php, includes/config.php,
//     config/database.php) — covers DBs created out-of-band.
func (a *App) listDatabasesForSite(site string) []DatabaseInfo {
	all := a.listDatabases()
	if site == "" {
		return all
	}
	s, ok := a.findSite(site)
	if !ok {
		s = Site{Domain: site}
	}
	names := []string{}
	for _, db := range all {
		names = append(names, db.Name)
	}
	mine := map[string]bool{}
	for _, n := range a.databasesOf(s, names) {
		mine[n] = true
	}
	matched := []DatabaseInfo{}
	for _, db := range all {
		if mine[db.Name] {
			matched = append(matched, db)
		}
	}
	return matched
}

func dbPrefixForSite(site string) string {
	return safeDBName(strings.ReplaceAll(site, ".", "_"))
}

func (a *App) listDBUsers(db string) []DBUser {
	if db == "" {
		return nil
	}
	// Grants may spell "_" as "\_".
	out, err := runSQL("SELECT DISTINCT User, Host FROM mysql.db WHERE REPLACE(Db, '\\\\', '')=" + sqlString(db) + ";")
	if err != nil {
		return nil
	}
	users := []DBUser{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		users = append(users, DBUser{Login: fields[0], Host: fields[1]})
	}
	return users
}

// systemDBUsers belong to the database server. Changing one of them would lock
// hostQ, the updates of the operating system or phpMyAdmin out.
var systemDBUsers = map[string]bool{"root": true, "mysql": true, "mariadb_sys": true, "debian_sys_maint": true, "phpmyadmin": true, "public": true}

var dbUserRe = regexp.MustCompile(`^[a-zA-Z0-9_]{1,32}$`)

func safeDBUser(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = regexp.MustCompile(`[^a-z0-9_]+`).ReplaceAllString(name, "_")
	name = strings.Trim(name, "_")
	if len(name) > 32 {
		name = name[:32]
	}
	if !dbUserRe.MatchString(name) || systemDBUsers[name] {
		return ""
	}
	return name
}

func safeDBName(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	name = regexp.MustCompile(`[^a-z0-9_]+`).ReplaceAllString(name, "_")
	name = strings.Trim(name, "_")
	if len(name) > 48 {
		name = name[:48]
	}
	if name == "" {
		return ""
	}
	if strings.HasPrefix(name, "hostq_") {
		return name
	}
	return "hostq_" + name
}

func sqlIdent(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

func sqlString(value string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", "''").Replace(value) + "'"
}

func (a *App) databaseAction(w http.ResponseWriter, r *http.Request) {
	action := r.FormValue("action")
	site := strings.TrimSpace(r.FormValue("site"))
	redirectURL := "/databases?"
	if site != "" {
		redirectURL = "/site?domain=" + queryEscape(site) + "&tab=database&"
	}
	msg := ""
	var err error
	run := func(sql string) error {
		_, err := runSQL(sql + "FLUSH PRIVILEGES;")
		return err
	}
	// noteURL shows a new password once, on the next page.
	noteURL := func(values map[string]string) string { return redirectURL + "note=" + keepSecretNote(values) }

	switch action {
	case "create":
		name := safeDBName(r.FormValue("name"))
		if prefix := dbPrefixForSite(site); site != "" && name != "" && name != prefix && !strings.HasPrefix(name, prefix+"_") {
			// The form of a website asks for the last part only.
			name = safeDBName(prefix + "_" + strings.TrimPrefix(name, "hostq_"))
		}
		if name == "" {
			err = errors.New("enter a database name using letters, numbers or underscores")
			break
		}
		user := safeDBUser(r.FormValue("user"))
		if user == "" {
			user = dbUserFor(name)
		}
		password := strings.TrimSpace(r.FormValue("password"))
		if password == "" {
			password = randomToken()[:24]
		}
		var names []string
		var taken bool
		if names, err = databaseNames(); err == nil && pickDB(name, names) != "" {
			err = errors.New(name + " already exists. Choose another name")
		}
		if err == nil {
			if taken, err = dbUserExists(user); err == nil && taken {
				err = errors.New("the user " + user + " already exists and its password would change. Choose another user name")
			}
		}
		if err == nil {
			err = run(createDBSQL(name) + setUserSQL(user, password) + grantSQL(name, user))
		}
		if err != nil {
			a.audit("database.create", "failure", name)
			break
		}
		a.rememberCred(user, password, site)
		if site != "" {
			_ = a.attachDBToSite(site, name)
		}
		a.audit("database.create", "success", name)
		http.Redirect(w, r, noteURL(map[string]string{"Created": name, "User": user, "Password": password}), http.StatusSeeOther)
		return
	case "delete":
		var target string
		if target, err = existingDB(r.FormValue("target")); err == nil {
			err = a.dropDatabase(target)
		}
		status := "failure"
		if err == nil {
			status, msg = "success", "Database "+target+" deleted."
		}
		a.audit("database.delete", status, r.FormValue("target"))
	case "user-create":
		var db string
		if db, err = existingDB(r.FormValue("target")); err != nil {
			break
		}
		user := safeDBUser(r.FormValue("user"))
		pass := strings.TrimSpace(r.FormValue("password"))
		if pass == "" {
			pass = randomToken()[:20]
		}
		if db != "" && user != "" && len(pass) >= 8 {
			var taken bool
			if taken, err = dbUserExists(user); err == nil && taken {
				err = errors.New("the user " + user + " already exists. Choose another name")
			}
			status := "failure"
			if err == nil {
				err = run(setUserSQL(user, pass) + grantSQL(db, user))
			}
			if err == nil {
				status = "success"
				a.rememberCred(user, pass, site)
			}
			a.audit("database.user-create", status, db+"/"+user)
			if err == nil {
				http.Redirect(w, r, noteURL(map[string]string{"DBUser": user, "DBPass": pass, "DBName": db}), http.StatusSeeOther)
				return
			}
		} else {
			err = errors.New("enter a user name, and a password of at least 8 characters")
		}
	case "user-password":
		user := safeDBUser(r.FormValue("user"))
		pass := strings.TrimSpace(r.FormValue("password"))
		if user != "" && len(pass) >= 8 {
			sql := fmt.Sprintf("ALTER USER %s@'localhost' IDENTIFIED BY %s;", sqlString(user), sqlString(pass))
			status := "failure"
			if err = run(sql); err == nil {
				status = "success"
				a.rememberCred(user, pass, site)
			}
			a.audit("database.user-password", status, user)
			if err == nil {
				http.Redirect(w, r, noteURL(map[string]string{"DBUser": user, "DBPass": pass}), http.StatusSeeOther)
				return
			}
		} else {
			err = errors.New("choose a website's user, and a password of at least 8 characters")
		}
	case "user-delete":
		user := safeDBUser(r.FormValue("user"))
		if user != "" {
			// This also takes away everything the user could open.
			sql := fmt.Sprintf("DROP USER IF EXISTS %s@'localhost';", sqlString(user))
			status := "failure"
			if err = run(sql); err == nil {
				status = "success"
				a.forgetCred(user)
				msg = "User " + user + " deleted."
			}
			a.audit("database.user-delete", status, user)
		} else {
			err = errors.New("this user belongs to the database server")
		}
	case "attach":
		var db string
		if db, err = existingDB(r.FormValue("db")); err != nil || site == "" {
			break
		}
		if err = a.attachDBToSite(site, db); err == nil {
			msg = db + " linked to " + site + "."
			a.audit("database.attach", "success", site+"/"+db)
		} else {
			a.audit("database.attach", "failure", site+"/"+db)
		}
	case "detach":
		db := strings.TrimSpace(r.FormValue("db"))
		if site == "" || db == "" {
			break
		}
		if err = a.detachDBFromSite(site, db); err == nil {
			msg = db + " unlinked from " + site + "."
			a.audit("database.detach", "success", site+"/"+db)
		} else {
			a.audit("database.detach", "failure", site+"/"+db)
		}
	case "user-grant":
		user := safeDBUser(r.FormValue("user"))
		var db string
		if db, err = existingDB(r.FormValue("target")); err == nil {
			status, known := "failure", false
			if known, err = dbUserExists(user); err == nil && (user == "" || !known) {
				err = errors.New("choose a database user that exists")
			}
			if err == nil {
				err = run(grantSQL(db, user))
			}
			if err == nil {
				status = "success"
				msg = user + " can now use " + db + "."
			}
			a.audit("database.user-grant", status, db+"/"+user)
		}
	}
	if err != nil {
		msg = "Failed: " + err.Error()
		w.Header().Set(resultHeader, "failed")
	}
	http.Redirect(w, r, redirectURL+"output="+queryEscape(msg), http.StatusSeeOther)
}
