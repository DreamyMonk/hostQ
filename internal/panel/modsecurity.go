package panel

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// ModSecurity with the rules of OWASP reads also what visitors send in forms,
// which the attack filter does not. It is an optional extra, for two reasons: it
// makes every page a little slower, and its rules take ordinary work for an
// attack, such as saving a page in Elementor. So each website starts with only
// watching, and somebody can allow what was found for one page at a time.
//
// All websites share one copy of the rules. With a copy for each of 30 websites,
// Nginx needed almost five seconds to read its settings.

var (
	wafConfPath  = "/etc/nginx/conf.d/hostq-modsecurity.conf"
	wafRulesPath = "/etc/nginx/hostq-modsecurity.rules"
	wafModules   = "/etc/nginx/modules-enabled/*modsecurity*.conf"
	wafOwasp     = "/usr/share/modsecurity-crs/rules"
	wafLogDir    = wafLogsOf(distro.Here)
)

// wafLogsOf gives Apache a folder among its own logs, where SELinux lets it write.
func wafLogsOf(s distro.System) string {
	if s.UsesDNF() {
		return s.ApacheLogs + "/hostq-modsecurity"
	}
	return "/var/log/hostq-modsecurity"
}

const (
	wafID       = "modsecurity" // on the page Services
	wafMaxHits  = 60            // different pages that are remembered for a website
	wafMaxAllow = 100
	wafReadMax  = 8 << 20
	wafKeep     = 30 * 24 * time.Hour
)

const wafConf = `# hostQ managed. ModSecurity, see modsecurity.go. Each website turns it on itself.
modsecurity off;
modsecurity_rules_file /etc/nginx/hostq-modsecurity.rules;
`

// Files that Nginx sends itself, and large uploads, are not looked at. A large
// upload would be in the memory of Nginx as a whole.
const wafRules = `# hostQ managed. The rules that all websites share, see modsecurity.go.
SecRuleEngine Off
` + wafLimits + `SecAuditLogFormat JSON
` + wafSkips + `Include /etc/modsecurity/crs/crs-setup.conf
SecAction "id:900130,phase:1,nolog,pass,t:none,setvar:tx.crs_exclusions_wordpress=1"
` + wafMethods + `Include /usr/share/modsecurity-crs/rules/*.conf
`

const wafLimits = `SecRequestBodyAccess On
SecRequestBodyLimit 8388608
SecRequestBodyNoFilesLimit 1048576
SecRequestBodyLimitAction ProcessPartial
SecResponseBodyAccess Off
SecAuditEngine RelevantOnly
SecAuditLogRelevantStatus "^$"
SecAuditLogParts AHZ
SecAuditLogType Serial
`

const wafSkips = `SecRule REQUEST_METHOD "@rx ^(?:GET|HEAD)$" "id:9900001,phase:1,pass,nolog,t:none,chain"
    SecRule REQUEST_URI "@rx ^(?!.*\.ph)[^?]*\.(?:css|js|jpe?g|png|gif|webp|avif|svg|ico|woff2?|ttf|otf|eot|mp4|webm|mp3)(?:\?ver=[A-Za-z0-9._-]{0,40})?$" "t:none,ctl:ruleEngine=Off"
SecRule REQUEST_HEADERS:Content-Length "@gt 1048576" "id:9900002,phase:1,pass,nolog,t:none,ctl:requestBodyAccess=Off"
`

const wafMethods = `SecAction "id:900200,phase:1,nolog,pass,t:none,setvar:'tx.allowed_methods=GET HEAD POST OPTIONS PUT PATCH DELETE'"
`

// WAFAllow turns rules off for one page. A star in Page stands for a number.
type WAFAllow struct {
	Page  string `json:"page"`
	Rules []int  `json:"rules"`
}

var (
	wafPageRe   = regexp.MustCompile(`^/[A-Za-z0-9._~/*-]{0,200}$`)
	wafNumberRe = regexp.MustCompile(`/[0-9]+(/|$)`)
)

