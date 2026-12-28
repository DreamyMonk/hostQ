package panel

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/assets"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Lock code: the PHP of a website runs as a second Linux user that can read the
// code but only write to the folders for uploads and stored pages. Somebody who
// breaks in can then not change the code. The database stays open to them, because
// the website needs it.
//
// The code keeps its owner. hostQ, WP-CLI, SFTP and scheduled tasks work as that
// owner, so updates from hostQ need no unlocking. WordPress cannot update itself
// any more; hostQ starts its automatic updates instead.

var lockPlugin = assets.LockPlugin

// lockUpkeepEvery is how often WordPress looks for automatic updates itself.
const lockUpkeepEvery = 12 * time.Hour

// phpUser is the user that a separated website's PHP runs as.
func (m SiteMeta) phpUser() string {
	if m.Locked {
		return siteuser.ReaderName(m.Domain)
	}
	return m.User
}

func (a *App) lockPluginPath(site Site) (string, bool) {
	wp, ok := a.siteWP(site)
	return filepath.Join(wp, "wp-content", "mu-plugins", "hostq-lock.php"), ok
}

// setLock locks or unlocks the code of a website. The caller holds the
// configuration lock. If something fails, the website is as before.
func (a *App) setLock(site Site, on bool) error {
	m, ok := a.siteMetaOf(site.Domain)
	if !ok {
		return errors.New("the website was not found")
	}
	if on == m.Locked {
		return nil
	}
	if !on {
		return a.unlockSite(site, m)
	}
	wp, isWP := a.siteWP(site)
	if !isWP || !m.usesPHP() {
		return errors.New("only a website with WordPress can be locked")
	}
	if !a.ownUser(site.Domain) {
		return errors.New("the website needs its own user first")
	}
	if err := a.lockSite(site, m, wp); err != nil {
		m.Locked = true // whatever was changed goes back
		if e := a.unlockSite(site, m); e != nil {
			return fmt.Errorf("%v. The website could not be put back completely either: %w", err, e)
		}
		return err
	}
	return nil
}

func (a *App) lockSite(site Site, m SiteMeta, wp string) error {
	var err error
	if e := siteuser.AsFileOwner(wp, func() {
		for _, name := range []string{"uploads", "cache"} {
			dir := filepath.Join(wp, "wp-content", name)
			info, e := os.Lstat(dir)
			if os.IsNotExist(e) {
				e = os.Mkdir(dir, 0755)
			} else if e == nil && !info.IsDir() {
				e = errors.New("wp-content/" + name + " is a link. Lock code needs a real folder there")
			}
			if e != nil && err == nil {
				err = e
			}
		}
	}); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	reader := siteuser.ReaderName(site.Domain)
	if err := siteuser.Add(reader); err != nil {
		return err
	}
	top := siteFolder(a.cfg.WebRoot, site.Domain)
	if err := siteuser.SetCodeLock(top, true); err != nil {
		return fmt.Errorf("the file rights could not be set: %w", err)
	}
	config := filepath.Join(wp, "wp-config.php")
	if !system.FileExists(config) { // WordPress also looks one folder up
		config = filepath.Join(filepath.Dir(wp), "wp-config.php")
	}
	if err := siteuser.CheckCodeLock(reader, wp, config); err != nil {
		return err
	}
	if p, ok := a.lockPluginPath(site); ok {
		if e := siteuser.AsFileOwner(filepath.Dir(p), func() {
			if err = os.MkdirAll(filepath.Dir(p), 0755); err == nil {
				err = system.WriteFileAtomic(p, []byte(lockPlugin), 0644)
			}
		}); e != nil || err != nil {
			return firstError(e, err)
		}
	}
	m.Locked = true
	if err := a.applySite(m, a.hasCert(site.Domain), false); err != nil {
		return err
	}
	a.refreshNoteFolder(m)
	// PHP from before the change, or something that it left running, could still write.
	_ = exec.Command("pkill", "-KILL", "-u", m.User).Run()
	if hasSiteRedis(m.Domain) { // it runs as the same user, and comes back by itself
		siteRedisAnswers(siteuser.Name(m.Domain), 3*time.Second)
	}
	return nil
}

func (a *App) unlockSite(site Site, m SiteMeta) error {
	m.Locked = false
	if err := a.applySite(m, a.hasCert(site.Domain), false); err != nil {
		return err
	}
	siteuser.Drop(siteuser.ReaderName(site.Domain))
	if p, ok := a.lockPluginPath(site); ok {
		_ = siteuser.AsFileOwner(filepath.Dir(p), func() { _ = os.Remove(p) })
	}
	a.refreshNoteFolder(m)
	err := siteuser.SetCodeLock(siteFolder(a.cfg.WebRoot, site.Domain), false)
	a.closeSecrets(site.Domain)
	return err
}

// refreshNoteFolder lets PHP's new user leave notes about changed pages, and reach
// the Redis of the website.
func (a *App) refreshNoteFolder(m SiteMeta) {
	if m.Smart {
		if err := a.smartFolderFor(m.Domain); err != nil {
			log.Printf("%s: %v", m.Domain, err)
		}
	}
	if hasSiteRedis(m.Domain) {
		if err := a.siteRedisFolder(m); err != nil {
			log.Printf("%s: %v", m.Domain, err)
		}
	}
}

func firstError(list ...error) error {
	for _, err := range list {
		if err != nil {
			return err
		}
	}
	return nil
}

// wpAutoUpdate does what WordPress does by itself twice a day, with the owner's
// settings. Plugins are loaded, because some decide what may be updated. The list
// of updates is fetched again: the website could have changed the stored one.
func wpAutoUpdate(wp string) (string, error) {
	cmd, cancel, ok := webCommand(15*time.Minute, wp, "wp", "--path="+wp, "--skip-themes", "--no-color", "eval", "foreach (array('core', 'plugins', 'themes') as $t) { delete_site_transient('update_' . $t); } wp_maybe_auto_update();")
	defer cancel()
	if !ok {
		return "", siteuser.ErrNoWebUser
	}
	out, err := siteOutput(cmd, true)
	return strings.TrimSpace(string(out)), err
}

// keepLocked sets the rights of new files and starts the automatic updates.
func (a *App) keepLocked() {
	time.Sleep(3 * time.Minute)
	for {
		for _, m := range a.listSiteMeta() {
			if !m.Locked {
				continue
			}
			site, ok := a.findSite(m.Domain)
			if !ok {
				continue
			}
			siteuser.Relock(site.Root)
			if wp, ok := a.siteWP(site); ok && site.Enabled {
				if out, err := wpAutoUpdate(wp); err != nil {
					log.Printf("%s: automatic updates of WordPress: %v", m.Domain, system.CommandError([]byte(out), err))
				}
				siteuser.Relock(site.Root)
			}
		}
		time.Sleep(lockUpkeepEvery)
	}
}
