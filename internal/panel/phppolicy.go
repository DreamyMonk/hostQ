package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// What the operator decides about PHP for the whole server: which version new
// websites get, which versions customers may choose, and which extensions a
// website may switch on for itself. Without the file everything installed is
// offered and no extension is.
type PHPPolicy struct {
	Default string              `json:"default,omitempty"` // "" picks one, see defaultPHPVersion
	Hidden  []string            `json:"hidden,omitempty"`  // versions customers cannot choose
	Extras  map[string][]string `json:"extras,omitempty"`  // by version: extensions a website may choose
}

var phpVersions = []string{"8.5", "8.4", "8.3", "8.2"}

// zendExtensions hook into PHP itself and cannot be loaded for one website.
var zendExtensions = map[string]bool{"opcache": true, "xdebug": true}

func hasWord(list []string, word string) bool {
	for _, w := range list {
		if w == word {
			return true
		}
	}
	return false
}

func (a *App) phpPolicyPath() string { return filepath.Join(a.cfg.DataDir, "php-policy.json") }

func (a *App) phpPolicy() PHPPolicy {
	var p PHPPolicy
	if data, err := os.ReadFile(a.phpPolicyPath()); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	if p.Extras == nil {
		p.Extras = map[string][]string{}
	}
	return p
}

func (a *App) savePHPPolicy(p PHPPolicy) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return system.WriteFileAtomic(a.phpPolicyPath(), data, 0600)
}

func phpInstalled(v string) bool {
	return phpVersionRe.MatchString(v) && system.FileExists(phpDaemonPath(v))
}

// newSitePHP is the version for new websites: the operator's choice while it is
// installed.
func (a *App) newSitePHP() string {
	if v := a.phpPolicy().Default; phpInstalled(v) {
		return v
	}
	return defaultPHPVersion()
}

// emptySitePHP is for a website that is still empty: a server can do without PHP.
func (a *App) emptySitePHP() string {
	if len(installedPHP()) == 0 && runtime.GOOS == "linux" {
		return noPHP
	}
	return a.newSitePHP()
}

func installedPHP() []string {
	return installedVersions(phpDaemonPath)
}

// offeredPHP lists the versions a website can be switched to, newest first. The
// one it uses is always in the list.
func (a *App) offeredPHP(current string, customer bool) []string {
	p, out := a.phpPolicy(), []string{}
	for _, v := range phpVersions {
		if v == current || phpInstalled(v) && !(customer && hasWord(p.Hidden, v)) {
			out = append(out, v)
		}
	}
	return out
}

var phpEtcDir = "/etc/php"

// phpExtFiles reads which extensions of a version are installed, and which of
// them every website loads, without starting PHP.
func phpExtFiles(ver string) (installed, enabled map[string]bool) {
	installed, enabled = map[string]bool{}, map[string]bool{}
	if !phpVersionRe.MatchString(ver) {
		return
	}
	if distro.Here.UsesDNF() {
		files, on := rockyExtFiles(distro.Here.PHPSettings(ver))
		for name := range files {
			installed[name] = true
		}
		return installed, on
	}
	// The .ini files in mods-available belong to the php<ver>-<name> packages.
	entries, _ := os.ReadDir(filepath.Join(phpEtcDir, ver, "mods-available"))
	for _, e := range entries {
		if name := strings.TrimSuffix(e.Name(), ".ini"); !e.IsDir() && name != e.Name() && phpExtRe.MatchString(name) {
			installed[name] = true
		}
	}
	// Links in fpm/conf.d look like "20-gd.ini".
	entries, _ = os.ReadDir(filepath.Join(phpEtcDir, ver, "fpm", "conf.d"))
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".ini")
		if i := strings.Index(name, "-"); i >= 0 && i <= 3 {
			name = name[i+1:]
		}
		if installed[name] {
			enabled[name] = true
		}
	}
	return
}

// choosableExtensions lists what a website on this version may switch on.
func (a *App) choosableExtensions(ver string) []string {
	installed, enabled := phpExtFiles(ver)
	out := []string{}
	for _, name := range a.phpPolicy().Extras[ver] {
		if installed[name] && !enabled[name] && !zendExtensions[name] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// loadedExtensions is what a website's own PHP pool loads: its choices that are
// still allowed.
func (a *App) loadedExtensions(m SiteMeta) []string {
	if len(m.Extensions) == 0 {
		return nil
	}
	out := []string{}
	for _, name := range a.choosableExtensions(m.PHPVersion) {
		if hasWord(m.Extensions, name) {
			out = append(out, name)
		}
	}
	return out
}

// tryExtensions loads extensions once outside the website, with the settings of
// its PHP. One that needs another would otherwise be missing without a word.
var tryExtensions = func(ver, dir string, names []string) error {
	args := []string{}
	for _, n := range names {
		args = append(args, "-d", "extension="+n+".so")
	}
	cmd, cancel, ok := webCommand(20*time.Second, dir, distro.Here.PHPCommand(ver), append(args, "-m")...)
	defer cancel()
	if !ok {
		return siteuser.ErrNoWebUser
	}
	cmd.Env = append(cmd.Env, "PHP_INI_SCAN_DIR="+distro.Here.PHPSettings(ver))
	out, err := siteOutput(cmd, true)
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "Warning") || strings.Contains(line, "Fatal") {
			return errors.New("PHP refused it: " + system.Tail(strings.TrimSpace(line), 200))
		}
	}
	if err != nil {
		return system.CommandError(out, err)
	}
	return nil
}

