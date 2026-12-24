package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Laravel support mirrors the one-shot WordPress installer: scaffold the app
// with Composer, provision a dedicated MySQL database + user, wire the
// credentials into .env, generate the app key, run the initial migrations and
// fix filesystem permissions. The web docroot is the app's public/ directory,
// and the existing Nginx front-controller (try_files … /index.php?$query_string)
// serves it without any extra config.

// composerAvailable reports whether the composer binary is on PATH.
func composerAvailable() bool {
	return exec.Command("composer", "--version").Run() == nil
}

// LaravelInstallParams collects what installLaravel needs. ProjectDir is the
// directory the Laravel app is created in; the web docroot becomes
// ProjectDir/public.
type LaravelInstallParams struct {
	Domain     string
	ProjectDir string // e.g. /var/www/<domain>/htdocs — app root, public/ lives under it
	PHPVersion string
}

// installLaravel scaffolds a Laravel app and returns the combined log so the
// caller can surface it on failure.
func (a *App) installLaravel(p LaravelInstallParams) (string, error) {
	if !domainRe.MatchString(p.Domain) {
		return "Invalid domain", fmt.Errorf("invalid domain")
	}
	if !composerAvailable() {
		return "Composer is not installed. Install it on the Services page first.", fmt.Errorf("composer missing")
	}
	if !phpVersionRe.MatchString(p.PHPVersion) {
		p.PHPVersion = defaultPHPVersion()
	}
	if p.ProjectDir == "" {
		p.ProjectDir = filepath.Join(a.cfg.WebRoot, p.Domain, "htdocs")
	}
	if !a.canMutateWebPath(p.ProjectDir) {
		return "Refusing to scaffold outside the web root", fmt.Errorf("path outside web root")
	}
	fail := func(what string, err error) (string, error) {
		a.audit("laravel.install", "failure", p.Domain)
		return what + ": " + err.Error(), err
	}
	// Composer needs an empty folder. Only hostQ's own starter page may go:
	// anything else is somebody's website.
	entries, _ := os.ReadDir(p.ProjectDir)
	for _, e := range entries {
		if e.Name() != "index.html" || !isBlankSitePage(filepath.Join(p.ProjectDir, e.Name())) {
			return fail("Laravel was not installed", fmt.Errorf("the folder %s is not empty (it holds %s). Move its files away first", p.ProjectDir, e.Name()))
		}
	}
	// Composer and artisan run the app's code, so they run as the website's user.
	if err := a.ownSiteFolder(p.ProjectDir); err != nil {
		return fail("Laravel was not installed", err)
	}
	_ = asFileOwner(p.ProjectDir, func() {
		for _, e := range entries {
			_ = os.Remove(filepath.Join(p.ProjectDir, e.Name()))
		}
	})

	logs := []string{"Scaffolding Laravel with Composer"}
	out, err := runAsSite(p.ProjectDir, "composer", "create-project", "laravel/laravel", ".", "--prefer-dist", "--no-interaction")
	logs = append(logs, out)
	if err != nil {
		_, _ = fail("composer", err)
		return strings.Join(append(logs, "Failed: "+err.Error()), "\n"), err
	}

	dbName, dbUser, dbPass, err := a.newSiteDatabase(p.Domain)
	if err != nil {
		_, _ = fail("database", err)
		return strings.Join(append(logs, "Database setup failed: "+err.Error()), "\n"), err
	}
	logs = append(logs, "Database ready: "+dbName)

	// Wire DB creds + app URL into .env (created from .env.example by Composer).
	if err := setLaravelEnv(filepath.Join(p.ProjectDir, ".env"), map[string]string{
		"APP_URL":       "http://" + p.Domain,
		"DB_CONNECTION": "mysql",
		"DB_HOST":       "127.0.0.1",
		"DB_PORT":       "3306",
		"DB_DATABASE":   dbName,
		"DB_USERNAME":   dbUser,
		"DB_PASSWORD":   dbPass,
	}); err != nil {
		logs = append(logs, "Warning: could not update .env: "+err.Error())
	} else {
		logs = append(logs, "Wrote database credentials to .env")
	}

	// key:generate then the initial migrations. Migrations are best-effort —
	// a fresh Laravel app has none that can fail on a clean DB, but we don't
	// want a migration hiccup to fail the whole scaffold.
	if out, err := runAsSite(p.ProjectDir, "php", "artisan", "key:generate", "--force"); err != nil {
		logs = append(logs, "key:generate failed: "+err.Error(), out)
	} else {
		logs = append(logs, "Application key generated")
	}
	if out, err := runAsSite(p.ProjectDir, "php", "artisan", "migrate", "--force"); err != nil {
		logs = append(logs, "migrate skipped: "+strings.TrimSpace(out))
	} else {
		logs = append(logs, "Database migrated")
	}

	// Point the vhost at the app's public/ directory.
	public := filepath.Join(p.ProjectDir, "public")
	defer a.lockConfig()()
	if err := a.checkNewSite(p.Domain); err != nil {
		return fail("The website was not created", err) // somebody took the name meanwhile
	}
	if err := a.writeNginxSite(p.Domain, public, false, p.PHPVersion); err != nil {
		return fail("Laravel is installed, but Nginx did not accept the website", err)
	}
	a.audit("laravel.install", "success", p.Domain)
	logs = append(logs, "Laravel installed for "+p.Domain+" (docroot: "+public+")")
	return strings.Join(logs, "\n"), nil
}

