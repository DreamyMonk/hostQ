package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func customerTestApp(t *testing.T) (*App, Customer) {
	a := updateTestApp(t)
	a.cache.set("sites", []Site{{Domain: "mine.com", Enabled: true}, {Domain: "other.com", Enabled: true}}, time.Hour)
	a.cache.set("certs", []CertInfo{}, time.Hour)
	hash, _ := bcrypt.GenerateFromPassword([]byte("first-password"), bcrypt.MinCost)
	c := Customer{Username: "anna", PasswordHash: string(hash), Sites: []string{"mine.com"}}
	if err := a.updateCustomers(func(l []Customer) ([]Customer, error) { return append(l, c), nil }); err != nil {
		t.Fatal(err)
	}
	return a, c
}

// ask sends one request through requireAuth; admin tells whether the admin
// handler behind it ran.
func ask(a *App, cookie *http.Cookie, method, target string, form url.Values) (w *httptest.ResponseRecorder, admin bool) {
	h := a.requireAuth(func(w http.ResponseWriter, r *http.Request) { admin = true })
	r := httptest.NewRequest(method, target, strings.NewReader(form.Encode()))
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.AddCookie(cookie)
	w = httptest.NewRecorder()
	h(w, r)
	return w, admin
}

func TestCustomerNeverReachesAdminHandlers(t *testing.T) {
	a, c := customerTestApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := regexp.MustCompile(`mux\.HandleFunc\("([^"]+)", app\.requireAuth`).FindAllStringSubmatch(string(src), -1)
	if len(routes) < 25 {
		t.Fatalf("found only %d routes", len(routes))
	}
	// Every signed-in route must go through requireAuth.
	// /assets/ only serves the panel's own styles and code; the login page needs them.
	open := map[string]bool{"/login": true, "/logout": true, "/packages": true, "/healthz": true, "/assets/": true}
	for _, m := range regexp.MustCompile(`mux\.Handle(?:Func)?\("([^"]+)", (.*)`).FindAllStringSubmatch(string(src), -1) {
		if !strings.HasPrefix(m[2], "app.requireAuth(") && !open[m[1]] {
			t.Errorf("%s does not go through requireAuth", m[1])
		}
	}
	// /api/activity: see TestCustomerSeesOnlyOwnActivity.
	allowed := map[string]bool{"/": true, "/account": true, "/api/activity": true}
	for _, m := range routes {
		path := m[1]
		w, admin := ask(a, cookie, "GET", path, nil)
		if admin {
			t.Errorf("GET %s ran the admin handler", path)
		}
		if w.Code == 200 && !allowed[path] {
			t.Errorf("GET %s answered 200", path)
		}
		for _, action := range []string{"", "delete", "create", "disable", "restore", "swap", "policy", "backend-apache", "alias-add"} {
			if path == "/account" || path == "/backups" && action == "create" {
				continue
			}
			w, admin := ask(a, cookie, "POST", path, url.Values{"domain": {"mine.com"}, "action": {action}})
			if admin || w.Code != http.StatusForbidden {
				t.Errorf("POST %s %q: code %d, admin handler %v", path, action, w.Code, admin)
			}
		}
	}
}

func TestCustomerCannotTouchOtherSites(t *testing.T) {
	a, c := customerTestApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	for _, domain := range []string{"other.com", "", "MINE.com", "mine.com/../other.com", "nothere.com"} {
		q := "?domain=" + url.QueryEscape(domain)
		if w, _ := ask(a, cookie, "GET", "/site"+q, nil); w.Code != http.StatusSeeOther {
			t.Errorf("site %q: %d", domain, w.Code)
		}
		for _, p := range []string{"/api/metrics", "/api/site-logs"} {
			if w, _ := ask(a, cookie, "GET", p+q+"&kind=access&range=1h", nil); w.Code != http.StatusNotFound {
				t.Errorf("%s %q: %d", p, domain, w.Code)
			}
		}
		for p, action := range map[string]string{"/site-action": "cache-on", "/ssl": "issue", "/backups": "create"} {
			if w, _ := ask(a, cookie, "POST", p, url.Values{"domain": {domain}, "action": {action}}); w.Code != http.StatusForbidden {
				t.Errorf("POST %s %q: %d", p, domain, w.Code)
			}
		}
	}
	// The body decides, and the address cannot smuggle in another website.
	if w, _ := ask(a, cookie, "POST", "/site-action?domain=mine.com", url.Values{"domain": {"other.com"}, "action": {"cache-on"}}); w.Code != http.StatusForbidden {
		t.Errorf("mixed domains: %d", w.Code)
	}
}

func TestCustomerPagesShowNothingElse(t *testing.T) {
	a, c := customerTestApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	if w, _ := ask(a, cookie, "GET", "/site?domain=mine.com&tab=nginx", nil); w.Code != http.StatusSeeOther {
		t.Errorf("the web server page opens without website tools: %d", w.Code)
	}
	for _, p := range []string{"/account", "/site?domain=mine.com", "/site?domain=mine.com&tab=ssl", "/site?domain=mine.com&tab=backups", "/site?domain=mine.com&tab=cache",
		"/site?domain=mine.com&tab=analytics", "/site?domain=mine.com&tab=usage", "/site?domain=mine.com&tab=logs", "/site?domain=mine.com&tab=unknown"} {
		w, _ := ask(a, cookie, "GET", p, nil)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, "</html>") {
			t.Errorf("%s: %d %.200s", p, w.Code, body)
		}
		for _, secret := range []string{"other.com", panelVersion, "Administrator", "/var/", "/files", "/databases", "/services", "/firewall", "/monitoring", "/updates", "/audit", "/customers", "/wordpress"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s shows %q", p, secret)
			}
		}
	}
}

