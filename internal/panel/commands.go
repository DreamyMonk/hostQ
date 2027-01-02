package panel

import (
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/stack"
)

// command runs what somebody typed after `hostq`. Commands that change the server
// hold the lock of the configuration, so they and the panel take turns.
func (app *App) command(name string, args []string) {
	switch name {
	case "version":
		fmt.Println(panelVersion)
	case "reset-password":
		if err := app.resetAdminPassword(); err != nil {
			log.Fatal(err)
		}
	case "init-admin":
		if err := app.initAdmin(); err != nil {
			log.Fatal(err)
		}
	case "fingerprint":
		cert, err := (&panelCert{dir: app.cfg.DataDir}).get(nil)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(certFingerprint(cert))
	case "run-backups":
		var err error
		gently(func() {
			app.capLogs()
			err = app.runScheduledBackups()
		})
		if err != nil {
			log.Fatal(err)
		}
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
	case "rebuild":
		// Regenerate every vhost from metadata (idempotent).
		app.backfillSiteMeta()
		var rs []RebuildResult
		app.withConfigLock(func() { rs = app.runRebuild() })
		printRebuildResults(rs)
	case "validate":
		// Read-only: nginx -t + php-fpm config test + empty-config scan.
		v := app.runValidate()
		printValidateResult(v)
		if !v.AllOK {
			os.Exit(1)
		}
	case "status":
		s := app.runStatus()
		printStatus(s)
		if !s.Healthy {
			os.Exit(1)
		}
	case "backup":
		// Snapshot every managed vhost into the store as a fresh revision.
		var saved []string
		app.withConfigLock(func() { saved = app.runBackup() })
		printBackupResult(saved)
	case "restore":
		app.runRestoreCLI(args)
	case "deploy-log":
		n := 50
		if len(args) > 0 {
			if v, err := strconv.Atoi(args[0]); err == nil && v > 0 {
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
	case "pma-repair":
		// Fix the "phpMyAdmin configuration storage is not completely
		// configured" / controluser access-denied error.
		if err := app.ensurePMAControlStorage(); err != nil {
			fmt.Println("phpMyAdmin control storage repair failed: " + err.Error())
			os.Exit(1)
		}
		fmt.Println("phpMyAdmin control user + configuration storage verified.")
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
	case "update-rclone":
		// Explicit only: replaces a version that Cloudflare R2 refuses.
		msg, err := app.updateRclone()
		if err != nil {
			fmt.Println("rclone was not updated: " + err.Error())
			os.Exit(1)
		}
		fmt.Println(msg)
	case "allowlist-off":
		list := app.loadAdminAllowlist()
		list.Enabled = false
		if err := app.saveAdminAllowlist(list); err != nil {
			log.Fatal(err)
		}
		fmt.Println("The admin IP allowlist is off. Its entries were kept.")
	case "2fa-off":
		if err := app.twoStepOff(); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Two-step login is off. Sign in with your password, then turn it on again.")
	case "tune":
		// Explicit only: size PHP, MariaDB, Nginx and Redis for this
		// server's memory. --check only shows the plan; --undo goes back.
		if err := app.runTuneCLI(args); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	case "settings":
		// The settings of all websites in one file, and back. Nothing that exists is changed.
		if err := app.runSettingsCLI(args); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	case "tunnel":
		// Explicit only: websites through a Cloudflare Tunnel, without open ports.
		if err := app.runTunnelCLI(args); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	case "add-swap":
		// Explicit only: `hostq add-swap [MB]`, 2048 by default.
		if err := runAddSwap(args); err != nil {
			os.Exit(1)
		}
	case "upgrade-mariadb":
		// Explicit only: dump everything, then move to the MariaDB LTS series.
		if err := runMariaDBUpgrade(args); err != nil {
			os.Exit(1)
		}
	case "security":
		// Read-only: installed nginx/PHP/OpenSSL vs. first-fixed versions,
		// risky nginx directives, hardening status. Exit 1 on critical.
		rep := app.stackReport()
		stack.PrintReport(os.Stdout, rep)
		if rep.Bad > 0 {
			os.Exit(1)
		}
	case "harden":
		// Hardening only (server_tokens off, PHP-FPM hardening ini); no
		// package changes. Each file is kept only if its config test passes.
		app.withConfigLock(func() { app.runHarden(os.Stdout) })
	case "security-update":
		// Explicit only: upgrade installed nginx/PHP/OpenSSL packages from
		// apt (keeping config files), apply hardening, validate, reload.
		var err error
		err = app.runSecurityUpdate(os.Stdout)
		if err != nil {
			fmt.Println("security update failed: " + err.Error())
			os.Exit(1)
		}
	case "uninstall":
		// Explicit only, and it asks for a word. The websites stay, unless
		// --all says that they go too.
		if os.Geteuid() > 0 {
			fmt.Println("Run it as root: " + distro.AsRoot("hostq uninstall"))
			os.Exit(1)
		}
		if err := app.runUninstall(args, os.Stdin, os.Stdout); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
	default:
		// Never fall through to starting a second panel.
		fmt.Fprintf(os.Stderr, "hostq %s does not know the command %q.\nIf it is a new one, update first: %s\n", panelVersion, name, distro.AsRoot("hostq-update"))
		os.Exit(2)
	}
}
