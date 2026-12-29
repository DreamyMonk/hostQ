package certs

import (
	"fmt"
	"net"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
)

// Result is the outcome of the latest certificate action for one domain,
// in words the site owner can act on.
type Result struct {
	Domain string
	OK     bool
	Title  string
	Reason string   // what went wrong, or what was done
	Steps  []string // how to fix it
	Log    string   // raw Certbot output
	When   time.Time
}

func (r Result) Ago() string {
	m := int(time.Since(r.When).Minutes())
	switch {
	case m < 1:
		return "just now"
	case m < 60:
		return Plural(m, "minute") + " ago"
	case m < 48*60:
		return Plural(m/60, "hour") + " ago"
	}
	return r.When.Format("2 Jan 15:04")
}

func Plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

var sslResults = struct {
	sync.Mutex
	m map[string]Result
}{m: map[string]Result{}}

func SetResult(r Result) {
	r.When = time.Now()
	sslResults.Lock()
	sslResults.m[r.Domain] = r
	sslResults.Unlock()
}

// ResultFor returns the last result to show for a domain: failures for a
// day, successes only right after they happen.
func ResultFor(domain string) *Result {
	sslResults.Lock()
	defer sslResults.Unlock()
	r, ok := sslResults.m[domain]
	limit := 24 * time.Hour
	if r.OK {
		limit = 10 * time.Minute
	}
	if !ok || time.Since(r.When) > limit {
		return nil
	}
	return &r
}

var (
	certbotDetailRe = regexp.MustCompile(`(?m)^\s*Detail:\s*(.+)$`)
	certbotDomainRe = regexp.MustCompile(`(?m)^\s*Domain:\s*(\S+)`)
	certbotRetryRe  = regexp.MustCompile(`(?i)retry after ([0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9:]{5,8})`)
)

// Explain turns Certbot's output into a reason and steps. where says
// how the domain's DNS compares with this server and may be empty.
func Explain(domain, out, where string) (reason string, steps []string) {
	low := strings.ToLower(out)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	name := domain
	if m := certbotDomainRe.FindStringSubmatch(out); m != nil {
		name = m[1]
	}
	detail := ""
	if m := certbotDetailRe.FindStringSubmatch(out); m != nil {
		detail = strings.TrimSpace(m[1])
	}
	withWhere := func(s string) string {
		if where != "" {
			return s + " " + where
		}
		return s
	}
	const retry = "Then click Install SSL again. After five failed tries Let's Encrypt makes you wait an hour."
	// When the name goes through Cloudflare, that is the first thing to change.
	viaProxy := func(steps ...string) []string {
		if strings.Contains(where, "Cloudflare") {
			return append([]string{"In Cloudflare, set the DNS record to grey cloud (DNS only). You can switch it back once the certificate is installed."}, steps...)
		}
		return steps
	}

	switch {
	case has("another instance of certbot is already running"):
		return "Another certificate request is still running on this server.", []string{"Wait a minute, then try again."}
	case has("too many failed authorizations", "too many certificates", "ratelimited", "rate limit"):
		reason = "Let's Encrypt has paused requests for " + name + " because there were too many."
		if m := certbotRetryRe.FindStringSubmatch(out); m != nil {
			reason += " You can try again after " + strings.Replace(m[1], "T", " ", 1) + " UTC."
		}
		return reason, []string{"Wait until the pause is over. Trying again sooner makes it longer."}
	case has("caa record"):
		return "A CAA record in the DNS of " + name + " does not allow Let's Encrypt to issue certificates.",
			[]string{"At your DNS provider, add a CAA record that allows letsencrypt.org, or remove the CAA records.", retry}
	case has("servfail", "query timed out"):
		return "The DNS servers of " + name + " did not answer correctly.",
			[]string{"Check the nameservers and DNSSEC settings of the domain at your registrar.", retry}
	case has("nxdomain", "no valid a records", "dns problem"):
		return "The name " + name + " could not be found in DNS.",
			[]string{"At your DNS provider, add an A record for " + name + " with this server's IP address.", "Wait until DNS has updated. This can take from a few minutes to a few hours.", retry}
	case has("timeout during connect", "likely firewall problem"):
		return withWhere("Let's Encrypt could not reach " + name + " on port 80. The connection timed out."),
			viaProxy("Open port 80 on the Firewall page, and in your hosting provider's own firewall.", "Check that the A record, and the AAAA record if there is one, point to this server.", retry)
	case has("connection refused", "connection reset"):
		return withWhere("Let's Encrypt reached the address of " + name + ", but nothing answered on port 80."),
			[]string{"Check that Nginx is running on the Services page.", "Check that the A record, and the AAAA record if there is one, point to this server.", retry}
	case has("could not automatically find a matching server block", "no matching server block"):
		return "Nginx has no website set up for " + name + " on this server.",
			[]string{"Add the website in hostQ first, or run: " + distro.AsRoot("hostq rebuild"), "Then click Install SSL again."}
	case has("nginx restart failed", "misconfiguration", "nginx: configuration file", "error while running nginx"):
		return "The Nginx configuration has an error, so Certbot stopped.",
			[]string{"Run: " + distro.AsRoot("hostq doctor"), "Then click Install SSL again."}
	case has("unauthorized", "invalid response from"):
		return withWhere("Let's Encrypt got the wrong answer when it checked " + name + ". The name probably leads to another server or a proxy."),
			viaProxy("Check that the A record, and the AAAA record if there is one, point to this server.", retry)
	case has("unable to register an account", "invalidcontact", "invalid email", "error creating new account"):
		return "Let's Encrypt did not accept the email address.", []string{"Enter a real email address and try again."}
	case has("temporary failure in name resolution", "failed to establish a new connection", "max retries exceeded", "network is unreachable"):
		return "This server could not reach Let's Encrypt.", []string{"Check the server's internet connection and DNS settings, then try again."}
	case has("no space left on device"):
		return "The server's disk is full.", []string{"Free some disk space, then try again."}
	}
	if detail == "" {
		detail = lastMeaningfulLine(out)
	}
	if detail == "" {
		detail = "Certbot stopped without giving a reason."
	}
	return detail, []string{"Open the technical details below for the full Certbot output."}
}

