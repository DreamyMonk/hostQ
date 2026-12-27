package cloudflare

import (
	"net/url"
	"strings"
	"testing"
)

func TestCloudflareRecords(t *testing.T) {
	good := []url.Values{
		{"type": {"A"}, "name": {"@"}, "content": {"203.0.113.7"}, "proxied": {"1"}},
		{"type": {"AAAA"}, "name": {"www"}, "content": {"2001:db8::7"}},
		{"type": {"CNAME"}, "name": {"zb1.example.com"}, "content": {"Zmverify.Zoho.com."}},
		{"type": {"MX"}, "name": {""}, "content": {"mx.zoho.com"}, "priority": {"10"}},
		{"type": {"TXT"}, "name": {"zmail._domainkey"}, "content": {"v=DKIM1; p=" + strings.Repeat("A", 400)}},
	}
	names := []string{"example.com", "www.example.com", "zb1.example.com", "example.com", "zmail._domainkey.example.com"}
	for i, form := range good {
		r, err := RecordFrom(form, "example.com")
		if err != nil || r.Name != names[i] {
			t.Errorf("%v: %v %s", form, err, r.Name)
		}
		if r.Type == "TXT" && (r.Text() != form.Get("content") || !strings.Contains(r.Content, `" "`)) {
			t.Errorf("%s", r.Content)
		}
	}
	for _, form := range []url.Values{
		{"type": {"A"}, "name": {"@"}, "content": {"2001:db8::7"}},
		{"type": {"A"}, "name": {"a b"}, "content": {"203.0.113.7"}},
		{"type": {"MX"}, "name": {"@"}, "content": {"mx.zoho.com"}, "priority": {"x"}},
		{"type": {"MX"}, "name": {"@"}, "content": {"not a name"}, "priority": {"1"}},
		{"type": {"TXT"}, "name": {"@"}, "content": {"a\nb"}},
		{"type": {"NS"}, "name": {"@"}, "content": {"ns.example.com"}},
	} {
		if _, err := RecordFrom(form, "example.com"); err == nil {
			t.Errorf("%v is accepted", form)
		}
	}
}