// wafKinds says in plain words what a group of rules looks for.
var wafKinds = map[int]string{
	911: "Unusual kind of request", 913: "Program that looks for holes", 920: "Unusual request", 921: "Unusual request", 922: "Unusual request",
	930: "Address of a file on the server", 931: "Address of a foreign program", 932: "Commands for the server",
	933: "PHP code", 934: "Program code", 941: "Script or HTML", 942: "Database commands", 943: "Foreign session", 944: "Java code",
}

func wafReady() bool {
	if wafInApache() {
		return wafApacheReady()
	}
	return system.FileExists(wafConfPath)
}

// wafEngine is the word of ModSecurity for what somebody chose.
func wafEngine(mode string) string {
	return map[string]string{"watch": "DetectionOnly", "block": "On"}[mode]
}

// ensureWAF writes the settings when ModSecurity is installed. It runs at the
// start too, because a new hostQ can have better rules.
func (a *App) ensureWAF() error {
	if wafInApache() {
		if !wafApacheReady() {
			return nil
		}
		return os.MkdirAll(wafLogDir, 0700)
	}
	if found, _ := filepath.Glob(wafModules); len(found) == 0 || !system.FileExists(wafOwasp) {
		return nil
	}
	// What visitors typed can be in these files until hostQ has read them.
	if err := os.MkdirAll(wafLogDir, 0700); err != nil {
		return err
	}
	if err := ensureNginxPart(wafRulesPath, wafRules); err != nil {
		return err
	}
	return ensureNginxPart(wafConfPath, wafConf)
}

// dropWAF comes before the program is removed: Nginx does not start with
// settings that it does not know.
func dropWAF() error {
	old, err := os.ReadFile(wafConfPath)
	if os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	if err := os.Remove(wafConfPath); err != nil {
		return err
	}
	if err := testAndReloadNginx(); err != nil {
		_ = system.WriteFileAtomic(wafConfPath, old, 0644)
		return err
	}
	_ = os.Remove(wafRulesPath)
	return nil
}

func wafLog(domain string) string { return filepath.Join(wafLogDir, domain+".log") }

// wafLines are for the server block of a website.
func wafLines(web WebRules, domain string) string {
	engine := wafEngine(web.WAF)
	if engine == "" || wafInApache() || !wafReady() {
		return ""
	}
	return "    modsecurity on;\n    modsecurity_rules 'SecRuleEngine " + engine + "\nSecAuditLog " + filepath.ToSlash(wafLog(domain)) + "\n" + wafExceptions(web) + "';\n"
}

// wafExceptions are the rules for what somebody allowed.
func wafExceptions(web WebRules) string {
	b := strings.Builder{}
	for i, allow := range web.WAFAllow {
		if checkWAFAllow(allow) != nil {
			continue
		}
		off := ""
		for _, id := range allow.Rules {
			off += ",ctl:ruleRemoveById=" + strconv.Itoa(id)
		}
		page := strings.NewReplacer(".", "[.]", "*", "[0-9]+").Replace(allow.Page)
		b.WriteString(`SecRule REQUEST_FILENAME "@rx ^` + page + `$" "id:` + strconv.Itoa(9910000+i) + `,phase:1,pass,nolog,t:none` + off + "\"\n")
	}
	return b.String()
}

func checkWAFAllow(allow WAFAllow) error {
	if !wafPageRe.MatchString(allow.Page) || len(allow.Rules) == 0 || len(allow.Rules) > 60 {
		return errors.New("this cannot be allowed")
	}
	for _, id := range allow.Rules {
		if wafKinds[id/1000] == "" { // also the rules that count the others
			return errors.New("this cannot be allowed")
		}
	}
	return nil
}

