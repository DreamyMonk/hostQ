package panel

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Server Doctor looks after the server itself, as Site Doctor does for one
// website. Once a minute it looks whether the web server, PHP and the database
// are running, and repairs what it safely can: Ubuntu, for one, leaves Nginx off
// after a crash, and every website with it.
//
// It never changes the files or databases of a website, the firewall, or a
// service that somebody stopped or turned off on purpose. Everything it does is
// in the list on its page and in the activity log. It sends
// nothing itself. alerts.go does, if somebody sets that up.

const (
	healTries   = 3  // failed attempts in an hour, then it needs a person
	healRepairs = 10 // successful ones: what fails that often is not repaired
	healKeep    = 50 // entries of the list
	diskFull    = 95 // percent, from here on it clears files nobody misses
	diskHigh    = 88
	certLate    = 20 // days: Let's Encrypt renews 30 days before the end
)

// Repair is one entry of the list.
type Repair struct {
	When time.Time `json:"when"`
	What string    `json:"what"`
	OK   bool      `json:"ok"`
	Note string    `json:"note,omitempty"`
}

// The three ways to use it. "auto" repairs by itself, "ask" looks and waits for
// somebody to press Repair, "off" does not look.
const healAuto, healAsk, healOff = "auto", "ask", "off"

type healState struct {
	Mode string   `json:"mode"`
	List []Repair `json:"list,omitempty"`
}

// healer remembers what happened since the panel started.
type healer struct {
	mu      sync.Mutex // one look at a time
	file    sync.Mutex // the list
	busy    int32
	tried   map[string][]time.Time
	fixed   map[string][]time.Time
	silent  time.Time // since when Nginx is running but does not answer
	db      time.Time // the same for the database
	minutes int
	report  atomic.Value // DoctorReport
}

var healing = healer{tried: map[string][]time.Time{}, fixed: map[string][]time.Time{}}

func (a *App) healPath() string { return filepath.Join(a.cfg.DataDir, "server-doctor.json") }

func (a *App) loadHeal() (s healState) {
	if data, err := os.ReadFile(a.healPath()); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	if s.Mode != healAsk && s.Mode != healOff {
		s.Mode = healAuto
	}
	return s
}

func (a *App) saveHeal(change func(*healState)) error {
	healing.file.Lock()
	defer healing.file.Unlock()
	s := a.loadHeal()
	change(&s)
	if len(s.List) > healKeep {
		s.List = s.List[:healKeep]
	}
	data, _ := json.MarshalIndent(s, "", " ")
	return system.WriteFileAtomic(a.healPath(), data, 0600)
}

// ---- Services ----------------------------------------------------------------

type unitState struct{ Name, Load, Active, Result, File string }

// watchedUnits are the services that hostQ manages, and those it needs.
func watchedUnits() []string {
	units := []string{distro.Here.Unit("cron"), "fail2ban"}
	for _, d := range managedPackages() {
		if d.Service != "" {
			units = append(units, d.Service)
		}
	}
	for _, user := range siteApacheUsers() {
		units = append(units, strings.TrimSuffix(siteApacheUnit(user), ".service"))
	}
	return units
}

// unitDetails asks systemd about all of them at once.
func unitDetails(units []string) map[string]unitState {
	out, _ := tuneRun("systemctl", append([]string{"show", "-p", "Id,LoadState,ActiveState,Result,UnitFileState"}, units...)...)
	found := map[string]unitState{}
	for i, block := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n\n") {
		if i >= len(units) {
			break
		}
		u := unitState{Name: units[i]}
		for _, line := range strings.Split(block, "\n") {
			kv := strings.SplitN(line, "=", 2)
			if len(kv) != 2 {
				continue
			}
			switch v := strings.TrimSpace(kv[1]); kv[0] {
			case "LoadState":
				u.Load = v
			case "ActiveState":
				u.Active = v
			case "Result":
				u.Result = v
			case "UnitFileState":
				u.File = v
			}
		}
		found[u.Name] = u
	}
	return found
}

// wanted: it belongs to this server and starts with it.
func (u unitState) wanted() bool {
	return u.Load == "loaded" && strings.HasPrefix(u.File, "enabled")
}

func (u unitState) failed() bool { return u.wanted() && u.Active == "failed" }

// why says in plain words what systemd knows.
func (u unitState) why() string {
	switch u.Result {
	case "oom-kill":
		return "The memory of the server ran out."
	case "signal", "core-dump":
		return "It crashed."
	case "timeout", "watchdog":
		return "It did not answer in time."
	case "start-limit-hit":
		return "It stopped several times in a row."
	}
	return "It ended with an error."
}

