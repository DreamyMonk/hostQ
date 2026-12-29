package panel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/remote"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// ---- persistence ------------------------------------------------------------

var offsiteMu sync.Mutex

func (a *App) destsPath() string  { return filepath.Join(a.cfg.DataDir, "backup-destinations.json") }
func (a *App) rcloneConf() string { return filepath.Join(a.cfg.DataDir, "rclone.conf") }

func (a *App) loadDests() []remote.Dest {
	data, err := os.ReadFile(a.destsPath())
	if err != nil {
		return nil
	}
	var out []remote.Dest
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

func (a *App) saveDests(ds []remote.Dest) error {
	if err := os.MkdirAll(a.cfg.DataDir, 0700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(ds, "", "  ")
	return system.WriteFileAtomic(a.destsPath(), data, 0600)
}

func (a *App) findDest(id string) (remote.Dest, bool) {
	for _, d := range a.loadDests() {
		if d.ID == id {
			return d, true
		}
	}
	return remote.Dest{}, false
}

// ---- rclone.conf (INI) ------------------------------------------------------
// rclone rewrites a remote's token in place when it refreshes it, so the conf
// file is the source of truth for credentials: we only ever add or remove
// whole sections, never regenerate the file.

func (a *App) writeRemote(name string, kv map[string]string) error {
	cur, _ := os.ReadFile(a.rcloneConf())
	return system.WriteFileAtomic(a.rcloneConf(), []byte(remote.SetINISection(string(cur), name, kv)), 0600)
}

func (a *App) dropRemote(name string) error {
	cur, err := os.ReadFile(a.rcloneConf())
	if err != nil {
		return nil
	}
	return system.WriteFileAtomic(a.rcloneConf(), []byte(remote.RemoveINISection(string(cur), name)), 0600)
}

// ---- input validation -------------------------------------------------------

func (a *App) addDest(in remote.Input) (remote.Dest, error) {
	d, kv, err := remote.Build(in, randomToken()[:10])
	if err != nil {
		return d, err
	}
	offsiteMu.Lock()
	defer offsiteMu.Unlock()
	if err := a.writeRemote(remote.Name(d.ID), kv); err != nil {
		return d, err
	}
	ds := append(a.loadDests(), d)
	if err := a.saveDests(ds); err != nil {
		_ = a.dropRemote(remote.Name(d.ID))
		return d, err
	}
	return d, nil
}

func (a *App) deleteDest(id string) error {
	offsiteMu.Lock()
	defer offsiteMu.Unlock()
	ds := a.loadDests()
	out := ds[:0]
	found := false
	for _, d := range ds {
		if d.ID == id {
			found = true
			continue
		}
		out = append(out, d)
	}
	if !found {
		return errors.New("destination not found")
	}
	if err := a.saveDests(out); err != nil {
		return err
	}
	for domain, p := range a.readBackupPolicies() {
		if p.Destination == id {
			_ = a.editPolicy(domain, (*BackupPolicy).forgetStorage)
		}
	}
	return a.dropRemote(remote.Name(id))
}

func (a *App) recordDestTest(id string, ok bool, msg string) {
	offsiteMu.Lock()
	defer offsiteMu.Unlock()
	ds := a.loadDests()
	for i := range ds {
		if ds[i].ID == id {
			ds[i].LastTest = time.Now().Format("2006-01-02 15:04")
			ds[i].LastTestOK = ok
			ds[i].LastTestMsg = msg
		}
	}
	_ = a.saveDests(ds)
}

// ---- rclone execution -------------------------------------------------------

var errRcloneTime = errors.New("the storage did not answer")

func (a *App) rclone(timeout time.Duration, args ...string) (string, error) {
	if !remote.RcloneInstalled() {
		return "", errors.New("rclone is not installed. Install it on the Services page")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	full := append([]string{"--config", a.rcloneConf(), "--retries", "3", "--low-level-retries", "10", "--contimeout", "20s"}, args...)
	cmd := exec.CommandContext(ctx, "rclone", full...)
	var notes bytes.Buffer // rclone's notices, which are not part of its answer
	cmd.Stderr = &notes
	out, err := cmd.Output()
	if ctx.Err() == context.DeadlineExceeded {
		return string(out), fmt.Errorf("%w for %s", errRcloneTime, timeout)
	}
	if err != nil {
		return string(out), fmt.Errorf("%s", lastLine(notes.String(), err.Error()))
	}
	return string(out), nil
}

// lastLine returns the last non-empty line of rclone's output (its error).
func lastLine(s, fallback string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			if len(l) > 300 {
				l = l[:300]
			}
			return l
		}
	}
	return fallback
}

// testDest proves we can write and delete under the destination root.
func (a *App) testDest(d remote.Dest) error {
	probe := d.BasePath()
	if !strings.HasSuffix(probe, ":") {
		probe += "/"
	}
	probe += ".hostq-write-test"
	if d.Type == "gdrive" || d.Type == "onedrive" {
		if _, err := a.rclone(60*time.Second, "mkdir", d.BasePath()); err != nil {
			return err
		}
	}
	if _, err := a.rclone(60*time.Second, "touch", probe); err != nil {
		return err
	}
	if _, err := a.rclone(60*time.Second, "deletefile", probe); err != nil {
		return err
	}
	return nil
}

func (a *App) uploadBackup(d remote.Dest, domain, localPath string) error {
	info, err := os.Stat(localPath)
	if err != nil {
		return err
	}
	_, err = a.rclone(copyTime(info.Size()), "copyto", localPath, d.SitePath(domain)+"/"+filepath.Base(localPath))
	return err
}

func (a *App) listRemoteBackups(d remote.Dest, domain string) ([]remote.Backup, error) {
	out, err := a.rclone(45*time.Second, "lsjson", "--files-only", d.SitePath(domain))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "not found") {
			return nil, nil // nothing uploaded yet
		}
		return nil, err
	}
	var items []struct {
		Name    string
		Size    int64
		ModTime string
	}
	if json.Unmarshal([]byte(out), &items) != nil {
		return nil, errors.New("could not read the remote listing")
	}
	list := []remote.Backup{}
	for _, it := range items {
		if !remote.BackupNameRe.MatchString(it.Name) || !strings.HasPrefix(it.Name, domain+"-") {
			continue
		}
		mt := it.ModTime
		if t, err := time.Parse(time.RFC3339Nano, it.ModTime); err == nil {
			mt = t.Local().Format("2006-01-02 15:04")
		}
		list = append(list, remote.Backup{Name: it.Name, Size: humanSize(it.Size), ModTime: mt})
	}
	// Names embed a sortable timestamp: newest first.
	sort.Slice(list, func(i, j int) bool { return list[i].Name > list[j].Name })
	return list, nil
}

