package panel

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func (a *App) backups(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.backupAction(w, r)
		return
	}
	domain := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("site")))
	site, ok := a.findSite(domain)
	if !ok {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	if name := strings.TrimSpace(r.URL.Query().Get("download")); name != "" {
		a.downloadBackup(w, r, site, name)
		return
	}
	policy := a.backupPolicy(site.Domain)
	data := map[string]any{
		"Title":    "Backups",
		"Site":     site,
		"Backups":  a.listBackups(site.Domain),
		"Policy":   policy,
		"Dests":    a.loadDests(),
		"AutoLoad": loadLimit(""),
		"Output":   r.URL.Query().Get("output"),
	}
	// Off-site copies of this site, when the policy names a destination.
	if dest, ok := a.findDest(policy.Destination); ok {
		data["Dest"] = dest
		remote, ready := a.remoteSoon(dest, site.Domain, 4*time.Second)
		data["Remote"], data["RemoteWait"] = remote.list, !ready
		if remote.err != nil {
			data["RemoteErr"] = remote.err.Error()
		}
	}
	a.render(w, "backups", data)
}

func (a *App) backupAction(w http.ResponseWriter, r *http.Request) {
	domain := strings.ToLower(strings.TrimSpace(r.FormValue("domain")))
	site, ok := a.findSite(domain)
	if !ok {
		http.Redirect(w, r, "/sites", http.StatusSeeOther)
		return
	}
	action := r.FormValue("action")
	output := ""
	switch action {
	case "create":
		path, err := a.createSiteBackup(site)
		if err != nil {
			output = "Backup failed: " + err.Error()
			a.audit("backup.create", "failure", site.Domain)
			break
		}
		output = "Backup created: " + filepath.Base(path) + " (" + a.backupContents(site) + ")"
		a.audit("backup.create", "success", site.Domain)
		if a.backupPolicy(site.Domain).Destination != "" {
			// Upload in the background so a large archive can't time out the request.
			a.copyOffsite(site.Domain, path)
			output += " — copying it off-site in the background."
		}
	case "policy":
		load := strings.TrimSpace(r.FormValue("max_load"))
		if !isLoad(load) {
			load = ""
		}
		dest := r.FormValue("destination")
		if _, ok := a.findDest(dest); !ok {
			dest = ""
		}
		err := a.editPolicy(site.Domain, func(p *BackupPolicy) {
			if p.Destination != dest {
				p.forgetStorage()
			}
			p.Destination, p.MaxLoad = dest, load
			p.Frequency = cleanBackupFrequency(r.FormValue("frequency"))
			p.Keep = cleanInt(r.FormValue("keep"), 7, 1, 365)
			p.Hour = cleanInt(r.FormValue("hour"), 3, 0, 23)
			p.RemoteKeep = cleanInt(r.FormValue("remote_keep"), 30, 1, 3650)
		})
		a.cache.invalidate("offsite:" + site.Domain)
		if err != nil {
			output = "Policy save failed: " + err.Error()
		} else {
			output = "Automatic backup policy saved."
		}
	case "upload":
		name := filepath.Base(r.FormValue("name"))
		local := a.backupPath(site.Domain, name)
		if _, err := os.Stat(local); err != nil {
			output = "Backup not found."
			break
		}
		if a.backupPolicy(site.Domain).Destination == "" {
			output = "Choose an off-site destination in the automatic backup settings first."
			break
		}
		a.copyOffsite(site.Domain, local)
		output = "Copying " + name + " off-site in the background. Refresh in a minute to see it under Off-site copies."
	case "fetch":
		name := filepath.Base(r.FormValue("name"))
		dest, ok := a.findDest(a.backupPolicy(site.Domain).Destination)
		if !ok {
			output = "No off-site destination configured."
			break
		}
		inBackground(func() {
			domain := site.Domain
			err := a.fetchRemoteBackup(dest, domain, name)
			_ = a.editPolicy(domain, func(p *BackupPolicy) {
				if p.FetchErr = ""; err != nil {
					p.FetchErr = name + ": " + system.Shorten(err.Error(), 300)
				}
			})
			if err != nil {
				a.audit("backup.fetch", "failure", domain+"/"+name+": "+err.Error())
				return
			}
			a.audit("backup.fetch", "success", domain+"/"+name+" ← "+dest.Name)
		})
		output = "Downloading " + name + " from " + dest.Name + ". Refresh shortly — it will appear in the local list, ready to restore."
	case "delete":
		name := filepath.Base(r.FormValue("name"))
		if err := os.Remove(a.backupPath(site.Domain, name)); err != nil {
			output = "Delete failed: " + err.Error()
		} else {
			output = "Backup deleted."
			a.audit("backup.delete", "success", site.Domain+"/"+name)
		}
	case "restore":
		mode := r.FormValue("mode")
		name := filepath.Base(r.FormValue("name"))
		err := a.restoreBackup(site, a.backupPath(site.Domain, name), mode)
		if err != nil {
			output = "Restore failed: " + err.Error()
			a.audit("backup.restore", "failure", site.Domain+"/"+mode)
		} else {
			output = "Restore complete: " + mode
			if mode != "files" {
				output += a.loginAfterRestore(site, a.backupPath(site.Domain, name))
			}
			if mode != "database" {
				output += a.notInBackup(site, a.backupPath(site.Domain, name))
			}
			a.audit("backup.restore", "success", site.Domain+"/"+mode)
		}
	}
	http.Redirect(w, r, "/backups?site="+site.Domain+"&output="+template.URLQueryEscaper(output), http.StatusSeeOther)
}

