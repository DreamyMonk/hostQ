package panel

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

const goodPage = "<html><body>A shop with things in it. <a href='/about/'>About</a> <a href=\"https://one.com/cart/\">Cart</a> <a href='https://other.com/x/'>X</a> <a href='/file.pdf'>PDF</a> <a href='/about'>About</a></body></html>"

func TestPagesThatAnUpdateBroke(t *testing.T) {
	long := strings.Repeat("word ", 1000)
	ok := lookOf("https://one.com/", 200, "<html>"+long+"</html>")
	for name, c := range map[string]struct {
		now   pageLook
		wrong bool
	}{
		"the same":         {ok, false},
		"shorter":          {lookOf("", 200, "<html>"+long[:3000]+"</html>"), false},
		"no answer":        {pageLook{}, true},
		"error 500":        {lookOf("", 500, "<html>There has been a critical error on this website.</html>"), true},
		"another address":  {lookOf("", 302, ""), true},
		"an error of PHP":  {lookOf("", 200, "<br />\n<b>Fatal error</b>:  Uncaught Error: x in y</html>"+long), true},
		"half a page":      {lookOf("", 200, "<html>"+long), true},
		"almost empty":     {lookOf("", 200, "<html></html>"), true},
		"text about a bug": {lookOf("", 200, "<html>How to solve a fatal error: read on. "+long+"</html>"), false},
	} {
		if why := c.now.worseThan(ok); (why != "") != c.wrong {
			t.Errorf("%s: %q", name, why)
		}
	}
	broken := lookOf("", 500, "")
	if why := (pageLook{}).worseThan(broken); why != "" {
		t.Errorf("blames the update for a page that was broken before: %s", why)
	}
	if got := strings.Join(pagesToCheck("https://one.com/", goodPage), " "); got != "https://one.com/about/" {
		t.Errorf("checks %s", got)
	}
}

// updateSite is a website with two plugins that want an update. bad breaks the page.
func updateSite(t *testing.T, more map[string]string) (a *App, site Site, root string, calls func() string) {
	t.Helper()
	a = siteTestApp(t)
	site, root = wpTestSite(t, a)
	put(t, filepath.Join(root, "wp-config.php"), "<?php") // no database to save
	plugin := func(name string) string { return filepath.Join(root, "wp-content", "plugins", name, "v") }
	put(t, plugin("good"), "1.0")
	put(t, plugin("bad"), "1.0")
	put(t, filepath.Join(filepath.Dir(plugin("bad")), "lib", "only-old.php"), "<?php")
	answers := map[string]string{
		"plugin list":                     `[{"name":"bad","title":"Bad","status":"active","version":"1.0","update_version":"2.0"},{"name":"good","title":"Good","status":"active","version":"1.0","update_version":"1.1"},{"name":"hostq","status":"must-use","version":"1","update_version":"2"}]`,
		"theme list":                      `[]`,
		"option get home":                 "http://one.com",
		"plugin update good":              ">" + plugin("good") + "\n1.1",
		"plugin update bad":               ">" + plugin("bad") + "\n2.0",
		"plugin get good --field=version": "@" + plugin("good"),
		"plugin get bad --field=version":  "@" + plugin("bad"),
		"option get siteurl":              "http://one.com",
		"core check-update":               "",
	}
	for k, v := range more {
		answers[k] = v
	}
	calls = fakeWP(t, answers)
	askWas, waitWas := speedAsk, updateWait
	updateWait = time.Millisecond
	speedAsk = func(address string, _ bool, _ string) (int, string, error) {
		if !strings.Contains(address, "?hostq=") {
			t.Errorf("%s can be a stored page", address)
		}
		if text(plugin("bad")) == "2.0" && strings.Contains(address, "/about/") {
			return 500, "", nil
		}
		return 200, goodPage, nil
	}
	t.Cleanup(func() { speedAsk, updateWait = askWas, waitWas })
	return a, site, root, calls
}

