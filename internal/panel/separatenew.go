package panel

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Every new website gets a Linux user of its own, so that a hacked one cannot
// read the others. Websites from before keep sharing www-data until somebody
// presses the button for all of them, because their files change owner then.

// separateNew is for a website that was just made. It works without a user of its
// own too, so a failure is only told. The caller holds the configuration lock.
func (a *App) separateNew(domain string) (warning string) {
	a.cache.invalidate("sites")
	site, ok := a.findSite(domain)
	if !ok {
		return ""
	}
	if err := a.separateSite(site, true); err != nil {
		log.Printf("%s has no user of its own: %v", domain, err)
		return " It shares its Linux user with other websites, because: " + err.Error() + "."
	}
	a.cache.invalidate("sites")
	a.closeSecrets(domain)
	if err := a.setPrograms(site, true); err != nil {
		log.Printf("%s can start other programs: %v", domain, err)
	}
	a.cache.invalidate("sites")
	return ""
}

// sharedSites are the websites that still run as www-data.
func (a *App) sharedSites() (shared []Site) {
	for _, s := range a.listSites() {
		if m, ok := a.siteMetaOf(s.Domain); ok && m.User == "" {
			shared = append(shared, s)
		}
	}
	return shared
}

// separateAll gives each of them its own user. The lock is free between two
// websites, so that others can work meanwhile.
func (a *App) separateAll(w http.ResponseWriter, r *http.Request) {
	done, failed := 0, []string{}
	for _, s := range a.sharedSites() {
		a.withConfigLock(func() {
			a.cache.invalidate("sites")
			site, ok := a.findSite(s.Domain)
			if !ok {
				return
			}
			if err := a.separateSite(site, true); err != nil {
				failed = append(failed, site.Domain+": "+err.Error())
				return
			}
			a.closeSecrets(site.Domain)
			done++
		})
	}
	a.cache.invalidate("sites")
	msg, status := fmt.Sprintf("%d websites now have their own user.", done), "success"
	if done == 1 {
		msg = "One website now has its own user."
	}
	if len(failed) > 0 {
		msg, status = "Failed for "+strings.Join(failed, "; ")+". Those websites work as before. "+msg, "failure"
		w.Header().Set(resultHeader, "failed")
	}
	a.audit("site.separate-all", status, fmt.Sprintf("%d done, %d failed", done, len(failed)))
	http.Redirect(w, r, "/sites?output="+queryEscape(msg), http.StatusSeeOther)
}

// closeSecrets lets only the website itself read the files with its passwords. A
// website that still runs as www-data could read them otherwise, because Nginx,
// which has to open the website's files, is www-data too. It works with the
// rights of the website, so it leaves files alone that belong to somebody else.
func (a *App) closeSecrets(domain string) {
	m, ok := a.loadSiteMeta(domain)
	top := siteFolder(a.cfg.WebRoot, domain)
	if !ok || m.User == "" || !a.staysInWebRoot(top) {
		return
	}
	dirs := []string{m.Root, filepath.Dir(m.Root)}
	if root, ok := a.siteWP(Site{Domain: domain, Root: m.Root}); ok && root != m.Root {
		dirs = append(dirs, root)
	}
	reader, locked := siteuser.ReaderOf(top)
	_ = siteuser.AsFileOwner(top, func() {
		for _, dir := range dirs {
			if dir != top && !strings.HasPrefix(dir, top+string(os.PathSeparator)) {
				continue
			}
			for _, name := range []string{"wp-config.php", ".env", ".env.production", ".my.cnf"} {
				p := filepath.Join(dir, name)
				if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() && info.Mode()&0007 != 0 {
					if locked { // PHP reads it through the group
						_ = os.Lchown(p, -1, reader.GID)
					}
					_ = os.Chmod(p, info.Mode().Perm()&^0007)
				}
			}
		}
	})
}

func (a *App) closeAllSecrets() {
	for _, m := range a.listSiteMeta() {
		a.closeSecrets(m.Domain)
	}
}

// Settings that hostQ writes name the websites of this server and can hold the
// passwords of scheduled tasks. Only root has to read them.
const (
	confMode = 0640
	cronMode = 0600
)

// closeServerFiles does the same for files that an earlier version wrote.
func (a *App) closeServerFiles() {
	pools, _ := filepath.Glob(poolPath("*", "*"))
	confs, _ := filepath.Glob(filepath.Join(a.cfg.NginxSitesDir, "*"))
	for _, p := range append(confs, pools...) {
		if data, err := os.ReadFile(p); err == nil && bytes.Contains(data[:system.Min(len(data), 200)], []byte("hostQ managed")) {
			_ = os.Chmod(p, confMode)
		}
	}
	for _, p := range []string{hostqCronFile, "/etc/cron.d/hostq-backups"} {
		if system.FileExists(p) {
			_ = os.Chmod(p, cronMode)
		}
	}
}