// changeWAF does the buttons. It only changes the rules, see webTool.
func changeWAF(rules *WebRules, action, mode, page, ids string) (string, error) {
	switch action {
	case "web-waf":
		if mode != "" && mode != "watch" && mode != "block" {
			return "", errUnknownAction
		}
		if mode != "" && !wafReady() {
			return "", errors.New("ModSecurity is not installed on this server")
		}
		rules.WAF = mode
		return map[string]string{"": "ModSecurity is off.", "watch": "ModSecurity watches now and blocks nothing.", "block": "ModSecurity blocks now."}[mode], nil
	case "web-waf-allow":
		allow := WAFAllow{Page: page}
		for _, s := range strings.Fields(ids) {
			id, _ := strconv.Atoi(s)
			allow.Rules = append(allow.Rules, id)
		}
		if err := checkWAFAllow(allow); err != nil {
			return "", err
		}
		list := []WAFAllow{}
		for _, old := range rules.WAFAllow {
			if old.Page != page {
				list = append(list, old)
				continue
			}
			for _, id := range old.Rules {
				if !hasInt(allow.Rules, id) {
					allow.Rules = append(allow.Rules, id)
				}
			}
		}
		if len(list) >= wafMaxAllow {
			return "", errors.New("a website can allow 100 pages")
		}
		sort.Ints(allow.Rules)
		rules.WAFAllow = append(list, allow)
		return "This is allowed on " + page + " now.", nil
	case "web-waf-forget":
		list := []WAFAllow{}
		for _, old := range rules.WAFAllow {
			if old.Page != page {
				list = append(list, old)
			}
		}
		rules.WAFAllow = list
		return page + " is checked again.", nil
	}
	return "", errUnknownAction
}

func hasInt(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}

// ---- What it found ---------------------------------------------------------------

// WAFHit is one page on which something was found. It has nothing of what the
// visitor sent.
type WAFHit struct {
	Page    string    `json:"page"`
	Rules   []int     `json:"rules"`
	Count   int       `json:"count"`
	Last    time.Time `json:"last"`
	Blocked bool      `json:"blocked,omitempty"`
}

func wafMeans(ids []int) string {
	words := []string{}
	for _, id := range ids {
		if k := wafKinds[id/1000]; k != "" && !system.Has(words, k) {
			words = append(words, k)
		}
	}
	return strings.Join(words, ", ")
}

func (h WAFHit) Means() string   { return wafMeans(h.Rules) }
func (h WAFHit) CanAllow() bool  { return checkWAFAllow(WAFAllow{h.Page, h.Rules}) == nil }
func (h WAFHit) IDs() string     { return joinInts(h.Rules) }
func (w WAFAllow) Means() string { return wafMeans(w.Rules) }
func (a *App) wafHitsPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "modsecurity", domain+".json")
}

func joinInts(list []int) string {
	words := []string{}
	for _, n := range list {
		words = append(words, strconv.Itoa(n))
	}
	return strings.Join(words, " ")
}

func (a *App) loadWAFHits(domain string) (hits []WAFHit) {
	if data, err := os.ReadFile(a.wafHitsPath(domain)); err == nil {
		_ = json.Unmarshal(data, &hits)
	}
	return hits
}

func (a *App) saveWAFHits(domain string, hits []WAFHit) error {
	if err := os.MkdirAll(filepath.Dir(a.wafHitsPath(domain)), 0700); err != nil {
		return err
	}
	data, _ := json.Marshal(hits)
	return system.WriteFileAtomic(a.wafHitsPath(domain), data, 0600)
}

// readWAFLine keeps the page and the numbers of the rules. ok is false when the
// rules found too little to block it.
func readWAFLine(line []byte) (h WAFHit, ok bool) {
	var entry struct {
		Transaction struct {
			Request  struct{ URI string }
			Producer struct {
				Engine string `json:"secrules_engine"`
			}
			Messages []struct {
				Details struct {
					RuleID string `json:"ruleId"`
				}
			}
		}
	}
	if json.Unmarshal(line, &entry) != nil {
		return h, false
	}
	t, ids := entry.Transaction, []string{}
	for _, m := range t.Messages {
		ids = append(ids, m.Details.RuleID)
	}
	page, _, _ := strings.Cut(t.Request.URI, "?")
	return wafHit(page, t.Producer.Engine, ids)
}

