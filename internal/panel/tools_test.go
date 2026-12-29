package panel

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/ui"
)

// toolsApp has a customer with tools on mine.com, and other.com that belongs to
// somebody else.
func toolsApp(t *testing.T) (*App, Customer) {
	a, c := customerTestApp(t)
	for _, d := range []string{"mine.com", "other.com"} {
		if err := a.saveSiteMeta(SiteMeta{Domain: d, PHPVersion: "8.4", User: siteuser.Name(d)}); err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(a.cfg.WebRoot, d, "htdocs", "index.php"), "code of "+d)
	}
	listTestSites(a)
	if err := a.editCustomer(c.Username, func(c *Customer) error { c.Tools = true; return nil }); err != nil {
		t.Fatal(err)
	}
	c, _ = a.findCustomer(c.Username)
	backupsWas := siteBackupDir
	siteBackupDir = t.TempDir()
	asideWas := quarantineDir
	quarantineDir = t.TempDir()
	t.Cleanup(func() { quarantineDir = asideWas })
	t.Cleanup(func() { siteBackupDir = backupsWas })
	runsWas := siteuser.FolderRunsAs
	siteuser.FolderRunsAs = func(string, string) bool { return true }
	t.Cleanup(func() { siteuser.FolderRunsAs = runsWas })
	hostqWas, etcWas, fpmWas, sizeWas := hostqCronFile, phpEtcDir, phpFPMDir, measureFolder
	hostqCronFile, phpEtcDir, phpFPMDir = filepath.Join(t.TempDir(), "cron"), t.TempDir(), t.TempDir()
	measureFolder = func(string) (int64, error) { return 10 * mb, nil }
	t.Cleanup(func() { hostqCronFile, phpEtcDir, phpFPMDir, measureFolder = hostqWas, etcWas, fpmWas, sizeWas })
	return a, c
}

// listTestSites stands in for the Nginx files of the websites. Measuring a
// website forgets the list.
func listTestSites(a *App) {
	a.cache.set("sites", []Site{{Domain: "mine.com", Enabled: true, PHPVersion: "8.4", Root: filepath.Join(a.cfg.WebRoot, "mine.com", "htdocs")},
		{Domain: "other.com", Enabled: true, PHPVersion: "8.4", Root: filepath.Join(a.cfg.WebRoot, "other.com", "htdocs")}}, time.Hour)
}

