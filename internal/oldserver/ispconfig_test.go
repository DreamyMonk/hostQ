package oldserver

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const apacheVhost = "<VirtualHost *:443>\n\tDocumentRoot /var/www/shop.com/web\n\tSSLCertificateFile /c/shop.crt\n\tSSLCertificateKeyFile /c/shop.key\n</VirtualHost>\n"

func ispFacts() string {
	return fact("sites", `{"id":1,"domain":"www.shop.com","type":"vhost","parent":0,"root":"/var/www/clients/client1/web1","folder":null,"php":"php-fpm","version":"/etc/php/7.4/fpm php7.4-fpm","ini":"memory_limit = 256M\r\ndisplay_errors=off","ssl":"y","le":"y","subdomain":"*","redirect":"","to":"","active":"y","apache":"DocumentRoot {DOCROOT}public\r\nHeader set X-A b","nginx":"deny all;","rewrite":null,"stats":"awstats"}
{"id":2,"domain":"shop.net","type":"alias","parent":1,"subdomain":"www","active":"y","redirect":null,"to":null}
{"id":3,"domain":"old.net","type":"alias","parent":1,"subdomain":"none","active":"y","redirect":"R=301,L","to":"https://x.org/"}
{"id":4,"domain":"off.net","type":"alias","parent":1,"subdomain":"none","active":"n"}
{"id":5,"domain":"blog.shop.com","type":"vhostsubdomain","parent":1,"root":"/var/www/clients/client1/web1","folder":"blog","stats":"goaccess","php":"php-fpm","version":"","ssl":"y","le":"n","active":"y"}
{"id":6,"domain":"plain.org","type":"vhost","parent":0,"root":"/var/www/clients/client0/web6","php":"no","version":"","ssl":"n","le":"n","active":"n","redirect":"last","to":"https://y.org/"}
{"id":7,"domain":"bad.org","type":"vhost","parent":0,"root":"/","php":"no","active":"y"}`) +
		fact("jobs", `{"site":1,"type":"url","command":"https://{DOMAIN}/cron.php?a='b'&c=%20","minute":"0/5","hour":"*","day":"*","month":"*","weekday":"1, 2"}
{"site":1,"type":"full","command":"{SITE_PHP} [web_root]/a.php; ls /var/www/clients/client1/web1/private /var/www/www.shop.com/web /var/www/clients/client1/web10","minute":"1","hour":"2","day":"*","month":"*","weekday":"*"}
{"site":1,"type":"chrooted","command":"cd /web && /usr/bin/php /private/b.php > /webx","minute":"1","hour":"2","day":"*","month":"*","weekday":"*"}
{"site":1,"type":"full","command":"start","minute":"","hour":"","day":"","month":"@reboot","weekday":""}`) +
		fact("locked", `{"site":1,"path":"/admin/"}`) +
		fact("/etc/apache2/sites-available/www.shop.com.vhost", apacheVhost) +
		fact("/etc/apache2/sites-available/blog.shop.com.vhost", strings.ReplaceAll(apacheVhost, "shop.c", "blog.c")) +
		"php\t/etc/php/8.3/fpm/php.ini\nself\t/c/blog.crt\n"
}

