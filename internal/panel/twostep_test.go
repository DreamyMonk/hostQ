package panel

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

func TestTwoStepLoginOfACustomer(t *testing.T) {
	a, c := customerTestApp(t)
	put(t, filepath.Join(a.cfg.DataDir, "admin.json"), `{"username":"admin","passwordHash":"x"}`)
	defer logins.succeeded("192.0.2.1")
	admin := a.adminTag()
	key := func() string { cc, _ := a.findCustomer(c.Username); return cc.TOTPSecret }
	try := func(form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		logins.succeeded("192.0.2.1")
		w := httptest.NewRecorder()
		a.login(w, post("/login", form, cookies...))
		return w
	}
	right := url.Values{"username": {c.Username}, "password": {"first-password"}}
	if w := try(right); cookieNamed(w, "hostq_session") == nil {
		t.Fatal("without a second step the password is enough")
	}

	// Setting it up needs the password, and a code from the app.
	old := a.signedSession(c.Username, a.customerTag(c))
	ask(a, old, "POST", "/account", url.Values{"action": {"2fa-start"}, "current": {"wrong"}})
	if twoStepOf(c.Username).waiting(time.Now()) != "" {
		t.Error("a key without the password")
	}
	ask(a, old, "POST", "/account", url.Values{"action": {"2fa-start"}, "current": {"first-password"}})
	waiting := twoStepOf(c.Username).waiting(time.Now())
	if page, _ := ask(a, old, "GET", "/account", nil); waiting == "" || !strings.Contains(page.Body.String(), groupKey(waiting)) {
		t.Fatal("the page does not show the new key")
	}
	if twoStep.waiting(time.Now()) == waiting || key() != "" {
		t.Error("the key belongs to the customer, and counts only after a code")
	}
	ask(a, old, "POST", "/account", url.Values{"action": {"2fa-confirm"}, "code": {"000"}})
	if key() != "" {
		t.Error("a wrong code turned it on")
	}
	w, _ := ask(a, old, "POST", "/account", url.Values{"action": {"2fa-confirm"}, "code": {totpCode(waiting, time.Now().Unix()/totpStep)}})
	if key() != waiting {
		t.Fatalf("it was not saved: %s", w.Header().Get("Location"))
	}
	open := func(cookie *http.Cookie) bool { w, _ := ask(a, cookie, "GET", "/account", nil); return w.Code == 200 }
	if mine := cookieNamed(w, "hostq_session"); open(old) || mine == nil || !open(mine) {
		t.Error("this browser stays signed in, and every other one is signed out")
	}

	// Now the password leads to the code, and only to that of this customer.
	first := try(right)
	step := cookieNamed(first, stepCookieName)
	if cookieNamed(first, "hostq_session") != nil || step == nil || strings.Contains(first.Body.String(), "sudo hostq") {
		t.Fatal("the password alone must lead to the second step")
	}
	twoStepOf(c.Username).used = 0
	good := url.Values{"code": {totpCode(key(), time.Now().Unix()/totpStep)}}
	for name, value := range map[string]string{
		"another customer":  step.Value + "x",
		"the administrator": strings.TrimSuffix(step.Value, c.Username),
		"nothing":           "",
	} {
		if w := try(good, &http.Cookie{Name: stepCookieName, Value: value}); cookieNamed(w, "hostq_session") != nil {
			t.Error("the first step was accepted for " + name)
		}
	}
	w = try(good, step)
	session := cookieNamed(w, "hostq_session")
	if session == nil || !open(session) {
		t.Fatal("password and code did not sign in")
	}
	if _, isAdmin := ask(a, session, "GET", "/", nil); isAdmin || a.adminTag() != admin {
		t.Error("a customer became the administrator")
	}
	if w := try(good, step); cookieNamed(w, "hostq_session") != nil {
		t.Error("a code worked twice")
	}

	// The administrator lets a customer back in who lost the phone.
	if _, err := a.customerAction("2fa-off", c.Username, post("/customers", nil)); err != nil || key() != "" {
		t.Errorf("not turned off: %v", err)
	}
	if w := try(good, step); cookieNamed(w, "hostq_session") != nil {
		t.Error("an old first step still works")
	}
	if w := try(right); cookieNamed(w, "hostq_session") == nil || open(session) {
		t.Error("afterwards the password is enough, and older sessions have ended")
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
