package panel

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// PackageDef describes an apt package that hostQ knows how to install/uninstall
// on demand. Kept narrow on purpose — only packages we genuinely manage.
type PackageDef struct {
	ID          string // short ID used in URLs
	Name        string // display name
	Apt         string // apt-get package name (sometimes a space-separated list)
	Service     string // systemd unit (empty if not a service)
	Description string
	Group       string // grouping for the UI
}

// PackageInfo is the runtime snapshot of a PackageDef.
type PackageInfo struct {
	PackageDef
	Installed bool
	Version   string
	Active    bool
}

func managedPackages() []PackageDef {
	return []PackageDef{
		{ID: "nginx", Name: "Nginx", Apt: "nginx", Service: "nginx", Description: "Web server that fronts every hosted site and the panel itself.", Group: "Web"},
		{ID: "apache", Name: "Apache (hybrid backend)", Apt: "apache2 libapache2-mod-fcgid", Service: "apache2", Description: "Optional per-site backend behind Nginx. Binds to 127.0.0.1:8080 and adds .htaccess support for sites that need it.", Group: "Web"},
		{ID: "mariadb", Name: "MariaDB", Apt: "mariadb-server", Service: "mariadb", Description: "MySQL-compatible database server. Backs every site's data store.", Group: "Database"},
		{ID: "phpmyadmin", Name: "phpMyAdmin", Apt: "phpmyadmin", Description: "Web UI for MariaDB/MySQL. Panel single sign-on is wired through this.", Group: "Database"},
		{ID: "php82", Name: "PHP 8.2 FPM", Apt: "php8.2-fpm php8.2-cli php8.2-mysql php8.2-xml php8.2-mbstring php8.2-curl php8.2-zip php8.2-gd php8.2-intl", Service: "php8.2-fpm", Description: "PHP 8.2 FastCGI Process Manager.", Group: "PHP"},
		{ID: "php83", Name: "PHP 8.3 FPM", Apt: "php8.3-fpm php8.3-cli php8.3-mysql php8.3-xml php8.3-mbstring php8.3-curl php8.3-zip php8.3-gd php8.3-intl", Service: "php8.3-fpm", Description: "PHP 8.3 FastCGI Process Manager.", Group: "PHP"},
		{ID: "php84", Name: "PHP 8.4 FPM", Apt: "php8.4-fpm php8.4-cli php8.4-mysql php8.4-xml php8.4-mbstring php8.4-curl php8.4-zip php8.4-gd php8.4-intl", Service: "php8.4-fpm", Description: "PHP 8.4 FastCGI Process Manager.", Group: "PHP"},
		{ID: "php85", Name: "PHP 8.5 FPM", Apt: "php8.5-fpm php8.5-cli php8.5-mysql php8.5-xml php8.5-mbstring php8.5-curl php8.5-zip php8.5-gd php8.5-intl", Service: "php8.5-fpm", Description: "PHP 8.5 FastCGI Process Manager.", Group: "PHP"},
		{ID: "redis", Name: "Redis", Apt: "redis-server", Service: "redis-server", Description: "Optional in-memory cache for WordPress object-cache plugins.", Group: "Cache"},
		{ID: "certbot", Name: "Certbot (Let's Encrypt)", Apt: "certbot python3-certbot-nginx", Description: "Free TLS certificates via ACME.", Group: "TLS"},
		{ID: "pureftpd", Name: "Pure-FTPd", Apt: "pure-ftpd pure-ftpd-common", Service: "pure-ftpd", Description: "Lightweight FTP server.", Group: "Transfer"},
		{ID: "rclone", Name: "rclone", Apt: "rclone", Description: "Copies website backups off-site to Amazon S3, Cloudflare R2, Google Drive or OneDrive (Backup Storage).", Group: "Backup"},
		{ID: "composer", Name: "Composer", Apt: "composer", Description: "PHP dependency manager. Required to scaffold and manage Laravel apps from the panel.", Group: "Tooling"},
		{ID: "wpcli", Name: "WP-CLI", Apt: "", Description: "Already installed by install.sh from the official phar build.", Group: "Tooling"},
	}
}

