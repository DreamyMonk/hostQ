package panel

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Apache for one website. A file .htaccess decides which PHP answers, and the shared
// Apache may talk to the PHP of every website. So a website with its own user gets an
// Apache of its own that works as that user: Linux keeps it away from the others.
//
// The first process is root, as usual: it opens the port and the logs, and answers no
// visitor. Only websites with their own user may use Apache. Those that an older hostQ
// switched are in the shared Apache (apache.go) until their settings are written again,
// and those without their own user until they get one.

func siteApacheUnit(user string) string { return "hostq-apache-" + user + ".service" }
func siteApacheFile(user string) string {
	return onServer("/etc/systemd/system/" + siteApacheUnit(user))
}
func siteApacheDir() string             { return onServer(distro.Here.ApacheDir + "/hostq-sites") }
func siteApacheConf(user string) string { return filepath.Join(siteApacheDir(), user+".conf") }
func siteApacheRun(user string) string  { return "/run/hostq-apache-" + user }

// siteApacheAddress is an address of this server that only this website's user has.
// Port 488 is below 1024, so no website can take the place of an Apache that stopped,
// and SELinux knows it as a port for websites.
func siteApacheAddress(uid int) (string, error) {
	if uid < 1 || uid >= 1<<22 {
		return "", fmt.Errorf("the number of the website's user (%d) is not valid", uid)
	}
	return fmt.Sprintf("127.%d.%d.%d:488", 64+uid>>16, uid>>8&255, uid&255), nil
}

var apacheListenRe = regexp.MustCompile(`(?m)^Listen (127\.[0-9.]+:[0-9]+)$`)

// apacheAddress is where Nginx finds the Apache of a website.
func apacheAddress(m SiteMeta) string {
	if m.User != "" {
		if data, err := os.ReadFile(siteApacheConf(m.User)); err == nil {
			if at := apacheListenRe.FindSubmatch(data); at != nil {
				return string(at[1])
			}
		}
	}
	return apacheBackendAddr
}

// siteApacheUsers lists the websites' users that have an Apache of their own.
func siteApacheUsers() (users []string) {
	found, _ := filepath.Glob(siteApacheConf("*"))
	for _, f := range found {
		users = append(users, strings.TrimSuffix(filepath.Base(f), ".conf"))
	}
	return users
}

// siteApacheModules has nothing that starts programs, or that asks other servers.
var siteApacheModules = strings.Fields(`mpm_event unixd systemd log_config logio version access_compat alias
	auth_basic auth_digest authn_core authn_file authz_core authz_groupfile authz_host authz_user autoindex deflate dir env
	expires filter headers mime negotiation proxy proxy_fcgi remoteip reqtimeout rewrite setenvif substitute`)

func siteApacheText(user, addr, modules, vhost string) string {
	load := ""
	for _, m := range siteApacheModules {
		if system.FileExists(onServer(modules + "/mod_" + m + ".so")) { // some are built in
			load += fmt.Sprintf("LoadModule %s_module %s/mod_%s.so\n", m, modules, m)
		}
	}
	return fmt.Sprintf(`# hostQ managed: the Apache of one website. Changes here are overwritten.
ServerRoot "%[1]s"
Define APACHE_LOG_DIR %[2]s
DefaultRuntimeDir "%[3]s"
PidFile "%[3]s/apache.pid"
Listen %[4]s
%[5]s
User %[6]s
Group %[6]s
ServerName localhost
ServerTokens Prod
TraceEnable Off
KeepAlive Off
Timeout 300

StartServers 1
ServerLimit 4
ThreadsPerChild 25
MinSpareThreads 5
MaxSpareThreads 35
MaxRequestWorkers 50
MaxConnectionsPerChild 2000

<Directory />
    Options FollowSymLinks
    AllowOverride None
    Require all denied
</Directory>
AccessFileName .htaccess
<FilesMatch "^\.ht">
    Require all denied
</FilesMatch>

TypesConfig /etc/mime.types
<IfModule mod_deflate.c>
    AddOutputFilterByType DEFLATE text/html text/plain text/css text/xml text/javascript application/javascript application/json application/xml application/rss+xml image/svg+xml
</IfModule>
LogFormat "%%a %%l %%u %%t \"%%r\" %%>s %%O \"%%{Referer}i\" \"%%{User-Agent}i\"" combined
ErrorLog ${APACHE_LOG_DIR}/error.log
LogLevel warn

%[7]s`, distro.Here.ApacheDir, distro.Here.ApacheLogs, siteApacheRun(user), addr, load, user, vhost)
}

// siteApacheService follows the shared Apache: the system reloads that one when it
// rotates the logs, and restarts it after a security update.
func siteApacheService(domain, user string) string {
	shared := distro.Here.Unit("apache2") + ".service"
	conf := distro.Here.ApacheDir + "/hostq-sites/" + user + ".conf"
	return fmt.Sprintf(`# hostQ managed: the Apache of %[1]s
[Unit]
Description=Apache of the website %[1]s (hostQ)
After=network.target %[3]s
PartOf=%[3]s
ReloadPropagatedFrom=%[3]s
StartLimitIntervalSec=0

[Service]
RuntimeDirectory=%[6]s
ExecStart=%[4]s -f %[5]s -DFOREGROUND
ExecReload=%[4]s -f %[5]s -k graceful
KillMode=mixed
KillSignal=SIGWINCH
TimeoutStopSec=10
Restart=always
RestartSec=1
MemoryMax=256M
OOMScoreAdjust=300
NoNewPrivileges=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectHome=yes
ProtectSystem=strict
ProtectKernelTunables=yes
ProtectControlGroups=yes
ReadWritePaths=%[7]s
CapabilityBoundingSet=CAP_NET_BIND_SERVICE CAP_SETUID CAP_SETGID CAP_KILL CAP_CHOWN CAP_DAC_READ_SEARCH

[Install]
WantedBy=multi-user.target %[3]s
`, domain, user, shared, distro.Here.ApacheProgram, conf, filepath.Base(siteApacheRun(user)), distro.Here.ApacheLogs)
}

