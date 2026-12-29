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
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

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
	// Alerts are shown as bars of their own, each with a button.
	Alerts []SiteAlert
	// Trouble offers Site Doctor.
	Trouble bool
}

type SiteAlert struct {
	Level       string // bad or warn
	Title, Text string
	Tab, Label  string // the button opens this page of the website
}

func (a *App) summary(site Site, h SiteHealth) SiteSummary {
	m, _ := a.loadSiteMeta(site.Domain)
	h.Paused = m.Paused
	s := summarize(site, h, a.siteAnswer(site))
	if warn := a.siteUse(site.Domain).Warnings(); len(warn) > 0 && site.Enabled {
		for _, w := range warn {
			s.Alerts = append(s.Alerts, SiteAlert{"warn", w, "", "usage", "Open usage"})
		}
	}
	if c := a.loadCF(site.Domain); !c.AttackUntil.IsZero() {
		s.Alerts = append(s.Alerts, SiteAlert{"warn", "Under Attack mode is on until " + c.AttackUntil.Local().Format("15:04") + ".", "Visitors see a short check before the website opens.", "cloudflare", "Open Cloudflare"})
	}
	return s
}

const noBackupText = "If something breaks, there is nothing recent to go back to."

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
	switch {
	case h.HasCert && h.CertDays < 0:
		s.Level = "bad"
		s.Alerts = append(s.Alerts, SiteAlert{"bad", "The HTTPS certificate has expired.", "Browsers warn visitors before they open this website.", "ssl", "Renew HTTPS"})
	case h.HasCert && h.CertDays < 14:
		s.Alerts = append(s.Alerts, SiteAlert{"warn", fmt.Sprintf("The HTTPS certificate ends in %d days.", h.CertDays), "It should have renewed by now.", "ssl", "Open HTTPS"})
	case h.HasCert:
		s.Lines = append(s.Lines, fmt.Sprintf("HTTPS is valid for %d more days and renews by itself.", h.CertDays))
	case site.SSL:
		s.Lines = append(s.Lines, "HTTPS is on.")
	default:
		s.Alerts = append(s.Alerts, SiteAlert{"bad", "No HTTPS yet.", "Browsers warn visitors that this website is not secure.", "ssl", "Install HTTPS"})
	}
	switch {
	case h.LastBackup == "":
		s.Alerts = append(s.Alerts, SiteAlert{"warn", "There is no backup yet.", noBackupText, "backups", "Open backups"})
	case h.BackupOld:
		s.Alerts = append(s.Alerts, SiteAlert{"warn", "The last backup is more than a week old.", noBackupText, "backups", "Open backups"})
	default:
		s.Lines = append(s.Lines, "Last backup: "+h.LastBackup+".")
	}
	return s
}
