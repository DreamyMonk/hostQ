package web

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// AddressMatches returns true if ip is inside cidr, where cidr may be a bare
// IP ("203.0.113.4"), a CIDR ("203.0.113.0/24"), or an IPv6 form. Bare IPs
// are matched as /32 (or /128 for v6).
func AddressMatches(ip, cidr string) bool {
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return false
	}
	if !strings.Contains(cidr, "/") {
		other := net.ParseIP(cidr)
		return other != nil && other.Equal(parsed)
	}
	_, network, err := net.ParseCIDR(cidr)
	if err != nil {
		return false
	}
	return network.Contains(parsed)
}

const (
	LoginTries  = 10
	loginWindow = 15 * time.Minute
	loginMany   = 200 // tries of all addresses together, then each takes a second
)

type LoginLimiter struct {
	mu   sync.Mutex
	Seen map[string]LoginCount
	all  LoginCount
}

type LoginCount struct {
	N     int
	told  bool // its first refusal is in the activity log
	Since time.Time
}

var Logins = &LoginLimiter{Seen: map[string]LoginCount{}}

// Try counts one attempt and returns how long the address has to wait. Attempts
// are counted before the password check, so parallel ones count too.
func (l *LoginLimiter) Try(ip string, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.Seen) > 5000 {
		for k, c := range l.Seen {
			if now.Sub(c.Since) >= loginWindow {
				delete(l.Seen, k)
			}
		}
	}
	key := loginKey(ip)
	c, ok := l.Seen[key]
	if !ok || now.Sub(c.Since) >= loginWindow {
		c = LoginCount{Since: now}
	}
	if c.N >= LoginTries {
		return loginWindow - now.Sub(c.Since)
	}
	c.N++
	l.Seen[key] = c
	if now.Sub(l.all.Since) >= loginWindow {
		l.all = LoginCount{Since: now}
	}
	l.all.N++
	return 0
}

// checking limits how many passwords are checked at the same time.
var checking = make(chan struct{}, 2)

// Turn waits until a password may be checked. Many tries from many addresses
// are slowed down together, but nobody is locked out by them.
func (l *LoginLimiter) Turn(patience time.Duration) (done func(), ok bool) {
	timer := time.NewTimer(patience)
	defer timer.Stop()
	select {
	case checking <- struct{}{}:
	case <-timer.C:
		return nil, false
	}
	l.mu.Lock()
	many := l.all.N > loginMany && time.Since(l.all.Since) < loginWindow
	l.mu.Unlock()
	free := func() { <-checking }
	if many {
		return func() { time.AfterFunc(time.Second, free) }, true
	}
	return free, true
}

// FirstRefusal is true once for each address that has to wait. One line for every
// try would push everything else out of the activity log.
func (l *LoginLimiter) FirstRefusal(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := loginKey(ip)
	c := l.Seen[key]
	if c.told {
		return false
	}
	c.told = true
	l.Seen[key] = c
	return true
}

func (l *LoginLimiter) Succeeded(ip string) {
	l.mu.Lock()
	delete(l.Seen, loginKey(ip))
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

// FromProxy reports whether the request came through Nginx on this server. Only
// then are the forwarding headers to be believed: everybody can send them.
func FromProxy(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func IsHTTPS(r *http.Request) bool {
	// Nginx always speaks HTTPS with the panel and says what the visitor uses.
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" && FromProxy(r) {
		return strings.EqualFold(proto, "https")
	}
	return r.TLS != nil
}

// ClientIP returns the visitor's address: what Nginx saw when the request came
// through it, otherwise the connection's own address.
func ClientIP(r *http.Request) string {
	if FromProxy(r) {
		if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); net.ParseIP(ip) != nil {
			// Cloudflare names the visitor. Only its own servers are believed.
			if v := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); net.ParseIP(v) != nil && IsCloudflare(ip) {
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

// CloudflareRanges is the list on https://www.cloudflare.com/ips/.
var CloudflareRanges = strings.Fields(`
173.245.48.0/20 103.21.244.0/22 103.22.200.0/22 103.31.4.0/22 141.101.64.0/18
108.162.192.0/18 190.93.240.0/20 188.114.96.0/20 197.234.240.0/22 198.41.128.0/17
162.158.0.0/15 104.16.0.0/13 104.24.0.0/14 172.64.0.0/13 131.0.72.0/22
2400:cb00::/32 2606:4700::/32 2803:f800::/32 2405:b500::/32 2405:8100::/32
2a06:98c0::/29 2c0f:f248::/32`)

func IsCloudflare(ip string) bool {
	for _, r := range CloudflareRanges {
		if AddressMatches(ip, r) {
			return true
		}
	}
	return false
}
