package panel

import (
	"archive/zip"
	"bytes"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

func testNode() *SiteApp {
	return &SiteApp{Kind: "node", Version: "24", Start: "npm start", Env: []string{"SECRET=it's $HOME"}, MemMB: 256, Port: 700}
}

func TestServiceOfAnAppIsClosed(t *testing.T) {
	user := siteuser.Name("one.com")
	app := *testNode()
	app.Start = "node evil.js\n[Service]\nUser=root"
	unit := siteAppService("one.com", user, "/var/www/one.com", app)
	for _, want := range []string{"\nUser=" + user + "\n", "NoNewPrivileges=yes", "ProtectSystem=strict", "MemoryMax=256M", "SocketBindAllow=tcp:700\n",
		"SocketBindDeny=tcp:1-1023", "\nCapabilityBoundingSet=CAP_NET_BIND_SERVICE\n", "ReadWritePaths=/var/www/one.com " + webHomeOf(user) + " " + siteTempOf(user) + "\n"} {
		if !strings.Contains(unit, want) {
			t.Errorf("%q is missing", want)
		}
	}
	if strings.Contains(unit, "%!") || strings.Contains(unit, "evil") || strings.Contains(unit, "User=root") || strings.Contains(unit, "SECRET") {
		t.Error("the service holds what somebody wrote:\n" + unit)
	}
}

func TestStartScriptOfAnApp(t *testing.T) {
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", User: siteuser.Name("one.com"), App: testNode()}
	s := siteAppScript(m)
	for _, want := range []string{`export SECRET='it'\''s $HOME'`, "export PORT=700\n", "\nexec npm start\n", nodeBin("24") + ":", "cd '/var/www/one.com/htdocs' || exit 1"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q is missing in\n%s", want, s)
		}
	}
	m.App.Start = "cd api && node x.js" // a shell has to read this
	if s = siteAppScript(m); strings.Contains(s, "exec cd") || !strings.HasSuffix(s, "\ncd api && node x.js\n") {
		t.Error(s)
	}
	m.App.Kind = "python"
	if s = siteAppScript(m); !strings.Contains(s, "/htdocs/.venv/bin:") || strings.Contains(s, "NODE_ENV") {
		t.Error(s)
	}
}

func TestLogOfAnApp(t *testing.T) {
	got := appLogText(`{"MESSAGE":"Started hostq-app-x.service - App (hostQ).","SYSLOG_IDENTIFIER":"systemd","__REALTIME_TIMESTAMP":"1"}
{"MESSAGE":"Started by me","SYSLOG_IDENTIFIER":"app","__REALTIME_TIMESTAMP":"2"}
{"MESSAGE":[27,91,51,49,109,195,164,27,91,48,109],"SYSLOG_IDENTIFIER":"app","__REALTIME_TIMESTAMP":"3"}
{"MESSAGE":"hostq-app-x.service: Main process exited, code=exited, status=1/FAILURE","SYSLOG_IDENTIFIER":"systemd","__REALTIME_TIMESTAMP":"4"}
{"MESSAGE":"hostq-app-x.service: A process of this unit has been killed by the OOM killer.","SYSLOG_IDENTIFIER":"systemd","__REALTIME_TIMESTAMP":"5"}
{"MESSAGE":"hostq-app-x.service: Consumed 1s CPU time","SYSLOG_IDENTIFIER":"systemd","__REALTIME_TIMESTAMP":"6"}`)
	lines := strings.Split(got, "\n")
	want := []string{"The app was started.", "Started by me", "\u00e4", "by itself, with code 1.", "more memory than it may use."}
	if len(lines) != len(want) {
		t.Fatal(got)
	}
	for i := range want {
		if !strings.HasSuffix(lines[i], want[i]) {
			t.Errorf("%q, not %q", lines[i], want[i])
		}
	}
	if strings.Contains(got, "hostq-app") {
		t.Error("it names the service")
	}
}

