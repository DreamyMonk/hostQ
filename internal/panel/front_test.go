package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/web"
)

type toHandler struct {
	h    http.Handler
	seen *[]string
}

func (t toHandler) RoundTrip(r *http.Request) (*http.Response, error) {
	*t.seen = append(*t.seen, r.Method+" "+r.URL.Path)
	in := r.Clone(r.Context())
	if in.Body == nil {
		in.Body = http.NoBody
	}
	w := httptest.NewRecorder()
	t.h.ServeHTTP(w, in)
	return w.Result(), nil
}

func TestFrontPassesOnOnlySessions(t *testing.T) {
	a, _ := customerTestApp(t)
	var seen []string
	var remote, xff, extra string
	back := a.fromFront(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remote, xff, extra = web.ClientIP(r), r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Evil")
		_ = r.ParseForm()
		_, _ = w.Write([]byte("page " + r.Form.Encode()))
	}))
	f := newFront(toHandler{back, &seen})
	ask := func(method, target, from, body string, h ...string) *httptest.ResponseRecorder {
		seen = nil
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.RemoteAddr = from
		for i := 0; i+1 < len(h); i += 2 {
			r.Header.Add(h[i], h[i+1])
		}
		w := httptest.NewRecorder()
		f.ServeHTTP(w, r)
		return w
	}
	const visitor = "203.0.113.9:4000"
	// No session: the back hears nothing at all.
	for _, p := range []string{"/", "/files?path=/x", "/api/metrics", frontCheck, "/loginx", "/phpmyadmin/"} {
		for _, m := range []string{"GET", "POST", "PUT"} {
			if w := ask(m, "https://panel.test"+p, visitor, "a=b"); w.Code != 303 || len(seen) != 0 {
				t.Errorf("%s %s: %d, the back heard %v", m, p, w.Code, seen)
			}
		}
	}
	// A wrong session: only the question about it.
	if w := ask("GET", "https://panel.test/files", visitor, "", "Cookie", "hostq_session=abc.def"); w.Code != 303 || len(seen) != 1 || seen[0] != "GET "+frontCheck {
		t.Errorf("wrong session: %d %v", w.Code, seen)
	}
	// Signing in passes on three fields and known headers only.
	w := ask("POST", "https://panel.test/login?x=1", visitor, url.Values{"username": {"u"}, "password": {"p"}, "evil": {"1"}}.Encode(),
		"Content-Type", "application/x-www-form-urlencoded", "X-Evil", "1")
	if got := w.Body.String(); got != "page password=p&username=u" || extra != "" {
		t.Errorf("login passed on %q, header %q", got, extra)
	}
	// With a session everything goes through, with the true address.
	c := a.sessionCookie("admin")
	cookie := c.Name + "=" + c.Value
	for _, h := range [][]string{{}, {frontRemote, "127.0.0.1:1"}, {"X-Real-Ip", "198.51.100.1"}, {"Connection", frontRemote + ", " + frontXFF}, {"X-Forwarded-For", "198.51.100.1"}} {
		if w := ask("GET", "https://panel.test/files", visitor, "", append(h, "Cookie", cookie)...); w.Code != 200 || remote != "203.0.113.9" {
			t.Errorf("%v: %d, the back sees %s", h, w.Code, remote)
		}
	}
	// Through Nginx its headers count, and none is added.
	ask("GET", "http://panel.test/files", "127.0.0.1:5", "", "Cookie", cookie, "X-Forwarded-For", "9.9.9.9, 203.0.113.7", "Connection", "close, "+frontXFF)
	if remote != "203.0.113.7" || xff != "9.9.9.9, 203.0.113.7" {
		t.Errorf("behind Nginx: %s %q", remote, xff)
	}
	// Whoever does not come from the front is refused.
	rec := httptest.NewRecorder()
	back.ServeHTTP(rec, httptest.NewRequest("GET", "/files", nil))
	if rec.Code != 403 {
		t.Errorf("without the front: %d", rec.Code)
	}
}
