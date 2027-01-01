package panel

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/assets"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/tuner"
)

// The page Speed of a WordPress website. It looks only when somebody asks for it,
// cleans only what WordPress does not need, and has a few switches that are off.
//
// The switches are in a small plugin, and that file is also where hostQ reads what is
// on. So a backup or a move brings them along, and nothing else has to be kept right.

const (
	speedAuto   = 800 << 10 // WordPress itself warns from here on
	speedRounds = 3
)

var speedSwitches = []SpeedSwitch{
	{ID: "emoji", Name: "No emoji script", Text: "WordPress loads a script for browsers that cannot show emoji. Today's browsers can."},
	{ID: "heartbeat", Name: "Fewer requests from the admin area", Text: "An open admin page asks the server every 10 to 60 seconds whether something is new. This makes it every two minutes. Notices, such as somebody else editing the same page, come later."},
	{ID: "versions", Name: "Keep 10 old versions of a page", Text: "WordPress keeps every version that was ever saved. This keeps the newest 10 when a page is saved."},
}

type SpeedSwitch struct {
	ID, Name, Text string
	On             bool
}

type SpeedPlugin struct {
	Name  string  `json:"name"`
	Title string  `json:"title"`
	MS    float64 `json:"ms"`
}

type SpeedOption struct {
	Name  string `json:"n"`
	Bytes int64  `json:"b"`
}

func (o SpeedOption) Size() string { return humanSize(o.Bytes) }

// SpeedReport is what the last look found.
type SpeedReport struct {
	When     time.Time     `json:"when"`
	MS       float64       `json:"ms"` // making the front page, 0 when it could not be measured
	Queries  int           `json:"queries"`
	Plugins  []SpeedPlugin `json:"plugins"`
	Why      string        `json:"why,omitempty"` // it could not be measured
	Auto     int64         `json:"auto"`          // bytes of settings that every page loads
	AutoTop  []SpeedOption `json:"autoTop"`
	Expired  int           `json:"expired"`
	Versions int           `json:"versions"` // older than the newest ten of their page
}

func (r SpeedReport) AutoSize() string { return humanSize(r.Auto) }
func (r SpeedReport) AutoMuch() bool   { return r.Auto > speedAuto }
func (r SpeedReport) Litter() int      { return r.Expired + r.Versions }
func (r SpeedReport) Took() string     { return speedMS(r.MS) }
func (p SpeedPlugin) Took() string     { return speedMS(p.MS) }

// PluginMS is the time of all plugins together, and Share that of one in percent.
func (r SpeedReport) PluginMS() (ms float64) {
	for _, p := range r.Plugins {
		ms += p.MS
	}
	return ms
}
func (r SpeedReport) Share(p SpeedPlugin) int {
	if r.MS <= 0 {
		return 0
	}
	return tuner.Min(100, int(p.MS*100/r.MS+0.5))
}
func (r SpeedReport) Rest() string {
	if rest := r.MS - r.PluginMS(); rest > 0 {
		return speedMS(rest)
	}
	return speedMS(0)
}

// Slowest are the plugins that are worth a look.
func (r SpeedReport) Slowest() (list []SpeedPlugin) {
	for _, p := range r.Plugins {
		if p.MS >= 1 && len(list) < 10 {
			list = append(list, p)
		}
	}
	return list
}

func speedMS(ms float64) string {
	if ms >= 1000 {
		return fmt.Sprintf("%.1f s", ms/1000)
	}
	return fmt.Sprintf("%.0f ms", ms)
}

func (a *App) speedPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "speed", domain+".json")
}

func (a *App) loadSpeed(domain string) (r SpeedReport) {
	if data, err := os.ReadFile(a.speedPath(domain)); err == nil {
		_ = json.Unmarshal(data, &r)
	}
	return r
}

func (a *App) saveSpeed(domain string, r SpeedReport) error {
	if err := os.MkdirAll(filepath.Dir(a.speedPath(domain)), 0700); err != nil {
		return err
	}
	data, _ := json.Marshal(r)
	return system.WriteFileAtomic(a.speedPath(domain), data, 0600)
}

// ---- The switches ----------------------------------------------------------------

var speedOnRe = regexp.MustCompile(`\$hostq_speed = explode\(' ', '([a-z ]*)'\);`)

func muPlugin(root, name string) string {
	return filepath.Join(root, "wp-content", "mu-plugins", name)
}

// speedOn reads the switches. The website owns that file, so only known words count.
func (a *App) speedOn(root string) map[string]bool {
	on := map[string]bool{}
	data, err := a.readSmall(muPlugin(root, "hostq-speed.php"))
	if err != nil {
		return on
	}
	if m := speedOnRe.FindSubmatch(data); m != nil {
		for _, s := range speedSwitches {
			on[s.ID] = system.Has(strings.Fields(string(m[1])), s.ID)
		}
	}
	return on
}