func TestReadsAnISPConfigServer(t *testing.T) {
	sites, ids, err := ispConfigSitesOf(readFacts(ispFacts()))
	if err != nil || len(sites) != 3 || len(ids) != 3 {
		t.Fatalf("%d websites, %v", len(sites), err)
	}
	by := map[string]Site{}
	for _, s := range sites {
		by[s.Domain] = s
	}
	shop, blog, plain := by["shop.com"], by["blog.shop.com"], by["plain.org"]
	if shop.Host != "www.shop.com" || shop.Folder != "/var/www/clients/client1/web1" || shop.Into != "" || shop.Docroot != "web/public" || shop.PHP != "7.4" || !shop.Renews || !shop.HTTPS || shop.Cert != "/c/shop.crt" || shop.Key != "/c/shop.key" || shop.Suspended {
		t.Errorf("shop: %+v", shop)
	}
	if !reflect.DeepEqual(shop.Only, []string{"web", "private"}) || !reflect.DeepEqual(shop.Skip, []string{"web/stats"}) {
		t.Errorf("copied: %q without %q", shop.Only, shop.Skip)
	}
	if !reflect.DeepEqual(shop.Aliases, []string{"shop.net", "www.shop.net"}) {
		t.Errorf("domains: %q", shop.Aliases)
	}
	if shop.Settings.PHPIni != "memory_limit = 256M\ndisplay_errors = Off\n" {
		t.Errorf("PHP: %q", shop.Settings.PHPIni)
	}
	notes := strings.Join(shop.Notes, "\n")
	for _, want := range []string{"every name in front of shop.com", "Header set X-A b", "old.net on to https://x.org/", "folder /admin", "when the old server started"} {
		if !strings.Contains(notes, want) {
			t.Errorf("nothing about %q in:\n%s", want, notes)
		}
	}
	want := []Job{
		{"Task", "0-59/5 * * * 1,2", `curl -fsS -o /dev/null --max-time 7200 'https://www.shop.com/cron.php?a='\''b'\''&c=%20'`},
		{"Task", "1 2 * * *", "/usr/bin/php7.4 /var/www/shop.com/web/a.php; ls /var/www/shop.com/private /var/www/shop.com/web /var/www/clients/client1/web10"},
		{"Task", "1 2 * * *", "cd /var/www/shop.com/web && /usr/bin/php /var/www/shop.com/private/b.php > /webx"},
	}
	if !reflect.DeepEqual(shop.Jobs, want) {
		t.Errorf("tasks:\n%q\nnot\n%q", shop.Jobs, want)
	}
	if blog.Folder != "/var/www/clients/client1/web1/blog" || blog.Into != "blog" || blog.Docroot != "blog" || blog.root() != blog.Folder || blog.PHP != "8.3" || blog.Cert != "" || !blog.HTTPS || blog.Renews || !reflect.DeepEqual(blog.Skip, []string{"stats"}) {
		t.Errorf("blog: %+v", blog)
	}
	if !plain.Settings.NoPHP || plain.PHP != "" || !plain.Suspended || plain.HTTPS || len(plain.Notes) != 1 {
		t.Errorf("plain: %+v", plain)
	}
	if in, ok := shop.Inside("/var/www/clients/client1/www.shop.com/web/a"); !ok || in != "/web/a" {
		t.Errorf("%q %v", in, ok)
	}
	if _, _, err := ispConfigSitesOf(readFacts(fact("sites", "{no json"))); err == nil {
		t.Error("nothing was read, and that is no error")
	}
}