func unitName(service string) string {
	for _, d := range managedPackages() {
		if d.Service == service {
			return strings.TrimSuffix(d.Name, " (hybrid backend)")
		}
	}
	if user := strings.TrimPrefix(service, "hostq-apache-"); user != service {
		data, _ := os.ReadFile(siteApacheConf(user))
		return "Apache of " + system.FirstMatch(string(data), `hostQ managed - (\S+)`)
	}
	return map[string]string{distro.Here.Unit("cron"): "The scheduler", "fail2ban": "Fail2ban"}[service]
}

// recent drops what is older than an hour.
func recent(list []time.Time, now time.Time) []time.Time {
	for len(list) > 0 && now.Sub(list[0]) > time.Hour {
		list = list[1:]
	}
	return list
}

// may reports whether another attempt makes sense.
func (h *healer) may(what string, now time.Time) bool {
	h.tried[what], h.fixed[what] = recent(h.tried[what], now), recent(h.fixed[what], now)
	return len(h.tried[what]) < healTries && len(h.fixed[what]) < healRepairs
}

// repair runs one repair, unless it has failed too often, and writes it down.
func (a *App) repair(what, title string, now time.Time, fn func() (note string, err error)) bool {
	if !healing.may(what, now) {
		return false
	}
	note, err := fn()
	r := Repair{When: now, What: title, OK: err == nil, Note: note}
	if err != nil {
		healing.tried[what] = append(healing.tried[what], now)
		r.Note = strings.TrimSpace(note + " " + system.Shorten(secretRe.ReplaceAllString(err.Error(), "${1}[hidden]"), 400))
		if n := len(healing.tried[what]); n == healTries {
			r.Note += fmt.Sprintf(" This was attempt %d, so it now waits up to an hour.", n)
		}
	} else {
		healing.fixed[what] = append(healing.fixed[what], now)
	}
	if err := a.saveHeal(func(s *healState) { s.List = append([]Repair{r}, s.List...) }); err != nil {
		log.Printf("server doctor: %v", err)
	}
	status := "success"
	if !r.OK {
		status = "failure"
	}
	a.audit("server.repair", status, title)
	log.Printf("server doctor: %s: %s %s", title, status, r.Note)
	a.cache.invalidate("services", "php")
	return r.OK
}

// startUnit starts a service again and looks whether it stays.
func (a *App) startUnit(unit string) error {
	_, _ = tuneRun("systemctl", "reset-failed", unit)
	if _, err := tuneRun("systemctl", "restart", unit); err != nil {
		return err
	}
	time.Sleep(2 * tuneWait)
	if !unitActive(unit) {
		return fmt.Errorf("%s started and stopped again", unitName(unit))
	}
	return nil
}

func (a *App) healUnit(u unitState) (string, error) {
	note := u.why()
	if u.Name == "nginx" {
		extra, err := a.healNginxConfig()
		if note = strings.TrimSpace(note + " " + extra); err != nil {
			return note, err
		}
	} else if err := testServiceConfig(u.Name); err != nil {
		return note, err
	}
	return note, a.startUnit(u.Name)
}

// PHP and the database are started again by the system within seconds after a
// crash. Nginx is not, in Ubuntu and Debian. After three attempts the system
// gives up, and healNginxConfig looks for the reason.
const nginxAgain = `# Written by hostQ (Server Doctor > Automatic). Start Nginx again after a crash.
[Unit]
StartLimitIntervalSec=60
StartLimitBurst=3

[Service]
Restart=on-failure
RestartSec=2
`

// nginxStartsAgain follows the mode: only Automatic repairs without asking.
func nginxStartsAgain(mode string) {
	path := onServer("/etc/systemd/system/nginx.service.d/hostq-restart.conf")
	now, err := os.ReadFile(path)
	if wanted := mode == healAuto && nginxHere(); wanted == (err == nil && string(now) == nginxAgain) || !wanted && err != nil {
		return
	} else if !wanted {
		err = os.Remove(path)
	} else if err = os.MkdirAll(filepath.Dir(path), 0755); err == nil {
		err = system.WriteFileAtomic(path, []byte(nginxAgain), 0644)
	}
	if err == nil {
		_, err = tuneRun("systemctl", "daemon-reload")
	}
	if err != nil {
		log.Printf("server doctor: %v", err)
	}
}

// ---- The settings of Nginx --------------------------------------------------

var nginxFileRe = regexp.MustCompile(`in ((?:[A-Za-z]:)?/[^\s:]+):\d+`)

