package panel

import (
	"net/http"
	"net/url"
	"strings"
)

// sameOrigin reports whether a request was made by the panel's own pages. The
// SameSite cookie is not enough: a website under the same domain as the panel
// (www.example.com next to panel.example.com) counts as the same site, and so
// does another port of the same server.
//
// Browsers cannot be made to leave out both headers, so a request with neither
// comes from a program, which holds no cookie that it was not given.
func sameOrigin(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin" || site == "none"
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, r.Host)
}

// ownFormsOnly refuses changes that another website asks the browser to make.
func ownFormsOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if !sameOrigin(r) {
				http.Error(w, "This form was sent from another website, so hostQ did not act on it. Open the panel and try again.", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
