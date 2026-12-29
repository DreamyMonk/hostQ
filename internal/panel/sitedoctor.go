package panel

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Site Doctor looks for the problems people most often ask about and offers a
// fix for each. Checks change nothing. Fixes run only when somebody presses
// their button. "hostq doctor" is something else: it repairs the web server.

type DoctorFix struct {
	Action, Value, Label, Confirm string
	Link                          string // a page to open instead of an action
	Primary                       bool
}

type DoctorCheck struct {
	Level  string // ok, info, warn or bad
	Title  string
	Text   string
	Detail string // the technical part
	Fixes  []DoctorFix
	Server bool   // about the server, not this website
	Tell   string // a stable name, if it is worth an alert
}

type DoctorReport struct {
	When   time.Time
	WP     string // folder of WordPress, "" when there is none
	Checks []DoctorCheck
	Admins []WordPressUser
	Debug  bool
}

// Bad counts what needs attention.
func (r DoctorReport) Bad() (n int) {
	for _, c := range r.Checks {
		if c.Level == "bad" || c.Level == "warn" {
			n++
		}
	}
	return n
}

// ---- The last PHP error, in plain words ------------------------------------

type PHPError struct {
	When    time.Time
	Raw     string
	File    string
	Kind    string // plugin, theme or ""
	Slug    string
	Meaning string
	Limit   bool // more memory or time would help
}

