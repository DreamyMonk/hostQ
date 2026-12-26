package panel

// Off-site backup storage: Amazon S3 (and S3-compatible), Cloudflare R2,
// Google Drive and Microsoft OneDrive.
//
// Transport is rclone (https://rclone.org), the standard tool for all four,
// which also refreshes Google/Microsoft OAuth tokens for us — so hostQ needs
// no OAuth app of its own. Credentials live only in <DataDir>/rclone.conf
// (0600, root): the destination list in backup-destinations.json holds names
// and paths, never secrets, and the UI never echoes a secret back.
//
// Flow: createSiteBackup writes the local zip as before; if the site's backup
// policy names a destination, the zip is copied to
//   <remote>:<bucket?>/<folder>/<domain>/<domain>-<timestamp>.zip
// and remote copies beyond the policy's RemoteKeep are pruned. Any remote copy
// can be fetched back to the server and restored like a local one.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type BackupDest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"` // s3 | r2 | gdrive | onedrive
	Bucket      string `json:"bucket,omitempty"`
	Folder      string `json:"folder,omitempty"`
	Endpoint    string `json:"endpoint,omitempty"` // shown in the UI; not secret
	Created     string `json:"created"`
	LastTest    string `json:"lastTest,omitempty"`
	LastTestOK  bool   `json:"lastTestOk,omitempty"`
	LastTestMsg string `json:"lastTestMsg,omitempty"`
}

// RemoteBackup is one off-site copy.
type RemoteBackup struct {
	Name    string
	Size    string
	ModTime string
}

var destTypeLabels = map[string]string{
	"s3":       "Amazon S3 / S3-compatible",
	"r2":       "Cloudflare R2",
	"gdrive":   "Google Drive",
	"onedrive": "Microsoft OneDrive",
}

func (d BackupDest) TypeLabel() string { return destTypeLabels[d.Type] }

// Where shows the destination's base location (no secrets).
func (d BackupDest) Where() string {
	switch d.Type {
	case "s3", "r2":
		return strings.Trim(d.Bucket+"/"+strings.Trim(d.Folder, "/"), "/")
	}
	if f := strings.Trim(d.Folder, "/"); f != "" {
		return f
	}
	return "/"
}

func remoteName(id string) string { return "hq_" + id }

// basePath is the rclone path of the destination root, e.g. "hq_ab12:bucket/folder".
func (d BackupDest) basePath() string {
	p := strings.Trim(d.Folder, "/")
	if d.Type == "s3" || d.Type == "r2" {
		p = strings.Trim(d.Bucket+"/"+p, "/")
	}
	return remoteName(d.ID) + ":" + p
}

func (d BackupDest) sitePath(domain string) string {
	b := d.basePath()
	if strings.HasSuffix(b, ":") {
		return b + domain
	}
	return b + "/" + domain
}

// ---- persistence ------------------------------------------------------------

var offsiteMu sync.Mutex

func (a *App) destsPath() string  { return filepath.Join(a.cfg.DataDir, "backup-destinations.json") }
func (a *App) rcloneConf() string { return filepath.Join(a.cfg.DataDir, "rclone.conf") }

func (a *App) loadDests() []BackupDest {
	data, err := os.ReadFile(a.destsPath())
	if err != nil {
		return nil
	}
	var out []BackupDest
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}

func (a *App) saveDests(ds []BackupDest) error {
	if err := os.MkdirAll(a.cfg.DataDir, 0700); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(ds, "", "  ")
	return writeFileAtomic(a.destsPath(), data, 0600)
}

func (a *App) findDest(id string) (BackupDest, bool) {
	for _, d := range a.loadDests() {
		if d.ID == id {
			return d, true
		}
	}
	return BackupDest{}, false
}

// ---- rclone.conf (INI) ------------------------------------------------------
// rclone rewrites a remote's token in place when it refreshes it, so the conf
// file is the source of truth for credentials: we only ever add or remove
// whole sections, never regenerate the file.

type iniSection struct {
	name  string
	lines []string
}

func parseINI(text string) []iniSection {
	var out []iniSection
	cur := iniSection{} // preamble (comments) before the first section
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			out = append(out, cur)
			cur = iniSection{name: strings.TrimSpace(t[1 : len(t)-1])}
			continue
		}
		if t != "" {
			cur.lines = append(cur.lines, line)
		}
	}
	return append(out, cur)
}