// startSiteApache makes the Apache of a website, or gives it new settings. What
// worked before comes back if Apache refuses them.
func (a *App) startSiteApache(m SiteMeta, vhost func(addr string) string) error {
	owner, ok := siteuser.LookupRunner(m.User)
	if !ok {
		return siteuser.ErrNoWebUser
	}
	addr, err := siteApacheAddress(owner.UID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(siteApacheDir(), 0755); err != nil {
		return err
	}
	_ = os.MkdirAll(siteApacheRun(m.User), 0755) // the test looks for it
	conf, unitFile := siteApacheConf(m.User), siteApacheFile(m.User)
	oldConf, confErr := os.ReadFile(conf)
	oldUnit, _ := os.ReadFile(unitFile)
	text := siteApacheText(m.phpUser(), addr, distro.Here.ApacheModules, vhost(addr))
	text = strings.ReplaceAll(text, siteApacheRun(m.phpUser()), siteApacheRun(m.User))
	service := siteApacheService(m.Domain, m.User)
	unit := siteApacheUnit(m.User)
	if string(oldConf) == text && string(oldUnit) == service && unitActive(unit) {
		return nil
	}
	undo := func() {
		if confErr != nil {
			dropSiteApache(m.Domain)
			return
		}
		_ = system.WriteFileAtomic(conf, oldConf, 0644)
		_ = exec.Command("systemctl", "restart", unit).Run()
	}
	if err := system.WriteFileAtomic(conf, []byte(text), 0644); err != nil {
		return err
	}
	if out, err := exec.Command(distro.Here.ApacheProgram, "-t", "-f", conf).CombinedOutput(); err != nil {
		undo()
		return fmt.Errorf("apache config invalid: %s", system.Tail(string(out), 300))
	}
	how := "reload"
	if string(oldUnit) != service || !unitActive(unit) {
		how = "restart"
		if err := system.WriteFileAtomic(unitFile, []byte(service), 0644); err != nil {
			undo()
			return err
		}
		_ = exec.Command("systemctl", "daemon-reload").Run()
		_ = exec.Command("systemctl", "enable", unit).Run()
	}
	if out, err := exec.Command("systemctl", how, unit).CombinedOutput(); err != nil {
		undo()
		return system.CommandError(out, err)
	}
	if !answersAt(addr, 8*time.Second) {
		undo()
		return errors.New("Apache did not start for this website. Look at: journalctl -u " + unit)
	}
	return nil
}

func answersAt(addr string, wait time.Duration) bool {
	for end := time.Now().Add(wait); ; time.Sleep(50 * time.Millisecond) {
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			_ = c.Close()
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

// dropSiteApache removes the Apache of a website. It does nothing without one.
func dropSiteApache(domain string) {
	user := siteuser.Name(domain)
	if system.FileExists(siteApacheFile(user)) {
		_ = exec.Command("systemctl", "disable", "--now", siteApacheUnit(user)).Run()
		_ = os.Remove(siteApacheFile(user))
		_ = exec.Command("systemctl", "daemon-reload").Run()
	}
	_ = os.Remove(siteApacheConf(user))
	sockets, _ := filepath.Glob(phpSocket("*", user))
	for _, s := range sockets {
		giveSocket(s, distro.Here.WebUser)
	}
}

// tidyApache removes the Apache that Nginx does not ask any more, after a website got
// its own user or gave it back.
func (a *App) tidyApache(m SiteMeta) {
	if a.siteBackend(m.Domain) != "apache" {
		return
	}
	if apacheAddress(m) == apacheBackendAddr {
		dropSiteApache(m.Domain)
	} else if system.FileExists(sharedApacheFile(m.Domain)) {
		dropSharedApache(m.Domain)
	}
}

// socketFor lets the website's own Apache reach its PHP. Nginx may in any case, by the
// group. PHP gives new sockets this owner, but keeps an old one as it is.
func (a *App) socketFor(m SiteMeta) {
	if a.siteBackend(m.Domain) == "apache" {
		giveSocket(phpSocket(m.PHPVersion, m.User), m.phpUser())
	} else if !system.FileExists(siteApacheConf(m.User)) { // it still answers until Nginx took over
		giveSocket(phpSocket(m.PHPVersion, m.User), distro.Here.WebUser)
	}
}

func giveSocket(path, owner string) {
	run, ok := siteuser.LookupRunner(owner)
	if !ok {
		return
	}
	if err := os.Lchown(path, run.UID, -1); err != nil && !os.IsNotExist(err) {
		log.Printf("the PHP socket %s: %v", path, err)
	}
}