func speedText(on map[string]bool) string {
	ids := []string{}
	for _, s := range speedSwitches {
		if on[s.ID] {
			ids = append(ids, s.ID)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	return strings.Replace(assets.SpeedPlugin, "{{ON}}", strings.Join(ids, " "), 1)
}

// writeMUPlugin writes a small plugin with the rights of the website, or removes it
// when text is empty.
func writeMUPlugin(path, text string) (err error) {
	if e := siteuser.AsFileOwner(filepath.Dir(path), func() {
		if text == "" {
			if err = os.Remove(path); os.IsNotExist(err) {
				err = nil
			}
			return
		}
		if err = os.MkdirAll(filepath.Dir(path), 0755); err == nil {
			err = system.WriteFileAtomic(path, []byte(text), 0644)
		}
	}); e != nil {
		return e
	}
	return err
}

func (a *App) setSpeed(site Site, root, id string, on bool) (err error) {
	known := false
	for _, s := range speedSwitches {
		known = known || s.ID == id
	}
	if !known {
		return errUnknownAction
	}
	a.withConfigLock(func() {
		now := a.speedOn(root)
		now[id] = on
		err = writeMUPlugin(muPlugin(root, "hostq-speed.php"), speedText(now))
	})
	if err == nil && id == "emoji" { // it is in every stored page
		err = a.clearPages(site, nil)
		a.fillCache(site)
	}
	return err
}

// refreshSpeedPlugins brings the file of this version, and removes one for measuring
// that stayed because hostQ was stopped meanwhile.
func (a *App) refreshSpeedPlugins() {
	for _, site := range a.listSites() {
		root, ok := a.siteWP(site)
		if !ok {
			continue
		}
		path := muPlugin(root, "hostq-speed.php")
		if data, err := a.readSmall(path); err == nil {
			if want := speedText(a.speedOn(root)); want != "" && want != string(data) {
				if err := writeMUPlugin(path, want); err != nil {
					log.Printf("%s: %v", site.Domain, err)
				}
			}
		}
		a.dropMeasure(root)
	}
}

// ---- Looking ---------------------------------------------------------------------

func (a *App) dropMeasure(root string) {
	dir := filepath.Dir(muPlugin(root, "x"))
	if !a.staysInWebRoot(dir) {
		return
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		info, err := e.Info()
		if err == nil && strings.HasPrefix(e.Name(), "hostq-measure-") && time.Since(info.ModTime()) > 2*time.Minute {
			_ = writeMUPlugin(filepath.Join(dir, e.Name()), "")
		}
	}
}

// speedAsk opens a page of a website on this server, as a visitor without a cache.
var speedAsk = func(address string, https bool, token string) (int, string, error) {
	u, err := url.Parse(address)
	if err != nil {
		return 0, "", err
	}
	dial := "127.0.0.1:443"
	if !https {
		u.Scheme, dial = "http", "127.0.0.1:80"
	}
	client := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", dial)
		},
		TLSClientConfig:    &tls.Config{InsecureSkipVerify: true, ServerName: u.Hostname()}, // Nginx on this machine
		DisableKeepAlives:  true,
		DisableCompression: true,
	}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", "hostQ")
	req.Header.Set("X-Hostq-Measure", token)
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, string(body), err
}

// readMeasure takes the numbers out of an answer. The website could write anything
// here, so names are short names of plugins and numbers are not negative.
func readMeasure(body string) (r SpeedReport, ok bool) {
	i := strings.Index(body, "HOSTQ-MEASURE{")
	if i < 0 || json.NewDecoder(strings.NewReader(body[i+len("HOSTQ-MEASURE"):])).Decode(&r) != nil || r.MS <= 0 || r.Queries < 0 {
		return r, false
	}
	list := []SpeedPlugin{}
	for _, p := range r.Plugins {
		if wpItemRe.MatchString(p.Name) && p.MS >= 0 && len(list) < 200 {
			list = append(list, SpeedPlugin{Name: p.Name, MS: p.MS})
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].MS > list[j].MS })
	return SpeedReport{MS: r.MS, Queries: r.Queries, Plugins: list}, true
}

