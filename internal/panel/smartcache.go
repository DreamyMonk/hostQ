package panel

import (
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/DreamyMonk/hostQ/assets"
)

// Smart clearing. A small plugin in WordPress names the pages that changed, so all
// others can stay stored for hours. It leaves a note in a folder that only its own
// website and hostQ can open: no network, no password. hostQ looks every two
// seconds.
//
// The plugin itself asks Nginx to keep a page longer, and only while hostQ
// listens. Without the plugin or without hostQ, pages are kept for the short time
// of the page cache, so an old page can never stay for long.

var smartPlugin = assets.CachePlugin

// It is not in /run, which is small and which the whole server needs.
var smartDir = "/var/lib/hostq-cache"

const (
	smartNotes   = 200             // more notes at once clear the whole website
	smartQuiet   = 8 * time.Second // a page that was being made during a change is old too
	smartLongest = time.Minute
	smartWarm    = 30 * time.Minute // Nginx forgets a page that nobody opens for an hour
)

// smartChanged makes the watcher read the list of websites again at once.
var smartChanged int32

func smartFolder(domain string) string { return filepath.Join(smartDir, domain) }

func smartPluginText(domain string) string {
	return strings.Replace(smartPlugin, "{{DIR}}", filepath.ToSlash(smartFolder(domain)), 1)
}

func (a *App) smartPluginPath(site Site) (string, bool) {
	root, ok := a.siteWP(site)
	return filepath.Join(root, "wp-content", "mu-plugins", "hostq-cache.php"), ok
}

// SmartUse is what the page about caching shows.
type SmartUse struct{ On, Fits, Missing bool }

func (a *App) smartUse(site Site) (u SmartUse) {
	m, _ := a.loadSiteMeta(site.Domain)
	p, wp := a.smartPluginPath(site)
	u.On, u.Fits = m.Smart, wp && site.Cache && site.Backend != "apache"
	if u.On && u.Fits {
		data, err := a.readSmall(p)
		u.Missing = err != nil || string(data) != smartPluginText(site.Domain)
	}
	return u
}

// placeSmartPlugin writes the plugin with the rights of the website.
func (a *App) placeSmartPlugin(site Site) error {
	p, ok := a.smartPluginPath(site)
	if !ok {
		return errors.New("no WordPress was found on this website")
	}
	if err := a.smartFolderFor(site.Domain); err != nil {
		return err
	}
	var err error
	if e := asFileOwner(filepath.Dir(p), func() {
		if err = os.MkdirAll(filepath.Dir(p), 0755); err == nil {
			err = writeFileAtomic(p, []byte(smartPluginText(site.Domain)), 0644)
		}
	}); e != nil {
		return e
	}
	return err
}

func (a *App) removeSmartPlugin(site Site) {
	if p, ok := a.smartPluginPath(site); ok {
		_ = asFileOwner(filepath.Dir(p), func() { _ = os.Remove(p) })
	}
	removeSmartFolder(site.Domain)
}

func removeSmartFolder(name string) { dropFolderForSite(smartDir, name) }

// dropFolderForSite empties a folder with the rights of its website, so that a
// link in it cannot lead hostQ to other files. Root only removes the empty folder.
func dropFolderForSite(base, name string) {
	dir := filepath.Join(base, name)
	if name == "" || filepath.Base(name) != name || !fileExists(dir) {
		return
	}
	_ = asFolderOwner(dir, func() {
		list, _ := os.ReadDir(dir)
		for _, e := range list {
			_ = os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	})
	_ = os.Remove(dir)
}

func (a *App) smartFolderFor(domain string) error {
	m, _ := a.loadSiteMeta(domain)
	return folderForSite(smartDir, domain, m)
}

// folderForSite makes a folder that only one website and hostQ can open. Its
// parent belongs to root, so a website cannot replace the folder with a link.
func folderForSite(base, name string, m SiteMeta) error {
	if err := os.MkdirAll(base, 0755); err != nil {
		return err
	}
	dir := filepath.Join(base, name)
	if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	owner, also := "www-data", ""
	if m.User != "" {
		if owner = m.phpUser(); m.Locked {
			also = m.User // hostQ and scheduled tasks change pages as this one
		}
	}
	chownToRunner(dir, owner)
	return shareFolder(dir, also)
}

// setSmart turns smart clearing on or off.
func (a *App) setSmart(site Site, on bool) error {
	if on && !a.smartUse(site).Fits {
		return errors.New("smart clearing needs WordPress and the page cache")
	}
	var err error
	if on {
		err = a.placeSmartPlugin(site)
	}
	if err == nil {
		m, ok := a.siteMetaOf(site.Domain)
		if !ok {
			return errors.New("the website was not found")
		}
		m.Smart = on
		err = a.saveSiteMeta(m)
	}
	if !on || err != nil {
		a.removeSmartPlugin(site)
	}
	atomic.StoreInt32(&smartChanged, 1)
	return err
}

func (a *App) smartTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	on := action == "smart-on"
	if !on && action != "smart-off" {
		return res, errUnknownAction
	}
	a.withConfigLock(func() { err = a.setSmart(site, on) })
	if err == nil {
		err = a.clearPages(site, nil) // pages from before were stored under the other rules
		a.fillCache(site)
	}
	if err != nil {
		if customer {
			err = a.customerError(err)
		}
		return res, err
	}
	if on {
		return toolResult{msg: "Smart clearing is on. WordPress now has a Clear cache button in its top bar."}, nil
	}
	return toolResult{msg: "Smart clearing is off, and its plugin was removed."}, nil
}

