package panel

import (
	"archive/zip"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNginxRulesThatStayInside(t *testing.T) {
	good := map[string]string{
		`rewrite ^/shop/([^/]+)/?$ /index.php?route=shop&cat=$1 last;`:                       `rewrite "^/shop/([^/]+)/?$" "/index.php?route=shop&cat=$1" last;`,
		`rewrite ^/a$ /b.html break;`:                                                        `rewrite "^/a$" "/b.html" last;`,
		`rewrite ^/a/(.*)$ https://example.org/$1 permanent;`:                                `rewrite "^/a/(.*)$" "https://example.org/$1" permanent;`,
		"# note\nadd_header X-Test 'a b' always;":                                            `add_header X-Test "a b" always;`,
		`location / { try_files $uri $uri/ /index.php?$args; }`:                              `try_files "$uri" "$uri/" "/index.php?$args";`,
		`location ~* \.(jpg|png)$ { expires 7d; }`:                                           `location ~* "\.(jpg|png)$" {`,
		`location = /x { return 301 https://$host/y; }`:                                      `return 301 "https://$host/y";`,
		`if ($host = www.a.com) { return 301 https://a.com$request_uri; }`:                   `if ($host = "www.a.com") {`,
		`if ( !-e $request_filename ) { rewrite ^/(.*)$ /index.php?q=$1 last; }`:             `if (!-e $request_filename) {`,
		`if ($http_user_agent ~* "(bad bot|evil)") { return 403; }`:                          `if ($http_user_agent ~* "(bad bot|evil)") {`,
		`error_page 404 /404.html;`:                                                          `error_page 404 "/404.html";`,
		`deny 203.0.113.0/24;`:                                                               `deny 203.0.113.0/24;`,
		"location /files/ {\n  deny all;\n}\nexpires max;":                                   `expires max;`,
		"rewrite ^/a$ /b; # words ; and } after it\nreturn 200 \"text; with { brackets }\";": `return 200 "text; with { brackets }";`,
	}
	for in, want := range good {
		if out, err := buildNginxRules(in); err != nil || !strings.Contains(out, want) {
			t.Errorf("%s\n gave %q, %v", in, out, err)
		}
	}
	for _, in := range []string{
		// files and services of the server
		`root /etc;`, `location /x { alias /etc/; }`, `location /x { root /; }`, `include /etc/passwd;`, `location /x { proxy_pass http://127.0.0.1:8090; }`,
		`location /x { fastcgi_pass unix:/run/php/other.sock; }`, `access_log /var/www/other/x;`, `error_log /etc/x;`, `ssl_certificate /x;`, `server { }`, `listen 81;`,
		`set $hostq_skip 0;`, `disable_symlinks off;`, `auth_basic_user_file /etc/shadow;`, `load_module x;`, `"root" /etc;`, `internal;`, `autoindex on;`,
		// paths made of what the visitor sends
		`rewrite ^/(.)x(.*)$ /$1$2 last;`, `rewrite ^ /$arg_f;`, `rewrite ^/a$ /../../etc/passwd;`, `location / { try_files /$arg_f /x; }`, `location / { try_files $uri$args =404; }`,
		`error_page 404 /../x;`, `error_page 404 /$arg_x;`, `error_page 404 = /x$uri;`, `rewrite ^/a$ /%2e%2e/x;`, `location / { try_files /../../../etc/passwd =404; }`,
		// other values
		`return 200 $document_root;`, `return 200 $realpath_root;`, `add_header X $ssl_client_cert;`, `return 200 "${document_root}";`, `add_header "X;root /etc" 1;`,
		// code of the website itself
		`location = /wp-config.php { expires 1d; }`, `location = /.env { expires 1d; }`, `location ^~ / { expires 1d; }`, `location / { try_files $uri.php =404; }`, `location / { try_files /wp-config.php?x =404; }`,
		// getting out of the block, or out of a value
		"}", "} server { listen 81;", `add_header X "a";} root /etc;`, `add_header X a"b;`, `add_header X a\;`, `return 200 "x\";`, "return 200 \"a\nroot /etc;\";", `add_header X "a"b;`, `expires 1d`, `location / {`, `location / { location /x { } }`, `if ($host = a) { if ($host = b) { } }`,
		// slow or strange expressions
		`rewrite ^/(a+)+$ /x;`, `rewrite ^/(a*)*b$ /x;`, `rewrite ^/(a|b){9,}$ /x;`, `rewrite ^/(?P<document_root>.*)$ /x;`, `rewrite ^/(?!x) /x;`, `rewrite ^/[ /x;`, `if ($host) root /etc;`, `if (-f /etc/passwd) { return 403; }`, `if ("$host" = a) { }`,
		`deny 0.0.0.0/0;`, `deny 127.0.0.1;`, strings.Repeat("#", maxRuleText+1), strings.Repeat("expires 1d;", maxRuleCount+1),
	} {
		if out, err := buildNginxRules(in); err == nil {
			t.Errorf("%.80q was accepted as %.200s", in, out)
		}
	}
}

func TestWebRules(t *testing.T) {
	rules := WebRules{Headers: true, HSTS: true, NoXMLRPC: true, Hotlink: true, Blocked: []string{"203.0.113.7", "x; root /etc"},
		Redirects: []WebRedirect{{"/old", "/new"}, {"/a.b/*", "https://example.org/*"}, {"/x\"; root /etc;", "/y"}, {"/z", "/$document_root"}}}
	out := rules.nginx(true)
	for _, want := range []string{"deny 203.0.113.7;", `rewrite "^/old/?$" "/new" permanent;`, `rewrite "^/a\.b/(.*)$" "https://example.org/$1" permanent;`, "Strict-Transport-Security", "$uri = /xmlrpc.php"} {
		if !strings.Contains(out, want) {
			t.Errorf("%s is missing in\n%s", want, out)
		}
	}
	if strings.Contains(out, "/etc") || strings.Contains(out, "document_root") || strings.Contains(rules.nginx(false), "Strict-Transport") {
		t.Errorf("wrong rules:\n%s", out)
	}
	if (WebRules{}).nginx(true) != "" {
		t.Error("an unused page changes the configuration")
	}
	for _, d := range [][2]string{{"old", "/x"}, {"/old", "javascript:alert(1)"}, {"/old", "/a b"}, {"/a", "/a"}, {"/a/*", "/a/b/*"}, {"/a", "/b/*"}, {"/.well-known/x", "/y"}, {"/a/../b", "/c"}, {"/a", "https://x.org/${uri}"}} {
		if checkRedirect(d[0], d[1]) == nil {
			t.Errorf("%v is accepted", d)
		}
	}
}

// do posts a form of the customer and returns the result that the page shows.
func customerDo(a *App, c Customer, path string, form url.Values) (int, string) {
	listTestSites(a)
	w, _ := ask(a, a.signedSession(c.Username, a.customerTag(c)), "POST", path, form)
	to, _ := url.Parse(w.Header().Get("Location"))
	if to == nil {
		return w.Code, ""
	}
	return w.Code, to.Query().Get("output")
}

var customerSiteActions = map[string][]string{
	"/site-action": {"alias-add", "alias-remove", "backend-apache", "backend-nginx"}, "/site-tool": {"web-save", "web-rules", "web-redirect-add", "web-redirect-remove"},
	"/site-doctor": {"check", "permissions", "password"}, "/security": {"scan", "quarantine", "delete"}, "/backups": {"restore"},
}

func TestCustomerSiteToolsStayInside(t *testing.T) {
	a, c := toolsApp(t)
	try := func(why, domain string) {
		for path, actions := range customerSiteActions {
			for _, action := range actions {
				if code, _ := customerDo(a, c, path, url.Values{"domain": {domain}, "action": {action}}); code != http.StatusForbidden {
					t.Errorf("%s: %s %s answers %d", why, path, action, code)
				}
			}
		}
	}
	try("website of others", "other.com")
	for path, actions := range map[string][]string{"/site-doctor": {"clean", "start-db", "start-web", "x"}, "/backups": {"delete", "policy"}, "/site-nginx": {"save"}, "/site-action": {"separate", "join", "disable", "delete"}} {
		for _, action := range actions {
			if code, _ := customerDo(a, c, path, url.Values{"domain": {"mine.com"}, "action": {action}}); code != http.StatusForbidden {
				t.Errorf("%s %s answers %d", path, action, code)
			}
		}
	}
	_ = a.editCustomer(c.Username, func(c *Customer) error { c.Tools = false; return nil })
	try("no tools", "mine.com")
}

func TestCustomerNames(t *testing.T) {
	a, c := toolsApp(t)
	site, _ := a.customerSite(c, "mine.com")
	if err := a.saveAliases("other.com", []string{"theirs.org"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"other.com", "www.other.com", "shop.other.com", "theirs.org", "a.theirs.org", "mine.com", "x;y", ""} {
		if _, err := a.customerAlias(c, site, "alias-add", name); err == nil {
			t.Errorf("%q is accepted", name)
		} else if strings.Contains(err.Error(), "belongs to other") {
			t.Errorf("%q names another website: %v", name, err)
		}
	}
	if got := a.loadAliases("mine.com"); len(got) != 0 {
		t.Errorf("names left behind: %v", got)
	}
	many := []string{}
	for i := 0; i < maxCustomerAliases; i++ {
		many = append(many, "n"+itoa(i+1)+".org")
	}
	_ = a.saveAliases("mine.com", many)
	if _, err := a.customerAlias(c, site, "alias-add", "one-more.org"); err == nil || !strings.Contains(err.Error(), "20") {
		t.Errorf("no limit: %v", err)
	}
}

func TestCustomerRulesReachTheConfiguration(t *testing.T) {
	a, _ := toolsApp(t)
	m := SiteMeta{Domain: "mine.com", Root: filepath.Join(a.cfg.WebRoot, "mine.com", "htdocs"), PHPVersion: "8.4", User: siteUserName("mine.com")}
	plain := a.renderSite(m, false, false)
	if err := a.saveWebRules("mine.com", WebRules{Headers: true, Rules: "location / { try_files $uri =404; }"}); err != nil {
		t.Fatal(err)
	}
	out := a.renderSite(m, false, false)
	if !strings.Contains(out, "include "+a.ownRulesPath("mine.com")) || !strings.Contains(out, "nosniff") || strings.Contains(out, "location / {") || !strings.Contains(plain, "location / {") {
		t.Errorf("configuration:\n%s", out)
	}
	m.Cache = true
	if out := a.renderSite(m, false, false); strings.Count(out, "nosniff") != 2 {
		t.Error("stored pages lose the security headers")
	}
	m.Cache = false
	if err := a.saveWebRules("mine.com", WebRules{Rules: "root /etc;"}); err == nil {
		t.Error("bad rules were saved")
	}
	if err := a.saveWebRules("mine.com", WebRules{}); err != nil || a.renderSite(m, false, false) != plain {
		t.Errorf("rules are left behind: %v", err)
	}
	if err := webError(errors.New("nginx: [emerg] duplicate location \"/\" in /etc/hostq/sites/mine.com.rules.conf:3"), errors.New("hidden"), true); strings.Contains(err.Error(), "hostq") || !strings.Contains(err.Error(), "duplicate location") {
		t.Errorf("message: %v", err)
	}
}

func TestApacheSwitchNeedsPermission(t *testing.T) {
	a, c := toolsApp(t)
	site, _ := a.customerSite(c, "mine.com")
	for _, to := range []string{"apache", "nginx"} {
		if _, err := a.customerBackend(c, site, to); err == nil || !strings.Contains(err.Error(), "administrator") {
			t.Errorf("switched to %s without permission: %v", to, err)
		}
	}
	if _, msg := customerDo(a, c, "/site-action", url.Values{"domain": {"mine.com"}, "action": {"backend-apache"}}); !strings.HasPrefix(msg, "Failed") || a.siteBackend("mine.com") != "nginx" {
		t.Errorf("the form switched it: %s", msg)
	}
	c.Apache = true
	if _, err := a.customerBackend(c, site, "apache"); err == nil || !strings.Contains(err.Error(), "not installed") {
		t.Errorf("without Apache: %v", err)
	}
	if _, err := a.customerBackend(c, site, "other"); err == nil {
		t.Error("an unknown server is accepted")
	}
}

func TestCustomerDoctorAndScan(t *testing.T) {
	a, c := toolsApp(t)
	root := filepath.Join(a.cfg.WebRoot, "mine.com", "htdocs")
	r := a.customerReport(DoctorReport{Checks: []DoctorCheck{
		{Title: "server", Detail: "/etc/nginx", Server: true},
		{Title: "php", Detail: "error in " + root + "/x.php", Fixes: []DoctorFix{{Action: "start-web"}, {Action: "plugin-off"}, {Link: "/backups?site=mine.com", Label: "Backups"}}}}})
	if len(r.Checks) != 1 || strings.Contains(r.Checks[0].Detail, a.cfg.WebRoot) || !strings.Contains(r.Checks[0].Text, "hosting provider") || len(r.Checks[0].Fixes) != 2 || r.Checks[0].Fixes[1].Link != "/site?domain=mine.com&tab=backups" {
		t.Errorf("report: %+v", r)
	}
	bad := filepath.Join(root, "bad.php")
	put(t, bad, "<?php eval(base64_decode($_POST['x'])); system($_GET['c']);")
	site, _ := a.customerSite(c, "mine.com")
	if _, err := a.customerScan(site, "scan", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.customerScan(site, "scan", ""); err == nil {
		t.Error("a second scan runs at once")
	}
	report, err := a.loadScanReport("mine.com")
	if err != nil || len(report.Findings) == 0 {
		t.Fatalf("nothing found: %v", err)
	}
	for _, rel := range []string{"index.php", "../../other.com/htdocs/index.php", "", filepath.Join(a.cfg.WebRoot, "other.com", "htdocs", "index.php")} {
		for _, action := range []string{"delete", "quarantine"} {
			if _, err := a.customerScan(site, action, rel); err == nil {
				t.Errorf("%s of %q works", action, rel)
			}
		}
	}
	listTestSites(a)
	w, _ := ask(a, a.signedSession(c.Username, a.customerTag(c)), "GET", "/site?domain=mine.com&tab=security", nil)
	if b := w.Body.String(); !strings.Contains(b, "bad.php") || strings.Contains(b, a.cfg.WebRoot) || strings.Contains(b, "/var/") || strings.Contains(b, `name="abs"`) {
		t.Error("the page does not show the file, or shows paths of the server")
	}
	if _, err := a.customerScan(site, "delete", report.Findings[0].Path); err != nil || pathTaken(bad) {
		t.Errorf("delete: %v", err)
	}
	if now, _ := a.loadScanReport("mine.com"); len(now.Findings) >= len(report.Findings) {
		t.Error("the deleted file is still listed")
	}
}

func TestCustomerBackupsHoldOnlyTheirData(t *testing.T) {
	a, c := toolsApp(t)
	make := func(name, databases string, sql bool) {
		dir := a.backupRoot("mine.com")
		_ = os.MkdirAll(dir, 0700)
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		zw := zip.NewWriter(f)
		w, _ := zw.Create("files/index.php")
		_, _ = w.Write([]byte("from the backup"))
		if sql {
			w, _ = zw.Create("database.sql")
			_, _ = w.Write([]byte("x"))
		}
		w, _ = zw.Create("manifest.json")
		_, _ = w.Write([]byte(`{"domain":"mine.com","databases":"` + databases + `"}`))
		_ = zw.Close()
	}
	if err := a.writeAttachedDBs("mine.com", map[string]bool{"hostq_shared": true}); err != nil {
		t.Fatal(err)
	}
	if err := a.writeAttachedDBs("other.com", map[string]bool{"hostq_shared": true, "hostq_theirs": true}); err != nil {
		t.Fatal(err)
	}
	own := dbPrefixForSite("mine.com")
	make("mine.com-ok.zip", own, true)
	make("mine.com-files.zip", "", false)
	make("mine.com-old.zip", "", true)
	make("mine.com-theirs.zip", own+" hostq_theirs", true)
	make("mine.com-shared.zip", "hostq_shared", true)
	names := map[string]string{}
	for _, b := range a.listBackups("mine.com") {
		names[filepath.Base(b.Path)] = b.Name
	}
	if len(names) != 5 {
		t.Fatalf("backups: %v", names)
	}
	site, _ := a.customerSite(c, "mine.com")
	for file, want := range map[string]bool{"mine.com-ok.zip": true, "mine.com-files.zip": true, "mine.com-old.zip": false, "mine.com-theirs.zip": false, "mine.com-shared.zip": false} {
		if _, err := a.customerBackup(site, names[file]); (err == nil) != want {
			t.Errorf("%s: %v", file, err)
		}
	}
	cookie := a.signedSession(c.Username, a.customerTag(c))
	get := func(domain, name string) int {
		listTestSites(a)
		w, _ := ask(a, cookie, "GET", "/backups?site="+domain+"&download="+url.QueryEscape(name), nil)
		return w.Code
	}
	if get("mine.com", names["mine.com-ok.zip"]) != 200 || get("mine.com", names["mine.com-theirs.zip"]) == 200 || get("other.com", names["mine.com-ok.zip"]) == 200 || get("mine.com", "../x") == 200 {
		t.Error("downloads are wrong")
	}
	listTestSites(a)
	if err := a.customerRestore(site, names["mine.com-ok.zip"]); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(site.Root, "index.php")); string(data) != "from the backup" {
		t.Errorf("restored: %s", data)
	}
}

func TestGiveAccessButton(t *testing.T) {
	a, _ := toolsApp(t)
	got := dbLogins([]DatabaseInfo{{Name: "a", Users: []DBUser{{Login: "zoe"}, {Login: "root"}}}, {Name: "b", Users: []DBUser{{Login: "zoe"}, {Login: "adam"}}}})
	if strings.Join(got, " ") != "adam zoe" {
		t.Errorf("users: %v", got)
	}
	var b strings.Builder
	if err := a.tpl.ExecuteTemplate(&b, "grantmodal", map[string]any{"DBLogins": got, "Tab": "database", "Site": Site{Domain: "a.com"}}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`value="user-grant"`, "<option>adam</option>", `name="site" value="a.com"`} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("%s is missing: %s", want, b.String())
		}
	}
	// The button is on both pages that list databases.
	dbs := []DatabaseInfo{{Name: "hostq_a", Users: []DBUser{{Login: "zoe"}}}}
	for page, data := range map[string]map[string]any{"databases": {"Title": "Databases"}, "site": {"Title": "a.com", "Tab": "database", "Site": Site{Domain: "a.com", Enabled: true}}} {
		data["Databases"], data["DBLogins"], data["AttachedDBs"] = dbs, got, map[string]bool{}
		w := httptest.NewRecorder()
		a.render(w, page, data)
		if body := w.Body.String(); !strings.Contains(body, `data-click="openGrant" data-arg="hostq_a"`) || !strings.Contains(body, `id="m-grant"`) || !strings.Contains(body, "</html>") {
			t.Errorf("%s has no button: %.300s", page, body)
		}
	}
}