// lastMeaningfulLine skips Certbot's closing boilerplate.
func lastMeaningfulLine(out string) string {
	lines := strings.Split(out, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l == "" || strings.HasPrefix(l, "- -") || strings.HasPrefix(l, "Ask for help") || strings.HasPrefix(l, "See the logfile") || strings.HasPrefix(l, "Saving debug log") {
			continue
		}
		return l
	}
	return ""
}

// cloudflareNets are Cloudflare's published proxy ranges.
var cloudflareNets = parseNets("173.245.48.0/20 103.21.244.0/22 103.22.200.0/22 103.31.4.0/22 141.101.64.0/18 108.162.192.0/18 190.93.240.0/20 188.114.96.0/20 197.234.240.0/22 198.41.128.0/17 162.158.0.0/15 104.16.0.0/13 104.24.0.0/14 172.64.0.0/13 131.0.72.0/22 2400:cb00::/32 2606:4700::/32 2803:f800::/32 2405:b500::/32 2405:8100::/32 2a06:98c0::/29 2c0f:f248::/32")

func parseNets(list string) []*net.IPNet {
	nets := []*net.IPNet{}
	for _, s := range strings.Fields(list) {
		if _, n, err := net.ParseCIDR(s); err == nil {
			nets = append(nets, n)
		}
	}
	return nets
}

// PublicIPs lists this server's own public addresses. It is empty behind NAT,
// where the server cannot know its public address.
func PublicIPs() []string {
	ips := []string{}
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.IsGlobalUnicast() && !n.IP.IsPrivate() {
			ips = append(ips, n.IP.String())
		}
	}
	// The IPv4 address first: it is the one that people put into their DNS.
	sort.SliceStable(ips, func(i, j int) bool { return !strings.Contains(ips[i], ":") && strings.Contains(ips[j], ":") })
	return ips
}

// DescribeDNS says where a name points when that is not this server.
func DescribeDNS(name string, dns, own []string) string {
	mine := map[string]bool{}
	for _, ip := range own {
		mine[ip] = true
	}
	away := []string{}
	for _, ip := range dns {
		if parsed := net.ParseIP(ip); parsed != nil {
			for _, n := range cloudflareNets {
				if n.Contains(parsed) {
					return name + " goes through Cloudflare's proxy."
				}
			}
		}
		if !mine[ip] {
			away = append(away, ip)
		}
	}
	if len(own) == 0 || len(away) == 0 {
		return ""
	}
	return fmt.Sprintf("DNS sends %s to %s, but this server is %s.", name, strings.Join(away, " and "), strings.Join(own, " and "))
}
