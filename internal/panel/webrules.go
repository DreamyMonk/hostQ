package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/nginxrules"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
)

// Web server settings of one website that are safe in anybody's hands. Free
// Nginx text can open every file the web server can read, so only the
// administrator has that; here hostQ writes each rule itself from checked values.

type WebRedirect struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type WebRules struct {
	Redirects  []WebRedirect `json:"redirects,omitempty"`
	Blocked    []string      `json:"blocked,omitempty"` // addresses of visitors
	Headers    bool          `json:"headers,omitempty"`
	HSTS       bool          `json:"hsts,omitempty"`
	Hotlink    bool          `json:"hotlink,omitempty"`
	NoXMLRPC   bool          `json:"no_xmlrpc,omitempty"`
	UploadPHP  bool          `json:"upload_php,omitempty"`  // programs in the folder for uploads work
	FreeLogins bool          `json:"free_logins,omitempty"` // no limit for logins
	Filter     bool          `json:"filter,omitempty"`      // the basic attack filter
	WAF        string        `json:"waf,omitempty"`         // ModSecurity: "", "watch" or "block"
	WAFAllow   []WAFAllow    `json:"waf_allow,omitempty"`
	// Rules is the customer's own text; see nginxrules.go.
	Rules string `json:"rules,omitempty"`
}

const maxWebRules = 100

var (
	redirectFromRe = regexp.MustCompile(`^/[A-Za-z0-9._~/-]{0,200}\*?$`)
	redirectToRe   = regexp.MustCompile(`^(?:https?://[A-Za-z0-9.-]+(?::[0-9]{1,5})?)?/[A-Za-z0-9._~%/?&=+-]{0,300}\*?$`)
)

func (a *App) webRulesPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "sites", domain+".web.json")
}

func (a *App) loadWebRules(domain string) WebRules {
	r := WebRules{}
	if data, err := os.ReadFile(a.webRulesPath(domain)); err == nil {
		_ = json.Unmarshal(data, &r)
	}
	return r
}

// ownRulesPath holds what hostQ made of the customer's rules.
func (a *App) ownRulesPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "sites", domain+".rules.conf")
}

func (a *App) saveWebRules(domain string, r WebRules) error {
	built, err := nginxrules.Build(r.Rules)
	if err == nil {
		err = a.noSiteAt(domain + ".web")
	}
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.webRulesPath(domain)), 0700); err != nil {
		return err
	}
	if built == "" {
		_ = os.Remove(a.ownRulesPath(domain))
	} else if err := system.WriteFileAtomic(a.ownRulesPath(domain), []byte("# Written by hostQ. Change it on the Web server page.\n"+built), 0600); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	if string(data) == "{}" {
		if err := os.Remove(a.webRulesPath(domain)); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return system.WriteFileAtomic(a.webRulesPath(domain), data, 0600)
}

// recheckRules runs once at the start. Rules that an older release accepted and
// this one refuses stop working; the text stays on the page of the website.
func (a *App) recheckRules() {
	for _, m := range a.listSiteMeta() {
		path := a.ownRulesPath(m.Domain)
		if !system.FileExists(path) {
			continue
		}
		text := a.loadWebRules(m.Domain).Rules
		if _, err := nginxrules.Build(text); err == nil {
			continue
		} else if e := system.WriteFileAtomic(path, []byte("# Switched off by hostQ: "+strings.ReplaceAll(err.Error(), "\n", " ")+"\n"), 0600); e == nil {
			a.audit("site.rules", "failure", m.Domain+": the Nginx rules are no longer allowed and were switched off: "+err.Error())
			if e = testAndReloadNginx(); e != nil {
				log.Printf("rules of %s: %v", m.Domain, e)
			}
		}
	}
}

func checkRedirect(from, to string) error {
	switch {
	case !redirectFromRe.MatchString(from) || strings.Contains(from, ".."):
		return errors.New("the old address starts with / and has only letters, numbers and . _ ~ - /, for example /old-page")
	case strings.HasPrefix(from, "/.well-known"):
		return errors.New("addresses below /.well-known are needed for HTTPS")
	case !redirectToRe.MatchString(to) || strings.Contains(to, ".."):
		return errors.New("the new address looks like /new-page or https://example.org/page")
	case strings.HasSuffix(to, "*") && !strings.HasSuffix(from, "*"):
		return errors.New("a * in the new address needs one in the old address too")
	case from == to || strings.HasSuffix(from, "*") && strings.HasPrefix(to, strings.TrimSuffix(from, "*")):
		return errors.New("this would send visitors in a circle")
	}
	return nil
}

func (r WebRules) headerLines(ssl bool) []string {
	lines := []string{}
	if r.Headers {
		lines = append(lines, "add_header X-Content-Type-Options nosniff always;", "add_header X-Frame-Options SAMEORIGIN always;", "add_header Referrer-Policy strict-origin-when-cross-origin always;")
	}
	if r.HSTS && ssl {
		lines = append(lines, "add_header Strict-Transport-Security max-age=31536000 always;")
	}
	return lines
}

