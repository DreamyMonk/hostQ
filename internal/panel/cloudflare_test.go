package panel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
)

const cfTestToken = "tok_0123456789abcdefghijklmnopqrstuvwxyz"

// fakeCF plays Cloudflare: one domain, its settings, records and cache rules.
type fakeCF struct {
	sync.Mutex
	zone     string
	settings map[string]string
	records  map[string]cfRecord
	rules    []cfRule
	hasRules bool
	purged   []string
	calls    []string
	down     bool
	next     int
}

func (f *fakeCF) id() string { f.next++; return fmt.Sprintf("%032x", f.next) }

func newFakeCF(t *testing.T, zone string) *fakeCF {
	f := &fakeCF{zone: zone, settings: map[string]string{"ssl": "flexible", "security_level": "high"}, records: map[string]cfRecord{}, next: 100}
	server := httptest.NewServer(f)
	was := cfAPI
	cfAPI = server.URL
	t.Cleanup(func() { cfAPI = was; server.Close() })
	return f
}

func (f *fakeCF) add(kind, name, content string) string {
	id := f.id()
	f.records[id] = cfRecord{ID: id, Type: kind, Name: name, Content: content}
	return id
}

const cfTestZone = "0000000000000000000000000000000a"
const cfTestSet = "0000000000000000000000000000000b"