var (
	phpFatalRe  = regexp.MustCompile(`PHP (?:Fatal|Parse|Recoverable fatal) error:\s*(.*)`)
	phpFileRe   = regexp.MustCompile(` in (/[^\s:"]+\.php)(?::(\d+)| on line (\d+))?`)
	wpPartRe    = regexp.MustCompile(`/wp-content/(plugins|themes|mu-plugins)/([^/\s:"]+)`)
	nginxTimeRe = regexp.MustCompile(`^(\d{4}/\d\d/\d\d \d\d:\d\d:\d\d)`)
	phpTimeRe   = regexp.MustCompile(`^\[(\d\d-[A-Z][a-z]{2}-\d{4} \d\d:\d\d:\d\d)(?: ([A-Za-z_/+-]+))?\]`)
	wpSlugRe    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,100}$`)
	secretRe    = regexp.MustCompile(`(?i)((?:pass(?:word|wd)?|token|secret|api_?key|authorization|cookie)["'\]]*\s*(?:=>|[=:])\s*)\S+`)
)

// phpErrorOf reads one line of a log.
func phpErrorOf(line string) (PHPError, bool) {
	m := phpFatalRe.FindStringSubmatch(line)
	if m == nil {
		return PHPError{}, false
	}
	e := PHPError{Raw: strings.TrimSpace(m[1])}
	if i := strings.Index(e.Raw, `" while reading`); i >= 0 {
		e.Raw = e.Raw[:i]
	}
	e.Raw = secretRe.ReplaceAllString(system.Shorten(e.Raw, 600), "${1}[hidden]")
	if t := nginxTimeRe.FindStringSubmatch(line); t != nil {
		e.When, _ = time.ParseInLocation("2006/01/02 15:04:05", t[1], time.Local)
	} else if t := phpTimeRe.FindStringSubmatch(line); t != nil {
		zone := time.UTC
		if z, err := time.LoadLocation(t[2]); err == nil && t[2] != "" {
			zone = z
		}
		e.When, _ = time.ParseInLocation("02-Jan-2006 15:04:05", t[1], zone)
	}
	if f := phpFileRe.FindStringSubmatch(e.Raw); f != nil {
		e.File = f[1]
	}
	if p := wpPartRe.FindStringSubmatch(e.File); p != nil && wpSlugRe.MatchString(p[2]) {
		switch p[1] {
		case "plugins":
			e.Kind, e.Slug = "plugin", strings.TrimSuffix(p[2], ".php")
		case "themes":
			e.Kind, e.Slug = "theme", p[2]
		}
	}
	low := strings.ToLower(e.Raw)
	switch {
	case strings.Contains(low, "allowed memory size"):
		e.Meaning, e.Limit = "PHP ran out of memory while it built a page.", true
	case strings.Contains(low, "maximum execution time"):
		e.Meaning, e.Limit = "A page took too long, so PHP stopped it.", true
	case strings.Contains(low, "syntax error"), strings.Contains(low, "unexpected token"):
		e.Meaning = "A PHP file has a typing mistake, usually from a manual edit or an upload that broke off."
	case strings.Contains(low, "cannot redeclare"), strings.Contains(low, "cannot declare class"):
		e.Meaning = "The same code is loaded twice. Two plugins may contain it, or one is installed twice."
	case strings.Contains(low, "undefined function mysql"), strings.Contains(low, "undefined function curl"), strings.Contains(low, "undefined function mb_"), strings.Contains(low, "undefined function image"), strings.Contains(low, "undefined function simplexml"):
		e.Meaning = "A PHP extension that this website needs is not installed. Add it under Advanced, PHP."
	case strings.Contains(low, "undefined function"), strings.Contains(low, "undefined method"), strings.Contains(low, "not found"), strings.Contains(low, "failed opening required"):
		e.Meaning = "A piece of code is missing. Often an update stopped halfway, or a plugin does not fit this PHP or WordPress version."
	case strings.Contains(low, "typeerror"), strings.Contains(low, "argumentcounterror"), strings.Contains(low, "deprecated"), strings.Contains(low, "must be of type"), strings.Contains(low, "unsupported operand"):
		e.Meaning = "Some code is not ready for the PHP version of this website. Update it, or choose an older PHP version."
	case strings.Contains(low, "permission denied"):
		e.Meaning = "PHP may not read or write one of the website's own files. Reset the file permissions."
	default:
		e.Meaning = "A PHP file stopped with an error."
	}
	return e, true
}

// lastPHPError looks through the error logs of a website for the newest error.
func (a *App) lastPHPError(site Site, wp string) (last PHPError, ok bool) {
	lines := []string{}
	for _, kind := range []string{"error", "apache"} {
		if chunk, err := readLog(siteLogPath(site.Domain, kind), -1); err == nil {
			lines = append(lines, chunk.Lines...)
		}
	}
	if wp != "" {
		read := func() {
			for _, p := range []string{debugLogPath(wp), filepath.Join(wp, "wp-content", "debug.log")} {
				if a.staysInWebRoot(p) {
					if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() {
						if chunk, err := readLog(p, -1); err == nil {
							lines = append(lines, chunk.Lines...)
						}
					}
				}
			}
		}
		if a.ownUser(site.Domain) { // its folders can be links to those of another website
			_ = siteuser.AsFileOwner(site.Root, read)
		} else {
			read()
		}
	}
	for _, line := range lines {
		if e, found := phpErrorOf(line); found && (!ok || !e.When.Before(last.When)) {
			last, ok = e, true
		}
	}
	return last, ok
}

// debugLogPath is where the error details of WordPress go. Nginx refuses files
// that start with a dot, so visitors cannot read it.
func debugLogPath(wp string) string { return filepath.Join(wp, ".hostq-debug.log") }

var wpDebugOnRe = regexp.MustCompile(`(?mi)^\s*define\s*\(\s*['"]WP_DEBUG['"]\s*,\s*(true|1)\s*\)`)

func (a *App) wpConfig(wp string) string {
	for _, dir := range []string{wp, filepath.Dir(wp)} {
		if data, err := a.readSmall(filepath.Join(dir, "wp-config.php")); err == nil {
			return string(data)
		}
	}
	return ""
}

// ---- Addresses and redirects -----------------------------------------------

// addressProblem compares the two addresses WordPress stores with how the
// website is really reached. want is the pair that would work.
func (a *App) addressProblem(site Site, home, siteurl string) (problem string, wantHome, wantSite string) {
	h, err1 := url.Parse(home)
	s, err2 := url.Parse(siteurl)
	if err1 != nil || err2 != nil || h.Host == "" || s.Host == "" {
		return "WordPress has no complete address.", "", ""
	}
	host, scheme := site.Domain, "http"
	if site.SSL {
		scheme = "https"
	}
	if _, err := a.ownAddress(site.Domain, home); err == nil {
		host = strings.ToLower(h.Host)
	}
	switch {
	case !strings.EqualFold(h.Host, host), func() bool { _, err := a.ownAddress(site.Domain, siteurl); return err != nil }():
		problem = "WordPress sends visitors to another domain."
	case !strings.EqualFold(h.Host, s.Host):
		problem = "One address has www and the other does not. That can cause endless redirects and sign-in problems."
	case h.Scheme != s.Scheme:
		problem = "One address uses https and the other http. That can cause endless redirects."
	case site.SSL && h.Scheme == "http":
		problem = "HTTPS works, but WordPress still uses http. Images can be missing and sign-in can fail."
	case !site.SSL && h.Scheme == "https":
		return "WordPress uses https, but this server has no certificate for the website. Set up HTTPS to fix it. If Cloudflare is in front, also set its SSL mode to Full (strict).", "", ""
	default:
		return "", "", ""
	}
	h.Scheme, s.Scheme, h.Host, s.Host = scheme, scheme, host, host
	return problem, strings.TrimRight(h.String(), "/"), strings.TrimRight(s.String(), "/")
}

// followRedirects opens the front page and reports a loop. ask answers one address.
func followRedirects(start string, ask func(*url.URL) (int, string)) (code int, loop bool, last string) {
	seen := map[string]bool{}
	at, err := url.Parse(start)
	for i := 0; err == nil && i < 10; i++ {
		if seen[at.String()] {
			return code, true, at.String()
		}
		seen[at.String()] = true
		var to string
		if code, to = ask(at); code < 300 || code > 399 || to == "" {
			return code, false, at.String()
		}
		var next *url.URL
		if next, err = at.Parse(to); err == nil {
			next.Fragment = ""
			at = next
		}
	}
	return code, err == nil, start
}

// openLocal asks this server for an address, if it is one of the website's.
func (a *App) openLocal(site Site) func(*url.URL) (int, string) {
	return func(u *url.URL) (int, string) {
		if _, err := a.ownAddress(site.Domain, u.String()); err != nil {
			return 200, "" // leads elsewhere, and hostQ does not follow
		}
		code, to, _ := askSite(u.Host, u.RequestURI(), u.Scheme == "https", 10*time.Second)
		return code, to
	}
}

// ---- PHP presets -----------------------------------------------------------

// PHPPreset is a set of limits that suits small servers.
type PHPPreset struct {
	ID, Name, For string
	Values        map[string]string
}

var phpPresets = []PHPPreset{
	{"blog", "Standard blog", "Blogs and company websites. Uploads up to 64 MB.", map[string]string{
		"upload_max_filesize": "64M", "post_max_size": "64M", "memory_limit": "128M", "max_execution_time": "120", "max_input_time": "120", "max_input_vars": "3000"}},
	{"shop", "WooCommerce recommended", "Shops, page builders and large imports. Uploads up to 128 MB.", map[string]string{
		"upload_max_filesize": "128M", "post_max_size": "128M", "memory_limit": "256M", "max_execution_time": "300", "max_input_time": "300", "max_input_vars": "5000"}},
}

// withPreset puts a preset into a website's PHP settings and keeps the others.
func withPreset(raw, id string) (string, bool) {
	for _, p := range phpPresets {
		if p.ID == id {
			values := parseSitePHPIni(raw)
			for k, v := range p.Values {
				values[k] = v
			}
			return buildSitePHPIniFromForm(raw, values), true
		}
	}
	return "", false
}

// ---- Disk space ------------------------------------------------------------

type CleanItem struct {
	Name  string
	Size  int64
	Human string
	Log   bool // could still be of use to somebody who looks for a fault
	clean func() error
}

var rotatedLogRe = regexp.MustCompile(`(\.(\d+|\d+\.gz|gz|old)|-\d{8}(-\d+)?)$`)

// rotatedLogs lists old copies of logs. The live ones have no number.
func rotatedLogs(dirs ...string) (files []string, size int64) {
	for _, dir := range dirs {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if info, err := e.Info(); err == nil && info.Mode().IsRegular() && rotatedLogRe.MatchString(e.Name()) {
				files, size = append(files, filepath.Join(dir, e.Name())), size+info.Size()
			}
		}
	}
	return files, size
}

