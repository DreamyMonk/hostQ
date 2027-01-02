package panel

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/assets"
	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/nginxrules"
	"github.com/DreamyMonk/hostQ/internal/oldserver"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
)

// A test copy is a second WordPress with the files and the data of a live one, for trying
// something out. It is a website of its own, with its own user and database, behind a
// password. What works there can be put live. Only the administrator can do this.

type TestCopy struct {
	Of       string    `json:"of"`
	DB       string    `json:"db"`
	DBUser   string    `json:"dbUser"`
	User     string    `json:"user"` // for the password that visitors are asked for
	Password string    `json:"password"`
	When     time.Time `json:"when"` // the data of the live website is from this moment
	PutLive  time.Time `json:"putLive"`
}

// ---- The password ------------------------------------------------------------------

// testPasswordPath is a file that Nginx reads while it runs, so its workers need it. It
// only holds a hash of a long random password.
func (a *App) testPasswordPath(domain string) string {
	return filepath.Join(filepath.Dir(a.cfg.NginxSitesDir), "hostq-test", domain)
}

func (a *App) saveTestPassword(domain, user, password string) error {
	salt := make([]byte, 8)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	sum := sha1.Sum(append([]byte(password), salt...))
	p := a.testPasswordPath(domain)
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		return err
	}
	if err := system.WriteFileAtomic(p, []byte(user+":{SSHA}"+base64.StdEncoding.EncodeToString(append(sum[:], salt...))+"\n"), 0644); err != nil {
		return err
	}
	return a.saveTestKey(domain)
}

// testLines ask everybody for the password, except hostQ itself.
func (a *App) testLines(m SiteMeta) string {
	if m.Test == nil {
		return ""
	}
	key := ""
	if p := a.testKeyPath(m.Domain); system.FileExists(p) { // a missing file would stop Nginx
		key = "    include " + p + ";\n"
	}
	return `    set $hostq_test "Test copy";
` + key + `    auth_basic $hostq_test;
    auth_basic_user_file ` + a.testPasswordPath(m.Domain) + `;
`
}

// ---- Which copy ------------------------------------------------------------------------

func (a *App) testCopyOf(domain string) (SiteMeta, bool) {
	for _, m := range a.listSiteMeta() {
		if m.Test != nil && m.Test.Of == domain {
			return m, true
		}
	}
	return SiteMeta{}, false
}

func (a *App) isTestCopy(domain string) bool {
	m, ok := a.loadSiteMeta(domain)
	return ok && m.Test != nil
}

// wpPlace is where a WordPress is, with the settings that a copy must not share.
type wpPlace struct {
	site   Site
	root   string // of WordPress
	config string // wp-config.php
	db     string
}

func (a *App) placeOf(domain string) (p wpPlace, err error) {
	a.cache.invalidate("sites")
	site, ok := a.findSite(domain)
	if !ok {
		return p, fmt.Errorf("%s is no longer on this server", domain)
	}
	p.site = site
	if p.root, ok = a.siteWP(site); !ok {
		return p, fmt.Errorf("no WordPress was found on %s", domain)
	}
	p.config = filepath.Join(p.root, "wp-config.php")
	if !system.PathTaken(p.config) {
		p.config = filepath.Join(filepath.Dir(p.root), "wp-config.php")
	}
	data, err := a.readSmall(p.config)
	if err != nil {
		return p, fmt.Errorf("the settings of WordPress could not be read: %w", err)
	}
	m := wpConfigDBRe.FindStringSubmatch(string(data))
	if m == nil {
		return p, errors.New("the name of the database is not in wp-config.php, so hostQ cannot give the copy another one")
	}
	p.db = m[1]
	return p, nil
}

var multisiteRe = regexp.MustCompile(`(?im)^[^/#*\n]*define\s*\(\s*['"]MULTISITE['"]\s*,\s*(?:true|1)`)

// canCopy also runs before something is put live. The website writes its settings itself, so
// a database in there does not have to be its own.
func (a *App) canCopy(p wpPlace) error {
	data, _ := a.readSmall(p.config)
	if multisiteRe.Match(data) {
		return errors.New("this is a WordPress network with several websites. hostQ cannot copy one yet")
	}
	for _, dir := range []string{p.root, filepath.Dir(p.root), filepath.Join(p.root, "wp-content")} {
		if system.PathTaken(filepath.Join(dir, "db-config.php")) { // HyperDB and LudicrousDB
			return errors.New("WordPress takes its databases from db-config.php, and hostQ cannot copy that")
		}
	}
	names, err := databaseNames()
	if err != nil {
		return fmt.Errorf("the database server did not answer: %w", err)
	}
	if !system.Has(names, p.db) {
		return fmt.Errorf("its database %s is not on this server", p.db)
	}
	if other := a.usedElsewhere(p.site.Domain, p.db); other != "" {
		return fmt.Errorf("its database %s is also used by %s, so hostQ leaves it alone", p.db, other)
	}
	if !system.Has(a.databasesOf(p.site, names), p.db) {
		return fmt.Errorf("the database %s does not belong to %s. If it does, link it on the page Databases", p.db, p.site.Domain)
	}
	if got := wpValue(p.root, "config", "get", "DB_NAME"); got != p.db {
		return fmt.Errorf("wp-config.php names the database %s, but WordPress uses another one", p.db)
	}
	if !a.ownUser(p.site.Domain) {
		return errors.New("the website needs its own user first. Site Doctor can do that")
	}
	return nil
}

// usedElsewhere names another website that uses a database. The test copy of the website
// does not count: its files can still hold the old name somewhere.
func (a *App) usedElsewhere(domain, db string) string {
	for _, s := range a.listSites() {
		if s.Domain == domain || s.TestOf == domain && !a.ownsDatabase(s.Domain, db) {
			continue
		}
		if a.ownsDatabase(s.Domain, db) || a.detectSiteDBs(s)[db] {
			return s.Domain
		}
	}
	return ""
}