func TestCustomerFilesStayInside(t *testing.T) {
	a, c := toolsApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	get := func(target string) *httptest.ResponseRecorder { w, _ := ask(a, cookie, "GET", target, nil); return w }
	if w := get("/files?path=/mine.com/htdocs"); w.Code != 200 || !strings.Contains(w.Body.String(), "index.php") || strings.Contains(w.Body.String(), "other.com") || strings.Contains(w.Body.String(), "/var/www") {
		t.Fatalf("own files: %d", w.Code)
	}
	if w := get("/file-edit?path=/mine.com/htdocs/index.php"); w.Code != 200 || !strings.Contains(w.Body.String(), "code of mine.com") {
		t.Fatalf("own file: %d", w.Code)
	}
	for _, target := range []string{
		"/files", "/files?path=/", "/files?path=/other.com/htdocs", "/files?path=/mine.com/../other.com/htdocs", "/files?path=/mine.com/htdocs/../../other.com",
		"/files?path=/mine.com.evil", "/files?path=/mine.com&download=/other.com/htdocs/index.php", "/files?download=/other.com/htdocs/index.php",
		"/files?path=/mine.com&download=/mine.com/../other.com/htdocs/index.php", "/file-edit?path=/other.com/htdocs/index.php", "/file-edit?path=/mine.com/../other.com/htdocs/index.php",
		"/file-edit?path=%5cother.com%5chtdocs%5cindex.php", "/api/dirs", "/api/dirs?path=/", "/api/dirs?path=/other.com", "/api/dirs?path=/mine.com/../other.com",
	} {
		if w := get(target); w.Code == 200 || strings.Contains(w.Body.String(), "code of other") {
			t.Errorf("GET %s answered %d", target, w.Code)
		}
	}
	other, mine := filepath.Join(a.cfg.WebRoot, "other.com", "htdocs", "index.php"), filepath.Join(a.cfg.WebRoot, "mine.com", "htdocs", "index.php")
	post := func(path string, form url.Values) *httptest.ResponseRecorder {
		w, _ := ask(a, cookie, "POST", path, form)
		return w
	}
	ok := func(w *httptest.ResponseRecorder) bool {
		return w.Code == http.StatusSeeOther && w.Header().Get(resultHeader) != "failed"
	}
	for _, f := range []url.Values{
		{"action": {"delete"}, "path": {"/other.com/htdocs"}, "target": {"/other.com/htdocs/index.php"}},
		{"action": {"delete"}, "path": {"/mine.com/htdocs"}, "target": {"/other.com/htdocs/index.php"}},
		{"action": {"delete"}, "path": {"/mine.com"}, "target": {"/mine.com"}},
		{"action": {"bulk-delete"}, "path": {"/mine.com/htdocs"}, "target": {"/mine.com/htdocs/none", "/other.com/htdocs/index.php"}},
		{"action": {"move"}, "path": {"/mine.com/htdocs"}, "target": {"/other.com/htdocs/index.php"}, "dest": {"/mine.com/htdocs/stolen.php"}},
		{"action": {"copy"}, "path": {"/mine.com/htdocs"}, "target": {"/other.com/htdocs/index.php"}, "dest": {"/mine.com/htdocs/stolen.php"}},
		{"action": {"copy"}, "path": {"/mine.com/htdocs"}, "target": {"/mine.com/htdocs/index.php"}, "dest": {"/other.com/htdocs/planted.php"}},
		{"action": {"bulk-copy"}, "path": {"/mine.com/htdocs"}, "target": {"/mine.com/htdocs/index.php"}, "dest": {"/other.com/htdocs"}},
		{"action": {"bulk-move"}, "path": {"/mine.com/htdocs"}, "target": {"/mine.com/htdocs/index.php"}, "dest": {"/mine.com/../other.com/htdocs"}},
		{"action": {"rename"}, "path": {"/mine.com/htdocs"}, "target": {"/mine.com/htdocs/index.php"}, "dest": {"../../other.com/planted.php"}},
		{"action": {"chown"}, "path": {"/mine.com/htdocs"}, "target": {"/mine.com/htdocs/index.php"}},
	} {
		if w := post("/files", f); ok(w) {
			t.Errorf("accepted %v: %s", f, w.Header().Get("Location"))
		}
	}
	if ok(post("/file-edit", url.Values{"path": {"/other.com/htdocs/index.php"}, "content": {"hacked"}})) {
		t.Error("saved a file of another website")
	}
	for path, want := range map[string]string{other: "code of other.com", mine: "code of mine.com"} {
		if data, _ := os.ReadFile(path); string(data) != want {
			t.Errorf("%s holds %q", path, data)
		}
	}
	left, _ := filepath.Glob(filepath.Join(a.cfg.WebRoot, "*", "htdocs", "*"))
	if len(left) != 2 {
		t.Errorf("files after the attacks: %v", left)
	}
	if w := post("/files", url.Values{"action": {"mkdir"}, "path": {"/mine.com/htdocs"}, "name": {"new"}}); !ok(w) {
		t.Errorf("own folder: %d %s", w.Code, w.Header().Get("Location"))
	}
}

