package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/scripts"
)

// The panel's own updater. It never starts by itself: hostQ only looks up
// which releases exist, and an administrator presses the button. The work is
// done by scripts/hostq-update.sh in a systemd unit of its own, because a
// child of the panel would be killed when the panel restarts.

var updateScript = scripts.Update

var releasesURL = "https://api.github.com/repos/" + system.Env("HOSTQ_REPO", "DreamyMonk/hostQ") + "/releases?per_page=100"

const (
	releasesKeep = 6 * time.Hour
	releasesWait = 15 * time.Minute // after a failed lookup
	// The updater needs a moment to take its lock.
	updateGrace = 30 * time.Second
)

// Release is one published hostQ release.
type Release struct {
	Tag       string    `json:"tag_name"`
	Notes     string    `json:"body"`
	URL       string    `json:"html_url"`
	Published time.Time `json:"published_at"`
	Draft     bool      `json:"draft"`
	Pre       bool      `json:"prerelease"`
}

// Lines splits the release notes for the page.
func (r Release) Lines() []NoteLine { return noteLines(r.Notes) }

type releaseCache struct {
	mu       sync.Mutex
	list     []Release // newest version first
	err      string
	checked  time.Time
	checking bool
}

var releases releaseCache

// newer returns the releases above version, newest first. Every one of them
// counts as an update.
func (c *releaseCache) newer(version string) []Release {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Release
	for _, r := range c.list {
		if newerVersion(r.Tag, version) {
			out = append(out, r)
		}
	}
	return out
}

// refresh asks GitHub again if the last answer is older than maxAge.
func (c *releaseCache) refresh(maxAge time.Duration) {
	c.mu.Lock()
	if c.err != "" && maxAge > releasesWait {
		maxAge = releasesWait
	}
	if c.checking || time.Since(c.checked) < maxAge {
		c.mu.Unlock()
		return
	}
	c.checking = true
	c.mu.Unlock()
	list, err := fetchReleases(releasesURL)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.checking, c.checked, c.err = false, time.Now(), ""
	if err != nil {
		c.err = err.Error()
		return
	}
	c.list = list
}

func fetchReleases(url string) ([]Release, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "hostq-panel")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, errors.New("GitHub could not be reached. Check the server's internet connection.")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("GitHub is limiting requests from this server. Try again in an hour.")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered with an error (%d).", resp.StatusCode)
	}
	var all, list []Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&all); err != nil {
		return nil, errors.New("GitHub's answer could not be read.")
	}
	for _, r := range all {
		if !r.Draft && !r.Pre && releaseTagRe.MatchString(r.Tag) {
			list = append(list, r)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return newerVersion(list[i].Tag, list[j].Tag) })
	return list, nil
}

// NoteLine is one line of release notes: "h" heading, "li" item, "code" or "p".
type NoteLine struct{ Kind, Text string }

// noteLines reads the little Markdown that release notes use. The template
// escapes the text, so nothing in the notes can become HTML.
func noteLines(md string) []NoteLine {
	var out []NoteLine
	code := false
	plain := strings.NewReplacer("**", "", "`", "")
	for _, line := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		text := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(text, "```"):
			code = !code
		case text == "":
		case code:
			out = append(out, NoteLine{"code", strings.TrimRight(line, " ")})
		case strings.HasPrefix(text, "#"):
			out = append(out, NoteLine{"h", plain.Replace(strings.TrimSpace(strings.TrimLeft(text, "#")))})
		case strings.HasPrefix(text, "- "), strings.HasPrefix(text, "* "):
			out = append(out, NoteLine{"li", plain.Replace(text[2:])})
		default:
			out = append(out, NoteLine{"p", plain.Replace(text)})
		}
	}
	return out
}

// updateSteps are the numbered steps of scripts/hostq-update.sh.
var updateSteps = []string{"Save a backup", "Download", "Build", "Restart the panel", "Finish"}

// UpdateState is update/state.json, written by the panel when it starts an
// update and by the script from then on.
type UpdateState struct {
	State    string `json:"state"` // running, done or failed
	Step     int    `json:"step"`
	From     string `json:"from"`
	Target   string `json:"target"`
	Started  int64  `json:"started"`
	Finished int64  `json:"finished"`
	Message  string `json:"message"`
	Backup   string `json:"backup"`
}

