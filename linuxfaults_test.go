package main

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Faults that a review of the commands for Ubuntu found.

func TestBareAddressLeadsToThePanel(t *testing.T) {
	plain := defaultAnswer("127.0.0.1:8090")
	if strings.Contains(plain, "302") || !strings.Contains(plain, "return 404") || defaultAnswer("[::1]:8090") != plain || defaultAnswer("localhost:1") != plain {
		t.Errorf("a closed panel is shown to visitors: %s", plain)
	}
	open := defaultAnswer("0.0.0.0:8090")
	if !strings.Contains(open, `return 302 https://$host:8090$request_uri;`) || !strings.Contains(open, "return 404") {
		t.Errorf("open: %s", open)
	}
	installer := text("install.sh")
	for _, conf := range []string{installer, text("pma.go")} {
		if n := len(defaultAnswerRe.FindAllString(conf, -1)); n < 1 {
			t.Error("the answer of the default website is not found")
		}
	}
	conf := "    location / {\n" + plain + "\n    }\n"
	moved := conf
	for _, addr := range []string{"0.0.0.0:8090", "0.0.0.0:8090", "[::]:9000", "127.0.0.1:9000"} {
		moved = defaultAnswerRe.ReplaceAllLiteralString(moved, defaultAnswer(addr))
		if want := "    location / {\n" + defaultAnswer(addr) + "\n    }\n"; moved != want {
			t.Errorf("%s:\n%s", addr, moved)
		}
	}
	if moved != conf {
		t.Error("a closed panel is still named")
	}
	link := strings.Index(installer, "sites-enabled/00-hostq-default")
	if gone := strings.Index(installer, "rm -f /etc/nginx/sites-enabled/default"); gone < 0 || link < gone {
		t.Error("two default websites at once: Nginx refuses that")
	}
}

func TestRealPackages(t *testing.T) {
	list := "nginx\tinstall ok installed\nnginx-core\tinstall ok installed\nnginx-common\tinstall ok installed\nnginx-light\tdeinstall ok config-files\nmariadb-server-10.6\tinstall ok installed\nmariadb-server-core-10.6\tinstall ok installed\n"
	for name, want := range map[string][]string{"nginx": {"nginx-core"}, "mariadb-server": {"mariadb-server-10.6"}, "redis-server": nil} {
		if got := realPackages(name, list); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSocketPorts(t *testing.T) {
	if got := socketPorts("Listen=0.0.0.0:2222 (Stream)\nListen=[::]:2222 (Stream)\nListen=/run/x (Stream)\n"); !reflect.DeepEqual(got, []int{2222}) {
		t.Error(got)
	}
}

func TestPanelPort(t *testing.T) {
	a := updateTestApp(t)
	t.Setenv("HOSTQ_ADDR", "0.0.0.0:9443")
	a.cfg.Addr = "0.0.0.0:9443"
	if got := a.panelPort(); got != 9443 {
		t.Error(got)
	}
}

func TestApacheSaysWhatItCannotDo(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(root, "index.php"), "<?php")
	if err := a.setSiteBackend("one.com", "apache"); err != nil {
		t.Fatal(err)
	}
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	site, ok := a.findSite("one.com")
	if !ok || site.Backend != "apache" {
		t.Fatalf("%v %+v", ok, site)
	}
	r := httptest.NewRequest("POST", "/site-action", strings.NewReader(url.Values{"domain": {"one.com"}, "action": {"cache-on"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.siteAction(w, r)
	if to, _ := url.QueryUnescape(w.Header().Get("Location")); w.Header().Get(resultHeader) != "failed" || !strings.Contains(to, "only with Nginx") {
		t.Errorf("%v %s", w.Header(), to)
	}
	if !strings.Contains(phpSaved(site), ".user.ini") || phpSaved(Site{}) != "PHP settings saved." {
		t.Error(phpSaved(site))
	}
}

// One wrong click must not delete a website.
func TestDeleteNeedsTheName(t *testing.T) {
	a := siteTestApp(t)
	home := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs", "index.html")
	put(t, home, "home")
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	remove := func(typed string) string {
		r := httptest.NewRequest("POST", "/site-action", strings.NewReader(url.Values{"domain": {"one.com"}, "action": {"delete"}, "typed": {typed}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.siteAction(w, r)
		return w.Header().Get("Location")
	}
	for _, wrong := range []string{"", "one", "two.com", "www.one.com"} {
		if to := remove(wrong); !pathTaken(home) || !strings.Contains(to, "Failed") {
			t.Fatalf("typing %q: %s", wrong, to)
		}
	}
	if remove("One.com "); pathTaken(home) {
		t.Error("the right name does not delete the website")
	}
}

func TestWordPressInAFolder(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	put(t, filepath.Join(root, "index.html"), "home")
	for _, name := range []string{"wp-config.php", "wp-load.php"} {
		put(t, filepath.Join(root, "blog", name), "<?php")
	}
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	site, _ := a.findSite("one.com")
	if got := a.checkWordPressFiles(site); got.Summary == "Not a WordPress install." || got.Path != filepath.Join(root, "blog") {
		t.Errorf("%+v", got)
	}
	remove := func(typed string) {
		r := httptest.NewRequest("POST", "/wordpress", strings.NewReader(url.Values{"domain": {"one.com"}, "action": {"delete"}, "typed": {typed}}.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		a.wordpress(httptest.NewRecorder(), r)
	}
	for _, wrong := range []string{"", "one", "two.com"} {
		if remove(wrong); !pathTaken(filepath.Join(root, "blog", "wp-config.php")) {
			t.Fatalf("deleted after typing %q", wrong)
		}
	}
	remove(" One.com ")
	if left, _ := os.ReadDir(filepath.Join(root, "blog")); len(left) != 0 || text(filepath.Join(root, "index.html")) != "home" {
		t.Errorf("%d files of WordPress are left, or the rest of the website is gone", len(left))
	}
}