// runAsSite runs an app's own program as www-data and returns what it said.
func runAsSite(dir, name string, args ...string) (string, error) {
	cmd, cancel, ok := webCommand(15*time.Minute, dir, name, args...)
	defer cancel()
	if !ok {
		return "", errNoWebUser
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// setLaravelEnv updates (or appends) KEY=value lines in a Laravel .env file.
// Values containing spaces or special characters are wrapped in double quotes,
// matching how Laravel writes them.
func setLaravelEnv(path string, kv map[string]string) (err error) {
	if e := asFileOwner(path, func() { err = editLaravelEnv(path, kv) }); e != nil {
		return e
	}
	return err
}

func editLaravelEnv(path string, kv map[string]string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	own := ownerOf(path)
	lines := strings.Split(string(data), "\n")
	seen := map[string]bool{}
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		eq := strings.Index(trimmed, "=")
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(trimmed[:eq])
		if v, ok := kv[key]; ok {
			lines[i] = key + "=" + envQuote(v)
			seen[key] = true
		}
	}
	for key, v := range kv {
		if !seen[key] {
			lines = append(lines, key+"="+envQuote(v))
		}
	}
	if err := writeFileAtomic(path, []byte(strings.Join(lines, "\n")), 0640); err != nil {
		return err
	}
	own(path)
	return nil
}

// envQuote wraps a value in double quotes when it contains characters that
// would otherwise break dotenv parsing.
func envQuote(v string) string {
	if v == "" {
		return v
	}
	if strings.ContainsAny(v, " \t#\"'$") {
		return `"` + strings.ReplaceAll(v, `"`, `\"`) + `"`
	}
	return v
}

// listLaravel scans the web root for Laravel apps (an `artisan` file at the
// project root). Used to surface "Laravel detected" on a site's overview.
func (a *App) listLaravel() []LaravelInfo {
	installs := []LaravelInfo{}
	a.walkApps("artisan", func(domain, root string) {
		// Confirm it's really a Laravel app root, not a stray file.
		if !fileExists(filepath.Join(root, "composer.json")) {
			return
		}
		installs = append(installs, LaravelInfo{Domain: domain, Path: root, Public: filepath.Join(root, "public"), Version: a.laravelVersion(root)})
	})
	return installs
}

var laravelVersionRe = regexp.MustCompile(`const VERSION = '([0-9A-Za-z.-]{1,30})'`)

// laravelVersion reads the version from the framework's source. It must never
// run artisan: that is the website's code, and the panel is root.
func (a *App) laravelVersion(root string) string {
	data, _ := a.readSmall(filepath.Join(root, "vendor/laravel/framework/src/Illuminate/Foundation/Application.php"))
	if m := laravelVersionRe.FindSubmatch(data); m != nil {
		return string(m[1])
	}
	return ""
}
