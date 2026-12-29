package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/web"
)

func TestWebsiteCannotMakeUpVisitors(t *testing.T) {
	old := web.Logins
	web.Logins = &web.LoginLimiter{Seen: map[string]web.LoginCount{}}
	defer func() { web.Logins = old }()
	a, _ := customerTestApp(t)
	if err := a.saveAccount(&Account{Username: "admin", PasswordHash: "x"}); err != nil {
		t.Fatal(err)
	}
	h := a.checkProxy(http.HandlerFunc(a.login))
	try := func(i int, proof string) int {
		r := httptest.NewRequest("POST", "http://panel.test/login", strings.NewReader(url.Values{"username": {"nobody"}, "password": {"p"}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.RemoteAddr = "127.0.0.1:5000"
		r.Header.Set("X-Real-IP", "198.51.100."+strconv.Itoa(i))
		r.Header.Set(proxyHeader, proof)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for i := 1; i <= web.LoginTries+2; i++ {
		if code := try(i, a.proxyProof()); code != 200 {
			t.Errorf("visitor %d behind Nginx: %d", i, code)
		}
	}
	for i := 1; i <= web.LoginTries+2; i++ {
		want := 200
		if i > web.LoginTries {
			want = 429
		}
		if code := try(100+i, "guess"); code != want {
			t.Errorf("made-up visitor %d: %d, want %d", i, code, want)
		}
	}
	if code := try(50, a.proxyProof()); code != 200 {
		t.Errorf("a website locked out a real visitor: %d", code)
	}
}

func TestProofOfNginxStaysInside(t *testing.T) {
	a := updateTestApp(t)
	var got http.Header
	var seen []string
	f := newFront(toHandler{a.fromFront(a.checkProxy(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.Header }))), &seen})
	for _, target := range []string{"http://panel.test/login", "http://panel.test/sites"} {
		for proof, unproven := range map[string]string{a.proxyProof(): "", "": "1", "wrong": "1"} {
			r := httptest.NewRequest("GET", target, nil)
			r.RemoteAddr = "127.0.0.1:5000"
			r.Header.Set("X-Real-IP", "198.51.100.1")
			r.Header.Set(proxyHeader, proof)
			r.AddCookie(a.sessionCookie("admin"))
			got = nil
			f.ServeHTTP(httptest.NewRecorder(), r)
			if got == nil || got.Get(proxyHeader) != "" || got.Get(unprovenHeader) != unproven {
				t.Errorf("%s with %q: %v", target, proof, got)
			}
		}
	}
	for _, ssl := range []bool{true, false} {
		if c := a.panelProxyVhost("panel.example.com", ssl, false); !strings.Contains(c, "proxy_set_header "+proxyHeader+" "+a.proxyProof()+";") {
			t.Error("Nginx does not prove itself:\n" + c)
		}
	}
}

func TestPanelKeepsOffWebsiteNames(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "shop.com"})
	if err := a.addAlias("shop.com", "extra.net"); err != nil {
		t.Fatal(err)
	}
	if err := a.savePanelHostState(PanelHostState{Hostname: "panel.net", SSL: true}); err != nil {
		t.Fatal(err)
	}
	reached := false
	h := a.ownNameOnly(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	open := func(host, path string, c *http.Cookie) *httptest.ResponseRecorder {
		reached = false
		r := httptest.NewRequest("GET", "https://panel.test"+path, nil)
		r.Host = host
		if c != nil {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for _, host := range []string{"shop.com:8090", "WWW.shop.com:8090", "shop.com.:8090", "extra.net:8090", "shop.com"} {
		if w := open(host, "/login", nil); reached || w.Code != 403 || !strings.Contains(w.Body.String(), `href="https://panel.net/"`) {
			t.Errorf("%s: %d %s", host, w.Code, w.Body)
		}
	}
	for _, host := range []string{"panel.net", "203.0.113.5:8090", "[2001:db8::1]:8090", "localhost:8090", "server.shop.com:8090", "srv1.example.org:8090"} {
		if open(host, "/login", nil); !reached {
			t.Errorf("%s is refused", host)
		}
	}
	for _, p := range []string{"/healthz", "/api/update"} {
		if open("shop.com:8090", p, nil); !reached {
			t.Errorf("%s is refused", p)
		}
	}
	// A session that was used there is over.
	c := a.sessionCookie("admin")
	w := open("shop.com:8090", "/", c)
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(c)
	if set := w.Header().Get("Set-Cookie"); a.verifySession(r) || !strings.HasPrefix(set, "hostq_session=;") {
		t.Errorf("the session goes on: %q", set)
	}
}

func TestWebsitesNeverGetThePanelsSession(t *testing.T) {
	a := siteTestApp(t)
	a.cfg.Addr = "0.0.0.0:9123"
	addTestSite(t, a, SiteMeta{Domain: "shop.com"})
	const rule = "if ($http_cookie ~ \"hostq_session=[^;][^;]\") { return 302 https://$host:9123/; }"
	for _, ssl := range []bool{true, false} {
		conf := a.renderSite(SiteMeta{Domain: "shop.com", Root: "/var/www/shop.com", PHPVersion: "8.3"}, ssl, ssl)
		if ssl { // the block for HTTP only sends visitors on
			conf = conf[strings.Index(conf, "listen 443"):]
		}
		if at := strings.Index(conf, rule); at < 0 || at > strings.Index(conf, "location") {
			t.Error("a website gets the session of the panel:\n" + conf)
		}
	}
}