// ---- Clearing single pages ---------------------------------------------------

// storedKey finds the address that a file of the page cache belongs to. Nginx
// writes it near the start.
func storedKey(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, 16<<10)
	n, _ := io.ReadFull(f, head)
	text := string(head[:n])
	i := strings.Index(text, "\nKEY: ")
	if i < 0 {
		return ""
	}
	text = text[i+6:]
	if i = strings.IndexByte(text, '\n'); i < 0 {
		return ""
	}
	return text[:i]
}

// pageMatcher tells whether a stored page is one of the paths, or belongs to one:
// further pages of a list, its feed, its comments. nil means the whole website.
func pageMatcher(hosts, paths []string) *regexp.Regexp {
	names, wanted := []string{}, []string{}
	for _, h := range hosts {
		names = append(names, regexp.QuoteMeta(h))
	}
	for _, p := range paths {
		wanted = append(wanted, regexp.QuoteMeta(strings.TrimRight(p, "/")))
	}
	tail := "/"
	if paths != nil {
		tail = `(?:` + strings.Join(wanted, "|") + `)(?:/(?:(?:page/|comment-page-)?\d+|feed(?:/[a-z0-9]+)?|embed|amp)?)?/?(?:\?.*)?(?:On|Off)?$`
	}
	return regexp.MustCompile(`(?i)^https?(?:GET|HEAD)(?:` + strings.Join(names, "|") + `)` + tail)
}

// clearPages removes stored pages of one website. It works with the rights of
// Nginx, which owns the files.
func (a *App) clearPages(site Site, paths []string) error {
	if paths != nil && len(paths) == 0 {
		return nil
	}
	re := pageMatcher(a.siteHosts(site.Domain), paths)
	return asFileOwner(fastcgiCacheDir, func() {
		_ = filepath.WalkDir(fastcgiCacheDir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() && re.MatchString(storedKey(p)) {
				_ = os.Remove(p)
			}
			return nil
		})
	})
}

// ---- Notes from the websites -------------------------------------------------

type smartWork struct {
	all, button bool
	paths       map[string]bool
	first, due  time.Time
}

// readNote reads one note. The website writes these, so they can hold anything.
func readNote(path string) (lines []string) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|noFollow, 0)
	if err != nil {
		return nil
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	data, _ := io.ReadAll(io.LimitReader(f, 256<<10))
	for _, l := range strings.Split(string(data), "\n") {
		if l = strings.TrimSpace(l); l == "all" || l == "button" || strings.HasPrefix(l, "/") && len(l) < 2000 {
			lines = append(lines, l)
		}
	}
	return lines
}

// takeNotes empties a website's folder and adds what it finds to the work.
func takeNotes(dir string, w *smartWork) (found bool) {
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	names, _ := f.Readdirnames(smartNotes * 5)
	f.Close()
	if len(names) == 0 {
		return false // nearly always
	}
	_ = asFolderOwner(dir, func() { found = readNotes(dir, names, w) })
	return found
}

func readNotes(dir string, names []string, w *smartWork) (found bool) {
	for i, name := range names {
		p := filepath.Join(dir, name)
		if !strings.HasSuffix(name, ".go") {
			if info, err := os.Lstat(p); err == nil && time.Since(info.ModTime()) > time.Hour {
				_ = os.RemoveAll(p)
			}
			continue
		}
		lines := []string{"all"}
		if i < smartNotes {
			lines = readNote(p)
		}
		_ = os.RemoveAll(p)
		for _, l := range lines {
			found = true
			switch l {
			case "all":
				w.all = true
			case "button":
				w.button = true
			default:
				w.paths[l] = true
			}
		}
	}
	if len(w.paths) > smartNotes {
		w.all = true
	}
	return found
}

func (w *smartWork) list() []string {
	if w.all || w.button {
		return nil
	}
	list := []string{}
	for p := range w.paths {
		list = append(list, p)
	}
	return list
}