// opensDatabase: a file in wp-content can lead WordPress to another database than the one
// in its settings.
func opensDatabase(root, db string) error {
	out := wpValue(root, "eval", `global $wpdb; echo 'HOSTQ-DB ' . $wpdb->get_var('SELECT DATABASE()') . "\n";`)
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "HOSTQ-DB "+db {
			return nil
		}
	}
	return fmt.Errorf("WordPress does not open the database %s that is in its wp-config.php", db)
}

// ---- What goes over ------------------------------------------------------------------------

// ownFiles belong to one website only, or are made again by themselves.
func ownFiles(wp string) func(rel string) bool {
	in := func(p string) string { return path.Join(wp, p) }
	caches := map[string]bool{in("wp-content/cache"): true, in("wp-content/object-cache.php"): true, in("wp-content/upgrade"): true, in(".maintenance"): true,
		in("wp-content/ai1wm-backups"): true, in("wp-content/updraft"): true, in("wp-content/backups-dup-lite"): true, in("wp-content/backups-dup-pro"): true, in("wp-content/wpvividbackups"): true}
	plugins := in("wp-content/mu-plugins") + "/hostq-"
	return func(rel string) bool {
		name := path.Base(rel)
		// The settings of any other WordPress in there would lead to its live database.
		return caches[rel] || name == "wp-config.php" || name == webpFolder || strings.HasPrefix(rel, plugins) || strings.HasSuffix(name, ".hostq-restore")
	}
}

// retarget changes the names and folders in a settings file from one website to the other.
func retarget(text string, hosts []string, to, fromFolder, toFolder string) string {
	text = strings.ReplaceAll(text, fromFolder+"/", toFolder+"/")
	for _, h := range hosts {
		re := regexp.MustCompile(`(?i)(^|[^a-z0-9.@-])` + regexp.QuoteMeta(h) + `($|[^a-z0-9.-])`)
		for i := 0; i < 2; i++ { // two names next to each other share the character between them
			text = re.ReplaceAllString(text, "${1}"+to+"${2}")
		}
	}
	return text
}

// addressFiles are settings for the server that can hold the name or the folder of a website.
var addressFiles = map[string]bool{".htaccess": true, ".user.ini": true, "wordfence-waf.php": true}

func retargetFiles(hosts []string, to, fromFolder, toFolder string) func(string, []byte) []byte {
	return func(rel string, data []byte) []byte {
		if !addressFiles[path.Base(rel)] {
			return nil
		}
		return []byte(retarget(string(data), hosts, to, fromFolder, toFolder))
	}
}

func quotedHosts(hosts []string) (list []string) {
	for _, h := range hosts { // the long ones first: www.example.com holds example.com
		if strings.HasPrefix(h, "www.") {
			list = append([]string{h}, list...)
		} else {
			list = append(list, h)
		}
	}
	return list
}

// dumpLocal writes a database of this server to w.
func dumpLocal(ctx context.Context, db string, without []string, w io.Writer) error {
	args := []string{"--single-transaction", "--skip-lock-tables", "--routines", "--triggers", "--no-tablespaces", "--default-character-set=utf8mb4"}
	for _, t := range without {
		args = append(args, "--ignore-table="+db+"."+t)
	}
	cmd := exec.CommandContext(ctx, mysqldumpBin(), append(args, "--", db)...)
	var said strings.Builder
	cmd.Stderr = &said
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return err
	}
	copyErr := oldserver.CleanDump(out, w)
	if copyErr != nil {
		_ = cmd.Process.Kill()
	}
	if err := cmd.Wait(); copyErr == nil && err != nil {
		return system.CommandError([]byte(system.Shorten(said.String(), 500)), err)
	}
	return copyErr
}

func tablesOf(db string) ([]string, error) {
	out, err := runSQL("SELECT table_name FROM information_schema.tables WHERE table_schema=" + sqlString(db) + ";")
	return strings.Fields(out), err
}

// swapAddress changes the address in the database of a WordPress, also in what page
// builders store. home is the new one of the front page. WordPress never changes the guid
// of a page, so a copy keeps those of the live website, and only new pages get another one
// when they go live.
func swapAddress(root string, oldHome, oldSite, home, siteurl *url.URL, fromFolder, toFolder string, guids bool) error {
	// The database changed under an object cache, and search-replace does not tell it either.
	// With an old value in there, WordPress refuses to save the address.
	forget := []string{"cache", "flush"}
	steps := [][]string{forget}
	swap := func(from, to string) {
		for _, s := range [][]string{{from, to}, {strings.ReplaceAll(from, "/", `\/`), strings.ReplaceAll(to, "/", `\/`)}} {
			step := []string{"search-replace", s[0], s[1], "--all-tables-with-prefix", "--report-changed-only"}
			if !guids {
				step = append(step, "--skip-columns=guid")
			}
			steps = append(steps, step)
		}
	}
	swap("//"+oldHome.Host, "//"+home.Host)
	if oldSite.Host != oldHome.Host {
		swap("//"+oldSite.Host, "//"+home.Host)
	}
	if oldHome.Scheme != home.Scheme {
		swap(oldHome.Scheme+"://"+home.Host, home.Scheme+"://"+home.Host)
	}
	swap(fromFolder+"/", toFolder+"/")
	steps = append(steps, forget, []string{"option", "update", "siteurl", strings.TrimRight(siteurl.String(), "/")},
		[]string{"option", "update", "home", strings.TrimRight(home.String(), "/")}, wpForgetLinks)
	for _, step := range steps {
		if out, err := wpExec(root, step...); err != nil && step[0] != "cache" {
			return wpReason(out, err)
		}
	}
	return nil
}

