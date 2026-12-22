package main

import (
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func jobCall(t *testing.T, w *httptest.ResponseRecorder) jobReply {
	t.Helper()
	var d jobReply
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil {
		t.Fatalf("%d %s: %v", w.Code, w.Body, err)
	}
	return d
}

func postJob(a *App, body string, h http.HandlerFunc) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/x", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set(jobHeader, "1")
	r.AddCookie(a.sessionCookie("admin"))
	w := httptest.NewRecorder()
	a.requireAuth(h)(w, r)
	return w
}

func TestJobs(t *testing.T) {
	a := &App{cfg: Config{DataDir: t.TempDir(), JWTSecret: "test-secret"}, cache: newMemCache()}

	quick := jobCall(t, postJob(a, "domain=a.com", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/done?d="+r.FormValue("domain"), http.StatusSeeOther)
	}))
	if !quick.Done || quick.Failed || quick.Location != "/done?d=a.com" {
		t.Errorf("quick action: %+v", quick)
	}

	release := make(chan struct{})
	slow := jobCall(t, postJob(a, "", func(w http.ResponseWriter, r *http.Request) {
		<-release
		if r.Context().Err() != nil {
			t.Error("the job was cancelled together with its request")
		}
		w.Header().Set(resultHeader, "failed")
		http.Redirect(w, r, "/ssl", http.StatusSeeOther)
	}))
	if slow.Done || slow.ID == "" {
		t.Fatalf("slow action answered as finished: %+v", slow)
	}
	poll := func(id string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.apiJob(w, httptest.NewRequest("GET", "/api/job?id="+id, nil))
		return w
	}
	if d := jobCall(t, poll(slow.ID)); d.Done {
		t.Errorf("still running, but reported done: %+v", d)
	}
	close(release)
	for i := 0; i < 100 && !jobCall(t, poll(slow.ID)).Done; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if d := jobCall(t, poll(slow.ID)); !d.Done || !d.Failed || d.Location != "/ssl" {
		t.Errorf("finished job: %+v", d)
	}
	if w := poll("nope"); w.Code != 404 {
		t.Errorf("unknown job gave %d", w.Code)
	}

	crash := jobCall(t, postJob(a, "", func(http.ResponseWriter, *http.Request) { panic("boom") }))
	if !crash.Done || !crash.Failed || crash.Error == "" || strings.Contains(crash.Error, "boom") {
		t.Errorf("panic: %+v", crash)
	}
	page := jobCall(t, postJob(a, "", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<p>hi</p>")) }))
	if page.HTML != "<p>hi</p>" || page.Failed {
		t.Errorf("rendered page: %+v", page)
	}

	// Without a session nothing may run.
	r := httptest.NewRequest("POST", "/x", nil)
	r.Header.Set(jobHeader, "1")
	w := httptest.NewRecorder()
	a.requireAuth(func(http.ResponseWriter, *http.Request) { t.Error("ran without a session") })(w, r)
	if w.Header().Get("Location") != "/login" {
		t.Errorf("no session: %d", w.Code)
	}
}

func TestExplainCertbot(t *testing.T) {
	block := func(detail string) string {
		return "Saving debug log to /var/log/letsencrypt/letsencrypt.log\nCertbot failed to authenticate some domains (authenticator: nginx). The Certificate Authority reported these problems:\n  Domain: www.example.com\n  Type:   x\n  Detail: " + detail + "\n\nHint: check it\n\nSome challenges have failed.\nAsk for help or search for solutions at https://community.letsencrypt.org.\n"
	}
	cases := []struct{ out, want string }{
		{block("DNS problem: NXDOMAIN looking up A for www.example.com"), "www.example.com could not be found in DNS"},
		{block("DNS problem: SERVFAIL looking up CAA for example.com"), "DNS servers of www.example.com did not answer"},
		{block("203.0.113.9: Fetching http://www.example.com/.well-known/acme-challenge/x: Timeout during connect (likely firewall problem)"), "on port 80. The connection timed out. HINT"},
		{block("203.0.113.9: Fetching http://x: Connection refused"), "nothing answered on port 80"},
		{block("203.0.113.9: Invalid response from http://www.example.com/.well-known/acme-challenge/x: 404"), "leads to another server or a proxy. HINT"},
		{block("CAA record for example.com prevents issuance"), "CAA record"},
		{"An unexpected error occurred:\nError creating new order :: too many failed authorizations (5) for \"example.com\" in the last 1h0m0s, retry after 2026-12-22 11:30:00 UTC", "try again after 2026-12-22 11:30:00 UTC"},
		{"Another instance of Certbot is already running.", "still running"},
		{"Could not automatically find a matching server block for example.com. Set the `server_name` directive", "no website set up"},
		{"Error while running nginx -c /etc/nginx/nginx.conf -t.\n\nnginx: [emerg] unexpected end of file", "configuration has an error"},
		{"Unable to register an account with ACME server", "did not accept the email"},
		{"HTTPSConnectionPool(host='acme-v02.api.letsencrypt.org', port=443): Max retries exceeded", "could not reach Let's Encrypt"},
		{"Something quite new went wrong\nAsk for help or search", "Something quite new went wrong"},
		{"", "without giving a reason"},
	}
	for _, c := range cases {
		reason, steps := explainCertbot("example.com", c.out, "HINT")
		if !strings.Contains(reason, c.want) || len(steps) == 0 {
			t.Errorf("for %.90q\n got %q %v\nwant %q", c.out, reason, steps, c.want)
		}
	}
}

func TestDescribeDNS(t *testing.T) {
	own := []string{"203.0.113.9"}
	for _, c := range []struct {
		dns, own []string
		want     string
	}{
		{own, own, ""},
		{[]string{"198.51.100.4"}, own, "DNS sends a.com to 198.51.100.4, but this server is 203.0.113.9."},
		{[]string{"203.0.113.9", "2001:db8::1"}, own, "DNS sends a.com to 2001:db8::1, but this server is 203.0.113.9."},
		{[]string{"104.21.5.6"}, own, "a.com goes through Cloudflare's proxy."},
		{[]string{"198.51.100.4"}, nil, ""}, // behind NAT: we cannot tell
	} {
		if got := describeDNS("a.com", c.dns, c.own); got != c.want {
			t.Errorf("%v: got %q, want %q", c.dns, got, c.want)
		}
	}
}

func TestResetAdminPassword(t *testing.T) {
	a := &App{cfg: Config{DataDir: t.TempDir()}}
	if err := a.resetAdminPassword(); err == nil {
		t.Error("reset without an account must fail")
	}
	t.Setenv("HOSTQ_ADMIN_PASS", "first-password")
	if err := a.initAdmin(); err != nil {
		t.Fatal(err)
	}
	before, _ := a.readAccount()
	if err := a.resetAdminPassword(); err != nil {
		t.Fatal(err)
	}
	after, err := a.readAccount()
	if err != nil || after.Username != before.Username || after.PasswordHash == before.PasswordHash {
		t.Errorf("before %+v after %+v err %v", before, after, err)
	}
}

// Parsing alone does not catch markup that html/template refuses to escape;
// such a mistake breaks every page, so render the real ones.
func TestPagesRender(t *testing.T) {
	tpl := template.Must(template.New("hostq").Funcs(templateFuncs()).Parse(layoutTemplate + monitorTemplates + feedbackTemplates + updateTemplates))
	a := &App{cfg: Config{NginxSitesDir: t.TempDir(), DataDir: t.TempDir(), WebRoot: t.TempDir()}, cache: newMemCache(), tpl: tpl}
	failed := &SSLResult{Domain: "a.com", Title: "The certificate was not issued", Reason: "<b>why</b>", Steps: []string{"do this"}, Log: "raw", When: time.Now()}
	site := map[string]any{"Site": Site{Domain: "a.com"}, "Tab": "ssl", "SSLResult": failed, "NeedEmail": true, "Certificates": []CertInfo{{Domain: "a.com", Status: "valid"}}}
	for _, c := range []struct {
		view string
		data map[string]any
		want []string
	}{
		{"login", map[string]any{"Host": "panel.a.com", "Error": "Wrong", "Username": "bob"}, []string{"panel.a.com", `value="bob"`, `role="alert"`, "reset-password"}},
		{"ssl", map[string]any{"SSLResult": failed, "Prefill": "a.com", "Certificates": []CertInfo{}}, []string{"was not issued for a.com", "&lt;b&gt;why", "do this", "Technical details", "X-HostQ-Job"}},
		{"site", site, []string{`name="from" value="a.com"`, "do this", `tab=php"`, `class="active">`, "Renew"}},
	} {
		w := httptest.NewRecorder()
		a.render(w, c.view, c.data)
		if w.Code != 200 {
			t.Errorf("%s: %d %.300s", c.view, w.Code, w.Body)
		}
		for _, want := range c.want {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("%s: page lacks %q", c.view, want)
			}
		}
	}
}