func upload(a *App, cookie *http.Cookie, path string, size int) *httptest.ResponseRecorder {
	listTestSites(a)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("action", "upload")
	_ = form.WriteField("path", "/other.com/htdocs") // must be ignored
	part, _ := form.CreateFormFile("upload", "up.txt")
	_, _ = io.WriteString(part, strings.Repeat("x", size))
	_ = form.Close()
	r := httptest.NewRequest("POST", "/files?path="+url.QueryEscape(path), &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	a.requireAuth(func(http.ResponseWriter, *http.Request) {})(w, r)
	return w
}

func TestCustomerUploadAndDiskLimit(t *testing.T) {
	a, c := toolsApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	there := func(d string) bool { return system.FileExists(filepath.Join(a.cfg.WebRoot, d, "htdocs", "up.txt")) }
	if w := upload(a, cookie, "/other.com/htdocs", 5); w.Code != http.StatusForbidden || there("other.com") {
		t.Errorf("upload to another website: %d", w.Code)
	}
	limit := func(m int) { _ = a.editCustomer("anna", func(c *Customer) error { c.DiskMB = m; return nil }) }
	limit(5) // 10 MB are used
	if w := upload(a, cookie, "/mine.com/htdocs", 5); w.Header().Get(resultHeader) != "failed" || there("mine.com") {
		t.Error("a full website took an upload")
	}
	if err := a.roomFor("mine.com", 0); err == nil {
		t.Error("a full website has room")
	}
	limit(11)
	if w := upload(a, cookie, "/mine.com/htdocs", 2<<20); w.Header().Get(resultHeader) != "failed" || there("mine.com") {
		t.Errorf("an upload bigger than the space that is left: %d %s %s", w.Code, w.Header(), w.Body)
	}
	if w := upload(a, cookie, "/mine.com/htdocs", 5); w.Header().Get(resultHeader) == "failed" || !there("mine.com") || there("other.com") {
		t.Errorf("a small upload failed: %d %s %s", w.Code, w.Header(), w.Body)
	}
	limit(0)
	if left, err := a.diskLeft("mine.com"); left != -1 || err != nil {
		t.Errorf("no limit gives %d %v", left, err)
	}
}

func TestCustomerToolPages(t *testing.T) {
	a, c := toolsApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	for _, tab := range []string{"overview", "database", "wordpress", "php", "cron", "ssl", "backups", "cache", "analytics", "usage", "logs", "domains", "doctor", "security", "nginx"} {
		w, _ := ask(a, cookie, "GET", "/site?domain=mine.com&tab="+tab, nil)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, "</html>") || !strings.Contains(body, "Scheduled tasks") {
			t.Errorf("%s: %d %.200s", tab, w.Code, body)
		}
		for _, no := range []string{"other.com", panelVersion, "Administrator", "/var/", "/etc/", a.cfg.WebRoot, `href="/services`, `href="/firewall`, `href="/php`, `href="/cron`, `href="/databases`, `href="/wordpress`, ">Admin<"} {
			if strings.Contains(body, no) {
				t.Errorf("%s shows %q", tab, no)
			}
		}
		visible := regexp.MustCompile(`(?s)<(script|style).*?</(script|style)>|<[^>]*>`).ReplaceAllString(body, "")
		if strings.ContainsAny(visible, "<>") || strings.Contains(visible, "class=") {
			t.Errorf("%s shows pieces of HTML as text", tab)
		}
		for _, tag := range []string{"div", "nav", "form", "table", "main"} {
			if open, closed := len(regexp.MustCompile("<"+tag+"[ >]").FindAllString(body, -1)), strings.Count(body, "</"+tag+">"); open != closed {
				t.Errorf("%s: %d <%s> but %d closed", tab, open, tag, closed)
			}
		}
		if n := strings.Count(body[strings.Index(body, "side-scroll"):strings.Index(body, "side-foot")], `aria-current="page"`); n != 1 {
			t.Errorf("%s: %d active in the menu", tab, n)
		}
	}
	// Without the tools, or on a website without its own user, nothing opens.
	check := func(why string) {
		for _, p := range []string{"/files?path=/mine.com/htdocs", "/file-edit?path=/mine.com/htdocs/index.php", "/api/dirs?path=/mine.com"} {
			if w, _ := ask(a, cookie, "GET", p, nil); w.Code == 200 {
				t.Errorf("%s: %s opens", why, p)
			}
		}
		for _, action := range []string{"cron-add", "php-version", "db-create", "wp-update-all"} {
			if w, _ := ask(a, cookie, "POST", "/site-tool", url.Values{"domain": {"mine.com"}, "action": {action}}); w.Code != http.StatusForbidden {
				t.Errorf("%s: %s answers %d", why, action, w.Code)
			}
		}
	}
	_ = a.saveSiteMeta(SiteMeta{Domain: "mine.com", PHPVersion: "8.4"})
	check("no own user")
	if w, _ := ask(a, cookie, "GET", "/site?domain=mine.com&tab=php", nil); !strings.Contains(w.Body.String(), "Not available yet") {
		t.Error("the page does not say why")
	}
	_ = a.saveSiteMeta(SiteMeta{Domain: "mine.com", PHPVersion: "8.4", User: siteuser.Name("mine.com")})
	_ = a.editCustomer("anna", func(c *Customer) error { c.Tools = false; return nil })
	check("no tools")
}

