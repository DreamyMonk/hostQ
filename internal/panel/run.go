package panel

import (
	"html/template"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
)

// diskTemp is where hostQ and what it starts keep big files for a moment. Since
// Debian 13, /tmp is in memory: an upload or WordPress would not fit.
const diskTemp = "/var/tmp"

// Main runs the panel, or the command that follows its name. version is the
// release that was built.
func Main(version string) {
	panelVersion = version
	usualPermissions()
	if len(os.Args) > 1 && os.Args[1] == "front" {
		log.Fatal(frontMain())
	}
	if info, err := os.Stat(diskTemp); err == nil && info.IsDir() && os.Getenv("TMPDIR") == "" && runtime.GOOS == "linux" {
		_ = os.Setenv("TMPDIR", diskTemp)
	}
	app := &App{
		cfg: Config{
			Addr:          system.Env("HOSTQ_ADDR", "127.0.0.1:8090"),
			DataDir:       system.Env("HOSTQ_DATA_DIR", "/etc/hostq"),
			WebRoot:       siteuser.WebRoot,
			NginxSitesDir: system.Env("HOSTQ_NGINX_AVAILABLE", "/etc/nginx/sites-available"),
			JWTSecret:     system.Env("JWT_SECRET", ""),
		},
		cache: newMemCache(),
	}
	if len(os.Args) > 1 {
		app.command(os.Args[1], os.Args[2:])
		return
	}
	app.tpl = template.Must(parsePages())

	app.ensureSessionSecret()
	app.loadLookSecret()
	crashes.file = filepath.Join(app.cfg.DataDir, "crashes.json")
	if group, _ := os.ReadFile("/proc/self/cgroup"); allowNotify(string(group)) {
		time.Sleep(time.Minute) // systemd starts it again long before this ends
	}
	notify := os.Getenv("NOTIFY_SOCKET")
	_ = os.Unsetenv("NOTIFY_SOCKET") // not for the programs that it starts

	mux := app.routes()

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
	app.ensureTunnel()
	app.refreshPanelVhost()
	app.recheckRules()
	closePHPFolder()
	letPagesFinish()
	phpCarriesOn()
	ensureNginxEnds()
	app.refreshDefaultAnswer()
	app.refreshNoWebsite()
	ensureRealIP()
	ensureStaticZip()
	if err := ensureAcmeDir(); err != nil {
		log.Printf("folder for certificates: %v", err)
	}
	ensureLoginLimit()
	app.ensureFilter()
	if err := app.ensureWAF(); err != nil {
		log.Printf("ModSecurity: %v", err)
	}
	app.closeServerFiles()
	if err := shortName("/usr/local/bin/hostq-panel", "/usr/local/bin/hostq"); err != nil {
		log.Printf("the command hostq: %v", err)
	}
	for link, program := range sudoLinks(distro.Here) {
		if err := shortName(program, link); err != nil {
			log.Printf("the command %s: %v", link, err)
		}
	}

	go app.runMetrics()
	go app.watchAttacks()
	go app.watchFilter()
	go app.watchWaves()
	go app.watchWAF()
	go app.watchUploads()
	go app.watchWaits()
	go app.watchPHPLimits()
	go func() { _ = app.emptyTrash() }()
	go app.keepLocked()
	go app.watchSiteRedis()
	go app.watchGit()
	go func() {
		app.refreshSmartPlugins()
		app.refreshSpeedPlugins()
		app.dropUndo()
		app.watchSmart()
	}()

	if notify != "" {
		go sayAlive(notify, ownAddress(app.cfg.Addr), aliveEvery)
	}
	log.Fatal(app.serveSplit(app.checkProxy(web.Gzip(securityHeaders(app.ownNameOnly(web.OwnFormsOnly(catchCrashes(mux))))))))
}
