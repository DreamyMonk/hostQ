package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/DreamyMonk/hostQ/internal/remote"
)

// What scheduled backups must take care of: the space that websites need, whose turn it
// is, and copies in other places that still have to be made.

// ---- Space -------------------------------------------------------------------

var errDiskLow = errors.New("there is not enough space on the disk")

// backupReserve stays free. MariaDB and WordPress stop when they cannot write.
func backupReserve(total uint64) int64 {
	reserve := int64(total / 20)
	if reserve < 512<<20 {
		return 512 << 20
	}
	if reserve > 5<<30 {
		return 5 << 30
	}
	return reserve
}

var backupSpace = func(dir string) (free, reserve int64, ok bool) {
	used, total, ok := diskUsage(dir)
	return int64(total - used), backupReserve(total), ok
}

// roomFor refuses a file that would leave less than the reserve.
func roomFor(dir string, size int64) error {
	free, reserve, ok := backupSpace(dir)
	if !ok || free-size >= reserve {
		return nil
	}
	need := ""
	if size > 0 {
		need = "about " + humanSize(size) + " are needed, "
	}
	return fmt.Errorf("%w: %s%s are free, and hostQ leaves %s for the websites. Delete old backups or keep fewer copies", errDiskLow, need, humanSize(free), humanSize(reserve))
}

func diskIsLow(err error) bool { return errors.Is(err, errDiskLow) || errors.Is(err, syscall.ENOSPC) }

// spaceWriter stops a backup before it fills the disk.
type spaceWriter struct {
	w     io.Writer
	dir   string
	since int64
}

func (s *spaceWriter) Write(p []byte) (int, error) {
	if s.since += int64(len(p)); s.since >= 16<<20 {
		s.since = 0
		if err := roomFor(s.dir, 0); err != nil {
			return 0, err
		}
	}
	return s.w.Write(p)
}

// dropLeftovers removes what an interrupted backup or download left.
func dropLeftovers(now time.Time) {
	found, _ := filepath.Glob(filepath.Join(siteBackupDir, "*", "*.partial"))
	for _, f := range found {
		if info, err := os.Stat(f); err == nil && now.Sub(info.ModTime()) > 48*time.Hour {
			_ = os.Remove(f)
		}
	}
}

// ---- Which copies stay ----------------------------------------------------------

var backupTimeRe = regexp.MustCompile(`-(\d{4}-\d{2}-\d{2}-\d{6})\.zip$`)

// backupTaken is when a backup was made. A copy that came back from another place is
// newer as a file.
func backupTaken(name string, changed time.Time) time.Time {
	if m := backupTimeRe.FindStringSubmatch(name); m != nil {
		if t, err := time.ParseInLocation("2006-01-02-150405", m[1], time.Local); err == nil {
			return t
		}
	}
	return changed
}

// surplusBackups picks what has to go when only keep may stay. Several of one day go
// first: pressing the button often must not push out the days before. list starts with
// the newest, which always stays.
func surplusBackups(list []BackupInfo, keep int) (gone []BackupInfo) {
	list = append([]BackupInfo{}, list...)
	day := func(b BackupInfo) string { return b.Taken.Format("2006-01-02") }
	for len(list) > keep && len(list) > 1 {
		days := map[string]int{}
		for _, b := range list {
			days[day(b)]++
		}
		drop := len(list) - 1
		for i := drop; i > 0; i-- {
			if days[day(list[i])] > 1 {
				drop = i
				break
			}
		}
		gone = append(gone, list[drop])
		list = append(list[:drop], list[drop+1:]...)
	}
	return gone
}

// ---- The settings ---------------------------------------------------------------

// editPolicy changes the settings of one website. The hourly run is a process of its own,
// so the panel and that one must not write at the same time.
func (a *App) editPolicy(domain string, change func(*BackupPolicy)) error {
	backupPolicyMu.Lock()
	defer backupPolicyMu.Unlock()
	defer a.waitLock("backup-policies.lock")()
	old := a.backupPolicy(domain)
	p := old
	change(&p)
	if p == old {
		return nil
	}
	return a.saveBackupPolicy(p)
}

func (p *BackupPolicy) forgetStorage() {
	p.Destination, p.LastUpload, p.LastUploadErr, p.Upload, p.UploadTries, p.FetchErr = "", "", "", "", 0, ""
}

// destGone is true only when the list of storages can be read and this one is not there.
func (a *App) destGone(id string) bool {
	data, err := os.ReadFile(a.destsPath())
	var list []remote.Dest
	if err != nil || json.Unmarshal(data, &list) != nil {
		return false
	}
	for _, d := range list {
		if d.ID == id {
			return false
		}
	}
	return true
}

// ---- Whose turn it is --------------------------------------------------------------

// lateBackup reports whether a website is without a new backup for too long. The time
// counts from when hostQ first missed one if there is none at all.
func (a *App) lateBackup(p BackupPolicy, now time.Time) (last time.Time, late bool) {
	if last = a.lastBackup(p); !last.IsZero() {
		return last, backupLate(p.Frequency, last, now)
	}
	since, err := time.Parse(time.RFC3339, p.Since)
	if err != nil {
		_ = a.editPolicy(p.Domain, func(p *BackupPolicy) { p.Since = now.Format(time.RFC3339) })
		return last, false
	}
	return last, backupLate(p.Frequency, since, now)
}

func (a *App) oldestBackupFirst(sites []Site) []Site {
	sites = append([]Site{}, sites...)
	when := map[string]time.Time{}
	for _, s := range sites {
		when[s.Domain] = a.lastBackup(a.backupPolicy(s.Domain))
	}
	sort.SliceStable(sites, func(i, j int) bool { return when[sites[i].Domain].Before(when[sites[j].Domain]) })
	return sites
}