func renderINI(secs []iniSection) string {
	var b strings.Builder
	for _, s := range secs {
		if s.name == "" {
			for _, l := range s.lines {
				b.WriteString(l + "\n")
			}
			continue
		}
		b.WriteString("[" + s.name + "]\n")
		for _, l := range s.lines {
			b.WriteString(l + "\n")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// setINISection replaces (or appends) one section. kv is written in key order.
func setINISection(text, name string, kv map[string]string) string {
	secs := parseINI(text)
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, k+" = "+kv[k])
	}
	out := []iniSection{}
	done := false
	for _, s := range secs {
		if s.name == name {
			if !done {
				out = append(out, iniSection{name: name, lines: lines})
				done = true
			}
			continue
		}
		out = append(out, s)
	}
	if !done {
		out = append(out, iniSection{name: name, lines: lines})
	}
	return renderINI(out)
}

func removeINISection(text, name string) string {
	out := []iniSection{}
	for _, s := range parseINI(text) {
		if s.name != name {
			out = append(out, s)
		}
	}
	return renderINI(out)
}

func (a *App) writeRemote(name string, kv map[string]string) error {
	cur, _ := os.ReadFile(a.rcloneConf())
	return writeFileAtomic(a.rcloneConf(), []byte(setINISection(string(cur), name, kv)), 0600)
}

func (a *App) dropRemote(name string) error {
	cur, err := os.ReadFile(a.rcloneConf())
	if err != nil {
		return nil
	}
	return writeFileAtomic(a.rcloneConf(), []byte(removeINISection(string(cur), name)), 0600)
}

// ---- input validation -------------------------------------------------------

var (
	reKeyID     = regexp.MustCompile(`^[A-Za-z0-9_+/=-]{8,128}$`)
	reBucket    = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$`)
	reRegion    = regexp.MustCompile(`^[a-z0-9-]{0,32}$`)
	reAccountID = regexp.MustCompile(`^[a-f0-9]{32}$`)
	reFolder    = regexp.MustCompile(`^[A-Za-z0-9._ /-]{0,200}$`)
	reEndpoint  = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]{1,5})?/?$`)
	reDestName  = regexp.MustCompile(`^[\p{L}\p{N} ._()/-]{1,60}$`)
)

func cleanFolder(f string) (string, error) {
	f = strings.Trim(strings.TrimSpace(f), "/")
	if !reFolder.MatchString(f) {
		return "", errors.New("folder may only use letters, numbers, spaces, . _ - and /")
	}
	for _, part := range strings.Split(f, "/") {
		if part == ".." || part == "." {
			return "", errors.New("folder may not contain . or .. segments")
		}
	}
	return f, nil
}

// noNewline guards every value we write into rclone.conf.
func noNewline(vals ...string) error {
	for _, v := range vals {
		if strings.ContainsAny(v, "\r\n") {
			return errors.New("values must be on one line")
		}
	}
	return nil
}

// cleanOAuthToken accepts the JSON printed by `rclone authorize` (possibly
// wrapped in the "Paste the following into your remote machine --->" banner)
// and returns it compacted onto one line, plus the access token.
func cleanOAuthToken(raw string) (string, string, error) {
	raw = strings.TrimSpace(raw)
	if i := strings.Index(raw, "{"); i >= 0 {
		if j := strings.LastIndex(raw, "}"); j > i {
			raw = raw[i : j+1]
		}
	}
	var tok map[string]any
	if err := json.Unmarshal([]byte(raw), &tok); err != nil {
		return "", "", errors.New("the token is not valid JSON — paste the full {…} block rclone authorize printed")
	}
	access, _ := tok["access_token"].(string)
	refresh, _ := tok["refresh_token"].(string)
	if access == "" || refresh == "" {
		return "", "", errors.New("the token must contain access_token and refresh_token")
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(raw)); err != nil {
		return "", "", err
	}
	return buf.String(), access, nil
}

// oneDriveLookup asks Microsoft Graph which drive the token belongs to; rclone
// needs drive_id and drive_type and would otherwise prompt for them.
var oneDriveLookup = func(accessToken string) (id, kind string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://graph.microsoft.com/v1.0/me/drive", nil)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("could not reach Microsoft Graph: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("Microsoft rejected the token (HTTP %d) — run rclone authorize \"onedrive\" again and paste the new token", resp.StatusCode)
	}
	var d struct {
		ID        string `json:"id"`
		DriveType string `json:"driveType"`
	}
	if json.Unmarshal(body, &d) != nil || d.ID == "" {
		return "", "", errors.New("unexpected response from Microsoft Graph")
	}
	return d.ID, d.DriveType, nil
}

