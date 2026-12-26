package panel

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestUpstreamVersion(t *testing.T) {
	cases := map[string]string{
		"1.24.0-2ubuntu7.5":                       "1.24.0",
		"1:8.3.37-1+ubuntu24.04.1+deb.sury.org+1": "8.3.37",
		"1.30.9-1~noble":                          "1.30.9",
		"3.0.13-0ubuntu3.6":                       "3.0.13",
		"8.4.28":                                  "8.4.28",
	}
	for in, want := range cases {
		if got := upstreamVersion(in); got != want {
			t.Errorf("upstreamVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCmpVer(t *testing.T) {
	if cmpVer("8.3.37", "8.3.36") != 1 || cmpVer("8.3.9", "8.3.37") != -1 || cmpVer("1.30.9", "1.30.9") != 0 {
		t.Fatal("cmpVer basic ordering wrong")
	}
	if cmpVer("1.31.11", "1.31.2") != 1 {
		t.Fatal("cmpVer must compare numerically, not lexically")
	}
}

func TestNginxUpstreamFixed(t *testing.T) {
	cases := map[string]bool{
		"1.24.0":  false, // Ubuntu noble's upstream base
		"1.30.8":  false,
		"1.30.9":  true,
		"1.31.10": false,
		"1.31.11": true,
		"1.32.0":  true,
		"1.29.7":  false,
	}
	for v, want := range cases {
		if got := nginxUpstreamFixed(v); got != want {
			t.Errorf("nginxUpstreamFixed(%s) = %v, want %v", v, got, want)
		}
	}
}

func TestIsDistroBuild(t *testing.T) {
	if !isDistroBuild("1.24.0-2ubuntu7.5") || !isDistroBuild("1.22.1-9+deb12u2") {
		t.Fatal("distro builds not detected")
	}
	if isDistroBuild("1.30.9-1~noble") {
		t.Fatal("nginx.org build detected as distro")
	}
}

func TestDistroNginxFixed(t *testing.T) {
	for v, want := range map[string]bool{
		"1.24.0-2ubuntu7.23":    true,
		"1.24.0-2ubuntu7.24":    true,
		"1.24.0-2ubuntu7.9":     false,
		"1.24.0-2ubuntu7":       false,
		"1.18.0-6ubuntu14.25":   true,
		"1.18.0-6ubuntu14.24":   false,
		"1.28.3-2ubuntu1.16":    false,
		"1.24.0-2ubuntu7.23~x1": false,
		"":                      false,
	} {
		if got := distroNginxFixed(v); got != want {
			t.Errorf("distroNginxFixed(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestNewPHPPins(t *testing.T) {
	pin := func(v string) string { return "Package: php" + v + "*\nPin: release *\nPin-Priority: -1\n" }
	names := "php8.6-cli\nphp8.4-fpm\nphp-mysql\nphp8.6\nphp8.10-fpm\nphp8.3-common\nphpmyadmin\nphp7.4-cli\n"
	if got, want := newPHPPins([]string{"nginx", "php-common", "php8.3", "php8.4-fpm"}, names), pin("7.4")+"\n"+pin("8.10")+"\n"+pin("8.6"); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := newPHPPins([]string{"php8.4-fpm"}, "php8.4-cli\n"); got != "" {
		t.Errorf("nothing to keep out, got %q", got)
	}
}

func TestOldPHPSource(t *testing.T) {
	const ppa = "https://ppa.launchpadcontent.net/ondrej/php/ubuntu/"
	for _, c := range []struct {
		name, text string
		want       bool
	}{
		{"ondrej-ubuntu-php-jammy.list", "deb " + ppa + " jammy main\n", true},
		{"old.list", "# note\ndeb [arch=amd64] http://ppa.launchpad.net/ondrej/php/ubuntu jammy main\n", true},
		{"ondrej-ubuntu-php-noble.sources", "Types: deb\nURIs: " + ppa + "\nSuites: noble\n", true},
		{"off.list", "# deb " + ppa + " jammy main\n", false},
		{"ondrej-ubuntu-php-jammy.list.disabled", "deb " + ppa + " jammy main\n", false},
		{"php.sources", "Types: deb\nURIs: https://packages.sury.org/php/\n", false},
		{"apache.list", "deb https://ppa.launchpadcontent.net/ondrej/apache2/ubuntu/ jammy main\n", false},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, c.name), []byte(c.text), 0644); err != nil {
			t.Fatal(err)
		}
		if got := oldPHPSource(dir); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if !strings.Contains(readFile(t, "../../install.sh"), `scripts/hostq-php-source.sh" setup`) {
		t.Error("install.sh does not set up the new PHP source")
	}
}

func TestParseAptCandidate(t *testing.T) {
	policy := "nginx:\n  Installed: 1.24.0-2ubuntu7.4\n  Candidate: 1.24.0-2ubuntu7.5\n  Version table:\n"
	if got := parseAptCandidate(policy); got != "1.24.0-2ubuntu7.5" {
		t.Fatalf("got %q", got)
	}
	if got := parseAptCandidate("x:\n  Candidate: (none)\n"); got != "" {
		t.Fatalf("(none) should map to empty, got %q", got)
	}
}

func TestFilterStackPackages(t *testing.T) {
	in := "nginx\tii \nnginx-common\tii \nlibnginx-mod-http-geoip:amd64\tii \nphp8.3-fpm\tii \nphp8.3\tii \n" +
		"phpmyadmin\tii \nphp8.2-mysql\trc \nopenssl\tii \nlibssl3t64:amd64\tii \nmariadb-server\tii \ncurl\tii \n"
	want := []string{"libnginx-mod-http-geoip", "libssl3t64", "nginx", "nginx-common", "openssl", "php8.3", "php8.3-fpm"}
	if got := filterStackPackages(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestScanNginxRisks(t *testing.T) {
	dir := t.TempDir()
	risky := filepath.Join(dir, "risky")
	os.WriteFile(risky, []byte(`server {
    listen 443 quic reuseport;
    # underscores_in_headers on;   (commented — must not match)
    underscores_in_headers on;
    location /media/ { alias /srv/media/; try_files $uri =404; }
}
`), 0644)
	clean := filepath.Join(dir, "clean")
	os.WriteFile(clean, []byte("server {\n    listen 80;\n    root /var/www/x;\n    location / { try_files $uri $uri/ /index.php?$query_string; }\n}\n"), 0644)

	got := scanNginxRisks([]string{risky, clean})
	cves := map[string]bool{}
	for _, f := range got {
		if f.File == clean {
			t.Fatalf("clean config flagged: %+v", f)
		}
		cves[f.CVEs] = true
	}
	for _, want := range []string{"CVE-2026-141132", "CVE-2026-125283"} {
		if !cves[want] {
			t.Errorf("missing finding %s in %+v", want, got)
		}
	}
	if len(got) != 3 { // quic, underscores, alias+try_files
		t.Errorf("want 3 findings, got %d: %+v", len(got), got)
	}
}