func TestISPConfigDatabasesAndRules(t *testing.T) {
	f := readFacts(ispFacts() + "db\tc1shop\t100\ndb\tc1blog\t5\ndb\tc1lone\t5\ngrant\tc1shop\tc1u\nuser\tc1u\tmysql_native_password\t" + NativeHash("pa$$ 'x") + "\n")
	sites, ids, err := ispConfigSitesOf(f)
	if err != nil {
		t.Fatal(err)
	}
	more := readFacts("size\tshop.com\t7\n" +
		fact("/var/www/clients/client1/web1/web/public/config.php", `<?php $db='c1shop'; $p='pa$$ \'x'; $l='/var/www/clients/client1/web1/web/log';`) +
		fact("/var/www/clients/client1/web1/web/public/.htaccess", "# x\n<IfModule mod_rewrite.c>\nRewriteEngine On\nRewriteRule ^index\\.php$ - [L]\nRewriteCond %{REQUEST_FILENAME} !-f\nRewriteRule . /index.php [L]\n</IfModule>\nDeny from 1.2.3.4\n") +
		fact("/var/www/clients/client1/web1/blog/wp-config.php", `define('DB_NAME', 'c1blog');`) +
		fact("/var/www/clients/client1/web1/blog/.htaccess", "RewriteRule .* - [E=HTTP_AUTHORIZATION:%{HTTP:Authorization}]\nRewriteRule ^ index.php [L]\n"))
	dbs := []ispDatabase{{1, "c1shop", "mysql"}, {1, "c1blog", "mysql"}, {1, "c1lone", "mysql"}, {1, "gone", "mysql"}, {1, "pg", "postgresql"}, {99, "other", "mysql"}}
	finishISPConfig(sites, ids, dbs, f, more)
	// The folder of the blog is next to web, below the folder of the shop.
	alone := []Site{{Domain: "shop.com", Folder: "/v/web1", Docroot: "web"}, {Domain: "blog.shop.com", Folder: "/v/web1/blog", Into: "blog", Docroot: "blog"}}
	finishISPConfig(alone, []ispID{{1, 0}, {5, 1}}, []ispDatabase{{1, "c1blog", "mysql"}}, f, readFacts(fact("/v/web1/blog/config.php", "$db = 'c1blog';")))
	if len(alone[0].Databases) != 0 || len(alone[1].Databases) != 1 {
		t.Errorf("the shop got the database of its blog: %+v", alone)
	}
	for _, s := range sites {
		got := []string{}
		for _, db := range s.Databases {
			got = append(got, db.Name)
		}
		notes := strings.Join(s.Notes, "\n")
		switch s.Domain {
		case "shop.com":
			if !reflect.DeepEqual(got, []string{"c1shop", "c1lone"}) || s.Databases[0].Users[0].Password != "pa$$ 'x" || s.Size != 7<<10 || !s.Settings.Apache {
				t.Errorf("shop: %q %+v", got, s)
			}
			for _, want := range []string{"Deny from 1.2.3.4", "config.php names a folder", "database gone was not found", "PostgreSQL"} {
				if !strings.Contains(notes, want) {
					t.Errorf("nothing about %q in:\n%s", want, notes)
				}
			}
		case "blog.shop.com":
			if !reflect.DeepEqual(got, []string{"c1blog"}) || s.Settings.Apache {
				t.Errorf("blog: %q %+v", got, s)
			}
		default:
			if len(got) > 0 {
				t.Errorf("%s: %q", s.Domain, got)
			}
		}
	}
}

func TestListsOnlyAPartOfAFolder(t *testing.T) {
	s := fakeSSH(t)
	top := t.TempDir()
	for _, name := range []string{"web/a.txt", "web/stats/n.txt", "web/x/stats/n.txt", "private/.env", "log/b.txt", "webx/c.txt", "web2"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(top, name)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(top, name), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	list := func(only, skip []string) map[string]bool {
		got := map[string]bool{}
		if err := s.List(context.Background(), top, only, skip, func(e Entry) error { got[e.Name] = true; return nil }); err != nil {
			t.Fatal(err)
		}
		return got
	}
	want := map[string]bool{"web": true, "web/a.txt": true, "web/x": true, "web/x/stats": true, "web/x/stats/n.txt": true, "private": true, "private/.env": true}
	if got := list([]string{"web", "private"}, []string{"web/stats"}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if got := list(nil, nil); len(got) != 14 {
		t.Errorf("everything: %v", got)
	}
}

// The database wants a password from root on such a server.
func TestSignsInToTheDatabasesOfISPConfig(t *testing.T) {
	s := fakeSSH(t)
	for name, text := range map[string]string{
		"php":     "#!/bin/bash\ncase \"${!#}\" in host) echo -n localhost;; user) echo -n root;; password) echo -n \"a b'\\$x\";; esac\n",
		"mariadb": "#!/bin/bash\necho \"$MYSQL_PWD $1 $2\"\n",
	} {
		if err := os.WriteFile(filepath.Join(s.Dir, name), []byte(text), 0755); err != nil {
			t.Fatal(err)
		}
	}
	script := strings.Replace(helpers, "[ -r /usr/local/ispconfig/server/lib/mysql_clientdb.conf ]", "true", 1) + "sql x y"
	if out, err := s.run(context.Background(), script); err != nil || out != "x\ta b'$x -hlocalhost -uroot\n" {
		t.Errorf("%q, %v", out, err)
	}
}