func TestCustomerTasks(t *testing.T) {
	a, c := toolsApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	theirs := CronJob{ID: "77", Name: "root job", User: "root", Schedule: "0 3 * * *", Command: "run /x/mine.com/clean", Source: "managed"}
	if err := a.addCronJob(theirs); err != nil {
		t.Fatal(err)
	}
	form := func(extra url.Values) url.Values {
		v := url.Values{"domain": {"mine.com"}, "action": {"cron-add"}, "name": {"n"}, "command": {"php htdocs/cron.php"}, "minute": {"0"}, "hour": {"*"}, "day": {"*"}, "month": {"*"}, "weekday": {"*"}}
		for k := range extra {
			v[k] = extra[k]
		}
		return v
	}
	post := func(v url.Values) { ask(a, cookie, "POST", "/site-tool", v) }
	post(form(url.Values{"user": {"root"}}))
	post(form(url.Values{"command": {"echo a\n* * * * * root id"}}))
	jobs := a.listCronJobs()
	for _, j := range jobs {
		if j.ID != "77" && (j.User != siteuser.Name("mine.com") || !strings.HasPrefix(j.Command, a.cronPrefix("mine.com"))) {
			t.Errorf("a customer's task runs as %s: %s", j.User, j.Command)
		}
	}
	data, _ := os.ReadFile(hostqCronFile)
	if n := len(regexp.MustCompile(`(?m)^(\S+ +){5}root `).FindAll(data, -1)); n != 1 {
		t.Errorf("%d root tasks: %s", n, data)
	}
	w, _ := ask(a, cookie, "GET", "/site?domain=mine.com&tab=cron", nil)
	if strings.Contains(w.Body.String(), "root job") || !strings.Contains(w.Body.String(), "php htdocs/cron.php") {
		t.Error("the list of tasks is wrong")
	}
	post(url.Values{"domain": {"mine.com"}, "action": {"cron-delete"}, "id": {"77"}})
	for i := 0; i < maxSiteCrons+3; i++ {
		post(form(nil))
	}
	if n := len(a.siteCrons("mine.com", true)); n != maxSiteCrons {
		t.Errorf("%d tasks", n)
	}
	if n := len(a.siteCrons("mine.com", false)); n != maxSiteCrons+1 {
		t.Errorf("the administrator sees %d tasks, or the root task was deleted", n)
	}
}

