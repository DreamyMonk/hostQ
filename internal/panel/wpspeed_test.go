package panel

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func speedTest(t *testing.T) (a *App, site Site, root string) {
	t.Helper()
	a = siteTestApp(t)
	root = filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	addTestSite(t, a, SiteMeta{Domain: "one.com", Root: root})
	put(t, filepath.Join(root, "wp-load.php"), "<?php")
	put(t, filepath.Join(root, "wp-config.php"), "<?php")
	a.cache.invalidate()
	site, _ = a.findSite("one.com")
	return a, site, root
}

func TestSpeedSwitches(t *testing.T) {
	a, site, root := speedTest(t)
	file := muPlugin(root, "hostq-speed.php")
	press := func(action string) error {
		_, err := a.speedTool(site, root, false, action)
		return err
	}
	for _, bad := range []string{"wp-speed-nonsense-on", "wp-speed-emoji", "wp-speed-emoji-maybe", "wp-speed-"} {
		if press(bad) == nil || system.FileExists(file) {
			t.Errorf("%q was taken", bad)
		}
	}
	if press("wp-speed-versions-on") != nil || press("wp-speed-heartbeat-on") != nil {
		t.Fatal("turning on")
	}
	data, _ := os.ReadFile(file)
	if on := a.speedOn(root); !on["versions"] || !on["heartbeat"] || on["emoji"] || !strings.Contains(string(data), "explode(' ', 'heartbeat versions');") {
		t.Errorf("%v\n%s", on, data)
	}
	// An old file, or one that the website changed, becomes the one of this hostQ.
	put(t, file, "<?php\n$hostq_speed = explode(' ', 'versions other');\n")
	a.refreshSpeedPlugins()
	data, _ = os.ReadFile(file)
	if string(data) != speedText(map[string]bool{"versions": true}) {
		t.Errorf("not replaced:\n%s", data)
	}
	if press("wp-speed-versions-off") != nil || system.FileExists(file) {
		t.Error("the file stays although everything is off")
	}
	a.refreshSpeedPlugins()
	if system.FileExists(file) {
		t.Error("a file that is gone comes back")
	}
	old := muPlugin(root, "hostq-measure-abc.php")
	put(t, old, "<?php")
	a.refreshSpeedPlugins()
	if !system.FileExists(old) {
		t.Error("removed while it may still measure")
	}
	past := time.Now().Add(-time.Hour)
	_ = os.Chtimes(old, past, past)
	a.refreshSpeedPlugins()
	if system.FileExists(old) {
		t.Error("a file for measuring stayed behind")
	}
}

func TestMeasuringTheFrontPage(t *testing.T) {
	a, site, root := speedTest(t)
	was := speedAsk
	defer func() { speedAsk = was }()
	files := func() []string {
		list, _ := filepath.Glob(muPlugin(root, "hostq-measure-*.php"))
		return list
	}
	asked, code, answers := []string{}, 200, []string{"900", "300", "200", "250"}
	body := func(ms string) string {
		return `noise HOSTQ-MEASURE{"ms":` + ms + `,"queries":30,"plugins":[{"name":"small","ms":2},{"name":"shop","ms":80.5},{"name":"<b>","ms":5},{"name":"odd","ms":-4}]}`
	}
	speedAsk = func(address string, https bool, token string) (int, string, error) {
		found := files()
		if len(found) != 1 {
			t.Fatal("files while measuring:", found)
		}
		data, _ := os.ReadFile(found[0])
		if !strings.Contains(string(data), "hash_equals('"+token+"'") || strings.Contains(string(data), "{{") {
			t.Error("the file does not know the word of hostQ")
		}
		asked = append(asked, address)
		return code, body(answers[(len(asked)-1)%4]), nil
	}
	r, err := a.measurePage(site, root, "https://one.com/blog")
	if err != nil || r.MS != 250 || r.Queries != 30 || len(r.Plugins) != 2 || r.Plugins[0].Name != "shop" || len(files()) != 0 {
		t.Errorf("%+v %v %v", r, err, files())
	}
	if len(asked) != 4 || asked[0] == asked[1] || !strings.HasPrefix(asked[0], "https://one.com/blog/?hostq=") {
		t.Error(asked)
	}
	// WordPress names an address that is not of this website.
	asked = nil
	if _, err := a.measurePage(site, root, "https://elsewhere.org/"); err != nil || !strings.HasPrefix(asked[0], "https://one.com/?") {
		t.Error("another website was asked", asked, err)
	}
	for c, want := range map[int]string{500: "error 500", 301: "another address"} {
		if code = c; true {
			if _, err := a.measurePage(site, root, ""); err == nil || !strings.Contains(err.Error(), want) || len(files()) != 0 {
				t.Errorf("%d: %v %v", c, err, files())
			}
		}
	}
}

func TestPageSpeed(t *testing.T) {
	a, site, root := speedTest(t)
	r, home, ok := readCount("Warning: x\nHOSTQ-COUNT" + `{"home":"https://one.com","auto":2097152,"autoTop":[{"n":"big<script>","b":1048576}],"expired":4,"versions":37}`)
	if !ok || home != "https://one.com" || !r.AutoMuch() || r.Litter() != 41 || len(r.AutoTop) != 1 {
		t.Fatalf("%+v", r)
	}
	show := func(customer any) string {
		a.cache.set(wpStateKey("one.com"), WPState{Path: root, Version: "7.2"}, time.Minute)
		data := map[string]any{"Part": "speed"}
		if customer != nil {
			data["Customer"] = customer
		}
		a.wpTab(site, data)
		if data["Part"] != "speed" || data["Speed"] == nil {
			t.Fatal(data)
		}
		w := httptest.NewRecorder()
		a.siteManager(w, httptest.NewRequest("GET", "/site?domain=one.com&tab=wordpress&part=speed", nil))
		return w.Body.String()
	}
	if page := show(nil); !strings.Contains(page, "Check now") || strings.Contains(page, "wp-speed-clean") || !strings.Contains(page, `value="wp-speed-emoji-on"`) {
		t.Error("before the first check")
	}
	r.When, r.MS, r.Queries, r.Plugins = time.Now(), 400, 30, []SpeedPlugin{{"shop", "Shop", 100}, {"tiny", "Tiny", 0.2}}
	if err := a.saveSpeed("one.com", r); err != nil {
		t.Fatal(err)
	}
	page := show("anna")
	for _, want := range []string{"<b>400 ms</b>", "Shop", "25%", "300 ms", "37 old versions", "wp-speed-clean", "big&lt;script&gt;"} {
		if !strings.Contains(page, want) {
			t.Errorf("without %q", want)
		}
	}
	if strings.Contains(page, "Tiny") || strings.Contains(page, "big<script>") {
		t.Error("too much is shown")
	}
}
