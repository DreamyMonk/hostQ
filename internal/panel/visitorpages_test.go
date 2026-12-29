package panel

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestVisitorPagesFitNginx(t *testing.T) {
	long := strings.Repeat("a", 63) + "." + strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "." + strings.Repeat("d", 57) + ".com"
	for name, line := range map[string]string{"off": pageOff.inNginx("503", long, len(long)), "none": pageNone.inNginx("404", "$hostq_name", 24)} {
		if len(line) > 4000 { // Nginx refuses 4096, and with it every website
			t.Errorf("%s: %d bytes", name, len(line))
		}
		if strings.Count(line, "'") != 2 || strings.Contains(line, "\n") || strings.Contains(strings.ReplaceAll(line, "$hostq_name", ""), "$") {
			t.Errorf("%s: Nginx would read it in another way: %s", name, line)
		}
		for _, left := range []string{"SIGN", "TEXT", "OWNER", "example.com", `class="new"`} {
			if strings.Contains(line, left) {
				t.Errorf("%s: %s was not filled in", name, left)
			}
		}
		if !strings.Contains(line, "Powered by") {
			t.Errorf("%s: no name of the panel", name)
		}
	}
}

func TestSuspendedWebsiteHasItsOwnPage(t *testing.T) {
	a, sites, data := newTestApp(t)
	enabled := filepath.Dir(a.enabledLinkPath("x"))
	cert, key := filepath.Join(data, "c.pem"), filepath.Join(data, "k.pem")
	for _, f := range []string{cert, key, filepath.Join(data, panelCertFile), filepath.Join(data, panelKeyFile)} {
		put(t, f, "x")
	}
	vhost := func(domain, names string, https bool) string {
		conf := "# hostQ managed - " + domain + "\nserver {\n    listen 80;\n    server_name " + names + ";\n}\n"
		if https {
			conf += "server {\n    listen 443 ssl http2;\n    server_name " + names + ";\n    ssl_certificate " + filepath.ToSlash(cert) + ";\n    ssl_certificate_key " + filepath.ToSlash(key) + ";\n}\n"
		}
		return conf
	}
	if a.writeNoWebsite() {
		t.Fatal("written although Nginx has no such folder")
	}
	if err := os.MkdirAll(filepath.Dir(a.noWebsitePath()), 0755); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(sites, "on.com"), vhost("on.com", "on.com www.on.com shared.com", false))
	put(t, filepath.Join(enabled, "on.com"), vhost("on.com", "on.com www.on.com shared.com", false))
	if a.writeNoWebsite() || system.FileExists(a.noWebsitePath()) {
		t.Fatal("nothing is suspended and nothing has HTTPS")
	}

	put(t, filepath.Join(sites, "off.com"), vhost("off.com", "off.com www.off.com shared.com", true))
	put(t, filepath.Join(sites, "off.com.prev"), vhost("old.com", "old.com", false))
	put(t, filepath.Join(sites, "bad.com"), vhost("bad.com", "bad.com;}evil", false))
	if !a.writeNoWebsite() || a.writeNoWebsite() {
		t.Fatal("it is written once for one change")
	}
	conf := text(a.noWebsitePath())
	for what, want := range map[string]string{
		"names":       "    server_name off.com www.off.com;\n",
		"certificate": "    ssl_certificate " + filepath.ToSlash(cert) + ";\n",
		"answer":      "return 503 '<!doctype html>",
		"default":     "    listen 443 ssl http2 default_server;\n",
		"unknown":     "return 404 '<!doctype html>",
		"no HTTPS":    "        return 302 http://$host$request_uri;\n",
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("%s: %q is missing in\n%s", what, want, conf)
		}
	}
	online := "    server_name on.com www.on.com shared.com;\n"
	if strings.Count(conf, online) != 1 {
		t.Errorf("a website without HTTPS has no answer there:\n%s", conf)
	}
	if regexp.MustCompile(`server_name[^;]*(?:on\.com|shared\.com|old\.com|evil)`).MatchString(strings.Replace(conf, online, "", 1)) {
		t.Errorf("a name of another website is taken:\n%s", conf)
	}

	// The certificate is gone: Nginx would not start with it.
	_ = os.Remove(cert)
	a.writeNoWebsite()
	if conf = text(a.noWebsitePath()); strings.Contains(conf, "443") || !strings.Contains(conf, "server_name off.com") {
		t.Errorf("without a certificate:\n%s", conf)
	}
	put(t, filepath.Join(enabled, "off.com"), "x")
	put(t, filepath.Join(enabled, "bad.com"), "x")
	if a.writeNoWebsite(); system.FileExists(a.noWebsitePath()) {
		t.Error("everything is online again, but the file stays")
	}
}
