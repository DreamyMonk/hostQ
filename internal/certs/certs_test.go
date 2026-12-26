package certs

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestExplainCertbot(t *testing.T) {
	block := func(detail string) string {
		return "Saving debug log to /var/log/letsencrypt/letsencrypt.log\nCertbot failed to authenticate some domains (authenticator: nginx). The Certificate Authority reported these problems:\n  Domain: www.example.com\n  Type:   x\n  Detail: " + detail + "\n\nHint: check it\n\nSome challenges have failed.\nAsk for help or search for solutions at https://community.letsencrypt.org.\n"
	}
	cases := []struct{ out, want string }{
		{block("DNS problem: NXDOMAIN looking up A for www.example.com"), "www.example.com could not be found in DNS"},
		{block("DNS problem: SERVFAIL looking up CAA for example.com"), "DNS servers of www.example.com did not answer"},
		{block("203.0.113.9: Fetching http://www.example.com/.well-known/acme-challenge/x: Timeout during connect (likely firewall problem)"), "on port 80. The connection timed out. HINT"},
		{block("203.0.113.9: Fetching http://x: Connection refused"), "nothing answered on port 80"},
		{block("203.0.113.9: Invalid response from http://www.example.com/.well-known/acme-challenge/x: 404"), "leads to another server or a proxy. HINT"},
		{block("CAA record for example.com prevents issuance"), "CAA record"},
		{"An unexpected error occurred:\nError creating new order :: too many failed authorizations (5) for \"example.com\" in the last 1h0m0s, retry after 2026-12-22 11:30:00 UTC", "try again after 2026-12-22 11:30:00 UTC"},
		{"Another instance of Certbot is already running.", "still running"},
		{"Could not automatically find a matching server block for example.com. Set the `server_name` directive", "no website set up"},
		{"Error while running nginx -c /etc/nginx/nginx.conf -t.\n\nnginx: [emerg] unexpected end of file", "configuration has an error"},
		{"Unable to register an account with ACME server", "did not accept the email"},
		{"HTTPSConnectionPool(host='acme-v02.api.letsencrypt.org', port=443): Max retries exceeded", "could not reach Let's Encrypt"},
		{"Something quite new went wrong\nAsk for help or search", "Something quite new went wrong"},
		{"", "without giving a reason"},
	}
	for _, c := range cases {
		reason, steps := Explain("example.com", c.out, "HINT")
		if !strings.Contains(reason, c.want) || len(steps) == 0 {
			t.Errorf("for %.90q\n got %q %v\nwant %q", c.out, reason, steps, c.want)
		}
	}
}

func TestDescribeDNS(t *testing.T) {
	own := []string{"203.0.113.9"}
	for _, c := range []struct {
		dns, own []string
		want     string
	}{
		{own, own, ""},
		{[]string{"198.51.100.4"}, own, "DNS sends a.com to 198.51.100.4, but this server is 203.0.113.9."},
		{[]string{"203.0.113.9", "2001:db8::1"}, own, "DNS sends a.com to 2001:db8::1, but this server is 203.0.113.9."},
		{[]string{"104.21.5.6"}, own, "a.com goes through Cloudflare's proxy."},
		{[]string{"198.51.100.4"}, nil, ""}, // behind NAT: we cannot tell
	} {
		if got := DescribeDNS("a.com", c.dns, c.own); got != c.want {
			t.Errorf("%v: got %q, want %q", c.dns, got, c.want)
		}
	}
}

func TestCertHostnames(t *testing.T) {
	dns := map[string][]string{
		"example.com":       {"203.0.113.5", "2001:db8::5"},
		"www.example.com":   {"203.0.113.5"},
		"alias.example.net": {"203.0.113.5"},
		"moved.example.org": {"198.51.100.9"},
	}
	lookup := func(h string) ([]string, error) {
		if ips, ok := dns[h]; ok {
			return ips, nil
		}
		return nil, os.ErrNotExist
	}
	got := Hostnames("example.com", []string{"alias.example.net", "moved.example.org", "nodns.example.org", "www.example.com"}, lookup)
	want := []string{"example.com", "www.example.com", "alias.example.net"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := Hostnames("nodns.example.org", nil, lookup); !reflect.DeepEqual(got, []string{"nodns.example.org"}) {
		t.Fatalf("main domain must always be requested, got %v", got)
	}
}

func TestCertificateDaysAreRead(t *testing.T) {
	for in, want := range map[string]int{
		"Expiry Date: 2027-03-01 10:00:00+00:00 (VALID: 66 days)": 66,
		"Expiry Date: 2027-03-01 10:00:00+00:00 (VALID: 1 day)":   1,
	} {
		if got := DaysLeft(in, ""); got != want {
			t.Errorf("%s: %d", in, got)
		}
	}
}
