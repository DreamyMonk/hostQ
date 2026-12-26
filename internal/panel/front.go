package panel

import (
	"crypto/sha256"
	"crypto/tls"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/web"
)

// The panel runs in two parts. The front speaks with the internet and has no
// rights on the server (front_linux.go). The back is root and does the work. The
// front passes on only requests that it has built itself, for signing in, and
// those that belong to a session which the back has accepted. The back checks
// every session again: it never believes the front about who somebody is.

const (
	frontRemote = "X-Hostq-Front-Remote"
	frontTLS    = "X-Hostq-Front-Tls"
	frontXFF    = "X-Hostq-Front-Xff"
	frontCheck  = "/.front/session"
)

var frontHeaders = []string{frontRemote, frontTLS, frontXFF}

var frontHostRe = regexp.MustCompile(`^[A-Za-z0-9.\-\[\]:]{1,260}$`)

const (
	frontFieldMax = 1024
	frontRemember = 30 * time.Second
)

type front struct {
	back  http.RoundTripper
	proxy *httputil.ReverseProxy
	mu    sync.Mutex
	good  map[[32]byte]time.Time // sessions, as checksums, until when
}

func newFront(back http.RoundTripper) *front {
	f := &front{back: back, good: map[[32]byte]time.Time{}}
	f.proxy = &httputil.ReverseProxy{
		Transport:     back,
		FlushInterval: -1,
		Director:      func(r *http.Request) { r.URL.Scheme, r.URL.Host = "http", "back" },
		ErrorLog:      log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "The control panel did not answer. Try again in a moment.", http.StatusBadGateway)
		},
	}
	return f
}

// mark tells the back who is asking. What the visitor sent under these names is
// gone, and so is Connection, with which they could have them removed again.
func mark(to http.Header, r *http.Request) {
	for _, h := range frontHeaders {
		to.Del(h)
	}
	to.Del("Connection")
	to.Set(frontRemote, r.RemoteAddr)
	if r.TLS != nil {
		to.Set(frontTLS, "1")
	}
	if x := r.Header.Values("X-Forwarded-For"); len(x) > 0 {
		to.Set(frontXFF, strings.Join(x, ","))
	}
	to["X-Forwarded-For"] = nil // or the proxy adds one of its own
}

func (f *front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !frontHostRe.MatchString(r.Host) {
		http.Error(w, "This address is not valid.", http.StatusBadRequest)
		return
	}
	p, read := r.URL.Path, r.Method == http.MethodGet || r.Method == http.MethodHead
	switch {
	case read && (p == "/healthz" || p == "/login" || p == "/packages" || strings.HasPrefix(p, "/assets/")),
		read && p == "/api/update" && r.TLS == nil && !web.FromProxy(r):
		f.plain(w, r, nil)
	case p == "/login" && r.Method == http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "The form could not be read.", http.StatusBadRequest)
			return
		}
		form := url.Values{}
		for _, k := range []string{"username", "password", "code"} {
			if v := r.PostForm.Get(k); r.PostForm.Has(k) {
				if len(v) > frontFieldMax {
					http.Error(w, "This is too long.", http.StatusBadRequest)
					return
				}
				form.Set(k, v)
			}
		}
		f.plain(w, r, form)
	case f.signedIn(r):
		mark(r.Header, r)
		f.proxy.ServeHTTP(w, r)
	case r.TLS == nil && !web.FromProxy(r):
		http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusFound)
	default:
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	}
}

// plain asks the back with a request that holds only a few known headers.
func (f *front) plain(w http.ResponseWriter, r *http.Request, form url.Values) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	out, err := http.NewRequestWithContext(r.Context(), r.Method, "http://back"+(&url.URL{Path: r.URL.Path}).EscapedPath(), body)
	if err != nil {
		http.Error(w, "This address is not valid.", http.StatusBadRequest)
		return
	}
	out.Host = r.Host
	for _, h := range []string{"Accept-Encoding", "If-None-Match", "Origin", "Referer", "Sec-Fetch-Site", "X-Real-Ip", "X-Forwarded-Proto", "Cf-Connecting-Ip", proxyHeader} {
		if v := r.Header.Get(h); v != "" && len(v) < 512 {
			out.Header.Set(h, v)
		}
	}
	for _, c := range r.Cookies() {
		if strings.HasPrefix(c.Name, "hostq_") && len(c.Value) <= frontFieldMax {
			out.AddCookie(c)
		}
	}
	if form != nil {
		out.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	mark(out.Header, r)
	f.proxy.ServeHTTP(w, out)
}

// signedIn asks the back. A yes is remembered for a short time: the back checks
// every request again anyway.
func (f *front) signedIn(r *http.Request) bool {
	c, err := r.Cookie("hostq_session")
	if err != nil || len(c.Value) > frontFieldMax {
		return false
	}
	key, now := sha256.Sum256([]byte(c.Value)), time.Now()
	f.mu.Lock()
	until, ok := f.good[key]
	f.mu.Unlock()
	if ok && now.Before(until) {
		return true
	}
	out, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "http://back"+frontCheck, nil)
	if err != nil {
		return false
	}
	out.AddCookie(c)
	mark(out.Header, r)
	res, err := f.back.RoundTrip(out)
	if err != nil {
		return false
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return false
	}
	f.mu.Lock()
	if len(f.good) > 1000 {
		f.good = map[[32]byte]time.Time{}
	}
	f.good[key] = now.Add(frontRemember)
	f.mu.Unlock()
	return true
}

// fromFront restores what the front saw, so that every page works as before.
func (a *App) fromFront(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		remote := r.Header.Get(frontRemote)
		if _, _, err := net.SplitHostPort(remote); err != nil {
			http.Error(w, "not from the front", http.StatusForbidden)
			return
		}
		r.RemoteAddr = remote
		if r.Header.Get(frontTLS) == "1" {
			r.TLS = &tls.ConnectionState{HandshakeComplete: true}
		}
		if x := r.Header.Get(frontXFF); x != "" {
			r.Header.Set("X-Forwarded-For", x)
		}
		for _, h := range frontHeaders {
			r.Header.Del(h)
		}
		if r.URL.Path == frontCheck {
			ok := a.verifySession(r)
			if ok {
				if _, isCustomer, valid := a.sessionCustomer(r); isCustomer {
					ok = valid
				} else {
					ok = a.adminSession(r)
				}
			}
			if !ok {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
