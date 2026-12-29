package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Limits of a customer count for each of their websites. hostQ stops everything
// it does itself (uploads, copies, installs) before a website gets too
// big. What the website writes by itself can only be noticed afterwards, because
// real disk quotas need a file system that was set up for them. A website that
// used up its traffic goes offline until the next month.

const (
	mb = int64(1) << 20
	gb = int64(1) << 30
)

func siteFolder(webRoot, domain string) string { return filepath.Join(webRoot, domain) }

// SiteUse is what a website uses and may use. 0 as a limit means no limit.
type SiteUse struct {
	Disk, DiskMax       int64
	Traffic, TrafficMax int64
}

func percent(used, max int64) int {
	if max <= 0 {
		return 0
	}
	if p := used * 100 / max; p < 100 {
		return int(p)
	}
	return 100
}

func (u SiteUse) DiskPct() int      { return percent(u.Disk, u.DiskMax) }
func (u SiteUse) TrafficPct() int   { return percent(u.Traffic, u.TrafficMax) }
func (u SiteUse) DiskText() string  { return useText(u.Disk, u.DiskMax) }
func (u SiteUse) MonthText() string { return useText(u.Traffic, u.TrafficMax) }

func useText(used, max int64) string {
	if max <= 0 {
		return humanSize(used)
	}
	return humanSize(used) + " of " + humanSize(max)
}

// Warnings says in plain words what is nearly or fully used.
func (u SiteUse) Warnings() []string {
	out := []string{}
	if p := u.DiskPct(); p >= 100 {
		out = append(out, "The disk space of this website is used up ("+u.DiskText()+"). Delete files you no longer need.")
	} else if p >= 80 {
		out = append(out, "This website uses "+u.DiskText()+" of disk space.")
	}
	if p := u.TrafficPct(); p >= 100 {
		out = append(out, "The traffic for this month is used up ("+u.MonthText()+").")
	} else if p >= 80 {
		out = append(out, "This website used "+u.MonthText()+" of traffic this month. At the limit it goes offline until next month.")
	}
	return out
}

// strictest returns the lower of two limits, where 0 is no limit.
func strictest(a, b int64) int64 {
	if a == 0 || b != 0 && b < a {
		return b
	}
	return a
}

// siteLimits returns the limits of a website in bytes. When two customers share
// it, the lower ones count.
func (a *App) siteLimits(domain string) (disk, traffic int64) {
	list, _ := a.readCustomers()
	for _, c := range list {
		if c.owns(domain) {
			disk = strictest(disk, int64(c.DiskMB)*mb)
			traffic = strictest(traffic, int64(c.TrafficGB)*gb)
		}
	}
	return disk, traffic
}

func (a *App) siteUse(domain string) SiteUse {
	u := SiteUse{Disk: int64(metrics.size(domain)), Traffic: int64(metrics.monthBytes(domain, time.Now()))}
	u.DiskMax, u.TrafficMax = a.siteLimits(domain)
	return u
}

// measureFolder measures a folder now.
var measureFolder = func(dir string) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "du", "-sk", dir+"/").Output()
	f := strings.Fields(string(out))
	if len(f) == 0 {
		if err == nil {
			err = errors.New("no size")
		}
		return 0, err
	}
	kb, err := strconv.ParseInt(f[0], 10, 64) // du also fails for one file that vanished
	return kb * 1024, err
}

// diskLeft measures a website and says how many bytes it may still grow, or -1
// when it has no limit.
func (a *App) diskLeft(domain string) (int64, error) {
	max, _ := a.siteLimits(domain)
	if max == 0 {
		return -1, nil
	}
	used, err := measureFolder(siteFolder(a.cfg.WebRoot, domain))
	if err != nil {
		return 0, errors.New("the disk space of this website could not be measured. Try again")
	}
	metrics.setSize(domain, float64(used))
	a.cache.invalidate("sites")
	if used >= max {
		return 0, nil
	}
	return max - used, nil
}

// roomFor refuses work that would make a website bigger than it may be.
func (a *App) roomFor(domain string, bytes int64) error {
	left, err := a.diskLeft(domain)
	if err != nil {
		return err
	}
	if left >= 0 && bytes >= left {
		max, _ := a.siteLimits(domain)
		return fmt.Errorf("this website may use %s, and %s is left. Delete files you no longer need, or ask your hosting provider for more", humanSize(max), humanSize(left))
	}
	return nil
}

// ---- Traffic of a calendar month ---------------------------------------------

type monthUse struct {
	Month string  `json:"m"`
	Bytes float64 `json:"b"`
}

func (m *metricStore) setSize(domain string, bytes float64) {
	m.mu.Lock()
	m.sizes[domain] = bytes
	m.mu.Unlock()
}

func (m *metricStore) monthBytes(domain string, now time.Time) float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if u := m.months[domain]; u.Month == now.Format("2006-01") {
		return u.Bytes
	}
	return 0
}

