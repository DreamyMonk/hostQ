package panel

import (
	"bytes"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// securityUpdates serves /security-updates: the web-stack CVE report and the
// explicit "apply security updates" action (see stackcheck.go and internal/stack).
func (a *App) securityUpdates(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		msg := ""
		switch r.FormValue("action") {
		case "apply":
			if a.startSecurityUpdate() {
				msg = "Security update started — this page refreshes until it finishes."
				a.audit("security.update", "started", "panel")
			} else {
				msg = "An update is already running."
			}
		case "harden":
			var buf bytes.Buffer
			a.withConfigLock(func() { a.runHarden(&buf) })
			a.audit("security.harden", "success", "panel")
			msg = strings.TrimSpace(system.Tail(buf.String(), 400))
			if msg == "" {
				msg = "Hardening already in place."
			}
		case "recheck":
			invalidateStackReport()
			msg = "Re-checked installed versions."
		}
		http.Redirect(w, r, "/security-updates?output="+queryEscape(msg), http.StatusSeeOther)
		return
	}

	rep := a.cachedStackReport(10 * time.Minute)
	stackJob.mu.Lock()
	running, started, finished, jobErr := stackJob.running, stackJob.started, stackJob.finished, stackJob.err
	stackJob.mu.Unlock()

	logText := ""
	if data, err := os.ReadFile(a.secJobLog()); err == nil {
		logText = system.Tail(string(data), 12000)
	}
	a.render(w, "secupdates", map[string]any{
		"Title":    "Security Updates",
		"Report":   rep,
		"Running":  running,
		"Started":  started,
		"Finished": finished,
		"JobErr":   jobErr,
		"Log":      logText,
		"Output":   r.URL.Query().Get("output"),
	})
}
