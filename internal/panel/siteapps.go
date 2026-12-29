package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// A website can be an app in Node.js or Python instead of PHP. The app is a service of
// its own, which runs as the user of the website, can write only in its folder, and has
// a limit for its memory. Nginx passes every visitor on to it.

// SiteApp says how the app of a website runs.
type SiteApp struct {
	Kind    string   `json:"kind"`    // "node" or "python"
	Version string   `json:"version"` // "24", or "3" for the Python of the system
	Start   string   `json:"start"`   // the command, run in the folder of the website
	Env     []string `json:"env,omitempty"`
	MemMB   int      `json:"memMB"`
	Port    int      `json:"port"`
	Stopped bool     `json:"stopped,omitempty"`
}

func (s SiteApp) name() string {
	if s.Kind == "node" {
		return "Node.js " + s.Version
	}
	return "Python"
}

const appRunDir = "/var/lib/hostq-apps"

func siteAppUnit(user string) string { return "hostq-app-" + user + ".service" }
func siteAppFile(user string) string { return onServer("/etc/systemd/system/" + siteAppUnit(user)) }

// ---- The port -------------------------------------------------------------------

// An app listens on a port below 1024. The system lets only root and the services of
// these apps use those, and each service only its own. With an ordinary port, another
// website could wait until an app stops, and then answer its visitors.
const (
	appPortFirst = 700
	appPortLast  = 899
)

// appPortTaken are ports that well-known services use.
var appPortTaken = map[int]bool{749: true, 750: true, 751: true, 752: true, 753: true, 754: true, 760: true, 783: true, 808: true, 843: true, 853: true, 873: true}

// freeAppPort finds a port that no app has, and nothing listens on.
func (a *App) freeAppPort() (int, error) {
	used := map[int]bool{}
	for _, m := range a.listSiteMeta() {
		if m.App != nil {
			used[m.App.Port] = true
		}
	}
	for p := appPortFirst; p <= appPortLast; p++ {
		if used[p] || appPortTaken[p] {
			continue
		}
		if l, err := net.Listen("tcp", appAddress(p)); err == nil {
			l.Close()
			return p, nil
		}
	}
	return 0, errors.New("this server has no place for another app")
}

func appAddress(port int) string { return "127.0.0.1:" + strconv.Itoa(port) }

// ---- The service ------------------------------------------------------------------

