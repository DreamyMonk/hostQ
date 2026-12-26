package panel

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwnCertificateIsKept(t *testing.T) {
	a := siteTestApp(t)
	dir := t.TempDir()
	cert, key := filepath.ToSlash(filepath.Join(dir, "c.pem")), filepath.ToSlash(filepath.Join(dir, "k.pem"))
	put(t, cert, "c")
	put(t, key, "k")
	conf := "# hostQ managed - one.com\nserver {\n    listen 443 ssl;\n    root /var/www/one.com;\n    ssl_certificate " + cert + ";\n    ssl_certificate_key " + key + "; # managed by Certbot\n}\n"
	put(t, filepath.Join(a.cfg.NginxSitesDir, "one.com"), conf)
	a.cache.invalidate("sites")
	if !a.hasCert("one.com") || !a.listSites()[0].SSL {
		t.Fatal("a bought certificate is not recognised")
	}
	m, _ := a.siteMetaOf("one.com")
	if got := a.renderSite(m, a.hasCert("one.com"), false); !strings.Contains(got, "ssl_certificate "+cert+";") || !strings.Contains(got, "ssl_certificate_key "+key+";") {
		t.Errorf("the certificate is lost:\n%s", got)
	}
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	if a.hasCert("one.com") {
		t.Error("a certificate without its key would stop Nginx")
	}
}

func TestCertificateRequestsNeedARealName(t *testing.T) {
	a := siteTestApp(t)
	for _, domain := range []string{"--deploy-hook=sh", "one.com;reboot", "one.com -d two.com", "../one.com", "localhost", "one.com\nx"} {
		for _, action := range []string{"issue", "renew", "delete"} {
			r := httptest.NewRequest("POST", "/ssl", strings.NewReader(url.Values{"action": {action}, "domain": {domain}}.Encode()))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			w := httptest.NewRecorder()
			a.sslAction(w, r)
			if w.Header().Get(resultHeader) != "failed" || !strings.Contains(w.Header().Get("Location"), "Invalid") {
				t.Errorf("%s %q went on to Certbot", action, domain)
			}
		}
	}
}

func TestCertificateDaysAreRead(t *testing.T) {
	for in, want := range map[string]int{
		"Expiry Date: 2027-03-01 10:00:00+00:00 (VALID: 66 days)": 66,
		"Expiry Date: 2027-03-01 10:00:00+00:00 (VALID: 1 day)":   1,
	} {
		if got := daysLeftFromCertbot(in, ""); got != want {
			t.Errorf("%s: %d", in, got)
		}
	}
}