func TestPHPPolicy(t *testing.T) {
	a, _ := toolsApp(t)
	for _, v := range []string{"8.2", "8.3", "8.4"} {
		put(t, filepath.Join(phpFPMDir, "php-fpm"+v), "")
	}
	for _, f := range []string{"mods-available/gd.ini", "mods-available/redis.ini", "mods-available/xdebug.ini", "mods-available/soap.ini", "fpm/conf.d/20-gd.ini"} {
		put(t, filepath.Join(phpEtcDir, "8.4", filepath.FromSlash(f)), "")
	}
	if err := a.savePHPPolicy(PHPPolicy{Default: "8.3", Hidden: []string{"8.2"}, Extras: map[string][]string{"8.4": {"redis", "xdebug", "gd", "gone"}}}); err != nil {
		t.Fatal(err)
	}
	if got := a.newSitePHP(); got != "8.3" {
		t.Errorf("new websites get %s", got)
	}
	if got := strings.Join(a.offeredPHP("8.4", true), " "); got != "8.4 8.3" {
		t.Errorf("customers may choose %s", got)
	}
	if got := strings.Join(a.offeredPHP("8.2", true), " "); got != "8.4 8.3 8.2" {
		t.Errorf("the used version is missing: %s", got)
	}
	if got := strings.Join(a.offeredPHP("8.4", false), " "); got != "8.4 8.3 8.2" {
		t.Errorf("the administrator may choose %s", got)
	}
	// gd is on for all, xdebug cannot be loaded for one website, gone is not there.
	if got := strings.Join(a.choosableExtensions("8.4"), " "); got != "redis" {
		t.Errorf("choosable: %s", got)
	}
	if got := strings.Join(a.loadedExtensions(SiteMeta{PHPVersion: "8.4", Extensions: []string{"soap", "redis"}}), " "); got != "redis" {
		t.Errorf("a website loads %s", got)
	}
	states := map[string]string{}
	for _, r := range a.phpExtRows("8.4") {
		states[r.Name] = r.State
	}
	if states["gd"] != "all" || states["redis"] != "choose" || states["soap"] != "off" {
		t.Errorf("%v", states)
	}
	w := httptest.NewRecorder()
	a.php(w, httptest.NewRequest("GET", "/php?v=8.4", nil))
	for _, want := range []string{`name="ext_redis" value="choose" aria-label="Websites may choose redis" checked`, `value="8.3" aria-label="PHP 8.3 for new websites" checked`, "</html>"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("PHP page lacks %s", want)
		}
	}
}

