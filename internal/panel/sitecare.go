package panel

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// webPath cleans a path that a browser sent. Web paths always use forward
// slashes, whatever the server's own separator is.
func webPath(p string) string {
	return filepath.ToSlash(filepath.Clean("/" + strings.TrimLeft(filepath.ToSlash(p), "/")))
}

// ---- WordPress of one website ----------------------------------------------

// siteWP finds the WordPress of a website without starting PHP: in its web
// folder, or in one folder below it.
func (a *App) siteWP(site Site) (root string, ok bool) {
	is := func(dir string) bool {
		return a.staysInWebRoot(dir) && system.FileExists(filepath.Join(dir, "wp-load.php")) &&
			(system.FileExists(filepath.Join(dir, "wp-config.php")) || system.FileExists(filepath.Join(filepath.Dir(dir), "wp-config.php")))
	}
	if site.Root == "" || !a.inWebRoot(site.Root) {
		return "", false
	}
	if is(site.Root) {
		return site.Root, true
	}
	entries, _ := os.ReadDir(site.Root)
	for _, e := range entries {
		if dir := filepath.Join(site.Root, e.Name()); e.IsDir() && is(dir) {
			return dir, true
		}
	}
	return "", false
}

func (a *App) wpVersion(root string) string {
	data, _ := a.readSmall(filepath.Join(root, "wp-includes", "version.php"))
	return system.FirstMatch(string(data), `\$wp_version\s*=\s*'([^']+)'`)
}

// siteHosts lists every name a website answers to.
func (a *App) siteHosts(domain string) []string {
	return append([]string{domain, "www." + domain}, a.loadAliases(domain)...)
}

// ownAddress checks an address that WordPress stores. The website can write
// anything there, so only its own names count.
func (a *App) ownAddress(domain, address string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("WordPress has no valid address")
	}
	for _, h := range a.siteHosts(domain) {
		if strings.EqualFold(u.Host, h) {
			return u, nil
		}
	}
	return nil, fmt.Errorf("WordPress says its address is %s, which is not this website", u.Host)
}

// ---- One-time sign-in to WordPress -----------------------------------------

const wpLoginTime = time.Minute

// wpLoginFile signs one administrator in, once. Its random name is the secret.
// It deletes itself before it does anything else, and stops working after a minute.
// In a locked website it cannot; there it makes a folder, which works only once.
const wpLoginFile = `<?php
// One-time sign-in made by hostQ.
if ( ! ( @unlink( __FILE__ ) || @mkdir( __DIR__ . '/wp-content/uploads/' . basename( __FILE__, '.php' ) ) ) || time() > %d ) {
	http_response_code( 410 );
	exit( 'This sign-in link no longer works. Open it again from hostQ.' );
}
define( 'DONOTCACHEPAGE', true );
require __DIR__ . '/wp-load.php';
$user = get_user_by( 'id', %d );
if ( ! $user || ! user_can( $user, 'manage_options' ) ) {
	http_response_code( 403 );
	exit( 'This user is not an administrator.' );
}
nocache_headers();
header( 'Referrer-Policy: no-referrer' );
wp_set_current_user( $user->ID );
wp_set_auth_cookie( $user->ID );
wp_safe_redirect( admin_url() );
exit;
`

