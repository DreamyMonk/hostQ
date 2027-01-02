package panel

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Updates of WordPress, plugins and themes, one after the other. hostQ opens some pages
// of the website before and after each of them, and puts the old files back when an
// update breaks one. The database stays as it is: taking it back would also take back
// orders and comments of the last minutes.

type WPUpdate struct {
	Kind  string `json:"kind"` // core, plugin or theme
	Name  string `json:"name"`
	Title string `json:"title"`
	From  string `json:"from"`
	To    string `json:"to"`
	State string `json:"state"` // ok, back (the old version is back) or failed
	Why   string `json:"why,omitempty"`
}

type UpdateReport struct {
	When      time.Time  `json:"when"`
	Backup    string     `json:"backup,omitempty"`
	Unchecked string     `json:"unchecked,omitempty"` // why the pages could not tell anything
	Broken    string     `json:"broken,omitempty"`    // what is still wrong
	Items     []WPUpdate `json:"items"`
}

func (r UpdateReport) count(state string) (n int) {
	for _, u := range r.Items {
		if u.State == state {
			n++
		}
	}
	return n
}

func (r UpdateReport) Trouble() bool { return r.Broken != "" || r.count("ok") < len(r.Items) }

func (r UpdateReport) says() string {
	parts := []string{}
	if n := r.count("ok"); n > 0 {
		if parts = append(parts, certs.Plural(n, "update")+" done."); r.Unchecked == "" {
			parts[0] = certs.Plural(n, "update") + " done, and the website still works."
		}
	}
	for _, u := range r.Items {
		switch u.State {
		case "back":
			parts = append(parts, fmt.Sprintf("%s is back at version %s, because %s.", u.Title, u.From, u.Why))
		case "failed":
			parts = append(parts, fmt.Sprintf("%s was not updated: %s.", u.Title, strings.TrimRight(u.Why, ".")))
		}
	}
	if r.Unchecked != "" {
		parts = append(parts, "hostQ could not check the website, because "+r.Unchecked+". Look at it yourself.")
	}
	return strings.Join(parts, " ")
}

func (a *App) updatesPath(domain string) string {
	return filepath.Join(a.cfg.DataDir, "updates", domain+".json")
}

func (a *App) loadUpdates(domain string) (r UpdateReport) {
	if data, err := os.ReadFile(a.updatesPath(domain)); err == nil {
		_ = json.Unmarshal(data, &r)
	}
	return r
}

func (a *App) saveUpdates(domain string, r UpdateReport) {
	data, _ := json.MarshalIndent(r, "", "  ")
	err := os.MkdirAll(filepath.Dir(a.updatesPath(domain)), 0700)
	if err == nil {
		err = system.WriteFileAtomic(a.updatesPath(domain), data, 0600)
	}
	if err != nil {
		log.Printf("%s: the result of the updates was not kept: %v", domain, err)
	}
}

// ---- Does the website still work? --------------------------------------------------

// pageLook is what one page looks like for a visitor.
type pageLook struct {
	Address string
	Code    int
	Size    int
	Whole   bool // it has an end
	Error   bool // it shows an error of PHP
}

var phpErrorRe = regexp.MustCompile(`(?i)<b>(?:fatal|parse) error</b>\s*:|(?:^|\n)(?:PHP )?(?:Fatal|Parse) error: `)

func lookOf(address string, code int, body string) pageLook {
	return pageLook{Address: address, Code: code, Size: len(body), Whole: strings.Contains(strings.ToLower(body), "</html>"), Error: phpErrorRe.MatchString(body)}
}

// works: a page that was broken before cannot tell anything about an update.
func (l pageLook) works() bool { return l.Code >= 200 && l.Code < 400 && !l.Error }

// worseThan says what is wrong with a page that worked before, or "".
func (l pageLook) worseThan(before pageLook) string {
	page := "the page " + pagePath(l.Address)
	if pagePath(l.Address) == "/" {
		page = "the front page"
	}
	switch {
	case !before.works():
		return ""
	case l.Code == 0:
		return page + " did not answer"
	case l.Code >= 400:
		return fmt.Sprintf("%s answered with error %d", page, l.Code)
	case l.Error:
		return page + " showed an error of PHP"
	case before.Code == http.StatusOK && l.Code != http.StatusOK:
		return page + " sent visitors to another address"
	case before.Whole && !l.Whole:
		return page + " broke off halfway"
	case before.Size > 2000 && l.Size < before.Size/5:
		return page + " was almost empty"
	}
	return ""
}

