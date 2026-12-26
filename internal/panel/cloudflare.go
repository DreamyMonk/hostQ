package panel

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
)

// Cloudflare for one website, with a limited API token that its owner made.
// hostQ talks to Cloudflare only after somebody connected a website, and then
// only when a page or button here needs it, or to end Under Attack mode in time.
// The token stays in a file that only root can read and is never shown again.

var (
	cfAPI  = "https://api.cloudflare.com/client/v4"
	cfHTTP = &http.Client{Timeout: 20 * time.Second}
	cfMu   sync.Mutex // guards the files of the connections
)

const cfAttackTime = time.Hour
const cfExt = ".cloudflare"

type cfConn struct {
	Token  string `json:"token"`
	ZoneID string `json:"zone_id"`
	Zone   string `json:"zone"`
	By     string `json:"by"` // the customer who connected it, or cfByAdmin
	// Edge: Cloudflare keeps finished pages of this website.
	Edge bool `json:"edge,omitempty"`
	// Under Attack mode that was turned on here, and what to go back to.
	AttackUntil  time.Time `json:"attack_until,omitempty"`
	AttackBefore string    `json:"attack_before,omitempty"`
	Problem      string    `json:"problem,omitempty"`
}

// A customer could be called admin, but never nothing.
const cfByAdmin = ""

func (c cfConn) On() bool { return c.Token != "" }

// cfPath must not end in .json, as the records of websites do: example.com.cf
// is a website too.
func (a *App) cfPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "sites", domain+cfExt)
}

func (a *App) loadCF(domain string) cfConn {
	c := cfConn{}
	if data, err := os.ReadFile(a.cfPath(domain)); err == nil {
		_ = json.Unmarshal(data, &c)
	}
	return c
}