func folderSize(dir string) (size int64) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				size += info.Size()
			}
		}
		return nil
	})
	return size
}

func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return system.CommandError(out, err)
	}
	return nil
}

// cleanable lists what can go without anybody missing it. Websites, databases
// and backups are never in it.
func cleanable() []CleanItem {
	items := []CleanItem{}
	add := func(name string, size int64, clean func() error) {
		if size > 0 {
			items = append(items, CleanItem{Name: name, Size: size, Human: humanSize(size), Log: strings.Contains(name, " log "), clean: clean})
		}
	}
	logs, size := rotatedLogs("/var/log", nginxLogDir, distro.Here.ApacheLogs, "/var/log/mysql", "/var/log/letsencrypt")
	add("Old copies of log files", size, func() (err error) {
		for _, f := range logs {
			if e := os.Remove(f); e != nil && !os.IsNotExist(e) {
				err = e
			}
		}
		return err
	})
	if journal := folderSize("/var/log/journal"); journal > 100<<20 {
		add("System log older than the newest 100 MB", journal-100<<20, func() error { return run("journalctl", "--vacuum-size=100M") })
	}
	add("Installer packages that are already installed", folderSize("/var/cache/apt/archives"), func() error { return run("apt-get", "clean") })
	stored := int64(0)
	for _, dir := range allPageStores() {
		stored += folderSize(dir)
	}
	add("Stored pages of all websites (they are made again)", stored, clearAllPages)
	add("Downloads of WP-CLI and Composer", folderSize("/var/cache/hostq/web"), func() error {
		_, err := asWebShell("/", "", `find "$1" -mindepth 1 -delete`, "/var/cache/hostq/web")
		return err
	})
	return items
}

