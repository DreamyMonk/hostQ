package panel

import (
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/ui"
)

func TestDiagnosticsHideEverythingPrivate(t *testing.T) {
	known := []string{"shop.example", "server7", "maria", "panel.shop.example", "shop_example"}
	in := strings.Join([]string{
		`2026/12/24 10:02:03 login: panic at auth.go:120 php8.3-fpm.service nginx.conf 127.0.0.1:8088`,
		`ssl for shop.example (www.shop.example, other-customer.co.uk) on server7 failed: 203.0.113.9:443 and [2001:db8::1]:443 and fe80::1%eth0`,
		`password=hunter2 db_pass: 'geheim word' DB_PASSWORD => "pw,1" token=abc api_key=k-1 "secret":"s3"`,
		`Cookie: hostq_session=abcdef; other=1`,
		`Authorization: Basic YWRtaW46cGFzcw==`,
		`GET https://user:pw@files.example.net/a?key=zzz&x=1 failed`,
		`access denied for user 'maria'@'localhost' (hostq_shop_ab12) IDENTIFIED BY 'topsecret'`,
		`cannot open /var/www/shop.example/htdocs/wp-config.php or /home/peter/key`,
		`mail admin@shop.example eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.abcDEF123_-xyz`,
		`-----BEGIN PRIVATE KEY-----` + "\n" + `MIIEvQ` + "\n" + `-----END PRIVATE KEY-----`,
	}, "\n")
	out := scrub(in, known)
	for _, bad := range []string{"shop", "server7", "maria", "other-customer", "203.0.113.9", "2001:db8", "fe80::1", "hunter2", "geheim", "pw,1", "abc", "k-1", "s3",
		"hostq_session=", "YWRt", "user:pw", "zzz", "hostq_shop", "topsecret", "peter", "admin@", "eyJ", "MIIE", "example.net"} {
		if strings.Contains(out, bad) {
			t.Errorf("%q is still in the report:\n%s", bad, out)
		}
	}
	for _, good := range []string{"10:02:03", "auth.go:120", "php8.3-fpm.service", "nginx.conf", "127.0.0.1:8088", "wp-config.php", "failed"} {
		if !strings.Contains(out, good) {
			t.Errorf("%q was lost:\n%s", good, out)
		}
	}
}

func TestEveryPageHasContent(t *testing.T) {
	a := updateTestApp(t)
	src := ""
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if !strings.HasSuffix(f, "_test.go") {
			src += text(f)
		}
	}
	special := map[string]bool{"login": true, "updating": true, "packages": true} // without the menu; the last one is no longer reachable
	for _, m := range regexp.MustCompile(`a\.render\(w, "([a-z]+)"`).FindAllStringSubmatch(src, -1) {
		if special[m[1]] {
			continue
		}
		if a.tpl.Lookup(m[1]) == nil || !strings.Contains(ui.Source(), `.View "`+m[1]+`"}}{{template "`+m[1]+`"`) {
			t.Errorf("the page %q is not shown by the layout", m[1])
		}
	}
}

func TestDiagnosticsPage(t *testing.T) {
	a := updateTestApp(t)
	w := httptest.NewRecorder()
	a.support(w, httptest.NewRequest("GET", "/support", nil))
	report := w.Body.String()
	for _, want := range []string{"hostQ: " + panelVersion, "Built with: go", "Websites: 0", "Recent problems"} {
		if !strings.Contains(report, want) {
			t.Errorf("no %q in:\n%s", want, report)
		}
	}
	if !strings.Contains(w.Body.String(), "Copy report") {
		t.Error("the page has no copy button")
	}
}