// loadLimit: nothing chosen means one and a half for each processor.
func loadLimit(chosen string) string {
	if chosen == "" {
		return fmt.Sprintf("%.2f", 1.5*float64(runtime.NumCPU()))
	}
	return chosen
}

// waitForCalm gives the server ten minutes: also the backup before this one counts.
func waitForCalm(maxLoad string) bool {
	for i := 0; i < 20; i++ {
		if loadIsLow(maxLoad) {
			return true
		}
		time.Sleep(30 * time.Second)
	}
	return loadIsLow(maxLoad)
}

// backUpDue makes the backups whose time has come.
func (a *App) backUpDue() {
	busy := false
	for _, site := range a.oldestBackupFirst(a.listSites()) {
		policy := a.backupPolicy(site.Domain)
		if !backupDue(policy, time.Now()) {
			continue
		}
		// One that is late runs anyway. Visitors go first even then.
		if _, late := a.lateBackup(policy, time.Now()); !late && !loadIsLow(policy.MaxLoad) {
			if busy || !waitForCalm(policy.MaxLoad) {
				busy = true
				fmt.Printf("%s: waiting, the server is busier than %s\n", site.Domain, loadLimit(policy.MaxLoad))
				continue
			}
		}
		path, err := a.createSiteBackup(site)
		if err != nil {
			fmt.Printf("%s: backup failed: %v\n", site.Domain, err)
			a.audit("backup.auto", "failure", site.Domain+": "+err.Error())
			a.noteBackup(site.Domain, err)
			continue
		}
		if err := a.editPolicy(site.Domain, func(p *BackupPolicy) {
			p.LastRun = time.Now().Format(time.RFC3339)
			if p.Destination != "" {
				p.Upload, p.UploadTries = filepath.Base(path), 0
			}
		}); err != nil {
			fmt.Printf("%s: %v\n", site.Domain, err)
		}
		a.audit("backup.auto", "success", site.Domain)
	}
}

// ---- Copies in other places ----------------------------------------------------------

// uploadWaiting names the backup that still has to be copied, "" for none. After six
// failures it is tried twice a day.
func (a *App) uploadWaiting(p BackupPolicy, now time.Time) string {
	if p.Destination == "" || p.Upload == "" && p.LastUploadErr == "" {
		return ""
	}
	if last, err := time.ParseInLocation("2006-01-02 15:04", p.LastUpload, time.Local); err == nil && p.UploadTries >= 6 && now.Sub(last) < 12*time.Hour {
		return ""
	}
	list := a.listBackups(p.Domain)
	for _, b := range list {
		if b.Name == p.Upload {
			return b.Name
		}
	}
	if len(list) == 0 {
		return ""
	}
	return list[0].Name
}

// copyWaiting comes after all backups, because an upload can take hours. Backups that a
// later run makes meanwhile are found too.
func (a *App) copyWaiting() {
	release, ok := a.tryLock("offsite.lock")
	if !ok {
		return
	}
	defer release()
	tried, away := map[string]bool{}, map[string]error{}
	for {
		domain, name := "", ""
		for _, site := range a.listSites() {
			if tried[site.Domain] {
				continue
			}
			if name = a.uploadWaiting(a.backupPolicy(site.Domain), time.Now()); name != "" {
				domain = site.Domain
				break
			}
		}
		if domain == "" {
			return
		}
		tried[domain] = true
		// rclone tries for many minutes when a storage is gone, and that for each website.
		if d, ok := a.findDest(a.backupPolicy(domain).Destination); ok {
			if _, asked := away[d.ID]; !asked {
				_, err := a.listRemoteBackups(d, domain)
				if err != nil && !storageAway(err) {
					err = nil // it answers, so let the upload say what is wrong
				}
				away[d.ID] = err
			}
			if err := away[d.ID]; err != nil {
				a.setUploadStatus(domain, name, err)
				fmt.Printf("%s: off-site copy to %s waits: %v\n", domain, d.Name, err)
				continue
			}
		}
		if to, err := a.offsiteCopy(domain, a.backupPath(domain, name)); err != nil {
			fmt.Printf("%s: off-site copy to %s failed: %v\n", domain, to, err)
		}
	}
}

func storageAway(err error) bool {
	return errors.Is(err, errRcloneTime) || strings.Contains(err.Error(), "dial tcp")
}

// copyTime is how long a file may take: 256 KB a second is slow, and rclone itself gives
// up when nothing moves.
func copyTime(size int64) time.Duration {
	t := time.Duration(size/(256<<10)) * time.Second
	if t < 3*time.Hour {
		return 3 * time.Hour
	}
	if t > 24*time.Hour {
		return 24 * time.Hour
	}
	return t
}

type remoteAnswer struct {
	list []remote.Backup
	err  error
}

// remoteSoon asks a storage what it has. The page does not wait long: somebody may need a
// backup from this server just when the storage does not answer.
func (a *App) remoteSoon(d remote.Dest, domain string, wait time.Duration) (remoteAnswer, bool) {
	key := "offsite:" + domain
	if v, ok := a.cache.get(key); ok {
		r, ready := v.(remoteAnswer)
		return r, ready
	}
	a.cache.set(key, "asking", 50*time.Second)
	done := make(chan remoteAnswer, 1)
	go func() {
		var r remoteAnswer
		r.list, r.err = a.listRemoteBackups(d, domain)
		a.cache.set(key, r, 30*time.Second)
		done <- r
	}()
	select {
	case r := <-done:
		return r, true
	case <-time.After(wait):
		return remoteAnswer{}, false
	}
}
