package panel

import (
	"path"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

const wpCronMinutes = 5

var wpCronBusy int32

// wpCronPath is the address of wp-cron.php on a website, "" without WordPress.
func (a *App) wpCronPath(site Site) string {
	root, ok := a.siteWP(site)
	if !ok || !site.Enabled || !system.FileExists(filepath.Join(root, "wp-cron.php")) {
		return ""
	}
	rel, err := filepath.Rel(site.Root, root)
	if err != nil {
		return ""
	}
	return path.Join("/", filepath.ToSlash(rel), "wp-cron.php") + "?doing_wp_cron"
}

// runWPCron goes through the websites one after the other, so that a small server
// never does this work for two at once. A round that is still running is not
// started again.
func (a *App) runWPCron(ask func(host, uri string, https bool, timeout time.Duration) (int, string, error)) (asked int) {
	if !atomic.CompareAndSwapInt32(&wpCronBusy, 0, 1) {
		return 0
	}
	defer atomic.StoreInt32(&wpCronBusy, 0)
	for _, site := range a.listSites() {
		if p := a.wpCronPath(site); p != "" && !a.notLiveYet(site.Domain) && !a.isTestCopy(site.Domain) {
			_, _, _ = ask(site.Domain, p, site.SSL, 20*time.Second)
			asked++
		}
	}
	return asked
}