// isAptInstalled returns true only when dpkg-query reports the package status
// as "install ok installed". Works for packages whose Apt field is a single
// name; multi-package definitions report installed when the first listed
// package is present (that's typically the umbrella one).
func isAptInstalled(pkg string) bool {
	if pkg == "" {
		return false
	}
	first := strings.Fields(pkg)[0]
	out, err := exec.Command("dpkg-query", "-W", "-f=${Status}", first).Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "install ok installed")
}

func aptPackageVersion(pkg string) string {
	if pkg == "" {
		return ""
	}
	first := strings.Fields(pkg)[0]
	out, err := exec.Command("dpkg-query", "-W", "-f=${Version}", first).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func systemdActive(unit string) bool {
	if unit == "" {
		return false
	}
	out, err := exec.Command("systemctl", "is-active", unit).Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) == "active"
}

// aptInstall handles the special-case preseed for phpmyadmin (since the
// package is interactive by default and silently fails otherwise).
func aptInstall(apt string) ([]byte, error) {
	if apt == "" {
		return nil, nil
	}
	args := append([]string{"-o", aptWait, "install", "-y", "-qq"}, strings.Fields(apt)...)
	cmd := exec.Command("apt-get", args...)
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	return cmd.CombinedOutput()
}

// aptWait makes apt wait while another program, such as Ubuntu's own automatic
// updates, installs something. By default it gives up at once.
const aptWait = "DPkg::Lock::Timeout=600"

// realPackages returns the installed packages that hold the program itself. On
// Ubuntu 22.04 nginx and mariadb-server are only empty packages that point at
// them, so removing just those would leave the program running.
func realPackages(name, installed string) []string {
	want := map[string]*regexp.Regexp{
		"nginx":          regexp.MustCompile(`^nginx-(?:core|full|light|extras)$`),
		"mariadb-server": regexp.MustCompile(`^mariadb-server-\d+\.\d+$`),
	}[name]
	var found []string
	for _, line := range strings.Split(installed, "\n") {
		if f := strings.Split(line, "\t"); want != nil && len(f) == 2 && want.MatchString(f[0]) && strings.TrimSpace(f[1]) == "install ok installed" {
			found = append(found, f[0])
		}
	}
	return found
}

func aptRemove(apt string) ([]byte, error) {
	if apt == "" {
		return nil, nil
	}
	names := strings.Fields(apt)
	out, _ := exec.Command("dpkg-query", "-W", "-f=${Package}\t${Status}\n").Output()
	names = append(names, realPackages(names[0], string(out))...)
	args := append([]string{"-o", aptWait, "purge", "-y", "-qq"}, names...)
	cmd := exec.Command("apt-get", args...)
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
	return cmd.CombinedOutput()
}

func (a *App) listPackagesInfo() []PackageInfo {
	defs := managedPackages()
	pkgs, units := []string{}, []string{}
	for _, d := range defs {
		if d.Apt != "" {
			pkgs = append(pkgs, strings.Fields(d.Apt)[0])
		}
		if d.Service != "" {
			units = append(units, d.Service)
		}
	}
	// Two programs in all, not three for each entry: Home shows this list.
	versions, states := aptVersions(pkgs), unitStates(units)
	out := make([]PackageInfo, 0, len(defs))
	for _, d := range defs {
		info := PackageInfo{PackageDef: d, Active: states[d.Service] == "active"}
		if d.ID == "wpcli" {
			_, err := exec.LookPath("wp")
			info.Installed, info.Active = err == nil, err == nil
		} else {
			info.Version, info.Installed = versions[strings.Fields(d.Apt)[0]]
		}
		out = append(out, info)
	}
	return out // in the order above: web server, database, PHP, then the rest
}

