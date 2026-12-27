package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

func keepCrashes(t *testing.T) {
	was := crashes.file
	crashes.file = filepath.Join(t.TempDir(), "crashes.json")
	t.Cleanup(func() { crashes.file = was })
}

func TestCrashIsShownAndKept(t *testing.T) {
	keepCrashes(t)
	a := updateTestApp(t)
	h := catchCrashes(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/left" {
			panic(http.ErrAbortHandler)
		}
		var list []string
		_ = list[len(r.URL.Path)] // crashes
	}))
	for i := 0; i < 2; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/site?domain=secret.com&token=abc", nil))
		if b := w.Body.String(); w.Code != 500 || !strings.Contains(b, "This page crashed") || !strings.Contains(b, `href="/support"`) || strings.Contains(b, "index out of range") {
			t.Fatalf("%d %s", w.Code, b)
		}
	}
	list := crashList()
	if len(list) != 1 || list[0].Count != 2 || list[0].Where != "GET /site" || !strings.Contains(list[0].What, "out of range") || len(list[0].Stack) == 0 || !strings.HasPrefix(list[0].Stack[0], "crashes_test.go:") {
		t.Fatalf("%+v", list)
	}
	func() {
		defer func() {
			if recover() != http.ErrAbortHandler {
				t.Error("a visitor who left counts as a crash")
			}
		}()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/left", nil))
	}()
	noteCrash("work on secret.com", "cannot read password=hunter2 of 203.0.113.9")
	w := httptest.NewRecorder()
	a.support(w, httptest.NewRequest("GET", "/support", nil))
	report := w.Body.String()
	report = report[strings.Index(report, `id="diag"`):]
	report = report[:strings.Index(report, "</textarea>")]
	for _, want := range []string{"Crashes", "2 times, in GET /site", "out of range", "at crashes_test.go:"} {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}
	for _, bad := range []string{"secret.com", "hunter2", "203.0.113.9"} {
		if strings.Contains(report, bad) {
			t.Errorf("the report shows %q", bad)
		}
	}
	for i := 0; i < maxCrashes+5; i++ {
		noteCrash("x", "problem "+itoa(i+1))
	}
	if n := len(crashList()); n != maxCrashes {
		t.Errorf("%d crashes are kept", n)
	}
	a.support(httptest.NewRecorder(), httptest.NewRequest("POST", "/support", nil))
	if len(crashList()) != 0 {
		t.Error("the list was not emptied")
	}
}

func TestCrashInTheBackground(t *testing.T) {
	keepCrashes(t)
	r := httptest.NewRequest("POST", "/backups", strings.NewReader("action=create"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	runAsJob(w, r, func(http.ResponseWriter, *http.Request) { panic("broken") })
	if list := crashList(); len(list) != 1 || list[0].Where != "POST /backups create" || !strings.Contains(w.Body.String(), "Send a report") {
		t.Errorf("%+v %s", list, w.Body.String())
	}
}

// Every button that a customer sees must lead somewhere: this found buttons
// whose form the customer's account was not allowed to send.
func TestEveryCustomerButtonWorks(t *testing.T) {
	keepCrashes(t)
	a, c := toolsApp(t)
	if err := a.editCustomer(c.Username, func(c *Customer) error { c.MaxSites, c.Apache = 1, true; return nil }); err != nil {
		t.Fatal(err)
	}
	c, _ = a.findCustomer(c.Username)
	put(t, filepath.Join(a.cfg.WebRoot, "mine.com", "htdocs", "bad.php"), "<?php eval(base64_decode($_POST['x'])); system($_GET['c']);")
	_ = a.saveAliases("mine.com", []string{"extra.org"})
	_ = a.saveWebRules("mine.com", WebRules{Redirects: []WebRedirect{{"/a", "/b"}}})
	addTestSite(t, a, SiteMeta{Domain: "mine.com", PHPVersion: "8.4", User: siteuser.Name("mine.com"), Root: filepath.Join(a.cfg.WebRoot, "mine.com", "htdocs")})
	cookie := a.signedSession(c.Username, a.customerTag(c))
	get := func(target string) string {
		listTestSites(a)
		w, _ := ask(a, cookie, "GET", target, nil)
		if w.Code != http.StatusOK {
			t.Errorf("%s answers %d", target, w.Code)
		}
		return w.Body.String()
	}
	customerDo(a, c, "/security", url.Values{"domain": {"mine.com"}, "action": {"scan"}})
	forms := map[string]url.Values{}
	formRe, attr := regexp.MustCompile(`(?s)<form([^>]*)>(.*?)</form>`), func(s, name string) string {
		if m := regexp.MustCompile(`\b` + name + `="([^"]*)"`).FindStringSubmatch(s); m != nil {
			return m[1]
		}
		return ""
	}
	fieldRe, buttonRe := regexp.MustCompile(`<input[^>]*>`), regexp.MustCompile(`<button[^>]*name="action"[^>]*>`)
	pages := []string{"/sites/add", "/account", "/files?path=/mine.com/htdocs", "/file-edit?path=/mine.com/htdocs/index.php"}
	for _, tab := range []string{"overview", "database", "wordpress", "php", "cron", "ssl", "backups", "cache", "analytics", "usage", "logs", "domains", "doctor", "security", "nginx"} {
		pages = append(pages, "/site?domain=mine.com&tab="+tab)
	}
	for _, page := range pages {
		body := get(page)
		for _, m := range formRe.FindAllStringSubmatch(body, -1) {
			if !strings.Contains(m[1], `method="post"`) {
				continue
			}
			path := attr(m[1], "action")
			if path == "" {
				path = strings.SplitN(page, "?", 2)[0]
			}
			fields := url.Values{}
			for _, in := range fieldRe.FindAllString(m[2], -1) {
				if n := attr(in, "name"); n != "" && attr(in, "type") == "hidden" {
					fields.Set(n, attr(in, "value"))
				}
			}
			buttons := buttonRe.FindAllString(m[2], -1)
			if len(buttons) == 0 {
				forms[path+" "+fields.Get("action")] = fields
			}
			for _, b := range buttons {
				f := url.Values{}
				for k, v := range fields {
					f[k] = v
				}
				f.Set("action", attr(b, "value"))
				forms[path+" "+attr(b, "value")] = f
			}
		}
	}
	if len(forms) < 30 {
		t.Errorf("only %d buttons were found", len(forms))
	}
	for name, fields := range forms {
		if strings.HasPrefix(name, "/account") || strings.HasPrefix(name, "/logout") {
			continue // ends the session
		}
		put(t, a.enabledLinkPath("mine.com"), "on")
		code, msg := customerDo(a, c, strings.SplitN(name, " ", 2)[0], fields)
		if code == http.StatusForbidden || code == http.StatusNotFound || code >= 500 || strings.Contains(strings.ToLower(msg), "unknown action") {
			t.Errorf("the button %q answers %d %s", name, code, msg)
		}
	}
	if list := crashList(); len(list) > 0 {
		t.Errorf("crashes: %+v", list)
	}
}
