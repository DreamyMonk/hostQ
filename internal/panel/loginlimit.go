package panel

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	loginTries  = 10
	loginWindow = 15 * time.Minute
	loginMany   = 200 // tries of all addresses together, then each takes a second
)

type loginLimiter struct {
	mu   sync.Mutex
	seen map[string]loginCount
	all  loginCount
}

type loginCount struct {
	n     int
	told  bool // its first refusal is in the activity log
	since time.Time
}

var logins = &loginLimiter{seen: map[string]loginCount{}}

// try counts one attempt and returns how long the address has to wait. Attempts
// are counted before the password check, so parallel ones count too.
func (l *loginLimiter) try(ip string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.seen) > 5000 {
		for k, c := range l.seen {
			if now.Sub(c.since) >= loginWindow {
				delete(l.seen, k)
			}
		}
	}
	key := loginKey(ip)
	c, ok := l.seen[key]
	if !ok || now.Sub(c.since) >= loginWindow {
		c = loginCount{since: now}
	}
	if c.n >= loginTries {
		return loginWindow - now.Sub(c.since)
	}
	c.n++
	l.seen[key] = c
	if now.Sub(l.all.since) >= loginWindow {
		l.all = loginCount{since: now}
	}
	l.all.n++
	return 0
}

// checking limits how many passwords are checked at the same time.
var checking = make(chan struct{}, 2)

// turn waits until a password may be checked. Many tries from many addresses
// are slowed down together, but nobody is locked out by them.
func (l *loginLimiter) turn(patience time.Duration) (done func(), ok bool) {
	timer := time.NewTimer(patience)
	defer timer.Stop()
	select {
	case checking <- struct{}{}:
	case <-timer.C:
		return nil, false
	}
	l.mu.Lock()
	many := l.all.n > loginMany && time.Since(l.all.since) < loginWindow
	l.mu.Unlock()
	free := func() { <-checking }
	if many {
		return func() { time.AfterFunc(time.Second, free) }, true
	}
	return free, true
}

// firstRefusal is true once for each address that has to wait. One line for every
// try would push everything else out of the activity log.
func (l *loginLimiter) firstRefusal(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := loginKey(ip)
	c := l.seen[key]
	if c.told {
		return false
	}
	c.told = true
	l.seen[key] = c
	return true
}

func (l *loginLimiter) succeeded(ip string) {
	l.mu.Lock()
	delete(l.seen, loginKey(ip))
	l.mu.Unlock()
}

// loginKey treats an IPv6 /64 as one address: a single visitor owns all of it.
func loginKey(ip string) string {
	p := net.ParseIP(ip)
	if p == nil || p.To4() != nil {
		return ip
	}
	return p.Mask(net.CIDRMask(64, 128)).String()
}

// fromProxy reports whether the request came through Nginx on this server. Only
// then are the forwarding headers to be believed: everybody can send them.
func fromProxy(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isHTTPS(r *http.Request) bool {
	// Nginx always speaks HTTPS with the panel and says what the visitor uses.
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" && fromProxy(r) {
		return strings.EqualFold(proto, "https")
	}
	return r.TLS != nil
}

// clientIP returns the visitor's address: what Nginx saw when the request came
// through it, otherwise the connection's own address.
func clientIP(r *http.Request) string {
	if fromProxy(r) {
		if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(ip) != nil {
			// Cloudflare names the visitor. Only its own servers are believed.
			if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); net.ParseIP(v) != nil && isCloudflare(ip) {
				return v
			}
			return ip
		}
		// Nginx appends the real address; anything before it came from the visitor.
		xff := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		if ip := strings.TrimSpace(xff[len(xff)-1]); net.ParseIP(ip) != nil {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// cloudflareRanges is the list on https://www.cloudflare.com/ips/.
var cloudflareRanges = strings.Fields(`
173.245.48.0/20 103.21.244.0/22 103.22.200.0/22 103.31.4.0/22 141.101.64.0/18
108.162.192.0/18 190.93.240.0/20 188.114.96.0/20 197.234.240.0/22 198.41.128.0/17
162.158.0.0/15 104.16.0.0/13 104.24.0.0/14 172.64.0.0/13 131.0.72.0/22
2400:cb00::/32 2606:4700::/32 2803:f800::/32 2405:b500::/32 2405:8100::/32
2a06:98c0::/29 2c0f:f248::/32`)

func isCloudflare(ip string) bool {
	for _, r := range cloudflareRanges {
		if ipMatchesEntry(ip, r) {
			return true
		}
	}
	return false
}