// aptVersions returns the versions of those packages that are installed.
func aptVersions(pkgs []string) map[string]string {
	// It reports an error when one of them is unknown, and still lists the rest.
	out, _ := exec.Command("dpkg-query", append([]string{"-W", "-f=${Package}\t${Status}\t${Version}\n"}, pkgs...)...).Output()
	found := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if f := strings.Split(line, "\t"); len(f) == 3 && f[1] == "install ok installed" {
			found[f[0]] = strings.TrimSpace(f[2])
		}
	}
	return found
}

// unitStates asks systemd for all states at once: active, inactive, failed.
func unitStates(units []string) map[string]string {
	out, _ := exec.Command("systemctl", append([]string{"is-active"}, units...)...).Output()
	states := map[string]string{}
	lines := strings.Fields(string(out))
	if len(lines) == len(units) {
		for i, u := range units {
			states[u] = lines[i]
		}
	}
	return states
}

func (a *App) findPackageDef(id string) (PackageDef, bool) {
	for _, d := range managedPackages() {
		if d.ID == id {
			return d, true
		}
	}
	return PackageDef{}, false
}

func (a *App) packages(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.packagesAction(w, r)
		return
	}
	a.render(w, "packages", map[string]any{
		"Title":    "Packages",
		"Packages": a.listPackagesInfo(),
	})
}

func (a *App) packagesAction(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.FormValue("id"))
	action := r.FormValue("action")
	def, ok := a.findPackageDef(id)
	output := ""
	if !ok {
		http.Redirect(w, r, "/packages?output="+queryEscape("Unknown package id"), http.StatusSeeOther)
		return
	}
	if def.Apt == "" {
		http.Redirect(w, r, "/packages?output="+queryEscape(def.Name+" is not managed by apt"), http.StatusSeeOther)
		return
	}
	switch action {
	case "install":
		// phpmyadmin needs preseed
		if def.ID == "phpmyadmin" {
			pmaPreseed()
		}
		out, err := aptInstall(def.Apt)
		if err != nil {
			output = "Install failed: " + tail(string(out), 240)
			a.audit("packages.install", "failure", id)
		} else {
			output = def.Name + " installed."
			a.audit("packages.install", "success", id)
			// Enable + start if it has a unit
			if def.Service != "" {
				_ = exec.Command("systemctl", "enable", "--now", def.Service).Run()
			}
			a.cache.invalidate("services", "php")
		}
	case "uninstall":
		if used := len(siteRedisUsers()); id == "redis" && used > 0 {
			output = fmt.Sprintf("Redis was not removed: %d websites have their own. Turn it off on their page Caching first.", used)
			break
		}
		out, err := aptRemove(def.Apt)
		if err != nil {
			output = "Uninstall failed: " + tail(string(out), 240)
			a.audit("packages.uninstall", "failure", id)
		} else {
			output = def.Name + " uninstalled."
			a.audit("packages.uninstall", "success", id)
			a.cache.invalidate("services", "php")
		}
	default:
		output = "Unknown action"
	}
	http.Redirect(w, r, "/packages?output="+queryEscape(output), http.StatusSeeOther)
}

// pmaPreseed writes the debconf answers phpmyadmin needs to install
// non-interactively. Uses a random password since we don't use the
// dbconfig-managed pma user for anything ourselves.
func pmaPreseed() {
	pass := randomToken()[:24]
	script := `phpmyadmin phpmyadmin/dbconfig-install boolean true
phpmyadmin phpmyadmin/app-password-confirm password ` + pass + `
phpmyadmin phpmyadmin/mysql/admin-pass password ` + pass + `
phpmyadmin phpmyadmin/mysql/app-pass password ` + pass + `
phpmyadmin phpmyadmin/password-confirm password ` + pass + `
phpmyadmin phpmyadmin/setup-password password ` + pass + `
phpmyadmin phpmyadmin/reconfigure-webserver multiselect
phpmyadmin phpmyadmin/mysql/admin-user string root
`
	cmd := exec.Command("debconf-set-selections")
	cmd.Stdin = strings.NewReader(script)
	_ = cmd.Run()
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}
