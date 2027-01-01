package panel

import (
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// services renders the unified Services page. Every entry in
// managedPackages() shows up here with the right action set based on its
// current state (not installed → Install; installed + has service → start/
// stop/restart + Uninstall; installed + no service → Uninstall only).
func (a *App) services(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.servicesAction(w, r)
		return
	}
	a.render(w, "services", map[string]any{
		"Title":    "Services",
		"Services": a.listManagedUnits(),
	})
}

// listManagedUnits is the new single source of truth. It's also what the
// dashboard preview pulls — both go through the same cache key.
func (a *App) listManagedUnits() []PackageInfo {
	if v, ok := a.cache.get("services"); ok {
		return v.([]PackageInfo)
	}
	out := a.listPackagesInfo()
	a.markOff(out)
	a.cache.set("services", out, 20*time.Second)
	return out
}

// markOff tells a service that is switched off from one that should run and does not.
// hostQ itself switches off a PHP version that no website uses.
func (a *App) markOff(list []PackageInfo) {
	idle := []string{}
	for _, p := range list {
		if p.Installed && p.Service != "" && !p.Active {
			idle = append(idle, p.Service)
		}
	}
	if len(idle) == 0 {
		return
	}
	units := unitDetails(idle)
	for i, p := range list {
		u, ok := units[p.Service]
		if !ok || !p.Installed || p.Active || p.ID == "nginx" || u.Active != "inactive" {
			continue
		}
		off := u.File == "disabled"
		if u.File == "generated" { // an old start script, about which only is-enabled knows
			out, _ := tuneRun("systemctl", "is-enabled", p.Service)
			off = strings.HasSuffix(strings.TrimSpace(out), "disabled")
		}
		// Websites with their own Redis need its package, but not this one that all share.
		list[i].Off = off && (p.ID == "redis" || len(a.sitesOn(p.ID)) == 0)
	}
}

// listServices keeps the old name available so the dashboard handler and
// install.sh smoke tests don't need to change. It just delegates.
func (a *App) listServices() []PackageInfo { return a.listManagedUnits() }

// sitesOn lists the websites that would stop without a service.
func (a *App) sitesOn(id string) []string {
	sites := []string{}
	for _, m := range a.listSiteMeta() {
		if id == "redis" && hasSiteRedis(m.Domain) || id == wafID && a.wafOn(m.Domain) {
			sites = append(sites, m.Domain)
			continue
		}
		// What the website says itself, because the database can be off.
		if site, ok := a.findSite(m.Domain); id == "mariadb" && ok && len(a.detectSiteDBs(site))+len(a.siteAttachedDBs(m.Domain)) > 0 {
			sites = append(sites, m.Domain)
			continue
		}
		if id == "apache" && a.siteBackend(m.Domain) == "apache" || m.usesPHP() && id == "php"+strings.ReplaceAll(m.PHPVersion, ".", "") || m.App != nil && id == m.App.packageID() {
			sites = append(sites, m.Domain)
		}
	}
	return sites
}

// phpOfPackage gives the version of php84 and the like.
func phpOfPackage(id string) string {
	if n := strings.TrimPrefix(id, "php"); len(n) == 2 && n != id && phpVersionRe.MatchString(n[:1]+"."+n[1:]) {
		return n[:1] + "." + n[1:]
	}
	return ""
}

