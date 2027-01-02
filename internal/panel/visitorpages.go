package panel

import (
	"html"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/DreamyMonk/hostQ/assets"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// visitorPage is what visitors see where there are no pages to show. All of these
// pages are one design, in assets/visitor-page.html.
type visitorPage struct{ class, sign, text, owner string }

var (
	pageNew = visitorPage{"new", "M17 11v12M11 17h12",
		"This website is online, but its pages have not been added yet. Please check back soon.",
		"Is this your website? Upload your files in hostQ, and they replace this page."}
	pageOff = visitorPage{"off", "M13.5 11.5v11M20.5 11.5v11",
		"This website is not available right now. Please try again later.",
		"Is this your website? Please ask your hosting provider."}
	pageNone = visitorPage{"none", "M12 17h10",
		"This address leads to this server, but there is no website for it yet.",
		"Is this your address? Add it as a website in hostQ, or check where its DNS records point."}
)

// page is complete, for one name. letters is about how long the name is.
func (p visitorPage) page(name string, letters int) string {
	return strings.NewReplacer(`class="new"`, `class="`+p.class+`"`, "SIGN", p.sign, "TEXT", p.text, "OWNER", p.owner,
		"--letters:11", "--letters:"+strconv.Itoa(letters), "example.com", html.EscapeString(name)).Replace(assets.VisitorPage)
}

var pageLineRe = regexp.MustCompile(`\n\s*`)

// inNginx is the page as Nginx sends it, without a file. Nginx reads at most 4096
// bytes of it, and a ' would end it.
func (p visitorPage) inNginx(status, name string, letters int) string {
	return "return " + status + " '" + pageLineRe.ReplaceAllString(strings.TrimSpace(p.page(name, letters)), "") + "';"
}

// asPage makes an answer a page that nobody stores.
const asPage = `        types { }
        default_type "text/html; charset=utf-8";
        add_header Cache-Control no-store always;
`

// noWebsitePath has a server block for each suspended website, and one for HTTPS to an
// address that belongs to no website. Without them, Nginx answers with the first
// website it has, which may be the one of another customer.
func (a *App) noWebsitePath() string {
	return filepath.Join(filepath.Dir(a.cfg.NginxSitesDir), "conf.d", "hostq-no-website.conf")
}

var (
	serverNameRe = regexp.MustCompile(`(?m)^\s*server_name\s+([^;]+);`)
	default443Re = regexp.MustCompile(`(?m)^\s*listen\s+(?:[^\s;]*:)?443\b[^;]*\bdefault_server\b`)
)

func (a *App) noWebsiteConf() string {
	taken := map[string]bool{} // names that a website online answers to
	on := map[string]bool{}
	https, hasDefault := false, false
	plain := []string{} // names that are online, but not over HTTPS
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(a.enabledLinkPath("x")), "*"))
	more, _ := filepath.Glob(filepath.Join(filepath.Dir(a.noWebsitePath()), "*.conf"))
	for _, path := range append(files, more...) {
		if path == a.noWebsitePath() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		on[filepath.Base(path)] = true
		https = https || listens443.Match(data)
		hasDefault = hasDefault || default443Re.Match(data)
		for _, m := range serverNameRe.FindAllStringSubmatch(string(data), -1) {
			for _, name := range strings.Fields(strings.ToLower(m[1])) {
				if !taken[name] && isServerName(name) && !listens443.Match(data) {
					plain = append(plain, name)
				}
				taken[name] = true
			}
		}
	}
	v6, tls6 := hasIPv6(), a.sslOverIPv6()
	out, noTLS := "", ""
	entries, _ := os.ReadDir(a.cfg.NginxSitesDir)
	for _, e := range entries {
		if e.IsDir() || on[e.Name()] || isSidecarName(e.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.cfg.NginxSitesDir, e.Name()))
		domain := system.FirstMatch(string(data), `hostQ managed - ([^\n]+)`)
		if err != nil || !domainRe.MatchString(domain) {
			continue
		}
		names := []string{}
		for _, m := range serverNameRe.FindAllStringSubmatch(string(data), -1) {
			for _, name := range strings.Fields(strings.ToLower(m[1])) {
				if !taken[name] && isServerName(name) {
					taken[name] = true
					names = append(names, name)
				}
			}
		}
		if len(names) == 0 {
			continue
		}
		listen, all := listenOn("80", v6), strings.Join(names, " ")
		answer := "        " + pageOff.inNginx("503", domain, len(domain)) + "\n"
		if cert := ownCertificate(string(data)); cert != nil {
			https = true
			listen += listenOn("443 ssl http2", tls6) + "    ssl_certificate " + cert[0] + ";\n    ssl_certificate_key " + cert[1] + ";\n" + tlsLines() + a.tunnelListen(true)
		} else {
			listen += a.tunnelListen(false)
			noTLS += noWebsiteServer("HTTPS", all, answer)
		}
		out += "# " + domain + " is suspended\n" + noWebsiteServer(listen, all, answer)
	}
	cert, key := filepath.Join(a.cfg.DataDir, panelCertFile), filepath.Join(a.cfg.DataDir, panelKeyFile)
	if https && !hasDefault && system.FileExists(cert) && system.FileExists(key) {
		own := "    ssl_certificate " + filepath.ToSlash(cert) + ";\n    ssl_certificate_key " + filepath.ToSlash(key) + ";\n" + tlsLines()
		listen := listenOn("443 ssl http2", tls6)
		out += "# An address without a website\n" + noWebsiteServer(strings.ReplaceAll(listen, ";", " default_server;")+own, "_", defaultAnswer(a.cfg.Addr)+"\n")
		// The browser warns first, because there is no certificate for these names.
		if len(plain) > 0 {
			noTLS += noWebsiteServer("HTTPS", strings.Join(plain, " "), "        return 302 http://$host$request_uri;\n")
		}
		if noTLS != "" {
			out += "# Websites without HTTPS\n" + strings.ReplaceAll(noTLS, "HTTPS", listen+own)
		}
	}
	if l := a.tunnelListen(false); l != "" {
		out += "# An address without a website, through the tunnel\n" + noWebsiteServer(strings.Replace(l, " ssl;", " ssl default_server;", 1), "_", defaultAnswer(a.cfg.Addr)+"\n")
	}
	if out == "" {
		return ""
	}
	return "# hostQ managed. Pages for visitors where there is no website to show.\n" + out
}