// addMonth counts traffic. A website that has no counter yet starts with what
// the hourly history knows about this month. It is called before the sample
// itself goes into that history.
func (m *metricStore) addMonth(domain string, bytes float64, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, known := m.months[domain]
	if month := now.Format("2006-01"); u.Month != month {
		u = monthUse{Month: month}
		if s := m.series[domain]; s != nil && !known {
			start, last := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Unix(), int64(0)
			for _, p := range s.Hour {
				if p.T >= start {
					u.Bytes += p.V[1]
				}
				last = p.T + 3600
			}
			for _, p := range s.Min {
				if p.T >= start && p.T >= last {
					u.Bytes += p.V[1]
				}
			}
		}
	}
	u.Bytes += bytes
	if m.months == nil {
		m.months = map[string]monthUse{}
	}
	m.months[domain] = u
}

// ---- Keeping websites to their traffic ----------------------------------------

var trafficMu sync.Mutex

// trafficOver decides whether a website has to be offline now.
func trafficOver(m SiteMeta, used, max int64, month string) bool {
	return max > 0 && used >= max && m.TrafficPass != month
}

// keepTrafficLimits runs every minute, in the background.
func (a *App) keepTrafficLimits(now time.Time) {
	if !trafficMu.TryLock() {
		return
	}
	defer trafficMu.Unlock()
	month := now.Format("2006-01")
	for _, site := range a.listSites() {
		_, max := a.siteLimits(site.Domain)
		if max == 0 && site.Enabled {
			continue
		}
		m, ok := a.loadSiteMeta(site.Domain)
		if !ok {
			continue
		}
		over := trafficOver(m, int64(metrics.monthBytes(site.Domain, now)), max, month)
		if over == m.Paused || over && !site.Enabled {
			continue
		}
		a.withConfigLock(func() {
			a.cache.invalidate("sites", "answer:"+site.Domain)
			action, err := "site.traffic-pause", error(nil)
			if over {
				err = a.setOffline(site.Domain, true, true)
			} else {
				action, err = "site.traffic-resume", a.setOffline(site.Domain, false, false)
			}
			status := "success"
			if err != nil {
				status = "failure"
				log.Printf("%s for %s: %v", action, site.Domain, err)
			}
			a.audit(action, status, site.Domain)
		})
	}
}

// setOffline takes a website offline or back online. paused marks one that comes
// back by itself. The caller holds the configuration lock.
func (a *App) setOffline(domain string, off, paused bool) error {
	m, ok := a.siteMetaOf(domain)
	if !ok {
		return errors.New("the website was not found")
	}
	defer a.syncFileUsers()
	defer a.cache.invalidate("sites")
	m.Suspended, m.Paused = off, off && paused
	link := a.enabledLinkPath(domain)
	if off {
		// Recorded first, so that no repair puts it back online meanwhile.
		if err := a.saveSiteMeta(m); err != nil {
			return err
		}
		if err := os.Remove(link); err != nil && !os.IsNotExist(err) {
			return err
		}
		if m.App != nil { // it would only take memory
			if err := a.runSiteApp(m, false); err != nil {
				return err
			}
		}
		a.writeNoWebsite()
		return testAndReloadNginx()
	}
	if m.App != nil {
		if err := a.runSiteApp(m, false); err != nil {
			return err
		}
	}
	_ = os.Remove(link)
	if err := os.Symlink(filepath.Join(a.cfg.NginxSitesDir, domain), link); err != nil {
		return err
	}
	a.writeNoWebsite()
	if err := testAndReloadNginx(); err != nil {
		_ = os.Remove(link) // a broken site must not stop the others
		a.writeNoWebsite()
		return err
	}
	return a.saveSiteMeta(m)
}

// letTrafficGoOn puts a website online again until the end of the month, although
// its traffic is used up.
func (a *App) letTrafficGoOn(domain string, now time.Time) error {
	m, ok := a.siteMetaOf(domain)
	if !ok {
		return errors.New("the website was not found")
	}
	m.TrafficPass = now.Format("2006-01")
	return a.saveSiteMeta(m)
}

func (a *App) trafficPath() string { return filepath.Join(a.cfg.DataDir, "traffic.json") }

func (a *App) saveTraffic() error {
	metrics.mu.Lock()
	data, err := json.Marshal(metrics.months)
	metrics.mu.Unlock()
	if err != nil {
		return err
	}
	return system.WriteFileAtomic(a.trafficPath(), data, 0600)
}

func (a *App) loadTraffic() {
	data, err := os.ReadFile(a.trafficPath())
	if err != nil {
		return
	}
	months := map[string]monthUse{}
	if err := json.Unmarshal(data, &months); err != nil {
		log.Printf("traffic counters ignored: %v", err)
		return
	}
	metrics.mu.Lock()
	metrics.months = months
	metrics.mu.Unlock()
}