func (a *App) pruneRemote(d remote.Dest, domain string, keep int) {
	if keep < 1 {
		return
	}
	list, err := a.listRemoteBackups(d, domain)
	if err != nil {
		return
	}
	for i := keep; i < len(list); i++ {
		_, _ = a.rclone(2*time.Minute, "deletefile", d.SitePath(domain)+"/"+list[i].Name)
	}
}

func (a *App) fetchRemoteBackup(d remote.Dest, domain, name string) error {
	if !remote.BackupNameRe.MatchString(name) || !strings.HasPrefix(name, domain+"-") {
		return errors.New("invalid backup name")
	}
	if err := os.MkdirAll(a.backupRoot(domain), 0750); err != nil {
		return err
	}
	from, target := d.SitePath(domain)+"/"+name, a.backupPath(domain, name)
	size := a.remoteSize(from)
	if err := roomFor(a.backupRoot(domain), size); err != nil {
		return err
	}
	// An unfinished download must never look like a backup.
	partial := target + ".partial"
	defer os.Remove(partial)
	if _, err := a.rclone(copyTime(size), "copyto", from, partial); err != nil {
		return err
	}
	info, err := os.Stat(partial)
	if os.IsNotExist(err) {
		return errors.New("it is no longer in the off-site storage")
	}
	if err != nil {
		return err
	}
	if size > 0 && info.Size() != size {
		return fmt.Errorf("only %s of %s arrived", humanSize(info.Size()), humanSize(size))
	}
	// New here, or the next backup would remove it as the oldest.
	now := time.Now()
	if err := os.Chtimes(partial, now, now); err != nil {
		return err
	}
	if err := os.Chmod(partial, 0600); err != nil {
		return err
	}
	return os.Rename(partial, target)
}

// remoteSize is 0 when the storage does not say.
func (a *App) remoteSize(path string) int64 {
	out, err := a.rclone(45*time.Second, "lsjson", "--files-only", path)
	var items []struct{ Size int64 }
	if err != nil || json.Unmarshal([]byte(out), &items) != nil || len(items) != 1 || items[0].Size < 0 {
		return 0
	}
	return items[0].Size
}

// offsiteCopy uploads a fresh local backup per the site's policy and records
// the result on the policy. Returns "" when no destination is configured.
func (a *App) offsiteCopy(domain, localPath string) (string, error) {
	pol := a.backupPolicy(domain)
	if pol.Destination == "" {
		return "", nil
	}
	d, ok := a.findDest(pol.Destination)
	if !ok && a.destGone(pol.Destination) { // removed by an older hostQ, which kept this
		return "", a.editPolicy(domain, (*BackupPolicy).forgetStorage)
	}
	if !ok {
		err := errors.New("the list of off-site storages cannot be read")
		a.setUploadStatus(domain, filepath.Base(localPath), err)
		return "", err
	}
	err := a.uploadBackup(d, domain, localPath)
	if err == nil {
		a.pruneRemote(d, domain, pol.RemoteKeep)
		a.audit("backup.offsite", "success", domain+" → "+d.Name)
	} else {
		a.audit("backup.offsite", "failure", domain+" → "+d.Name+": "+err.Error())
	}
	a.setUploadStatus(domain, filepath.Base(localPath), err)
	a.cache.invalidate("offsite:" + domain)
	return d.Name, err
}

var backupPolicyMu sync.Mutex

// setUploadStatus also remembers what has to be tried again, see copyWaiting.
func (a *App) setUploadStatus(domain, name string, err error) {
	_ = a.editPolicy(domain, func(p *BackupPolicy) {
		p.LastUpload = time.Now().Format("2006-01-02 15:04")
		if err != nil {
			p.LastUploadErr, p.Upload = err.Error(), name
			p.UploadTries++
			return
		}
		p.LastUploadErr, p.UploadTries = "", 0
		if p.Upload == name {
			p.Upload = ""
		}
	})
}
