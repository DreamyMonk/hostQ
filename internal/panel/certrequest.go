package panel

import (
	"context"
	"crypto/tls"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Let's Encrypt opens a file on a website before it gives a certificate. Certbot can put
// it into the settings of Nginx by itself, but then nobody else may change a website
// until it has finished, which can take minutes. So every website shows the files of one
// folder, and Certbot only writes there.

var acmeDir = "/var/lib/hostq-acme"

const acmePath = "/.well-known/acme-challenge/"

var includeRe = regexp.MustCompile(`(?m)^[^#\n]*\binclude\s+["']?([^"';\s]+)`)

// namesAcme finds rules of the operator for the same address, also in a file that they
// include. Nginx refuses two of them.
func namesAcme(rules string) bool {
	if strings.Contains(rules, "acme-challenge") {
		return true
	}
	for _, m := range includeRe.FindAllStringSubmatch(rules, -1) {
		path := m[1]
		if !filepath.IsAbs(path) {
			path = "/etc/nginx/" + path
		}
		files, _ := filepath.Glob(path)
		for _, f := range files {
			if data, _ := os.ReadFile(f); strings.Contains(string(data), "acme-challenge") {
				return true
			}
		}
	}
	return false
}

// tlsLines are what Certbot's settings for Nginx say. That file is only there when
// Certbot has changed Nginx itself once.
func tlsLines() string {
	lines := ""
	if system.FileExists("/etc/letsencrypt/options-ssl-nginx.conf") {
		lines = "    include /etc/letsencrypt/options-ssl-nginx.conf;\n"
		if system.FileExists("/etc/letsencrypt/ssl-dhparams.pem") {
			lines += "    ssl_dhparam /etc/letsencrypt/ssl-dhparams.pem;\n"
		}
		return lines
	}
	return `    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_ciphers ECDHE-ECDSA-AES128-GCM-SHA256:ECDHE-RSA-AES128-GCM-SHA256:ECDHE-ECDSA-AES256-GCM-SHA384:ECDHE-RSA-AES256-GCM-SHA384:ECDHE-ECDSA-CHACHA20-POLY1305:ECDHE-RSA-CHACHA20-POLY1305;
    ssl_prefer_server_ciphers off;
    ssl_session_cache shared:hostq_tls:10m;
    ssl_session_timeout 1d;
    ssl_session_tickets off;
`
}

// acmeRules are for a server block. A file that is not there is looked for where the
// website would have it, because some websites get certificates in their own way. It says
// alias and not root: hostQ, also an older one, reads the folder of a website from the
// first root in the file.
func acmeRules(otherwise string) string {
	return `    location ^~ ` + acmePath + ` {
        alias ` + acmeDir + acmePath + `;
        default_type text/plain;
        auth_basic off;
        allow all;
        open_file_cache off;
        log_not_found off;
        error_page 403 404 = @hostq_acme;
    }
    location @hostq_acme {
` + otherwise + `    }
`
}

// toHTTPS is a server block that sends visitors to HTTPS. Let's Encrypt gets its answer
// without that.
func toHTTPS(listen, names string) string {
	return "server {\n" + listen + "    server_name " + names + ";\n" + acmeRules("        return 301 https://$host$request_uri;\n") +
		"    location / { return 301 https://$host$request_uri; }\n}\n"
}

func ensureAcmeDir() error {
	dir := filepath.Join(onServer(acmeDir), filepath.FromSlash(acmePath))
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	for _, d := range []string{dir, filepath.Dir(dir), onServer(acmeDir)} { // Nginx has to get in
		if err := os.Chmod(d, 0755); err != nil {
			return err
		}
	}
	distro.Relabel(onServer(acmeDir))
	return nil
}

// acmeAnswers puts a file there and asks this server's Nginx for it by every name.
var acmeAnswers = func(names []string) bool {
	if err := ensureAcmeDir(); err != nil {
		log.Printf("folder for certificates: %v", err)
		return false
	}
	name, want := "hostq-"+randomToken(), randomToken()
	file := filepath.Join(acmeDir, filepath.FromSlash(acmePath), name)
	if err := os.WriteFile(file, []byte(want), 0644); err != nil {
		return false
	}
	defer os.Remove(file)
	_ = os.Chmod(file, 0644)
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			_, port, _ := net.SplitHostPort(addr)
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", "127.0.0.1:"+port)
		},
		// Nginx is on this machine, and there may be no certificate yet.
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
		DisableKeepAlives: true,
	}}
	for _, host := range names {
		resp, err := client.Get("http://" + host + acmePath + name)
		if err != nil {
			return false
		}
		got, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || string(got) != want {
			return false
		}
	}
	return true
}

// requestCert asks for a certificate. The caller does not hold lockConfig. Only when the
// website cannot show the folder, because of the operator's own rules, does Certbot
// change Nginx itself, and everything else waits.
func (a *App) requestCert(names []string, args ...string) (out string, err error) {
	args = append([]string{"--cert-name", names[0], "--agree-tos"}, args...)
	for _, name := range names {
		args = append(args, "-d", name)
	}
	if acmeAnswers(names) {
		// Nginx reads a renewed certificate only when it is told to.
		return runCertbot(append([]string{"certonly", "--webroot", "-w", acmeDir, "--deploy-hook", "systemctl reload nginx"}, args...)...)
	}
	a.withConfigLock(func() { out, err = runCertbot(append([]string{"--nginx"}, args...)...) })
	return out, err
}

// showsAcme brings a website that has older settings up to date, so that it shows the
// folder. The caller holds lockConfig.
func (a *App) showsAcme(domain string) {
	site, ok := a.findSite(domain)
	if !ok || !site.Enabled {
		return
	}
	data, err := os.ReadFile(filepath.Join(a.cfg.NginxSitesDir, domain))
	if err != nil || strings.Contains(string(data), "alias "+acmeDir) {
		return
	}
	if err := a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion); err != nil {
		log.Printf("%s: %v", domain, system.Shorten(err.Error(), 300))
	}
}
