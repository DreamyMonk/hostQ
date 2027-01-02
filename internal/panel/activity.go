package panel

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// The activity log in plain words: for the bell in the top bar and for the page
// Activity Log. What cannot be named exactly keeps the words of its code.

// Activity is one line of the log. Bad means that it did not work, and News that
// somebody should see it who did not just press the button.
type Activity struct {
	Time   int64  `json:"t"`
	Text   string `json:"text"`
	About  string `json:"about,omitempty"`
	Bad    bool   `json:"bad,omitempty"`
	News   bool   `json:"news,omitempty"`
	Code   string `json:"-"`
	When   string `json:"-"`
	Status string `json:"-"`
}

const (
	activityTail = 256 << 10 // the end of the log that is read
	bellLines    = 15
)

var activityWords = map[string]string{
	"account.2fa":             "Two-step login",
	"account.changepw":        "New admin password",
	"admin.allowlist-add":     "Address allowed for the panel",
	"admin.allowlist-disable": "Address list for the panel off",
	"admin.allowlist-enable":  "Address list for the panel on",
	"admin.allowlist-remove":  "Address removed from the panel's list",
	"admin.blocked":           "Visitor kept out of the panel",
	"auth.login":              "Sign-in",
	"backup.auto":             "Automatic backup",
	"backup.create":           "Backup",
	"backup.delete":           "Backup deleted",
	"backup.dest.add":         "Backup storage connected",
	"backup.dest.delete":      "Backup storage removed",
	"backup.fetch":            "Backup fetched from storage",
	"backup.offsite":          "Off-site copy of a backup",
	"backup.restore":          "Backup restored",
	"cloudflare.attack-end":   "Under Attack mode ended",
	"filter.all":              "Attack filter on for all websites",
	"filter.unblock":          "Address unblocked",
	"filter.block":            "The attack filter blocked a visitor",
	"filter.wave":             "Very many visitors: new ones are checked",
	"filter.wave-end":         "Visitors are no longer checked",
	"cron.create":             "New scheduled task",
	"cron.delete":             "Scheduled task deleted",
	"customer.2fa-off":        "Two-step login of a customer turned off",
	"customer.own-2fa":        "Two-step login of a customer",
	"customer.own-password":   "New customer password",
	"customer.site-create":    "New website by a customer",
	"customer.site-removed":   "Website taken from a customer",
	"customer.site.backup":    "Backup",
	"customer.site.purge":     "Cache cleared",
	"customer.site.ssl":       "HTTPS certificate",
	"database.attach":         "Database linked",
	"database.create":         "New database",
	"database.delete":         "Database deleted",
	"database.detach":         "Database unlinked",
	"database.user-create":    "New database user",
	"database.user-delete":    "Database user deleted",
	"database.user-grant":     "Database access",
	"database.user-password":  "New database password",
	"laravel.install":         "Laravel installed",
	"malfix.scan":             "Malware scan",
	"nginx.flush":             "Cache cleared",
	"nginx.save":              "Nginx rules",
	"packages.install":        "Software installed",
	"packages.uninstall":      "Software removed",
	"panel.host-remove":       "Panel address removed",
	"panel.host-set":          "Panel address",
	"panel.host-ssl":          "Certificate of the panel",
	"panel.update":            "hostQ update",
	"panel.update-check":      "Looking for hostQ updates",
	"php.switch":              "PHP version",
	"pma.signon":              "phpMyAdmin opened",
	"security.harden":         "Server hardening",
	"security.scan":           "Malware scan",
	"security.update":         "Security updates",
	"server.repair":           "Repaired by Server Doctor",
	"server.swap":             "Swap added",
	"site.alias-add":          "Domain name added",
	"site.alias-remove":       "Domain name removed",
	"site.backend-apache":     "Switched to Apache",
	"site.backend-nginx":      "Switched to Nginx",
	"site.cache-off":          "Page cache off",
	"site.cache-on":           "Page cache on",
	"site.create":             "New website",
	"site.delete":             "Website deleted",
	"site.disable":            "Website suspended",
	"site.enable":             "Website activated",
	"site.pic-off":            "Smaller pictures off",
	"site.pic-on":             "Smaller pictures on",
	"site.purge-cache":        "Cache cleared",
	"site.redis-off":          "Redis off",
	"site.redis-on":           "Redis on",
	"settings.export":         "Settings exported",
	"settings.import":         "Website made from a settings file",
	"tunnel.on":               "Cloudflare Tunnel turned on",
	"tunnel.off":              "Cloudflare Tunnel turned off",
	"site.git-connect":        "Git repository connected",
	"site.git-save":           "Git settings changed",
	"site.git-deploy":         "New version deployed",
	"site.git-auto":           "New version deployed by itself",
	"site.git-back":           "Back to the version before",
	"site.git-off":            "Git repository disconnected",
	"site.refresh-all":        "All websites refreshed",
	"site.rules":              "Nginx rules",
	"site.separate":           "Website separated",
	"site.separate-all":       "Websites separated",
	"site.smart-off":          "Smart clearing off",
	"site.smart-on":           "Smart clearing on",
	"ssl.delete":              "Certificate deleted",
	"ssl.issue":               "HTTPS certificate",
	"ssl.renew":               "Certificate renewed",
	"wordpress.install":       "WordPress installed",
	"wordpress.login":         "Signed in to WordPress",
}