// watchSmart runs for as long as hostQ does.
func (a *App) watchSmart() {
	work := map[string]*smartWork{}
	warm := map[string]time.Time{}
	sites := []Site{}
	for i := 0; ; i++ {
		if atomic.SwapInt32(&smartChanged, 0) == 1 || i%15 == 0 { // every half minute
			sites = sites[:0]
			known := map[string]bool{"ready": true}
			for _, m := range a.listSiteMeta() {
				known[m.Domain] = m.Smart
				if m.Smart && m.Cache {
					if s, ok := a.findSite(m.Domain); ok {
						if err := a.smartFolderFor(m.Domain); err == nil {
							sites = append(sites, s)
						}
					}
				}
			}
			old, _ := os.ReadDir(smartDir)
			for _, e := range old { // of websites that are gone
				if !known[e.Name()] {
					removeSmartFolder(e.Name())
				}
			}
			if len(sites) > 0 {
				ready := filepath.Join(smartDir, "ready")
				if err := os.WriteFile(ready, nil, 0644); err != nil {
					log.Printf("smart clearing: %v", err)
				}
			}
		}
		now := time.Now()
		for _, s := range sites {
			a.smartRound(s, work, now)
			if last, ok := warm[s.Domain]; !ok || now.Sub(last) > smartWarm {
				if warm[s.Domain] = now; ok {
					a.fillCache(s) // stored pages only cost a moment
				}
			}
		}
		time.Sleep(2 * time.Second)
	}
}

func (a *App) smartRound(s Site, work map[string]*smartWork, now time.Time) {
	w := work[s.Domain]
	if w == nil {
		w = &smartWork{paths: map[string]bool{}}
	}
	if takeNotes(smartFolder(s.Domain), w) {
		if w.first.IsZero() {
			w.first = now
		}
		w.due = now.Add(smartQuiet)
		if last := w.first.Add(smartLongest); w.due.After(last) {
			w.due = last
		}
		work[s.Domain] = w
		if err := a.clearPages(s, w.list()); err != nil {
			log.Printf("%s: pages not cleared: %v", s.Domain, err)
		}
		return
	}
	if w.first.IsZero() || now.Before(w.due) {
		return
	}
	delete(work, s.Domain)
	go a.finishSmart(s, w)
}

// finishSmart clears once more, because a page can have been in the making while
// it changed, and then opens the pages, so that no visitor has to wait.
func (a *App) finishSmart(s Site, w *smartWork) {
	if w.button {
		if _, err := a.purgeSiteCache(s); err != nil {
			log.Printf("%s: Clear cache in WordPress: %v", s.Domain, err)
		}
		return
	}
	list := w.list()
	if err := a.clearPages(s, list); err != nil {
		log.Printf("%s: pages not cleared: %v", s.Domain, err)
	}
	if a.loadCF(s.Domain).Edge {
		if err := a.cfPurge(s.Domain); err != nil {
			log.Printf("%s: Cloudflare still has old pages for up to ten minutes: %v", s.Domain, err)
		}
	}
	a.fillCache(s, list...)
}

// refreshSmartPlugins brings the plugin of this version to the websites that have
// an older one. A plugin that somebody deleted stays away.
func (a *App) refreshSmartPlugins() {
	for _, m := range a.listSiteMeta() {
		if s, ok := a.findSite(m.Domain); ok && m.Smart {
			p, wp := a.smartPluginPath(s)
			if data, err := a.readSmall(p); wp && err == nil && string(data) != smartPluginText(m.Domain) {
				if err := a.placeSmartPlugin(s); err != nil {
					log.Printf("%s: %v", m.Domain, err)
				}
			}
		}
	}
}

const smartTemplates = `
{{define "smartcard"}}{{$u := .Use}}{{if $u.Fits}}<div class="card"><div class="sw-head"><h3>Smart clearing {{if $u.Missing}}<span class="badge warn">plugin missing</span>{{end}}</h3>{{template "switch" (dict "To" "/site-tool" "D" .D "N" "Smart clearing" "On" $u.On "A" "smart-on" "B" "smart-off")}}</div>
  <p class="muted">Pages stay stored for up to six hours, so far fewer visitors wait for PHP. A small plugin in WordPress tells hostQ what changed, and only those pages are made again. WordPress also gets a <b>Clear cache</b> button in its top bar.</p>
  {{if $u.Missing}}<p>The plugin was deleted or changed. Until it is back, new pages are only kept for the usual time.</p>{{end}}
  <p class="muted">Changes made directly in the database or in the files of a plugin are not noticed. Press Clear cache after those.</p>
  {{if $u.Missing}}<form method="post" action="/site-tool" data-busy="Working…"><input type="hidden" name="domain" value="{{.D}}"><button class="btn primary" name="action" value="smart-on">Put the plugin back</button></form>{{end}}</div>{{end}}{{end}}
`