func wpAddress(root string) (home, siteurl *url.URL, err error) {
	for _, o := range []struct {
		name string
		to   **url.URL
	}{{"home", &home}, {"siteurl", &siteurl}} {
		u, err := url.Parse(strings.TrimSpace(wpValue(root, "option", "get", o.name)))
		if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
			return nil, nil, errors.New("WordPress did not say its address. Open Site Doctor to see why")
		}
		*o.to = u
	}
	return home, siteurl, nil
}

func atHost(u *url.URL, host string, https bool) *url.URL {
	scheme := "http"
	if https {
		scheme = "https"
	}
	return &url.URL{Scheme: scheme, Host: host, Path: u.Path}
}

// ---- Making it ---------------------------------------------------------------------------------

func (a *App) makeTestCopy(live Site, domain string) (msg string, err error) {
	domain = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(domain)), "www.")
	if !domainRe.MatchString(domain) {
		return "", errors.New("this is not a name for a website")
	}
	if m, ok := a.testCopyOf(live.Domain); ok {
		return "", fmt.Errorf("there is a test copy already: %s", m.Domain)
	}
	if a.isTestCopy(live.Domain) {
		return "", errors.New("this is a test copy itself")
	}
	from, err := a.placeOf(live.Domain)
	if err == nil {
		err = a.canCopy(from)
	}
	if err != nil {
		return "", err
	}
	if err := roomFor(a.cfg.WebRoot, folderSize(live.Root)*5/4); err != nil {
		return "", err
	}
	done, err := workOnFiles(live.Domain)
	if err != nil {
		return "", err
	}
	defer done()
	// Nobody needs half a copy.
	defer func() {
		if err == nil {
			return
		}
		if m, ok := a.loadSiteMeta(domain); ok && m.Test != nil && m.Test.Of == live.Domain {
			if _, e := a.dropTestCopy(m); e != nil {
				log.Printf("%s: %v", domain, e)
			}
		}
	}()
	a.withConfigLock(func() { err = a.openTestSite(live, domain) })
	if err != nil {
		return "", err
	}
	https := a.testCertificate(domain)
	if err = a.fillTestCopy(live.Domain, domain); err != nil {
		return "", err
	}
	msg = "The test copy is ready at " + domain + "."
	if !https {
		msg += " It has no HTTPS yet."
	}
	return msg, nil
}

// openTestSite makes the empty website behind its password. The caller holds the
// configuration lock.
func (a *App) openTestSite(live Site, domain string) error {
	if err := a.checkNewSite(domain); err != nil {
		return err
	}
	m, ok := a.siteMetaOf(live.Domain)
	if !ok {
		return errors.New("the website was not found")
	}
	folder := siteFolder(a.cfg.WebRoot, domain)
	if system.PathTaken(folder) {
		return fmt.Errorf("the folder %s is there already", folder)
	}
	docroot, err := filepath.Rel(siteFolder(a.cfg.WebRoot, live.Domain), live.Root)
	if err != nil || docroot == "." || strings.HasPrefix(docroot, "..") {
		docroot = "htdocs"
	}
	root := filepath.Join(folder, docroot)
	if err := a.makeSiteFolder(root); err != nil {
		return err
	}
	t := TestCopy{Of: live.Domain, User: "test", Password: randomToken()[:20]}
	if err := a.saveTestPassword(domain, t.User, t.Password); err != nil {
		return err
	}
	// The name of the live website is there from the first moment, so that a failure can
	// be cleaned up, and the password from the first visitor on.
	copied := SiteMeta{Domain: domain, Root: root, PHPVersion: m.PHPVersion, Test: &t}
	if err := a.applySite(copied, a.hasCert(domain), false); err != nil {
		_ = os.Remove(a.testPasswordPath(domain))
		_ = a.throwAway(folder)
		return err
	}
	if warning := a.separateNew(domain); warning != "" && !a.ownUser(domain) {
		return errors.New(strings.TrimSpace(warning))
	}
	a.cache.invalidate("sites")
	site, ok := a.findSite(domain)
	if !ok {
		return errors.New("the website was not made")
	}
	if text := a.loadSitePHPIni(live.Domain); text != "" {
		if err := a.saveSitePHPIni(domain, text); err != nil {
			return err
		}
	}
	if len(m.Extensions) > 0 {
		if err := a.setSiteExtensions(site, m.Extensions); err != nil {
			log.Printf("%s: %v", domain, err)
		}
	}
	now, _ := a.siteMetaOf(domain)
	now.NoPrograms = m.NoPrograms
	if err := a.saveWebRules(domain, rulesForCopy(a.loadWebRules(live.Domain))); err != nil {
		return err
	}
	if text := a.loadExtraNginx(live.Domain); text != "" {
		if _, err := nginxrules.Build(text); err == nil {
			_ = a.saveExtraNginx(domain, text)
			if a.applySite(now, a.hasCert(domain), false) != nil {
				_ = a.saveExtraNginx(domain, "")
			}
		}
	}
	if err := a.applySite(now, a.hasCert(domain), false); err != nil {
		return err
	}
	if live.Backend == "apache" && apacheInstalled() {
		return a.setBackend(site, "apache")
	}
	return nil
}

// rulesForCopy leaves out what would send visitors of the copy to the live website, or
// make browsers refuse it before it has a certificate.
func rulesForCopy(r WebRules) WebRules {
	r.HSTS = false
	list := []WebRedirect{}
	for _, d := range r.Redirects {
		if strings.HasPrefix(d.To, "/") {
			list = append(list, d)
		}
	}
	r.Redirects = list
	return r
}

// testCertificate asks for one when the name leads here already.
func (a *App) testCertificate(domain string) bool {
	if a.hasCert(domain) {
		return true
	}
	if !a.leadsHere(domain) || !letsEncryptAccount() {
		return false
	}
	res := a.issueCert(domain, "", a.lookUpNames(domain))
	if !res.OK {
		log.Printf("%s: %s", domain, res.Reason)
	}
	return res.OK
}