func TestABadUpdateGoesBack(t *testing.T) {
	a, site, root, calls := updateSite(t, nil)
	msg, err := a.safeUpdate(site, root, false, "wp-update-all", "")
	if err != nil {
		t.Fatal(err)
	}
	r := a.loadUpdates("one.com")
	if len(r.Items) != 2 || r.Items[0].State != "back" || r.Items[1].State != "ok" || !r.Trouble() || r.Broken != "" || r.Unchecked != "" {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(msg, "1 update done") || !strings.Contains(msg, "Bad is back at version 1.0, because the page /about/ answered with error 500") {
		t.Error(msg)
	}
	dir := filepath.Join(root, "wp-content", "plugins")
	if text(filepath.Join(dir, "bad", "v")) != "1.0" || text(filepath.Join(dir, "good", "v")) != "1.1" || !system.FileExists(filepath.Join(dir, "bad", "lib", "only-old.php")) {
		t.Error("the files are not what the message says")
	}
	if r.Backup == "" || len(a.listBackups("one.com")) != 1 {
		t.Errorf("backup %q", r.Backup)
	}
	if left, _ := filepath.Glob(filepath.Join(a.cfg.DataDir, "updates", "undo-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	if strings.Contains(calls(), "update hostq") {
		t.Error("updates a plugin that WordPress loads by itself")
	}
	data := map[string]any{"Part": "plugins"}
	if a.wpTab(site, data); data["Updated"].(UpdateReport).count("back") != 1 {
		t.Error("the page does not know")
	}
}

func TestOneUpdate(t *testing.T) {
	a, site, root, _ := updateSite(t, nil)
	msg, err := a.safeUpdate(site, root, true, "wp-plugin-update", "good")
	if err != nil || !strings.Contains(msg, "still works") || len(a.loadUpdates("one.com").Items) != 1 {
		t.Errorf("%q %v", msg, err)
	}
	if _, err := a.safeUpdate(site, root, true, "wp-plugin-update", "bad"); err == nil || !strings.Contains(err.Error(), "is back at version 1.0") {
		t.Errorf("%v", err)
	}
	for _, name := range []string{"unknown", "../good", ""} {
		if msg, err := a.safeUpdate(site, root, false, "wp-plugin-update", name); err != nil || msg != "There is no update waiting." {
			t.Errorf("%q: %q %v", name, msg, err)
		}
	}
}

func TestUpdatesThatDoNothing(t *testing.T) {
	a, site, root, _ := updateSite(t, map[string]string{"plugin update bad": "!Error: No licence", "plugin update good": "Success"})
	put(t, filepath.Join(root, ".maintenance"), "<?php")
	_, err := a.safeUpdate(site, root, false, "wp-update-all", "")
	if err == nil || !strings.Contains(err.Error(), "No licence") || !strings.Contains(err.Error(), "WordPress left it at version 1.0") {
		t.Errorf("%v", err)
	}
	if system.PathTaken(filepath.Join(root, ".maintenance")) {
		t.Error("the website stays closed")
	}
	if !system.FileExists(filepath.Join(root, "wp-content", "plugins", "bad", "lib", "only-old.php")) {
		t.Error("files are gone")
	}
}

func TestTheReasonOfAFailedUpdate(t *testing.T) {
	out := "Enabling Maintenance mode...\nWarning: Undefined variable $x in /var/www/x.php on line 9\nWarning: Could not create directory. \"/x/upgrade\"\nname\told_version\nshop\t1\nError: No plugins updated (1 failed).\nSome files of this website do not belong to it. Use Fix permissions on the website, then try again."
	want := "Could not create directory. \"/x/upgrade\" Some files of this website do not belong to it. Use Fix permissions on the website, then try again."
	if got := updateError(out, errors.New("exit status 1")).Error(); got != want {
		t.Errorf("%q", got)
	}
	if got := updateError("odd words", errors.New("exit status 1")).Error(); !strings.Contains(got, "odd words") {
		t.Errorf("%q", got)
	}
}

func TestTheReasonOfACrash(t *testing.T) {
	for out, want := range map[string]string{
		"Error: There has been a critical error on this website.\n\nUncaught Error: Call to undefined function nowhere() in /var/www/one.com/htdocs/wp-content/mu-plugins/breaks.php:1\nStack trace:\n#0 {main}\n": "a plugin or theme crashed: Call to undefined function nowhere()",
		"Error: Could not update option 'siteurl'.": "Could not update option 'siteurl'.",
	} {
		if got := wpReason(out, errors.New("exit status 1")).Error(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

func TestUpdatesWithoutACheck(t *testing.T) {
	a, site, root, _ := updateSite(t, nil)
	speedAsk = func(string, bool, string) (int, string, error) { return 0, "", errors.New("down") }
	msg, err := a.safeUpdate(site, root, false, "wp-update-all", "")
	if err != nil || strings.Contains(msg, "still works") || !strings.Contains(msg, "Look at it yourself") {
		t.Errorf("%q %v", msg, err)
	}
	if text(filepath.Join(root, "wp-content", "plugins", "bad", "v")) != "2.0" {
		t.Error("taken back without a reason")
	}
}

func TestTheOldWordPressComesBack(t *testing.T) {
	a := siteTestApp(t)
	_, root := wpTestSite(t, a)
	put(t, filepath.Join(root, "index.php"), "old")
	put(t, filepath.Join(root, "wp-admin", "a.php"), "old")
	put(t, filepath.Join(root, "own.php"), "mine")
	put(t, filepath.Join(root, "wp-content", "uploads", "a.jpg"), "picture")
	base, names, err := a.updateFiles(root, WPUpdate{Kind: "core"})
	if err != nil || system.Has(names, "wp-config.php") || system.Has(names, "own.php") || system.Has(names, "wp-content") || !system.Has(names, "wp-includes") || !system.Has(names, "wp-load.php") {
		t.Fatalf("%v %v", names, err)
	}
	old, err := a.keepForUndo(base, names)
	if err != nil {
		t.Fatal(err)
	}
	if !old.same() {
		t.Error("nothing has changed yet")
	}
	put(t, filepath.Join(root, "index.php"), "newer")
	if old.same() {
		t.Error("does not see the change")
	}
	put(t, filepath.Join(root, "wp-admin", "b.php"), "new")
	put(t, filepath.Join(root, "own.php"), "mine, later")
	if err := old.back(); err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(root, "index.php")) != "old" || text(filepath.Join(root, "wp-admin", "a.php")) != "old" || system.PathTaken(filepath.Join(root, "wp-admin", "b.php")) {
		t.Error("the old WordPress is not complete")
	}
	if text(filepath.Join(root, "own.php")) != "mine, later" || text(filepath.Join(root, "wp-content", "uploads", "a.jpg")) != "picture" {
		t.Error("other files changed")
	}
	if left, _ := filepath.Glob(filepath.Join(root, ".hostq-undo-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	past := time.Now().Add(-3 * time.Hour)
	_ = os.Chtimes(old.file, past, past)
	if a.dropUndo(); system.PathTaken(old.file) {
		t.Error("an old copy stays")
	}
}

func TestFilesMoveTogether(t *testing.T) {
	dir := t.TempDir()
	in := func(p string) string { return filepath.Join(dir, filepath.FromSlash(p)) }
	for p, s := range map[string]string{"base/a": "new", "base/b": "new", "base/more": "new", "old/a": "old", "old/b": "old", "aside/x": ""} {
		put(t, in(p), s)
	}
	put(t, in("aside/b/c"), "in the way")
	if err := swapFiles(in("base"), in("old"), in("aside"), []string{"a", "b"}); err == nil || text(in("base/a")) != "new" || text(in("base/b")) != "new" {
		t.Errorf("half of it moved: %v", err)
	}
	if err := swapFiles(in("base"), in("old"), in("aside"), []string{"a", "more"}); err != nil || text(in("base/a")) != "old" || system.PathTaken(in("base/more")) {
		t.Errorf("%v", err)
	}
}
