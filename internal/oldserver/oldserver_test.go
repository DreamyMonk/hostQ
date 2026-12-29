package oldserver

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

func fact(name, text string) string {
	b := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	return "file\t" + b(name) + "\t" + b(text) + "\n"
}

const nginxConf = "# hostQ managed - %s\n# hostQ php: 8.3\nserver {\n    server_name x;\n    root %r;\n}\n"

func conf(domain, root string) string {
	return fact("/etc/nginx/sites-available/"+domain, strings.NewReplacer("%s", domain, "%r", root).Replace(nginxConf)) + "on\t" + domain + "\n"
}

func TestReadsAHostQServer(t *testing.T) {
	user := siteuser.Name("shop.com")
	out := conf("shop.com", "/var/www/shop.com/htdocs") + conf("app.org", "/srv/app/public") + conf("shop.com.au", "/var/www/shop.com.au/web") +
		fact("/etc/nginx/sites-available/evil", "# hostQ managed - ../../etc\nroot /var/www/x;") + // the name is not the one of the file
		fact("/etc/hostq/sites/shop.com.json", `{"cache":true,"cacheMin":5,"smart":true,"php":"8.4","user":"`+user+`","noPrograms":true,"extensions":["soap"]}`) +
		fact("/etc/hostq/sites/shop.com.aliases.json", `["shop.net"]`) +
		fact("/etc/hostq/sites/shop.com.backend", "apache") +
		fact("/etc/hostq/sites/app.org.dbs.json", `["special"]`) +
		fact("/etc/cron.d/hostq-user-jobs", "PATH=/bin\n*/5 * * * * "+user+" php /var/www/shop.com/a.php 50\\% # hostq:1:Feed\n0 3 * * * root /bin/x /var/www/shop.com # hostq:2:Big\n") +
		"redis\thostq-redis-" + user + ".service\n" +
		"db\thostq_shop_com\t100\ndb\thostq_shop_com_au\t5\ndb\tspecial\t7\ndb\tother\t9\ndb\tnobody\t1\ndb\tmysql\t1\n" +
		`grant` + "\t" + `hostq\\_shop\\_com` + "\tshopuser\n" + "grant\thostq_shop_com\troot\n" + "grant\tother\toth\n" +
		"user\tshopuser\tmysql_native_password\t" + NativeHash("it's $ecret") + "\nuser\toth\tcaching_sha2_password\t$A$005$abc\n"
	f := readFacts(out)
	sites := hostQSitesOf(f)
	more := readFacts("size\tshop.com\t10\nsize\tapp.org\t2\n" +
		fact("/var/www/shop.com/htdocs/wp-config.php", `define( 'DB_PASSWORD', 'it\'s $ecret' ); define("DB_USER", "shopuser");`) +
		fact("/srv/app/.env", "DB_DATABASE=other\n"))
	addDatabases(sites, f, more)
	if len(sites) != 3 {
		t.Fatalf("%d websites", len(sites))
	}
	app, shop, au := sites[0], sites[1], sites[2]
	if shop.Folder != "/var/www/shop.com" || shop.Into != "" || shop.Docroot != "htdocs" || shop.PHP != "8.4" || shop.Size != 10<<10 || shop.Suspended {
		t.Errorf("shop: %+v", shop)
	}
	if app.Folder != "/srv/app" || app.Into != "htdocs" || app.Docroot != "htdocs/public" || au.Docroot != "web" {
		t.Errorf("folders: %+v, %+v", app, au)
	}
	if s := shop.Settings; !s.Cache || s.CacheMin != 5 || !s.Smart || !s.Apache || !s.Redis || s.FreePrograms || app.Settings.FreePrograms {
		t.Errorf("settings: %+v", s)
	}
	if !reflect.DeepEqual(shop.Jobs, []Job{{"Feed", "*/5 * * * *", "php /var/www/shop.com/a.php 50%"}}) || len(shop.Notes) != 1 {
		t.Errorf("tasks: %q, %q", shop.Jobs, shop.Notes)
	}
	if len(shop.Databases) != 1 || len(shop.Databases[0].Users) != 1 || shop.Databases[0].Users[0].Password != "it's $ecret" {
		t.Errorf("databases of the shop: %+v", shop.Databases)
	}
	names := []string{}
	for _, db := range app.Databases {
		names = append(names, db.Name)
	}
	if !reflect.DeepEqual(names, []string{"other", "special"}) || len(au.Databases) != 1 {
		t.Errorf("databases: %q, %+v", names, au.Databases)
	}
	if u := app.Databases[0].Users; len(u) != 1 || u[0].Hash != "" {
		t.Errorf("a checksum of another kind is of no use: %+v", u)
	}
}