// siteAppService has nothing in it that a customer wrote: that is all in the script,
// which has no more rights than the website. It has no PrivateTmp, because SELinux on
// Rocky keeps systemd from emptying that folder, so every restart would leave one. Large
// temporary files go to the folder that PHP uses for them too.
func siteAppService(domain, user, folder string, app SiteApp) string {
	return fmt.Sprintf(`# hostQ managed: the app of %[1]s
[Unit]
Description=App of the website %[1]s (hostQ)
After=network-online.target mariadb.service
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
User=%[2]s
Group=%[2]s
ExecStart=/bin/sh %[3]s/%[2]s/start
Restart=always
RestartSec=2
RestartSteps=5
RestartMaxDelaySec=60
TimeoutStopSec=15
MemoryMax=%[4]dM
MemorySwapMax=%[8]dM
TasksMax=512
OOMScoreAdjust=300
SyslogIdentifier=app
NoNewPrivileges=yes
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE
SocketBindAllow=tcp:%[5]d
SocketBindDeny=tcp:1-1023
SocketBindDeny=udp:1-1023
TemporaryFileSystem=/tmp:size=64M,mode=1777 /var/tmp:size=64M,mode=1777
PrivateDevices=yes
ProtectHome=yes
ProtectSystem=strict
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectControlGroups=yes
ProtectProc=invisible
RestrictSUIDSGID=yes
LockPersonality=yes
ReadWritePaths=%[6]s %[7]s %[9]s

[Install]
WantedBy=multi-user.target
`, domain, user, appRunDir, app.MemMB, app.Port, folder, webHomeOf(user), app.MemMB/2, siteTempOf(user))
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// plainCommand needs no shell once it runs.
var plainCommand = regexp.MustCompile(`^[\w./@:,+ -]+$`)

// appPath is the PATH of an app: its own programs first.
func appPath(root string, app SiteApp) string {
	first := filepath.ToSlash(root) + "/node_modules/.bin:" + nodeBin(app.Version)
	if app.Kind == "python" {
		first = filepath.ToSlash(root) + "/.venv/bin"
	}
	return first + ":/usr/local/bin:/usr/bin:/bin"
}

func siteAppScript(m SiteMeta) string {
	app := *m.App
	lines := []string{"#!/bin/sh", "# hostQ managed: changes here are overwritten.",
		"export HOME=" + shellQuote(webHomeOf(m.User)), "export PATH=" + shellQuote(appPath(m.Root, app)), "export HOST=127.0.0.1 HOSTNAME=127.0.0.1 TMPDIR=" + shellQuote(siteTempOf(m.User))}
	if app.Kind == "node" {
		lines = append(lines, "export NODE_ENV=production")
	} else {
		lines = append(lines, "export PYTHONUNBUFFERED=1") // or its messages come late
	}
	for _, kv := range app.Env {
		key, value, _ := strings.Cut(kv, "=")
		lines = append(lines, "export "+key+"="+shellQuote(value))
	}
	start := app.Start
	if plainCommand.MatchString(start) {
		start = "exec " + start
	}
	return strings.Join(append(lines, "export PORT="+strconv.Itoa(app.Port), "cd "+shellQuote(filepath.ToSlash(m.Root))+" || exit 1", start), "\n") + "\n"
}

// runSiteApp brings the service in line with the settings. It restarts the app only
// when they changed, or when again is set. The caller holds the configuration lock.
func (a *App) runSiteApp(m SiteMeta, again bool) error {
	if m.App == nil || m.User != siteuser.Name(m.Domain) {
		return errors.New("an app needs a website with its own user")
	}
	if err := a.ensureUser(m); err != nil { // it may be lost with an old server
		return err
	}
	webHome(m.User)
	dir := onServer(appRunDir + "/" + m.User)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	script, unit := filepath.Join(dir, "start"), siteAppFile(m.User)
	changed := again
	for path, text := range map[string]string{script: siteAppScript(m), unit: siteAppService(m.Domain, m.User, siteFolder(a.cfg.WebRoot, m.Domain), *m.App)} {
		if old, err := os.ReadFile(path); err == nil && string(old) == text {
			continue
		}
		changed = true
		mode := os.FileMode(0644)
		if path == script { // it can hold passwords
			mode = 0600
		}
		if err := system.WriteFileAtomic(path, []byte(text), mode); err != nil {
			return err
		}
		if path == script {
			siteuser.ChownToRunner(script, m.User)
		}
	}
	name := siteAppUnit(m.User)
	if changed {
		_, _ = tuneRun("systemctl", "daemon-reload")
	}
	if m.App.Stopped || m.Suspended {
		_, err := tuneRun("systemctl", "disable", "--now", name)
		return err
	}
	if _, err := tuneRun("systemctl", "enable", name); err != nil {
		return err
	}
	how := "start"
	if changed {
		how = "restart"
	}
	_, err := tuneRun("systemctl", how, name)
	return err
}

// dropSiteApp removes the service of a website. Its files stay.
func dropSiteApp(user string) {
	if !system.FileExists(siteAppFile(user)) {
		return
	}
	_, _ = tuneRun("systemctl", "disable", "--now", siteAppUnit(user))
	_ = os.Remove(siteAppFile(user))
	_ = os.RemoveAll(onServer(appRunDir + "/" + user))
	_, _ = tuneRun("systemctl", "daemon-reload")
}

// appAnswers waits until the app listens.
func appAnswers(port int, wait time.Duration) bool {
	for until := time.Now().Add(wait); ; time.Sleep(250 * time.Millisecond) {
		if c, err := net.DialTimeout("tcp", appAddress(port), time.Second); err == nil {
			c.Close()
			return true
		}
		if time.Now().After(until) {
			return false
		}
	}
}

// siteAppLog is the last that an app wrote, and what happened to it.
func siteAppLog(user string, lines int) string {
	out, _ := exec.Command("journalctl", "-u", siteAppUnit(user), "-n", strconv.Itoa(lines), "-o", "json", "--no-pager", "-q").Output()
	return appLogText(string(out))
}

func appLogText(journal string) string {
	out := []string{}
	for _, line := range strings.Split(journal, "\n") {
		var e struct {
			MESSAGE           json.RawMessage
			SYSLOG_IDENTIFIER string
			Time              string `json:"__REALTIME_TIMESTAMP"`
		}
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		text, raw := "", []int{}
		if json.Unmarshal(e.MESSAGE, &text) != nil && json.Unmarshal(e.MESSAGE, &raw) == nil {
			for _, c := range raw { // lines with colours come as numbers
				text += string([]byte{byte(c)})
			}
		}
		if e.SYSLOG_IDENTIFIER != "app" {
			if text = appEvent(text); text == "" {
				continue
			}
		}
		when, _ := strconv.ParseInt(e.Time, 10, 64)
		out = append(out, time.UnixMicro(when).Format("Jan 2 15:04:05  ")+system.Shorten(plainLog(text), 1000))
	}
	return strings.Join(out, "\n")
}

var exitRe = regexp.MustCompile(`Main process exited, code=(\w+), status=(\w+)`)

// appEvent says in plain words what systemd tells about an app.
func appEvent(text string) string {
	switch m := exitRe.FindStringSubmatch(text); {
	case strings.Contains(text, "killed by the OOM killer"):
		return "[hostQ] The app was ended, because it needed more memory than it may use."
	case strings.HasPrefix(text, "Started "):
		return "[hostQ] The app was started."
	case strings.HasPrefix(text, "Stopped "):
		return "[hostQ] The app was stopped."
	case m != nil && m[1] == "exited":
		return "[hostQ] The app ended by itself, with code " + m[2] + "."
	case m != nil:
		return "[hostQ] The app was ended."
	}
	return ""
}

// ---- Nginx --------------------------------------------------------------------------

const appNginxPath = "/etc/nginx/conf.d/hostq-apps.conf"

// appNginxConf lets pages that stay connected, such as chats, work through Nginx.
const appNginxConf = "# hostQ managed: for websites that are an app.\nmap $http_upgrade $hostq_connection { default upgrade; \"\" \"\"; }\n"

func ensureAppNginx() error {
	if readServer(appNginxPath) == appNginxConf {
		return nil
	}
	return system.WriteFileAtomic(onServer(appNginxPath), []byte(appNginxConf), 0644)
}

// passOn is the part of a website that sends everything to another program here.
func passOn(address string, app bool) string {
	return "    location / {\n" + passOnRules(address, app) + "    }\n"
}

func passOnRules(address string, app bool) string {
	conf := `        proxy_pass http://` + address + `;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
`
	if app {
		conf += `        proxy_set_header X-Forwarded-Host $host;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $hostq_connection;
        proxy_read_timeout 300s;
`
	}
	return conf
}

// ---- Turning an app on and off --------------------------------------------------------

// setSiteApp makes a website an app, changes how it runs, or with nil makes it an
// ordinary website again. The caller holds the configuration lock.
func (a *App) setSiteApp(site Site, app *SiteApp) error {
	m, ok := a.siteMetaOf(site.Domain)
	switch {
	case !ok:
		return errors.New("the website was not found")
	case app == nil && m.App == nil:
		return nil
	case app != nil && m.User == "":
		return errors.New("the website needs its own user first. Give it one on its page Web server")
	case app != nil && m.Locked:
		return errors.New("its code is locked. Unlock it first")
	case app != nil && a.siteBackend(m.Domain) == "apache":
		return errors.New("switch this website from Apache to Nginx first")
	}
	if app != nil && app.Port == 0 {
		port, err := a.freeAppPort()
		if err != nil {
			return err
		}
		app.Port = port
	}
	before := m
	m.App = app
	if app == nil && a.emptySitePHP() == noPHP {
		m.NoPHP = true
	}
	if app != nil {
		m.Cache, m.Smart, m.WebP = false, false, false // these work with PHP only
	}
	if err := a.applySite(m, a.hasCert(m.Domain), false); err != nil {
		if e := a.applySite(before, a.hasCert(m.Domain), false); e != nil {
			return fmt.Errorf("%v. The settings before did not come back either: %w", err, e)
		}
		return err
	}
	return nil
}

// endApp makes an ordinary website again. Nginx would then give the code of the app to
// everybody who asks for it, so that has to be gone first.
func (a *App) endApp(site Site) error {
	m, ok := a.siteMetaOf(site.Domain)
	if !ok || m.App == nil {
		return errors.New("this website is not an app")
	}
	starter := map[string]bool{}
	for name, text := range appStarters[m.App.Kind] {
		data, err := a.readSmall(filepath.Join(site.Root, name))
		starter[name] = err == nil && string(data) == text
	}
	for _, name := range []string{"package.json", "server.js", "node_modules", "requirements.txt", "app.py", "manage.py", ".venv"} {
		if system.PathTaken(filepath.Join(site.Root, name)) && !starter[name] {
			return fmt.Errorf("the folder of the website still has %s. Move the code of the app out of it first, because every visitor could read it", name)
		}
	}
	if err := siteuser.AsFileOwner(site.Root, func() {
		for name, ours := range starter {
			if ours {
				_ = os.Remove(filepath.Join(site.Root, name))
			}
		}
		if list, err := os.ReadDir(site.Root); err == nil && len(list) == 0 {
			_ = writeBlankSite(site.Root, site.Domain)
		}
	}); err != nil {
		return err
	}
	return a.setSiteApp(site, nil)
}

// appDefaults gives a new app its command, from what is in the folder.
func (a *App) appDefaults(site Site, r AppRuntime) SiteApp {
	app := SiteApp{Kind: r.Kind, Version: r.Version, MemMB: defaultAppMB(serverMemMB())}
	switch {
	case r.Kind == "node" && a.appPackage(site.Root).Scripts["start"] != "":
		// Without npm around it, an app takes about 40 MB less.
		if app.Start = strings.TrimSpace(a.appPackage(site.Root).Scripts["start"]); !plainCommand.MatchString(app.Start) {
			app.Start = "npm start"
		}
	case r.Kind == "node":
		app.Start = "node server.js"
	case system.PathTaken(filepath.Join(site.Root, "manage.py")):
		app.Start = "gunicorn --bind 127.0.0.1:$PORT PROJECT.wsgi"
	default:
		app.Start = "python3 app.py"
	}
	return app
}

// defaultAppMB leaves room for the database and Nginx.
func defaultAppMB(mem int) int {
	switch {
	case mem > 0 && mem < 1400:
		return 256
	case mem < 6000:
		return 512
	}
	return 1024
}

var appMemChoices = []int{128, 256, 512, 1024, 2048, 4096}

// appStarters are small apps, so that a new website shows something at once.
var appStarters = map[string]map[string]string{
	"node": {"server.js": `// A small app to start with. Replace it with your own.
// hostQ says in PORT where the app has to listen.
const http = require('http');

http.createServer((req, res) => {
  res.setHeader('Content-Type', 'text/html; charset=utf-8');
  res.end('<h1>It works</h1><p>This page comes from server.js, with Node.js ' + process.version + '.</p>');
}).listen(process.env.PORT, '127.0.0.1');
`, "package.json": "{\n  \"name\": \"my-app\",\n  \"version\": \"1.0.0\",\n  \"private\": true,\n  \"scripts\": {\n    \"start\": \"node server.js\"\n  }\n}\n"},
	"python": {"app.py": `# A small app to start with. Replace it with your own.
# hostQ says in PORT where the app has to listen.
import os
import platform
from wsgiref.simple_server import make_server


def app(environ, start_response):
    start_response("200 OK", [("Content-Type", "text/html; charset=utf-8")])
    page = "<h1>It works</h1><p>This page comes from app.py, with Python " + platform.python_version() + ".</p>"
    return [page.encode()]


if __name__ == "__main__":
    make_server("127.0.0.1", int(os.environ["PORT"]), app).serve_forever()
`, "requirements.txt": "# One package in each line, for example:\n# flask\n# gunicorn\n"},
}

// writeAppStarter fills a website that is still empty.
func writeAppStarter(root, kind string) error {
	var err error
	if e := siteuser.AsFileOwner(root, func() {
		for name, text := range appStarters[kind] {
			if err == nil {
				err = system.WriteFileAtomic(filepath.Join(root, name), []byte(text), 0644)
			}
		}
		if err == nil {
			_ = os.Remove(filepath.Join(root, "index.html"))
		}
	}); e != nil {
		return e
	}
	return err
}

// appsHere counts the apps, and the memory that they may use together.
func (a *App) appsHere() (count, mb int) {
	for _, m := range a.listSiteMeta() {
		if n := m.appMB(); n > 0 {
			count, mb = count+1, mb+n
		}
	}
	return count, mb
}

func (m SiteMeta) appMB() int {
	if m.App == nil || m.App.Stopped || m.Suspended {
		return 0
	}
	return m.App.MemMB
}

// packageID is its entry on the page Services.
func (s SiteApp) packageID() string {
	if s.Kind == "node" {
		return "node" + s.Version
	}
	return s.Kind
}

// readyApp is what has to be there before Nginx sends visitors to an app.
func (a *App) readyApp(m SiteMeta) error {
	if err := ensureAppNginx(); err != nil {
		return err
	}
	return a.runSiteApp(m, false)
}

// appPackages are folders that a list of packages can fill again. Backups leave them
// out: they are large, and .venv has links to the Python of this server.
var appPackages = map[string]string{"node_modules": "package.json", ".venv": "requirements.txt"}

// fileModeOf keeps the programs in the packages of an app runnable.
func fileModeOf(site Site) string {
	if site.App != "" {
		return "u=rwX,go=rX"
	}
	return "644"
}

// onlyForPHP are the forms that make no sense for an app.
func onlyForPHP(action string) bool {
	for _, p := range []string{"php-", "app-", "smart-", "pic-", "redis-", "wp-"} {
		if strings.HasPrefix(action, p) {
			return true
		}
	}
	return false
}

// TaskExample shows how a scheduled task starts a program of the website.
func (s Site) TaskExample() string {
	switch {
	case strings.HasPrefix(s.App, "Node.js "):
		return nodeBin(strings.TrimPrefix(s.App, "Node.js ")) + "/node htdocs/task.js"
	case s.App != "":
		return "htdocs/.venv/bin/python3 htdocs/task.py"
	case s.PHPVersion == "":
		return "/bin/sh htdocs/task.sh"
	}
	return "php" + s.PHPVersion + " htdocs/cron.php"
}