func pagePath(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Path == "" {
		return "/"
	}
	return u.Path
}

// openPage opens a page past every cache: no stored page has this address.
func openPage(address string, https bool) pageLook {
	u, err := url.Parse(address)
	if err != nil {
		return pageLook{Address: address}
	}
	u.RawQuery = "hostq=" + randomToken()[:12]
	code, body, err := speedAsk(u.String(), https, "")
	if err != nil {
		code = 0
	}
	return lookOf(address, code, body)
}

var (
	pageLinkRe = regexp.MustCompile(`(?i)<a\s[^>]*href=["']([^"'#?]+)["']`)
	// Pages that do something, that are another one for everybody, or that are no pages.
	noCheckRe = regexp.MustCompile(`(?i)/(?:wp-|cart|basket|checkout|my-account|account|log-?in|log-?out|register|feed|xmlrpc|cdn-cgi)|\.[a-z0-9]{2,5}$`)
)

const checkedPages = 4 // besides the front page and the one for signing in

// pagesToCheck are pages that the front page leads to.
func pagesToCheck(home, body string) (list []string) {
	base, err := url.Parse(home)
	if err != nil {
		return nil
	}
	seen := map[string]bool{strings.TrimRight(base.Path, "/"): true}
	for _, m := range pageLinkRe.FindAllStringSubmatch(body, 400) {
		u, err := base.Parse(strings.ReplaceAll(strings.TrimSpace(m[1]), "&amp;", "&"))
		if err != nil || !strings.EqualFold(u.Host, base.Host) || u.Scheme != "http" && u.Scheme != "https" || noCheckRe.MatchString(u.Path) {
			continue
		}
		if p := strings.TrimRight(u.Path, "/"); !seen[p] {
			seen[p] = true
			list = append(list, (&url.URL{Scheme: base.Scheme, Host: base.Host, Path: u.Path}).String())
		}
		if len(list) == checkedPages {
			break
		}
	}
	return list
}

// siteHome is the address of WordPress, as long as it is one of this website.
func (a *App) siteHome(site Site, root string) string {
	if u, err := a.ownAddress(site.Domain, wpValue(root, "option", "get", "home")); err == nil {
		return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: strings.TrimRight(u.Path, "/") + "/"}).String()
	}
	return site.home()
}

func (s Site) home() string {
	if s.SSL {
		return "https://" + s.Domain + "/"
	}
	return "http://" + s.Domain + "/"
}

func (a *App) lookAtSite(site Site, home string, more ...string) (looks []pageLook) {
	u, err := url.Parse(home)
	if err != nil {
		return nil
	}
	u.RawQuery = "hostq=" + randomToken()[:12]
	code, body, err := speedAsk(u.String(), site.SSL, "")
	if err != nil {
		code = 0
	}
	looks = []pageLook{lookOf(home, code, body)}
	for _, p := range append(pagesToCheck(home, body), more...) {
		looks = append(looks, openPage(p, site.SSL))
	}
	return looks
}

// updateWait is how long PHP may still run the files from before.
var updateWait = 3 * time.Second

// nowWrong opens the pages again. A page gets a second chance, because a server can also
// be busy for a moment.
func nowWrong(site Site, before []pageLook) string {
	time.Sleep(updateWait)
	for _, b := range before {
		if !b.works() || openPage(b.Address, site.SSL).worseThan(b) == "" {
			continue
		}
		time.Sleep(updateWait)
		if why := openPage(b.Address, site.SSL).worseThan(b); why != "" {
			return why
		}
	}
	return ""
}

// ---- Putting files back --------------------------------------------------------------

// undoFiles is a copy of some files and folders, where the website cannot change it.
type undoFiles struct {
	a     *App
	file  string
	base  string
	names []string
}

