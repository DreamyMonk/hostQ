package panel

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

var typeExamples = map[string]Site{
	typeWordPress: {Domain: "a.com", PHPVersion: "8.4", WP: true},
	typePHP:       {Domain: "a.com", PHPVersion: "8.4"},
	typeStatic:    {Domain: "a.com", NoPHP: true, WP: true},
	typeNode:      {Domain: "a.com", App: "Node.js 24", NoPHP: true},
	typePython:    {Domain: "a.com", App: "Python"},
}

// The menu of a website has only the pages of its type.
func TestMenuFitsTheType(t *testing.T) {
	want := map[string]string{
		typeWordPress: "overview wordpress files database backups domains sftp cloudflare php cache cron nginx stats logs doctor security",
		typePHP:       "overview files git database backups domains sftp cloudflare php cache cron nginx stats logs doctor security",
		typeStatic:    "overview files git backups domains sftp cloudflare nginx stats logs doctor security",
		typeNode:      "overview app files git database backups domains sftp cloudflare cron nginx stats logs doctor security",
	}
	want[typePython] = want[typeNode]
	for kind, site := range typeExamples {
		if site.Type() != kind {
			t.Errorf("%s is taken for %s", kind, site.Type())
		}
		for _, data := range []map[string]any{
			{"View": "site", "Tab": "overview", "Site": site},
			{"View": "c-site", "Tab": "overview", "Site": site, "Customer": "anna", "Tools": true},
			{"View": "c-account", "Back": "a.com", "Customer": "anna", "Tools": true, "PaletteSites": []Site{site}},
		} {
			keys := []string{}
			for _, g := range buildNav(data).Groups {
				for _, i := range g.Items {
					keys = append(keys, i.Key)
				}
			}
			if got := strings.Join(keys, " "); got != want[kind] {
				t.Errorf("%s, %s:\n%s", kind, data["View"], got)
			}
		}
	}
	// What a static website still has stays in reach.
	n := buildNav(map[string]any{"View": "site", "Tab": "cron", "Site": typeExamples[typeStatic], "Kept": map[string]bool{"cron": true, "database": false}})
	if n.Title != "Scheduled tasks" || n.Hidden || pageName(n.Groups, "cron") == "" || pageName(n.Groups, "database") != "" {
		t.Errorf("%+v", n)
	}
	// Pages outside the menu have a heading, and the menu shows where one is.
	for page, title := range map[string]string{"type": "Type of website", "wordpress": "WordPress"} {
		n := buildNav(map[string]any{"View": "site", "Tab": page, "Site": typeExamples[typePHP]})
		if n.Title != title || !n.Groups[0].Items[0].On {
			t.Errorf("%s is called %q", page, n.Title)
		}
	}
	// Another website keeps the page only if it has it.
	static := typeExamples[typeStatic]
	static.Domain = "b.com"
	n = buildNav(map[string]any{"View": "site", "Tab": "php", "Site": typeExamples[typePHP], "PaletteSites": []Site{typeExamples[typePHP], static}})
	if n.Switch[0].Href != "/site?domain=a.com&tab=php" || n.Switch[1].Href != "/site?domain=b.com" {
		t.Errorf("%+v", n.Switch)
	}
}

func TestTypeOfListedSites(t *testing.T) {
	a := siteTestApp(t)
	for _, m := range []SiteMeta{{Domain: "php.com"}, {Domain: "wp.com"}, {Domain: "blog.com"}, {Domain: "files.com", NoPHP: true}, {Domain: "app.com", App: testNode()}} {
		addTestSite(t, a, m)
		put(t, filepath.Join(a.cfg.WebRoot, m.Domain, "htdocs", "a.txt"), "x")
	}
	for _, dir := range []string{"wp.com/htdocs", "blog.com/htdocs/blog"} {
		for _, f := range []string{"wp-load.php", "wp-config.php"} {
			put(t, filepath.Join(a.cfg.WebRoot, dir, f), "<?php")
		}
	}
	a.cache.invalidate("sites")
	want := map[string]string{"php.com": "PHP 8.1", "wp.com": "WordPress", "blog.com": "WordPress", "files.com": "Static files", "app.com": "Node.js 24"}
	list := a.listSites()
	if len(list) != len(want) {
		t.Fatal(len(list))
	}
	for _, s := range list {
		if s.TypeName() != want[s.Domain] {
			t.Errorf("%s is %s", s.Domain, s.TypeName())
		}
	}
}