// setSiteExtensions changes which extra extensions one website loads.
// The caller holds the configuration lock.
func (a *App) setSiteExtensions(site Site, want []string) error {
	m, ok := a.siteMetaOf(site.Domain)
	if !ok {
		return errors.New("the website was not found")
	}
	if m.User == "" {
		return errors.New("only a website with its own user can have its own extensions")
	}
	picked := []string{}
	for _, name := range a.choosableExtensions(m.PHPVersion) {
		if hasWord(want, name) {
			picked = append(picked, name)
		}
	}
	if len(picked) > 0 {
		if err := tryExtensions(m.PHPVersion, siteFolder(a.cfg.WebRoot, site.Domain), picked); err != nil {
			return err
		}
	}
	m.Extensions = picked
	return a.applySite(m, a.hasCert(site.Domain), false)
}

// switchPHP moves a website to another PHP version. The caller holds the
// configuration lock.
func (a *App) switchPHP(domain, version string) error {
	site, ok := a.findSite(domain)
	if !ok {
		return errors.New(domain + " is not on this server")
	}
	if site.App != "" {
		return errors.New(domain + " is an app. Make it an ordinary website first, on its page App")
	}
	if version == noPHP {
		return a.stopPHP(site)
	}
	if !phpVersionRe.MatchString(version) {
		return errors.New("that is not a PHP version")
	}
	if !phpInstalled(version) {
		return errors.New("PHP " + version + " is not installed. Install it on the Services page first")
	}
	err := startPHP(version)
	if err == nil {
		err = a.writeNginxSite(site.Domain, site.Root, site.Cache, version)
		a.retunePHP()
	}
	return err
}

// stopPHP is for a website that has only files such as HTML and pictures.
func (a *App) stopPHP(site Site) error {
	switch {
	case site.NoPHP:
		return nil
	case site.Backend == "apache":
		return errors.New("switch this website from Apache to Nginx first")
	case system.PathTaken(filepath.Join(site.Root, "index.php")):
		return errors.New("this website has a file index.php, which needs PHP")
	}
	err := a.writeNginxSite(site.Domain, site.Root, false, noPHP)
	a.retunePHP()
	return err
}

// PHPExtRow is one line of the operator's extension list.
type PHPExtRow struct {
	Name      string
	State     string // all, choose, off
	Installed bool
	Zend      bool
}

func (a *App) phpExtRows(ver string) []PHPExtRow {
	installed, enabled := phpExtFiles(ver)
	names := map[string]bool{}
	for n := range installed {
		names[n] = true
	}
	for _, n := range commonPHPExtensions {
		if n == "mysql" && installed["mysqli"] {
			continue // the package php-mysql holds mysqli and others
		}
		names[n] = true
	}
	extras, rows := a.phpPolicy().Extras[ver], []PHPExtRow{}
	for n := range names {
		row := PHPExtRow{Name: n, State: "off", Installed: installed[n], Zend: zendExtensions[n]}
		if enabled[n] {
			row.State = "all"
		} else if installed[n] && hasWord(extras, n) {
			row.State = "choose"
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Name < rows[j].Name })
	return rows
}

// phpPolicyAction handles the server-wide forms of the PHP page.
func (a *App) phpPolicyAction(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	back, msg := "/php?", ""
	var err error
	action := r.FormValue("action")
	switch action {
	case "versions":
		p := a.phpPolicy()
		if p.Default = r.FormValue("default"); p.Default != "" && !phpInstalled(p.Default) {
			err = errors.New("PHP " + p.Default + " is not installed")
			break
		}
		p.Hidden = nil
		for _, v := range phpVersions {
			if phpInstalled(v) && !hasWord(r.PostForm["offer"], v) {
				p.Hidden = append(p.Hidden, v)
			}
		}
		err = a.savePHPPolicy(p)
		msg = "Saved. New websites get PHP " + a.newSitePHP() + "."
	case "extensions":
		ver := r.FormValue("version")
		back += "v=" + queryEscape(ver) + "&"
		if !phpInstalled(ver) {
			err = errors.New("choose an installed PHP version")
			break
		}
		msg, err = a.savePHPExtensions(ver, r.PostForm)
	default:
		err = errors.New("unknown action")
	}
	status := "success"
	if err != nil {
		status, msg = "failure", "Failed: "+err.Error()
		w.Header().Set(resultHeader, "failed")
	}
	a.cache.invalidate("php", "services")
	a.audit("php."+action, status, r.FormValue("version"))
	http.Redirect(w, r, back+"output="+queryEscape(msg), http.StatusSeeOther)
}