func (a *App) saveCF(domain string, c cfConn) error {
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
func (a *App) changeCF(domain string, change func(*cfConn)) error {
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

// cfError is a refusal in words that customers may read too.
type cfError struct {
	text   string
	status int
}

func (e *cfError) Error() string { return e.text }

// call sends one request. need names the permission the token must have.
func (c cfConn) call(method, path string, in, out any, need string) error {
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, cfAPI+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "hostQ")
	resp, err := cfHTTP.Do(req)
	if err != nil {
		return &cfError{text: "Cloudflare could not be reached. Try again in a minute"}
	}
	defer resp.Body.Close()
	var reply struct {
		Success bool `json:"success"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
		Result json.RawMessage `json:"result"`
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	bad := json.Unmarshal(data, &reply) != nil
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return &cfError{"Cloudflare allows only a few of these each minute. Wait a minute, then try again", resp.StatusCode}
	case resp.StatusCode < 300 && !bad && reply.Success:
		if out == nil || len(reply.Result) == 0 {
			return nil
		}
		if err := json.Unmarshal(reply.Result, out); err != nil {
			return &cfError{text: "Cloudflare gave an answer that hostQ does not understand"}
		}
		return nil
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return &cfError{"Cloudflare did not allow it. The token is no longer valid, or it lacks the permission \"" + need + "\"", resp.StatusCode}
	case len(reply.Errors) > 0:
		e := reply.Errors[0]
		if e.Code == 6003 || e.Code == 6111 {
			return &cfError{"this is not a Cloudflare API token", resp.StatusCode}
		}
		return &cfError{"Cloudflare refused: " + system.Shorten(strings.Join(strings.Fields(e.Message), " "), 200), resp.StatusCode}
	}
	return &cfError{fmt.Sprintf("Cloudflare answered with error %d. Try again in a minute", resp.StatusCode), resp.StatusCode}
}

func (c cfConn) zonePath(rest string) string { return "/zones/" + c.ZoneID + rest }

func (c cfConn) setting(name string) (string, error) {
	var out struct {
		Value any `json:"value"`
	}
	err := c.call(http.MethodGet, c.zonePath("/settings/"+name), nil, &out, "Zone Settings: Edit")
	v, _ := out.Value.(string)
	return v, err
}

func (c cfConn) setSetting(name, value string) error {
	return c.call(http.MethodPatch, c.zonePath("/settings/"+name), map[string]string{"value": value}, nil, "Zone Settings: Edit")
}

type cfZone struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// findZone looks for the domain at Cloudflare, then for the ones above it:
// shop.example.com is usually part of example.com.
func (c cfConn) findZone(domain string) (cfZone, error) {
	for name := domain; strings.Contains(name, "."); name = name[strings.Index(name, ".")+1:] {
		var zones []cfZone
		if err := c.call(http.MethodGet, "/zones?name="+url.QueryEscape(name), nil, &zones, "Zone: Read"); err != nil {
			return cfZone{}, err
		}
		for _, z := range zones {
			if strings.EqualFold(z.Name, name) && cfIDRe.MatchString(z.ID) {
				z.Name = name
				return z, nil
			}
		}
	}
	return cfZone{}, errors.New("this token does not reach " + domain + ". Add the domain at Cloudflare first, and allow the token to use it")
}

var (
	cfTokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{30,200}$`)
	cfIDRe    = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// ---- Who may do what -------------------------------------------------------

// cfWhole reports whether settings of the whole domain at Cloudflare may be
// changed. who is a customer, or cfByAdmin. A customer whose website is only a
// part of a domain that somebody else connected must not change the rest of it.
func cfWhole(c cfConn, site Site, who string) bool {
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
func cfMayName(c cfConn, site Site, who, name string) bool {
	under := func(top string) bool { return name == top || strings.HasSuffix(name, "."+top) }
	return under(c.Zone) && (cfWhole(c, site, who) || under(site.Domain))
}

var errCFWhole = errors.New("this counts for the whole domain, so only your administrator can change it")

// cfHosts lists the names of the website that are part of the connected domain.
func (a *App) cfHosts(c cfConn, domain string) []string {
	out := []string{}
	for _, h := range a.siteHosts(domain) {
		if h = strings.ToLower(h); (h == c.Zone || strings.HasSuffix(h, "."+c.Zone)) && !hasString(out, h) {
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
	next := cfConn{Token: strings.TrimSpace(r.FormValue("token")), By: who}
	if from := r.FormValue("from"); from != "" && next.Token == "" {
		old := cfConn{}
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
	if !cfTokenRe.MatchString(next.Token) {
		return res, errors.New("paste the API token from Cloudflare. It has about 40 letters and numbers")
	}
	zone, err := next.findZone(site.Domain)
	if err != nil {
		return res, err
	}
	next.ZoneID, next.Zone = zone.ID, zone.Name
	if _, err := next.setting("ssl"); err != nil {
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
func (a *App) cfDisconnect(site Site, c cfConn) (res toolResult, err error) {
	res.msg = "Disconnected. Your DNS records and the SSL mode at Cloudflare stay as they are. Delete the token at Cloudflare if nothing else uses it."
	left := []string{}
	if !c.AttackUntil.IsZero() {
		if _, err := a.cfAttackOff(site.Domain, c); err != nil {
			left = append(left, "Under Attack mode")
		}
	}
	if c.Edge {
		if err := c.dropEdgeRule(site.Domain); err != nil {
			left = append(left, "the cache rule of hostQ")
		}
		_ = a.changeCF(site.Domain, func(c *cfConn) { c.Edge = false })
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

// cfTrustsServer checks what Cloudflare checks in its strict mode.
var cfTrustsServer = func(host string) error {
	conn, err := tls.Dial("tcp", "127.0.0.1:443", &tls.Config{ServerName: host, InsecureSkipVerify: true})
	if err != nil {
		return err
	}
	defer conn.Close()
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return errors.New("no certificate")
	}
	if time.Now().After(certs[0].NotAfter) {
		return errors.New("the certificate has expired")
	}
	if err := certs[0].VerifyHostname(host); err != nil {
		return err
	}
	if strings.Contains(strings.ToLower(certs[0].Issuer.String()), "cloudflare origin") {
		return nil // made by Cloudflare for this, and trusted only there
	}
	return verifyChain(certs, host)
}

func verifyChain(certs []*x509.Certificate, host string) error {
	pool := x509.NewCertPool()
	for _, c := range certs[1:] {
		pool.AddCert(c)
	}
	_, err := certs[0].Verify(x509.VerifyOptions{DNSName: host, Intermediates: pool})
	return err
}

func (a *App) cfSetSSL(site Site, c cfConn, mode string) (string, error) {
	if mode != "strict" && mode != "full" {
		return "", errors.New("choose Full or Full (strict)")
	}
	if err := cfTrustsServer(site.Domain); err != nil {
		return "", errors.New("this website has no valid certificate on this server yet. Install HTTPS first, then try again")
	}
	if err := c.setSetting("ssl", mode); err != nil {
		return "", err
	}
	return "Cloudflare now uses " + cfSSLNames[mode] + " for " + c.Zone + ". Endless redirects stop within a minute.", nil
}

var cfSSLNames = map[string]string{"off": "Off", "flexible": "Flexible", "full": "Full", "strict": "Full (strict)", "origin_pull": "Strict (SSL-Only Origin Pull)"}

// ---- Under Attack mode -----------------------------------------------------

const cfAttack = "under_attack"

// attackTimer finds the website from which the attack mode of a domain was turned
// on. It counts for every website of that domain.
func (a *App) attackTimer(zone string) (string, cfConn) {
	for _, d := range a.cfDomains() {
		if c := a.loadCF(d); c.ZoneID == zone && !c.AttackUntil.IsZero() {
			return d, c
		}
	}
	return "", cfConn{}
}

func (a *App) cfAttackOn(domain string, c cfConn) (msg string, err error) {
	until := time.Now().Add(cfAttackTime)
	before, err := c.setting("security_level")
	if err != nil {
		return "", err
	}
	if before == cfAttack {
		// Perhaps turned on here for another website of the same domain.
		before = "medium"
		if d, o := a.attackTimer(c.ZoneID); d != "" {
			before = o.AttackBefore
			if d != domain {
				defer func() {
					if err == nil { // this website's timer takes over
						_ = a.changeCF(d, func(c *cfConn) { c.AttackUntil, c.AttackBefore, c.Problem = time.Time{}, "", "" })
					}
				}()
			}
		}
	}
	// Saved first: whatever happens next, hostQ will turn it off in time.
	err = a.changeCF(domain, func(c *cfConn) { c.AttackUntil, c.AttackBefore, c.Problem = until, before, "" })
	if err != nil {
		return "", a.customerError(err)
	}
	if err = c.setSetting("security_level", cfAttack); err != nil {
		_ = a.changeCF(domain, func(now *cfConn) { now.AttackUntil, now.AttackBefore = c.AttackUntil, c.AttackBefore })
		return "", err
	}
	return "Under Attack mode is on for " + c.Zone + ". It turns itself off at " + until.Format("15:04") + ".", nil
}

func (a *App) cfAttackOff(domain string, c cfConn) (string, error) {
	now, err := c.setting("security_level")
	if err != nil {
		return "", err
	}
	if d, o := a.attackTimer(c.ZoneID); c.AttackUntil.IsZero() && d != "" {
		domain, c.AttackBefore = d, o.AttackBefore
	}
	if now == cfAttack {
		to := c.AttackBefore
		if to == "" || to == cfAttack {
			to = "medium"
		}
		if err := c.setSetting("security_level", to); err != nil {
			return "", err
		}
	}
	_ = a.changeCF(domain, func(c *cfConn) { c.AttackUntil, c.AttackBefore, c.Problem = time.Time{}, "", "" })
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
			_ = a.changeCF(domain, func(c *cfConn) { c.Problem = err.Error() })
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

var cfEdgeCookies = []string{"wordpress_logged_in", "wordpress_sec", "wp-postpass", "comment_author", "woocommerce_", "wp_woocommerce_session", "edd_", "PHPSESSID"}
var cfEdgePaths = []string{"/wp-admin", "/wp-login.php", "/wp-cron.php", "/wp-json", "/xmlrpc.php", "/cart", "/basket", "/checkout", "/my-account", "/account", "/login", "/logout", "/register", "/admin", "/order"}

func cfEdgeExpression(hosts []string) string {
	parts := []string{
		`http.host in {"` + strings.Join(hosts, `" "`) + `"}`,
		`http.request.uri.query eq ""`,
		`http.request.uri.path.extension in {"" "html" "php"}`,
	}
	for _, p := range cfEdgePaths {
		parts = append(parts, `not http.request.uri.path contains "`+p+`"`)
	}
	for _, c := range cfEdgeCookies {
		parts = append(parts, `not http.cookie contains "`+c+`"`)
	}
	return "(" + strings.Join(parts, " and ") + ")"
}

type cfRule struct {
	ID          string         `json:"id,omitempty"`
	Action      string         `json:"action"`
	Description string         `json:"description"`
	Enabled     bool           `json:"enabled"`
	Expression  string         `json:"expression"`
	Parameters  map[string]any `json:"action_parameters,omitempty"`
	Position    map[string]any `json:"position,omitempty"`
}

const cfCachePhase = "/rulesets/phases/http_request_cache_settings/entrypoint"

func cfRuleName(domain string) string { return "hostQ: finished pages of " + domain }

// edgeRule finds hostQ's rule. set is empty while the domain has no cache rules.
func (c cfConn) edgeRule(domain string) (set, rule string, err error) {
	var out struct {
		ID    string   `json:"id"`
		Rules []cfRule `json:"rules"`
	}
	err = c.call(http.MethodGet, c.zonePath(cfCachePhase), nil, &out, "Cache Rules: Edit")
	var no *cfError
	if errors.As(err, &no) && no.status == http.StatusNotFound {
		return "", "", nil
	}
	for _, r := range out.Rules {
		if r.Description == cfRuleName(domain) {
			rule = r.ID
		}
	}
	if err == nil && (!cfIDRe.MatchString(out.ID) || rule != "" && !cfIDRe.MatchString(rule)) {
		err = &cfError{text: "Cloudflare gave an answer that hostQ does not understand"}
	}
	return out.ID, rule, err
}

func (c cfConn) putEdgeRule(domain string, hosts []string) error {
	set, id, err := c.edgeRule(domain)
	if err != nil {
		return err
	}
	rule := cfRule{Action: "set_cache_settings", Description: cfRuleName(domain), Enabled: true, Expression: cfEdgeExpression(hosts), Parameters: map[string]any{
		"cache":       true,
		"edge_ttl":    map[string]any{"mode": "bypass_by_default"},
		"browser_ttl": map[string]any{"mode": "respect_origin"},
	}}
	if len(rule.Expression) > 4000 {
		return errors.New("this website has too many names for one cache rule")
	}
	const need = "Cache Rules: Edit"
	switch {
	case set == "":
		return c.call(http.MethodPut, c.zonePath(cfCachePhase), map[string]any{"rules": []cfRule{rule}}, nil, need)
	case id != "":
		return c.call(http.MethodPatch, c.zonePath("/rulesets/"+set+"/rules/"+id), rule, nil, need)
	}
	rule.Position = map[string]any{"index": 1} // the owner's own rules come later and win
	return c.call(http.MethodPost, c.zonePath("/rulesets/"+set+"/rules"), rule, nil, need)
}

func (c cfConn) dropEdgeRule(domain string) error {
	set, id, err := c.edgeRule(domain)
	if err != nil || id == "" {
		return err
	}
	return c.call(http.MethodDelete, c.zonePath("/rulesets/"+set+"/rules/"+id), nil, nil, "Cache Rules: Edit")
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

func (a *App) cfSetEdge(site Site, c cfConn, on bool) (string, error) {
	if on {
		if why := a.cfEdgeMissing(site); why != "" {
			return "", errors.New(strings.TrimSuffix(why, "."))
		}
		if err := c.putEdgeRule(site.Domain, a.cfHosts(c, site.Domain)); err != nil {
			return "", err
		}
	} else if err := c.dropEdgeRule(site.Domain); err != nil {
		return "", err
	}
	if err := a.changeCF(site.Domain, func(c *cfConn) { c.Edge = on }); err != nil {
		return "", a.customerError(err)
	}
	if err := a.cfWriteSite(site.Domain); err != nil {
		_ = a.changeCF(site.Domain, func(c *cfConn) { c.Edge = false })
		if on {
			_ = c.dropEdgeRule(site.Domain)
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
	return c.call(http.MethodPost, c.zonePath("/purge_cache"), map[string]any{"hosts": hosts}, nil, "Cache Purge")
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
