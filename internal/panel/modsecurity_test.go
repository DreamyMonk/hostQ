package panel

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
)

// wafTest lets ModSecurity look installed.
func wafTest(t *testing.T) *App {
	t.Helper()
	a, conf, logs := siteTestApp(t), wafConfPath, wafLogDir
	t.Cleanup(func() { wafConfPath, wafLogDir = conf, logs })
	wafConfPath, wafLogDir = filepath.Join(t.TempDir(), "waf.conf"), t.TempDir()
	put(t, wafConfPath, wafConf)
	return a
}

// A line as ModSecurity writes it, with something a visitor typed.
func wafLine(uri, engine string, ids ...string) string {
	found := []string{}
	for _, id := range ids {
		found = append(found, `{"message":"x","details":{"match":"m","ruleId":"`+id+`","data":"Matched Data: found within ARGS:pwd: my-password"}}`)
	}
	return `{"transaction":{"client_ip":"203.0.113.9","request":{"method":"POST","http_version":1.1,"uri":"` + uri + `"},"response":{"body":"0","http_code":403},"producer":{"secrules_engine":"` + engine + `"},"messages":[` + strings.Join(found, ",") + "]}}\n"
}

func TestModSecurityLines(t *testing.T) {
	a := wafTest(t)
	allow := []WAFAllow{{Page: "/wp-json/wp/v2/posts/*", Rules: []int{941100, 941130}}, {Page: "/x\" \"id:1", Rules: []int{941100}}, {Page: "/a", Rules: []int{949110}}}
	got := wafLines(WebRules{WAF: "watch", WAFAllow: allow}, "one.com")
	for _, want := range []string{"modsecurity on;", "'SecRuleEngine DetectionOnly\n", "/one.com.log\n",
		`"@rx ^/wp-json/wp/v2/posts/[0-9]+$" "id:9910000,phase:1,pass,nolog,t:none,ctl:ruleRemoveById=941100,ctl:ruleRemoveById=941130"`} {
		if !strings.Contains(got, want) {
			t.Errorf("without %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "id:1") && strings.Contains(got, "/x") || strings.Contains(got, "949110") {
		t.Error("an unsafe exception was written:\n" + got)
	}
	if !strings.Contains(wafLines(WebRules{WAF: "block"}, "one.com"), "SecRuleEngine On\n") || wafLines(WebRules{}, "one.com") != "" || wafLines(WebRules{WAF: "odd"}, "one.com") != "" {
		t.Error("the choice is not respected")
	}
	_ = os.Remove(wafConfPath)
	if wafLines(WebRules{WAF: "block"}, "one.com") != "" {
		t.Error("Nginx would not start without ModSecurity")
	}
	if v := a.wafView("one.com", WebRules{WAF: "block"}); v.Ready || v.Mode != "" {
		t.Errorf("the page says that it blocks: %+v", v)
	}
}

// On Rocky and Alma, Apache does it, and only for websites that run on Apache.
func TestModSecurityInApache(t *testing.T) {
	a, system, root := wafTest(t), distro.Here, tuneRoot
	t.Cleanup(func() { distro.Here, tuneRoot = system, root })
	distro.Here, tuneRoot = distro.RHEL, t.TempDir()
	addTestSite(t, a, SiteMeta{Domain: "one.com", User: "hqs-one"})
	rules := WebRules{WAF: "block", WAFAllow: []WAFAllow{{Page: "/wp-admin/post.php", Rules: []int{941100}}}}
	if wafReady() || wafApache(rules, "one.com") != "" {
		t.Error("Apache would not start without the module")
	}
	put(t, onServer(distro.Here.ApacheModules+"/mod_security2.so"), "")
	put(t, onServer(wafApacheOwasp+"/REQUEST-901-INITIALIZATION.conf"), "")
	got := wafApache(rules, "one.com")
	for _, want := range []string{"<IfFile ", "<IfModule security2_module>", "SecRuleEngine On\n", "/one.com.log\n", "LogLevel security2:emerg\n", `"@rx ^/wp-admin/post[.]php$"`, "ctl:ruleRemoveById=941100"} {
		if !strings.Contains(got, want) {
			t.Errorf("without %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "JSON") || strings.Index(got, "ruleRemoveById") > strings.Index(got, wafApacheOwasp+"/*") {
		t.Error("the version for Apache knows no JSON, and exceptions come before the rules")
	}
	if wafLines(rules, "one.com") != "" || wafApache(WebRules{}, "one.com") != "" {
		t.Error("Nginx does not know ModSecurity here, or it is off")
	}
	if err := a.saveWebRules("one.com", rules); err != nil {
		t.Fatal(err)
	}
	if v := a.wafView("one.com", rules); v.Ready || !v.Apache || v.Mode != "" || a.wafOn("one.com") || len(a.sitesOn(wafID)) != 0 {
		t.Errorf("a website on Nginx counts: %+v", v)
	}
	if err := a.setSiteBackend("one.com", "apache"); err != nil {
		t.Fatal(err)
	}
	if v := a.wafView("one.com", rules); !v.Ready || v.Apache || v.Mode != "block" || len(a.sitesOn(wafID)) != 1 {
		t.Errorf("a website on Apache does not count: %+v", v)
	}
}

// What the version for Apache writes, from a real server.
func TestModSecurityLogOfApache(t *testing.T) {
	entry := func(mode, page string, ids ...string) string {
		s := "--5ea4a63c-A--\n[01/Jan/2027:08:41:09 +0000] azdm 203.0.113.9 50596 127.0.0.1 8080\n--5ea4a63c-H--\n"
		for _, id := range ids {
			s += `Message: Warning. Pattern match "x" at ARGS:a [id \"942100\"]. [file "/r.conf"] [line "54"] [id "` + id + `"] [msg "m"] [data "Matched Data: my-password"]` + "\n"
		}
		return s + `Message: Warning. Operator GE matched 5 at TX:blocking_inbound_anomaly_score. [file "/a.conf"] [line "9"] [id "9900003"] [msg "page"] [data "` + page + `"]` + "\nEngine-Mode: \"" + mode + "\"\n\n--5ea4a63c-Z--\n\n"
	}
	got := readWAFLog(strings.NewReader(entry("ENABLED", "/order/12/34", "930100", "930110", "930100", "949110", "980170") +
		entry("DETECTION_ONLY", "/a", "922110", "949110") + entry("ENABLED", "/little", "920350") + "--5ea4a63c-A--\nhalf"))
	if len(got) != 2 || got[0].Page != "/order/*/*" || got[0].IDs() != "930100 930110" || !got[0].Blocked || got[1].Blocked || got[1].Means() == "" {
		t.Errorf("%+v", got)
	}
}

func TestModSecurityButtons(t *testing.T) {
	wafTest(t)
	r := WebRules{}
	press := func(action string, form url.Values) error {
		req := httptest.NewRequest("POST", "/site-tool", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		_, err := changeWebRules(&r, req, action)
		return err
	}
	if press("web-waf", url.Values{"mode": {"watch"}}) != nil || r.WAF != "watch" || press("web-waf", url.Values{"mode": {"x"}}) == nil {
		t.Fatal("mode", r.WAF)
	}
	for page, ids := range map[string]string{"/a'b": "941100", "/a": "949110", "/b": "", "a": "941100", "/c\n": "941100", "/d": "941100 x"} {
		if press("web-waf-allow", url.Values{"page": {page}, "rules": {ids}}) == nil {
			t.Errorf("accepted %q %q", page, ids)
		}
	}
	_ = press("web-waf-allow", url.Values{"page": {"/a"}, "rules": {"941100"}})
	_ = press("web-waf-allow", url.Values{"page": {"/a"}, "rules": {"932115 941100"}})
	if len(r.WAFAllow) != 1 || joinInts(r.WAFAllow[0].Rules) != "932115 941100" {
		t.Error("not joined", r.WAFAllow)
	}
	if press("web-waf-forget", url.Values{"page": {"/a"}}) != nil || len(r.WAFAllow) != 0 {
		t.Error("not forgotten", r.WAFAllow)
	}
}

func TestModSecurityForgetsWhatVisitorsTyped(t *testing.T) {
	a := wafTest(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	put(t, wafLog("one.com"), wafLine("/order/12/34?token=secret", "DetectionOnly", "932115", "949110")+
		wafLine("/order/7/8", "Enabled", "941100", "949110")+wafLine("/little", "Enabled", "941100")+"not JSON\n")
	put(t, wafLog("gone.com"), wafLine("/", "Enabled", "941100", "949110"))
	a.wafLook(time.Now())
	hits := a.loadWAFHits("one.com")
	if len(hits) != 1 || hits[0].Page != "/order/*/*" || hits[0].Count != 2 || !hits[0].Blocked || hits[0].IDs() != "932115 941100" || !hits[0].CanAllow() {
		t.Errorf("%+v", hits)
	}
	data, _ := os.ReadFile(a.wafHitsPath("one.com"))
	left, _ := os.ReadFile(wafLog("one.com"))
	if strings.Contains(string(data), "password") || strings.Contains(string(data), "secret") || len(left) != 0 {
		t.Errorf("kept what a visitor typed: %s %s", data, left)
	}
	if len(a.loadWAFHits("gone.com")) != 0 {
		t.Error("a website that is gone has a list")
	}
	a.forgetWAFHit("one.com", "/order/*/*")
	if len(a.loadWAFHits("one.com")) != 0 {
		t.Error("still on the list")
	}
}