func (a *App) leadsHere(domain string) bool {
	ips, err := net.LookupHost(domain)
	if err != nil {
		return false
	}
	own := certs.PublicIPs()
	for _, ip := range ips {
		if system.Has(own, ip) || a.tunnelOn() && web.IsCloudflare(ip) {
			return true
		}
	}
	return false
}

// fillTestCopy brings files and data of the live website into the copy, and removes what
// was there. WordPress of the copy must not run before it has a database of its own.
func (a *App) fillTestCopy(live, domain string) error {
	done, err := workOnFiles(domain)
	if err != nil {
		return err
	}
	defer done()
	from, err := a.placeOf(live)
	if err != nil {
		return err
	}
	if err := a.canCopy(from); err != nil {
		return err
	}
	home, siteurl, err := wpAddress(from.root)
	if err != nil {
		return err
	}
	a.cache.invalidate("sites")
	site, ok := a.findSite(domain)
	m, known := a.siteMetaOf(domain)
	if !ok || !known || m.Test == nil || m.Test.Of != live {
		return errors.New("the test copy is no longer there")
	}
	rel, err := filepath.Rel(from.site.Root, from.root)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)
	root := filepath.Join(site.Root, filepath.FromSlash(rel))
	fromFolder, toFolder := siteFolder(a.cfg.WebRoot, live), siteFolder(a.cfg.WebRoot, domain)
	hosts := quotedHosts(a.siteHosts(live))
	c := &treeCopy{a: a, from: from.site.Root, to: site.Root, skip: ownFiles(rel), change: retargetFiles(hosts, domain, fromFolder, toFolder)}
	// Somebody may have worked in the copy as root.
	defer siteuser.Relock(site.Root)
	real, err := a.realPath(site.Root)
	if err == nil {
		err = siteuser.Give(real)
	}
	if err != nil {
		return err
	}
	if err := c.dropOthers(""); err != nil {
		return err
	}
	if err := c.run(); err != nil {
		return fmt.Errorf("the files were not copied: %w", err)
	}
	when := time.Now()
	t, password, err := a.testDatabase(domain, *m.Test, from.db)
	if err != nil {
		return err
	}
	if err := a.loadDatabase(context.Background(), domain, t.DB, t.DBUser, password, func(w io.Writer) error { return dumpLocal(context.Background(), from.db, nil, w) }); err != nil {
		return fmt.Errorf("the database was not copied: %w", err)
	}
	if err := a.testSettings(from, root, site, dbChange{OldDB: from.db, DB: t.DB, User: t.DBUser, Password: password}, hosts, domain, fromFolder, toFolder); err != nil {
		return err
	}
	if err := writeMUPlugin(muPlugin(root, "hostq-copy.php"), assets.CopyPlugin); err != nil {
		return err
	}
	if err := opensDatabase(root, t.DB); err != nil {
		return fmt.Errorf("the copy could change the live website: %w", err)
	}
	newHome := atHost(home, domain, site.SSL)
	for _, name := range []string{"WP_HOME", "WP_SITEURL"} { // these are stronger than the database
		if wpHas(root, name) {
			if out, err := wpExec(root, "config", "set", name, strings.TrimRight(atHost(map[string]*url.URL{"WP_HOME": home, "WP_SITEURL": siteurl}[name], domain, site.SSL).String(), "/"), "--type=constant"); err != nil {
				return wpReason(out, err)
			}
		}
	}
	for _, name := range []string{"WP_REDIS_PATH", "WP_REDIS_SCHEME"} {
		_, _ = wpExec(root, "config", "delete", name, "--type=constant", "--quiet")
	}
	if out, err := wpExec(root, "config", "set", "WP_ENVIRONMENT_TYPE", "staging", "--type=constant"); err != nil {
		return wpReason(out, err)
	}
	if err := swapAddress(root, home, siteurl, newHome, atHost(siteurl, domain, site.SSL), fromFolder, toFolder, false); err != nil {
		return err
	}
	t.When = when.UTC()
	a.withConfigLock(func() { err = a.saveTest(domain, t) })
	a.cache.invalidate("sites", newsKey(domain), wpStateKey(domain))
	return err
}

func wpHas(root, constant string) bool {
	_, err := wpExec(root, "config", "has", constant, "--type=constant")
	return err == nil
}

// saveTest needs the configuration lock.
func (a *App) saveTest(domain string, t TestCopy) error {
	m, ok := a.siteMetaOf(domain)
	if !ok || m.Test == nil {
		return errors.New("the test copy is no longer there")
	}
	m.Test = &t
	return a.saveSiteMeta(m)
}

// testDatabase makes an empty database for the copy, or empties the one it has.
func (a *App) testDatabase(domain string, t TestCopy, live string) (TestCopy, string, error) {
	if t.DB == "" {
		db, user, password, err := a.newSiteDatabase(domain)
		if err != nil {
			return t, "", err
		}
		t.DB, t.DBUser = db, user
		a.withConfigLock(func() { err = a.saveTest(domain, t) })
		return t, password, err
	}
	if t.DB == live || !dbNameRe.MatchString(t.DB) || !a.siteAttachedDBs(domain)[t.DB] || a.sharedWith(domain, t.DB) != "" {
		return t, "", fmt.Errorf("the database %s does not belong to the test copy alone, so hostQ does not empty it", t.DB)
	}
	password := randomToken()[:24]
	_, err := runSQL("DROP DATABASE IF EXISTS " + sqlIdent(t.DB) + ";" + createDBSQL(t.DB) + setUserSQL(t.DBUser, password) + grantSQL(t.DB, t.DBUser) + "FLUSH PRIVILEGES;")
	if err == nil {
		a.rememberCred(t.DBUser, password, domain)
	}
	return t, password, err
}

