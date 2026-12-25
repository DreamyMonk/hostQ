package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestTOTPMatchesTheStandard(t *testing.T) {
	// RFC 6238, appendix B: the key is "12345678901234567890".
	key := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		if got := totpCode(key, at/totpStep); got != want {
			t.Errorf("at %d: %s, want %s", at, got, want)
		}
	}
	var s twoStepState
	now := time.Unix(1234567890, 0)
	if !s.accept(key, "005 924", now) || s.accept(key, "005924", now) {
		t.Error("a code must work exactly once")
	}
	if s.accept(key, "", now) || s.accept("", "", now) || s.accept(key, "005924", now.Add(5*time.Minute)) {
		t.Error("an empty or old code was accepted")
	}
}

func post(target string, form url.Values, cookies ...*http.Cookie) *http.Request {
	r := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	return r
}

func cookieNamed(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name && c.Value != "" {
			return c
		}
	}
	return nil
}

func TestTwoStepLogin(t *testing.T) {
	a := updateTestApp(t)
	twoStep.used = 0
	key := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	hash, _ := bcrypt.GenerateFromPassword([]byte("right password"), bcrypt.MinCost)
	put(t, filepath.Join(a.cfg.DataDir, "admin.json"), `{"username":"admin","passwordHash":"`+string(hash)+`","totpSecret":"`+key+`"}`)
	defer logins.succeeded("192.0.2.1")
	try := func(form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.login(w, post("/login", form, cookies...))
		return w
	}
	code := func() string { return totpCode(key, time.Now().Unix()/totpStep) }

	w := try(url.Values{"username": {"admin"}, "password": {"right password"}})
	step := cookieNamed(w, stepCookieName)
	if cookieNamed(w, "hostq_session") != nil || step == nil || !strings.Contains(w.Body.String(), "Type your code") {
		t.Fatal("the password alone must lead to the second step")
	}
	if w := try(url.Values{"username": {"admin"}, "password": {"wrong"}}); cookieNamed(w, stepCookieName) != nil {
		t.Error("a wrong password led to the second step")
	}
	if w := try(url.Values{"code": {code()}}); cookieNamed(w, "hostq_session") != nil {
		t.Error("a code without the password signed in")
	}
	forged := &http.Cookie{Name: stepCookieName, Value: "99999999999." + strings.Repeat("a", 64)}
	if w := try(url.Values{"code": {code()}}, forged); cookieNamed(w, "hostq_session") != nil {
		t.Error("a forged first step was accepted")
	}
	if w := try(url.Values{"code": {"000"}}, step); cookieNamed(w, "hostq_session") != nil {
		t.Error("a wrong code signed in")
	}
	logins.succeeded("192.0.2.1")
	w = try(url.Values{"code": {code()}}, step)
	session := cookieNamed(w, "hostq_session")
	if session == nil {
		t.Fatal("password and code did not sign in")
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.AddCookie(session)
	if !a.verifySession(r) || !a.adminSession(r) {
		t.Error("the new session does not work")
	}
	if err := a.twoStepOff(); err != nil {
		t.Fatal(err)
	}
	if acc, _ := a.readAccount(); acc.TOTPSecret != "" || acc.PasswordHash != string(hash) {
		t.Error("2fa-off must remove the second step and nothing else")
	}
	if a.adminSession(r) {
		t.Error("changing the second step must sign out other browsers")
	}
}

func TestSignOutEndsTheSession(t *testing.T) {
	a := updateTestApp(t)
	put(t, filepath.Join(a.cfg.DataDir, "admin.json"), `{"username":"admin","passwordHash":"x"}`)
	mine, other := a.sessionCookie("admin"), a.signedSession("admin", a.adminTag()+"x")
	r := post("/logout", nil, mine)
	r.Header.Set("Origin", "http://"+r.Host)
	a.logout(httptest.NewRecorder(), r)
	for c, want := range map[*http.Cookie]bool{mine: false, other: true} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.AddCookie(c)
		if a.verifySession(r) != want {
			t.Errorf("valid must be %v", want)
		}
	}
}

func TestPagesRunOnlyTheirOwnScripts(t *testing.T) {
	a := updateTestApp(t)
	w := httptest.NewRecorder()
	a.render(w, "login", map[string]any{"Title": "Sign in", "Host": "<script>alert(1)</script>"})
	page, rule := w.Body.String(), w.Header().Get("Content-Security-Policy")
	m := regexp.MustCompile(`script-src 'nonce-([\w-]{40,})'$`).FindStringSubmatch(rule)
	if m == nil {
		t.Fatalf("no nonce in %q", rule)
	}
	if strings.Contains(page, pageMark) || strings.Contains(page, "<script>") || !strings.Contains(page, `<script nonce="`+m[1]+`">`) {
		t.Error("every script needs the number of this page")
	}
	if found := regexp.MustCompile(`<[^>]*\son[a-z]+=`).FindString(uiTemplates); found != "" {
		t.Errorf("the browser would refuse this handler: %s", found)
	}
}