// customerActivity are the kinds that a customer sees, for their own websites.
var customerActivity = regexp.MustCompile(`^(backup\.(auto|create|restore|delete)|customer\.site[.-].+|site\.(alias|backend|cache|pic|smart|redis|create|disable|enable|purge|php|cron|db|sftp|wp|separate$).*|ssl\..+|security\.scan|malfix\..+|doctor\..+|wordpress\.install|laravel\.install)$`)

func activityText(code string) string {
	if t := activityWords[code]; t != "" {
		return t
	}
	parts := strings.SplitN(code, ".", 2)
	rest := parts[len(parts)-1]
	switch parts[0] {
	case "file":
		rest = "file " + rest
	case "firewall":
		rest = "firewall: " + rest
	case "service":
		rest = "service " + rest
	case "redis":
		rest = "Redis " + rest
	case "customer":
		rest = "customer: " + strings.TrimPrefix(rest, "site.")
	}
	rest = strings.TrimSpace(strings.NewReplacer("-", " ", ".", " ", "_", " ").Replace(rest))
	if rest == "" {
		return "Something else"
	}
	return strings.ToUpper(rest[:1]) + rest[1:]
}

// newsworthy: things that happen by themselves, or that somebody else does.
func newsworthy(code string, bad bool) bool {
	if bad {
		return true
	}
	for _, p := range []string{"server.repair", "customer.site-create", "backup.offsite", "cloudflare.attack-end", "filter.block", "filter.wave", "site.rules"} {
		if code == p {
			return true
		}
	}
	return false
}

func parseActivity(line string) (e Activity, ok bool) {
	var row map[string]string
	if json.Unmarshal([]byte(line), &row) != nil || row["action"] == "" {
		return e, false
	}
	t, err := time.Parse(time.RFC3339, row["ts"])
	if err != nil {
		return e, false
	}
	e = Activity{Time: t.Unix(), When: t.Local().Format("Jan 2, 15:04"), Code: row["action"], Status: row["status"], About: row["target"]}
	e.Text = activityText(e.Code)
	switch e.Status {
	case "failure":
		e.Bad = true
		e.Text += " failed"
	case "started":
		e.Text += " started"
	case "partial":
		e.Text += " done in part"
	}
	e.News = newsworthy(e.Code, e.Bad)
	return e, true
}

// readActivity returns up to max lines that keep wants, the newest first.
func (a *App) readActivity(max int, keep func(*Activity) bool) []Activity {
	list := []Activity{}
	f, err := os.Open(filepath.Join(a.cfg.DataDir, "audit.log"))
	if err != nil {
		return list
	}
	defer f.Close()
	cut := false
	if info, err := f.Stat(); err == nil && info.Size() > activityTail {
		_, err = f.Seek(-activityTail, io.SeekEnd)
		cut = err == nil
	}
	data, _ := io.ReadAll(io.LimitReader(f, activityTail+(64<<10)))
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if cut {
		lines = lines[1:] // it may start in the middle
	}
	for i := len(lines) - 1; i >= 0 && len(list) < max; i-- {
		if e, ok := parseActivity(lines[i]); ok && (keep == nil || keep(&e)) {
			list = append(list, e)
		}
	}
	return list
}

var activityBreaks = regexp.MustCompile(`[\s/:,=]+`)

// forCustomer keeps what happened to the customer's own websites. Only the name
// of the website is shown: the log also holds paths and messages of the server.
func forCustomer(c Customer) func(*Activity) bool {
	return func(e *Activity) bool {
		if !customerActivity.MatchString(e.Code) {
			return false
		}
		// What follows ": " is a message, which may name other websites.
		for _, word := range activityBreaks.Split(strings.SplitN(e.About, ": ", 2)[0], -1) {
			if word != "" && c.owns(word) {
				e.About = word
				return true
			}
		}
		return false
	}
}

func (a *App) recentActivity(r *http.Request) []Activity {
	if c, ok := customerOf(r); ok {
		return a.readActivity(bellLines, forCustomer(c))
	}
	list := a.readActivity(bellLines, nil)
	for i := range list {
		if len(list[i].About) > 120 {
			list[i].About = list[i].About[:117] + "…"
		}
	}
	return list
}

// apiActivity serves GET /api/activity for the bell.
func (a *App) apiActivity(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, map[string]interface{}{"now": time.Now().Unix(), "list": a.recentActivity(r)})
}

func (a *App) auditLog(w http.ResponseWriter, r *http.Request) {
	a.render(w, "audit", map[string]any{"Title": "Activity Log", "Entries": a.readActivity(200, nil)})
}