func (a *App) keepForUndo(base string, names []string) (u undoFiles, err error) {
	dir := filepath.Join(a.cfg.DataDir, "updates")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return u, err
	}
	out, err := os.CreateTemp(dir, "undo-*.zip")
	if err != nil {
		return u, err
	}
	u = undoFiles{a, out.Name(), base, names}
	defer func() {
		if e := out.Close(); err == nil {
			err = e
		}
		if err != nil {
			u.drop()
		}
	}()
	from, err := siteuser.OpenDir(base)
	if err != nil {
		return u, err
	}
	defer from.Close()
	zw := zip.NewWriter(&spaceWriter{w: out, dir: dir})
	for _, name := range names {
		if err = addZipEntry(zw, from, name, "files/"+name, false); err != nil {
			return u, err
		}
	}
	return u, zw.Close()
}

func (u undoFiles) drop() { _ = os.Remove(u.file) }

// same: nobody has touched the files since.
func (u undoFiles) same() bool {
	zr, err := zip.OpenReader(u.file)
	if err != nil {
		return false
	}
	defer zr.Close()
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		info, err := os.Lstat(filepath.Join(u.base, filepath.FromSlash(strings.TrimPrefix(f.Name, "files/"))))
		if err != nil || uint64(info.Size()) != f.UncompressedSize64 {
			return false
		}
		if d := info.ModTime().Sub(f.Modified); d > 2*time.Second || d < -2*time.Second {
			return false
		}
	}
	return len(zr.File) > 0
}

// keep saves the copy for the administrator, and says where.
func (u undoFiles) keep() string {
	p := filepath.Join(filepath.Dir(u.file), "old-files-"+time.Now().Format("2006-01-02-150405")+".zip")
	if os.Rename(u.file, p) != nil {
		return u.file
	}
	return p
}

// back puts the old files in the place of the new ones. They are complete before the first
// one moves, so a full disk changes nothing, and visitors notice as little as possible.
func (u undoFiles) back() error {
	zr, err := zip.OpenReader(u.file)
	if err != nil {
		return err
	}
	defer zr.Close()
	defer siteuser.Relock(u.base)
	if !u.a.staysInWebRoot(u.base) {
		return errors.New("the folder leads out of the website")
	}
	// WordPress overlooks folders with a dot.
	room := filepath.Join(u.base, ".hostq-undo-"+randomToken()[:8])
	old, aside := filepath.Join(room, "old"), filepath.Join(room, "aside")
	defer func() { _ = siteuser.AsFileOwner(u.base, func() { _ = os.RemoveAll(room) }) }()
	for _, p := range []string{old, aside} {
		dir, err := u.a.pinFolder(p)
		if err != nil {
			return err
		}
		dir.Close()
	}
	if err := u.a.restoreFiles(zr.File, old); err != nil {
		return err
	}
	if e := siteuser.AsFileOwner(u.base, func() { err = swapFiles(u.base, old, aside, u.names) }); e != nil {
		return e
	}
	return err
}

// swapFiles moves what is in base aside, and what is in from into base. All or nothing.
func swapFiles(base, from, aside string, names []string) (err error) {
	undo := [][2]string{}
	move := func(a, b string) bool {
		if _, e := os.Lstat(a); os.IsNotExist(e) {
			return true
		}
		if err = os.Rename(a, b); err == nil {
			undo = append(undo, [2]string{b, a})
		}
		return err == nil
	}
	for _, n := range names {
		if !move(filepath.Join(base, n), filepath.Join(aside, n)) || !move(filepath.Join(from, n), filepath.Join(base, n)) {
			for i := len(undo) - 1; i >= 0; i-- {
				_ = os.Rename(undo[i][0], undo[i][1])
			}
			return err
		}
	}
	return nil
}

// coreFile: these belong to WordPress itself. The settings do not.
func coreFile(name string) bool {
	return name == "index.php" || name == "xmlrpc.php" || name == "license.txt" || name == "readme.html" ||
		name != "wp-config.php" && strings.HasPrefix(name, "wp-") && strings.HasSuffix(name, ".php")
}