func (f *fakeCF) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	f.calls = append(f.calls, r.Method+" "+r.URL.Path)
	fail := func(code int, msg string) {
		w.WriteHeader(code)
		fmt.Fprintf(w, `{"success":false,"errors":[{"code":%d,"message":%q}],"result":null}`, code, msg)
	}
	send := func(v any) {
		data, _ := json.Marshal(v)
		fmt.Fprintf(w, `{"success":true,"errors":[],"result":%s}`, data)
	}
	if f.down {
		fail(500, "down")
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+cfTestToken {
		fail(403, "Authentication error")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/zones/"+cfTestZone)
	last := path[strings.LastIndex(path, "/")+1:]
	switch {
	case path == "/zones":
		zones := []cfZone{}
		if r.URL.Query().Get("name") == f.zone {
			zones = append(zones, cfZone{cfTestZone, f.zone, "active"})
		}
		send(zones)
	case strings.HasPrefix(path, "/settings/"):
		if r.Method == http.MethodPatch {
			var in struct{ Value string }
			_ = json.NewDecoder(r.Body).Decode(&in)
			f.settings[last] = in.Value
		}
		send(map[string]string{"id": last, "value": f.settings[last]})
	case path == "/purge_cache":
		var in struct{ Hosts []string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.purged = in.Hosts
		send(map[string]string{})
	case path == "/dns_records" && r.Method == http.MethodGet:
		list := []cfRecord{}
		for _, rec := range f.records {
			list = append(list, rec)
		}
		send(list)
	case strings.HasPrefix(path, "/dns_records"):
		var in cfRecord
		_ = json.NewDecoder(r.Body).Decode(&in)
		old, there := f.records[last]
		if r.Method != http.MethodPost && !there {
			fail(404, "Record does not exist.")
			return
		}
		switch r.Method {
		case http.MethodGet:
			send(old)
			return
		case http.MethodDelete:
			delete(f.records, last)
		case http.MethodPost:
			in.ID = f.id()
			f.records[in.ID] = in
		default:
			if r.Method == http.MethodPatch && in.Type != old.Type {
				fail(400, "type")
				return
			}
			in.ID = last
			f.records[last] = in
		}
		send(in)
	case path == cfCachePhase && r.Method == http.MethodGet:
		if !f.hasRules {
			fail(404, "could not find entrypoint ruleset")
			return
		}
		send(map[string]any{"id": cfTestSet, "rules": f.rules})
	case path == cfCachePhase && r.Method == http.MethodPut:
		var in struct{ Rules []cfRule }
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.hasRules, f.rules = true, in.Rules
		for i := range f.rules {
			f.rules[i].ID = f.id()
		}
		send(map[string]any{"id": cfTestSet})
	case strings.HasPrefix(path, "/rulesets/"+cfTestSet+"/rules"):
		var in cfRule
		_ = json.NewDecoder(r.Body).Decode(&in)
		kept := []cfRule{}
		for _, rule := range f.rules {
			if rule.ID == last {
				if r.Method == http.MethodDelete {
					continue
				}
				in.ID = rule.ID
				rule = in
			}
			kept = append(kept, rule)
		}
		if r.Method == http.MethodPost {
			in.ID = f.id()
			kept = append([]cfRule{in}, kept...)
		}
		f.rules = kept
		send(map[string]any{"id": cfTestSet})
	default:
		fail(404, "no route "+r.URL.Path)
	}
}

func cfForm(kv ...string) *http.Request {
	form := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		form.Set(kv[i], kv[i+1])
	}
	r := httptest.NewRequest("POST", "/site-tool", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	_ = r.ParseForm()
	return r
}

func cfTestSite(t *testing.T, domain string) (*App, Site) {
	a := siteTestApp(t)
	put(t, filepath.Join(a.cfg.WebRoot, domain, "htdocs", "index.php"), "<?php")
	addTestSite(t, a, SiteMeta{Domain: domain, Cache: true})
	site, ok := a.findSite(domain)
	if !ok {
		t.Fatal("no website")
	}
	return a, site
}

func TestCloudflareConnect(t *testing.T) {
	f := newFakeCF(t, "example.com")
	a, site := cfTestSite(t, "shop.example.com")
	for _, c := range []struct{ token, say string }{{"short", "paste the API token"}, {strings.Repeat("x", 40), "Zone: Read"}} {
		if _, err := a.cfTool(cfForm("token", c.token), site, false, "cf-connect"); err == nil || !strings.Contains(err.Error(), c.say) || a.loadCF(site.Domain).On() {
			t.Errorf("%s: %v", c.token, err)
		}
	}
	if _, err := a.cfTool(cfForm("token", cfTestToken), site, false, "cf-connect"); err != nil {
		t.Fatal(err)
	}
	c := a.loadCF(site.Domain)
	if c.Zone != "example.com" || c.ZoneID != cfTestZone || c.By != cfByAdmin {
		t.Fatalf("%+v", c)
	}
	f.add("MX", "example.com", "mail.example.com")
	data := map[string]any{"Title": "x", "Site": site, "Tab": "cloudflare", "Output": ""}
	a.cfTab(httptest.NewRequest("GET", "/site", nil), site, false, data)
	w := httptest.NewRecorder()
	a.render(w, "site", data)
	page := w.Body.String()
	for _, want := range []string{"example.com is connected", "Flexible", "Turn on for one hour", "mail.example.com", "Add a record"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	if strings.Contains(page, cfTestToken) || !strings.Contains(page, "</html>") {
		t.Error("the page shows the token, or is broken")
	}
	addTestSite(t, a, SiteMeta{Domain: "shop.example.com.cf"})
	if m := a.listSiteMeta(); len(m) != 2 || len(a.cfDomains()) != 1 {
		t.Errorf("connections and websites are mixed up: %+v %v", m, a.cfDomains())
	}
	// Another website can use the same token without seeing it.
	addTestSite(t, a, SiteMeta{Domain: "blog.example.com"})
	other, _ := a.findSite("blog.example.com")
	if _, err := a.cfTool(cfForm("from", site.Domain), other, false, "cf-connect"); err != nil || a.loadCF(other.Domain).Token != cfTestToken {
		t.Error(err)
	}
	f.down = true
	if _, err := a.cfTool(cfForm(), site, false, "cf-disconnect"); err != nil || system.PathTaken(a.cfPath(site.Domain)) {
		t.Errorf("the token was not forgotten: %v", err)
	}
}

func TestCloudflareSSLNeedsACertificate(t *testing.T) {
	f := newFakeCF(t, "example.com")
	a, site := cfTestSite(t, "example.com")
	_, _ = a.cfTool(cfForm("token", cfTestToken), site, false, "cf-connect")
	was := cfTrustsServer
	defer func() { cfTrustsServer = was }()
	cfTrustsServer = func(string) error { return fmt.Errorf("expired") }
	if _, err := a.cfTool(cfForm("value", "strict"), site, false, "cf-ssl"); err == nil || f.settings["ssl"] != "flexible" {
		t.Error("strict without a certificate takes the website offline")
	}
	cfTrustsServer = func(string) error { return nil }
	if _, err := a.cfTool(cfForm("value", "off"), site, false, "cf-ssl"); err == nil {
		t.Error("SSL can be turned off")
	}
	if _, err := a.cfTool(cfForm("value", "strict"), site, false, "cf-ssl"); err != nil || f.settings["ssl"] != "strict" {
		t.Error(err, f.settings)
	}
}

func TestUnderAttackEndsByItself(t *testing.T) {
	f := newFakeCF(t, "example.com")
	a, site := cfTestSite(t, "example.com")
	_, _ = a.cfTool(cfForm("token", cfTestToken), site, false, "cf-connect")
	on := func() {
		if _, err := a.cfTool(cfForm(), site, false, "cf-attack-on"); err != nil || f.settings["security_level"] != cfAttack {
			t.Fatal(err, f.settings)
		}
	}
	on()
	on() // one more hour; what was there before is still known
	if c := a.loadCF(site.Domain); c.AttackBefore != "high" || time.Until(c.AttackUntil) < 59*time.Minute {
		t.Fatalf("%+v", c)
	}
	calls := len(f.calls)
	a.endAttacks(time.Now().Add(50 * time.Minute))
	if len(f.calls) != calls {
		t.Error("Cloudflare is asked although nothing is due")
	}
	due := time.Now().Add(61 * time.Minute).Truncate(10 * time.Minute).Add(10 * time.Minute)
	f.down = true
	a.endAttacks(due)
	if c := a.loadCF(site.Domain); c.Problem == "" || c.AttackUntil.IsZero() {
		t.Errorf("a failure is not kept: %+v", c)
	}
	f.down = false
	a.endAttacks(due.Add(time.Minute)) // waits for the next try
	if f.settings["security_level"] != cfAttack {
		t.Error("tried again too early")
	}
	a.endAttacks(due.Add(10 * time.Minute))
	if c := a.loadCF(site.Domain); f.settings["security_level"] != "high" || !c.AttackUntil.IsZero() || c.Problem != "" {
		t.Errorf("%+v %v", c, f.settings)
	}
	// Somebody turned it off at Cloudflare and chose another level.
	on()
	f.settings["security_level"] = "low"
	a.endAttacks(due.Add(time.Hour))
	if f.settings["security_level"] != "low" || !a.loadCF(site.Domain).AttackUntil.IsZero() {
		t.Error("the owner's own choice was changed")
	}
	// Two websites of one domain share it.
	f.settings["security_level"] = "essentially_off"
	addTestSite(t, a, SiteMeta{Domain: "blog.example.com"})
	blog, _ := a.findSite("blog.example.com")
	_, _ = a.cfTool(cfForm("from", site.Domain), blog, false, "cf-connect")
	on()
	data := map[string]any{}
	a.cfTab(httptest.NewRequest("GET", "/site", nil), blog, false, data)
	if v := data["CF"].(cfView); !v.Attack || v.Until == "" {
		t.Errorf("the other website does not know when it ends: %+v", v)
	}
	if _, err := a.cfTool(cfForm(), blog, false, "cf-attack-on"); err != nil || !a.loadCF(site.Domain).AttackUntil.IsZero() || a.loadCF(blog.Domain).AttackBefore != "essentially_off" {
		t.Error("the timer did not move", err)
	}
	if _, err := a.cfTool(cfForm(), site, false, "cf-attack-off"); err != nil || f.settings["security_level"] != "essentially_off" || !a.loadCF(blog.Domain).AttackUntil.IsZero() {
		t.Error(err, f.settings)
	}
	// A deleted website does not leave it on.
	f.settings["security_level"] = "high"
	on()
	_, _ = a.deleteSite(site)
	if f.settings["security_level"] != "high" || system.PathTaken(a.cfPath(site.Domain)) {
		t.Error("still on after the website was deleted")
	}
}

func TestPagesAtCloudflare(t *testing.T) {
	f := newFakeCF(t, "example.com")
	a, site := cfTestSite(t, "example.com")
	_, _ = a.cfTool(cfForm("token", cfTestToken), site, false, "cf-connect")
	if why := a.cfEdgeMissing(site); !strings.Contains(why, "WordPress") {
		t.Error(why)
	}
	if _, err := a.cfTool(cfForm(), site, false, "cf-edge-on"); err == nil || len(f.rules) > 0 {
		t.Error("offered without WordPress")
	}
	for _, name := range []string{"wp-config.php", "wp-load.php"} {
		put(t, filepath.Join(site.Root, name), "<?php")
	}
	f.hasRules, f.rules = true, []cfRule{{ID: f.id(), Description: "mine", Expression: "x"}}
	c := a.loadCF(site.Domain)
	for i := 0; i < 2; i++ { // twice makes no second rule
		if err := c.putEdgeRule(site.Domain, a.cfHosts(c, site.Domain)); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.rules) != 2 || f.rules[1].Description != "mine" {
		t.Fatalf("%+v", f.rules)
	}
	rule := f.rules[0]
	for _, want := range []string{`http.host in {"example.com" "www.example.com"}`, `not http.cookie contains "wordpress_logged_in"`, `not http.cookie contains "woocommerce_"`, `not http.request.uri.path contains "/checkout"`, `http.request.uri.query eq ""`} {
		if !strings.Contains(rule.Expression, want) {
			t.Errorf("no %s", want)
		}
	}
	if mode := rule.Parameters["edge_ttl"].(map[string]any)["mode"]; mode != "bypass_by_default" {
		t.Errorf("pages without permission are kept: %v", mode)
	}
	m := SiteMeta{Domain: site.Domain, Root: site.Root, Cache: true, PHPVersion: "8.4"}
	if off := a.renderSite(m, true, false); strings.Contains(off, "Cloudflare-CDN") || strings.Contains(off, "hostq_edge") {
		at := strings.Index(off, "Cloudflare")
		t.Errorf("the header is there while it is off: %s", system.Shorten(off[at:], 200))
	}
	_ = a.changeCF(site.Domain, func(c *cfConn) { c.Edge = true })
	conf := a.renderSite(m, true, false)
	if strings.Count(conf, "map ") != 1 || strings.Count(conf, "add_header Cloudflare-CDN-Cache-Control "+cfEdgeVar(site.Domain)+";") != 1 || strings.Contains(conf, "%!") {
		t.Errorf("%s", conf)
	}
	if !regexp.MustCompile(`(?s)\}\nmap "\$status:\$hostq_skip:[^\n]*\{\n    default "";\n    "200:::" "max-age=600";\n\}\n$`).MatchString(conf) {
		t.Error("the map is not after the servers")
	}
	m.Cache = false
	if strings.Contains(a.renderSite(m, true, false), "map ") {
		t.Error("used without the page cache, whose rules it needs")
	}
	if err := c.dropEdgeRule(site.Domain); err != nil || len(f.rules) != 1 || f.rules[0].Description != "mine" {
		t.Errorf("%v %+v", err, f.rules)
	}
	if err := a.cfPurge(site.Domain); err != nil || strings.Join(f.purged, " ") != "example.com www.example.com" {
		t.Error(err, f.purged)
	}
	// The first rule of a domain that has none.
	f.hasRules, f.rules = false, nil
	if err := c.putEdgeRule(site.Domain, []string{"example.com"}); err != nil || len(f.rules) != 1 {
		t.Error(err, f.rules)
	}
}

func TestCloudflareRecords(t *testing.T) {
	good := []url.Values{
		{"type": {"A"}, "name": {"@"}, "content": {"203.0.113.7"}, "proxied": {"1"}},
		{"type": {"AAAA"}, "name": {"www"}, "content": {"2001:db8::7"}},
		{"type": {"CNAME"}, "name": {"zb1.example.com"}, "content": {"Zmverify.Zoho.com."}},
		{"type": {"MX"}, "name": {""}, "content": {"mx.zoho.com"}, "priority": {"10"}},
		{"type": {"TXT"}, "name": {"zmail._domainkey"}, "content": {"v=DKIM1; p=" + strings.Repeat("A", 400)}},
	}
	names := []string{"example.com", "www.example.com", "zb1.example.com", "example.com", "zmail._domainkey.example.com"}
	for i, form := range good {
		r, err := cfRecordFrom(form, "example.com")
		if err != nil || r.Name != names[i] {
			t.Errorf("%v: %v %s", form, err, r.Name)
		}
		if r.Type == "TXT" && (r.Text() != form.Get("content") || !strings.Contains(r.Content, `" "`)) {
			t.Errorf("%s", r.Content)
		}
	}
	for _, form := range []url.Values{
		{"type": {"A"}, "name": {"@"}, "content": {"2001:db8::7"}},
		{"type": {"A"}, "name": {"a b"}, "content": {"203.0.113.7"}},
		{"type": {"MX"}, "name": {"@"}, "content": {"mx.zoho.com"}, "priority": {"x"}},
		{"type": {"MX"}, "name": {"@"}, "content": {"not a name"}, "priority": {"1"}},
		{"type": {"TXT"}, "name": {"@"}, "content": {"a\nb"}},
		{"type": {"NS"}, "name": {"@"}, "content": {"ns.example.com"}},
	} {
		if _, err := cfRecordFrom(form, "example.com"); err == nil {
			t.Errorf("%v is accepted", form)
		}
	}
}

func TestPointingADomainHere(t *testing.T) {
	f := newFakeCF(t, "example.com")
	a, site := cfTestSite(t, "example.com")
	_, _ = a.cfTool(cfForm("token", cfTestToken), site, false, "cf-connect")
	was := serverIPs
	defer func() { serverIPs = was }()
	serverIPs = func() (string, string) { return "203.0.113.7", "" }
	a1 := f.add("A", "example.com", "198.51.100.1")
	f.add("A", "example.com", "198.51.100.2")
	f.add("AAAA", "example.com", "2001:db8::1")
	f.add("CNAME", "www.example.com", "old-host.example.net")
	mx := f.add("MX", "example.com", "mx.zoho.com")
	txt := f.add("TXT", "example.com", `"v=spf1 -all"`)
	f.add("A", "other.example.com", "198.51.100.9")
	c := a.loadCF(site.Domain)
	records, _ := c.records()
	plan, err := a.cfPointPlan(site, c, records)
	if err != nil || len(plan) != 4 {
		t.Fatalf("%v %+v", err, plan)
	}
	if _, err := a.cfTool(cfForm("plan", "wrong"), site, false, "cf-dns-point"); err == nil || f.records[a1].Content != "198.51.100.1" {
		t.Error("done without showing it first")
	}
	if _, err := a.cfTool(cfForm("plan", planKey(plan)), site, false, "cf-dns-point"); err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, r := range f.records {
		got[r.Type+" "+r.Name+" "+r.Content]++
	}
	for _, want := range []string{"A example.com 203.0.113.7", "A www.example.com 203.0.113.7", "A other.example.com 198.51.100.9", "MX example.com mx.zoho.com", `TXT example.com "v=spf1 -all"`} {
		if got[want] != 1 {
			t.Errorf("%q: %v", want, got)
		}
	}
	if len(f.records) != 5 || f.records[mx].ID == "" || f.records[txt].ID == "" {
		t.Errorf("%v", got)
	}
	records, _ = c.records()
	if plan, _ = a.cfPointPlan(site, c, records); len(plan) != 0 {
		t.Errorf("never finished: %+v", plan)
	}
	// www that follows the domain needs no change.
	if plan := pointPlan([]cfRecord{{ID: a1, Type: "A", Name: "example.com", Content: "203.0.113.7"}, {ID: mx, Type: "CNAME", Name: "www.example.com", Content: "example.com"}}, []string{"example.com", "www.example.com"}, "203.0.113.7", "", true); len(plan) != 0 {
		t.Errorf("%+v", plan)
	}
}

func asAnna(r *http.Request) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), customerKey{}, Customer{Username: "anna"}))
}

