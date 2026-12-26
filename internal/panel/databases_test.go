package panel

import (
	"archive/zip"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestDatabasesBelongToOneSite(t *testing.T) {
	domains := []string{"shop.com", "shop.com.au", "a.com"}
	names := []string{"hostq_shop_com", "hostq_shop_com_au", "hostq_shop_com_blog", "hostq_a_com", "legacy", "linked"}
	linked := map[string]map[string]bool{"a.com": {"linked": true}}
	got := siteDatabases("shop.com", names, domains, linked, map[string]bool{"hostq_a_com": true, "legacy": true, "linked": true})
	if want := []string{"hostq_shop_com", "hostq_shop_com_blog", "legacy"}; !reflect.DeepEqual(got, want) {
		t.Errorf("shop.com has %v, want %v", got, want)
	}
	if g := grantSQL("hostq_a_com", "u"); !strings.Contains(g, `hostq\_a\_com`) {
		t.Errorf("the grant also matches other databases: %s", g)
	}
	if got := freeDBName("hostq_a_com", names); got != "hostq_a_com_2" {
		t.Errorf("freeDBName = %s", got)
	}
	if s := sqlString(`a'b\c`); s == `'a'b\c'` || strings.Count(s, "'")%2 != 0 && !strings.Contains(s, `\'`) {
		t.Errorf("quote not escaped: %s", s)
	}
	if a, b := dbUserFor("hostq_"+strings.Repeat("x", 40)+"a"), dbUserFor("hostq_"+strings.Repeat("x", 40)+"b"); a == b || len(a) > 32 {
		t.Errorf("long names share a user: %s %s", a, b)
	}
}

func TestCopyOfASiteDoesNotOwnTheDatabase(t *testing.T) {
	a := siteTestApp(t)
	config := "<?php define( 'DB_NAME', 'livedb' );"
	for _, d := range []string{"shop.com", "staging.shop.com"} {
		addTestSite(t, a, SiteMeta{Domain: d})
		put(t, filepath.Join(a.cfg.WebRoot, d, "htdocs", "wp-config.php"), config)
	}
	if got := a.sharedWith("staging.shop.com", "livedb"); got != "shop.com" {
		t.Errorf("sharedWith = %q", got)
	}
	if a.ownsDatabase("staging.shop.com", "livedb") {
		t.Error("a name in wp-config.php makes the copy the owner")
	}
	site, _ := a.findSite("staging.shop.com")
	archive := filepath.Join(t.TempDir(), "b.zip")
	f, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range map[string]string{"manifest.json": `{"databases":"livedb"}`, "database.sql": "x", "files/new.php": "x"} {
		if err := addZipBytes(zw, name, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	_ = zw.Close()
	_ = f.Close()
	if err := a.restoreBackup(site, archive, "full"); err == nil || !strings.Contains(err.Error(), "shop.com") {
		t.Errorf("restoring the copy would overwrite the live database: %v", err)
	}
	if system.FileExists(filepath.Join(site.Root, "new.php")) {
		t.Error("files were restored although nothing should be")
	}
	if err := a.attachDBToSite("staging.shop.com", "livedb"); err != nil {
		t.Fatal(err)
	}
	if !a.ownsDatabase("staging.shop.com", "livedb") || a.sharedWith("shop.com", "livedb") != "staging.shop.com" {
		t.Error("the operator's link is ignored")
	}
}

func TestPasswordsStayOutOfAddresses(t *testing.T) {
	id := keepSecretNote(map[string]string{"Password": "s3cret"})
	if strings.Contains(id, "s3cret") {
		t.Fatal("the id holds the password")
	}
	data := map[string]any{}
	addSecretNote(httptest.NewRequest("GET", "/databases?note="+id, nil), data)
	if data["Password"] != "s3cret" {
		t.Errorf("note not shown: %v", data)
	}
	data = map[string]any{}
	addSecretNote(httptest.NewRequest("GET", "/databases?password=x&note=wrong", nil), data)
	if data["Password"] != nil {
		t.Errorf("values from the address were shown: %v", data)
	}
}

func TestDatabaseServersOwnUsersAreSafe(t *testing.T) {
	for _, name := range []string{"root", "ROOT", " root ", "mysql", "mariadb.sys", "debian-sys-maint", "phpmyadmin"} {
		if got := safeDBUser(name); got != "" {
			t.Errorf("%q can be changed as %q", name, got)
		}
	}
	if safeDBUser("hostq_one_com") != "hostq_one_com" {
		t.Error("a website's user is refused")
	}
}

func TestSQLValuesCannotBreakOut(t *testing.T) {
	for in, want := range map[string]string{`a'; DROP DATABASE x; --`: `'a''; DROP DATABASE x; --'`, `a\' OR 1=1`: `'a\\'' OR 1=1'`} {
		if got := sqlString(in); got != want {
			t.Errorf("sqlString(%s) = %s, want %s", in, got, want)
		}
	}
	if got := sqlIdent("a`; DROP DATABASE x"); got != "`a``; DROP DATABASE x`" {
		t.Error(got)
	}
	for _, name := range []string{"mysql", "information_schema", "x; DROP DATABASE y", "../x", ""} {
		if got := pickDB(name, []string{"hostq_one_com"}); got != "" {
			t.Errorf("%q picked %s", name, got)
		}
	}
	if u := safeDBUser("x' IDENTIFIED BY 'y"); strings.ContainsAny(u, "' ") {
		t.Error(u)
	}
}
