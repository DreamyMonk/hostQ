package panel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func (a *App) ssl(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.sslAction(w, r)
		return
	}
	site := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("site")))
	a.render(w, "ssl", map[string]any{
		"Title":        "SSL/TLS Certificates",
		"Certificates": a.listCertificates(),
		"Sites":        a.listSites(),
		"SSLResult":    sslResultFor(site),
		"NeedEmail":    !letsEncryptAccount(),
		"Prefill":      site,
	})
}

// certbotMu keeps two certificate requests from running at once; Certbot
// refuses the second one.
var certbotMu sync.Mutex

func runCertbot(args ...string) (string, error) {
	certbotMu.Lock()
	defer certbotMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "certbot", append(args, "--non-interactive")...).CombinedOutput()
	if ctx.Err() != nil {
		return string(out) + "\nCertbot was stopped after 10 minutes without an answer.", ctx.Err()
	}
	return string(out), err
}

func (a *App) sslAction(w http.ResponseWriter, r *http.Request) {
	domain := strings.ToLower(strings.TrimSpace(r.FormValue("domain")))
	action := r.FormValue("action")
	// Requests from a site's own SSL tab go back to that tab.
	back := "/ssl?site=" + queryEscape(domain)
	if site := r.FormValue("from"); site != "" && domainRe.MatchString(site) {
		back = "/site?domain=" + site + "&tab=ssl"
	}
	if domain != "" && !domainRe.MatchString(domain) {
		w.Header().Set(resultHeader, "failed")
		http.Redirect(w, r, "/ssl?output="+queryEscape("Invalid domain name: "+domain), http.StatusSeeOther)
		return
	}
	res := SSLResult{Domain: domain}
	switch {
	case action == "issue" && domain != "":
		a.withConfigLock(func() { res = a.issueCert(domain, strings.TrimSpace(r.FormValue("email"))) })
	case action == "renew":
		res = renewCert(domain)
	case action == "delete" && domain != "":
		a.withConfigLock(func() { res = a.deleteCert(domain) })
	default:
		http.Redirect(w, r, back, http.StatusSeeOther)
		return
	}
	status := "success"
	if !res.OK {
		status = "failure"
		w.Header().Set(resultHeader, "failed")
	}
	a.audit("ssl."+action, status, domain)
	a.cache.invalidate("certs", "sites")
	setSSLResult(res)
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// issueCert requests a certificate and installs it in Nginx. Problems that are
// certain to make Let's Encrypt refuse are caught first, because every refusal
// counts towards its limit of five an hour.
func (a *App) issueCert(domain, email string) SSLResult {
	res := SSLResult{Domain: domain, Title: "The certificate was not issued"}
	if _, err := exec.LookPath("certbot"); err != nil {
		res.Reason = "Certbot is not installed on this server."
		res.Steps = []string{"Install Certbot on the Services page, then try again."}
		return res
	}
	args := []string{"--nginx", "--cert-name", domain, "--renew-with-new-domains", "--agree-tos"}
	if email != "" {
		args = append(args, "--email", email)
	} else if !letsEncryptAccount() {
		res.Reason = "Let's Encrypt needs an email address the first time."
		res.Steps = []string{"Fill in the email field and click Install SSL again. It is only used for certificate warnings."}
		return res
	}
	ips, err := net.LookupHost(domain)
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		res.Reason, res.Steps = explainCertbot(domain, "NXDOMAIN", "")
		return res
	}
	a.cache.invalidate("sites")
	repair := a.removeBrokenNginxSSL(domain)
	names := certHostnames(domain, a.loadAliases(domain), net.LookupHost)
	for _, name := range names {
		args = append(args, "-d", name)
	}
	out, err := runCertbot(args...)
	res.Log = repair + out
	if err != nil {
		res.Reason, res.Steps = explainCertbot(domain, out, describeDNS(domain, ips, publicIPs()))
		return res
	}
	res.OK = true
	// Certbot edited the configuration. Write hostQ's own version of it, which
	// has the same certificate and everything else a website needs.
	a.cache.invalidate("sites", "certs")
	if m, ok := a.siteMetaOf(domain); ok {
		if err := a.applySite(m, true, false); err != nil {
			res.Log += "\nhostQ kept Certbot's version of the configuration: " + err.Error()
		}
	}
	res.Title = "SSL is active"
	res.Reason = "The certificate covers " + strings.Join(names, ", ") + " and renews itself."
	return res
}

func renewCert(domain string) SSLResult {
	res := SSLResult{Domain: domain, Title: "The certificate was not renewed"}
	// Without a terminal Certbot first waits up to eight minutes.
	args := []string{"renew", "--no-random-sleep-on-renew"}
	if domain != "" {
		args = append(args, "--cert-name", domain)
	}
	out, err := runCertbot(args...)
	res.Log = out
	if err != nil {
		res.Reason, res.Steps = explainCertbot(domain, out, "")
		return res
	}
	res.OK = true
	low := strings.ToLower(out)
	switch {
	case strings.Contains(low, "no renewals were attempted"), strings.Contains(low, "not yet due"), strings.Contains(low, "not due for renewal"):
		res.Title = "Nothing to renew yet"
		res.Reason = "Certificates renew by themselves in their last 30 days."
	default:
		res.Title = "Certificate renewed"
		res.Reason = "The new certificate is in use."
	}
	return res
}

// letsEncryptAccount reports whether Certbot has registered before, in which
// case it no longer needs an email address.
func letsEncryptAccount() bool {
	found, _ := filepath.Glob("/etc/letsencrypt/accounts/acme-v02.api.letsencrypt.org/directory/*/regr.json")
	return len(found) > 0
}