func isServerName(name string) bool { return domainRe.MatchString(strings.TrimPrefix(name, "*.")) }

func noWebsiteServer(listen, names, answer string) string {
	return "server {\n" + listen + "    server_name " + names + ";\n    access_log /var/log/nginx/hostq-default.access.log combined;\n" +
		acmeRules("        return 404;\n") + "    location / {\n" + asPage + answer + "    }\n}\n"
}

// writeNoWebsite follows a change of the websites. Whoever calls it tests and reloads
// Nginx afterwards. It reports whether the file changed.
func (a *App) writeNoWebsite() bool {
	path := a.noWebsitePath()
	if !system.FileExists(filepath.Dir(path)) {
		return false
	}
	conf := a.noWebsiteConf()
	old, err := os.ReadFile(path)
	if err == nil && string(old) == conf || err != nil && conf == "" {
		return false
	}
	if conf == "" {
		err = os.Remove(path)
	} else {
		err = system.WriteFileAtomic(path, []byte(conf), 0644)
	}
	if err != nil {
		log.Printf("the pages for addresses without a website: %v", err)
	}
	return err == nil
}

// refreshNoWebsite is for the start of the panel. Nginx must work with or without it.
func (a *App) refreshNoWebsite() {
	if !a.writeNoWebsite() {
		return
	}
	if err := testAndReloadNginx(); err != nil {
		log.Printf("the pages for addresses without a website were left out: %v", err)
		if exec.Command("nginx", "-t").Run() != nil {
			_ = os.Remove(a.noWebsitePath())
		}
	}
}
