package panel

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

var (
	dbNameRe  = regexp.MustCompile(`^[A-Za-z0-9_$-]{1,64}$`)
	systemDBs = map[string]bool{"information_schema": true, "performance_schema": true, "mysql": true, "sys": true}
)

// runSQL sends SQL through standard input: on the command line every user of
// the server could read the passwords in it.
func runSQL(sql string) (string, error) {
	cmd := exec.Command(mysqlBin(), "-N", "-B")
	cmd.Stdin = strings.NewReader(sql)
	var errText strings.Builder
	cmd.Stderr = &errText
	out, err := cmd.Output()
	if err != nil {
		return "", system.CommandError([]byte(errText.String()), err)
	}
	return string(out), nil
}

// databaseNames lists every database that is not the server's own.
func databaseNames() ([]string, error) {
	out, err := runSQL("SHOW DATABASES;")
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" && !systemDBs[line] {
			names = append(names, line)
		}
	}
	return names, nil
}

// pickDB finds the database a form means. Databases made outside hostQ have no
// hostq_ prefix, so the exact name comes first.
func pickDB(name string, existing []string) string {
	name = strings.TrimSpace(name)
	for _, want := range []string{name, safeDBName(name)} {
		for _, have := range existing {
			if want != "" && have == want && dbNameRe.MatchString(have) {
				return have
			}
		}
	}
	return ""
}

func existingDB(name string) (string, error) {
	names, err := databaseNames()
	if err != nil {
		return "", err
	}
	if db := pickDB(name, names); db != "" {
		return db, nil
	}
	return "", fmt.Errorf("there is no database called %q", name)
}

func dbUserExists(user string) (bool, error) {
	out, err := runSQL("SELECT COUNT(*) FROM mysql.user WHERE User=" + sqlString(user) + ";")
	return strings.TrimSpace(out) != "0", err
}

// grantSQL gives user access to exactly one database. In a grant "_" stands for
// any character, so hostq_a_com would also open hostq_abcom.
func grantSQL(db, user string) string {
	return fmt.Sprintf("GRANT ALL PRIVILEGES ON %s.* TO %s@'localhost';", sqlIdent(strings.ReplaceAll(db, "_", `\_`)), sqlString(user))
}

func setUserSQL(user, password string) string {
	return fmt.Sprintf("CREATE USER IF NOT EXISTS %s@'localhost' IDENTIFIED BY %s; ALTER USER %s@'localhost' IDENTIFIED BY %s;",
		sqlString(user), sqlString(password), sqlString(user), sqlString(password))
}

func createDBSQL(db string) string {
	return "CREATE DATABASE IF NOT EXISTS " + sqlIdent(db) + " CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
}

// dbUserFor names the user that goes with a database. Long names get a
// checksum, so that two of them cannot share one user.
func dbUserFor(db string) string {
	if len(db) <= 32 {
		return db
	}
	sum := sha256.Sum256([]byte(db))
	return db[:23] + "_" + hex.EncodeToString(sum[:4])
}

// freeDBName avoids databases that exist: a-b.com and a.b.com would otherwise
// share one, and the second installer would break the first site.
func freeDBName(base string, existing []string) string {
	taken := map[string]bool{}
	for _, n := range existing {
		taken[strings.ToLower(n)] = true
	}
	name := base
	for i := 2; taken[name]; i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}
	return name
}

// newSiteDatabase makes an empty database with its own user for a website.
func (a *App) newSiteDatabase(domain string) (db, user, password string, err error) {
	names, err := databaseNames()
	if err != nil {
		return "", "", "", err
	}
	db = freeDBName(dbPrefixForSite(domain), names)
	user, password = dbUserFor(db), randomToken()[:24]
	if _, err = runSQL(createDBSQL(db) + setUserSQL(user, password) + grantSQL(db, user) + "FLUSH PRIVILEGES;"); err != nil {
		return "", "", "", err
	}
	a.rememberCred(user, password, domain)
	return db, user, password, a.attachDBToSite(domain, db)
}