func TestCustomerPHPValues(t *testing.T) {
	for _, ok := range [][2]string{{"memory_limit", "256M"}, {"memory_limit", ""}, {"date.timezone", "Europe/Berlin"}, {"date.timezone", "UTC"}, {"date.timezone", "Etc/GMT+5"}, {"max_execution_time", "300"}, {"display_errors", "Off"}} {
		if err := checkPHPValue(ok[0], ok[1]); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range [][2]string{{"memory_limit", "4G"}, {"memory_limit", "-1"}, {"memory_limit", "1M\nopen_basedir=/"}, {"date.timezone", `UTC";}`}, {"date.timezone", "UTC\nx=1"}, {"max_execution_time", "0"},
		{"max_execution_time", "99999"}, {"max_execution_time", "5;"}, {"display_errors", "$x"}, {"open_basedir", "/"}, {"auto_prepend_file", "/x"}} {
		if checkPHPValue(bad[0], bad[1]) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestAdminPHPValues(t *testing.T) {
	for _, ok := range [][2]string{{"memory_limit", "4G"}, {"memory_limit", "-1"}, {"max_execution_time", "0"}, {"display_errors", "On"}, {"upload_max_filesize", ""}} {
		if err := adminPHPValue(ok[0], ok[1]); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range [][2]string{{"memory_limit", "256 m"}, {"memory_limit", "1M\nopen_basedir=/"}, {"date.timezone", "$x"}, {"display_errors", "maybe"}, {"max_input_vars", "many"}} {
		if adminPHPValue(bad[0], bad[1]) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestWordPressCommands(t *testing.T) {
	items, err := parseWPItems("PHP Warning: [x] y\n" + `[{"name":"a","title":"","status":"inactive","version":"1","update_version":""},{"name":"b","title":"Bee","status":"active-network","version":"1.0","update_version":"1.2"}]`)
	if err != nil || len(items) != 2 || items[0].Title != "Bee" || items[0].NewVersion != "1.2" || items[1].Title != "a" || !items[0].Active() || items[1].Active() {
		t.Errorf("%+v %v", items, err)
	}
	if _, err := parseWPItems("Error: broken"); err == nil {
		t.Error("an error counts as an empty list")
	}
	for text, want := range map[string]string{"": "", `["6.4.3","6.5"]`: "6.5", "6.9.1\n6.10": "6.10"} {
		if got := newestVersion(text); got != want {
			t.Errorf("newest of %q is %q", text, got)
		}
	}
	for _, name := range []string{"", "--path=/other", "-x", "a b", "../x", "https://evil/x.zip", "a/b", "/etc/x.zip", "a\nb"} {
		if _, _, _, err := wpSteps("wp-plugin-install", name); err == nil {
			t.Errorf("installs %q", name)
		}
	}
	steps, _, grows, err := wpSteps("wp-plugin-install", "contact-form-7")
	if err != nil || !grows || strings.Join(steps[0], " ") != "plugin install contact-form-7 --activate" {
		t.Errorf("%v %v %v", steps, grows, err)
	}
	for _, bad := range []string{"wp-theme-deactivate", "wp-plugin-eval", "wp-eval", "wp-db-export"} {
		if _, _, _, err := wpSteps(bad, "x"); err == nil {
			t.Errorf("runs %s", bad)
		}
	}
}

func TestWordPressPage(t *testing.T) {
	a, c := toolsApp(t)
	root := filepath.Join(a.cfg.WebRoot, "mine.com", "htdocs")
	put(t, filepath.Join(root, "wp-load.php"), "")
	put(t, filepath.Join(root, "wp-config.php"), "")
	a.cache.set(wpStateKey("mine.com"), WPState{Path: root, Version: "6.5", NewVersion: "6.6", URL: "https://mine.com",
		Plugins: []WPItem{{Name: "forms", Title: "<b>Forms", Status: "active", Version: "1", NewVersion: "2"}, {Name: "db", Title: "db", Status: "dropin"}},
		Themes:  []WPItem{{Name: "nice", Title: "Nice", Status: "active"}, {Name: "old", Title: "Old", Status: "inactive"}}, Users: []WordPressUser{{ID: "1", Login: "boss"}}}, time.Hour)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	for part, want := range map[string][]string{"plugins": {"&lt;b&gt;Forms", "wp-plugin-update", "Always on", "6.6 available"}, "themes": {"wp-theme-activate", "wp-theme-delete"}, "users": {"boss", "wp-user-password"}, "tools": {"wp-address", "wp-flush"}} {
		w, _ := ask(a, cookie, "GET", "/site?domain=mine.com&tab=wordpress&part="+part, nil)
		admin := httptest.NewRecorder()
		a.siteManager(admin, httptest.NewRequest("GET", "/site?domain=mine.com&tab=wordpress&part="+part, nil))
		for _, s := range want {
			if !strings.Contains(w.Body.String(), s) || !strings.Contains(admin.Body.String(), s) {
				t.Errorf("%s lacks %q", part, s)
			}
		}
		if strings.Contains(w.Body.String(), a.cfg.WebRoot) || strings.Contains(w.Body.String(), "/malfix") {
			t.Errorf("%s shows the customer too much", part)
		}
	}
}

func TestNewWebsitesOfCustomers(t *testing.T) {
	a, c := toolsApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	if w, _ := ask(a, cookie, "GET", "/sites/add", nil); w.Code == 200 {
		t.Error("a customer without the right sees the form")
	}
	if w, _ := ask(a, cookie, "POST", "/sites/add", url.Values{"domain": {"new.com"}}); w.Code != http.StatusForbidden {
		t.Errorf("answers %d", w.Code)
	}
	_ = a.editCustomer("anna", func(c *Customer) error { c.MaxSites = 1; return nil })
	if w, _ := ask(a, cookie, "GET", "/sites/add", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "You can add 1 more") {
		t.Errorf("the form: %d", w.Code)
	}
	c, _ = a.findCustomer("anna")
	for _, bad := range []string{"other.com", "shop.other.com", "com"} {
		if err := a.checkCustomerName(c, bad); err == nil && domainRe.MatchString(bad) {
			t.Errorf("may use %s", bad)
		}
	}
	for _, good := range []string{"new.com", "shop.mine.com", "another.com"} {
		if err := a.checkCustomerName(c, good); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	_ = os.MkdirAll(filepath.Join(a.cfg.WebRoot, "left.com"), 0755)
	if a.checkCustomerName(c, "left.com") == nil {
		t.Error("gets the files of an earlier website")
	}
	c.Made = []string{"x.com"}
	if c.SitesLeft() != 0 {
		t.Error("may make too many")
	}
}

// Only a customer who may add websites gets the button in the header, on every
// page. The switch to the admin area is never there.
func TestHeaderOfCustomers(t *testing.T) {
	a, c := toolsApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	for _, may := range []bool{false, true} {
		if may {
			_ = a.editCustomer("anna", func(c *Customer) error { c.MaxSites = 1; return nil })
		}
		for _, p := range []string{"/account", "/site?domain=mine.com", "/files?path=/mine.com/htdocs", "/file-edit?path=/mine.com/htdocs/index.php"} {
			w, _ := ask(a, cookie, "GET", p, nil)
			body := w.Body.String()
			if w.Code != 200 || strings.Contains(body, "top-new") != may || strings.Contains(body, `class="seg`) {
				t.Errorf("%s with %v: %d", p, may, w.Code)
			}
		}
	}
	for _, p := range []string{"/php", "/services", "/firewall", "/customers", "/cron", "/databases"} {
		if w, _ := ask(a, cookie, "GET", p, nil); w.Code == 200 {
			t.Errorf("a customer opens %s", p)
		}
	}
}

// A customer starts on the website they got first, whatever its name. There is
// no page with a list of websites.
func TestCustomerStartsOnFirstWebsite(t *testing.T) {
	a, c := toolsApp(t)
	cookie := a.signedSession(c.Username, a.customerTag(c))
	start := func() string {
		w, _ := ask(a, cookie, "GET", "/?output=Hello+there", nil)
		return w.Header().Get("Location")
	}
	_ = a.editCustomer("anna", func(c *Customer) error { c.Sites = []string{"other.com", "mine.com"}; return nil })
	if to := start(); to != "/site?domain=other.com&output=Hello+there" && to != "/site?domain=other.com&output=Hello%20there" {
		t.Errorf("starts at %s", to)
	}
	w, _ := ask(a, cookie, "GET", "/account?site=mine.com", nil)
	if body := w.Body.String(); !strings.Contains(body, `href="/site?domain=mine.com&amp;tab=logs"`) && !strings.Contains(body, `href="/site?domain=mine.com&tab=logs"`) {
		t.Error("the password page lost the menu of the website")
	}
	if w, _ := ask(a, cookie, "GET", "/account?site=evil.com", nil); strings.Contains(w.Body.String(), "evil.com") {
		t.Error("the menu shows a website of somebody else")
	}
	body := w.Body.String()
	for _, no := range []string{"All your websites", "Your websites", ">All websites"} {
		if strings.Contains(body, no) {
			t.Errorf("still shows %q", no)
		}
	}
	if got := strings.Join(keepOrder([]string{"b", "a", "c"}, []string{"a", "b", "d"}), " "); got != "b a d" {
		t.Errorf("order: %s", got)
	}
	_ = a.editCustomer("anna", func(c *Customer) error { c.Sites, c.MaxSites = nil, 1; return nil })
	if w, _ := ask(a, cookie, "GET", "/", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "No websites in your account") || strings.Count(w.Body.String(), "/sites/add") < 2 {
		t.Errorf("without websites: %d", w.Code)
	}
}

func TestLimitsForm(t *testing.T) {
	read := func(v url.Values) (Customer, error) {
		r := httptest.NewRequest("POST", "/customers", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		c := Customer{DiskMB: 5, Tools: true}
		return c, readLimits(r, &c)
	}
	r := httptest.NewRequest("POST", "/customers", strings.NewReader(url.Values{"disk_gb": {"1,5"}, "traffic_gb": {"0.2"}, "max_sites": {"3"}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	c := Customer{}
	if err := readLimits(r, &c); err != nil || c.DiskMB != 1536 || c.TrafficGB != 1 || c.MaxSites != 3 || !c.Tools || c.DiskGB() != "1.5" {
		t.Errorf("%+v %v", c, err)
	}
	for _, bad := range []string{"-1", "abc", "NaN", "1e99", "Inf"} {
		if _, err := read(url.Values{"disk_gb": {bad}}); err == nil {
			t.Errorf("accepts %s", bad)
		}
	}
}

func TestTrafficOfAMonth(t *testing.T) {
	m := &metricStore{series: map[string]*metricSeries{}, sizes: map[string]float64{}}
	dec, jan := time.Date(2026, 12, 31, 23, 0, 0, 0, time.Local), time.Date(2027, 1, 1, 0, 1, 0, 0, time.Local)
	m.addMonth("a.com", 100, dec)
	m.addMonth("a.com", 50, dec)
	if got := m.monthBytes("a.com", dec); got != 150 {
		t.Errorf("december: %v", got)
	}
	if got := m.monthBytes("a.com", jan); got != 0 {
		t.Errorf("a new month starts with %v", got)
	}
	m.addMonth("a.com", 7, jan)
	if got := m.monthBytes("a.com", jan); got != 7 {
		t.Errorf("january: %v", got)
	}
	if !trafficOver(SiteMeta{}, 10, 10, "2026-12") || trafficOver(SiteMeta{}, 10, 0, "2026-12") || trafficOver(SiteMeta{TrafficPass: "2026-12"}, 10, 10, "2026-12") || !trafficOver(SiteMeta{TrafficPass: "2026-11"}, 10, 10, "2026-12") {
		t.Error("the limit is judged wrongly")
	}
	if strictest(0, 5) != 5 || strictest(5, 0) != 5 || strictest(5, 3) != 3 {
		t.Error("two limits")
	}
}

func TestCustomersPageShowsLimits(t *testing.T) {
	a, _ := toolsApp(t)
	_ = a.editCustomer("anna", func(c *Customer) error { c.DiskMB, c.TrafficGB, c.MaxSites = 2048, 50, 2; return nil })
	w := httptest.NewRecorder()
	a.customers(w, httptest.NewRequest("GET", "/customers", nil))
	for _, want := range []string{"2 GB disk", "50 GB traffic a month", "0 of 2 new websites", `data-disk="2"`, `data-tools="1"`, `id="cs-max"`, "</html>"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("lacks %q", want)
		}
	}
}

// Every link of the menus leads to a page that exists, with an icon.
func TestMenus(t *testing.T) {
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	known := func(p string) bool { return regexp.MustCompile(`"` + regexp.QuoteMeta(p) + `", app\.`).Match(src) }
	groups := append(adminNav(1, 1), siteNav("a.com", true, true)...)
	groups = append(append(groups, siteNav("a.com", false, true)...), customerNav()...)
	for _, g := range groups {
		for _, i := range g.Items {
			if u, err := url.Parse(i.Href); err != nil || !known(u.Path) {
				t.Errorf("%s leads to %s", i.Name, i.Href)
			}
			if !ui.HasIcon(i.Icon) {
				t.Errorf("%s has no icon %s", i.Name, i.Icon)
			}
		}
	}
	for _, d := range managedPackages() {
		if n := serviceIcon(d.ID); !ui.HasIcon(n) {
			t.Errorf("%s has no icon %s", d.ID, n)
		}
	}
	// Changing the website in the top bar keeps the page.
	n := buildNav(map[string]any{"View": "site", "Tab": "php", "Site": Site{Domain: "a.com"}, "PaletteSites": []Site{{Domain: "a.com"}, {Domain: "b.com"}}})
	if n.Title != "PHP" || len(n.Switch) != 2 || n.Switch[1].Href != "/site?domain=b.com&tab=php" || !n.Switch[0].On || n.Switch[1].On {
		t.Errorf("%+v", n.Switch)
	}
	if n := buildNav(map[string]any{"View": "wordpress", "Site": "a.com"}); n.Domain != "" || strconv.Itoa(len(n.Groups)) != "4" {
		t.Errorf("%+v", n)
	}
}