// ---- The checks ------------------------------------------------------------

func (a *App) doctorReport(site Site) DoctorReport {
	r := DoctorReport{When: time.Now()}
	add := func(c DoctorCheck) { r.Checks = append(r.Checks, c) }
	good := func(title string) { add(DoctorCheck{Level: "ok", Title: title}) }
	r.WP, _ = a.siteWP(site)

	if !site.Enabled {
		add(DoctorCheck{Level: "info", Title: "The website is suspended", Text: "Visitors cannot open it until you activate it on the overview."})
	}
	if err := testServiceConfig("nginx"); err != nil {
		add(DoctorCheck{Level: "bad", Title: "The web server has a configuration error", Text: "Websites stay online with the old settings, but no change is applied until this is fixed.", Detail: err.Error(), Server: true,
			Fixes: []DoctorFix{{Link: "/site?domain=" + site.Domain + "&tab=nginx", Label: "Open web server settings"}}})
	}

	// Front page and redirects.
	scheme := "http"
	if site.SSL {
		scheme = "https"
	}
	code, loop := 0, false
	if site.Enabled {
		var last string
		code, loop, last = followRedirects(scheme+"://"+site.Domain+"/", a.openLocal(site))
		switch {
		case loop:
			add(DoctorCheck{Level: "bad", Title: "The front page redirects in a circle", Text: "Browsers say \"too many redirects\". The cause is usually an address in WordPress, a redirect plugin, or a rule in .htaccess.", Detail: "Comes back to " + last})
		case site.App != "" && (code == 0 || code == 502 || code == 504):
			add(DoctorCheck{Level: "bad", Title: "The app does not answer", Text: "It is stopped, it ends right after it starts, or it does not listen on the port that hostQ gives it. Its page App settings shows what it wrote.",
				Fixes: []DoctorFix{{Link: "/site?domain=" + site.Domain + "&tab=app", Label: "Open App settings", Primary: true}}})
		case site.App != "" && code >= 500:
			add(DoctorCheck{Level: "bad", Title: fmt.Sprintf("Visitors see an error page (%d)", code), Text: "The app answers with an error. Its page App settings shows what it wrote.",
				Fixes: []DoctorFix{{Link: "/site?domain=" + site.Domain + "&tab=app", Label: "Open App settings", Primary: true}}})
		case code == 0:
			add(DoctorCheck{Level: "bad", Title: "The website does not answer", Text: "The web server or PHP may have stopped.", Fixes: []DoctorFix{{Action: "start-web", Label: "Restart the web server and PHP", Primary: true}}})
		case code == 502 || code == 504:
			add(DoctorCheck{Level: "bad", Title: "PHP does not answer", Text: fmt.Sprintf("Visitors see error %d. PHP has stopped or is overloaded.", code), Fixes: []DoctorFix{{Action: "start-web", Label: "Restart the web server and PHP", Primary: true}}})
		case code >= 500:
			add(DoctorCheck{Level: "bad", Title: fmt.Sprintf("Visitors see an error page (%d)", code), Text: "The PHP error below usually shows the cause."})
		default:
			good("The front page opens")
		}
		if !loop && site.SSL && loopsAtCloudflare(site.Domain) {
			add(DoctorCheck{Level: "bad", Title: "Visitors are sent in a circle at Cloudflare", Text: "This server answers correctly, but browsers say \"too many redirects\". The SSL mode at Cloudflare is probably Flexible. It has to be Full (strict).",
				Fixes: []DoctorFix{{Link: "/site?domain=" + site.Domain + "&tab=cloudflare", Label: "Open Cloudflare settings"}}})
		}
	}

	// Database.
	dbOK := true
	if r.WP != "" {
		c := a.databaseCheck(site, r.WP)
		dbOK = c.Level == "ok"
		add(c)
	}

	// Newest PHP error.
	if e, ok := a.lastPHPError(site, r.WP); site.PHPVersion == "" {
		// It does not use PHP.
	} else if ok && time.Since(e.When) < 7*24*time.Hour {
		c := DoctorCheck{Level: "warn", Title: "PHP reported an error on " + e.When.Local().Format("Jan 2, 15:04"), Text: e.Meaning, Detail: e.Raw}
		if code >= 500 && dbOK {
			c.Level = "bad"
		} else if code != 0 && code < 400 && time.Since(e.When) > 24*time.Hour {
			c.Level = "info"
		}
		if e.Kind != "" {
			c.Text += " It comes from the " + e.Kind + " " + e.Slug + "."
		}
		if e.Kind == "plugin" && r.WP != "" {
			c.Fixes = append(c.Fixes, DoctorFix{Action: "plugin-off", Value: e.Slug, Label: "Turn off " + e.Slug, Primary: c.Level == "bad",
				Confirm: "Turn off the plugin " + e.Slug + "? Its files and settings are kept, and you can turn it on again in WordPress."})
		}
		if e.Limit {
			c.Fixes = append(c.Fixes, DoctorFix{Action: "php-preset", Value: "shop", Label: "Raise the PHP limits"})
		}
		add(c)
	} else {
		good("No PHP errors in the last 7 days")
	}

	if r.WP != "" {
		a.wpChecks(site, &r, dbOK, code, add, good)
	}

	if a.laravelDebug(site) != "" {
		add(DoctorCheck{Level: "warn", Title: "Laravel shows its errors to every visitor", Text: "APP_DEBUG is on. An error page can then show parts of the code and settings, such as the password of the database. Leave it on only while you build the website.",
			Fixes: []DoctorFix{{Action: "laravel-debug-off", Label: "Hide errors from visitors", Primary: true}}})
	}

	// Limits.
	ini := parseSitePHPIni(a.loadSitePHPIni(site.Domain))
	mb := sizeMB(ini["upload_max_filesize"])
	if mb == 0 && site.PHPVersion != "" {
		mb = serverUploadMB(site.PHPVersion)
	}
	if site.PHPVersion == "" {
		// The limit of the web server is larger.
	} else if mb >= 0 && mb < 32 {
		add(DoctorCheck{Level: "info", Title: "Small upload limit", Text: uploadText(mb) + " Choose a preset below if you see \"exceeds the maximum upload size\"."})
	} else {
		good("Uploads of a normal size are allowed")
	}

	// Files that the website cannot change itself.
	owner := siteuser.RunnerName(site.Root)
	if owner == "" {
		owner = distro.Here.WebUser
	}
	find := []string{site.Root, "!", "-user", owner}
	if reader, locked := siteuser.ReaderOf(site.Root); locked {
		find = append(find, "!", "-user", reader.Name)
	}
	if out, err := exec.Command("find", append(find, "-print", "-quit")...).Output(); err == nil {
		if f := strings.TrimSpace(string(out)); f != "" {
			add(DoctorCheck{Level: "warn", Title: "Some files do not belong to the website", Text: "Updates and uploads can fail because of them.", Detail: f,
				Fixes: []DoctorFix{permissionsFix}})
		} else {
			good("The website owns its files")
		}
	}

	if used := a.systemStats().DiskPercent; used > 80 {
		add(DoctorCheck{Level: map[bool]string{true: "bad", false: "warn"}[used > 92], Title: fmt.Sprintf("The disk is %d%% full", used),
			Text: "A full disk stops databases, uploads and backups. The clean-up below removes only files that nobody needs.", Server: true})
	}
	return r
}