// nginx writes the rules for the server block of the website. Values are checked
// again: the file may come from an older version or another place.
func (r WebRules) nginx(ssl bool) string {
	lines := []string{}
	for _, ip := range r.Blocked {
		if ip, err := nginxrules.BlockedAddress(ip); err == nil {
			lines = append(lines, "deny "+ip+";")
		}
	}
	if r.NoXMLRPC {
		lines = append(lines, `if ($uri = /xmlrpc.php) { return 403; }`)
	}
	if r.Hotlink {
		lines = append(lines, "valid_referers none blocked server_names;", `set $hostq_hotlink "";`,
			`if ($uri ~* "\.(?:jpe?g|png|gif|webp|avif|mp4|webm|mp3)$") { set $hostq_hotlink $invalid_referer; }`, `if ($hostq_hotlink) { return 403; }`)
	}
	for _, d := range r.Redirects {
		if checkRedirect(d.From, d.To) != nil {
			continue
		}
		// Always sent to the browser, never served from here, so that a rule
		// cannot open a file outside the website.
		from, to := "^"+regexp.QuoteMeta(d.From)+"$", d.To
		if strings.HasSuffix(d.From, "*") {
			from = "^" + regexp.QuoteMeta(strings.TrimSuffix(d.From, "*")) + "(.*)$"
			if strings.HasSuffix(to, "*") {
				to = strings.TrimSuffix(to, "*") + "$1"
			}
		} else if d.From != "/" {
			from = "^" + regexp.QuoteMeta(strings.TrimSuffix(d.From, "/")) + "/?$"
		}
		lines = append(lines, `rewrite "`+from+`" "`+to+`" permanent;`)
	}
	lines = append(lines, r.headerLines(ssl)...)
	if len(lines) == 0 {
		return ""
	}
	return "    # hostQ web server settings\n    " + strings.Join(lines, "\n    ") + "\n"
}

// setBackend moves a website between Nginx and Apache. The caller holds the
// configuration lock. If anything fails, the website stays where it was.
func (a *App) setBackend(site Site, to string) error {
	if to == "nginx" {
		// Nginx takes over first. Without its Apache vhost, a site that Nginx still
		// sends to Apache would show another website.
		err := a.setSiteBackend(site.Domain, "nginx")
		if err == nil {
			if err = a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion); err != nil {
				_ = a.setSiteBackend(site.Domain, "apache")
				if m, ok := a.siteMetaOf(site.Domain); ok && m.User != "" {
					_ = a.ensurePool(m) // its Apache still needs the PHP
				}
				return fmt.Errorf("the site stays on Apache: %w", err)
			}
			a.removeApacheSite(site.Domain)
		}
		return err
	}
	m, _ := a.siteMetaOf(site.Domain)
	if m.User == "" { // the shared Apache may open the PHP of every website
		return errors.New("the website needs its own user first. Give it one on its page Web server")
	}
	if !m.usesPHP() {
		return errors.New("Apache is for websites with PHP, and this one does not use it")
	}
	if !apacheInstalled() {
		return errors.New("install Apache on the Services page first")
	}
	if err := a.ensureApacheHybrid(); err != nil {
		return fmt.Errorf("Apache setup failed: %w", err)
	}
	// Both halves must succeed before the site counts as switched. The page cache
	// belongs to Nginx's own PHP, so it is off with Apache.
	err := a.setSiteBackend(site.Domain, "apache") // first: it decides who may reach the PHP
	if err == nil {
		if err = a.writeApacheSite(m); err == nil {
			err = a.writeNginxSite(site.Domain, site.Root, false, site.PHPVersion)
		}
	}
	if err != nil {
		_ = a.setSiteBackend(site.Domain, "nginx")
		a.removeApacheSite(site.Domain)
		_ = a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion)
		return fmt.Errorf("the site stays on Nginx: %w", err)
	}
	return nil
}

// customerBackend is the switch for customers that the administrator allowed it.
func (a *App) customerBackend(c Customer, site Site, to string) (string, error) {
	name := map[string]string{"nginx": "Nginx", "apache": "Apache"}[to]
	switch {
	case !c.Apache:
		return "", errors.New("ask your administrator to allow this switch")
	case to == "apache" && !apacheInstalled():
		return "", errors.New("Apache is not installed. Ask your administrator to enable it")
	case site.Backend == to:
		return "This website already runs on " + name + ".", nil
	}
	if err := a.setBackend(site, to); err != nil {
		return "", errors.New("the switch did not work, so nothing was changed. Ask your administrator for help")
	}
	return "This website now runs on " + name + ".", nil
}