// measurePage makes the front page a few times and keeps the one in the middle. The
// first one only warms up PHP.
func (a *App) measurePage(site Site, root, home string) (SpeedReport, error) {
	u, err := url.Parse(home)
	if err != nil || !system.Has(a.siteHosts(site.Domain), strings.ToLower(u.Hostname())) {
		u = &url.URL{Scheme: "https", Host: site.Domain}
	}
	token, file := randomToken(), muPlugin(root, "hostq-measure-"+randomToken()[:12]+".php")
	text := strings.Replace(assets.MeasurePlugin, "{{TOKEN}}", token, 1)
	text = strings.Replace(text, "{{UNTIL}}", strconv.FormatInt(time.Now().Add(90*time.Second).Unix(), 10), 1)
	if err := writeMUPlugin(file, text); err != nil {
		return SpeedReport{}, err
	}
	defer func() {
		if err := writeMUPlugin(file, ""); err != nil {
			log.Printf("%s: %v", site.Domain, err)
		}
	}()
	found := []SpeedReport{}
	for i := 0; i <= speedRounds; i++ {
		page := *u
		page.Path = strings.TrimRight(u.Path, "/") + "/"
		page.RawQuery = "hostq=" + randomToken()[:12] // no stored page has this address
		code, body, err := speedAsk(page.String(), site.SSL, token)
		if err != nil {
			return SpeedReport{}, errors.New("the front page did not answer in time")
		}
		r, ok := readMeasure(body)
		switch {
		case code >= 300 && code < 400:
			return SpeedReport{}, errors.New("the front page sends visitors to another address")
		case code != http.StatusOK:
			return SpeedReport{}, fmt.Errorf("the front page answers with error %d", code)
		case !ok:
			return SpeedReport{}, errors.New("another program answered before WordPress, such as a cache plugin or a password")
		}
		if i > 0 {
			found = append(found, r)
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].MS < found[j].MS })
	return found[len(found)/2], nil
}

// speedCount runs in WordPress and only reads.
const speedCount = `global $wpdb;
$in = function_exists('wp_autoload_values_to_autoload') ? wp_autoload_values_to_autoload() : array('yes');
$in = "'" . implode("','", esc_sql($in)) . "'";
$all = $wpdb->get_var("SELECT COALESCE(SUM(LENGTH(option_value)),0) FROM $wpdb->options WHERE autoload IN ($in)");
$top = $wpdb->get_results("SELECT option_name n, LENGTH(option_value) b FROM $wpdb->options WHERE autoload IN ($in) ORDER BY b DESC LIMIT 5");
foreach ($top as $t) { $t->b = (int) $t->b; }
$old = $wpdb->get_var($wpdb->prepare("SELECT COUNT(*) FROM $wpdb->options WHERE option_name LIKE %s AND option_value < %d", $wpdb->esc_like('_transient_timeout_') . '%', time()));
$ver = $wpdb->get_var("SELECT COALESCE(SUM(c - 10),0) FROM (SELECT COUNT(*) c FROM $wpdb->posts WHERE post_type = 'revision' AND post_name NOT LIKE '%autosave%' GROUP BY post_parent HAVING c > 10) x");
echo 'HOSTQ-COUNT' . json_encode(array('home' => home_url(), 'auto' => (int) $all, 'autoTop' => $top, 'expired' => (int) $old, 'versions' => (int) $ver));`

func readCount(out string) (r SpeedReport, home string, ok bool) {
	i := strings.Index(out, "HOSTQ-COUNT{")
	var got struct {
		SpeedReport
		Home string `json:"home"`
	}
	if i < 0 || json.NewDecoder(strings.NewReader(out[i+len("HOSTQ-COUNT"):])).Decode(&got) != nil {
		return r, "", false
	}
	r = SpeedReport{Auto: got.Auto, Expired: tuner.Max(0, got.Expired), Versions: tuner.Max(0, got.Versions)}
	for _, o := range got.AutoTop {
		if len(r.AutoTop) < 5 {
			r.AutoTop = append(r.AutoTop, SpeedOption{system.Shorten(o.Name, 80), o.Bytes})
		}
	}
	return r, got.Home, true
}

func (a *App) speedCheck(site Site, root string) error {
	r, home, ok := readCount(wpValue(root, "eval", speedCount))
	if !ok {
		return errors.New("WordPress did not answer. Open Site Doctor to see why")
	}
	page, err := a.measurePage(site, root, home)
	if err != nil {
		r.Why = err.Error()
	}
	r.When, r.MS, r.Queries, r.Plugins = time.Now(), page.MS, page.Queries, page.Plugins
	titles := map[string]string{}
	if s, ok := a.wpState(site); ok {
		for _, p := range s.Plugins {
			titles[p.Name] = p.Title
		}
	}
	for i, p := range r.Plugins {
		if r.Plugins[i].Title = titles[p.Name]; r.Plugins[i].Title == "" {
			r.Plugins[i].Title = p.Name
		}
	}
	return a.saveSpeed(site.Domain, r)
}

// ---- Cleaning --------------------------------------------------------------------