var permissionsFix = DoctorFix{Action: "permissions", Label: "Reset file permissions",
	Confirm: "Reset the owner and permissions of every file of this website? Folders become 755 and files 644. The contents do not change."}

func (a *App) databaseCheck(site Site, wp string) DoctorCheck {
	if !systemdActive("mariadb") {
		return DoctorCheck{Level: "bad", Title: "The database server has stopped", Text: "WordPress shows \"Error establishing a database connection\" on every page. On small servers this often means the memory ran out.",
			Fixes: []DoctorFix{{Action: "start-db", Label: "Start the database server", Primary: true}}}
	}
	out, err := wpExec(wp, "db", "query", "SELECT 1", "--skip-column-names")
	if err == nil {
		return DoctorCheck{Level: "ok", Title: "WordPress reaches its database"}
	}
	c := DoctorCheck{Level: "bad", Title: "WordPress cannot use its database", Text: "Visitors see \"Error establishing a database connection\".", Detail: secretRe.ReplaceAllString(system.Shorten(cleanWPOutput(out), 400), "${1}[hidden]")}
	switch {
	case strings.Contains(out, "1045"), strings.Contains(out, "1044"):
		c.Text += " The database refuses the username and password in wp-config.php."
		if _, _, err := a.siteDBLogin(site, wp); err == nil {
			c.Fixes = []DoctorFix{{Action: "db-login", Label: "Make the database accept this login", Primary: true,
				Confirm: "Set the password of this website's database user to the one in wp-config.php? No data changes."}}
		}
	case strings.Contains(out, "1049"):
		c.Text += " The database that wp-config.php names does not exist. Restore it from a backup."
		c.Fixes = []DoctorFix{{Link: "/backups?site=" + site.Domain, Label: "Open backups"}}
	}
	if len(c.Fixes) == 0 {
		c.Fixes = []DoctorFix{{Link: "/site?domain=" + site.Domain + "&tab=database", Label: "Open databases"}}
	}
	return c
}

