package panel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/cloudflare"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
)

// Cloudflare for one website, with a limited API token that its owner made.
// hostQ talks to Cloudflare only after somebody connected a website, and then
// only when a page or button here needs it, or to end Under Attack mode in time.
// The token stays in a file that only root can read and is never shown again.

var (
	cfMu sync.Mutex // guards the files of the connections
)

const cfExt = ".cloudflare"

// A customer could be called admin, but never nothing.
const cfByAdmin = ""

// cfPath must not end in .json, as the records of websites do: example.com.cf
// is a website too.
func (a *App) cfPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "sites", domain+cfExt)
}

func (a *App) loadCF(domain string) cloudflare.Conn {
	c := cloudflare.Conn{}
	if data, err := os.ReadFile(a.cfPath(domain)); err == nil {
		_ = json.Unmarshal(data, &c)
	}
	return c
}

func (a *App) saveCF(domain string, c cloudflare.Conn) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(a.cfPath(domain)), 0700); err != nil {
		return err
	}
	return system.WriteFileAtomic(a.cfPath(domain), data, 0600)
}

// changeCF changes a connection that still exists.
func (a *App) changeCF(domain string, change func(*cloudflare.Conn)) error {
	cfMu.Lock()
	defer cfMu.Unlock()
	c := a.loadCF(domain)
	if !c.On() {
		return errCFOff
	}
	change(&c)
	return a.saveCF(domain, c)
}

var errCFOff = errors.New("this website is not connected to Cloudflare")

// ---- Talking to Cloudflare -------------------------------------------------

// ---- Who may do what -------------------------------------------------------

// cfWhole reports whether settings of the whole domain at Cloudflare may be
// changed. who is a customer, or cfByAdmin. A customer whose website is only a
// part of a domain that somebody else connected must not change the rest of it.
func cfWhole(c cloudflare.Conn, site Site, who string) bool {
	return who == cfByAdmin || c.By == who || c.Zone == site.Domain
}

// cfWho names who sent a request.
func cfWho(r *http.Request, customer bool) (string, error) {
	if !customer {
		return cfByAdmin, nil
	}
	if c, ok := customerOf(r); ok && c.Username != "" {
		return c.Username, nil
	}
	return "", errors.New("sign in again")
}

// cfMayName does the same for one DNS name.
func cfMayName(c cloudflare.Conn, site Site, who, name string) bool {
	under := func(top string) bool { return name == top || strings.HasSuffix(name, "."+top) }
	return under(c.Zone) && (cfWhole(c, site, who) || under(site.Domain))
}

var errCFWhole = errors.New("this counts for the whole domain, so only your administrator can change it")

// cfHosts lists the names of the website that are part of the connected domain.
func (a *App) cfHosts(c cloudflare.Conn, domain string) []string {
	out := []string{}
	for _, h := range a.siteHosts(domain) {
		if h = strings.ToLower(h); (h == c.Zone || strings.HasSuffix(h, "."+c.Zone)) && !system.Has(out, h) {
			out = append(out, h)
		}
	}
	return out
}

// ---- The forms -------------------------------------------------------------

func (a *App) cfTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	who, err := cfWho(r, customer)
	if err != nil {
		return res, err
	}
	c := a.loadCF(site.Domain)
	if action == "cf-connect" {
		if c.On() {
			return res, errors.New("this website is already connected. Disconnect it first")
		}
		return a.cfConnect(r, site, who)
	}
	if !c.On() {
		return res, errCFOff
	}
	switch action {
	case "cf-disconnect":
		if who != cfByAdmin && c.By != who {
			return res, errors.New("somebody else connected this website. Ask your administrator to change it")
		}
		return a.cfDisconnect(site, c)
	case "cf-ssl", "cf-attack-on", "cf-attack-off":
		if !cfWhole(c, site, who) {
			return res, errCFWhole
		}
		switch action {
		case "cf-ssl":
			res.msg, err = a.cfSetSSL(site, c, r.FormValue("value"))
		case "cf-attack-on":
			res.msg, err = a.cfAttackOn(site.Domain, c)
		default:
			res.msg, err = a.cfAttackOff(site.Domain, c)
		}
	case "cf-edge-on", "cf-edge-off":
		res.msg, err = a.cfSetEdge(site, c, action == "cf-edge-on")
	case "cf-dns-save":
		res.msg, err = a.cfSaveRecord(r, site, c, who)
	case "cf-dns-delete":
		res.msg, err = a.cfDeleteRecord(r.FormValue("id"), site, c, who)
	case "cf-dns-point":
		res.msg, err = a.cfPoint(site, c, r.FormValue("plan"))
	default:
		err = errUnknownAction
	}
	return res, err
}