// certHostnames lists the names one certificate should cover: the domain, plus
// its www name and aliases when their DNS points at the same server. Nginx
// serves all of them over HTTPS, so any name left out shows visitors a
// certificate warning; but one name without working DNS would make Let's
// Encrypt refuse the whole request.
func certHostnames(domain string, aliases []string, lookup func(string) ([]string, error)) []string {
	names := []string{domain}
	main, err := lookup(domain)
	if err != nil {
		return names
	}
	same := map[string]bool{}
	for _, ip := range main {
		same[ip] = true
	}
	seen := map[string]bool{domain: true}
	for _, name := range append([]string{"www." + domain}, aliases...) {
		if seen[name] {
			continue
		}
		seen[name] = true
		ips, err := lookup(name)
		if err != nil {
			continue
		}
		for _, ip := range ips {
			if same[ip] {
				names = append(names, name)
				break
			}
		}
	}
	return names
}

func (a *App) certExists(domain string) bool {
	_, certErr := os.Stat(filepath.Join("/etc/letsencrypt/live", domain, "fullchain.pem"))
	_, keyErr := os.Stat(filepath.Join("/etc/letsencrypt/live", domain, "privkey.pem"))
	return certErr == nil && keyErr == nil
}

var certLineRe = regexp.MustCompile(`(?m)^\s*ssl_certificate(_key)?\s+"?([^;"\s]+)"?\s*;`)

// ownCertificate returns the certificate and key a configuration names, when
// both are there: a bought certificate, one from Cloudflare, or one that Certbot
// saved under another name.
func ownCertificate(conf string) []string {
	files := []string{"", ""}
	for _, m := range certLineRe.FindAllStringSubmatch(conf, -1) {
		i := 0
		if m[1] != "" {
			i = 1
		}
		if files[i] == "" && fileExists(m[2]) {
			files[i] = m[2]
		}
	}
	if files[0] == "" || files[1] == "" {
		return nil
	}
	return files
}

// siteCert returns the files a website's HTTPS uses. The certificate hostQ
// issued comes first, then the one its configuration already has.
func (a *App) siteCert(domain string) (cert, key string) {
	if !a.certExists(domain) {
		if data, err := os.ReadFile(filepath.Join(a.cfg.NginxSitesDir, domain)); err == nil {
			if own := ownCertificate(string(data)); own != nil {
				return own[0], own[1]
			}
		}
	}
	live := "/etc/letsencrypt/live/" + domain
	return live + "/fullchain.pem", live + "/privkey.pem"
}

func (a *App) hasCert(domain string) bool {
	cert, key := a.siteCert(domain)
	return fileExists(cert) && fileExists(key)
}

func (a *App) removeBrokenNginxSSL(domain string) string {
	if a.hasCert(domain) {
		return ""
	}
	site, ok := a.findSite(domain)
	if !ok {
		return ""
	}
	configPath := filepath.Join(a.cfg.NginxSitesDir, domain)
	data, err := os.ReadFile(configPath)
	if err != nil || !strings.Contains(string(data), "/etc/letsencrypt/live/") {
		return ""
	}
	backupPath := fmt.Sprintf("%s.broken-ssl-%d.bak", configPath, time.Now().Unix())
	_ = copyFile(configPath, backupPath)
	a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion)
	return fmt.Sprintf("Removed stale SSL references from %s. Backup: %s\n", configPath, backupPath)
}

func (a *App) listCertificates() []CertInfo {
	if v, ok := a.cache.get("certs"); ok {
		return v.([]CertInfo)
	}
	out, _ := exec.Command("certbot", "certificates").CombinedOutput()
	certs := []CertInfo{}
	for _, block := range strings.Split(string(out), "Certificate Name:") {
		block = strings.TrimSpace(block)
		if block == "" || strings.HasPrefix(block, "Saving debug log") {
			continue
		}
		name := strings.Fields(block)
		if len(name) == 0 {
			continue
		}
		expiry := strings.TrimSpace(firstMatch(block, `Expiry Date:\s*([^\n(]+)`))
		days := daysLeftFromCertbot(block, expiry)
		status := certStatus(days)
		certs = append(certs, CertInfo{Domain: name[0], Expiry: expiry, Days: days, Status: status})
	}
	sort.Slice(certs, func(i, j int) bool { return certs[i].Domain < certs[j].Domain })
	a.cache.set("certs", certs, 15*time.Second)
	return certs
}

func daysLeftFromCertbot(block, expiry string) int {
	if match := regexp.MustCompile(`(?i)\((?:VALID:\s*)?(\d+)\s+days?\)`).FindStringSubmatch(block); len(match) > 1 {
		days, _ := strconv.Atoi(match[1])
		return days
	}
	match := regexp.MustCompile(`(\d{4}-\d{2}-\d{2})(?:\s+(\d{2}:\d{2}:\d{2}))?`).FindStringSubmatch(expiry)
	if len(match) < 2 {
		return 0
	}
	stamp := match[1] + "T23:59:59Z"
	if len(match) > 2 && match[2] != "" {
		stamp = match[1] + "T" + match[2] + "Z"
	}
	expiresAt, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return 0
	}
	days := int(time.Until(expiresAt).Hours() / 24)
	if time.Until(expiresAt) > 0 && time.Until(expiresAt).Hours() > float64(days*24) {
		days++
	}
	if days < 0 {
		return 0
	}
	return days
}

func certStatus(days int) string {
	if days < 7 {
		return "critical"
	}
	if days < 30 {
		return "expiring"
	}
	return "valid"
}