// updateFiles names the files that an update replaces.
func (a *App) updateFiles(root string, u WPUpdate) (base string, names []string, err error) {
	if u.Kind == "core" {
		entries, err := os.ReadDir(root)
		if err != nil {
			return "", nil, err
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() && (name == "wp-admin" || name == "wp-includes") || e.Type().IsRegular() && coreFile(name) {
				names = append(names, name)
			}
		}
		return root, names, nil
	}
	if !wpItemRe.MatchString(u.Name) {
		return "", nil, errors.New("it has a name that hostQ does not know")
	}
	base = filepath.Join(root, "wp-content", u.Kind+"s")
	for _, name := range []string{u.Name, u.Name + ".php"} { // a plugin can be a single file
		if info, err := os.Lstat(filepath.Join(base, name)); err == nil && (info.IsDir() || info.Mode().IsRegular()) {
			return base, []string{name}, nil
		}
	}
	return "", nil, errors.New("hostQ did not find its files")
}

// ---- The updates -----------------------------------------------------------------------

// updateOne installs one update. stop means that the website is broken now.
func (a *App) updateOne(site Site, root string, u *WPUpdate, before []pageLook) (stop string) {
	fail := func(err error) string {
		u.State, u.Why = "failed", system.Shorten(strings.TrimSpace(err.Error()), 400)
		return ""
	}
	base, names, err := a.updateFiles(root, *u)
	if err != nil {
		return fail(err)
	}
	old, err := a.keepForUndo(base, names)
	if err != nil {
		return fail(fmt.Errorf("its old version could not be kept: %w", err))
	}
	kept := ""
	defer func() {
		if kept == "" {
			old.drop()
		}
	}()
	steps := [][]string{{u.Kind, "update", u.Name}}
	if u.Kind == "core" {
		steps = [][]string{{"core", "update"}, {"core", "update-db"}}
	}
	for _, step := range steps {
		out, e := wpExec(root, step...)
		if e != nil {
			err = updateError(out, e)
			break
		}
	}
	now := a.versionOf(root, *u)
	if now == u.From && (u.Kind != "core" || old.same()) { // WordPress has changed nothing, or put it back itself
		if err == nil {
			err = errors.New("WordPress left it at version " + u.From)
		}
		dropMaintenance(root)
		fail(err)
		return nowWrong(site, before)
	}
	why := ""
	if err == nil && now == u.From {
		err = errors.New("WordPress stayed at version " + u.From)
	}
	if err == nil {
		if why = nowWrong(site, before); why == "" {
			u.State = "ok"
			return ""
		}
	}
	dropMaintenance(root)
	if e := old.back(); e != nil {
		kept = old.keep()
		u.State, u.Why = "failed", fmt.Sprintf("its old version could not be put back: %v. The old files are in %s", e, kept)
		return firstText(why, u.Why)
	}
	if u.Kind == "core" { // the old WordPress goes on with the database as it is
		_, _ = wpExec(root, "core", "update-db")
	}
	if err != nil {
		fail(err)
	} else {
		u.State, u.Why = "back", why
	}
	return nowWrong(site, before)
}

var phpLineRe = regexp.MustCompile(` on line \d+\s*$`)

// updateError finds the reason among all that WP-CLI says about an update. It is often
// only a warning, and the error is "No plugins updated".
func updateError(out string, err error) error {
	why := []string{}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case phpLineRe.MatchString(line):
		case strings.HasPrefix(line, "Warning: "):
			why = append(why, strings.TrimPrefix(line, "Warning: "))
		case strings.HasPrefix(line, "Error: ") && !strings.Contains(line, " updated ("):
			why = append(why, strings.TrimPrefix(line, "Error: "))
		case strings.HasPrefix(line, "Some files of this website"):
			why = append(why, line)
		}
	}
	if len(why) == 0 {
		return system.CommandError([]byte(cleanWPOutput(out)), err)
	}
	return errors.New(strings.Join(why, " "))
}

var uncaughtRe = regexp.MustCompile(`(?m)Uncaught (?:\w*(?:Error|Exception): )?(.+?)(?: in \S+\.php.*| in phar:.*)?$`)

// wpReason is the same for other commands, which also stop when a plugin crashes.
func wpReason(out string, err error) error {
	if m := uncaughtRe.FindStringSubmatch(out); m != nil {
		return fmt.Errorf("a plugin or theme crashed: %s", system.Shorten(strings.TrimSpace(m[1]), 200))
	}
	return updateError(out, err)
}

func (a *App) versionOf(root string, u WPUpdate) string {
	if u.Kind == "core" {
		return a.wpVersion(root)
	}
	return wpValue(root, u.Kind, "get", u.Name, "--field=version")
}