func TestCustomerSessions(t *testing.T) {
	a, c := customerTestApp(t)
	good := a.signedSession(c.Username, a.customerTag(c))
	signedOut := func(name string, cookie *http.Cookie) {
		t.Helper()
		if w, admin := ask(a, cookie, "GET", "/", nil); admin || w.Header().Get("Location") != "/login" {
			t.Errorf("%s: code %d, admin %v", name, w.Code, admin)
		}
	}
	if w, _ := ask(a, good, "GET", "/account", nil); w.Code != 200 {
		t.Fatalf("a good session: %d", w.Code)
	}
	signedOut("unknown customer", a.signedSession("ghost", a.customerTag(c)))
	signedOut("wrong tag", a.signedSession(c.Username, customerSessionTag+"x"))
	forged := *good
	forged.Value = strings.Replace(good.Value, ".", "A.", 1)
	signedOut("forged", &forged)
	if _, admin := ask(a, a.sessionCookie("admin"), "GET", "/", nil); !admin {
		t.Error("the admin session stopped working")
	}

	// Changing the password ends every session; the old one must be right.
	if w, _ := ask(a, good, "POST", "/account", url.Values{"current": {"wrong"}, "new": {"second-password"}}); !strings.Contains(w.Header().Get("Location"), "wrong") {
		t.Errorf("a wrong current password was accepted: %s", w.Header().Get("Location"))
	}
	if w, _ := ask(a, good, "POST", "/account", url.Values{"current": {"first-password"}, "new": {"second-password"}}); w.Header().Get("Location") != "/login" {
		t.Errorf("password change: %s", w.Header().Get("Location"))
	}
	signedOut("old password", good)
	now, _ := a.findCustomer("anna")
	good = a.signedSession("anna", a.customerTag(now))
	if err := a.updateCustomers(func([]Customer) ([]Customer, error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}
	signedOut("removed customer", good)
}

func TestCustomerLoginAndAdminPage(t *testing.T) {
	a, _ := customerTestApp(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("admin-password"), bcrypt.MinCost)
	if err := os.WriteFile(a.cfg.DataDir+"/admin.json", []byte(`{"username":"boss","passwordHash":"`+string(hash)+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	login := func(user, pass string) *http.Cookie {
		r := httptest.NewRequest("POST", "/login", strings.NewReader(url.Values{"username": {user}, "password": {pass}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.login(w, r)
		if cs := w.Result().Cookies(); len(cs) == 1 {
			return cs[0]
		}
		return nil
	}
	if login("anna", "admin-password") != nil || login("boss", "first-password") != nil {
		t.Error("a password opened the wrong account")
	}
	ck := login("Anna", "first-password")
	if ck == nil {
		t.Fatal("the customer cannot sign in")
	}
	if _, admin := ask(a, ck, "GET", "/", nil); admin {
		t.Error("a customer signed in as the admin")
	}
	if ck = login("boss", "admin-password"); ck == nil {
		t.Fatal("the admin cannot sign in")
	}
	if _, admin := ask(a, ck, "GET", "/", nil); !admin {
		t.Error("the admin was treated as a customer")
	}

	post := func(form url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/customers", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.customers(w, r)
		return w
	}
	for name, form := range map[string]url.Values{
		"admin name":   {"action": {"create"}, "username": {"boss"}, "site": {"mine.com"}},
		"taken name":   {"action": {"create"}, "username": {"anna"}, "site": {"mine.com"}},
		"bad name":     {"action": {"create"}, "username": {"a:9999999999:x"}, "site": {"mine.com"}},
		"no website":   {"action": {"create"}, "username": {"bob"}},
		"unknown site": {"action": {"create"}, "username": {"bob"}, "site": {"nothere.com"}},
	} {
		if w := post(form); w.Header().Get(resultHeader) != "failed" {
			t.Errorf("%s was accepted", name)
		}
	}
	w := post(url.Values{"action": {"create"}, "username": {"bob"}, "site": {"other.com"}})
	m := regexp.MustCompile(`Password</td><td class="mono">([^<]{20})<`).FindStringSubmatch(w.Body.String())
	if m == nil {
		t.Fatalf("no password shown: %d", w.Code)
	}
	if login("bob", m[1]) == nil {
		t.Error("the shown password does not work")
	}
	a.forgetCustomerSite("other.com")
	if bob, _ := a.findCustomer("bob"); bob.owns("other.com") {
		t.Error("a deleted website still belongs to the customer")
	}
	if log, _ := os.ReadFile(a.cfg.DataDir + "/audit.log"); strings.Contains(string(log), m[1]) {
		t.Error("the password is in the log")
	}

	// A damaged file must not be overwritten, and must not let anybody in.
	if err := os.WriteFile(a.customersPath(), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if post(url.Values{"action": {"create"}, "username": {"eve"}, "site": {"mine.com"}}).Header().Get(resultHeader) != "failed" {
		t.Error("a damaged customer file was replaced")
	}
}