func (a *App) servicesAction(w http.ResponseWriter, r *http.Request) {
	id := r.FormValue("id")
	action := r.FormValue("action")
	defer a.cache.invalidate("services", "php")
	def, ok := a.findPackageDef(id)
	if !ok {
		http.Redirect(w, r, "/services?output="+queryEscape("Unknown unit "+id), http.StatusSeeOther)
		return
	}
	output := ""
	switch action {
	case "install":
		if def.Runtime != "" {
			output = a.runtimeAction(def, true)
			break
		}
		if def.Apt == "" {
			output = def.Name + " is not a package of the system."
			break
		}
		if def.ID == "phpmyadmin" {
			pmaPreseed()
		}
		out, err := aptInstall(def.Apt)
		if err != nil {
			output = "Install failed: " + system.Tail(string(out), 240)
			a.audit("packages.install", "failure", id)
			break
		}
		if def.ID == wafID {
			err := a.ensureWAF()
			if err == nil && wafInApache() { // it may have brought Apache along
				if err = a.ensureApacheHybrid(); err == nil {
					err = a.reloadWAFSites()
				}
			}
			if err != nil {
				output = "Install failed: " + def.Name + " is installed, but the web server does not accept its settings: " + err.Error()
				a.audit("packages.install", "failure", id)
				break
			}
			output = def.Name + " installed. It is off for every website until you turn it on, on the page Web server of the website."
			if wafInApache() {
				output = def.Name + " installed. You can turn it on for websites that run on Apache, on the page Web server of the website."
			}
			a.audit("packages.install", "success", id)
			break
		}
		if def.ID == "pureftpd" && !ftpOn() {
			// Its own settings accept passwords without encryption.
			_ = stopFTP()
			output = def.Name + " installed. It stays off until you turn on FTP on the page SFTP & FTP of a website."
			a.audit("packages.install", "success", id)
			a.cache.invalidate("services")
			break
		}
		if v := phpOfPackage(def.ID); v != "" {
			if err := readyRockyPHP(v); err != nil {
				output = def.Name + " installed, but its settings could not be written: " + err.Error()
				a.audit("packages.install", "failure", id)
				break
			}
		}
		if def.Service != "" && def.ID != "apache" {
			_ = exec.Command("systemctl", "enable", "--now", def.Service).Run()
		}
		// Apache is only ever a loopback backend behind Nginx. Reconfigure it
		// to 127.0.0.1:8080 and drop its default :80 sites *before* it competes
		// with Nginx for port 80.
		if def.ID == "apache" {
			if err := a.ensureApacheHybrid(); err != nil {
				output = def.Name + " installed, but hybrid setup failed: " + err.Error()
				a.audit("packages.install", "failure", id)
				a.cache.invalidate("services")
				break
			}
			output = def.Name + " installed and bound to " + apacheBackendAddr + " behind Nginx."
			a.audit("packages.install", "success", id)
			a.cache.invalidate("services")
			break
		}
		// phpMyAdmin needs the snippet + default vhost to be reachable on
		// any host. install.sh writes those on first boot; do the same now
		// when the operator installs phpMyAdmin from the panel later.
		if def.ID == "phpmyadmin" {
			if err := a.ensurePMADefaultVhost(); err != nil {
				output = def.Name + " installed, but nginx setup is incomplete: " + err.Error()
			} else {
				output = def.Name + " installed. Open it from the Databases page."
			}
		} else {
			output = def.Name + " installed."
		}
		if def.ID == "rclone" { // the one of Ubuntu 22.04 is too old
			if done, err := a.updateRclone(); err != nil {
				output += " It is too old for Cloudflare R2, and the update failed: " + err.Error()
			} else {
				output = done
			}
		}
		a.audit("packages.install", "success", id)
		a.cache.invalidate("services", "php")
	case "uninstall":
		if def.Apt == "" && def.Runtime == "" {
			output = def.Name + " is not a package of the system."
			break
		}
		if def.ID == "nginx" {
			output = "Nginx was not removed. Every website and this panel are reached through it."
			a.audit("packages.uninstall", "failure", id)
			break
		}
		if sites := a.sitesOn(def.ID); len(sites) > 0 {
			output = def.Name + " was not removed, because these websites use it: " + strings.Join(sites, ", ") + "."
			a.audit("packages.uninstall", "failure", id)
			break
		}
		if def.Runtime != "" {
			output = a.runtimeAction(def, false)
			break
		}
		if phpOfPackage(def.ID) != "" && len(installedPHP()) < 2 && pmaInstalled() {
			output = def.Name + " was not removed, because phpMyAdmin needs it. Uninstall phpMyAdmin first, or install another PHP version."
			a.audit("packages.uninstall", "failure", id)
			break
		}
		if def.ID == wafID {
			if err := dropWAF(); err != nil {
				output = "Uninstall failed: " + err.Error()
				a.audit("packages.uninstall", "failure", id)
				break
			}
		}
		out, err := aptRemove(def.Apt)
		if err != nil {
			output = "Uninstall failed: " + system.Tail(string(out), 240)
			if def.ID == wafID {
				_ = a.ensureWAF()
			}
			a.audit("packages.uninstall", "failure", id)
			break
		}
		output = def.Name + " uninstalled."
		if id == "phpmyadmin" {
			dropPMAPools("")
		}
		a.audit("packages.uninstall", "success", id)
		a.cache.invalidate("services", "php")
	case "start", "restart":
		if def.Service == "" {
			output = def.Name + " has no systemd service."
			break
		}
		// Auto-install when the unit isn't on disk yet (matches the v0.10.0
		// Redis convenience and generalises it to every unit).
		if def.Apt != "" && !isAptInstalled(def.Apt) {
			if def.ID == "phpmyadmin" {
				pmaPreseed()
			}
			out, err := aptInstall(def.Apt)
			if err != nil {
				output = "auto-install failed: " + system.Tail(string(out), 200)
				a.audit("packages.install", "failure", id)
				break
			}
			a.audit("packages.install", "success", id)
		}
		// A bad configuration would keep the service down after a restart.
		err := testServiceConfig(def.Service)
		for _, args := range [][]string{{"enable", "--now", def.Service}, {"restart", def.Service}} {
			if err != nil || args[0] == "restart" && action != "restart" {
				break
			}
			if out, e := exec.Command("systemctl", args...).CombinedOutput(); e != nil {
				err = system.CommandError(out, e)
			}
		}
		if err != nil {
			output = "Failed: " + def.Name + " did not " + action + ". " + err.Error()
			a.audit("service."+action, "failure", id)
			break
		}
		output = def.Name + ": " + action + " ok"
		a.audit("service."+action, "success", id)
		a.cache.invalidate("services", "php")
	case "stop":
		if def.Service == "" {
			output = def.Name + " has no systemd service."
			break
		}
		if err := exec.Command("systemctl", "stop", def.Service).Run(); err != nil {
			output = "systemctl stop failed: " + err.Error()
			a.audit("service.stop", "failure", id)
			break
		}
		output = def.Name + " stopped."
		a.audit("service.stop", "success", id)
		a.cache.invalidate("services", "php")
	default:
		output = "Unknown action " + action
	}
	if action == "install" {
		a.withConfigLock(func() {
			a.tuneNew(id)
			roomForUploads()
			letPagesFinish()
			phpCarriesOn()
		})
	}
	http.Redirect(w, r, "/services?output="+queryEscape(output), http.StatusSeeOther)
}

// testServiceConfig asks Nginx or PHP to check its configuration.
func testServiceConfig(service string) error {
	service = strings.TrimSuffix(service, ".service")
	cmd := []string{"nginx", "-t"}
	if service != "nginx" {
		cmd[0] = ""
		for _, v := range installedVersions(phpDaemonPath) {
			if service == distro.Here.PHPUnit(v) {
				cmd[0] = distro.Here.PHPDaemon(v)
			}
		}
	}
	if _, err := exec.LookPath(cmd[0]); err != nil {
		return nil
	}
	if out, err := exec.Command(cmd[0], cmd[1:]...).CombinedOutput(); err != nil {
		return fmt.Errorf("Its configuration has an error, so it was left as it is: %w", system.CommandError(out, err))
	}
	return nil
}