func (a *App) cfConnect(r *http.Request, site Site, who string) (res toolResult, err error) {
	next := cloudflare.Conn{Token: strings.TrimSpace(r.FormValue("token")), By: who}
	if from := r.FormValue("from"); from != "" && next.Token == "" {
		old := cloudflare.Conn{}
		for _, d := range a.cfOthers(site.Domain, who) {
			if d == from {
				old = a.loadCF(d)
			}
		}
		if !old.On() {
			return res, errors.New("choose one of your connected websites")
		}
		next.Token = old.Token
	}
	if !cloudflare.TokenRe.MatchString(next.Token) {
		return res, errors.New("paste the API token from Cloudflare. It has about 40 letters and numbers")
	}
	zone, err := next.FindZone(site.Domain)
	if err != nil {
		return res, err
	}
	next.ZoneID, next.Zone = zone.ID, zone.Name
	if _, err := next.Setting("ssl"); err != nil {
		return res, err
	}
	cfMu.Lock()
	err = a.saveCF(site.Domain, next)
	cfMu.Unlock()
	if err != nil {
		return res, a.customerError(err)
	}
	res.msg = site.Domain + " is connected to Cloudflare."
	if zone.Status != "active" {
		res.msg += " Cloudflare does not manage " + zone.Name + " yet: change its nameservers where you bought the domain."
	}
	return res, nil
}

// cfOthers lists connected websites whose token may be used here as well.
func (a *App) cfOthers(domain, who string) []string {
	sites := a.listSites()
	if who != cfByAdmin {
		c, _ := a.findCustomer(who)
		sites = a.sitesOf(c)
	}
	out := []string{}
	for _, s := range sites {
		if c := a.loadCF(s.Domain); s.Domain != domain && c.On() && c.By == who {
			out = append(out, s.Domain)
		}
	}
	return out
}

// cfDisconnect forgets the token, also when Cloudflare no longer accepts it.
func (a *App) cfDisconnect(site Site, c cloudflare.Conn) (res toolResult, err error) {
	res.msg = "Disconnected. Your DNS records and the SSL mode at Cloudflare stay as they are. Delete the token at Cloudflare if nothing else uses it."
	left := []string{}
	if !c.AttackUntil.IsZero() {
		if _, err := a.cfAttackOff(site.Domain, c); err != nil {
			left = append(left, "Under Attack mode")
		}
	}
	if c.Edge {
		if err := c.DropEdgeRule(site.Domain); err != nil {
			left = append(left, "the cache rule of hostQ")
		}
		_ = a.changeCF(site.Domain, func(c *cloudflare.Conn) { c.Edge = false })
		if err := a.cfWriteSite(site.Domain); err != nil {
			return res, err
		}
	}
	cfMu.Lock()
	err = os.Remove(a.cfPath(site.Domain))
	cfMu.Unlock()
	if err != nil {
		return res, a.customerError(err)
	}
	if len(left) > 0 {
		res.msg += " Cloudflare did not answer, so turn this off there yourself: " + strings.Join(left, " and ") + "."
	}
	return res, nil
}

// cfWriteSite writes the website's Nginx configuration after Edge changed.
func (a *App) cfWriteSite(domain string) (err error) {
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		now, ok := a.findSite(domain)
		if !ok {
			err = errors.New("the website was not found")
			return
		}
		err = a.writeNginxSite(now.Domain, now.Root, now.Cache, now.PHPVersion)
	})
	a.cache.invalidate("sites")
	if err != nil {
		log.Printf("cloudflare settings of %s: %v", domain, err)
		err = errors.New("the web server did not accept the change")
	}
	return err
}

// ---- SSL mode --------------------------------------------------------------