// siteDBLogin returns the database and user of a WordPress, only if both are
// this website's own. wp-config.php belongs to the website and could name the
// login of another one.
func (a *App) siteDBLogin(site Site, wp string) (db, user string, err error) {
	config := a.wpConfig(wp)
	db = system.FirstMatch(config, wpConfigDBRe.String())
	user = system.FirstMatch(config, `(?i)define\s*\(\s*['"]DB_USER['"]\s*,\s*['"]([^'"]+)['"]`)
	if db == "" || user == "" || !a.ownsDatabase(site.Domain, db) || a.sharedWith(site.Domain, db) != "" {
		return "", "", errors.New("this database is not only this website's")
	}
	if user != dbUserFor(db) || safeDBUser(user) != user {
		return "", "", errors.New("hostQ did not make the database user " + user)
	}
	return db, user, nil
}

func (a *App) wpChecks(site Site, r *DoctorReport, dbOK bool, code int, add func(DoctorCheck), good func(string)) {
	wp := r.WP
	if info, err := os.Lstat(filepath.Join(wp, ".maintenance")); err == nil {
		c := DoctorCheck{Level: "info", Title: "WordPress is updating", Text: "Visitors see \"Briefly unavailable for scheduled maintenance\" until it is done."}
		if time.Since(info.ModTime()) > 10*time.Minute {
			c = DoctorCheck{Level: "bad", Title: "WordPress is stuck in maintenance mode", Text: "An update stopped halfway and left its notice behind.",
				Fixes: []DoctorFix{{Action: "maintenance", Label: "End maintenance mode", Primary: true}}}
		}
		add(c)
	} else {
		good("Not stuck in maintenance mode")
	}
	if wpDebugOnRe.MatchString(a.wpConfig(wp)) {
		r.Debug = true
		add(DoctorCheck{Level: "info", Title: "Error details are being recorded", Text: "Turn this off when you are done. It slows the website down a little.",
			Fixes: []DoctorFix{{Action: "debug-off", Label: "Stop recording"}}})
	}
	if !dbOK {
		return // everything below asks the database
	}
	home, siteurl := wpValue(wp, "option", "get", "home"), wpValue(wp, "option", "get", "siteurl")
	if problem, wantHome, wantSite := a.addressProblem(site, home, siteurl); problem != "" {
		c := DoctorCheck{Level: "bad", Title: "The website address is not right", Text: problem, Detail: "home: " + home + "\nsiteurl: " + siteurl}
		if wantHome != "" {
			c.Fixes = []DoctorFix{{Action: "address", Label: "Use " + wantHome, Primary: true,
				Confirm: "Set the WordPress address to " + wantSite + " and the site address to " + wantHome + "?"}}
		} else if !site.SSL {
			c.Fixes = []DoctorFix{{Link: "/site?domain=" + site.Domain + "&tab=ssl", Label: "Set up HTTPS", Primary: true}}
		}
		add(c)
	} else {
		good("WordPress uses the right address")
	}
	if code > 0 && code < 400 {
		post := strings.TrimSpace(strings.SplitN(wpValue(wp, "post", "list", "--post_type=post,page", "--post_status=publish", "--posts_per_page=1", "--field=url"), "\n", 2)[0])
		if u, err := a.ownAddress(site.Domain, post); err == nil {
			if got, _, _ := followRedirects(u.String(), a.openLocal(site)); got == 404 {
				add(DoctorCheck{Level: "bad", Title: "Pages show \"not found\"", Text: "The front page works, but posts and pages answer with error 404. WordPress has lost its link rules.", Detail: post,
					Fixes: []DoctorFix{{Action: "permalinks", Label: "Repair the links", Primary: true}}})
			} else if got > 0 && got < 400 {
				good("Links to posts and pages work")
			}
		}
	}
	for _, u := range a.listWPUsers(wp) {
		if strings.Contains(","+strings.ReplaceAll(u.Roles, " ", "")+",", ",administrator,") {
			r.Admins = append(r.Admins, u)
		}
	}
}

