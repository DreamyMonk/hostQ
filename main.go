package main

import (
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// diskTemp is where hostQ and what it starts keep big files for a moment. Since
// Debian 13, /tmp is in memory: an upload or WordPress would not fit.
const diskTemp = "/var/tmp"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "front" {
		log.Fatal(frontMain())
	}
	if info, err := os.Stat(diskTemp); err == nil && info.IsDir() && os.Getenv("TMPDIR") == "" && runtime.GOOS == "linux" {
		_ = os.Setenv("TMPDIR", diskTemp)
	}
	app := &App{
		cfg: Config{
			Addr:          env("HOSTQ_ADDR", "127.0.0.1:8090"),
			DataDir:       env("HOSTQ_DATA_DIR", "/etc/hostq"),
			WebRoot:       webRootDir,
			NginxSitesDir: env("HOSTQ_NGINX_AVAILABLE", "/etc/nginx/sites-available"),
			JWTSecret:     env("JWT_SECRET", ""),
		},
		cache: newMemCache(),
	}
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println(panelVersion)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "reset-password" {
		if err := app.resetAdminPassword(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "init-admin" {
		if err := app.initAdmin(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "fingerprint" {
		cert, err := (&panelCert{dir: app.cfg.DataDir}).get(nil)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(certFingerprint(cert))
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "run-backups" {
		var err error
		gently(func() {
			app.capLogs()
			err = app.runScheduledBackups()
		})
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	// Maintenance / recovery CLI (from the 2026-07-18 incident report). These
	// exit the process; the mutating ones run under a cross-process config lock.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "doctor":
			// Detect zero-byte/missing managed vhosts, restore from the backup
			// store, validate, and reload/start nginx only if `nginx -t` passes.
			var res DoctorResult
			app.withConfigLock(func() {
				app.cleanupStaleTemps()
				app.seedConfBackups()
				res = app.runDoctor()
			})
			printDoctorResult(res)
			if !res.NginxOK {
				os.Exit(1)
			}
			return
		case "repair":
			// `hostq repair` / `hostq repair nginx`: regenerate every vhost from
			// /etc/hostq/sites/*.json metadata, restore any legacy config from
			// backup, validate, and reload.
			app.backfillSiteMeta()
			var res DoctorResult
			app.withConfigLock(func() {
				app.seedConfBackups()
				res = app.runRepair()
			})
			printDoctorResult(res)
			if !res.NginxOK {
				os.Exit(1)
			}
			return
		case "rebuild":
			// Regenerate every vhost from metadata (idempotent).
			app.backfillSiteMeta()
			var rs []RebuildResult
			app.withConfigLock(func() { rs = app.runRebuild() })
			printRebuildResults(rs)
			return
		case "validate":
			// Read-only: nginx -t + php-fpm config test + empty-config scan.
			v := app.runValidate()
			printValidateResult(v)
			if !v.AllOK {
				os.Exit(1)
			}
			return
		case "status":
			s := app.runStatus()
			printStatus(s)
			if !s.Healthy {
				os.Exit(1)
			}
			return
		case "backup":
			// Snapshot every managed vhost into the store as a fresh revision.
			var saved []string
			app.withConfigLock(func() { saved = app.runBackup() })
			printBackupResult(saved)
			return
		case "restore":
			app.runRestoreCLI(os.Args[2:])
			return
		case "deploy-log":
			n := 50
			if len(os.Args) >= 3 {
				if v, err := strconv.Atoi(os.Args[2]); err == nil && v > 0 {
					n = v
				}
			}
			lines := app.tailDeployLog(n)
			if len(lines) == 0 {
				fmt.Println("deploy log is empty (" + app.deployLogPath() + ")")
				return
			}
			for _, l := range lines {
				fmt.Println(l)
			}
			return
		case "pma-repair":
			// Fix the "phpMyAdmin configuration storage is not completely
			// configured" / controluser access-denied error.
			if err := app.ensurePMAControlStorage(); err != nil {
				fmt.Println("phpMyAdmin control storage repair failed: " + err.Error())
				os.Exit(1)
			}
			fmt.Println("phpMyAdmin control user + configuration storage verified.")
			return
		case "install-apache":
			// Install Apache (if missing) and bind it to 127.0.0.1:8080 behind
			// Nginx. Sites opt in one by one from their Nginx tab.
			var err error
			app.withConfigLock(func() { err = app.installApache() })
			if err != nil {
				fmt.Println("Apache setup failed: " + err.Error())
				os.Exit(1)
			}
			fmt.Println("Apache is ready on " + apacheBackendAddr + " behind Nginx.")
			fmt.Println("Switch a site over in the panel: open the site > Nginx > Switch to Apache (.htaccess).")
			return
		case "update-rclone":
			// Explicit only: replaces a version that Cloudflare R2 refuses.
			msg, err := app.updateRclone()
			if err != nil {
				fmt.Println("rclone was not updated: " + err.Error())
				os.Exit(1)
			}
			fmt.Println(msg)
			return
		case "allowlist-off":
			list := app.loadAdminAllowlist()
			list.Enabled = false
			if err := app.saveAdminAllowlist(list); err != nil {
				log.Fatal(err)
			}
			fmt.Println("The admin IP allowlist is off. Its entries were kept.")
			return
		case "2fa-off":
			if err := app.twoStepOff(); err != nil {
				log.Fatal(err)
			}
			fmt.Println("Two-step login is off. Sign in with your password, then turn it on again.")
			return
		case "tune":
			// Explicit only: size PHP, MariaDB, Nginx and Redis for this
			// server's memory. --check only shows the plan; --undo goes back.
			if err := app.runTuneCLI(os.Args[2:]); err != nil {
				fmt.Println(err)
				os.Exit(1)
			}
			return
		case "add-swap":
			// Explicit only: `hostq add-swap [MB]`, 2048 by default.
			if err := runAddSwap(os.Args[2:]); err != nil {
				os.Exit(1)
			}
			return
		case "upgrade-mariadb":
			// Explicit only: dump everything, then move to the MariaDB LTS series.
			if err := runMariaDBUpgrade(os.Args[2:]); err != nil {
				os.Exit(1)
			}
			return
		case "security":
			// Read-only: installed nginx/PHP/OpenSSL vs. first-fixed versions,
			// risky nginx directives, hardening status. Exit 1 on critical.
			rep := app.stackReport()
			printStackReport(os.Stdout, rep)
			if rep.Bad > 0 {
				os.Exit(1)
			}
			return
		case "harden":
			// Hardening only (server_tokens off, PHP-FPM hardening ini); no
			// package changes. Each file is kept only if its config test passes.
			app.withConfigLock(func() { app.runHarden(os.Stdout) })
			return
		case "security-update":
			// Explicit only: upgrade installed nginx/PHP/OpenSSL packages from
			// apt (keeping config files), apply hardening, validate, reload.
			var err error
			app.withConfigLock(func() { err = app.runSecurityUpdate(os.Stdout) })
			if err != nil {
				fmt.Println("security update failed: " + err.Error())
				os.Exit(1)
			}
			return
		default:
			// Never fall through to starting a second panel.
			fmt.Fprintf(os.Stderr, "hostq %s does not know the command %q.\nIf it is a new one, update first: sudo hostq-update\n", panelVersion, os.Args[1])
			os.Exit(2)
		}
	}
	app.tpl = template.Must(parsePages())

	app.ensureSessionSecret()
	crashes.file = filepath.Join(app.cfg.DataDir, "crashes.json")
	if group, _ := os.ReadFile("/proc/self/cgroup"); allowNotify(string(group)) {
		time.Sleep(time.Minute) // systemd starts it again long before this ends
	}
	notify := os.Getenv("NOTIFY_SOCKET")
	_ = os.Unsetenv("NOTIFY_SOCKET") // not for the programs that it starts

	mux := http.NewServeMux()
	mux.HandleFunc("/", app.requireAuth(app.dashboard))
	mux.HandleFunc("/assets/", serveAsset)
	mux.HandleFunc("/login", app.login)
	mux.HandleFunc("/logout", app.logout)
	mux.HandleFunc("/sites", app.requireAuth(app.sites))
	mux.HandleFunc("/sites/add", app.requireAuth(app.siteAdd))
	mux.HandleFunc("/site", app.requireAuth(app.siteManager))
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

	// Best-effort: set up phpMyAdmin's own user, its PHP and the default vhost. If
	// PHP-FPM or phpMyAdmin aren't on the box yet this no-ops with an err
	// the operator can re-trigger from the panel later. We deliberately do
	// not fail the panel boot on this.
	if err := app.ensurePMADefaultVhost(); err != nil {
		log.Printf("pma setup skipped: %v", err)
	} else {
		log.Printf("pma setup verified: own user + default vhost in place")
	}

	// Best-effort: reconcile the phpMyAdmin control user + configuration
	// storage so the pma__* extended features and controluser connection work
	// even when dbconfig-common's provisioning failed (common on MariaDB with
	// unix_socket root auth). No-ops when phpMyAdmin or MySQL aren't present.
	if err := app.ensurePMAControlStorage(); err != nil {
		log.Printf("pma control storage skipped: %v", err)
	} else {
		log.Printf("pma control storage verified")
	}

	// Boot-time nginx safety (crash recovery + self-heal):
	//   1. sweep stranded atomic-write temp files from a mid-write crash,
	//   2. backfill site metadata so rebuild/repair works for existing sites,
	//   3. snapshot any healthy managed vhosts that lack a good-config backup,
	//   4. restore + reload any vhost that is currently zero-byte/missing.
	// Best-effort — a wiped sites-available must not stop the panel serving.
	app.cleanupStaleTemps()
	app.backfillSiteMeta()
	app.seedConfBackups()
	app.nginxStartupHeal()
	app.refreshPanelVhost()
	app.recheckRules()
	closePHPFolder()
	app.refreshDefaultAnswer()
	ensureRealIP()
	ensureStaticZip()
	ensureLoginLimit()
	app.ensureFilter()
	app.closeServerFiles()
	if err := shortName("/usr/local/bin/hostq-panel", "/usr/local/bin/hostq"); err != nil {
		log.Printf("the command hostq: %v", err)
	}

	go app.runMetrics()
	go app.watchAttacks()
	go app.watchFilter()
	go app.watchWaves()
	go app.keepLocked()
	go app.watchSiteRedis()
	go func() {
		app.refreshSmartPlugins()
		app.watchSmart()
	}()

	if notify != "" {
		go sayAlive(notify, ownAddress(app.cfg.Addr), aliveEvery)
	}
	log.Fatal(app.serveSplit(app.checkProxy(gzipMiddleware(securityHeaders(app.ownNameOnly(ownFormsOnly(catchCrashes(mux))))))))
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

// templateFuncs are the helpers every page template can call.
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"now":     time.Now,
		"add":     func(a, b int) int { return a + b },
		"icon":    icon,
		"tico":    toolIcon,
		"has":     hasString,
		"missing": missingProgram,
		"svcicon": serviceIcon,
		"hasPrefix": func(s, prefix string) bool {
			return strings.HasPrefix(s, prefix)
		},
		"humanBytes": humanSize,
		"dict": func(kv ...interface{}) map[string]interface{} {
			m := map[string]interface{}{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[fmt.Sprint(kv[i])] = kv[i+1]
			}
			return m
		},
	}
}