// backupContents says what a backup made now holds.
func (a *App) backupContents(site Site) string {
	dbs, err := a.databasesToBackUp(site)
	switch {
	case err != nil:
		return "files"
	case len(dbs) == 0:
		return "files; no database belongs to this website"
	}
	return "files and database " + strings.Join(dbs, ", ")
}

// inBackground runs work that outlives its request. It counts as running work,
// so a panel update waits for it.
func inBackground(work func()) {
	atomic.AddInt32(&activeWork, 1)
	go func() {
		defer atomic.AddInt32(&activeWork, -1)
		work()
	}()
}

func (a *App) copyOffsite(domain, path string) {
	inBackground(func() { gently(func() { _, _ = a.offsiteCopy(domain, path) }) })
}

var siteBackupDir = "/var/backups/hostq/sites"

func (a *App) backupRoot(domain string) string {
	return filepath.Join(siteBackupDir, domain)
}

func (a *App) backupPath(domain, name string) string {
	return filepath.Join(a.backupRoot(domain), filepath.Base(name))
}

func (a *App) listBackups(domain string) []BackupInfo {
	entries, err := os.ReadDir(a.backupRoot(domain))
	if err != nil {
		return nil
	}
	backups := []BackupInfo{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".zip") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		taken := backupTaken(entry.Name(), info.ModTime())
		backups = append(backups, BackupInfo{
			Name:    entry.Name(),
			Domain:  domain,
			Path:    filepath.Join(a.backupRoot(domain), entry.Name()),
			Size:    humanSize(info.Size()),
			Created: taken.Format("2006-01-02 15:04"),
			Taken:   taken,
			Changed: info.ModTime(),
			Bytes:   info.Size(),
		})
	}
	sort.Slice(backups, func(i, j int) bool { return backups[i].Changed.After(backups[j].Changed) })
	return backups
}

func (a *App) downloadBackup(w http.ResponseWriter, r *http.Request, site Site, name string) {
	path := a.backupPath(site.Domain, name)
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filepath.Base(path)+"\"")
	http.ServeFile(w, r, path)
}

func (a *App) backupPolicy(domain string) BackupPolicy {
	policies := a.readBackupPolicies()
	if policy, ok := policies[domain]; ok {
		if policy.Keep < 1 {
			policy.Keep = 7
		}
		if policy.MaxLoad == "1.50" { // was the same for every server, and nobody chose it
			policy.MaxLoad = ""
		}
		return policy
	}
	return BackupPolicy{Domain: domain, Frequency: "daily", Keep: 7, Hour: 3}
}

func (a *App) readBackupPolicies() map[string]BackupPolicy {
	path := filepath.Join(a.cfg.DataDir, "backup-policies.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]BackupPolicy{}
	}
	var policies map[string]BackupPolicy
	if json.Unmarshal(data, &policies) != nil {
		return map[string]BackupPolicy{}
	}
	return policies
}

func (a *App) saveBackupPolicy(policy BackupPolicy) error {
	policies := a.readBackupPolicies()
	policies[policy.Domain] = policy
	if err := os.MkdirAll(a.cfg.DataDir, 0700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(policies, "", "  ")
	return system.WriteFileAtomic(filepath.Join(a.cfg.DataDir, "backup-policies.json"), data, 0600)
}

func loadIsLow(maxLoad string) bool {
	maxLoad = loadLimit(maxLoad)
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return true
	}
	fields := strings.Fields(string(data))
	if len(fields) == 0 {
		return true
	}
	current, err1 := strconv.ParseFloat(fields[0], 64)
	max, err2 := strconv.ParseFloat(maxLoad, 64)
	return err1 != nil || err2 != nil || current <= max
}

func (a *App) pruneBackups(domain string, keep int) {
	if keep < 1 {
		keep = 7
	}
	for _, b := range surplusBackups(a.listBackups(domain), keep) {
		_ = os.Remove(b.Path)
	}
}

func isLoad(s string) bool {
	n, err := strconv.ParseFloat(s, 64)
	return err == nil && n > 0 && n < 10000
}

func cleanBackupFrequency(value string) string {
	switch value {
	case "weekly", "monthly":
		return value
	default:
		return "daily"
	}
}

func cleanInt(value string, fallback, min, max int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	if parsed < min {
		return min
	}
	if parsed > max {
		return max
	}
	return parsed
}

func humanSize(size int64) string {
	units := []string{"B", "KB", "MB", "GB"}
	value := float64(size)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value = value / 1024
		unit++
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}
