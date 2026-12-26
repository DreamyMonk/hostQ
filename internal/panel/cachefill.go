package panel

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

// After the cache was cleared, the next visitor of each page would have to wait
// for PHP. So hostQ opens the front page and the pages it links to, which are the
// ones most people open. One at a time and with a pause as long as the work, so
// that at least half of one processor stays free for visitors.

const fillPages = 25

var (
	filling   = map[string]int{} // the newest round of each website
	fillingMu sync.Mutex
	hrefRe    = regexp.MustCompile(`(?i)<a\s[^>]*?href\s*=\s*["']([^"'#]+)`)
	fillSkip  = regexp.MustCompile(`(?i)/(?:wp-admin|wp-login|wp-json|cart|basket|checkout|my-account|account|login|logout|register|admin|order|orders|feed)(?:[/?.]|$)`)
)

// fillCache runs in the background. A newer round for the same website ends an
// older one. With paths it opens only those.
func (a *App) fillCache(site Site, paths ...string) {
	if !site.Cache || !site.Enabled || site.Backend == "apache" {
		return
	}
	fillingMu.Lock()
	filling[site.Domain]++
	round := filling[site.Domain]
	fillingMu.Unlock()
	go a.fillPages(site, paths, func(u string) string { return localPage(u, site.SSL) }, func() bool {
		fillingMu.Lock()
		defer fillingMu.Unlock()
		return filling[site.Domain] == round
	})
}

func (a *App) fillPages(site Site, paths []string, open func(uri string) string, wanted func() bool) (opened []string) {
	list := []string{}
	for _, p := range paths {
		if len(list) < fillPages && !fillSkip.MatchString(p) {
			list = append(list, p)
		}
	}
	if len(paths) == 0 {
		list = []string{"/"}
	}
	for i := 0; i < len(list) && wanted(); i++ {
		start := time.Now()
		body := open("https://" + site.Domain + list[i])
		opened = append(opened, list[i])
		if i == 0 && len(paths) == 0 {
			list = pageLinks(body, site.Domain, a.siteHosts(site.Domain))
		}
		time.Sleep(time.Since(start))
	}
	return opened
}

// pageLinks finds the pages of the same website that a page links to, in their
// order and without files, forms or anything personal. The first one is "/".
func pageLinks(body, domain string, hosts []string) []string {
	own := map[string]bool{strings.ToLower(domain): true}
	for _, h := range hosts {
		own[strings.ToLower(h)] = true
	}
	out, seen := []string{"/"}, map[string]bool{"/": true}
	base := &url.URL{Scheme: "https", Host: domain, Path: "/"}
	for _, m := range hrefRe.FindAllStringSubmatch(body, -1) {
		u, err := base.Parse(strings.TrimSpace(strings.ReplaceAll(m[1], "&amp;", "&")))
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || !own[strings.ToLower(u.Hostname())] || u.RawQuery != "" {
			continue
		}
		p := u.EscapedPath()
		if ext := path.Ext(p); p == "" || seen[p] || fillSkip.MatchString(p) || ext != "" && ext != ".php" && ext != ".html" {
			continue
		}
		seen[p] = true
		if out = append(out, p); len(out) == fillPages {
			break
		}
	}
	return out
}

// localPage opens a page on this server the way a browser does.
func localPage(address string, https bool) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	dial := "127.0.0.1:443"
	if !https {
		u.Scheme, dial = "http", "127.0.0.1:80"
	}
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", dial)
		},
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true, ServerName: u.Hostname()}, // Nginx on this machine
		DisableKeepAlives: true,
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "hostQ")
	resp, err := client.Do(req) // asks for gzip by itself, like browsers do
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return string(data)
}
