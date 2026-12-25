package main

import (
	"crypto/tls"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestLoginLimit(t *testing.T) {
	l := &loginLimiter{seen: map[string]loginCount{}}
	now := time.Now()
	for i := 0; i < loginTries; i++ {
		if l.try("203.0.113.1", now) != 0 {
			t.Fatalf("try %d refused", i+1)
		}
	}
	if l.try("203.0.113.1", now) == 0 {
		t.Error("no limit")
	}
	if l.try("203.0.113.2", now) != 0 {
		t.Error("another address is locked out too")
	}
	if l.try("203.0.113.1", now.Add(loginWindow)) != 0 {
		t.Error("the limit never ends")
	}
	if loginKey("2001:db8::1") != loginKey("2001:db8::ffff") || loginKey("2001:db8::1") == loginKey("2001:db8:0:1::1") {
		t.Error("IPv6 addresses are not grouped by /64")
	}
}

func TestManyAddressesSlowDownTogether(t *testing.T) {
	l := &loginLimiter{seen: map[string]loginCount{}}
	now := time.Now()
	for i := 0; i <= loginMany; i++ {
		if done, ok := l.turn(time.Second); !ok {
			t.Fatalf("try %d had to wait", i)
		} else {
			done()
		}
		if l.try("198.51."+strconv.Itoa(i/250)+"."+strconv.Itoa(i%250), now) != 0 {
			t.Fatal("a new address is refused")
		}
	}
	for i := 0; i < 2; i++ {
		done, ok := l.turn(time.Second)
		if !ok {
			t.Fatal("nobody can sign in any more")
		}
		done()
	}
	if _, ok := l.turn(100 * time.Millisecond); ok {
		t.Error("tries from many addresses are not slowed down")
	}
	done, ok := l.turn(3 * time.Second)
	if !ok {
		t.Fatal("waiting does not help")
	}
	done()
	time.Sleep(1100 * time.Millisecond) // leave no slot taken for other tests
}

func TestForwardedAddressIsOnlyBelievedFromNginx(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Real-IP", "198.51.100.1")
	r.Header.Set("X-Forwarded-Proto", "https")
	r.RemoteAddr = "203.0.113.5:1234"
	if clientIP(r) != "203.0.113.5" || isHTTPS(r) {
		t.Errorf("a visitor chose their own address: %s", clientIP(r))
	}
	r.RemoteAddr = "127.0.0.1:1234"
	if clientIP(r) != "198.51.100.1" || !isHTTPS(r) {
		t.Errorf("address behind Nginx = %s", clientIP(r))
	}
}

func TestVisitorBehindCloudflare(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:1"
	r.Header.Set("CF-Connecting-IP", "198.51.100.9")
	r.Header.Set("X-Real-IP", "172.68.1.1")
	if got := clientIP(r); got != "198.51.100.9" {
		t.Errorf("behind Cloudflare: %s", got)
	}
	r.Header.Set("X-Real-IP", "203.0.113.7")
	if got := clientIP(r); got != "203.0.113.7" {
		t.Errorf("a visitor pretended to be Cloudflare: %s", got)
	}
}

func TestNewPasswordEndsOldSessions(t *testing.T) {
	a := updateTestApp(t)
	account := filepath.Join(a.cfg.DataDir, "admin.json")
	put(t, account, `{"username":"admin","passwordHash":"old"}`)
	if acc, err := a.readAccount(); err != nil || acc.PasswordHash != "old" {
		t.Fatalf("account: %+v %v", acc, err)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(a.sessionCookie("admin"))
	if !a.verifySession(r) || !a.adminSession(r) {
		t.Fatal("a fresh session is refused")
	}
	put(t, account, `{"username":"admin","passwordHash":"new"}`)
	if a.adminSession(r) {
		t.Error("the old session survived a password change")
	}
}

func TestOldSessionEndsWithThePassword(t *testing.T) {
	a := updateTestApp(t)
	payload := "admin:" + strconv.FormatInt(panelStarted.Add(20*time.Hour).Unix(), 10)
	payload += ":x"
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: "hostq_session", Value: base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + a.sign(payload)})
	account := filepath.Join(a.cfg.DataDir, "admin.json")
	for changed, want := range map[time.Duration]bool{-30 * time.Hour: true, -time.Hour: false} {
		put(t, account, `{"username":"admin","passwordHash":"h","updatedAt":"`+panelStarted.Add(changed).Format(time.RFC3339)+`"}`)
		if a.adminSession(r) != want {
			t.Errorf("password changed %v ago: session accepted = %v", changed, !want)
		}
	}
}