// typed shows one page of mine.com, as another type.
func typedPage(a *App, cookie *http.Cookie, tab string, change func(*Site)) string {
	listTestSites(a)
	list := a.listSites()
	change(&list[0])
	a.cache.set("sites", list, time.Hour)
	w, _ := ask(a, cookie, "GET", "/site?domain=mine.com&tab="+tab, nil)
	return w.Body.String()
}

func TestPagesFitTheType(t *testing.T) {
	a, c := toolsApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	as := map[string]func(*Site){
		typeWordPress: func(s *Site) { s.WP = true },
		typePHP:       func(s *Site) {},
		typeStatic:    func(s *Site) { s.NoPHP, s.PHPVersion = true, "" },
		typeNode:      func(s *Site) { s.App, s.PHPVersion = "Node.js 24", "" },
	}
	for _, c := range []struct{ tab, text, types string }{
		{"overview", "Clear cache</button>", "wordpress php"},
		{"overview", "Restart the app</button>", "node"},
		{"overview", `<span class="site-type">`, "wordpress php static node"},
		{"overview", "Change type", "wordpress php static node"},
		{"doctor", "Uploads, memory and time limits", "wordpress php"},
		{"doctor", "Repair the links", "wordpress php"},
		{"doctor", "Reset permissions", "wordpress php static node"},
		{"nginx", `type="checkbox" name="guarduploads"`, "wordpress php"},
		{"nginx", `type="checkbox" name="guardlogins"`, "wordpress"},
		{"nginx", `type="checkbox" name="noxmlrpc"`, "wordpress"},
		{"nginx", `type="checkbox" name="headers"`, "wordpress php static node"},
		{"nginx", "If somebody breaks in", "wordpress php"},
		{"php", "This is for websites with PHP", "static node"},
		{"cache", "This is for websites with PHP", "static node"},
		{"type", "delete WordPress first", "wordpress"},
		{"type", "Static files", "php static"},
		{"app", "Type of website", "wordpress php static"},
	} {
		for kind, change := range as {
			page := typedPage(a, cookie, c.tab, change)
			if !strings.Contains(page, "</html>") {
				t.Fatalf("%s of %s ends early", c.tab, kind)
			}
			if strings.Contains(page, c.text) != strings.Contains(" "+c.types+" ", " "+kind+" ") {
				t.Errorf("%s of %s: %q is wrong", c.tab, kind, c.text)
			}
		}
	}
	// A protection that the page leaves out is not turned off by Save.
	page := typedPage(a, cookie, "nginx", as[typePHP])
	if !strings.Contains(page, `type="hidden" name="guardlogins" value="1"`) || strings.Contains(page, `name="noxmlrpc"`) {
		t.Error("saving a PHP website changes hidden settings")
	}
	// An app belongs to the administrator unless the customer may have some.
	if page := typedPage(a, cookie, "type", as[typeNode]); !strings.Contains(page, "Ask your administrator") || strings.Contains(page, "type-static") {
		t.Error("a customer without apps can end one")
	}
}

