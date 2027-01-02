package panel

import (
	"net/http"

	"github.com/DreamyMonk/hostQ/internal/ui"
)

// routes connects every address of the panel to its page.
func (app *App) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", app.requireAuth(app.dashboard))
	mux.HandleFunc("/assets/", ui.ServeAsset)
	mux.HandleFunc("/login", app.login)
	mux.HandleFunc("/logout", app.logout)
	mux.HandleFunc("/sites", app.requireAuth(app.sites))
	mux.HandleFunc("/sites/add", app.requireAuth(app.siteAdd))
	mux.HandleFunc("/move", app.requireAuth(app.moving))
	mux.HandleFunc("/site", app.requireAuth(app.siteManager))
	mux.HandleFunc("/site-picture", app.requireAuth(app.sitePicture))
	mux.HandleFunc("/site-action", app.requireAuth(app.siteAction))
	mux.HandleFunc("/site-tool", app.requireAuth(app.siteTool))
	mux.HandleFunc("/site-doctor", app.requireAuth(app.siteDoctor))
	mux.HandleFunc("/site-nginx", app.requireAuth(app.siteNginx))
	mux.HandleFunc("/backups", app.requireAuth(app.backups))
	mux.HandleFunc("/files", app.requireAuth(app.files))
	mux.HandleFunc("/file-edit", app.requireAuth(app.fileEdit))
	mux.HandleFunc("/api/site-logs", app.requireAuth(app.apiSiteLogs))
	mux.HandleFunc("/api/job", app.requireAuth(app.apiJob))
	mux.HandleFunc("/api/activity", app.requireAuth(app.apiActivity))
	mux.HandleFunc("/api/metrics", app.requireAuth(app.apiMetrics))
	mux.HandleFunc("/api/dirs", app.requireAuth(app.apiDirs))
	mux.HandleFunc("/databases", app.requireAuth(app.databases))
	mux.HandleFunc("/wordpress", app.requireAuth(app.wordpress))
	mux.HandleFunc("/php", app.requireAuth(app.php))
	mux.HandleFunc("/ssl", app.requireAuth(app.ssl))
	mux.HandleFunc("/cron", app.requireAuth(app.cron))
	mux.HandleFunc("/services", app.requireAuth(app.services))
	mux.HandleFunc("/customers", app.requireAuth(app.customers))
	mux.HandleFunc("/account", app.requireAuth(app.account))
	mux.HandleFunc("/audit", app.requireAuth(app.auditLog))
	mux.HandleFunc("/attacks", app.requireAuth(app.attacks))
	mux.HandleFunc("/redis", app.requireAuth(app.redis))
	mux.HandleFunc("/security", app.requireAuth(app.security))
	mux.HandleFunc("/malfix", app.requireAuth(app.malfix))
	mux.HandleFunc("/monitoring", app.requireAuth(app.monitoring))
	mux.HandleFunc("/server-doctor", app.requireAuth(app.serverDoctor))
	mux.HandleFunc("/alerts", app.requireAuth(app.alerts))
	mux.HandleFunc("/performance", app.requireAuth(app.performance))
	mux.HandleFunc("/firewall", app.requireAuth(app.firewall))
	mux.HandleFunc("/backup-storage", app.requireAuth(app.backupStorage))
	mux.HandleFunc("/security-updates", app.requireAuth(app.securityUpdates))
	mux.HandleFunc("/security-setup", app.requireAuth(app.securitySetup))
	mux.HandleFunc("/news", app.requireAuth(app.news))
	mux.HandleFunc("/export", app.requireAuth(app.settingsPage))
	mux.HandleFunc("/support", app.requireAuth(app.support))
	mux.HandleFunc("/updates", app.requireAuth(app.panelUpdates))
	mux.HandleFunc("/api/update", app.requireAuth(app.apiUpdate))
	mux.HandleFunc("/pma-login", app.requireAuth(app.pmaLogin))
	// The panel serves phpMyAdmin itself, for people who are signed in only.
	app.pma = app.pmaProxy()
	mux.HandleFunc("/phpmyadmin", app.requireAuth(app.pma))
	mux.HandleFunc("/phpmyadmin/", app.requireAuth(app.pma))
	// /packages was merged into /services in v0.11. Keep a redirect for
	// bookmarks and old release notes.
	mux.HandleFunc("/packages", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/services", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	return mux
}