func (s UpdateState) Running() bool         { return s.State == "running" }
func (s UpdateState) FinishedAt() time.Time { return time.Unix(s.Finished, 0) }

// checksForUpdates reports whether an administrator asked hostQ to look for
// releases by itself. Without that, it asks GitHub only when the button is pressed.
func (a *App) checksForUpdates() bool { return system.FileExists(a.checkUpdatesPath()) }

func (a *App) checkUpdatesPath() string { return filepath.Join(a.cfg.DataDir, "check-updates") }

func (a *App) setChecksForUpdates(on bool) error {
	if !on {
		if err := os.Remove(a.checkUpdatesPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return system.WriteFileAtomic(a.checkUpdatesPath(), []byte("on\n"), 0600)
}

func (a *App) updateDir() string { return filepath.Join(a.cfg.DataDir, "update") }

func (a *App) updateState() UpdateState {
	var s UpdateState
	data, err := os.ReadFile(filepath.Join(a.updateDir(), "state.json"))
	if err != nil || json.Unmarshal(data, &s) != nil {
		return UpdateState{}
	}
	// The script holds its lock for as long as it lives. Without that, a
	// killed update or a reboot halfway would keep the panel locked for good.
	if s.Running() && time.Since(time.Unix(s.Started, 0)) > updateGrace && !lockHeld(filepath.Join(a.updateDir(), "lock")) {
		s.State = "failed"
		s.Finished = s.Started
		s.Message = "The update stopped before it finished, for example because the server restarted. You can start it again."
	}
	return s
}

func (a *App) writeUpdateState(s UpdateState) error {
	if err := os.MkdirAll(a.updateDir(), 0700); err != nil {
		return err
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return system.WriteFileAtomic(filepath.Join(a.updateDir(), "state.json"), data, 0600)
}

func (a *App) updateLog() string {
	data, _ := os.ReadFile(filepath.Join(a.updateDir(), "update.log"))
	return system.Tail(string(data), 12000)
}

// activeWork counts the actions that are being carried out right now.
var activeWork int32

func counted(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&activeWork, 1)
		defer atomic.AddInt32(&activeWork, -1)
		next(w, r)
	}
}

// updateBlocked explains why the button cannot work here, or returns "".
func updateBlocked() string {
	if _, err := exec.LookPath("systemd-run"); err != nil {
		return "Updating from the panel needs systemd, which this machine does not have. In Docker, rebuild the image from the new release instead."
	}
	return ""
}

var updateMu sync.Mutex

// startPanelUpdate locks the panel and hands over to the update script. It is
// called from a POST, which itself counts as one piece of active work.
func (a *App) startPanelUpdate(tag string) error {
	updateMu.Lock()
	defer updateMu.Unlock()
	if why := updateBlocked(); why != "" {
		return errors.New(why)
	}
	if a.updateState().Running() {
		return errors.New("An update is already running.")
	}
	state := UpdateState{State: "running", From: panelVersion, Target: tag, Started: time.Now().Unix(), Message: "Starting"}
	// Lock first, then look: nothing new can start in between.
	if err := a.writeUpdateState(state); err != nil {
		return fmt.Errorf("The update could not be prepared: %v", err)
	}
	stackJob.mu.Lock()
	stackBusy := stackJob.running
	stackJob.mu.Unlock()
	if atomic.LoadInt32(&activeWork) > 1 || stackBusy {
		_ = os.Remove(filepath.Join(a.updateDir(), "state.json"))
		return errors.New("Something else is still running, such as a backup or an install. An update would interrupt it, so wait until it has finished.")
	}
	err := a.launchUpdate(tag)
	if err != nil {
		state.State, state.Finished, state.Message = "failed", time.Now().Unix(), "The update could not be started. Nothing was changed. "+err.Error()
		_ = a.writeUpdateState(state)
	}
	return err
}

func (a *App) launchUpdate(tag string) error {
	script := filepath.Join(a.updateDir(), "run.sh")
	if err := system.WriteFileAtomic(script, []byte(updateScript), 0700); err != nil {
		return err
	}
	logPath := filepath.Join(a.updateDir(), "update.log")
	if err := os.WriteFile(logPath, nil, 0600); err != nil {
		return err
	}
	args := []string{"--quiet", "--collect", "--unit=hostq-update-" + fmt.Sprint(time.Now().Unix()), "--description=hostQ update to " + tag,
		"--setenv=HOSTQ_DATA_DIR=" + a.cfg.DataDir, "--setenv=HOSTQ_ADDR=" + a.cfg.Addr, "--setenv=HOSTQ_UPDATE_LOG=" + logPath}
	for _, key := range []string{"HOSTQ_REPO", "PANEL_DIR", "GOPROXY", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY"} {
		if v := os.Getenv(key); v != "" {
			args = append(args, "--setenv="+key+"="+v)
		}
	}
	args = append(args, "/bin/bash", script, "--yes", tag)
	out, err := exec.Command("systemd-run", args...).CombinedOutput()
	if err != nil {
		return errors.New(strings.TrimSpace(system.Tail(string(out), 300) + " " + err.Error()))
	}
	return nil
}

// lockedForUpdate answers every request while an update is running. It returns
// false when there is none.
func (a *App) lockedForUpdate(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path == "/api/update" {
		return false
	}
	state := a.updateState()
	if !state.Running() {
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet || strings.HasPrefix(r.URL.Path, "/api/") {
		http.Error(w, "hostQ is being updated. Try again when it has finished.", http.StatusServiceUnavailable)
		return true
	}
	a.render(w, "updating", map[string]any{"Title": "Updating hostQ", "Update": state, "Steps": updateSteps})
	return true
}

// apiUpdate answers GET /api/update for the update screen.
func (a *App) apiUpdate(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(struct {
		UpdateState
		Log string `json:"log"`
	}{a.updateState(), a.updateLog()})
}

// panelUpdates serves /updates.
func (a *App) panelUpdates(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		msg := ""
		switch r.FormValue("action") {
		case "check":
			releases.refresh(30 * time.Second)
		case "auto-on", "auto-off":
			on := r.FormValue("action") == "auto-on"
			if err := a.setChecksForUpdates(on); err != nil {
				msg = "Failed: " + err.Error()
			} else if a.audit("panel.update-check", "success", r.FormValue("action")); on {
				releases.refresh(30 * time.Second)
			}
		case "update":
			tag := r.FormValue("target")
			known := false
			for _, rel := range releases.newer(panelVersion) {
				known = known || rel.Tag == tag
			}
			if !known {
				msg = "Failed: that release is not in the list of updates. Check for updates and try again."
			} else if err := a.startPanelUpdate(tag); err != nil {
				a.audit("panel.update", "failure", tag)
				msg = "Failed: " + err.Error()
			} else {
				a.audit("panel.update", "started", tag)
			}
		}
		if msg != "" {
			w.Header().Set(resultHeader, "failed")
			http.Redirect(w, r, "/updates?output="+queryEscape(msg), http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, "/updates", http.StatusSeeOther)
		return
	}
	if a.checksForUpdates() {
		releases.refresh(releasesKeep)
	}
	releases.mu.Lock()
	all, checkErr, checked := releases.list, releases.err, releases.checked
	releases.mu.Unlock()
	if len(all) > 10 {
		all = all[:10]
	}
	a.render(w, "updates", map[string]any{
		"Title":    "Updates",
		"Version":  panelVersion,
		"Newer":    releases.newer(panelVersion),
		"Releases": all,
		"CheckErr": checkErr,
		"Checked":  checked,
		"Auto":     a.checksForUpdates(),
		"OSAuto":   osUpdatesItself(),
		"Blocked":  updateBlocked(),
		"Last":     a.updateState(),
		"Log":      a.updateLog(),
		"Output":   r.URL.Query().Get("output"),
	})
}

// osUpdatesItself reports whether Ubuntu or Debian installs its own security
// patches. That is the system's setting. hostQ does not change it.
func osUpdatesItself() bool {
	out, err := exec.Command("apt-config", "dump", "APT::Periodic::Unattended-Upgrade").Output()
	return err == nil && strings.Contains(string(out), `"1"`) && system.FileExists("/usr/bin/unattended-upgrade")
}