// webTool saves these settings, for the administrator and for customers.
func (a *App) webTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		now, ok := a.findSite(site.Domain) // changed while this request waited
		if !ok || customer && !now.Enabled {
			err = errors.New("the website is not available")
			return
		}
		if action == "web-unblock" {
			res.msg, err = strings.TrimSuffix(r.FormValue("addr"), "/32")+" is no longer blocked.", a.unblock(site, r.FormValue("addr"))
			return
		}
		if action == "web-wave-on" || action == "web-wave-off" {
			res.msg, err = a.setWave(now, action == "web-wave-on", time.Now())
			return
		}
		if action == "web-waf" && r.FormValue("mode") != "" && !a.wafFits(site.Domain) {
			err = errors.New("on this server, ModSecurity only works for websites that run on Apache")
			return
		}
		old := a.loadWebRules(site.Domain)
		next := old
		if res.msg, err = changeWebRules(&next, r, action); err != nil {
			return
		}
		if err = a.saveWebRules(site.Domain, next); err != nil {
			_ = a.saveWebRules(site.Domain, old)
			err = a.customerError(err)
			return
		}
		if err = a.writeNginxSite(now.Domain, now.Root, now.Cache, now.PHPVersion); err != nil {
			_ = a.saveWebRules(site.Domain, old)
			_ = a.writeNginxSite(now.Domain, now.Root, now.Cache, now.PHPVersion)
			err = webError(err, a.customerError(err), customer)
		} else if action == "web-waf-allow" {
			a.forgetWAFHit(site.Domain, r.FormValue("page"))
		}
	})
	a.cache.invalidate("sites")
	return res, err
}

var nginxSaysRe = regexp.MustCompile(`\[emerg\] (?:\d+#\d+: )?([^\n]{1,200}?) in /`)

// webError tells a customer what Nginx did not like, without its paths.
func webError(err, hidden error, customer bool) error {
	if !customer {
		return err
	}
	if m := nginxSaysRe.FindStringSubmatch(err.Error()); m != nil && !strings.Contains(m[1], "/etc/") && !strings.Contains(m[1], "/var/") {
		return errors.New("Nginx does not accept this, so nothing was changed: " + m[1])
	}
	return hidden
}

func changeWebRules(rules *WebRules, r *http.Request, action string) (string, error) {
	from, to := strings.TrimSpace(r.FormValue("from")), strings.TrimSpace(r.FormValue("to"))
	list := []WebRedirect{}
	switch action {
	case "web-filter-on", "web-filter-off":
		if rules.Filter = action == "web-filter-on"; !rules.Filter {
			return "The attack filter is off.", nil
		}
		if !system.FileExists(filterPath) {
			return "", errors.New("the web server of this server does not support the attack filter")
		}
		return "The attack filter is on.", nil
	case "web-waf", "web-waf-allow", "web-waf-forget":
		return changeWAF(rules, action, r.FormValue("mode"), r.FormValue("page"), r.FormValue("rules"))
	case "web-redirect-add":
		if strings.HasPrefix(to, "http") && strings.Count(to, "/") == 2 {
			to += "/"
		}
		if err := checkRedirect(from, to); err != nil {
			return "", err
		}
		for _, d := range rules.Redirects {
			if d.From == from {
				return "", errors.New(from + " is already redirected. Remove that redirect first")
			}
		}
		if len(rules.Redirects) >= maxWebRules {
			return "", errors.New("a website can have 100 redirects")
		}
		rules.Redirects = append(append(list, rules.Redirects...), WebRedirect{From: from, To: to})
		return from + " now leads to " + to + ".", nil
	case "web-redirect-remove":
		for _, d := range rules.Redirects {
			if d.From != from {
				list = append(list, d)
			}
		}
		rules.Redirects = list
		return "The redirect of " + from + " was removed.", nil
	case "web-rules":
		text := strings.TrimSpace(strings.ReplaceAll(r.FormValue("rules"), "\r\n", "\n"))
		if _, err := nginxrules.Build(text); err != nil {
			return "", err
		}
		rules.Rules = text
		return "Nginx rules saved.", nil
	case "web-save":
		blocked := []string{}
		for _, line := range strings.Fields(strings.ReplaceAll(r.FormValue("blocked"), ",", " ")) {
			ip, err := nginxrules.BlockedAddress(line)
			if err != nil {
				return "", err
			}
			if !system.Has(blocked, ip) {
				blocked = append(blocked, ip)
			}
		}
		if len(blocked) > maxWebRules {
			return "", errors.New("a website can block 100 addresses")
		}
		rules.Blocked = blocked
		rules.Headers, rules.HSTS = r.FormValue("headers") == "1", r.FormValue("hsts") == "1"
		rules.Hotlink, rules.NoXMLRPC = r.FormValue("hotlink") == "1", r.FormValue("noxmlrpc") == "1"
		rules.UploadPHP, rules.FreeLogins = r.FormValue("guarduploads") != "1", r.FormValue("guardlogins") != "1"
		return "Web server settings saved.", nil
	}
	return "", errUnknownAction
}

// webTab fills the page. YourIP warns people who are about to block themselves.
func (a *App) webTab(r *http.Request, site Site, data map[string]any) {
	data["Web"], data["ApacheOK"] = a.loadWebRules(site.Domain), apacheInstalled()
	data["Guard"] = a.guardUse(site)
	data["Filter"] = a.filterView(site, a.loadWebRules(site.Domain))
	data["WAF"] = a.wafView(site.Domain, a.loadWebRules(site.Domain))
	if c, ok := customerOf(r); ok {
		data["MaySwitch"] = c.Apache
	}
	if ip := net.ParseIP(web.ClientIP(r)); ip != nil && !ip.IsLoopback() {
		data["YourIP"] = ip.String()
	}
}