func (a *App) cfSetSSL(site Site, c cloudflare.Conn, mode string) (string, error) {
	if mode != "strict" && mode != "full" {
		return "", errors.New("choose Full or Full (strict)")
	}
	if err := cloudflare.TrustsServer(site.Domain); err != nil {
		return "", errors.New("this website has no valid certificate on this server yet. Install HTTPS first, then try again")
	}
	if err := c.SetSetting("ssl", mode); err != nil {
		return "", err
	}
	return "Cloudflare now uses " + cloudflare.SSLNames[mode] + " for " + c.Zone + ". Endless redirects stop within a minute.", nil
}

// ---- Under Attack mode -----------------------------------------------------

// attackTimer finds the website from which the attack mode of a domain was turned
// on. It counts for every website of that domain.
func (a *App) attackTimer(zone string) (string, cloudflare.Conn) {
	for _, d := range a.cfDomains() {
		if c := a.loadCF(d); c.ZoneID == zone && !c.AttackUntil.IsZero() {
			return d, c
		}
	}
	return "", cloudflare.Conn{}
}

func (a *App) cfAttackOn(domain string, c cloudflare.Conn) (msg string, err error) {
	until := time.Now().Add(cloudflare.AttackTime)
	before, err := c.Setting("security_level")
	if err != nil {
		return "", err
	}
	if before == cloudflare.Attack {
		// Perhaps turned on here for another website of the same domain.
		before = "medium"
		if d, o := a.attackTimer(c.ZoneID); d != "" {
			before = o.AttackBefore
			if d != domain {
				defer func() {
					if err == nil { // this website's timer takes over
						_ = a.changeCF(d, func(c *cloudflare.Conn) { c.AttackUntil, c.AttackBefore, c.Problem = time.Time{}, "", "" })
					}
				}()
			}
		}
	}
	// Saved first: whatever happens next, hostQ will turn it off in time.
	err = a.changeCF(domain, func(c *cloudflare.Conn) { c.AttackUntil, c.AttackBefore, c.Problem = until, before, "" })
	if err != nil {
		return "", a.customerError(err)
	}
	if err = c.SetSetting("security_level", cloudflare.Attack); err != nil {
		_ = a.changeCF(domain, func(now *cloudflare.Conn) { now.AttackUntil, now.AttackBefore = c.AttackUntil, c.AttackBefore })
		return "", err
	}
	return "Under Attack mode is on for " + c.Zone + ". It turns itself off at " + until.Format("15:04") + ".", nil
}

func (a *App) cfAttackOff(domain string, c cloudflare.Conn) (string, error) {
	now, err := c.Setting("security_level")
	if err != nil {
		return "", err
	}
	if d, o := a.attackTimer(c.ZoneID); c.AttackUntil.IsZero() && d != "" {
		domain, c.AttackBefore = d, o.AttackBefore
	}
	if now == cloudflare.Attack {
		to := c.AttackBefore
		if to == "" || to == cloudflare.Attack {
			to = "medium"
		}
		if err := c.SetSetting("security_level", to); err != nil {
			return "", err
		}
	}
	_ = a.changeCF(domain, func(c *cloudflare.Conn) { c.AttackUntil, c.AttackBefore, c.Problem = time.Time{}, "", "" })
	return "Under Attack mode is off.", nil
}

// cfDomains lists the connected websites.
func (a *App) cfDomains() []string {
	files, _ := filepath.Glob(filepath.Join(a.cfg.DataDir, "sites", "*"+cfExt))
	out := []string{}
	for _, f := range files {
		out = append(out, strings.TrimSuffix(filepath.Base(f), cfExt))
	}
	return out
}

// endAttacks turns off what is due. It asks nothing of Cloudflare otherwise.
func (a *App) endAttacks(now time.Time) {
	for _, domain := range a.cfDomains() {
		c := a.loadCF(domain)
		late := now.Sub(c.AttackUntil)
		if c.AttackUntil.IsZero() || late < 0 {
			continue
		}
		if c.Problem != "" && (late > 24*time.Hour || now.Minute()%10 != 0) {
			continue // the page says so, and asks to turn it off at Cloudflare
		}
		if _, err := a.cfAttackOff(domain, c); err != nil {
			if c.Problem == "" {
				a.audit("cloudflare.attack-end", "failure", domain)
			}
			_ = a.changeCF(domain, func(c *cloudflare.Conn) { c.Problem = err.Error() })
			continue
		}
		a.audit("cloudflare.attack-end", "success", domain)
	}
}