func TestInstallerCards(t *testing.T) {
	a, c := toolsApp(t)
	if err := a.editCustomer(c.Username, func(c *Customer) error { c.MaxSites = 2; return nil }); err != nil {
		t.Fatal(err)
	}
	c, _ = a.findCustomer(c.Username)
	added, _ := ask(a, a.signedSession(c.Username, a.customerTag(c)), "GET", "/sites/add", nil)
	for _, want := range []string{`value="blank" checked`, `value="wordpress"`, `value="laravel"`, "mode-row big", "Ask your administrator to enable it"} {
		if !strings.Contains(added.Body.String(), want) {
			t.Errorf("Add website: %s is missing", want)
		}
	}
	w := httptest.NewRecorder()
	a.render(w, "siteadd", map[string]any{"Title": "Add website"})
	if b := w.Body.String(); strings.Count(b, `name="mode"`) != 3 || !strings.Contains(b, `value="laravel"`) || strings.Contains(b, "Ask your administrator") || !strings.Contains(b, "</html>") {
		t.Error("the administrator's page has no installer cards")
	}

	// An empty website offers the installers, one with files does not.
	root := filepath.Join(a.cfg.WebRoot, "mine.com", "htdocs")
	page := func() string {
		listTestSites(a)
		w, _ := ask(a, a.signedSession(c.Username, a.customerTag(c)), "GET", "/site?domain=mine.com", nil)
		return w.Body.String()
	}
	if strings.Contains(page(), "This website is empty") {
		t.Error("a website with files is called empty")
	}
	if err := os.Remove(filepath.Join(root, "index.php")); err != nil {
		t.Fatal(err)
	}
	b := page()
	for _, want := range []string{"This website is empty", "Install Laravel", "No HTTPS yet.", "Install HTTPS", "There is no backup yet.", "Open backups"} {
		if !strings.Contains(b, want) {
			t.Errorf("the overview lacks %q", want)
		}
	}
	if code, msg := customerDo(a, c, "/site-tool", url.Values{"domain": {"other.com"}, "action": {"app-laravel"}}); code != http.StatusForbidden {
		t.Errorf("Laravel on another website: %d %s", code, msg)
	}
	if _, msg := customerDo(a, c, "/site-tool", url.Values{"domain": {"mine.com"}, "action": {"app-laravel"}}); !strings.Contains(msg, "administrator") {
		t.Errorf("without Composer: %s", msg)
	}
	if _, msg := customerDo(a, c, "/sites/add", url.Values{"domain": {"new.com"}, "mode": {"laravel"}}); pathTaken(filepath.Join(a.cfg.WebRoot, "new.com")) {
		t.Errorf("a website was made although Laravel cannot be installed: %s", msg)
	}
	if err := writeBlankSite(root, "mine.com"); err != nil || !siteIsBlank(root) {
		t.Errorf("the starter page counts as content: %v", err)
	}
	put(t, filepath.Join(root, "a.txt"), "x")
	if siteIsBlank(root) || siteIsBlank(filepath.Join(root, "none")) {
		t.Error("a folder with files counts as empty")
	}
}