// testSettings writes wp-config.php of the copy, and looks if WordPress reads it that way.
func (a *App) testSettings(from wpPlace, root string, site Site, ch dbChange, hosts []string, domain, fromFolder, toFolder string) error {
	data, err := a.readSmall(from.config)
	if err != nil {
		return err
	}
	text, ok := swapDatabase(string(data), ch)
	if !ok {
		return errors.New("hostQ could not change the database in wp-config.php")
	}
	where := filepath.Join(root, "wp-config.php")
	if err := a.putEntry(strings.NewReader(retarget(text, hosts, domain, fromFolder, toFolder)), where, false, 0640, time.Time{}); err != nil {
		return err
	}
	a.closeSecrets(site.Domain)
	if got := wpValue(root, "config", "get", "DB_NAME"); got != ch.DB {
		_ = siteuser.AsFileOwner(where, func() { _ = os.Remove(where) })
		return errors.New("wp-config.php takes the database from somewhere else, so the copy would use the live one. hostQ stopped here")
	}
	return nil
}

func (a *App) refreshTestCopy(live string) (string, error) {
	m, ok := a.testCopyOf(live)
	if !ok {
		return "", errors.New("there is no test copy")
	}
	done, err := workOnFiles(live)
	if err != nil {
		return "", err
	}
	defer done()
	if err := a.fillTestCopy(live, m.Domain); err != nil {
		return "", err
	}
	return "The test copy is the same as " + live + " again.", nil
}

// dropTestCopy deletes the copy with its database.
func (a *App) dropTestCopy(m SiteMeta) (string, error) {
	if m.Test == nil {
		return "", errors.New("this is not a test copy")
	}
	site, ok := a.findSite(m.Domain)
	if !ok {
		return "", errors.New("the test copy is no longer there")
	}
	db := m.Test.DB
	if !a.siteAttachedDBs(m.Domain)[db] || a.sharedWith(m.Domain, db) != "" {
		db = ""
	}
	var err error
	a.withConfigLock(func() { _, err = a.deleteSite(site) })
	if err != nil {
		return "", err
	}
	if db != "" {
		if err := a.dropDatabase(db); err != nil {
			return "", fmt.Errorf("the copy is gone, but its database %s is still there: %w", db, err)
		}
	}
	go func() { _ = a.emptyTrash() }()
	return "The test copy " + m.Domain + " was deleted.", nil
}

// ---- Putting it live ---------------------------------------------------------------------------------

// liveNews is what the live website got since the copy was made.
type liveNews struct {
	Orders   int  `json:"orders"`
	Comments int  `json:"comments"`
	Users    int  `json:"users"`
	Pages    int  `json:"pages"`
	Others   int  `json:"others"`
	OK       bool `json:"-"`
}

func (n liveNews) Total() int { return n.Orders + n.Comments + n.Users + n.Pages + n.Others }

func (n liveNews) String() string {
	parts := []string{}
	for _, p := range []struct {
		n    int
		name string
	}{{n.Orders, "new or changed order"}, {n.Comments, "comment"}, {n.Users, "user"}, {n.Pages, "changed page"}, {n.Others, "other item"}} {
		if p.n > 0 {
			parts = append(parts, certs.Plural(p.n, p.name))
		}
	}
	if len(parts) > 1 {
		return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
	}
	return strings.Join(parts, "")
}

const newsCode = `global $wpdb; $t = '{{WHEN}}'; $n = array();
$n['orders'] = (int) $wpdb->get_var("SELECT COUNT(*) FROM $wpdb->posts WHERE post_type = 'shop_order' AND post_status <> 'auto-draft' AND GREATEST(post_date_gmt, post_modified_gmt) > '$t'");
if ($wpdb->get_var("SHOW TABLES LIKE '{$wpdb->prefix}wc_orders'")) {
	$n['orders'] = max($n['orders'], (int) $wpdb->get_var("SELECT COUNT(*) FROM {$wpdb->prefix}wc_orders WHERE type = 'shop_order' AND status <> 'auto-draft' AND GREATEST(date_created_gmt, COALESCE(date_updated_gmt, date_created_gmt)) > '$t'"));
}
$n['comments'] = (int) $wpdb->get_var("SELECT COUNT(*) FROM $wpdb->comments WHERE comment_type NOT IN ('order_note','action_log') AND comment_date_gmt > '$t'");
$n['users'] = (int) $wpdb->get_var("SELECT COUNT(*) FROM $wpdb->users WHERE user_registered > '$t'");
$n['pages'] = (int) $wpdb->get_var("SELECT COUNT(*) FROM $wpdb->posts WHERE post_type IN ('post','page','product') AND post_status NOT IN ('auto-draft','inherit') AND post_modified_gmt > '$t'");
$n['others'] = (int) $wpdb->get_var("SELECT COUNT(*) FROM $wpdb->posts WHERE post_type NOT IN ('post','page','product','shop_order','shop_order_refund','shop_order_placehold','revision','customize_changeset','oembed_cache','scheduled-action') AND post_status <> 'auto-draft' AND post_modified_gmt > '$t'");
echo 'HOSTQ-NEWS' . json_encode($n);`

func newsKey(domain string) string { return "copynews:" + domain }

func newsSince(root string, when time.Time) (n liveNews) {
	out := wpValue(root, "eval", strings.Replace(newsCode, "{{WHEN}}", when.UTC().Format("2006-01-02 15:04:05"), 1))
	i := strings.Index(out, "HOSTQ-NEWS{")
	if i < 0 {
		return n
	}
	n.OK = json.NewDecoder(strings.NewReader(out[i+len("HOSTQ-NEWS"):])).Decode(&n) == nil
	return n
}

// codeFolders become exactly as in the copy. Other files are added. They replace one of the
// live website only when somebody changed them in the copy, and the data goes over too.
var codeFolders = []string{"wp-admin", "wp-includes", "wp-content/plugins", "wp-content/themes", "wp-content/mu-plugins"}

