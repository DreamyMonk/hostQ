package panel

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFirstBinPrefersNewNameAndFallsBack(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	if got := mysqldumpBin(); got != "mysqldump" {
		t.Fatalf("nothing installed: got %q, want the familiar name", got)
	}
	for _, step := range []struct{ install, want string }{
		{"mysqldump", "mysqldump"},       // MariaDB 10.x style names only
		{"mariadb-dump", "mariadb-dump"}, // both present: prefer the new name
	} {
		if err := os.WriteFile(filepath.Join(dir, step.install+ext), []byte("x"), 0755); err != nil {
			t.Fatal(err)
		}
		if got := mysqldumpBin(); got != step.want {
			t.Fatalf("after installing %s: got %q, want %q", step.install, got, step.want)
		}
	}
}

func TestMariaDBScriptEmbedded(t *testing.T) {
	for _, want := range []string{"cmd_upgrade", "177F4010FE56CA3336300305F1656F24C74CD1D8"} {
		if !strings.Contains(mariadbScript, want) {
			t.Fatalf("embedded script is missing %q", want)
		}
	}
}

func TestListensPublicly(t *testing.T) {
	cases := map[string]bool{
		"Listen 80\n<IfModule ssl_module>\n\tListen 443\n</IfModule>\n": true,
		"Listen 0.0.0.0:80\n":        true,
		"Listen [::]:80\n":           true,
		"\tlisten 443\n":             true,
		"Listen 127.0.0.1:8080\n":    false,
		"Listen 8080\n":              false,
		"# Listen 80\nListen 8081\n": false,
	}
	for conf, want := range cases {
		if got := listensPublicly(conf); got != want {
			t.Errorf("listensPublicly(%q) = %v, want %v", conf, got, want)
		}
	}
}

func TestApacheVhostPassesHTTPSAndClientIP(t *testing.T) {
	v := renderApacheVhost(apacheBackendAddr, "example.com", "www.example.com", "/var/www/example.com", phpSocket("8.4", ""))
	for _, want := range []string{
		"<VirtualHost 127.0.0.1:8080>",
		`SetEnvIf X-Forwarded-Proto "^https$" HTTPS=on`,
		"RemoteIPHeader X-Real-IP",
		"AllowOverride All",
		"RewriteCond %{REQUEST_FILENAME} !-f",
		"RewriteRule . /index.php [L]",
		"proxy:unix:/run/php/php8.4-fpm.sock|fcgi://localhost",
		"${APACHE_LOG_DIR}/example.com.error.log",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("vhost is missing %q", want)
		}
	}
	if strings.Contains(v, "%!") {
		t.Errorf("bad format verbs in vhost:\n%s", v)
	}
}
