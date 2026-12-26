package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// panelHostState tracks what hostname the panel is currently bound to via the
// auto-managed nginx proxy vhost. Persisted at /etc/hostq/panel-host.json so
// the Account page can show the current setting and certbot status across
// restarts.
type PanelHostState struct {
	Hostname string `json:"hostname"`
	SSL      bool   `json:"ssl"`
	Email    string `json:"email"`
	Updated  string `json:"updated"`
}

const (
	panelVhostPath     = "/etc/nginx/sites-available/hostq-panel"
	panelVhostLink     = "/etc/nginx/sites-enabled/hostq-panel"
	panelHostStateFile = "panel-host.json"
)

func (a *App) loadPanelHostState() PanelHostState {
	var s PanelHostState
	data, err := os.ReadFile(filepath.Join(a.cfg.DataDir, panelHostStateFile))
	if err != nil {
		return s
	}
	_ = json.Unmarshal(data, &s)
	return s
}

func (a *App) savePanelHostState(s PanelHostState) error {
	if err := os.MkdirAll(a.cfg.DataDir, 0700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(s, "", "  ")
	return writeFileAtomic(filepath.Join(a.cfg.DataDir, panelHostStateFile), data, 0600)
}

// panelProxyVhost renders the nginx vhost that proxies <hostname> to the
// panel on 127.0.0.1:8090. With a Let's Encrypt certificate for the hostname it
// holds a port 80 → 443 redirect and an HTTPS server block, otherwise HTTP only.
//
// /phpmyadmin/ goes to the panel as well (see pmaProxy). Served here directly,
// its PHP, which runs as the same user as every website, would be sent the
// administrator's session cookie.
//
// Anything certbot --nginx added is overwritten on purpose: the panel writes the
// file in its own shape every time the setup is touched.
func (a *App) panelProxyVhost(hostname string, hasSSL, ssl6 bool) string {
	_, port, err := net.SplitHostPort(a.cfg.Addr)
	if err != nil {
		port = "8090"
	}
	body := fmt.Sprintf(`    access_log /var/log/nginx/hostq-panel.access.log combined;

    client_max_body_size 512m;

    location / {
        # Checked, because the port is free for a moment while the panel starts
        # again: a website could take it and get the passwords.
        proxy_pass https://127.0.0.1:%s;
        proxy_ssl_verify on;
        proxy_ssl_name localhost;
        proxy_ssl_trusted_certificate %s; # %s
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header %s %s;
        proxy_read_timeout 600s;
        proxy_send_timeout 600s;
        proxy_buffering off;
    }
`, port, filepath.Join(a.cfg.DataDir, panelCertFile), a.panelPrint(), proxyHeader, a.proxyProof())

	var content string
	if hasSSL {
		sslIncludes := ""
		if _, err := os.Stat("/etc/letsencrypt/options-ssl-nginx.conf"); err == nil {
			sslIncludes += "    include /etc/letsencrypt/options-ssl-nginx.conf;\n"
		}
		if _, err := os.Stat("/etc/letsencrypt/ssl-dhparams.pem"); err == nil {
			sslIncludes += "    ssl_dhparam /etc/letsencrypt/ssl-dhparams.pem;\n"
		}
		content = fmt.Sprintf(`# hostQ panel proxy — auto-managed. Bind the panel UI to %s
server {
%s    server_name %s;
    return 301 https://$host$request_uri;
}
server {
%s    server_name %s;
    ssl_certificate /etc/letsencrypt/live/%s/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/%s/privkey.pem;
%s%s}
`, hostname, listenOn("80", hasIPv6()), hostname, listenOn("443 ssl http2", ssl6), hostname, hostname, hostname, sslIncludes, body)
	} else {
		content = fmt.Sprintf(`# hostQ panel proxy — auto-managed. Bind the panel UI to %s
server {
%s    server_name %s;
%s}
`, hostname, listenOn("80", hasIPv6()), hostname, body)
	}
	return content
}

// panelPrint is the fingerprint of the certificate on the panel's own port. Nginx
// has to load it again when it changes.
func (a *App) panelPrint() string {
	data, err := os.ReadFile(filepath.Join(a.cfg.DataDir, panelCertFile))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// applyPanelVhost publishes the panel's own address. A version that Nginx
// refuses is taken back: left in place, it would block every website's changes.
func (a *App) applyPanelVhost(hostname string, ssl bool) error {
	if !domainRe.MatchString(hostname) {
		return fmt.Errorf("invalid hostname")
	}
	if _, err := (&panelCert{dir: a.cfg.DataDir}).get(nil); err != nil {
		return err
	}
	old, readErr := os.ReadFile(panelVhostPath)
	linked := pathTaken(panelVhostLink)
	if err := writeFileAtomic(panelVhostPath, []byte(a.panelProxyVhost(hostname, ssl, a.sslOverIPv6(filepath.Base(panelVhostPath)))), confMode); err != nil {
		return err
	}
	var err error
	if !linked {
		err = os.Symlink(panelVhostPath, panelVhostLink)
	}
	if err == nil {
		err = testAndReloadNginx()
	}
	if err != nil {
		if readErr == nil {
			_ = writeFileAtomic(panelVhostPath, old, confMode)
		} else {
			_ = os.Remove(panelVhostPath)
		}
		if !linked {
			_ = os.Remove(panelVhostLink)
		}
	}
	return err
}

// refreshPanelVhost rewrites the panel's vhost of older releases: before v0.20.0
// it gave phpMyAdmin the session cookie, and before v0.23.0 it had no proof for
// checkProxy and Nginx did not check that it talks to the panel.
func (a *App) refreshPanelVhost() {
	s := a.loadPanelHostState()
	conf, err := os.ReadFile(panelVhostPath)
	if err != nil || s.Hostname == "" || strings.Contains(string(conf), a.proxyProof()) && a.panelPrint() != "" && strings.Contains(string(conf), a.panelPrint()) && !strings.Contains(string(conf), "hostq-pma.conf") {
		return
	}
	a.withConfigLock(func() { err = a.applyPanelVhost(s.Hostname, a.certExists(s.Hostname)) })
	if err != nil {
		log.Printf("the panel's Nginx settings could not be renewed: %v", err)
	}
}

// setupPanelHostname writes the vhost, optionally runs certbot for SSL, and
// persists the result. Errors are returned as the message so the caller can
// surface them via the toast on /account.
func (a *App) setupPanelHostname(hostname, email string, withSSL bool) (string, error) {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	hostname = strings.TrimPrefix(hostname, "www.")
	if !domainRe.MatchString(hostname) {
		return "Invalid hostname", fmt.Errorf("bad hostname")
	}
	if owner := a.nameOwner(hostname, ""); owner != "" && owner != "the control panel" {
		return "Failed: " + hostname + " already belongs to " + owner + ". Use another name, such as panel." + hostname, fmt.Errorf("name in use")
	}
	if err := a.applyPanelVhost(hostname, a.certExists(hostname)); err != nil {
		return "Failed: Nginx did not accept the address: " + err.Error(), err
	}
	state := PanelHostState{Hostname: hostname, SSL: false, Email: email, Updated: time.Now().Format(time.RFC3339)}
	if withSSL {
		if email == "" || !strings.Contains(email, "@") {
			_ = a.savePanelHostState(state)
			return "Panel hostname set, but SSL needs a valid admin email — re-run with one filled in. HTTP works at http://" + hostname + "/ now.", nil
		}
		out, err := runCertbot("--nginx", "--cert-name", hostname, "-d", hostname, "-m", email, "--agree-tos", "--redirect")
		if err != nil {
			_ = a.savePanelHostState(state)
			a.audit("panel.host-ssl", "failure", hostname)
			ips, _ := net.LookupHost(hostname)
			reason, steps := explainCertbot(hostname, out, describeDNS(hostname, ips, publicIPs()))
			return "The hostname works, but only without encryption, because the certificate failed. Keep using https://your-server-ip:port until this is fixed. " + reason + " " + strings.Join(steps, " "), err
		}
		// Write the vhost in our own shape again, over certbot's edits.
		if err := a.applyPanelVhost(hostname, true); err != nil {
			return "Failed: the certificate was issued, but Nginx did not accept it: " + err.Error(), err
		}
		state.SSL = true
		_ = a.savePanelHostState(state)
		a.audit("panel.host-ssl", "success", hostname)
		return "Panel hostname ready at https://" + hostname + "/ — HTTPS is on.", nil
	}
	_ = a.savePanelHostState(state)
	a.audit("panel.host-set", "success", hostname)
	return "Panel hostname ready at http://" + hostname + "/", nil
}

// removePanelHostname undoes everything setupPanelHostname did. The Let's
// Encrypt cert (if any) is kept on disk — operators can certbot delete it
// manually if they really want it gone.
func (a *App) removePanelHostname() (string, error) {
	_ = os.Remove(panelVhostLink)
	_ = os.Remove(panelVhostPath)
	_ = os.Remove(filepath.Join(a.cfg.DataDir, panelHostStateFile))
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		return "nginx -t failed after removal: " + tail(string(out), 240), err
	}
	_ = exec.Command("systemctl", "reload", "nginx").Run()
	a.audit("panel.host-remove", "success", "")
	_, port, _ := net.SplitHostPort(a.cfg.Addr)
	return "Panel hostname removed. The panel is now at https://your-server-ip:" + port + ".", nil
}

func (a *App) account(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.accountAction(w, r)
		return
	}
	acc, _ := a.readAccount()
	_, port, _ := net.SplitHostPort(a.cfg.Addr)
	key, link := twoStep.waiting(time.Now()), ""
	if key != "" && acc != nil {
		link = totpLink(acc.Username, r.Host, key)
	}
	a.render(w, "account", map[string]any{
		"StepKey":   groupKey(key),
		"StepLink":  template.URL(link), // otpauth: opens the app on a phone
		"Port":      port,
		"Title":     "Account & Access",
		"Account":   acc,
		"Output":    r.URL.Query().Get("output"),
		"PanelHost": a.loadPanelHostState(),
		"Allowlist": a.loadAdminAllowlist(),
		"ClientIP":  clientIP(r),
	})
}