// dropDatabase deletes a database and the users that had no other one.
func (a *App) dropDatabase(db string) error {
	if db == "phpmyadmin" {
		return errors.New("phpMyAdmin needs this database")
	}
	sql := "DROP DATABASE IF EXISTS " + sqlIdent(db) + ";"
	dropped := []string{}
	for _, u := range a.listDBUsers(db) {
		out, err := runSQL("SELECT COUNT(DISTINCT Db) FROM mysql.db WHERE User=" + sqlString(u.Login) + ";")
		if err == nil && strings.TrimSpace(out) == "1" {
			sql += "DROP USER IF EXISTS " + sqlString(u.Login) + "@" + sqlString(u.Host) + ";"
			dropped = append(dropped, u.Login)
		}
	}
	if _, err := runSQL(sql + "FLUSH PRIVILEGES;"); err != nil {
		return err
	}
	for _, u := range dropped {
		a.forgetCred(u)
	}
	links, _ := filepath.Glob(filepath.Join(a.cfg.DataDir, "sites", "*.dbs.json"))
	for _, l := range links {
		_ = a.detachDBFromSite(strings.TrimSuffix(filepath.Base(l), ".dbs.json"), db)
	}
	return nil
}

// dbOwner returns the website whose name a database carries. The longest match
// wins: hostq_shop_com_au belongs to shop.com.au, not to shop.com.
func dbOwner(db string, domains []string) string {
	owner, best := "", 0
	for _, d := range domains {
		p := dbPrefixForSite(d)
		if (db == p || strings.HasPrefix(db, p+"_")) && len(p) > best {
			owner, best = d, len(p)
		}
	}
	return owner
}

// siteDatabases picks the databases that belong to a website: linked ones, ones
// carrying its name, and ones its settings name. Settings are written by the
// website, so they cannot claim the database of another site.
func siteDatabases(domain string, names, domains []string, linked map[string]map[string]bool, detected map[string]bool) []string {
	out := []string{}
	for _, n := range names {
		elsewhere := false
		for d, l := range linked {
			elsewhere = elsewhere || d != domain && l[n]
		}
		owner := dbOwner(n, domains)
		if linked[domain][n] || owner == domain && !elsewhere || detected[n] && owner == "" && !elsewhere {
			out = append(out, n)
		}
	}
	return out
}

func (a *App) databasesOf(site Site, names []string) []string {
	domains, linked := []string{}, map[string]map[string]bool{}
	for _, s := range a.listSites() {
		domains = append(domains, s.Domain)
		linked[s.Domain] = a.siteAttachedDBs(s.Domain)
	}
	return siteDatabases(site.Domain, names, domains, linked, a.detectSiteDBs(site))
}

// ownsDatabase reports whether a database carries the website's name or was
// linked to it by the operator.
func (a *App) ownsDatabase(domain, db string) bool {
	domains := []string{}
	for _, s := range a.listSites() {
		domains = append(domains, s.Domain)
	}
	return a.siteAttachedDBs(domain)[db] || dbOwner(db, append(domains, domain)) == domain
}

// sharedWith names another website that uses a database, or returns "". A copy
// of a website, made for testing, often still uses the database of the original.
func (a *App) sharedWith(domain, db string) string {
	for _, s := range a.listSites() {
		if s.Domain != domain && (a.ownsDatabase(s.Domain, db) || a.detectSiteDBs(s)[db]) {
			return s.Domain
		}
	}
	return ""
}

// databasesToBackUp fails when the site has a database that cannot be read:
// a backup without it would look complete.
func (a *App) databasesToBackUp(site Site) ([]string, error) {
	names, err := databaseNames()
	if err != nil {
		if len(a.siteAttachedDBs(site.Domain)) == 0 && len(a.detectSiteDBs(site)) == 0 {
			return nil, nil // no sign of a database, for example a plain HTML site
		}
		return nil, fmt.Errorf("the database server did not answer: %w", err)
	}
	return a.databasesOf(site, names), nil
}

// readSmall reads a website's settings file, but not through a link that leaves
// the web root, and never a pipe.
func (a *App) readSmall(path string) ([]byte, error) {
	if !a.staysInWebRoot(path) {
		return nil, os.ErrPermission
	}
	f, _, err := openPlain(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// Asked again about the file that is open now: the website could have put a
	// link in its place after the first check.
	if real := siteuser.OpenedPath(f); real != "" && !a.staysInWebRoot(real) {
		return nil, os.ErrPermission
	}
	return readPlainFrom(f)
}