// wafHit puts together what a log says about one request.
func wafHit(page, engine string, ids []string) (h WAFHit, ok bool) {
	h.Page = page
	for i := 0; i < 2; i++ { // twice, for numbers next to each other
		h.Page = wafNumberRe.ReplaceAllString(h.Page, "/*$1")
	}
	h.Page = system.Shorten(h.Page, 200)
	for _, s := range ids {
		id, _ := strconv.Atoi(s)
		if id == 949110 {
			ok = true
		} else if wafKinds[id/1000] != "" && !hasInt(h.Rules, id) {
			h.Rules = append(h.Rules, id)
		}
	}
	sort.Ints(h.Rules)
	h.Blocked = strings.EqualFold(engine, "enabled")
	return h, ok && len(h.Rules) > 0
}

func addWAFHit(hits []WAFHit, h WAFHit) []WAFHit {
	for i := range hits {
		if hits[i].Page != h.Page {
			continue
		}
		for _, id := range h.Rules {
			if !hasInt(hits[i].Rules, id) {
				hits[i].Rules = append(hits[i].Rules, id)
			}
		}
		sort.Ints(hits[i].Rules)
		hits[i].Count, hits[i].Last, hits[i].Blocked = hits[i].Count+1, h.Last, h.Blocked
		return hits
	}
	h.Count = 1
	return append(hits, h)
}

// wafLook reads the logs and empties them, because they can hold what visitors
// typed, and because an attack would let them grow.
func (a *App) wafLook(now time.Time) {
	logs, _ := filepath.Glob(filepath.Join(wafLogDir, "*.log"))
	for _, path := range logs {
		info, err := os.Stat(path)
		if err != nil || info.Size() == 0 {
			continue
		}
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			continue
		}
		domain, found := strings.TrimSuffix(filepath.Base(path), ".log"), []WAFHit{}
		for _, h := range readWAFLog(io.LimitReader(f, wafReadMax)) {
			h.Last = now
			found = append(found, h)
		}
		_ = f.Truncate(0)
		_ = f.Close()
		if _, ok := a.findSite(domain); !ok || len(found) == 0 {
			continue
		}
		a.withConfigLock(func() {
			hits := []WAFHit{}
			for _, h := range a.loadWAFHits(domain) {
				if now.Sub(h.Last) < wafKeep {
					hits = append(hits, h)
				}
			}
			for _, h := range found {
				hits = addWAFHit(hits, h)
			}
			sort.SliceStable(hits, func(i, j int) bool { return hits[i].Last.After(hits[j].Last) })
			if len(hits) > wafMaxHits {
				hits = hits[:wafMaxHits]
			}
			if err := a.saveWAFHits(domain, hits); err != nil {
				log.Printf("ModSecurity: %v", err)
			}
		})
	}
}

func (a *App) watchWAF() {
	for {
		time.Sleep(15 * time.Second)
		func() {
			defer func() {
				if p := recover(); p != nil {
					noteCrash("ModSecurity", p)
				}
			}()
			a.wafLook(time.Now())
		}()
	}
}

// forgetWAFHit takes a page off the list after somebody allowed it.
func (a *App) forgetWAFHit(domain, page string) {
	hits := []WAFHit{}
	for _, h := range a.loadWAFHits(domain) {
		if h.Page != page {
			hits = append(hits, h)
		}
	}
	_ = a.saveWAFHits(domain, hits)
}

type WAFView struct {
	Ready   bool // it can be turned on for this website
	Apache  bool // it is installed, but this website does not run on Apache
	Mode    string
	Hits    []WAFHit
	Allowed []WAFAllow
}

func (a *App) wafView(domain string, web WebRules) WAFView {
	v := WAFView{Ready: wafReady(), Mode: web.WAF, Allowed: web.WAFAllow}
	if v.Ready && !a.wafFits(domain) {
		v.Ready, v.Apache = false, true
	}
	if !v.Ready { // whatever was chosen, nothing is checked now
		v.Mode = ""
	}
	if v.Ready && v.Mode != "" {
		v.Hits = a.loadWAFHits(domain)
	}
	return v
}
