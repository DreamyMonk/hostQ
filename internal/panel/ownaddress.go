package panel

import (
	"crypto/subtle"
	"html"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/web"
)

// Websites run on the same server as the panel, and their code may be anybody's.
// This file keeps two things from them: they cannot pretend to be Nginx, and the
// browser does not give them the session of the panel.

// proxyHeader is how Nginx proves that a request came through it. Every program
// on this server can open the panel's port and name any visitor's address.
const proxyHeader = "X-Hostq-Proxy"

// unprovenHeader marks a request from this server that names a visitor without
// that proof: a website's code, or a proxy that the owner set up by hand.
const unprovenHeader = "X-Hostq-Unproven"

func (a *App) proxyProof() string { return a.sign("nginx passes this on") }

// checkProxy comes before everything else, so that the proof reaches no page and
// not phpMyAdmin either.
func (a *App) checkProxy(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proven := subtle.ConstantTimeCompare([]byte(r.Header.Get(proxyHeader)), []byte(a.proxyProof())) == 1
		r.Header.Del(proxyHeader)
		r.Header.Del(unprovenHeader)
		if web.FromProxy(r) && !proven && (r.Header.Get("X-Real-IP") != "" || r.Header.Get("X-Forwarded-For") != "") {
			r.Header.Set(unprovenHeader, "1")
		}
		next.ServeHTTP(w, r)
	})
}

// loginFrom returns the address that login tries are counted under, and how it
// appears in the activity log. Without the proof all of them count together, or
// a website could make up a new address for every try.
func loginFrom(r *http.Request) (count, shown string) {
	ip := web.ClientIP(r)
	if r.Header.Get(unprovenHeader) != "" {
		return "127.0.0.1", ip + " (as claimed by a program on this server)"
	}
	return ip, ip
}

func hostOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(strings.TrimSuffix(strings.Trim(host, "[]"), "."))
}

// websiteName reports whether the panel was opened under the name of a website.
func (a *App) websiteName(host string) bool {
	host = hostOnly(host)
	if host == "" || net.ParseIP(host) != nil || host == a.loadPanelHostState().Hostname {
		return false
	}
	return strings.HasPrefix(a.nameOwner(host, ""), "the website ")
}

// ownNameOnly keeps the panel off the names of websites. Browsers do not tell
// ports apart when they send cookies: whoever signs in at example.com:8090 gives
// the session to the website example.com as well.
func (a *App) ownNameOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		// The update screen of an older release may still be open there.
		if p == "/healthz" || p == "/api/update" || !a.websiteName(r.Host) {
			next.ServeHTTP(w, r)
			return
		}
		if c, err := r.Cookie("hostq_session"); err == nil {
			if a.verifySession(r) {
				_ = a.endSession(c.Value)
			}
			http.SetCookie(w, &http.Cookie{Name: "hostq_session", Value: "", Path: "/", MaxAge: -1})
		}
		way := "<p>Open it with the IP address of your server instead: https://your-server-ip:port</p>"
		if u := a.ownURL(r.Host); u != "" {
			way = `<p><a href="` + html.EscapeString(u) + `">Open the control panel at ` + html.EscapeString(u) + `</a></p>`
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Use the panel's own address</title></head>
<body style="font:16px/1.6 system-ui,sans-serif;max-width:560px;margin:12vh auto;padding:0 20px"><h1 style="font-size:24px">Use the panel's own address</h1>
<p><b>` + html.EscapeString(hostOnly(r.Host)) + `</b> is a website on this server. If you sign in to the control panel here, your browser gives your session to that website too.</p>` + way + `
</body></html>`))
	})
}

// ownURL is an address of the panel that belongs to no website, or "".
func (a *App) ownURL(host string) string {
	if s := a.loadPanelHostState(); s.Hostname != "" && s.SSL {
		return "https://" + s.Hostname + "/"
	}
	port := ""
	if _, p, err := net.SplitHostPort(host); err == nil {
		port = p
	} else if _, p, err = net.SplitHostPort(a.cfg.Addr); err == nil {
		port = p
	}
	best := ""
	for _, ip := range certs.PublicIPs() {
		if addr, err := netip.ParseAddr(ip); err == nil && (best == "" || addr.Is4()) {
			if best = ip; addr.Is4() {
				break
			}
		}
	}
	if best == "" || port == "" {
		return ""
	}
	return (&url.URL{Scheme: "https", Host: net.JoinHostPort(best, port), Path: "/"}).String()
}

// keepSession is for every website: a request with the panel's session goes to
// the panel and never to the website's code. Nginx gives the first website what
// belongs to none, such as https:// and the bare address of the server.
func (a *App) keepSession() string {
	_, port, err := net.SplitHostPort(a.cfg.Addr)
	if err != nil {
		port = "8090"
	}
	// Not $cookie_hostq_session: that is only the first one of several.
	return "    if ($http_cookie ~ \"hostq_session=[^;][^;]\") { return 302 https://$host:" + port + "/; }\n"
}