func TestSettingsOfAnApp(t *testing.T) {
	env, err := parseAppEnv("# a note\r\nA=1\r\n\r\nexport B=\"two words\"\nC='x=y'\n")
	if err != nil || strings.Join(env, "|") != "A=1|B=two words|C=x=y" {
		t.Error(env, err)
	}
	for _, bad := range []string{"PORT=1", "PATH=/tmp", "HOME=/", "A B=1", "A;id=1", "$(id)=1", "novalue", "=x"} {
		if _, err := parseAppEnv(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	for _, bad := range []string{"", "  ", "a\nb", strings.Repeat("a", 1001)} {
		if _, err := checkAppStart(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestNginxOfAnApp(t *testing.T) {
	a := siteTestApp(t)
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4", User: siteuser.Name("one.com"), Cache: true, App: testNode()}
	conf := a.renderSite(m, false, false)
	for _, want := range []string{"proxy_pass http://127.0.0.1:700;", "proxy_set_header Upgrade $http_upgrade;", "# hostQ backend: app\n", "# hostQ php: none\n", "fastcgi cache: off", `location ~ /\.(?!well-known`} {
		if !strings.Contains(conf, want) {
			t.Errorf("%q is missing in\n%s", want, conf)
		}
	}
	// Nginx must open no file of an app: they are its code.
	for _, no := range []string{"fastcgi_pass", "try_files", "expires", "php8.4"} {
		if strings.Contains(conf, no) {
			t.Errorf("%q is in\n%s", no, conf)
		}
	}
	m.App, m.NoPHP = nil, true
	conf = a.renderSite(m, false, false)
	if strings.Contains(conf, "fastcgi") && strings.Contains(conf, "fastcgi_pass") || !strings.Contains(conf, "{ return 404; }") || !strings.Contains(conf, "try_files $uri $uri/ =404;") {
		t.Error(conf)
	}
	m.NoPHP = false
	if conf = a.renderSite(m, false, false); !strings.Contains(conf, "fastcgi_pass") || !strings.Contains(conf, "# hostQ backend: nginx\n") {
		t.Error(conf)
	}
}

func TestAppsDoNotCountAsPHP(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "php.com", PHPVersion: "8.4"})
	addTestSite(t, a, SiteMeta{Domain: "app.com", PHPVersion: "8.4", App: testNode()})
	addTestSite(t, a, SiteMeta{Domain: "files.com", PHPVersion: "8.4", NoPHP: true})
	if got := strings.Join(a.sitesOn("php84"), " "); got != "php.com" {
		t.Error(got)
	}
	if got := strings.Join(a.sitesOn("node24"), " ") + strings.Join(a.sitesOn("node22"), " "); got != "app.com" {
		t.Error(got)
	}
	a.cache.invalidate("sites")
	site, _ := a.findSite("app.com")
	if site.PHPVersion != "" || site.App != "Node.js 24" {
		t.Errorf("%+v", site)
	}
	if m, _ := a.siteMetaOf("app.com"); m.PHPVersion != "8.4" {
		t.Error("the version from before is forgotten:", m.PHPVersion)
	}
	if n, mb := a.appsHere(); n != 1 || mb != 256 {
		t.Error(n, mb)
	}
	if port, err := a.freeAppPort(); err == nil && port == 700 {
		t.Error("two apps got the same port")
	}
	if cacheFits(site) == nil {
		t.Error("an app may use the cache of PHP pages")
	}
}

func TestAppOfACustomer(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "app.com", App: testNode()})
	site, _ := a.findSite("app.com")
	for _, action := range []string{"run-on", "run-off"} {
		if _, err := a.runTool(httptest.NewRequest("POST", "/site-tool", nil), site, true, action); err == nil || !strings.Contains(err.Error(), "administrator") {
			t.Error(action, err)
		}
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/site-tool", strings.NewReader(url.Values{"action": {"php-version"}, "version": {"8.4"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	a.runSiteTool(w, r, site, true)
	if to := w.Header().Get("Location"); !strings.Contains(to, "Failed") {
		t.Error(to)
	}
}

func TestEndingAnAppHidesItsCode(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "app.com", App: testNode()})
	site, _ := a.findSite("app.com")
	put(t, filepath.Join(site.Root, "server.js"), "const password = 'x'")
	if err := a.endApp(site); err == nil || !strings.Contains(err.Error(), "server.js") {
		t.Error(err)
	}
	if m, _ := a.loadSiteMeta("app.com"); m.App == nil {
		t.Error("it ended all the same")
	}
}

