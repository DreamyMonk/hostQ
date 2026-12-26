package panel

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAdvertsGetStoredPages(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4", Cache: true}
	was := staticZipPath
	defer func() { staticZipPath = was }()
	staticZipPath = filepath.Join(t.TempDir(), "zone.conf")
	if s := a.renderSite(m, false, false); strings.Contains(s, "$hostq_page") {
		t.Error("used before Nginx knows it")
	}
	put(t, staticZipPath, strings.Replace(staticZipConf, advertMaps, "", 1)) // of v0.20
	if s := a.renderSite(m, false, false); strings.Contains(s, "$hostq_page") {
		t.Error("used with the shared file of an older release")
	}
	put(t, staticZipPath, staticZipConf)
	s := a.renderSite(m, false, false)
	for _, want := range []string{`"$scheme$request_method$host$hostq_page$hostq_zipped";`, "fastcgi_param REQUEST_URI $hostq_page;", "fastcgi_param QUERY_STRING $hostq_query;", "fastcgi_hide_header Location;", "add_header Location $hostq_to always;"} {
		if strings.Count(s, want) != 1 {
			t.Errorf("%d times: %s", strings.Count(s, want), want)
		}
	}
	if strings.Index(s, "include fastcgi_params;") > strings.Index(s, "fastcgi_param REQUEST_URI") {
		t.Error("the usual address comes last and wins")
	}
	m.Cache = false
	if s := a.renderSite(m, false, false); strings.Contains(s, "$hostq_page") || strings.Contains(s, "hide_header") {
		t.Error("the address changes although nothing is stored")
	}
	for _, v := range []string{"$hostq_skip", "$hostq_zip"} {
		if !strings.Contains(staticZipConf, `map "" `+v+` {`) {
			t.Errorf("without a website, Nginx does not know %s and does not start", v)
		}
	}
}
