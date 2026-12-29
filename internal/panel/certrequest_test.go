package panel

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWebsitesShowTheFolderForCertificates(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4"}
	want := "    location ^~ /.well-known/acme-challenge/ {\n        alias " + acmeDir + "/.well-known/acme-challenge/;\n"
	if s := a.renderSite(m, false, false); strings.Count(s, want) != 1 || !strings.Contains(s, "@hostq_acme {\n        try_files $uri /index.php?$query_string;\n") {
		t.Error(s)
	}
	s := a.renderSite(m, true, false)
	if strings.Count(s, want) != 2 || strings.Index(s, want) > strings.Index(s, "return 301") {
		t.Error("the address for HTTP does not show it:\n" + s)
	}
	// hostQ reads the folder of a website from the first root.
	if i := strings.Index(s, "root "); !strings.HasPrefix(s[i:], "root "+m.Root+";") {
		t.Error("another root comes first:\n" + s)
	}
	if !strings.Contains(s, "ssl_protocols TLSv1.2 TLSv1.3;") && !strings.Contains(s, "options-ssl-nginx.conf") {
		t.Error("no settings for encryption")
	}
	m.NoPHP = true
	if s := a.renderSite(m, false, false); !strings.Contains(s, "@hostq_acme {\n        try_files $uri =404;\n") {
		t.Error(s)
	}
	m.App = testNode()
	if s := a.renderSite(m, false, false); strings.Count(s, "proxy_pass http://127.0.0.1:700;") != 2 {
		t.Error("an app cannot answer for itself:\n" + s)
	}
	// Nginx refuses the same address twice.
	m.App, m.NoPHP = nil, false
	rules := filepath.Join(t.TempDir(), "acme.conf")
	put(t, rules, "location ^~ /.well-known/acme-challenge/ { root /srv; }")
	for _, own := range []string{"location ^~ /.well-known/acme-challenge/ { root /srv; }", "include " + filepath.ToSlash(rules) + ";"} {
		if err := a.saveExtraNginx("one.com", own); err != nil {
			t.Fatal(err)
		}
		if s := a.renderSite(m, false, false); strings.Contains(s, acmeDir) {
			t.Error("own rules doubled:\n" + s)
		}
	}
	if namesAcme("# include x\nlocation /a { return 200; }\ninclude fastcgi_params;") {
		t.Error("other rules are in the way")
	}
}

func TestCertificatesHoldUpNobody(t *testing.T) {
	a := siteTestApp(t)
	oldRun, oldAsk := certbotRun, acmeAnswers
	defer func() { certbotRun, acmeAnswers = oldRun, oldAsk }()
	shown, args, free := true, "", false
	acmeAnswers = func([]string) bool { return shown }
	certbotRun = func(_ context.Context, a2 ...string) ([]byte, error) {
		args, free = strings.Join(a2, " "), false
		got := make(chan bool, 1)
		go func() { a.withConfigLock(func() {}); got <- true }()
		select {
		case free = <-got:
		case <-time.After(300 * time.Millisecond):
		}
		return []byte("no"), errors.New("no")
	}
	names := []string{"one.com", "www.one.com"}
	if _, err := a.requestCert(names, "--email", "a@b.c"); err == nil || !free {
		t.Error("other changes had to wait")
	}
	for _, want := range []string{"certonly --webroot -w " + acmeDir, "--cert-name one.com", "-d one.com -d www.one.com", "--email a@b.c", "--deploy-hook systemctl reload nginx"} {
		if !strings.Contains(args, want) {
			t.Errorf("%q is missing in %s", want, args)
		}
	}
	// Here Certbot changes the settings of Nginx, so nobody else may.
	shown = false
	if _, _ = a.requestCert(names); free || !strings.HasPrefix(args, "--nginx ") {
		t.Error("changes were possible while Certbot worked on Nginx:", args)
	}
}