// A website that is only a part of a domain must not reach the rest of it.
func TestCustomerStaysInOwnPartOfTheDomain(t *testing.T) {
	f := newFakeCF(t, "example.com")
	a, site := cfTestSite(t, "shop.example.com")
	_, _ = a.cfTool(cfForm("token", cfTestToken), site, false, "cf-connect")
	theirs, mine := f.add("MX", "example.com", "mx.zoho.com"), f.add("TXT", "shop.example.com", `"x"`)
	for _, action := range []string{"cf-attack-on", "cf-attack-off", "cf-ssl", "cf-disconnect"} {
		if _, err := a.cfTool(asAnna(cfForm("value", "strict")), site, true, action); err == nil || !strings.Contains(err.Error(), "administrator") {
			t.Errorf("%s: %v", action, err)
		}
	}
	for _, form := range [][]string{{"type", "TXT", "name", "@", "content", "x"}, {"type", "MX", "name", "@", "content", "evil.net", "priority", "1", "id", theirs}} {
		if _, err := a.cfTool(asAnna(cfForm(form...)), site, true, "cf-dns-save"); err == nil {
			t.Errorf("%v is allowed", form)
		}
	}
	// Renaming a record of others to an own name is no way around it either.
	if _, err := a.cfTool(asAnna(cfForm("type", "MX", "name", "shop", "content", "evil.net", "priority", "1", "id", theirs)), site, true, "cf-dns-save"); err == nil {
		t.Error("took over a record")
	}
	if _, err := a.cfTool(asAnna(cfForm("id", theirs)), site, true, "cf-dns-delete"); err == nil || f.records[theirs].Content != "mx.zoho.com" {
		t.Error("deleted a record of the domain")
	}
	data := map[string]any{}
	a.cfTab(asAnna(httptest.NewRequest("GET", "/site", nil)), site, true, data)
	if v := data["CF"].(cfView); len(v.Records) != 1 || v.Records[0].ID != mine || v.Whole || v.Mine {
		t.Errorf("%+v", v)
	}
	if _, err := a.cfTool(asAnna(cfForm("id", mine)), site, true, "cf-dns-delete"); err != nil {
		t.Error(err)
	}
	if others := a.cfOthers("x.org", "anna"); len(others) != 0 {
		t.Errorf("a customer can borrow the administrator's token: %v", others)
	}
	// The website went from another customer to this one: the token did not.
	_ = a.changeCF(site.Domain, func(c *cfConn) { c.By = "bob" })
	if _, err := a.cfTool(asAnna(cfForm()), site, true, "cf-attack-on"); err == nil {
		t.Error("uses the token of the customer before")
	}
	if _, err := a.cfTool(cfForm(), site, true, "cf-attack-on"); err == nil {
		t.Error("nobody in particular is taken for the administrator")
	}
	_ = a.changeCF(site.Domain, func(c *cfConn) { c.By = "anna" })
	if _, err := a.cfTool(asAnna(cfForm()), site, true, "cf-attack-on"); err != nil {
		t.Errorf("cannot use the own token: %v", err)
	}
}

func TestRealIPConf(t *testing.T) {
	conf := realIPConf()
	if strings.Count(conf, "set_real_ip_from ") != len(web.CloudflareRanges) || !strings.HasSuffix(conf, "\nreal_ip_header CF-Connecting-IP;\n") || strings.Contains(conf, ";;") {
		t.Error(conf)
	}
	for _, line := range strings.Split(strings.TrimSpace(conf), "\n")[1:] {
		if !strings.HasSuffix(line, ";") {
			t.Error(line)
		}
	}
	if _, err := os.Stat(realIPPath); err == nil {
		t.Skip("a real server")
	}
}
