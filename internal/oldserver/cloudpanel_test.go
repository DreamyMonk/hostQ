package oldserver

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func vhost(names, more string) string {
	return "server {\n  ssl_certificate_key /etc/nginx/ssl-certificates/x.key;\n  ssl_certificate /etc/nginx/ssl-certificates/x.crt;\n  server_name " + names + ";\n" + more + "\n}\n"
}

func TestReadsACloudPanelServer(t *testing.T) {
	out := fact("sites", `[
{"id":1,"type":"php","domain":"www.shop.com","root":"www.shop.com","user":"shop","application":"WordPress","vhost":"server {\n  server_name www.shop.com;\n  # note\n  deny 1.2.3.4;\n}","template":"server {\n  {{server_name}}\n}","auth":3,"cloudflare":1,"cert":"2","php":"8.4","memory_limit":"512M","max_execution_time":"60","max_input_time":"60","max_input_vars":"10000","post_max_size":"200M","upload_max_filesize":"64M","more":"date.timezone=UTC;\ndisplay_errors=off;\nallow_url_fopen=off;","node":null,"nodeport":null,"python":null,"pythonport":null},
{"id":2,"type":"php","domain":"app.org","root":"app.org/current/public","user":"app","application":"Laravel 12","vhost":"","template":null,"auth":0,"cloudflare":0,"cert":"1","php":"7.4"},
{"id":3,"type":"php","domain":"deploy.org","root":"current/public","user":"dep","application":"Generic","cert":"3","php":"8.3"},
{"id":4,"type":"nodejs","domain":"node.org","root":"node.org","user":"node","cert":"1","node":"22","nodeport":3000},
{"id":5,"type":"static","domain":"www.app.org","root":"www.app.org","user":"st","cert":"1"},
{"id":6,"type":"reverse-proxy","domain":"proxy.org","root":"proxy.org","user":"px","cert":"1"},
{"id":7,"type":"php","domain":"evil.org","root":"x","user":"../../etc","cert":"1"}]`) +
		fact("jobs", `[{"site":1,"minute":"*/5","hour":"*","day":"*","month":"*","weekday":"*","command":"cd /home/shop/htdocs/www.shop.com && php8.4 /home/shop/htdocs/www.shop.com/a.php; ls /home/shop/htdocs/www.shop.com-old"}]`) +
		fact("databases", `[{"site":1,"name":"shop-db"},{"site":1,"name":"gone"}]`) +
		fact(cloudPanelVhosts+"www.shop.com.conf", vhost("shop.com", "")+vhost("www.shop.com www1.shop.com shop.net WWW.shop.net", "proxy_pass http://127.0.0.1:6081;")) +
		fact(cloudPanelVhosts+"app.org.conf", vhost("app.org www1.app.org", "proxy_pass http://127.0.0.1:6081;"))
	sites, dbs, err := cloudPanelSitesOf(readFacts(out))
	if err != nil || len(sites) != 6 {
		t.Fatalf("%d websites, %v", len(sites), err)
	}
	by := map[string]Site{}
	for i, s := range sites {
		by[s.Domain] = s
		if s.Domain == "shop.com" && !reflect.DeepEqual(dbs[i], []string{"shop-db", "gone"}) {
			t.Errorf("databases: %q", dbs[i])
		}
	}
	shop, app, deploy, node := by["shop.com"], by["app.org"], by["deploy.org"], by["node.org"]
	if shop.Host != "www.shop.com" || shop.Folder != "/home/shop/htdocs/www.shop.com" || shop.Docroot != "htdocs" || !shop.Renews || !shop.HTTPS || shop.Cert == "" || shop.Suspended {
		t.Errorf("shop: %+v", shop)
	}
	if !reflect.DeepEqual(shop.Aliases, []string{"shop.net", "www.shop.net"}) {
		t.Errorf("domains: %q", shop.Aliases)
	}
	if want := "memory_limit = 512M\npost_max_size = 200M\nallow_url_fopen = Off\n"; shop.Settings.PHPIni != want || !shop.Settings.Cache {
		t.Errorf("settings: %+v", shop.Settings)
	}
	if len(shop.Notes) != 3 || !strings.Contains(shop.Notes[2], "deny 1.2.3.4;") {
		t.Errorf("notes: %q", shop.Notes)
	}
	if want := "cd /var/www/shop.com/htdocs && php8.4 /var/www/shop.com/htdocs/a.php; ls /home/shop/htdocs/www.shop.com-old"; len(shop.Jobs) != 1 || shop.Jobs[0].Command != want || shop.Jobs[0].Schedule != "*/5 * * * *" {
		t.Errorf("tasks: %q", shop.Jobs)
	}
	if app.Docroot != "htdocs/current/public" || app.Folder != "/home/app/htdocs/app.org" || app.Cert != "" || app.Settings.Cache || len(app.Notes) != 1 {
		t.Errorf("app: %+v", app)
	}
	if deploy.Folder != "/home/dep/htdocs" || deploy.root() != "/home/dep/htdocs/current/public" || !deploy.Suspended {
		t.Errorf("deploy: %+v", deploy)
	}
	if a := node.Settings.App; a == nil || a.Kind != "node" || a.Version != "22" || a.OldPort != 3000 {
		t.Errorf("node: %+v", a)
	}
	if by["www.app.org"].Settings.NoPHP != true || by["proxy.org"].Not == "" {
		t.Error("two websites with nearly the same name, or the one that cannot be moved")
	}
	if _, _, err := cloudPanelSitesOf(readFacts(fact("sites", "no json"))); err == nil {
		t.Error("nothing was read, and that is no error")
	}
}

// The passwords of other panels are in the way of root.
func TestSignsInToTheDatabasesOfCloudPanel(t *testing.T) {
	s := fakeSSH(t)
	bin := s.Dir
	for name, text := range map[string]string{
		"clpctl":    "#!/bin/bash\nprintf '| Name | Value |\\n| Host      | 127.0.0.1   |\\n| User Name | root  |\\n| Password  | a b|c'\"'\"'$x   |\\n| Port      | 3307  |\\n'\n",
		"mariadb":   "#!/bin/bash\necho \"$MYSQL_PWD $1 $2 $3\"\n",
		"mysqldump": "#!/bin/bash\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0755); err != nil {
			t.Fatal(err)
		}
	}
	script := strings.Replace(helpers, "[ -d /home/clp ]", "true", 1) + "sql x y"
	if out, err := s.run(context.Background(), script); err != nil || out != "x\ta b|c'$x -h127.0.0.1 -P3307 -uroot\n" {
		t.Errorf("%q, %v", out, err)
	}
}