// codeOf: what belongs to WordPress, its plugins and its themes.
func codeOf(wp string) func(rel string) bool {
	return func(rel string) bool {
		if path.Dir(rel) == path.Clean(wp) && coreFile(path.Base(rel)) {
			return true
		}
		for _, part := range append([]string{"wp-content/languages"}, codeFolders...) {
			if p := path.Join(wp, part); rel == p || strings.HasPrefix(rel, p+"/") {
				return true
			}
		}
		return false
	}
}

// staysLive also keeps the settings for the server at the top of the live website.
func staysLive(wp string) func(rel string) bool {
	own := ownFiles(wp)
	return func(rel string) bool {
		dir := path.Dir(rel)
		return own(rel) || addressFiles[path.Base(rel)] && (dir == "." || dir == path.Clean(wp))
	}
}

// closeForNow shows the page for maintenance of WordPress, for an hour at most. Only hostQ
// still sees the website, to find out if it works.
func closeForNow(root, host string) error {
	p := filepath.Join(root, ".maintenance")
	text := fmt.Sprintf("<?php // hostQ puts a test copy live\n$upgrading = isset($_SERVER['HTTP_X_HOSTQ_LOOK']) && hash_equals('%x', hash('sha256', $_SERVER['HTTP_X_HOSTQ_LOOK'])) ? 0 : %d;\n",
		sha256.Sum256([]byte(lookKey(host))), time.Now().Add(50*time.Minute).Unix())
	var err error
	if e := siteuser.AsFileOwner(root, func() { err = system.WriteFileAtomic(p, []byte(text), 0644) }); e != nil {
		return e
	}
	return err
}

// putLive brings the copy into the live website: the code, and with data also the
// database. seen is how many new things the administrator knows would be lost.
func (a *App) putLive(live string, data bool, seen int) (msg string, err error) {
	m, ok := a.testCopyOf(live)
	if !ok {
		return "", errors.New("there is no test copy")
	}
	for _, d := range []string{live, m.Domain} {
		done, err := workOnFiles(d)
		if err != nil {
			return "", err
		}
		defer done()
	}
	to, err := a.placeOf(live)
	if err != nil {
		return "", err
	}
	from, err := a.placeOf(m.Domain)
	if err != nil {
		return "", err
	}
	if from.db == to.db || from.db != m.Test.DB || !a.siteAttachedDBs(m.Domain)[from.db] {
		return "", errors.New("the copy uses another database than the one hostQ gave it, so nothing was changed")
	}
	if err := a.canCopy(to); err != nil {
		return "", fmt.Errorf("nothing was changed: %w", err)
	}
	rel, err := filepath.Rel(from.site.Root, from.root)
	if relLive, e := filepath.Rel(to.site.Root, to.root); err != nil || e != nil || rel != relLive {
		return "", errors.New("WordPress is in another folder than in the copy, so nothing was changed")
	}
	rel = filepath.ToSlash(rel)
	home, siteurl, err := wpAddress(to.root)
	if err != nil {
		return "", err
	}
	front := a.siteHome(to.site, to.root)
	before, host := a.lookAtSite(to.site, front, front+"wp-login.php"), to.site.Domain
	if u, err := url.Parse(front); err == nil {
		host = u.Hostname()
	}
	if look := openPage(a.siteHome(from.site, from.root), from.site.SSL); !look.works() {
		return "", errors.New("the front page of the copy does not work, so nothing was changed")
	}
	user, password := "", ""
	if data {
		if err := opensDatabase(to.root, to.db); err != nil {
			return "", fmt.Errorf("nothing was changed: %w", err)
		}
		user, password = wpValue(to.root, "config", "get", "DB_USER"), wpValue(to.root, "config", "get", "DB_PASSWORD")
		hello := func(w io.Writer) error { _, err := io.WriteString(w, "SELECT 1;\n"); return err }
		if err := a.loadDatabase(context.Background(), live, to.db, user, password, hello); err != nil {
			return "", fmt.Errorf("nothing was changed, because the database of %s does not open with the login in its wp-config.php: %w", live, err)
		}
		// From here on, nobody can order something that would be lost.
		if err := closeForNow(to.root, host); err != nil {
			return "", err
		}
		defer dropMaintenance(to.root)
		if n := newsSince(to.root, m.Test.When); !n.OK || n.Total() > seen {
			a.cache.invalidate(newsKey(m.Domain))
			return "", fmt.Errorf("nothing was changed: %s got %s since the copy was made, and would lose them", live, firstText(n.String(), "new things that hostQ could not count"))
		}
	}
	backup, err := a.createSiteBackup(to.site)
	if err == nil && data && !backupHolds(backup, to.db) {
		err = fmt.Errorf("the database %s is not in it", to.db)
	}
	if err != nil {
		return "", fmt.Errorf("nothing was changed, because the backup failed: %w", err)
	}
	mode := "files"
	if data {
		mode = "full"
	}
	defer siteuser.Relock(to.site.Root)
	if err = closeForNow(to.root, host); err == nil {
		err = a.bringLive(m, from, to, rel, data, user, password, home, siteurl)
	}
	a.forgetObjects(to.site)
	_ = a.clearPages(to.site, nil)
	if err == nil {
		if why := nowWrong(to.site, before); why != "" {
			err = errors.New(why)
		}
	}
	if err != nil { // still closed, so the backup is not older than the last order
		e := a.takeBack(to.site, backup, mode, rel)
		dropMaintenance(to.root)
		if e != nil {
			return "", fmt.Errorf("it did not work: %v. The website could not be put back completely either: %w. The backup is %s", err, e, filepath.Base(backup))
		}
		if errors.Is(err, os.ErrPermission) {
			err = fmt.Errorf("%w. Some files of %s do not belong to it. Use Fix permissions on the website, then try again", err, live)
		}
		return "", fmt.Errorf("it did not work, and %s is as it was before: %w", live, err)
	}
	t := *m.Test
	t.PutLive = time.Now().UTC()
	dropMaintenance(to.root)
	a.fillCache(to.site)
	if data {
		t.When = t.PutLive
	}
	a.withConfigLock(func() { err = a.saveTest(m.Domain, t) })
	a.cache.invalidate(newsKey(m.Domain), wpStateKey(live))
	if err != nil {
		log.Printf("%s: %v", m.Domain, err)
	}
	return "The test copy is live on " + live + ". The backup " + filepath.Base(backup) + " is from before that.", nil
}