// speedClean uses what WordPress has for it, so plugins that keep more about a version
// are told. It stops by itself after some minutes, and the next press goes on.
const speedClean = `global $wpdb; $until = time() + 420; $gone = 0;
delete_expired_transients(true);
$pages = $wpdb->get_col("SELECT post_parent FROM $wpdb->posts WHERE post_type = 'revision' AND post_name NOT LIKE '%autosave%' GROUP BY post_parent HAVING COUNT(*) > 10");
foreach ($pages as $page) {
	$ids = $wpdb->get_col($wpdb->prepare("SELECT ID FROM $wpdb->posts WHERE post_type = 'revision' AND post_name NOT LIKE '%%autosave%%' AND post_parent = %d ORDER BY post_date DESC, ID DESC LIMIT 10, 100000", $page));
	foreach ($ids as $id) {
		if (time() > $until) { break 2; }
		if (wp_delete_post_revision((int) $id)) { $gone++; }
	}
}
echo 'HOSTQ-GONE ' . $gone;`

var speedGoneRe = regexp.MustCompile(`HOSTQ-GONE (\d+)`)

func (a *App) speedTidy(site Site, root string, customer bool) (string, error) {
	if customer && !a.backupAllowed(site.Domain) {
		return "", errors.New("hostQ makes a backup first, and the last one is less than an hour old. Try again later")
	}
	done, err := workOnFiles(site.Domain)
	if err != nil {
		return "", err
	}
	defer done()
	before := a.loadSpeed(site.Domain)
	if _, err := a.createSiteBackup(site); err != nil {
		return "", fmt.Errorf("nothing was deleted, because the backup failed: %w", err)
	}
	out, err := wpExec(root, "eval", speedClean)
	if err != nil {
		return "", system.CommandError([]byte(cleanWPOutput(out)), err)
	}
	gone := speedGoneRe.FindStringSubmatch(out)
	if gone == nil {
		return "", errors.New("WordPress did not finish the cleaning")
	}
	if now, _, ok := readCount(wpValue(root, "eval", speedCount)); ok {
		before.Auto, before.AutoTop, before.Expired, before.Versions = now.Auto, now.AutoTop, now.Expired, now.Versions
		_ = a.saveSpeed(site.Domain, before)
	}
	n, _ := strconv.Atoi(gone[1])
	msg := fmt.Sprintf("A backup was made. Then the expired data and %d old versions were deleted.", n)
	if before.Versions > 0 {
		msg += " " + strconv.Itoa(before.Versions) + " are left. Press it again to go on."
	}
	return msg, nil
}

// ---- The page --------------------------------------------------------------------

type SpeedView struct {
	Report   SpeedReport
	Switches []SpeedSwitch
	Caches   []HealthRow
}

func (a *App) speedView(site Site, root string, customer bool) SpeedView {
	v := SpeedView{Report: a.loadSpeed(site.Domain)}
	on := a.speedOn(root)
	for _, s := range speedSwitches {
		s.On = on[s.ID]
		v.Switches = append(v.Switches, s)
	}
	row := func(title string, on bool, yes, no string) {
		r := HealthRow{Level: "ok", Title: title, Text: yes}
		if !on {
			r.Level, r.Text = "tip", no
		}
		v.Caches = append(v.Caches, r)
	}
	if site.Backend == "apache" {
		row("Page cache", false, "", "Not with Apache. Every visitor waits for PHP.")
	} else {
		row("Page cache", site.Cache, "Visitors get finished pages.", "Off, so every visitor waits for PHP. This helps most.")
	}
	if u := a.smartUse(site); u.Fits {
		row("Smart clearing", u.On && !u.Missing, "Pages stay stored for hours.", "Off or missing, so pages are only stored for a short time.")
	}
	if u := a.webpUse(site.Domain); u.Fits {
		row("Smaller pictures", u.On, "Visitors get WebP pictures.", "Off. Pictures are often the largest part of a page.")
	}
	if u := a.redisUse(site); u.On || !customer {
		row("Object cache", u.On && u.Plugged, "WordPress uses its Redis.", "Off. It helps shops, forums and busy admin areas. A small blog does not need it.")
	}
	return v
}

// speedTool does the buttons of the page Speed.
func (a *App) speedTool(site Site, root string, customer bool, action string) (res toolResult, err error) {
	switch action = strings.TrimPrefix(action, "wp-speed-"); action {
	case "check":
		if err = a.speedCheck(site, root); err == nil {
			res.msg = "Checked."
		}
		return res, err
	case "clean":
		res.msg, err = a.speedTidy(site, root, customer)
		return res, err
	}
	id, to, _ := strings.Cut(action, "-")
	if to != "on" && to != "off" {
		return res, errUnknownAction
	}
	if err = a.setSpeed(site, root, id, to == "on"); err != nil {
		return res, err
	}
	return toolResult{msg: "Saved."}, nil
}