// ---- The fixes -------------------------------------------------------------

// doctorFix runs one fix. secrets are shown once on the next page.
func (a *App) doctorFix(site Site, action, value string) (msg string, secrets map[string]string, err error) {
	wp, hasWP := a.siteWP(site)
	needsWP := map[string]bool{"db-login": true, "plugin-off": true, "debug-on": true, "debug-off": true, "maintenance": true, "address": true, "password": true}
	if needsWP[action] && !hasWP {
		return "", nil, errors.New("no WordPress was found on this website")
	}
	wpDo := func(steps ...[]string) error {
		for _, step := range steps {
			if out, err := wpExec(wp, step...); err != nil {
				return system.CommandError([]byte(cleanWPOutput(out)), err)
			}
		}
		return nil
	}
	refresh := func() error {
		var err error
		a.withConfigLock(func() { err = a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion) })
		return err
	}
	switch action {
	case "start-db":
		if err := run("systemctl", "restart", "mariadb"); err != nil {
			return "", nil, fmt.Errorf("the database server did not start: %w", err)
		}
		return "The database server is running again.", nil, nil
	case "start-web":
		units := []string{distro.Here.PHPUnit(site.PHPVersion), "nginx"}
		if site.PHPVersion == "" {
			units = units[1:]
		}
		for _, unit := range units {
			if err := testServiceConfig(unit); err != nil {
				return "", nil, err
			}
			if err := run("systemctl", "restart", unit); err != nil {
				return "", nil, err
			}
		}
		return "The web server and PHP were restarted.", nil, nil
	case "db-login":
		db, user, err := a.siteDBLogin(site, wp)
		if err != nil {
			return "", nil, err
		}
		pass := wpValue(wp, "config", "get", "DB_PASSWORD")
		if pass == "" {
			return "", nil, errors.New("wp-config.php has no database password")
		}
		if _, err := runSQL(setUserSQL(user, pass) + grantSQL(db, user) + "FLUSH PRIVILEGES;"); err != nil {
			return "", nil, errors.New("the database did not take the login")
		}
		a.rememberCred(user, pass, site.Domain)
		return "The database accepts the website's login again.", nil, nil
	case "plugin-off":
		if !wpSlugRe.MatchString(value) {
			return "", nil, errors.New("unknown plugin")
		}
		return "The plugin " + value + " is off. Turn it on again in WordPress, under Plugins, once it is updated.", nil, wpDo([]string{"plugin", "deactivate", value})
	case "debug-on":
		if site.OldConfig { // an older configuration would let visitors open the record
			if err := refresh(); err != nil {
				return "", nil, err
			}
		}
		return "Error details are now recorded. Open the page that fails, then check this website again.", nil, wpDo(
			[]string{"config", "set", "WP_DEBUG_DISPLAY", "false", "--raw"},
			[]string{"config", "set", "WP_DEBUG_LOG", debugLogPath(wp)},
			[]string{"config", "set", "WP_DEBUG", "true", "--raw"})
	case "debug-off":
		err := wpDo([]string{"config", "set", "WP_DEBUG", "false", "--raw"}, []string{"config", "set", "WP_DEBUG_LOG", "false", "--raw"})
		if err == nil {
			_, err = asWebShell(wp, "", `rm -f -- .hostq-debug.log`)
		}
		return "Error details are no longer recorded, and the record was deleted.", nil, err
	case "laravel-debug-off":
		return "Visitors no longer see error details. They are in storage/logs of the website.", nil, a.hideLaravelErrors(site)
	case "permalinks":
		// The web server rules first: without them WordPress never sees the address.
		if err := refresh(); err != nil {
			return "", nil, err
		}
		if hasWP {
			if err := wpDo(wpForgetLinks); err != nil {
				return "", nil, err
			}
		}
		return "The link rules of the web server and WordPress were written again.", nil, nil
	case "address":
		_, home, siteurl := a.addressProblem(site, wpValue(wp, "option", "get", "home"), wpValue(wp, "option", "get", "siteurl"))
		if home == "" {
			return "The address is already right.", nil, nil
		}
		return "WordPress now uses " + home + ".", nil, wpDo([]string{"option", "update", "siteurl", siteurl}, []string{"option", "update", "home", home}, []string{"cache", "flush"})
	case "maintenance":
		_, err := asWebShell(wp, "", `rm -f -- .maintenance`)
		return "Maintenance mode has ended.", nil, err
	case "php-preset":
		ini, ok := withPreset(a.loadSitePHPIni(site.Domain), value)
		if !ok {
			return "", nil, errors.New("unknown preset")
		}
		if site.Backend == "apache" {
			return "", nil, errors.New("this website runs through Apache, which does not use these settings. Put them in a .user.ini file, or switch the website to Nginx")
		}
		a.withConfigLock(func() { err = a.setSitePHPIni(site, ini) })
		return "The new PHP limits are active.", nil, err
	case "permissions":
		base := a.backupBase(site.Root)
		if !a.inWebRoot(base) || !a.staysInWebRoot(base) {
			return "", nil, errors.New("the website folder is not inside the web root")
		}
		finished, err := workOnFiles(site.Domain)
		if err != nil {
			return "", nil, err
		}
		defer finished()
		return "Permissions reset: folders 755, files 644, owned by the website.", nil, a.fixModes(base, "755", fileModeOf(site))
	case "password":
		for _, id := range wpAdmins(wp) {
			if id != value {
				continue
			}
			pass := randomToken()[:20]
			if out, err := wpSecret(wp, "user_pass", pass, "user", "update", id, "--skip-email"); err != nil {
				return "", nil, system.CommandError([]byte(cleanWPOutput(out)), err)
			}
			return "The password was changed.", map[string]string{"NewUser": wpValue(wp, "user", "get", id, "--field=user_login"), "NewPass": pass}, nil
		}
		return "", nil, errors.New("this user is not an administrator")
	case "clean":
		var freed int64
		var failed []string
		for _, item := range cleanable() {
			if e := item.clean(); e != nil {
				failed = append(failed, item.Name+": "+e.Error())
			} else {
				freed += item.Size
			}
		}
		if len(failed) > 0 {
			return "", nil, errors.New("some files could not be removed. " + strings.Join(failed, "; "))
		}
		return "Freed about " + humanSize(freed) + ".", nil, nil
	}
	return "", nil, errors.New("unknown fix")
}