func (a *App) watchAttacks() {
	for {
		func() {
			defer func() {
				if p := recover(); p != nil {
					noteCrash("Cloudflare timer", p)
				}
			}()
			a.endAttacks(time.Now())
		}()
		time.Sleep(time.Minute)
	}
}

// ---- Keeping pages at Cloudflare -------------------------------------------

// Nginx decides which pages may be kept, with the same careful rules as its own
// page cache, and says so in a header that only Cloudflare reads. The rule at
// Cloudflare keeps nothing without that header. It is offered only for WordPress:
// Cloudflare's free plan cannot tell the cookies of unknown programs apart.

// cfEdgeVar is the name of the Nginx variable of one website.
func cfEdgeVar(domain string) string {
	sum := sha256.Sum256([]byte(domain))
	return "$hostq_edge_" + hex.EncodeToString(sum[:5])
}

// cfEdgeMap allows keeping only a normal page, for nobody in particular, about
// which the website itself said nothing else.
func cfEdgeMap(domain string) string {
	return `map "$status:$hostq_skip:$upstream_http_set_cookie:$upstream_http_cache_control" ` + cfEdgeVar(domain) + ` {
    default "";
    "200:::" "max-age=600";
}
`
}

// cfEdgeMissing says what has to be done before pages can be kept.
func (a *App) cfEdgeMissing(site Site) string {
	_, wp := a.siteWP(site)
	switch {
	case !wp:
		return "This works only for WordPress, because hostQ knows its logins and baskets."
	case site.Backend == "apache":
		return "This website runs through Apache. Switch it to Nginx first."
	case !site.Cache:
		return "Turn on the page cache of this server first, on the Caching page."
	}
	return ""
}

func (a *App) cfSetEdge(site Site, c cloudflare.Conn, on bool) (string, error) {
	if on {
		if why := a.cfEdgeMissing(site); why != "" {
			return "", errors.New(strings.TrimSuffix(why, "."))
		}
		if err := c.PutEdgeRule(site.Domain, a.cfHosts(c, site.Domain)); err != nil {
			return "", err
		}
	} else if err := c.DropEdgeRule(site.Domain); err != nil {
		return "", err
	}
	if err := a.changeCF(site.Domain, func(c *cloudflare.Conn) { c.Edge = on }); err != nil {
		return "", a.customerError(err)
	}
	if err := a.cfWriteSite(site.Domain); err != nil {
		_ = a.changeCF(site.Domain, func(c *cloudflare.Conn) { c.Edge = false })
		if on {
			_ = c.DropEdgeRule(site.Domain)
		}
		return "", err
	}
	if on {
		return "Cloudflare now keeps finished pages for ten minutes.", nil
	}
	if err := a.cfPurge(site.Domain); err != nil {
		return "Cloudflare no longer keeps pages. Old copies disappear within ten minutes.", nil
	}
	return "Cloudflare no longer keeps pages.", nil
}

// cfPurge clears what Cloudflare keeps for the names of this website.
func (a *App) cfPurge(domain string) error {
	c := a.loadCF(domain)
	hosts := a.cfHosts(c, domain)
	if !c.On() || len(hosts) == 0 {
		return nil
	}
	return c.Call(http.MethodPost, c.ZonePath("/purge_cache"), map[string]any{"hosts": hosts}, nil, "Cache Purge")
}

// loopsAtCloudflare opens the front page as a visitor would, if the domain goes
// through Cloudflare, and stays on this website's own two names.
func loopsAtCloudflare(domain string) bool {
	ips, _ := net.LookupHost(domain)
	if len(ips) == 0 || !web.IsCloudflare(ips[0]) {
		return false
	}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	_, loop, _ := followRedirects("https://"+domain+"/", func(u *url.URL) (int, string) {
		if u.Hostname() != domain && u.Hostname() != "www."+domain || u.Port() != "" {
			return http.StatusOK, ""
		}
		req, err := http.NewRequest(http.MethodGet, u.String(), nil)
		if err != nil {
			return 0, ""
		}
		req.Header.Set("User-Agent", "hostQ")
		resp, err := client.Do(req)
		if err != nil {
			return 0, ""
		}
		resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Location")
	})
	return loop
}
