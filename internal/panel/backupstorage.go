package panel

import (
	"net/http"

	"github.com/DreamyMonk/hostQ/internal/remote"
)

// backupStorage serves /backup-storage: add, test and remove off-site backup
// destinations (S3, Cloudflare R2, Google Drive, OneDrive). Secrets are
// written to rclone.conf only and never rendered back.
func (a *App) backupStorage(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		msg := ""
		switch r.FormValue("action") {
		case "add":
			d, err := a.addDest(remote.Input{
				Name: r.FormValue("name"), Type: r.FormValue("type"), Folder: r.FormValue("folder"),
				AccessKey: r.FormValue("access_key"), SecretKey: r.FormValue("secret_key"),
				Region: r.FormValue("region"), Bucket: r.FormValue("bucket"),
				Endpoint: r.FormValue("endpoint"), AccountID: r.FormValue("account_id"),
				Token: r.FormValue("token"),
			})
			if err != nil {
				msg = "Could not add destination: " + err.Error()
				a.audit("backup.dest.add", "failure", r.FormValue("type"))
				break
			}
			a.audit("backup.dest.add", "success", d.Name+" ("+d.Type+")")
			// Prove it works straight away so a typo shows up now, not at 3am.
			if err := a.testDest(d); err != nil {
				a.recordDestTest(d.ID, false, err.Error())
				msg = "Added " + d.Name + ", but the connection test failed: " + err.Error()
			} else {
				a.recordDestTest(d.ID, true, "")
				msg = "Added " + d.Name + " — connection test passed. Pick it in a site's Backups settings."
			}
		case "test":
			d, ok := a.findDest(r.FormValue("id"))
			if !ok {
				msg = "Destination not found."
				break
			}
			if err := a.testDest(d); err != nil {
				a.recordDestTest(d.ID, false, err.Error())
				msg = d.Name + ": test failed — " + err.Error()
			} else {
				a.recordDestTest(d.ID, true, "")
				msg = d.Name + ": connection OK (wrote and deleted a test file)."
			}
		case "rclone-update":
			done, err := a.updateRclone()
			if msg = done; err != nil {
				w.Header().Set(resultHeader, "failed")
				a.audit("rclone.update", "failure", err.Error())
				msg = "Failed: " + err.Error()
			}
		case "delete":
			id := r.FormValue("id")
			d, _ := a.findDest(id)
			if err := a.deleteDest(id); err != nil {
				msg = "Delete failed: " + err.Error()
			} else {
				msg = "Removed " + d.Name + ". Files already uploaded there were left untouched."
				a.audit("backup.dest.delete", "success", d.Name)
			}
		}
		http.Redirect(w, r, "/backup-storage?output="+queryEscape(msg), http.StatusSeeOther)
		return
	}

	version := remote.RcloneVersion()
	// Which sites use each destination.
	usage := map[string][]string{}
	for _, s := range a.listSites() {
		if p := a.backupPolicy(s.Domain); p.Destination != "" {
			usage[p.Destination] = append(usage[p.Destination], s.Domain)
		}
	}
	a.render(w, "backupstorage", map[string]any{
		"Title":         "Backup Storage",
		"Dests":         a.loadDests(),
		"Usage":         usage,
		"Rclone":        remote.RcloneInstalled(),
		"RcloneVersion": version,
		"TooOld":        remote.RcloneTooOld(version),
		"Output":        r.URL.Query().Get("output"),
	})
}