func (a *App) doctorPage(site Site, data map[string]any) {
	data["Presets"] = phpPresets
	data["Clean"] = cleanable()
	stats := a.systemStats()
	data["DiskPercent"], data["DiskUsed"], data["DiskTotal"] = stats.DiskPercent, stats.DiskUsed, stats.DiskTotal
	_, data["HasWP"] = a.siteWP(site)
	if v, ok := a.cache.get("doctor:" + site.Domain); ok {
		data["Report"] = v.(DoctorReport)
	}
}

// siteDoctor handles the buttons of the Site Doctor tab.
func (a *App) siteDoctor(w http.ResponseWriter, r *http.Request) {
	site, ok := a.findSite(strings.ToLower(strings.TrimSpace(r.FormValue("domain"))))
	if r.Method != http.MethodPost || !ok {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	a.doctorWork(w, r, site)
}

// doctorWork does the work. The caller has checked that the website may be used.
func (a *App) doctorWork(w http.ResponseWriter, r *http.Request, site Site) {
	who := site.Domain
	customer, isCustomer := customerOf(r)
	if isCustomer {
		who += " by " + customer.Username
	}
	target := "/site?domain=" + site.Domain + "&tab=doctor"
	if action := r.FormValue("action"); action != "check" {
		msg, secrets, err := a.doctorFix(site, action, strings.TrimSpace(r.FormValue("value")))
		status := "success"
		if err != nil {
			if isCustomer {
				err = a.customerError(err)
			}
			status, msg = "failure", "Failed: "+err.Error()
			w.Header().Set(resultHeader, "failed")
		}
		a.audit("doctor."+action, status, who)
		target += "&output=" + queryEscape(msg)
		if secrets != nil {
			target += "&note=" + keepSecretNote(secrets)
		}
	}
	// Check again, so the list shows whether the fix worked.
	a.cache.invalidate("answer:"+site.Domain, "sites")
	if now, ok := a.findSite(site.Domain); ok {
		a.cache.set("doctor:"+site.Domain, a.doctorReport(now), 12*time.Hour)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}
