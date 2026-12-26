package panel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/DreamyMonk/hostQ/internal/certs"
)

// DNS records at Cloudflare: the five kinds that websites and mail need.

type cfRecord struct {
	ID       string `json:"id,omitempty"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	Content  string `json:"content"`
	Priority *int   `json:"priority,omitempty"`
	Proxied  *bool  `json:"proxied,omitempty"`
	TTL      int    `json:"ttl,omitempty"`
}

func (r cfRecord) Orange() bool { return r.Proxied != nil && *r.Proxied }
func (r cfRecord) Prio() int {
	if r.Priority == nil {
		return 10
	}
	return *r.Priority
}

// Text shows a TXT record without the quotes that DNS puts around it.
func (r cfRecord) Text() string {
	if r.Type == "TXT" && len(r.Content) > 1 && strings.HasPrefix(r.Content, `"`) && strings.HasSuffix(r.Content, `"`) {
		return strings.ReplaceAll(r.Content[1:len(r.Content)-1], `" "`, "")
	}
	return r.Content
}

const cfDNSNeed = "DNS: Edit"

var (
	cfTypes  = []string{"A", "AAAA", "CNAME", "MX", "TXT"}
	cfNameRe = regexp.MustCompile(`^(?:\*\.)?(?:[a-z0-9_](?:[a-z0-9_-]{0,61}[a-z0-9_])?\.)+[a-z0-9-]{2,63}$`)
)

func (c cfConn) records() ([]cfRecord, error) {
	var all []cfRecord
	if err := c.call(http.MethodGet, c.zonePath("/dns_records?per_page=1000"), nil, &all, cfDNSNeed); err != nil {
		return nil, err
	}
	out := []cfRecord{}
	for _, r := range all {
		if hasString(cfTypes, r.Type) && cfIDRe.MatchString(r.ID) {
			r.Name = strings.ToLower(r.Name)
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID // Cloudflare promises no order, and a plan must stay the same
	})
	return out, nil
}

// ownRecord reads a record again and checks that it may be changed here.
func (c cfConn) ownRecord(id string, site Site, who string) (cfRecord, error) {
	r := cfRecord{}
	if !cfIDRe.MatchString(id) {
		return r, errors.New("this record no longer exists")
	}
	if err := c.call(http.MethodGet, c.zonePath("/dns_records/"+id), nil, &r, cfDNSNeed); err != nil {
		return r, err
	}
	if !hasString(cfTypes, r.Type) || !cfMayName(c, site, who, strings.ToLower(r.Name)) {
		return r, errors.New("this record belongs to another part of the domain")
	}
	return r, nil
}

// cfRecordFrom checks what somebody typed.
func cfRecordFrom(form url.Values, zone string) (cfRecord, error) {
	get := func(k string) string { return strings.TrimSpace(form.Get(k)) }
	host := func(s string) string { return strings.TrimSuffix(strings.ToLower(s), ".") }
	r := cfRecord{Type: strings.ToUpper(get("type")), Name: host(get("name")), Content: get("content"), TTL: 1}
	if r.Name == "" || r.Name == "@" {
		r.Name = zone
	} else if r.Name != zone && !strings.HasSuffix(r.Name, "."+zone) {
		r.Name += "." + zone
	}
	if !cfNameRe.MatchString(r.Name) || len(r.Name) > 253 {
		return r, errors.New("the name can have letters, numbers, dots and dashes. Use @ for the domain itself")
	}
	ip := net.ParseIP(r.Content)
	switch r.Type {
	case "A":
		if ip == nil || ip.To4() == nil {
			return r, errors.New("an A record needs an IPv4 address, such as 203.0.113.7")
		}
	case "AAAA":
		if ip == nil || ip.To4() != nil {
			return r, errors.New("an AAAA record needs an IPv6 address, such as 2001:db8::7")
		}
	case "CNAME", "MX":
		r.Content = host(r.Content)
		if !cfNameRe.MatchString(r.Content) {
			return r, errors.New("this kind of record needs a name, such as mail.example.com")
		}
		if r.Type == "MX" {
			p, err := strconv.Atoi(get("priority"))
			if err != nil || p < 0 || p > 65535 {
				return r, errors.New("the priority is a number, usually 10")
			}
			r.Priority = &p
		}
	case "TXT":
		text := cfRecord{Type: "TXT", Content: r.Content}.Text()
		if text == "" || len(text) > 2000 || strings.ContainsAny(text, "\r\n\"\\") {
			return r, errors.New("paste the text in one line, without quotes")
		}
		r.Content = quoteTXT(text)
	default:
		return r, errors.New("choose A, AAAA, CNAME, MX or TXT")
	}
	if r.Type == "A" || r.Type == "AAAA" || r.Type == "CNAME" {
		on := form.Get("proxied") == "1"
		r.Proxied = &on
	}
	return r, nil
}

// quoteTXT writes the form that DNS uses: parts of at most 255 bytes.
func quoteTXT(text string) string {
	parts := []string{}
	for len(text) > 255 {
		parts, text = append(parts, `"`+text[:255]+`"`), text[255:]
	}
	return strings.Join(append(parts, `"`+text+`"`), " ")
}

func (a *App) cfSaveRecord(r *http.Request, site Site, c cfConn, who string) (string, error) {
	next, err := cfRecordFrom(r.Form, c.Zone)
	if err != nil {
		return "", err
	}
	if !cfMayName(c, site, who, next.Name) {
		return "", errors.New("you can only add names of " + site.Domain)
	}
	id := r.FormValue("id")
	if id == "" {
		return next.Type + " record for " + next.Name + " added.", c.call(http.MethodPost, c.zonePath("/dns_records"), next, nil, cfDNSNeed)
	}
	old, err := c.ownRecord(id, site, who)
	if err != nil {
		return "", err
	}
	if old.Type != next.Type {
		return "", errors.New("the kind of a record cannot change. Delete it and add a new one")
	}
	if next.TTL = old.TTL; next.TTL < 1 {
		next.TTL = 1
	}
	return next.Type + " record for " + next.Name + " saved.", c.call(http.MethodPatch, c.zonePath("/dns_records/"+id), next, nil, cfDNSNeed)
}

func (a *App) cfDeleteRecord(id string, site Site, c cfConn, who string) (string, error) {
	old, err := c.ownRecord(id, site, who)
	if err != nil {
		return "", err
	}
	return old.Type + " record for " + old.Name + " deleted.", c.call(http.MethodDelete, c.zonePath("/dns_records/"+id), nil, nil, cfDNSNeed)
}

// ---- Point the domain to this server ---------------------------------------

// cfChange is one step, shown before it is done.
type cfChange struct {
	Do       string // add, change or delete
	Name     string
	Old, New string
	id       string
	oldType  string
	rec      cfRecord
}

// pointPlan finds what keeps names from leading here. It looks only at A, AAAA
// and CNAME records, so that mail and proofs of ownership stay as they are.
func pointPlan(records []cfRecord, names []string, ip4, ip6 string, orange bool) []cfChange {
	plan := []cfChange{}
	for _, name := range names {
		var v4, v6, alias []cfRecord
		for _, r := range records {
			if r.Name != name {
				continue
			}
			switch r.Type {
			case "A":
				v4 = append(v4, r)
			case "AAAA":
				v6 = append(v6, r)
			case "CNAME":
				alias = append(alias, r)
			}
		}
		if len(alias) > 0 && alias[0].Content != name && hasString(names, strings.ToLower(alias[0].Content)) {
			continue // www that follows the main name, which is in this list
		}
		proxied := orange
		set := func(old *cfRecord, kind, ip string) {
			next := cfChange{Do: "add", Name: name, New: kind + " " + ip}
			if old != nil {
				on := old.Orange()
				next.Do, next.Old, next.id, next.oldType, proxied = "change", old.Type+" "+old.Content, old.ID, old.Type, on
			}
			on := proxied
			next.rec = cfRecord{Type: kind, Name: name, Content: ip, Proxied: &on, TTL: 1}
			plan = append(plan, next)
		}
		drop := func(r cfRecord) {
			plan = append(plan, cfChange{Do: "delete", Name: name, Old: r.Type + " " + r.Content, id: r.ID, oldType: r.Type})
		}
		// One record of each kind may stay: the one that is right already.
		keep := func(list []cfRecord, kind, ip string) {
			right := -1
			for i, r := range list {
				if ip != "" && net.ParseIP(r.Content).Equal(net.ParseIP(ip)) {
					right = i
				}
			}
			for i := range list {
				switch {
				case i == right:
				case right < 0 && i == 0 && ip != "":
					set(&list[0], kind, ip)
				default:
					drop(list[i])
				}
			}
		}
		if len(alias) > 0 {
			set(&alias[0], "A", ip4)
			continue
		}
		if keep(v4, "A", ip4); len(v4) == 0 {
			set(nil, "A", ip4)
		}
		keep(v6, "AAAA", ip6)
	}
	return plan
}

// planKey names a plan, so that only what was shown is done.
func planKey(plan []cfChange) string {
	h := sha256.New()
	for _, c := range plan {
		fmt.Fprintf(h, "%s|%s|%s|%s|%s|%v\n", c.Do, c.Name, c.Old, c.New, c.id, c.rec.Orange())
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// Orange tells whether the new record goes through Cloudflare.
func (c cfChange) Orange() bool { return c.rec.Orange() }

// serverIPs picks one public address of each kind.
var serverIPs = func() (ip4, ip6 string) {
	for _, s := range certs.PublicIPs() {
		if ip := net.ParseIP(s); ip.To4() != nil && ip4 == "" {
			ip4 = s
		} else if ip.To4() == nil && ip6 == "" && !strings.HasPrefix(s, "fd") {
			ip6 = s
		}
	}
	return ip4, ip6
}

func (a *App) cfPointPlan(site Site, c cfConn, records []cfRecord) ([]cfChange, error) {
	ip4, ip6 := serverIPs()
	if ip4 == "" {
		return nil, errors.New("this server does not know its own public address, as is usual behind a provider's firewall. Set the A record below yourself")
	}
	if !hasIPv6() {
		ip6 = ""
	}
	return pointPlan(records, a.cfHosts(c, site.Domain), ip4, ip6, site.SSL), nil
}

func (a *App) cfPoint(site Site, c cfConn, shown string) (string, error) {
	records, err := c.records()
	if err != nil {
		return "", err
	}
	plan, err := a.cfPointPlan(site, c, records)
	if err != nil {
		return "", err
	}
	if len(plan) == 0 {
		return site.Domain + " already points to this server.", nil
	}
	if planKey(plan) != shown {
		return "", errors.New("the DNS records changed meanwhile, so nothing was done. Look at the new list and try again")
	}
	for i, p := range plan {
		path, method := "/dns_records", http.MethodPost
		var in any = p.rec
		switch {
		case p.Do == "delete":
			path, method, in = path+"/"+p.id, http.MethodDelete, nil
		case p.Do == "change" && p.oldType == p.rec.Type:
			path, method = path+"/"+p.id, http.MethodPatch
		case p.Do == "change":
			path, method = path+"/"+p.id, http.MethodPut // another kind of record
		}
		if err := c.call(method, c.zonePath(path), in, nil, cfDNSNeed); err != nil {
			if i > 0 {
				return "", fmt.Errorf("%d of %d changes were made, then this one failed: %s: %w", i, len(plan), p.Name, err)
			}
			return "", err
		}
	}
	return site.Domain + " now points to this server. It can take a few minutes until everybody sees it.", nil
}

// ---- The page --------------------------------------------------------------

type cfView struct {
	On, Whole, Mine  bool
	Zone, Err        string
	SSL, SSLName     string
	SSLBad, Attack   bool
	Until, Problem   string
	Records          []cfRecord
	Plan             []cfChange
	PlanKey, PlanErr string
	Edge, Orange     bool
	EdgeMissing      string
	Others           []string
	TokenURL         string
}

// cfTokenURL opens Cloudflare's page for a new token with most permissions
// chosen. It names nothing about this server.
func cfTokenURL() string {
	keys, _ := json.Marshal([]map[string]string{{"key": "zone", "type": "read"}, {"key": "zone_settings", "type": "edit"}, {"key": "dns", "type": "edit"}, {"key": "cache", "type": "purge"}})
	return "https://dash.cloudflare.com/profile/api-tokens?permissionGroupKeys=" + url.QueryEscape(string(keys)) + "&accountId=*&zoneId=all&name=hostQ"
}

func (a *App) cfTab(r *http.Request, site Site, customer bool, data map[string]any) {
	c := a.loadCF(site.Domain)
	who, err := cfWho(r, customer)
	if err != nil {
		return
	}
	v := cfView{On: c.On(), Zone: c.Zone, Edge: c.Edge, Problem: c.Problem, Mine: who == cfByAdmin || c.By == who}
	defer func() { data["CF"] = v }()
	if !v.On {
		v.Others, v.TokenURL = a.cfOthers(site.Domain, who), cfTokenURL()
		return
	}
	v.Whole, v.EdgeMissing = cfWhole(c, site, who), a.cfEdgeMissing(site)
	if _, o := a.attackTimer(c.ZoneID); !o.AttackUntil.IsZero() {
		v.Until = o.AttackUntil.Local().Format("15:04")
	}
	var records []cfRecord
	var errs [3]error
	var level string
	var wg sync.WaitGroup
	for _, work := range []func(){
		func() { v.SSL, errs[0] = c.setting("ssl") },
		func() { level, errs[1] = c.setting("security_level") },
		func() { records, errs[2] = c.records() },
	} {
		wg.Add(1)
		go func(work func()) { defer wg.Done(); work() }(work)
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil && v.Err == "" {
			v.Err = err.Error() + "."
		}
	}
	v.Attack, v.SSLName = level == cfAttack, cfSSLNames[v.SSL]
	v.SSLBad = v.SSL == "off" || v.SSL == "flexible"
	for _, rec := range records {
		if cfMayName(c, site, who, rec.Name) {
			v.Records = append(v.Records, rec)
		}
		v.Orange = v.Orange || rec.Name == site.Domain && rec.Orange()
	}
	if errs[2] == nil {
		var err error
		if v.Plan, err = a.cfPointPlan(site, c, records); err != nil {
			v.PlanErr = err.Error() + "."
		}
		v.PlanKey = planKey(v.Plan)
	}
}