func (a *App) accountAction(w http.ResponseWriter, r *http.Request) {
	output := ""
	switch r.FormValue("action") {
	case "panel-host-set":
		var msg string
		var err error
		a.withConfigLock(func() {
			msg, err = a.setupPanelHostname(
				r.FormValue("hostname"),
				strings.TrimSpace(r.FormValue("email")),
				r.FormValue("ssl") == "1",
			)
		})
		if err != nil {
			w.Header().Set(resultHeader, "failed")
		}
		http.Redirect(w, r, "/account?output="+queryEscape(msg), http.StatusSeeOther)
		return
	case "panel-host-remove":
		var msg string
		a.withConfigLock(func() { msg, _ = a.removePanelHostname() })
		http.Redirect(w, r, "/account?output="+queryEscape(msg), http.StatusSeeOther)
		return
	case "2fa-start", "2fa-confirm", "2fa-off":
		msg := a.twoStepAction(w, r)
		if strings.HasPrefix(msg, "Failed") {
			w.Header().Set(resultHeader, "failed")
		}
		http.Redirect(w, r, "/account?output="+queryEscape(msg), http.StatusSeeOther)
		return
	case "allow-add", "allow-remove", "allow-toggle":
		msg := a.allowlistAction(r)
		http.Redirect(w, r, "/account?output="+queryEscape(msg), http.StatusSeeOther)
		return
	}
	acc, err := a.readAccount()
	if err != nil {
		http.Redirect(w, r, "/account?output="+queryEscape("Cannot load account"), http.StatusSeeOther)
		return
	}
	current := r.FormValue("current")
	next := r.FormValue("next")
	confirm := r.FormValue("confirm")
	if len(next) < 10 || len(next) > 72 {
		output = "Use a password with 10 to 72 characters."
	} else if next != confirm {
		output = "New password and confirmation do not match."
	} else if bcrypt.CompareHashAndPassword([]byte(acc.PasswordHash), []byte(current)) != nil {
		output = "Current password is incorrect."
		a.audit("account.changepw", "failure", acc.Username)
	} else {
		hash, err := bcrypt.GenerateFromPassword([]byte(next), 12)
		if err == nil {
			acc.PasswordHash = string(hash)
			if err := a.saveAccount(acc); err == nil {
				// Other browsers are signed out; this one gets a new session.
				c := a.sessionCookie(acc.Username)
				c.Secure = isHTTPS(r)
				http.SetCookie(w, c)
				output = "Password updated. Every other browser is signed out."
				a.audit("account.changepw", "success", acc.Username)
			} else {
				output = "Failed to write: " + err.Error()
			}
		} else {
			output = "Hash failed: " + err.Error()
		}
	}
	http.Redirect(w, r, "/account?output="+queryEscape(output), http.StatusSeeOther)
}

func (a *App) auditLog(w http.ResponseWriter, r *http.Request) {
	data, _ := os.ReadFile(filepath.Join(a.cfg.DataDir, "audit.log"))
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	entries := []AuditEntry{}
	// Read latest 200 entries, newest first
	start := 0
	if len(lines) > 200 {
		start = len(lines) - 200
	}
	for i := len(lines) - 1; i >= start; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		var row map[string]string
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			continue
		}
		entries = append(entries, AuditEntry{
			Timestamp: row["ts"], Action: row["action"],
			Status: row["status"], Target: row["target"],
		})
	}
	a.render(w, "audit", map[string]any{"Title": "Activity Log", "Entries": entries})
}