// brokenSite finds the website whose settings Nginx complains about.
func (a *App) brokenSite(test string) (domain string) {
	for _, m := range nginxFileRe.FindAllStringSubmatch(test, -1) {
		if name := filepath.Base(m[1]); domainRe.MatchString(name) && system.FileExists(filepath.Join(a.cfg.NginxSitesDir, name)) &&
			(strings.HasPrefix(m[1], filepath.ToSlash(a.cfg.NginxSitesDir)+"/") || strings.HasPrefix(m[1], filepath.ToSlash(filepath.Dir(a.enabledLinkPath("x")))+"/")) {
			return name
		}
	}
	return ""
}

// healNginxConfig makes the settings of Nginx valid again. One mistake in the
// settings of one website keeps all of them offline. It puts back the last
// version that worked and keeps the other one, so that no work is lost.
func (a *App) healNginxConfig() (note string, err error) {
	a.withConfigLock(func() {
		if _, err = tuneRun("nginx", "-t"); err == nil {
			return
		}
		fixable, _ := a.scanBrokenConfigs()
		if done := a.restoreConfigs(fixable); len(done) > 0 {
			note = "Put back the lost settings of " + strings.Join(done, ", ") + "."
		}
		for i := 0; i < 5; i++ {
			if _, err = tuneRun("nginx", "-t"); err == nil {
				return
			}
			domain := a.brokenSite(err.Error())
			live := filepath.Join(a.cfg.NginxSitesDir, domain)
			now, readErr := os.ReadFile(live)
			good, goodErr := os.ReadFile(filepath.Join(a.nginxConfBackupDir(), domain))
			if domain == "" || readErr != nil || goodErr != nil || isBlankConf(good) || string(now) == string(good) {
				return // not a website, or nothing better to offer
			}
			keep := filepath.Join(a.cfg.DataDir, "broken-settings", domain+"-"+time.Now().Format("20060102-150405"))
			if e := os.MkdirAll(filepath.Dir(keep), 0700); e != nil {
				return
			}
			if e := system.WriteFileAtomic(keep, now, 0600); e != nil {
				return
			}
			before := err
			if len(a.restoreConfigs([]string{domain})) == 0 {
				return
			}
			if _, e := tuneRun("nginx", "-t"); e != nil && a.brokenSite(e.Error()) == domain {
				_ = system.WriteFileAtomic(live, now, confMode) // the old one is no better
				err = before
				return
			}
			note = strings.TrimSpace(note + " The settings of " + domain + " had a mistake. The last version that worked is back, and yours is kept in " + keep + ".")
		}
	})
	return note, err
}

// ---- Folders and disk space ---------------------------------------------------

type needFolder struct {
	path, owner string
	mode        uint32
	always      bool // also put the rights back when the folder is there
}

// needFolders are folders without which something does not start. A clean-up
// that went too far takes them away.
var needFolders = []needFolder{
	{path: "/tmp", owner: "root:root", mode: 01777, always: true},
	{path: "/var/tmp", owner: "root:root", mode: 01777, always: true},
	{path: "/run/php", owner: "root:root", mode: 0755},
	{path: "/var/log/nginx", owner: "root:adm", mode: 0755},
	{path: "/var/cache/nginx", owner: "root:root", mode: 0755},
	{path: "/var/cache/nginx/hostq-fastcgi", owner: distro.Here.WebUser + ":" + distro.Here.WebUser, mode: 0755},
	{path: "/var/cache/nginx/hostq-static", owner: distro.Here.WebUser + ":root", mode: 0700},
}

func (f needFolder) missing() bool {
	info, err := os.Lstat(onServer(f.path))
	if os.IsNotExist(err) {
		_, err = os.Stat(filepath.Dir(onServer(f.path)))
		return err == nil && (strings.HasPrefix(f.path, "/tmp") || strings.HasPrefix(f.path, "/var/tmp") || nginxHere() && (f.path != "/run/php" || len(fpmVersions()) > 0))
	}
	return err == nil && f.always && info.IsDir() && !rightsOpen(info.Mode())
}

func rightsOpen(m os.FileMode) bool { return m.Perm() == 0777 && m&os.ModeSticky != 0 }

func nginxHere() bool { return system.FileExists(onServer("/etc/nginx/nginx.conf")) }

func (f needFolder) put() error {
	if err := os.MkdirAll(onServer(f.path), 0755); err != nil {
		return err
	}
	if _, err := tuneRun("chown", f.owner, onServer(f.path)); err != nil {
		return err
	}
	distro.Relabel(onServer(f.path))
	if _, err := tuneRun("chmod", fmt.Sprintf("%o", f.mode), onServer(f.path)); err != nil {
		return err
	}
	if f.missing() {
		return fmt.Errorf("the folder is still not as it should be")
	}
	return nil
}