// DestInput is the add-destination form.
type DestInput struct {
	Name, Type, Folder                 string
	AccessKey, SecretKey, Region       string
	Bucket, Endpoint, AccountID, Token string
}

// buildRemote validates input and returns the stored record plus the rclone
// section for it. Pure apart from the OneDrive drive lookup.
func buildRemote(in DestInput, id string) (BackupDest, map[string]string, error) {
	d := BackupDest{ID: id, Name: strings.TrimSpace(in.Name), Type: in.Type, Created: time.Now().Format(time.RFC3339)}
	if d.Name == "" {
		d.Name = destTypeLabels[in.Type]
	}
	if !reDestName.MatchString(d.Name) {
		return d, nil, errors.New("name may use letters, numbers, spaces and . _ ( ) / -")
	}
	folder, err := cleanFolder(in.Folder)
	if err != nil {
		return d, nil, err
	}
	d.Folder = folder
	kv := map[string]string{}
	trim := strings.TrimSpace
	switch in.Type {
	case "s3", "r2":
		ak, sk, bucket := trim(in.AccessKey), trim(in.SecretKey), trim(in.Bucket)
		if !reKeyID.MatchString(ak) || !reKeyID.MatchString(sk) {
			return d, nil, errors.New("enter a valid access key ID and secret access key")
		}
		if !reBucket.MatchString(bucket) {
			return d, nil, errors.New("enter a valid bucket name (lowercase letters, numbers, dots and dashes)")
		}
		d.Bucket = bucket
		kv["type"] = "s3"
		kv["access_key_id"] = ak
		kv["secret_access_key"] = sk
		if in.Type == "r2" {
			acct := strings.ToLower(trim(in.AccountID))
			if !reAccountID.MatchString(acct) {
				return d, nil, errors.New("enter your Cloudflare account ID (32 hex characters, shown in the R2 dashboard)")
			}
			kv["provider"] = "Cloudflare"
			kv["region"] = "auto"
			kv["endpoint"] = "https://" + acct + ".r2.cloudflarestorage.com"
			kv["no_check_bucket"] = "true" // object-scoped R2 tokens can't create buckets
			d.Endpoint = kv["endpoint"]
		} else {
			region := trim(in.Region)
			if region == "" {
				region = "us-east-1"
			}
			if !reRegion.MatchString(region) {
				return d, nil, errors.New("enter a valid region such as us-east-1")
			}
			kv["region"] = region
			kv["provider"] = "AWS"
			if ep := trim(in.Endpoint); ep != "" {
				if !reEndpoint.MatchString(ep) {
					return d, nil, errors.New("endpoint must look like https://s3.example.com")
				}
				kv["provider"] = "Other"
				kv["endpoint"] = ep
				d.Endpoint = ep
			}
			kv["no_check_bucket"] = "true"
		}
	case "gdrive", "onedrive":
		tok, access, err := cleanOAuthToken(in.Token)
		if err != nil {
			return d, nil, err
		}
		kv["token"] = tok
		if in.Type == "gdrive" {
			kv["type"] = "drive"
			kv["scope"] = "drive"
		} else {
			kv["type"] = "onedrive"
			id, kind, err := oneDriveLookup(access)
			if err != nil {
				return d, nil, err
			}
			kv["drive_id"] = id
			kv["drive_type"] = kind
		}
		if d.Folder == "" {
			d.Folder = "hostq-backups"
		}
	default:
		return d, nil, errors.New("choose a storage type")
	}
	if d.Folder == "" && (in.Type == "s3" || in.Type == "r2") {
		d.Folder = "hostq-backups"
	}
	vals := []string{}
	for _, v := range kv {
		vals = append(vals, v)
	}
	if err := noNewline(vals...); err != nil {
		return d, nil, err
	}
	return d, kv, nil
}

