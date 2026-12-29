package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddressesAndFiles(t *testing.T) {
	for in, want := range map[string]string{
		"/site?tab=cache&amp;domain=a.example":    "/site?domain=a.example&tab=cache",
		"/site?domain=a.example&amp;tab=overview": "/site?domain=a.example",
		"/sites?output=Done":                      "/sites",
		"//evil.test/x":                           "",
	} {
		if got := address(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	if fileFor("/") != "home.html" || fileFor("/site?domain=a.example&tab=cache") != "site-domain-a-example-tab-cache.html" {
		t.Error("names")
	}
	for a, want := range map[string]bool{"/logout": false, "/pma-login?db=x": false, "/files?download=x&path=%2F": false, "/files?path=%2Fa%2Fb": true,
		"/file-edit?path=%2Fa%2Fhtdocs%2Fwp-config.php": false, "/support": false, "/performance": true} {
		if wanted(a) != want {
			t.Error(a)
		}
	}
}

func TestLinksLeadToRecordedPages(t *testing.T) {
	r := &recorder{folder: "customer/", files: map[string]string{"/site?domain=a": "customer/site-domain-a.html", "/site-picture?domain=a": "customer/site-picture-domain-a.html"}, swap: strings.NewReplacer("web-1", "demo"), out: t.TempDir(), bad: map[string]string{}}
	got := string(r.page([]byte(`<head></head><script src="/assets/panel.js?v=1"></script><a href="/site?domain=a">1</a><a href="/other">2</a><iframe src="/site-picture?domain=a"></iframe><form action="/site"></form><script>window.location = rows[0].href; if(location.search===x) location.assign('/login');</script>`)))
	for _, want := range []string{`href="site-domain-a.html"`, `href="#" data-demo="1"`, `src="../assets/panel.js"`, `<iframe src="site-picture-domain-a.html">`, `action="/site"`, `demoGo(rows[0].href);`, `location.search===x`, `demoGo('/login');`, `src="../assets/demo.js"`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s is missing in %s", want, got)
		}
	}
	if !waitRe.MatchString(`<section class="health ok" aria-label="Website health" data-wait>`) || waitRe.MatchString(`<section class="health ok" aria-label="Website health">`) {
		t.Error("a page that still asks WordPress is not recognised")
	}
	r.write("a.html", []byte("web-1 at 203.0.113.9 and 5.2.2.1"))
	if b, _ := os.ReadFile(filepath.Join(r.out, "a.html")); string(b) != "demo at 203.0.113.9 and 5.2.2.1" || len(r.bad) != 0 {
		t.Error(string(b), r.bad)
	}
	if r.write("b.html", []byte("from 81.2.69.142")); len(r.bad) != 1 {
		t.Error("a real address may be published")
	}
}
