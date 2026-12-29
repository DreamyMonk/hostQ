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
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/system"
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
		"SSLResult":    certs.ResultFor(site),
		"NeedEmail":    !letsEncryptAccount(),
		"Prefill":      site,
	})
}

// certbotMu keeps two certificate requests from running at once; Certbot
// refuses the second one.
var certbotMu sync.Mutex

// certbotWait: somebody waits for a new certificate. A renewal can be for all websites,
// and nobody waits for it.
func certbotWait(args []string) time.Duration {
	if len(args) > 0 && args[0] == "renew" {
		return 10 * time.Minute
	}
	return 3 * time.Minute
}

// certbotRun starts Certbot; tests replace it.
var certbotRun = func(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "certbot", args...).CombinedOutput()
}

func runCertbot(args ...string) (string, error) {
	certbotMu.Lock()
	defer certbotMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), certbotWait(args))
	defer cancel()
	out, err := certbotRun(ctx, append(args, "--non-interactive")...)
	if ctx.Err() != nil {
		return string(out) + "\nCertbot was stopped, because it did not finish in time.", ctx.Err()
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
	res := certs.Result{Domain: domain}
	switch {
	case action == "issue" && domain != "":
		lookup := a.lookUpNames(domain)
		res = a.issueCert(domain, strings.TrimSpace(r.FormValue("email")), lookup)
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
	certs.SetResult(res)
	http.Redirect(w, r, back, http.StatusSeeOther)
}

// lookUpNames asks for the addresses of a website, and gives a function with the answers
// for issueCert. A name service that is slow then holds up nobody else.
func (a *App) lookUpNames(domain string) func(string) ([]string, error) {
	type answer struct {
		ips []string
		err error
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	known := map[string]answer{}
	for _, name := range append([]string{domain, "www." + domain}, a.loadAliases(domain)...) {
		wg.Add(1)
		go func(name string) {
			defer wg.Done()
			ips, err := net.LookupHost(name)
			mu.Lock()
			defer mu.Unlock()
			known[name] = answer{ips, err}
		}(name)
	}
	wg.Wait()
	return func(name string) ([]string, error) {
		if got, ok := known[name]; ok {
			return got.ips, got.err
		}
		return net.LookupHost(name) // added a moment ago
	}
}

// issueCert requests a certificate and installs it in Nginx. Problems that are
// certain to make Let's Encrypt refuse are caught first, because every refusal
// counts towards its limit of five an hour. The caller does not hold lockConfig: other
// changes go on while Let's Encrypt looks at the website.
func (a *App) issueCert(domain, email string, lookup func(string) ([]string, error)) certs.Result {
	res := certs.Result{Domain: domain, Title: "The certificate was not issued"}
	if _, err := exec.LookPath("certbot"); err != nil {
		res.Reason = "Certbot is not installed on this server."
		res.Steps = []string{"Install Certbot on the Services page, then try again."}
		return res
	}
	args := []string{"--renew-with-new-domains"}
	if email != "" {
		args = append(args, "--email", email)
	} else if !letsEncryptAccount() {
		res.Reason = "Let's Encrypt needs an email address the first time."
		res.Steps = []string{"Fill in the email field and click Install SSL again. It is only used for certificate warnings."}
		return res
	}
	ips, err := lookup(domain)
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
		res.Reason, res.Steps = certs.Explain(domain, "NXDOMAIN", "")
		return res
	}
	repair := ""
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		repair = a.removeBrokenNginxSSL(domain)
		a.showsAcme(domain)
	})
	names := certs.Hostnames(domain, a.loadAliases(domain), lookup)
	out, err := a.requestCert(names, args...)
	res.Log = repair + out
	if err != nil {
		res.Reason, res.Steps = certs.Explain(domain, out, certs.DescribeDNS(domain, ips, certs.PublicIPs()))
		return res
	}
	gone := false
	a.withConfigLock(func() {
		a.cache.invalidate("sites", "certs")
		m, ok := a.siteMetaOf(domain) // as it is now: others could change it meanwhile
		if gone = !ok; ok {
			err = a.applySite(m, true, false)
		}
	})
	if gone {
		res.Reason = "The website was deleted meanwhile."
		return res
	}
	if err != nil {
		res.Title, res.Log = "The certificate is there, but the website does not use it", res.Log+"\n"+err.Error()
		res.Reason = "Nginx did not accept the new settings of the website."
		res.Steps = []string{"Open Site Doctor of the website, then click Install SSL again. The certificate is kept."}
		return res
	}
	res.OK = true
	res.Title = "SSL is active"
	res.Reason = "The certificate covers " + strings.Join(names, ", ") + " and renews itself."
	return res
}

func renewCert(domain string) certs.Result {
	res := certs.Result{Domain: domain, Title: "The certificate was not renewed"}
	// Without a terminal Certbot first waits up to eight minutes.
	args := []string{"renew", "--no-random-sleep-on-renew"}
	if domain != "" {
		args = append(args, "--cert-name", domain)
	}
	out, err := runCertbot(args...)
	res.Log = out
	if err != nil {
		res.Reason, res.Steps = certs.Explain(domain, out, "")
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

func (a *App) certExists(domain string) bool {
	_, certErr := os.Stat(filepath.Join("/etc/letsencrypt/live", domain, "fullchain.pem"))
	_, keyErr := os.Stat(filepath.Join("/etc/letsencrypt/live", domain, "privkey.pem"))
	return certErr == nil && keyErr == nil
}

// ownCertificate returns the certificate and key a configuration names, when
// both are there: a bought certificate, one from Cloudflare, or one that Certbot
// saved under another name.
func ownCertificate(conf string) []string {
	files := []string{"", ""}
	for _, m := range certs.LineRe.FindAllStringSubmatch(conf, -1) {
		i := 0
		if m[1] != "" {
			i = 1
		}
		if files[i] == "" && system.FileExists(m[2]) {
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
	if cert, key = a.movedCert(domain); !a.certExists(domain) && system.FileExists(cert) && system.FileExists(key) {
		return cert, key
	}
	live := "/etc/letsencrypt/live/" + domain
	return live + "/fullchain.pem", live + "/privkey.pem"
}

func (a *App) hasCert(domain string) bool {
	cert, key := a.siteCert(domain)
	return system.FileExists(cert) && system.FileExists(key)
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
	_ = system.CopyFile(configPath, backupPath)
	a.writeNginxSite(site.Domain, site.Root, site.Cache, site.PHPVersion)
	return fmt.Sprintf("Removed stale SSL references from %s. Backup: %s\n", configPath, backupPath)
}

func (a *App) listCertificates() []CertInfo {
	if v, ok := a.cache.get("certs"); ok {
		return v.([]CertInfo)
	}
	out, _ := exec.Command("certbot", "certificates").CombinedOutput()
	list := []CertInfo{}
	for _, block := range strings.Split(string(out), "Certificate Name:") {
		block = strings.TrimSpace(block)
		if block == "" || strings.HasPrefix(block, "Saving debug log") {
			continue
		}
		name := strings.Fields(block)
		if len(name) == 0 {
			continue
		}
		expiry := strings.TrimSpace(system.FirstMatch(block, `Expiry Date:\s*([^\n(]+)`))
		days := certs.DaysLeft(block, expiry)
		status := certs.Status(days)
		list = append(list, CertInfo{Domain: name[0], Expiry: expiry, Days: days, Status: status})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Domain < list[j].Domain })
	a.cache.set("certs", list, 15*time.Second)
	return list
}