func (a *App) addDest(in DestInput) (BackupDest, error) {
	d, kv, err := buildRemote(in, randomToken()[:10])
	if err != nil {
		return d, err
	}
	offsiteMu.Lock()
	defer offsiteMu.Unlock()
	if err := a.writeRemote(remoteName(d.ID), kv); err != nil {
		return d, err
	}
	ds := append(a.loadDests(), d)
	if err := a.saveDests(ds); err != nil {
		_ = a.dropRemote(remoteName(d.ID))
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
	return a.dropRemote(remoteName(id))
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

func rcloneInstalled() bool {
	_, err := exec.LookPath("rclone")
	return err == nil
}

func (a *App) rclone(timeout time.Duration, args ...string) (string, error) {
	if !rcloneInstalled() {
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
		return string(out), fmt.Errorf("rclone timed out after %s", timeout)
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
func (a *App) testDest(d BackupDest) error {
	probe := d.basePath()
	if !strings.HasSuffix(probe, ":") {
		probe += "/"
	}
	probe += ".hostq-write-test"
	if d.Type == "gdrive" || d.Type == "onedrive" {
		if _, err := a.rclone(60*time.Second, "mkdir", d.basePath()); err != nil {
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

func (a *App) uploadBackup(d BackupDest, domain, localPath string) error {
	_, err := a.rclone(3*time.Hour, "copyto", localPath, d.sitePath(domain)+"/"+filepath.Base(localPath))
	return err
}

var reBackupName = regexp.MustCompile(`^[a-z0-9.-]+-\d{4}-\d{2}-\d{2}-\d{6}\.zip$`)

func (a *App) listRemoteBackups(d BackupDest, domain string) ([]RemoteBackup, error) {
	out, err := a.rclone(45*time.Second, "lsjson", "--files-only", d.sitePath(domain))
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
	list := []RemoteBackup{}
	for _, it := range items {
		if !reBackupName.MatchString(it.Name) || !strings.HasPrefix(it.Name, domain+"-") {
			continue
		}
		mt := it.ModTime
		if t, err := time.Parse(time.RFC3339Nano, it.ModTime); err == nil {
			mt = t.Local().Format("2006-01-02 15:04")
		}
		list = append(list, RemoteBackup{Name: it.Name, Size: humanSize(it.Size), ModTime: mt})
	}
	// Names embed a sortable timestamp: newest first.
	sort.Slice(list, func(i, j int) bool { return list[i].Name > list[j].Name })
	return list, nil
}

func (a *App) pruneRemote(d BackupDest, domain string, keep int) {
	if keep < 1 {
		return
	}
	list, err := a.listRemoteBackups(d, domain)
	if err != nil {
		return
	}
	for i := keep; i < len(list); i++ {
		_, _ = a.rclone(2*time.Minute, "deletefile", d.sitePath(domain)+"/"+list[i].Name)
	}
}

func (a *App) fetchRemoteBackup(d BackupDest, domain, name string) error {
	if !reBackupName.MatchString(name) || !strings.HasPrefix(name, domain+"-") {
		return errors.New("invalid backup name")
	}
	if err := os.MkdirAll(a.backupRoot(domain), 0750); err != nil {
		return err
	}
	_, err := a.rclone(3*time.Hour, "copyto", d.sitePath(domain)+"/"+name, a.backupPath(domain, name))
	return err
}

// offsiteCopy uploads a fresh local backup per the site's policy and records
// the result on the policy. Returns "" when no destination is configured.
func (a *App) offsiteCopy(domain, localPath string) (string, error) {
	pol := a.backupPolicy(domain)
	if pol.Destination == "" {
		return "", nil
	}
	d, ok := a.findDest(pol.Destination)
	if !ok {
		err := errors.New("off-site destination no longer exists")
		a.setUploadStatus(domain, err)
		return "", err
	}
	err := a.uploadBackup(d, domain, localPath)
	if err == nil {
		a.pruneRemote(d, domain, pol.RemoteKeep)
		a.audit("backup.offsite", "success", domain+" → "+d.Name)
	} else {
		a.audit("backup.offsite", "failure", domain+" → "+d.Name+": "+err.Error())
	}
	a.setUploadStatus(domain, err)
	return d.Name, err
}

var backupPolicyMu sync.Mutex

func (a *App) setUploadStatus(domain string, err error) {
	backupPolicyMu.Lock()
	defer backupPolicyMu.Unlock()
	pol := a.backupPolicy(domain)
	pol.LastUpload = time.Now().Format("2006-01-02 15:04")
	pol.LastUploadErr = ""
	if err != nil {
		pol.LastUploadErr = err.Error()
	}
	_ = a.saveBackupPolicy(pol)
}
