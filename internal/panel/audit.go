package panel

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

func (a *App) audit(action, status, target string) {
	siteuser.AsPanel(func() { a.writeAudit(action, status, target) })
}

func (a *App) writeAudit(action, status, target string) {
	_ = os.MkdirAll(a.cfg.DataDir, 0700)
	file := filepath.Join(a.cfg.DataDir, "audit.log")
	line, _ := json.Marshal(map[string]string{"ts": time.Now().Format(time.RFC3339), "action": action, "status": status, "target": target})
	if info, err := os.Stat(file); err == nil && info.Size() > 5<<20 {
		_ = os.Rename(file, file+".1")
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err == nil {
		defer f.Close()
		_, _ = f.Write(append(line, '\n'))
	}
}

func (a *App) render(w http.ResponseWriter, view string, data map[string]any) {
	data["View"] = view
	// Pages that live in the /admin scope. The sidebar template uses
	// IsAdmin to render a different nav group set so the user-side panel
	// stays focused on sites/files/databases and admin chores (services,
	// security, account, audit, server-wide PHP/Redis) get their own
	// scope without changing the overall sidebar look.
	switch view {
	case "services", "security", "malfix", "account", "audit", "php", "redis", "firewall", "cron", "secupdates", "secsetup", "backupstorage", "monitoring", "updates", "customers", "export", "support", "performance", "serverdoctor", "alerts", "attacks":
		data["IsAdmin"] = true
	default:
		data["IsAdmin"] = false
	}
	if view != "login" && view != "updating" {
		data["Version"] = panelVersion
		data["Updates"] = len(releases.newer(panelVersion))
		// Sidebar badge: count of critical web-stack issues, from the cache
		// only (never blocks the render).
		if rep, ok := a.peekStackReport(); ok && rep.Supported {
			data["SecBad"] = rep.Bad
		}
	}
	if view == "site" || view == "siteadd" || siteViews[view] {
		data["AppKinds"] = a.appKinds()
	}
	if view == "siteadd" {
		data["Types"] = typeChoices(a.appKinds(), false)
	}
	if site, ok := data["Site"].(Site); ok && siteViews[view] {
		data["Kept"] = a.keptPages(site, false)
	}
	if _, ok := data["PaletteSites"]; !ok && view != "login" && view != "updating" {
		data["PaletteSites"] = a.listSites()
	}
	if err := a.writePage(w, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