func (a *App) bringLive(m SiteMeta, from, to wpPlace, rel string, data bool, user, password string, home, siteurl *url.URL) error {
	fromFolder, toFolder := siteFolder(a.cfg.WebRoot, m.Domain), siteFolder(a.cfg.WebRoot, to.site.Domain)
	c := &treeCopy{a: a, from: from.site.Root, to: to.site.Root, skip: staysLive(rel), change: retargetFiles([]string{m.Domain}, home.Host, fromFolder, toFolder)}
	stays, code := c.skip, codeOf(rel)
	c.skip = func(p string) bool {
		if stays(p) || code(p) {
			return stays(p)
		}
		// A file like db.php in wp-content belongs to a plugin that may not be on there.
		if !data && path.Dir(p) == path.Join(rel, "wp-content") && path.Ext(p) == ".php" && path.Base(p) != "index.php" {
			return true
		}
		// Another WordPress in a folder of this one goes its own way.
		return p != rel && system.PathTaken(filepath.Join(to.site.Root, filepath.FromSlash(p), "wp-load.php"))
	}
	c.keep = func(p string, info os.FileInfo) bool {
		return !code(p) && (!data || !info.ModTime().After(m.Test.When))
	}
	for _, part := range codeFolders {
		if err := c.dropOthers(path.Join(rel, part)); err != nil {
			return err
		}
	}
	if err := c.run(); err != nil {
		return err
	}
	if !data {
		out, err := wpExec(to.root, "core", "update-db")
		if err != nil {
			return wpReason(out, err)
		}
		_, _ = wpExec(to.root, wpForgetLinks...)
		return nil
	}
	prefix := wpValue(to.root, "config", "get", "table_prefix")
	if !prefixRe.MatchString(prefix) || wpValue(from.root, "config", "get", "table_prefix") != prefix {
		return errors.New("the tables of the copy have other names than those of the live website")
	}
	mine, err := tablesOf(from.db)
	if err != nil {
		return err
	}
	there, err := tablesOf(to.db)
	if err != nil {
		return err
	}
	without := liveTables(mine, there, prefix)
	cron, err := runSQL("SELECT HEX(option_value) FROM " + sqlIdent(to.db) + "." + sqlIdent(prefix+"options") + " WHERE option_name='cron';")
	if err != nil {
		return err
	}
	if err := a.loadDatabase(context.Background(), to.site.Domain, to.db, user, password, func(w io.Writer) error { return dumpLocal(context.Background(), from.db, without, w) }); err != nil {
		return fmt.Errorf("the database was not copied: %w", err)
	}
	if err := keepCron(to, prefix, strings.TrimSpace(cron)); err != nil {
		return err
	}
	oldHome, oldSite, err := wpAddress(from.root)
	if err != nil {
		return err
	}
	return swapAddress(to.root, oldHome, oldSite, home, siteurl, fromFolder, toFolder, true)
}

var liveTableRe = regexp.MustCompile(`_(?:actionscheduler_[a-z]+|woocommerce_sessions|mailpoet_[a-z_]+)$`)

var prefixRe = regexp.MustCompile(`^[A-Za-z0-9_$]{1,40}$`)

// liveTables are those that do not come from the copy. The planned work of a shop in the
// copy is old: with it, customers would get the same bill once more. And another WordPress
// in the same database has nothing to do with the copy.
func liveTables(mine, there []string, prefix string) (keep []string) {
	prefixes := []string{}
	for _, t := range append(append([]string{}, mine...), there...) {
		if p := strings.TrimSuffix(t, "options"); p != t && (system.Has(mine, p+"posts") || system.Has(there, p+"posts")) {
			prefixes = append(prefixes, p)
		}
	}
	for _, t := range mine {
		best := ""
		for _, p := range append(prefixes, prefix) {
			if strings.HasPrefix(t, p) && len(p) > len(best) {
				best = p
			}
		}
		if best != "" && best != prefix || liveTableRe.MatchString(t) && system.Has(there, t) {
			keep = append(keep, t)
		}
	}
	return keep
}

// keepCron brings the planned tasks of the live website back. In the copy none ever ran, so
// all that is done already would start again. Only what repeats and is new in the copy, for
// example of a new plugin, comes along.
func keepCron(to wpPlace, prefix, cron string) error {
	if cron == "" || strings.Trim(cron, "0123456789ABCDEFabcdef") != "" {
		return nil
	}
	if _, err := runSQL("REPLACE INTO " + sqlIdent(to.db) + "." + sqlIdent(prefix+"options") + " (option_name, option_value, autoload) VALUES ('hostq_live_cron', CONVERT(UNHEX('" + cron + "') USING utf8mb4), 'no');"); err != nil {
		return fmt.Errorf("the planned tasks were not kept: %w", err)
	}
	out, err := wpExec(to.root, "eval", cronCode)
	if err == nil && !strings.Contains(out, "HOSTQ-CRON") {
		err = errors.New("WordPress did not finish")
	}
	if err != nil {
		return fmt.Errorf("the planned tasks were not kept: %w", wpReason(out, err))
	}
	return nil
}