// savePHPExtensions makes the server match the operator's list for one version.
func (a *App) savePHPExtensions(ver string, form map[string][]string) (string, error) {
	extras, failed, changed, switched := []string{}, []string{}, 0, false
	for _, row := range a.phpExtRows(ver) {
		want := ""
		if v := form["ext_"+row.Name]; len(v) > 0 {
			want = v[0]
		}
		if want == "choose" && row.Zend || want != "all" && want != "choose" && want != "off" {
			want = row.State // not in the form, or not possible
		}
		if want != "off" && !row.Installed {
			if _, err := aptInstall("php" + ver + "-" + row.Name); err != nil {
				failed = append(failed, row.Name)
				continue
			}
			switched = true
		}
		tool := ""
		if _, on := phpExtFiles(ver); want == "all" && !on[row.Name] {
			tool = "phpenmod" // a new package may already be on
		} else if want != "all" && on[row.Name] {
			tool = "phpdismod"
		}
		if tool != "" {
			err := error(nil)
			if distro.Here.UsesDNF() {
				err = setRockyExt(distro.Here.PHPSettings(ver), row.Name, tool == "phpenmod")
			} else {
				err = exec.Command(tool, "-v", ver, row.Name).Run()
			}
			if err != nil {
				failed = append(failed, row.Name)
				continue
			}
			switched = true
		}
		if want != row.State {
			changed++
		}
		if want == "choose" {
			extras = append(extras, row.Name)
		}
	}
	p := a.phpPolicy()
	p.Extras[ver] = extras
	if err := a.savePHPPolicy(p); err != nil {
		return "", err
	}
	if switched {
		unit := distro.Here.PHPUnit(ver)
		if err := testServiceConfig(unit); err != nil {
			return "", err
		}
		if out, err := exec.Command("systemctl", "reload", unit).CombinedOutput(); err != nil && unitActive(unit) {
			return "", system.CommandError(out, err)
		}
	}
	// Websites may have lost or gained the right to load one of their own.
	a.withConfigLock(func() {
		for _, m := range a.listSiteMeta() {
			if m.User != "" && m.php() == ver && len(m.Extensions) > 0 {
				if err := a.ensurePool(m); err != nil {
					failed = append(failed, m.Domain)
				}
			}
		}
	})
	if len(failed) > 0 {
		return "", errors.New("these did not work: " + strings.Join(failed, ", ") + ". The rest is saved")
	}
	return fmt.Sprintf("PHP %s extensions saved, %d changed.", ver, changed), nil
}

// ---- PHP settings that a customer may change ---------------------------------

// customerPHPLimit is the highest value per setting, in MB, seconds or fields.
var customerPHPLimit = map[string]int{
	"upload_max_filesize": 1024, "post_max_size": 1024, "memory_limit": 1024,
	"max_execution_time": 600, "max_input_time": 600, "max_input_vars": 20000,
}

var timezoneRe = regexp.MustCompile(`^[A-Za-z]{2,20}(/[A-Za-z0-9_+-]{1,30}){0,2}$`)

var phpNumberRe = regexp.MustCompile(`^(?:-1|[0-9]{1,10}[KMGkmg]?)$`)

// adminPHPValue lets the administrator go beyond the limits of a customer, but
// PHP would ignore a value that makes no sense, and nobody would notice.
func adminPHPValue(key, value string) error {
	if _, numeric := customerPHPLimit[key]; numeric && value != "" {
		if !phpNumberRe.MatchString(value) {
			return errors.New(key + " is a number, or a size such as 256M, without spaces")
		}
		return nil
	}
	return checkPHPValue(key, value)
}

// checkPHPValue checks one value typed by a customer. It ends up in the Nginx
// configuration, so nothing but plain numbers and words gets through.
func checkPHPValue(key, value string) error {
	if value == "" {
		return nil
	}
	max, numeric := customerPHPLimit[key]
	switch {
	case key == "date.timezone":
		if !timezoneRe.MatchString(value) {
			return errors.New("the timezone looks like Europe/Berlin or UTC")
		}
		return nil
	case key == "display_errors" || key == "file_uploads" || key == "allow_url_fopen":
		if value != "On" && value != "Off" {
			return errors.New(key + " is On or Off")
		}
		return nil
	case !numeric:
		return errors.New(key + " cannot be changed here")
	case strings.HasSuffix(key, "_size") || strings.HasSuffix(key, "_filesize") || key == "memory_limit":
		if mb := sizeMB(value); mb < 1 || mb > max {
			return fmt.Errorf("%s is a size from 1M to %dM", key, max)
		}
		return nil
	}
	if n, err := strconv.Atoi(value); err != nil || n < 1 || n > max {
		return fmt.Errorf("%s is a number from 1 to %d", key, max)
	}
	return nil
}