// dropMaintenance: an update that broke off leaves WordPress closed for ten minutes.
func dropMaintenance(root string) {
	p := filepath.Join(root, ".maintenance")
	if system.PathTaken(p) {
		_ = siteuser.AsFileOwner(p, func() { _ = os.Remove(p) })
	}
}

func firstText(list ...string) string {
	for _, s := range list {
		if s != "" {
			return s
		}
	}
	return ""
}

// waitingUpdates are all updates that WordPress knows of. WordPress comes first, because
// new plugins can need it.
func waitingUpdates(s WPState) (list []WPUpdate) {
	if s.NewVersion != "" {
		list = append(list, WPUpdate{Kind: "core", Name: "wordpress", Title: "WordPress", From: s.Version, To: s.NewVersion})
	}
	for _, k := range []struct {
		kind  string
		items []WPItem
	}{{"plugin", s.Plugins}, {"theme", s.Themes}} {
		for _, i := range k.items {
			if i.NewVersion != "" && !i.Fixed() {
				list = append(list, WPUpdate{Kind: k.kind, Name: i.Name, Title: i.Title, From: i.Version, To: i.NewVersion})
			}
		}
	}
	return list
}

func (a *App) safeUpdate(site Site, root string, customer bool, action, name string) (string, error) {
	kind := map[string]string{"wp-core-update": "core", "wp-plugin-update": "plugin", "wp-theme-update": "theme"}[action]
	list := []WPUpdate{}
	// WordPress forgets its list for a moment whenever it asks for updates itself, and a
	// shop does that at any time.
	for try := 0; try < 2 && len(list) == 0; try++ {
		if try > 0 {
			time.Sleep(2 * updateWait)
		}
		a.cache.invalidate(wpStateKey(site.Domain))
		s, ok := a.wpState(site)
		if !ok || s.Broken {
			return "", errors.New("WordPress does not start, so nothing was updated. Open Site Doctor to see why")
		}
		for _, u := range waitingUpdates(s) {
			if kind == "" || kind == u.Kind && (kind == "core" || u.Name == strings.TrimSpace(name)) {
				list = append(list, u)
			}
		}
	}
	if len(list) == 0 {
		return "There is no update waiting.", nil
	}
	done, err := workOnFiles(site.Domain)
	if err != nil {
		return "", err
	}
	defer done()
	r := UpdateReport{When: time.Now()}
	if kind == "" || kind == "core" {
		if !customer || a.backupAllowed(site.Domain) {
			file, err := a.createSiteBackup(site)
			if err != nil {
				return "", fmt.Errorf("nothing was updated, because the backup failed: %w", err)
			}
			r.Backup = filepath.Base(file)
		} else if b := a.listBackups(site.Domain); len(b) > 0 {
			r.Backup = path.Base(filepath.ToSlash(b[0].Path)) // less than an hour old
		}
	}
	home := a.siteHome(site, root)
	before := a.lookAtSite(site, home, home+"wp-login.php")
	if len(before) == 0 || !before[0].works() {
		r.Unchecked = "its front page did not work before the update either"
	}
	for i := range list {
		stop := a.updateOne(site, root, &list[i], before)
		r.Items = append(r.Items, list[i])
		if stop != "" {
			r.Broken = stop
			break
		}
	}
	a.cache.invalidate(wpStateKey(site.Domain))
	_ = a.clearPages(site, nil)
	a.fillCache(site)
	a.saveUpdates(site.Domain, r)
	if r.Broken != "" {
		msg := r.says() + " The website does not work: " + r.Broken + ". hostQ stopped here."
		if r.Backup != "" {
			msg += " The backup " + r.Backup + " is from before the updates."
		}
		return "", errors.New(strings.TrimSpace(msg))
	}
	if r.count("ok") == 0 {
		return "", errors.New(r.says())
	}
	return r.says(), nil
}

// dropUndo removes copies that stayed because hostQ was stopped meanwhile.
func (a *App) dropUndo() {
	old, _ := filepath.Glob(filepath.Join(a.cfg.DataDir, "updates", "undo-*.zip"))
	for _, p := range old {
		if info, err := os.Stat(p); err == nil && time.Since(info.ModTime()) > 2*time.Hour {
			_ = os.Remove(p)
		}
	}
}