func TestPasswordFormReturnsTheNewSession(t *testing.T) {
	r := httptest.NewRequest("POST", "/account", strings.NewReader("current=a"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	runAsJob(w, r, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(jobGrace + 200*time.Millisecond)
		http.SetCookie(w, &http.Cookie{Name: "hostq_session", Value: "new"})
		http.Redirect(w, r, "/account", http.StatusSeeOther)
	})
	if !strings.Contains(w.Header().Get("Set-Cookie"), "new") || !strings.Contains(w.Body.String(), `"done":true`) {
		t.Errorf("cookie %q, reply %s", w.Header().Get("Set-Cookie"), w.Body)
	}
}

func TestOnlyThePanelsOwnFormsWork(t *testing.T) {
	h := ownFormsOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	for _, c := range []struct {
		name, method, origin, fetch string
		ok                          bool
	}{
		{"own page", "POST", "https://panel.example.com", "same-origin", true},
		{"own page, older browser", "POST", "https://panel.example.com", "", true},
		{"website on the same domain", "POST", "https://www.example.com", "same-site", false},
		{"the same, older browser", "POST", "https://www.example.com", "", false},
		{"another port of this server", "POST", "https://panel.example.com:8443", "", false},
		{"another website", "POST", "https://evil.test", "cross-site", false},
		{"hidden origin", "POST", "null", "", false},
		{"a script on the server", "POST", "", "", true},
		{"a link", "GET", "", "cross-site", true},
	} {
		r := httptest.NewRequest(c.method, "https://panel.example.com/cron", nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.fetch != "" {
			r.Header.Set("Sec-Fetch-Site", c.fetch)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if ok := w.Code == http.StatusTeapot; ok != c.ok {
			t.Errorf("%s: %d", c.name, w.Code)
		}
	}
	if src := readFile(t, "main.go"); !strings.Contains(src, "ownFormsOnly(catchCrashes(mux))") {
		t.Error("the check is not in front of every page")
	}
}

func TestSessionCookie(t *testing.T) {
	a, _ := customerTestApp(t)
	hash, _ := bcrypt.GenerateFromPassword([]byte("admin-password"), bcrypt.MinCost)
	put(t, filepath.Join(a.cfg.DataDir, "admin.json"), `{"username":"admin","passwordHash":"`+string(hash)+`"}`)
	signIn := func(user, pass string, secure bool) (*httptest.ResponseRecorder, *http.Cookie) {
		r := httptest.NewRequest("POST", "/login", strings.NewReader(url.Values{"username": {user}, "password": {pass}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.RemoteAddr = "198.51.100." + strconv.Itoa(len(user)) + ":1"
		if secure {
			r.TLS = &tls.ConnectionState{}
		}
		w := httptest.NewRecorder()
		a.login(w, r)
		for _, c := range w.Result().Cookies() {
			return w, c
		}
		return w, nil
	}
	for user, pass := range map[string]string{"admin": "admin-password", "anna": "first-password"} {
		_, c := signIn(user, pass, true)
		if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
			t.Errorf("%s: %+v", user, c)
		}
		if _, c := signIn(user, "wrong", true); c != nil {
			t.Errorf("%s got in with a wrong password", user)
		}
	}
	// Each name works with its own password only.
	if _, c := signIn("admin", "first-password", true); c != nil {
		t.Error("the customer's password opens the admin account")
	}
	if _, c := signIn("anna", "admin-password", true); c != nil {
		t.Error("the admin's password opens the customer account")
	}
	if _, c := signIn("nobody", "admin-password", true); c != nil {
		t.Error("an unknown name with the admin's password gets in")
	}
}

func TestForgedSessionsAreRefused(t *testing.T) {
	a := updateTestApp(t)
	good := a.sessionCookie("admin").Value
	parts := strings.Split(good, ".")
	old := "admin:1000000000:" + a.adminTag()
	for name, value := range map[string]string{
		"empty": "", "no signature": parts[0], "other signature": parts[0] + "." + strings.Repeat("0", 64),
		"changed": base64.RawURLEncoding.EncodeToString([]byte("admin:9999999999:"+a.adminTag())) + "." + parts[1],
		"expired": base64.RawURLEncoding.EncodeToString([]byte(old)) + "." + a.sign(old),
	} {
		if _, admin := ask(a, &http.Cookie{Name: "hostq_session", Value: value}, "GET", "/sites", nil); admin {
			t.Errorf("%s session got in", name)
		}
	}
	if _, admin := ask(a, &http.Cookie{Name: "hostq_session", Value: good}, "GET", "/sites", nil); !admin {
		t.Error("the real session is refused")
	}
}

func TestLoginRefusesHugeForms(t *testing.T) {
	a := updateTestApp(t)
	put(t, filepath.Join(a.cfg.DataDir, "admin.json"), `{"username":"admin","passwordHash":"x"}`)
	body := &counter{left: 64 << 20}
	r := httptest.NewRequest("POST", "/login", body)
	r.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	a.login(httptest.NewRecorder(), r)
	if read := 64<<20 - body.left; read > 1<<20 {
		t.Errorf("%d bytes were read before anybody signed in", read)
	}
}

// counter is a body that is only as long as somebody reads it.
type counter struct{ left int }

func (c *counter) Read(b []byte) (int, error) {
	if c.left <= 0 {
		return 0, io.EOF
	}
	n := len(b)
	if n > c.left {
		n = c.left
	}
	for i := range b[:n] {
		b[i] = 'a'
	}
	copy(b, "--x\r\n")
	c.left -= n
	return n, nil
}

func TestAllowlistCoversEveryAdminPage(t *testing.T) {
	a, c := customerTestApp(t)
	if err := a.saveAdminAllowlist(AdminAllowlist{Enabled: true, Entries: []AdminAllowlistEntry{{CIDR: "203.0.113.5"}}}); err != nil {
		t.Fatal(err)
	}
	from := func(ip string, cookie *http.Cookie, path string) (int, bool) {
		reached := false
		r := httptest.NewRequest("GET", path, nil)
		r.RemoteAddr = ip + ":1"
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		a.requireAuth(func(http.ResponseWriter, *http.Request) { reached = true })(w, r)
		return w.Code, reached
	}
	for _, path := range []string{"/", "/files", "/site", "/databases", "/wordpress", "/php", "/ssl", "/cron", "/api/dirs", "/pma-login"} {
		if code, reached := from("198.51.100.9", a.sessionCookie("admin"), path); reached || code != http.StatusForbidden {
			t.Errorf("%s from another address: %d", path, code)
		}
		if _, reached := from("203.0.113.5", a.sessionCookie("admin"), path); !reached {
			t.Errorf("%s is closed for the listed address", path)
		}
	}
	if code, _ := from("198.51.100.9", a.signedSession(c.Username, a.customerTag(c)), "/account"); code != http.StatusOK {
		t.Errorf("the list for administrators stops a customer: %d", code)
	}
}

func TestPhpMyAdminDoesNotGetTheSession(t *testing.T) {
	a := siteTestApp(t)
	for _, ssl := range []bool{true, false} {
		if c := a.panelProxyVhost("panel.example.com", ssl, false); strings.Contains(c, "hostq-pma") || strings.Contains(c, "fastcgi_pass") {
			t.Errorf("Nginx hands the panel's cookie to PHP:\n%s", c)
		}
	}
}