func TestDumpGetsANewOwner(t *testing.T) {
	big := "INSERT INTO `t` VALUES (1,'CREATE DEFINER=`root`@`localhost` utf8mb4_0900_ai_ci" + strings.Repeat("x", 700<<10) + "DEFINER=`a`@`b`');\n"
	in := "CREATE TABLE `t` (\n  `a` text COLLATE utf8mb4_0900_ai_ci\n);\n" + big +
		"/*!50003 CREATE*/ /*!50017 DEFINER=`ro``ot`@`%`*/ /*!50003 TRIGGER x BEFORE INSERT ON t FOR EACH ROW SET @a=1 */;;\n" +
		"CREATE DEFINER=`root`@`localhost` PROCEDURE `p`()\n/*!50013 DEFINER=root@localhost SQL SECURITY DEFINER */"
	want := "CREATE TABLE `t` (\n  `a` text COLLATE utf8mb4_unicode_ci\n);\n" + big +
		"/*!50003 CREATE*/ /*!50017 */ /*!50003 TRIGGER x BEFORE INSERT ON t FOR EACH ROW SET @a=1 */;;\n" +
		"CREATE  PROCEDURE `p`()\n/*!50013  SQL SECURITY DEFINER */"
	var out bytes.Buffer
	if err := CleanDump(strings.NewReader(in), &out); err != nil || out.String() != want {
		at := 0
		for at < len(want) && at < out.Len() && want[at] == out.Bytes()[at] {
			at++
		}
		t.Errorf("%v, different from %d on", err, at)
	}
}

func TestAddressesAreChecked(t *testing.T) {
	for address, ok := range map[string]bool{"203.0.113.5": true, "old.example.com": true, "2001:db8::1": true, "-oProxyCommand=x": false, "a b": false, "a;b": false, "root@x": false, "": false} {
		if err := (Server{Address: address, Port: 22, ID: "abc123"}).Check(); (err == nil) != ok {
			t.Errorf("%q: %v", address, err)
		}
	}
	if (Server{Address: "a", Port: 0, ID: "abc123"}).Check() == nil {
		t.Error("port 0")
	}
}

// A program with the name ssh runs the scripts on this computer.
func fakeSSH(t *testing.T) Server {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("the scripts need Linux")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/bash\neval \"${!#}\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return Server{Address: "old", Port: 22, ID: "abc123", Dir: dir}
}

func TestFilesComeAcross(t *testing.T) {
	s, ctx := fakeSSH(t), context.Background()
	folder := filepath.Join(t.TempDir(), "it's a folder")
	texts := map[string]string{"-dash": "a", "a b/new\nline": "b", "$(id)": "", "plain": strings.Repeat("z", 100000)}
	for name, text := range texts {
		p := filepath.Join(folder, name)
		_ = os.MkdirAll(filepath.Dir(p), 0755)
		if err := os.WriteFile(p, []byte(text), 0640); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(p, time.Unix(1700000000, 5e8), time.Unix(1700000000, 5e8))
	}
	_ = os.Symlink("plain", filepath.Join(folder, "link"))
	names, kinds := "gone\x00", ""
	err := s.List(ctx, folder, nil, nil, func(e Entry) error {
		kinds += e.Kind
		if e.Kind == "f" {
			names += e.Name + "\x00"
			if e.Time != 1700000000 || e.Mode != 0640 || e.Size != int64(len(texts[e.Name])) {
				t.Errorf("%+v", e)
			}
		}
		if e.Kind == "l" && e.Link != "plain" {
			t.Errorf("%+v", e)
		}
		return nil
	})
	if err != nil || len(kinds) != 6 {
		t.Fatalf("%q, %v", kinds, err)
	}
	got := map[string]string{}
	err = s.Fetch(ctx, folder, strings.NewReader(names), func(h *tar.Header, r io.Reader) error {
		data, err := io.ReadAll(r)
		got[h.Name] = string(data)
		return err
	})
	if err != nil || !reflect.DeepEqual(got, texts) {
		t.Errorf("%d files, %v", len(got), err)
	}
	if err := s.List(ctx, "/does/not/exist", nil, nil, func(Entry) error { return nil }); err == nil {
		t.Error("a folder that is missing is not an empty one")
	}
	cert, key, err := s.ReadPair(ctx, filepath.Join(folder, "-dash"), filepath.Join(folder, "plain"))
	if err != nil || string(cert) != "a" || len(key) != 100000 {
		t.Errorf("%q, %d, %v", cert, len(key), err)
	}
}