func TestBackupOfAnAppLeavesPackagesOut(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"package.json", "server.js", "node_modules/a/index.js", "docs/node_modules/own.txt"} {
		put(t, filepath.Join(dir, filepath.FromSlash(f)), "x")
	}
	for app, want := range map[bool]int{true: 0, false: 1} {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		if err := addZipDirectory(zw, dir, "files", app); err != nil {
			t.Fatal(err)
		}
		zw.Close()
		if got := bytes.Count(buf.Bytes(), []byte("files/node_modules/a/index.js")) / 2; got != want {
			t.Error(app, got)
		}
		if !bytes.Contains(buf.Bytes(), []byte("files/docs/node_modules/own.txt")) {
			t.Error("a folder without a list of packages is missing")
		}
	}
}

func TestInstallSteps(t *testing.T) {
	steps := func(kind string, build bool, files ...string) string {
		out := []string{}
		for _, s := range appInstallSteps(kind, func(name string) bool { return hasWord(files, name) }, build) {
			out = append(out, strings.Join(s, " "))
		}
		return strings.Join(out, "; ")
	}
	for want, got := range map[string]string{
		"npm ci --no-audit --no-fund; npm run build": steps("node", true, "package-lock.json"),
		"npm install --no-audit --no-fund":           steps("node", false),
		"npx --yes pnpm install --frozen-lockfile":   steps("node", false, "pnpm-lock.yaml"),
		"/usr/bin/python3 -m venv .venv; .venv/bin/python3 -m pip install --disable-pip-version-check -r requirements.txt": steps("python", false),
		".venv/bin/python3 -m pip install --disable-pip-version-check -r requirements.txt":                                 steps("python", false, ".venv/bin/python3"),
	} {
		if got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
}

func TestNewestNode(t *testing.T) {
	sum := strings.Repeat("a", 64)
	sums := sum + "  node-v24.9.0-darwin-x64.tar.gz\n" + sum + "  node-v24.9.0-linux-x64.tar.gz\n" + sum + "  node-v24.9.0-linux-arm64.tar.gz\n"
	if name, version, got := nodeFile(sums, "24", "x64"); name != "node-v24.9.0-linux-x64.tar.gz" || version != "v24.9.0" || got != sum {
		t.Error(name, version, got)
	}
	for _, bad := range []string{sum + "  node-v24.9.0/../x-linux-x64.tar.gz", "short  node-v24.9.0-linux-x64.tar.gz", sum + "  node-v22.9.0-linux-x64.tar.gz"} {
		if name, _, _ := nodeFile(bad, "24", "x64"); name != "" {
			t.Error(bad)
		}
	}
}

func TestAppThatListensToAll(t *testing.T) {
	head := "  sl  local_address rem_address   st\n"
	if !listensToAll(700, head+"   0: 00000000:02BC 00000000:0000 0A 0\n") || !listensToAll(700, head+"   0: 00000000000000000000000000000000:02BC 00000000000000000000000000000000:0000 0A 0\n") {
		t.Error("not seen")
	}
	if listensToAll(700, head+"   0: 0100007F:02BC 00000000:0000 0A 0\n   1: 00000000:0050 00000000:0000 0A 0\n") {
		t.Error("127.0.0.1 is not the whole internet")
	}
}

func TestPageOfAnApp(t *testing.T) {
	a, c := toolsApp(t)
	domain := c.Sites[0]
	m, _ := a.siteMetaOf(domain)
	m.User, m.App = siteuser.Name(domain), testNode()
	if err := a.saveSiteMeta(m); err != nil {
		t.Fatal(err)
	}
	list := a.listSites()
	list[0].App, list[0].PHPVersion, list[0].Backend = "Node.js 24", "", "app"
	cookie := a.signedSession(c.Username, a.customerTag(c))
	w, _ := ask(a, cookie, "GET", "/site?domain="+domain+"&tab=app", nil)
	page := w.Body.String()
	if w.Code != 200 || !strings.Contains(page, "Node.js 24 app") || !strings.Contains(page, "npm start") {
		t.Fatal(w.Code, page)
	}
	for _, no := range []string{"End the app", "Memory at most", "systemd", "Nginx", "/var/", os.TempDir()} {
		if strings.Contains(page, no) {
			t.Errorf("the customer reads %q", no)
		}
	}
	if strings.Contains(page, "tab=wordpress") {
		t.Error("the menu offers WordPress to an app")
	}
}