// wpAdmins returns the ids of a website's administrators, oldest first.
func wpAdmins(root string) []string {
	ids := []string{}
	for _, id := range strings.Fields(wpValue(root, "user", "list", "--role=administrator", "--field=ID", "--orderby=ID")) {
		if n, err := strconv.Atoi(id); err == nil && n > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// asWebShell runs a small shell script as www-data in dir. Values are arguments,
// never part of the script.
func asWebShell(dir, stdin, script string, args ...string) (string, error) {
	cmd, cancel, ok := webCommand(2*time.Minute, dir, "sh", append([]string{"-c", script, "sh"}, args...)...)
	defer cancel()
	if !ok {
		return "", siteuser.ErrNoWebUser
	}
	cmd.Stdin = strings.NewReader(stdin)
	out, err := siteOutput(cmd, true)
	if err != nil {
		return "", system.CommandError(out, err)
	}
	return string(out), nil
}

// wpLoginURL makes a one-time sign-in and returns its address. want is a user
// id, or empty for the first administrator.
func (a *App) wpLoginURL(site Site, want string) (string, error) {
	root, ok := a.siteWP(site)
	if !ok {
		return "", errors.New("no WordPress was found on this website")
	}
	admins := wpAdmins(root)
	if len(admins) == 0 {
		return "", errors.New("WordPress did not name an administrator, or it does not start")
	}
	id := admins[0]
	if want != "" {
		id = ""
		for _, have := range admins {
			if have == want {
				id = have
			}
		}
		if id == "" {
			return "", errors.New("this user is not an administrator")
		}
	}
	u, err := a.ownAddress(site.Domain, wpValue(root, "option", "get", "siteurl"))
	if err != nil {
		return "", err
	}
	n, _ := strconv.Atoi(id)
	name := "hostq-login-" + randomToken() + ".php"
	php := fmt.Sprintf(wpLoginFile, time.Now().Add(wpLoginTime).Unix(), n)
	mask := "077"
	if a.ownUser(site.Domain) {
		// Nginx opens the file itself here, because it checks who owns it. Other
		// websites cannot enter the folder.
		mask = "022"
	}
	// Older files that nobody opened go first.
	if _, err := asWebShell(root, php, `rm -f -- hostq-login-*.php; rmdir -- wp-content/uploads/hostq-login-* 2>/dev/null; umask `+mask+`; set -C; cat > "$1"`, name); err != nil {
		return "", err
	}
	time.AfterFunc(2*wpLoginTime, func() {
		_, _ = asWebShell(root, "", `rm -f -- "$1"; rmdir -- "wp-content/uploads/${1%.php}" 2>/dev/null; :`, name)
	})
	return strings.TrimRight(u.String(), "/") + "/" + name, nil
}

var goTo = template.Must(template.New("goto").Parse(`<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Signing in</title><meta name="referrer" content="no-referrer">
<meta http-equiv="refresh" content="0;url={{.}}"></head><body style="font:16px system-ui;padding:40px"><p>Signing in to WordPress. <a rel="noreferrer" href="{{.}}">Continue</a></p></body></html>`))

// siteWPLogin opens WordPress in the tab that the form was sent to.
func (a *App) siteWPLogin(w http.ResponseWriter, r *http.Request, site Site) {
	address, err := a.wpLoginURL(site, strings.TrimSpace(r.FormValue("user")))
	if err != nil {
		a.audit("wordpress.login", "failure", site.Domain)
		w.Header().Set(resultHeader, "failed")
		http.Redirect(w, r, "/site?domain="+site.Domain+"&output="+queryEscape("Failed: "+err.Error()), http.StatusSeeOther)
		return
	}
	a.audit("wordpress.login", "success", site.Domain)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = goTo.Execute(w, address)
}

// ---- Cache of one website --------------------------------------------------

var fastcgiCacheDir = system.Env("HOSTQ_FASTCGI_CACHE", "/var/cache/nginx/hostq-fastcgi")

// purgeSiteCache clears what is stored for one website and leaves the others
// alone. Redis can also hold sessions and queues of other websites, so only
// WordPress is asked to clear its own part of it.
func (a *App) purgeSiteCache(site Site) (string, error) {
	a.dropPicture(site.Domain)
	done := []string{}
	if stores := pageStores(site.Domain); system.FileExists(stores[0]) || system.FileExists(stores[1]) {
		// Nginx starts each file with the address it belongs to. This runs as
		// www-data, which owns the files.
		names := []string{}
		for _, h := range a.siteHosts(site.Domain) {
			names = append(names, regexp.QuoteMeta(strings.ToLower(h)))
		}
		if _, err := asWebShell("/", "", `LC_ALL=C grep -rslaZE -- "$1" "$2" "$3" "$4" | xargs -0 -r rm -f --`, `^KEY: https?[A-Z]+(`+strings.Join(names, "|")+`)/`, stores[0], stores[1], staticCacheDir); err != nil {
			return "", fmt.Errorf("the page cache was not cleared: %w", err)
		}
		done = append(done, "pages")
	}
	if root, ok := a.siteWP(site); ok {
		if out, err := wpExec(root, "cache", "flush"); err != nil {
			return "", fmt.Errorf("WordPress did not clear its cache: %w", system.CommandError([]byte(cleanWPOutput(out)), err))
		}
		done = append(done, "WordPress objects, also those in Redis")
	}
	if a.loadCF(site.Domain).On() {
		if err := a.cfPurge(site.Domain); err != nil {
			return "", fmt.Errorf("this server's cache was cleared, but not Cloudflare's: %w", err)
		}
		done = append(done, "Cloudflare")
	}
	a.fillCache(site)
	if len(done) == 0 {
		return "Nothing is cached for this website.", nil
	}
	return "Cache cleared for " + site.Domain + ": " + strings.Join(done, " and ") + ".", nil
}

// ---- Is it online? ---------------------------------------------------------

// askSite asks this server's own Nginx for a page of a website, so DNS and
// Cloudflare play no part. It does not follow redirects.
func askSite(host, uri string, https bool, timeout time.Duration) (code int, location string, err error) {
	scheme, dial := "http", "127.0.0.1:80"
	if https {
		scheme, dial = "https", "127.0.0.1:443"
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", dial)
		},
		// Nginx is on this machine, and the certificate is checked elsewhere.
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true, ServerName: host},
		DisableKeepAlives: true,
	}
	client := &http.Client{Timeout: timeout, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodGet, scheme+"://"+host+uri, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", "hostQ")
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location"), nil
}

// siteAnswer is the status code of the front page, 0 when nothing answers. It is
// kept for a minute, because every look at the overview asks.
func (a *App) siteAnswer(site Site) int {
	key := "answer:" + site.Domain
	if v, ok := a.cache.get(key); ok {
		return v.(int)
	}
	code, _, _ := askSite(site.Domain, "/", site.SSL, 3*time.Second)
	a.cache.set(key, code, time.Minute)
	return code
}

// SiteSummary says in plain words how a website is doing.
type SiteSummary struct {
	Level string // ok, info or bad
	Title string
	Lines []string
	Rows  []HealthRow
	// Trouble offers Site Doctor.
	Trouble bool
}

// HealthRow is one line of the box "Website health": what was looked at and how it
// is. Only a line that needs something has a button.
type HealthRow struct {
	Level       string // ok, warn, bad, info for what nobody has looked at yet, or tip
	Title, Text string
	Tab, Label  string // the button opens this page of the website
	Wait        bool   // the answer is on its way
	Do          string // with this the button does the work itself
	Hint        string // what the X closes for good
}

// Attention counts the lines that need something.
func (s SiteSummary) Attention() (n int) {
	for _, r := range s.Rows {
		if r.Level == "warn" || r.Level == "bad" {
			n++
		}
	}
	return n
}

// summary is what the overview says. tools is false for a customer who cannot open
// the pages about updates and malware.
func (a *App) summary(site Site, h SiteHealth, tools bool) SiteSummary {
	m, _ := a.loadSiteMeta(site.Domain)
	h.Paused = m.Paused
	s := summarize(site, h, a.siteAnswer(site))
	if tools && site.Enabled {
		if root, ok := a.siteWP(site); ok {
			s.Rows = append(s.Rows, updatesRow(a.wpWaiting(site, root)))
		}
		report, _ := a.loadScanReport(site.Domain)
		s.Rows = append(s.Rows, malwareRow(report, time.Now()))
		if row, ok := a.cachingRow(site, m); ok {
			s.Rows = append(s.Rows, row)
		}
	}
	if warn := a.siteUse(site.Domain).Warnings(); len(warn) > 0 && site.Enabled {
		for _, w := range warn {
			s.Rows = append(s.Rows, HealthRow{Level: "warn", Title: "Limits", Text: w, Tab: "usage", Label: "Open usage"})
		}
	}
	if c := a.loadCF(site.Domain); !c.AttackUntil.IsZero() {
		s.Rows = append(s.Rows, HealthRow{Level: "warn", Title: "Under Attack mode", Text: "On until " + c.AttackUntil.Local().Format("15:04") + ". Visitors see a short check before the website opens.", Tab: "cloudflare", Label: "Open Cloudflare"})
	}
	return s
}

// wpAsk lets one website at a time be asked for its updates.
var wpAsk = make(chan struct{}, 1)

// wpWaiting tells how many updates of WordPress, plugins and themes wait. Asking
// takes WordPress seconds, so that happens in the background, and the answer is kept
// for hours. Until then n is wpAsking, or wpSilent when WordPress cannot answer.
func (a *App) wpWaiting(site Site, root string) (n int) {
	count := func(s WPState) int {
		if s.NewVersion != "" {
			return s.Updates() + 1
		}
		return s.Updates()
	}
	if v, ok := a.cache.get(wpStateKey(site.Domain)); ok {
		n = count(v.(WPState))
		a.cache.set(wpWaitingKey(site.Domain), n, 6*time.Hour)
		return n
	}
	if v, ok := a.cache.get(wpWaitingKey(site.Domain)); ok {
		return v.(int)
	}
	if _, err := exec.LookPath("wp"); err != nil {
		return wpSilent
	}
	a.cache.set(wpWaitingKey(site.Domain), wpAsking, 5*time.Minute)
	go func() {
		wpAsk <- struct{}{}
		defer func() { <-wpAsk }()
		if s, ok := a.wpState(site); ok && !s.Broken {
			a.cache.set(wpWaitingKey(site.Domain), count(s), 6*time.Hour)
		} else {
			a.cache.set(wpWaitingKey(site.Domain), wpSilent, 10*time.Minute)
		}
	}()
	return wpAsking
}

const wpAsking, wpSilent = -1, -2

func wpWaitingKey(domain string) string { return "wpwaiting:" + domain }

func updatesRow(n int) HealthRow {
	switch {
	case n == wpAsking:
		return HealthRow{Level: "info", Title: "Updates", Text: "Asking WordPress…", Wait: true}
	case n < 0:
		return HealthRow{Level: "info", Title: "Updates", Text: "WordPress could not be asked.", Tab: "wordpress", Label: "Open"}
	case n > 0:
		return HealthRow{Level: "warn", Title: "Updates", Text: certs.Plural(n, "update") + " waiting in WordPress.", Tab: "wordpress", Label: "Review"}
	}
	return HealthRow{Level: "ok", Title: "Updates", Text: "WordPress, plugins and themes are up to date."}
}

// malwareRow is about the last scan, nil when there was none.
func malwareRow(r *ScanReport, now time.Time) HealthRow {
	if r == nil {
		r = &ScanReport{}
	}
	when := ""
	if t, err := time.Parse(time.RFC3339, r.When); err == nil {
		switch days := int(now.Sub(t).Hours() / 24); {
		case days < 1:
			when = "today"
		case days == 1:
			when = "yesterday"
		default:
			when = fmt.Sprintf("%d days ago", days)
		}
	}
	serious := r.Critical + r.High
	switch {
	case r.Failed != "" || when == "":
		return HealthRow{Level: "info", Title: "Malware", Text: "Not scanned yet.", Tab: "security", Label: "Scan"}
	case serious > 0:
		return HealthRow{Level: "bad", Title: "Malware", Text: certs.Plural(serious, "suspicious file") + " found " + when + ".", Tab: "security", Label: "Look at them"}
	case r.Medium > 0:
		return HealthRow{Level: "warn", Title: "Malware", Text: certs.Plural(r.Medium, "file") + " worth a look, found " + when + ".", Tab: "security", Label: "Look at them"}
	case r.Cut:
		return HealthRow{Level: "info", Title: "Malware", Text: "Nothing found " + when + ", but not every file was checked.", Tab: "security", Label: "Open"}
	}
	return HealthRow{Level: "ok", Title: "Malware", Text: "Nothing found, scanned " + when + "."}
}

func summarize(site Site, h SiteHealth, code int) SiteSummary {
	s := SiteSummary{Level: "ok", Title: site.Domain + " is online."}
	switch {
	case !site.Enabled && h.Paused:
		return SiteSummary{Level: "bad", Title: site.Domain + " is offline until next month.", Lines: []string{"Its traffic for this month is used up. Nothing was deleted."}}
	case !site.Enabled:
		return SiteSummary{Level: "info", Title: site.Domain + " is suspended.", Lines: []string{"Visitors cannot open it. Nothing was deleted."}}
	case code == 0:
		s = SiteSummary{Level: "bad", Title: site.Domain + " is not answering.", Trouble: true}
	case code >= 500:
		s = SiteSummary{Level: "bad", Title: site.Domain + " shows an error to visitors.", Trouble: true, Lines: []string{fmt.Sprintf("The front page answers with error %d.", code)}}
	case code == 403 || code == 404:
		s.Lines = []string{"It has no front page yet."}
	}
	row := HealthRow{Level: "ok", Title: "HTTPS"}
	switch {
	case h.HasCert && h.CertDays < 0:
		s.Level = "bad"
		row = HealthRow{Level: "bad", Title: "HTTPS", Text: "The certificate has expired. Browsers warn visitors.", Tab: "ssl", Label: "Renew HTTPS"}
	case h.HasCert && h.CertDays < 14:
		row = HealthRow{Level: "warn", Title: "HTTPS", Text: "The certificate ends in " + certs.Plural(h.CertDays, "day") + " and should have renewed by now.", Tab: "ssl", Label: "Open HTTPS"}
	case h.HasCert:
		row.Text = fmt.Sprintf("Valid for %d more days, renews by itself.", h.CertDays)
	case site.SSL:
		row.Text = "On."
	default:
		row = HealthRow{Level: "bad", Title: "HTTPS", Text: "Not set up. Browsers warn visitors that this website is not secure.", Tab: "ssl", Label: "Install HTTPS"}
	}
	s.Rows = append(s.Rows, row)
	switch {
	case h.LastBackup == "":
		row = HealthRow{Level: "warn", Title: "Backup", Text: "None yet, so there is nothing to go back to.", Tab: "backups", Label: "Open backups"}
	case h.BackupOld:
		row = HealthRow{Level: "warn", Title: "Backup", Text: "The last one is more than a week old: " + h.LastBackup + ".", Tab: "backups", Label: "Open backups"}
	default:
		row = HealthRow{Level: "ok", Title: "Backup", Text: "Last one: " + h.LastBackup + "."}
	}
	s.Rows = append(s.Rows, row)
	return s
}