const cronCode = `global $wpdb; $read = function ($name) use ($wpdb) {
	$v = maybe_unserialize($wpdb->get_var($wpdb->prepare("SELECT option_value FROM $wpdb->options WHERE option_name = %s", $name)));
	return is_array($v) ? $v : array();
};
$live = $read('hostq_live_cron'); $known = array();
foreach ($live as $hooks) { if (is_array($hooks)) { $known += $hooks; } }
foreach ($read('cron') as $when => $hooks) {
	foreach (is_array($hooks) ? array_diff_key($hooks, $known) : array() as $hook => $events) {
		foreach ((array) $events as $key => $event) { if (!empty($event['schedule'])) { $live[$when][$hook][$key] = $event; } }
	}
}
uksort($live, 'strnatcasecmp');
$wpdb->update($wpdb->options, array('option_value' => serialize($live)), array('option_name' => 'cron'));
$wpdb->delete($wpdb->options, array('option_name' => 'hostq_live_cron'));
wp_cache_delete('alloptions', 'options'); wp_cache_delete('cron', 'options'); echo 'HOSTQ-CRON';`

// takeBack restores the backup, and removes code that is not in it.
func (a *App) takeBack(site Site, backup, mode, rel string) error {
	if err := a.restoreBackup(site, backup, mode); err != nil {
		return err
	}
	known, files, err := namesInBackup(backup)
	if err != nil {
		return err
	}
	code, there := codeOf(rel), false
	for name := range known {
		there = there || strings.HasPrefix(name, files+"/") && code(strings.TrimPrefix(name, files+"/"))
	}
	if !there {
		return errors.New("WordPress is not in the backup where hostQ looked for it, so new files stayed")
	}
	dir, err := siteuser.OpenDir(site.Root)
	if err != nil {
		return err
	}
	more := []string{}
	newFiles(dir, files, known, func(name string) {
		for _, part := range codeFolders {
			if strings.HasPrefix(name, path.Join(files, rel, part)+"/") {
				more = append(more, strings.TrimPrefix(name, files+"/"))
			}
		}
	})
	if e := siteuser.AsFileOwner(site.Root, func() {
		for _, name := range more {
			if e := os.Remove(filepath.Join(site.Root, filepath.FromSlash(name))); err == nil && !os.IsNotExist(e) {
				err = e
			}
			for dir := path.Dir(name); dir != "." && !known[files+"/"+dir]; dir = path.Dir(dir) {
				if os.Remove(filepath.Join(site.Root, filepath.FromSlash(dir))) != nil {
					break // something else is in it
				}
			}
		}
	}); e != nil {
		return e
	}
	return err
}

// namesInBackup also says where the web folder is in there.
func namesInBackup(backup string) (known map[string]bool, files string, err error) {
	zr, err := zip.OpenReader(backup)
	if err != nil {
		return nil, "", err
	}
	defer zr.Close()
	known = map[string]bool{}
	for _, f := range zr.File {
		known[strings.TrimSuffix(f.Name, "/")] = true
	}
	return known, path.Join("files", readManifest(zr.File)["webFolder"]), nil
}

func backupHolds(backup, db string) bool {
	zr, err := zip.OpenReader(backup)
	if err != nil {
		return false
	}
	defer zr.Close()
	m := readManifest(zr.File)
	return m["missing"] == "" && system.Has(strings.Fields(m["databases"]), db)
}

// ---- The page -----------------------------------------------------------------------------------------------

type CopyView struct {
	Live, Name  string // Name is the copy, "" when there is none
	Here        bool   // the page belongs to the copy
	Gone        bool   // the live website is no longer there
	Test        TestCopy
	SSL, DNS    bool
	Tunnel      bool
	IPs         []string
	News        liveNews
	Suggest     string
	LiveAddress string
}

func (a *App) copyView(site Site) CopyView {
	v := CopyView{Live: site.Domain, IPs: certs.PublicIPs(), Tunnel: a.tunnelOn()}
	m, ok := a.loadSiteMeta(site.Domain)
	if v.Here = ok && m.Test != nil; v.Here {
		v.Live = m.Test.Of
	} else if m, ok = a.testCopyOf(site.Domain); !ok {
		v.Suggest = "staging." + site.Domain
		return v
	}
	v.Name, v.Test = m.Domain, *m.Test
	if c, ok := a.findSite(m.Domain); ok {
		v.SSL = c.SSL
	}
	if v.DNS = v.SSL; !v.DNS {
		_, err := net.LookupHost(m.Domain)
		v.DNS = err == nil
	}
	live, ok := a.findSite(v.Live)
	if v.Gone = !ok; v.Gone {
		return v
	}
	if old, ok := a.cache.get(newsKey(m.Domain)); ok {
		v.News = old.(liveNews)
	} else if root, ok := a.siteWP(live); ok {
		v.News = newsSince(root, m.Test.When)
		a.cache.set(newsKey(m.Domain), v.News, time.Minute)
	}
	return v
}

func (a *App) copyTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	if customer {
		return res, errors.New("only the administrator can do this")
	}
	live := site.Domain
	if m, ok := a.loadSiteMeta(site.Domain); ok && m.Test != nil {
		live = m.Test.Of
	}
	switch action {
	case "wp-copy-make":
		res.msg, err = a.makeTestCopy(site, r.FormValue("name"))
	case "wp-copy-again":
		res.msg, err = a.refreshTestCopy(live)
	case "wp-copy-code":
		res.msg, err = a.putLive(live, false, 0)
	case "wp-copy-all":
		seen, _ := strconv.Atoi(r.FormValue("seen"))
		res.msg, err = a.putLive(live, true, seen)
	case "wp-copy-delete":
		m, ok := a.testCopyOf(live)
		if !ok {
			return res, errors.New("there is no test copy")
		}
		if res.msg, err = a.dropTestCopy(m); err == nil {
			res.site = live
		}
	default:
		err = errUnknownAction
	}
	return res, err
}