func TestChoicesOfTypes(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com", User: siteuser.Name("one.com")})
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(root, "index.php"), "<?php")
	kinds := []AppRuntime{{"node:24", "node", "24", "Node.js 24"}}
	card := func(site Site, mode string) TypeCard {
		for _, c := range a.typeCards(site, true, kinds) {
			if c.Mode == mode {
				return c
			}
		}
		return TypeCard{}
	}
	site := Site{Domain: "one.com", Root: root, PHPVersion: "8.1", Enabled: true}
	if c := card(site, "static"); !strings.Contains(c.Why, "index.php") {
		t.Errorf("static with index.php: %+v", c)
	}
	if c := card(site, "blank"); !c.Current || c.Off() {
		t.Errorf("PHP: %+v", c)
	}
	if c := card(site, "node"); c.Off() || c.Action != "run-on" || c.Runtime != "node:24" || c.Ask == "" {
		t.Errorf("Node.js: %+v", c)
	}
	if c := card(site, "python"); c.Mode != "" {
		t.Error("a customer sees Python, which is not there")
	}
	if card(site, "laravel").Mode != "" || !card(site, "wordpress").Off() {
		t.Error("installers on a website with files")
	}
	if err := os.Remove(filepath.Join(root, "index.php")); err != nil {
		t.Fatal(err)
	}
	if c := card(site, "static"); c.Off() || c.Action != "type-static" {
		t.Errorf("static: %+v", c)
	}
	app := site
	app.App, app.PHPVersion = "Node.js 24", ""
	if c := card(app, "static"); !strings.Contains(c.Ask, "open the files") {
		t.Errorf("ending an app asks nothing: %+v", c)
	}
	if c := card(app, "node"); !c.Current || c.Off() {
		t.Errorf("the app itself: %+v", c)
	}
	if n := len(typeChoices(nil, false)); n != 6 {
		t.Errorf("the administrator sees %d", n)
	}
	if n := len(typeChoices(nil, true)); n != 4 {
		t.Errorf("a customer sees %d", n)
	}
}

func TestTypeToolRefuses(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(root, "index.php"), "<?php")
	do := func(action string) string {
		a.cache.invalidate("sites")
		site, _ := a.findSite("one.com")
		r := httptest.NewRequest("POST", "/site-tool", strings.NewReader(url.Values{"action": {action}}.Encode()))
		if _, err := a.typeTool(r, site, false, action); err != nil {
			return err.Error()
		}
		return ""
	}
	if msg := do("type-static"); !strings.Contains(msg, "index.php") {
		t.Errorf("static with index.php: %q", msg)
	}
	if msg := do("type-other"); msg != errUnknownAction.Error() {
		t.Error(msg)
	}
	for _, f := range []string{"wp-load.php", "wp-config.php"} {
		put(t, filepath.Join(root, f), "<?php")
	}
	for _, action := range []string{"type-static", "type-php"} {
		if msg := do(action); msg != errWPInTheWay.Error() {
			t.Errorf("%s with WordPress: %q", action, msg)
		}
	}
	a.cache.invalidate("sites")
	site, _ := a.findSite("one.com")
	r := httptest.NewRequest("POST", "/site-tool", strings.NewReader("runtime=node"))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := a.runTool(r, site, false, "run-on"); err != errWPInTheWay {
		t.Errorf("WordPress as an app: %v", err)
	}
	// An app keeps running when the change is not possible.
	m, _ := a.siteMetaOf("one.com")
	m.App = testNode()
	_ = os.Remove(filepath.Join(root, "wp-load.php"))
	addTestSite(t, a, m)
	if msg := do("type-static"); !strings.Contains(msg, "index.php") {
		t.Errorf("app with index.php: %q", msg)
	}
	if m, _ := a.siteMetaOf("one.com"); m.App == nil {
		t.Error("the app was ended although the change failed")
	}
}

// Python was turned off while the page was open, and a PHP website came out.
func TestAppWithoutItsLanguageIsRefused(t *testing.T) {
	a := siteTestApp(t)
	for mode, want := range map[string]string{"python": "Python is not installed", "node:1": "Node.js is not installed"} {
		w := httptest.NewRecorder()
		a.siteAdd(w, formRequest("/sites/add", url.Values{"domain": {"new.com"}, "docroot": {"htdocs"}, "manager": {"-"}, "mode": {mode}}))
		if !strings.Contains(w.Body.String(), want) || system.PathTaken(filepath.Join(a.cfg.WebRoot, "new.com")) {
			t.Errorf("%s: %d, and the website is there: %v", mode, w.Code, system.PathTaken(filepath.Join(a.cfg.WebRoot, "new.com")))
		}
	}
}