// diskNow finds the fullest of the disks that websites need. where is "" for the disk
// of the system.
var diskNow = func(webRoot string) (percent int, where string) {
	system := uint64(0)
	for _, dir := range []string{"/", webRoot, "/var/lib/mysql", siteBackupDir} {
		used, total, ok := diskUsage(dir)
		if !ok || total == 0 || dir != "/" && total == system {
			continue
		}
		if dir == "/" {
			system, percent = total, int(used*100/total)
		} else if p := int(used * 100 / total); p > percent {
			percent, where = p, dir
		}
	}
	return percent, where
}

// clearDisk removes only what is made again by itself. Old log files stay: they
// may be needed to find out what filled the disk. Their button is on the page.
func clearDisk() (string, error) {
	var freed int64
	for _, item := range cleanable() {
		if item.Log {
			continue
		}
		if err := item.clean(); err != nil {
			return "", err
		}
		freed += item.Size
	}
	if freed == 0 {
		return "", fmt.Errorf("there was nothing left that could go without a loss")
	}
	return "Freed about " + humanSize(freed) + ".", nil
}

// ---- PHP of the websites ------------------------------------------------------

// lostSockets finds the PHP versions that run, but whose websites cannot reach
// them because the file for the connection is gone. Apache uses the same one.
func (a *App) lostSockets(units map[string]unitState) map[string][]string {
	lost := map[string][]string{}
	for _, m := range a.listSiteMeta() {
		if m.Suspended || !phpVersionRe.MatchString(m.php()) || units[distro.Here.PHPUnit(m.PHPVersion)].Active != "active" {
			continue
		}
		if !system.PathTaken(onServer(phpSocket(m.PHPVersion, m.User))) {
			lost[m.PHPVersion] = append(lost[m.PHPVersion], m.Domain)
		}
	}
	return lost
}

func (a *App) healSockets(version string, domains []string) (note string, err error) {
	note = "Reached again: " + strings.Join(domains, ", ") + "."
	a.withConfigLock(func() {
		for _, d := range domains {
			// It also writes the settings of PHP for this website if they are gone.
			if m, ok := a.loadSiteMeta(d); ok && m.User != "" {
				if e := a.ensurePool(m); e != nil {
					log.Printf("server doctor: PHP of %s: %v", d, e)
				}
			}
		}
		for _, d := range domains {
			if m, ok := a.loadSiteMeta(d); ok && !system.PathTaken(onServer(phpSocket(version, m.User))) {
				unit := distro.Here.PHPUnit(version)
				if err = testServiceConfig(unit); err == nil {
					err = a.startUnit(unit)
				}
				if err == nil && !system.PathTaken(onServer(phpSocket(version, m.User))) {
					err = fmt.Errorf("PHP started, but %s still cannot reach it", d)
				}
				return
			}
		}
	})
	return note, err
}

// ---- Certificates ---------------------------------------------------------------

// lateCertificates lists those of Let's Encrypt that should be new already.
func lateCertificates(now time.Time) (names []string) {
	files, _ := filepath.Glob(onServer("/etc/letsencrypt/live/*/cert.pem"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		block, _ := pem.Decode(data)
		if block == nil {
			continue
		}
		if c, err := x509.ParseCertificate(block.Bytes); err == nil && c.NotAfter.Sub(now) < certLate*24*time.Hour {
			names = append(names, filepath.Base(filepath.Dir(f)))
		}
	}
	return names
}

// ---- One look at the server -------------------------------------------------------

// repairsWait: an update or an installation stops services on purpose.
func (a *App) repairsWait() string {
	stackJob.mu.Lock()
	busy := stackJob.running
	stackJob.mu.Unlock()
	switch {
	case a.updateState().Running():
		return "hostQ is being updated"
	case busy, dpkgBusy():
		return "software is being installed or updated"
	}
	return ""
}

// waitedSince is when an installation was first seen that still runs. One that hangs
// would otherwise keep every warning back.
var waitedSince struct {
	mu   sync.Mutex
	what string
	when time.Time
}

const installHangs = time.Hour

// changing is like repairsWait, but forgets an installation that no longer moves.
func (a *App) changing(now time.Time) string {
	why := a.repairsWait()
	waitedSince.mu.Lock()
	defer waitedSince.mu.Unlock()
	if why != waitedSince.what {
		waitedSince.what, waitedSince.when = why, now
	}
	if why != "" && now.Sub(waitedSince.when) >= installHangs {
		return ""
	}
	return why
}

// A permission says which repairs may be done now.
type permission func(what string) bool

func repairAll(string) bool     { return true }
func repairNothing(string) bool { return false }

// askTo is the button that gives the permission for one repair.
func askTo(what string) []DoctorFix {
	return []DoctorFix{{Action: "repair", Value: what, Label: "Repair", Primary: true}}
}

// checkServer looks at everything and repairs what it may and safely can.
// thorough adds the questions that take longer.
func (a *App) checkServer(may permission, thorough bool, now time.Time) DoctorReport {
	healing.mu.Lock()
	defer healing.mu.Unlock()
	r := DoctorReport{When: now}
	add := func(c DoctorCheck) { r.Checks = append(r.Checks, c) }
	good := func(title string) { add(DoctorCheck{Level: "ok", Title: title}) }
	if why := a.repairsWait(); why != "" {
		if a.changing(now) != "" {
			add(DoctorCheck{Level: "info", Title: "Waiting", Text: "Nothing is repaired while " + why + "."})
		} else {
			add(DoctorCheck{Level: "warn", Title: "An installation does not finish", Text: "For more than an hour, " + why + ". Until it ends, hostQ repairs nothing. Perhaps it waits for an answer: look at the running programs apt, dpkg or dnf in the terminal.", Tell: "installation"})
		}
		may = repairNothing
	}
	start := func(unit, label string) []DoctorFix {
		return []DoctorFix{{Action: "start", Value: unit, Label: label, Primary: true}}
	}

	// A full disk stops the database and everything else, so it comes first.
	disk, where := diskNow(a.cfg.WebRoot)
	if disk >= diskFull && where == "" && may("disk") && a.repair("disk", "Cleared disk space", now, clearDisk) {
		disk, where = diskNow(a.cfg.WebRoot)
	}
	theDisk := "The disk"
	if where != "" {
		theDisk = "The disk with " + where
	}
	switch {
	case disk >= diskFull:
		add(DoctorCheck{Level: "bad", Title: fmt.Sprintf("%s is %d%% full", theDisk, disk), Text: "The database and WordPress stop working when no space is left. Delete old backups or files, or get a larger disk.",
			Tell: "disk", Fixes: []DoctorFix{{Action: "clean", Label: "Remove old logs and leftovers", Primary: true}, {Link: "/sites", Label: "See the largest websites"}}})
	case disk >= diskHigh:
		add(DoctorCheck{Level: "warn", Title: fmt.Sprintf("%s is %d%% full", theDisk, disk), Text: "There is still room, but not much.",
			Tell: "disk", Fixes: []DoctorFix{{Action: "clean", Label: "Remove old logs and leftovers"}}})
	default:
		good("Enough disk space")
	}

	lostFolders := []string{}
	for _, f := range needFolders {
		f := f
		if !f.missing() {
			continue
		}
		if !may("folders") || !a.repair("folder "+f.path, "Put back the folder "+f.path, now, func() (string, error) { return "", f.put() }) {
			lostFolders = append(lostFolders, f.path)
		}
	}
	if len(lostFolders) > 0 {
		add(DoctorCheck{Level: "bad", Title: "Folders of the system are missing or closed", Text: "Without them, the web server or PHP does not start.", Detail: strings.Join(lostFolders, "\n"),
			Tell: "folders", Fixes: askTo("folders")})
	}

	units := unitDetails(watchedUnits())
	running := 0
	for _, name := range watchedUnits() {
		u := units[name]
		title := unitName(name)
		switch {
		case u.failed():
			if may(name) && a.repair(name, "Started "+title+" again", now, func() (string, error) { return a.healUnit(u) }) {
				u.Active, units[name] = "active", unitState{Name: name, Load: u.Load, Active: "active", File: u.File}
				running++
				continue
			}
			c := DoctorCheck{Level: "bad", Title: title + " has stopped", Text: u.why() + " " + stoppedMeans(name), Tell: "service " + name, Fixes: askTo(name)}
			if err := testServiceConfig(name); err != nil {
				c.Detail = err.Error()
			}
			add(c)
		case u.wanted() && u.Active == "inactive":
			add(DoctorCheck{Level: "warn", Title: title + " is stopped", Text: "Somebody stopped it, so it is left alone. " + stoppedMeans(name), Fixes: start(name, "Start it")})
		case u.wanted():
			running++
		}
	}
	if running > 0 {
		good(fmt.Sprintf("%d services are running", running))
	}

	a.checkAnswers(&r, units, may, now)

	for version, domains := range a.lostSockets(units) {
		version, domains := version, domains
		if may("socket "+version) && a.repair("socket "+version, "Connected websites with PHP "+version+" again", now, func() (string, error) { return a.healSockets(version, domains) }) {
			continue
		}
		add(DoctorCheck{Level: "bad", Title: "Websites cannot reach PHP " + version, Text: "Visitors see \"502 Bad Gateway\".", Detail: strings.Join(domains, "\n"),
			Tell: "socket " + version, Fixes: askTo("socket " + version)})
	}

	if thorough {
		a.checkSlowly(&r, units, may, now)
	} else if last, ok := healing.report.Load().(DoctorReport); ok {
		for _, c := range last.Checks { // what only a thorough look finds
			if c.Server {
				add(c)
			}
		}
	}
	healing.report.Store(r)
	return r
}

func stoppedMeans(unit string) string {
	switch {
	case unit == "nginx":
		return "No website can be opened."
	case unit == "mariadb":
		return "WordPress shows \"Error establishing a database connection\"."
	case strings.HasPrefix(unit, "php"):
		return "Websites that use it show \"502 Bad Gateway\"."
	case strings.HasPrefix(unit, "hostq-apache-"):
		return "One website that uses Apache cannot be opened."
	case unit == distro.Here.Unit("apache2"):
		return "Websites that use Apache cannot be opened."
	case unit == distro.Here.Unit("cron"):
		return "Backups and scheduled tasks do not run."
	case unit == "fail2ban":
		return "Password guessing over SSH is no longer stopped."
	}
	return ""
}

// silentFor is how long a service may be silent. Under heavy load it is slow
// without being broken.
const silentFor = 110 * time.Second

func tooLong(since *time.Time, now time.Time) bool {
	if since.IsZero() {
		*since = now
	}
	return now.Sub(*since) >= silentFor
}

// webAnswers is false only if a server takes the connection and then says
// nothing. Closing the connection is an answer too: some people want that for
// visitors who ask for no known website.
var webAnswers = func() bool { return answersWithin("http://127.0.0.1:80/", 10*time.Second) }

func answersWithin(address string, wait time.Duration) bool {
	client := &http.Client{Timeout: wait, Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(address)
	if err != nil {
		var slow net.Error
		return !(errors.As(err, &slow) && slow.Timeout())
	}
	_ = resp.Body.Close()
	return true
}

// checkAnswers finds a service that runs but does not react.
func (a *App) checkAnswers(r *DoctorReport, units map[string]unitState, may permission, now time.Time) {
	add := func(c DoctorCheck) { r.Checks = append(r.Checks, c) }
	if units["nginx"].Active != "active" || webAnswers() {
		healing.silent = time.Time{}
	} else if tooLong(&healing.silent, now) {
		if may("nginx answers") && a.repair("nginx answers", "Restarted Nginx, which did not answer", now, func() (string, error) {
			note, err := a.healNginxConfig()
			if err == nil {
				err = a.startUnit("nginx")
			}
			return note, err
		}) {
			healing.silent = time.Time{}
		} else {
			add(DoctorCheck{Level: "bad", Title: "Nginx is running but does not answer", Text: "No website can be opened.", Tell: "nginx answers", Fixes: askTo("nginx answers")})
		}
	}
	if units["mariadb"].Active != "active" {
		healing.db = time.Time{}
	} else if _, err := tuneRun(mysqlBin(), "--connect-timeout=10", "-N", "-B", "-e", "SELECT 1"); err == nil {
		healing.db = time.Time{}
	} else if tooLong(&healing.db, now) {
		// It may be in the middle of long work, and a restart would undo that.
		add(DoctorCheck{Level: "bad", Title: "The database is running but does not answer", Text: "It may be working on something large. If this does not end, restart it.", Detail: system.Shorten(err.Error(), 400),
			Tell: "mariadb answers", Fixes: []DoctorFix{{Action: "start", Value: "mariadb", Label: "Restart the database", Confirm: "Restart the database? Websites cannot use it for some seconds, and work that is still running is undone."}}})
	}
}

// checkSlowly asks what costs more time. Its answers are kept until next time.
func (a *App) checkSlowly(r *DoctorReport, units map[string]unitState, may permission, now time.Time) {
	add := func(c DoctorCheck) { c.Server = true; r.Checks = append(r.Checks, c) }
	good := func(title string) { add(DoctorCheck{Level: "ok", Title: title}) }
	if units["nginx"].Active == "active" {
		if _, err := tuneRun("nginx", "-t"); err != nil {
			c := DoctorCheck{Level: "bad", Title: "The settings of Nginx have a mistake", Text: "Websites stay online with the old settings. After a restart of the server they would be offline.", Tell: "nginx settings", Detail: system.Shorten(err.Error(), 600)}
			if a.brokenSite(err.Error()) != "" {
				c.Fixes = []DoctorFix{{Action: "nginx", Label: "Use the last working settings", Primary: true, Confirm: "Put back the last settings that worked? Yours are kept in a file, and you see its name afterwards."}}
			}
			add(c)
		} else {
			good("The settings of Nginx are valid")
		}
	}
	if late := lateCertificates(now); len(late) > 0 {
		timer := unitDetails([]string{distro.Here.Unit("certbot.timer")})[distro.Here.Unit("certbot.timer")]
		if timer.Load == "loaded" && timer.Active != "active" && may("certbot") {
			if a.repair("certbot", "Turned on the renewal of certificates", now, func() (string, error) {
				_, err := tuneRun("systemctl", "enable", "--now", distro.Here.Unit("certbot.timer"))
				return "It was off, and a certificate ends soon.", err
			}) {
				late = nil
			}
		}
		if len(late) > 0 {
			add(DoctorCheck{Level: "warn", Title: "Certificates were not renewed", Text: "Browsers will warn your visitors. Usually the domain no longer points to this server.", Tell: "certificates", Detail: strings.Join(late, "\n"), Fixes: []DoctorFix{{Link: "/ssl", Label: "Open Certificates", Primary: true}}})
		}
	} else {
		good("No certificate is about to end")
	}
	if swapMissing() {
		add(DoctorCheck{Level: "warn", Title: "There is no swap", Text: "When the memory runs out, the system ends a program, often the database.", Fixes: []DoctorFix{{Link: "/monitoring", Label: "Add swap"}}})
	} else {
		good("Swap is there for short peaks")
	}
	if out, err := tuneRun("dpkg", "--audit"); err == nil && out != "" && !dpkgBusy() {
		add(DoctorCheck{Level: "warn", Title: "An installation stopped halfway", Text: "Security updates do not work until it is finished.", Detail: system.Shorten(out, 600),
			Fixes: []DoctorFix{{Action: "dpkg", Label: "Finish it", Primary: true, Confirm: "Finish the installation that stopped? This can restart services for some seconds."}}})
	}
	if out, err := tuneRun("timedatectl", "show"); err == nil && strings.Contains(out, "NTPSynchronized=no") && strings.Contains(out, "CanNTP=yes") && strings.Contains(out, "NTP=no\n") {
		add(DoctorCheck{Level: "warn", Title: "The clock is not checked", Text: "With a wrong time, codes of two-step login and certificates fail.", Fixes: []DoctorFix{{Action: "clock", Label: "Set the clock from the internet"}}})
	}
	if out, err := tuneRun("journalctl", "-k", "--since", "-24h", "--no-pager", "-o", "cat", "-g", "Out of memory: Killed process", "-n", "20"); err == nil {
		if n := strings.Count(out, "Killed process"); n > 0 {
			add(DoctorCheck{Level: "warn", Title: "The memory ran out in the last 24 hours", Text: "The system had to end programs. Tuning divides the memory better; if it happens often, the server is too small.", Tell: "memory", Detail: system.Shorten(out, 600), Fixes: []DoctorFix{{Link: "/performance", Label: "Open Performance"}}})
		}
	}
}

// watchServer is called once a minute.
func (a *App) watchServer(now time.Time) {
	if !atomic.CompareAndSwapInt32(&healing.busy, 0, 1) {
		return // the last look is not over
	}
	defer atomic.StoreInt32(&healing.busy, 0)
	defer func() {
		if p := recover(); p != nil {
			noteCrash("Server Doctor", p)
		}
	}()
	if _, err := exec.LookPath("systemctl"); err == nil {
		a.checkIfOn(now)
	}
}

func (a *App) checkIfOn(now time.Time) {
	mode := a.loadHeal().Mode
	nginxStartsAgain(mode)
	if mode == healOff {
		healing.minutes = 0
		healing.report.Store(DoctorReport{})
		return
	}
	may := permission(repairAll)
	if mode == healAsk {
		may = repairNothing
	}
	healing.minutes++
	a.checkServer(may, healing.minutes%15 == 1, now)
}

// ---- The page -----------------------------------------------------------------------

func (a *App) serverDoctor(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		msg, err := a.serverDoctorAction(r.FormValue("action"), r.FormValue("value"))
		status := "success"
		if err != nil {
			status, msg = "failure", "Failed: "+err.Error()
			w.Header().Set(resultHeader, "failed")
		}
		if action := r.FormValue("action"); action != "check" {
			a.audit("server-doctor."+action, status, r.FormValue("value"))
		}
		a.cache.invalidate("services", "php")
		if r.FormValue("value") != healOff {
			a.checkServer(repairNothing, true, time.Now())
		}
		http.Redirect(w, r, "/server-doctor?output="+queryEscape(msg), http.StatusSeeOther)
		return
	}
	data := map[string]any{"Title": "Server Doctor", "Heal": a.loadHeal(), "DiskFull": diskFull, "Tries": healTries, "Alerts": a.loadAlerts().On(), "AlertsBad": a.alertsBroken()}
	if rep, ok := healing.report.Load().(DoctorReport); ok && !rep.When.IsZero() {
		data["Report"] = rep
	}
	a.render(w, "serverdoctor", data)
}

func (a *App) serverDoctorAction(action, value string) (string, error) {
	switch action {
	case "check":
		return "", nil
	case "mode":
		says := map[string]string{
			healAuto: "Server Doctor repairs by itself.",
			healAsk:  "Server Doctor looks, and waits until you press Repair.",
			healOff:  "Server Doctor is off. It does not look any more.",
		}[value]
		if says == "" {
			return "", fmt.Errorf("unknown mode")
		}
		if value == healOff {
			healing.report.Store(DoctorReport{})
		}
		err := a.saveHeal(func(s *healState) { s.Mode = value })
		if err == nil {
			nginxStartsAgain(value)
		}
		return says, err
	case "repair":
		healing.mu.Lock() // somebody wants it now, so earlier attempts do not count
		healing.tried, healing.fixed = map[string][]time.Time{}, map[string][]time.Time{}
		healing.mu.Unlock()
		began := time.Now()
		a.checkServer(func(what string) bool { return value == "" || what == value }, true, began)
		done, failed := []string{}, []string{}
		for _, rep := range a.loadHeal().List {
			if rep.When.Before(began) {
				break
			} else if rep.OK {
				done = append(done, strings.TrimSpace(rep.What+". "+rep.Note))
			} else {
				failed = append(failed, strings.TrimSpace(rep.What+". "+rep.Note))
			}
		}
		if len(failed) > 0 {
			return "", fmt.Errorf("%s", strings.Join(failed, " "))
		}
		if len(done) == 0 {
			return "There was nothing left to repair.", nil
		}
		return strings.Join(done, " "), nil
	case "start":
		for _, unit := range watchedUnits() {
			if unit != value {
				continue
			}
			if err := testServiceConfig(unit); err != nil {
				return "", err
			}
			if err := a.startUnit(unit); err != nil {
				return "", err
			}
			return unitName(unit) + " is running.", nil
		}
		return "", fmt.Errorf("unknown service")
	case "nginx":
		note, err := a.healNginxConfig()
		if err == nil {
			_, err = tuneRun("systemctl", "reload", "nginx")
		}
		return note, err
	case "clean":
		var freed int64
		for _, item := range cleanable() {
			if err := item.clean(); err != nil {
				return "", err
			}
			freed += item.Size
		}
		return "Freed about " + humanSize(freed) + ".", nil
	case "dpkg":
		if dpkgBusy() {
			return "", fmt.Errorf("something is being installed right now")
		}
		_, err := tuneRun("env", "DEBIAN_FRONTEND=noninteractive", "dpkg", "--force-confdef", "--force-confold", "--configure", "-a")
		return "The installation is finished.", err
	case "clock":
		_, err := tuneRun("timedatectl", "set-ntp", "true")
		return "The clock is set from the internet now.", err
	}
	return "", fmt.Errorf("unknown action")
}

// serverTrouble is what Home shows: problems that need a person, and what was
// repaired since yesterday.
func (a *App) serverTrouble(now time.Time) (bad []DoctorCheck, repaired []Repair) {
	if r, ok := healing.report.Load().(DoctorReport); ok {
		for _, c := range r.Checks {
			if c.Level == "bad" {
				bad = append(bad, c)
			}
		}
	}
	if why := a.alertsBroken(); why != "" {
		bad = append(bad, DoctorCheck{Level: "bad", Title: "Alerts do not reach you", Text: why})
	}
	bad = append(bad, a.gitTrouble()...)
	for _, rep := range a.loadHeal().List {
		if rep.OK && now.Sub(rep.When) < 24*time.Hour {
			repaired = append(repaired, rep)
		}
	}
	return bad, repaired
}
