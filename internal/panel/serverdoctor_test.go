package panel

import (
	"errors"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// sickServer is a server whose services have the states in units.
func sickServer(t *testing.T) (a *App, units map[string]string, calls *[]string, fail map[string]error) {
	t.Helper()
	a = siteTestApp(t)
	oldFolders := needFolders
	oldRoot, oldRun, oldWait, oldDisk, oldWeb, oldSwaps := tuneRoot, tuneRun, tuneWait, diskNow, webAnswers, swapsFile
	t.Cleanup(func() {
		tuneRoot, tuneRun, tuneWait, diskNow, webAnswers, swapsFile, needFolders = oldRoot, oldRun, oldWait, oldDisk, oldWeb, oldSwaps, oldFolders
		healing.report.Store(DoctorReport{})
	})
	needFolders = nil // Windows has no such rights
	fpmWas := phpFPMDir
	phpFPMDir = t.TempDir() // not the PHP of the computer that runs the tests
	t.Cleanup(func() { phpFPMDir = fpmWas })
	healing.tried, healing.fixed, healing.silent, healing.db, healing.minutes = map[string][]time.Time{}, map[string][]time.Time{}, time.Time{}, time.Time{}, 0
	healing.report.Store(DoctorReport{})
	tuneRoot, tuneWait = t.TempDir(), 0
	swapsFile = filepath.Join(t.TempDir(), "swaps")
	put(t, swapsFile, "Filename\n/swapfile\n")
	diskNow, webAnswers = func(string) (int, string) { return 40, "" }, func() bool { return true }
	units = map[string]string{"nginx": "active", "mariadb": "active", "php8.4-fpm": "active", "cron": "active"}
	calls, fail = &[]string{}, map[string]error{}
	tuneRun = func(name string, args ...string) (string, error) {
		line := name + " " + strings.Join(args, " ")
		*calls = append(*calls, line)
		if err := fail[line]; err != nil {
			return "", err
		}
		last := ""
		if len(args) > 0 {
			last = args[len(args)-1]
		}
		switch {
		case strings.HasPrefix(line, "systemctl show "):
			out := []string{}
			for _, u := range args[3:] {
				state, file, load, result := units[u], "enabled", "loaded", "success"
				switch state {
				case "":
					state, file, load = "inactive", "", "not-found"
				case "failed":
					result = "signal"
				case "disabled":
					state, file, result = "failed", "disabled", "signal"
				}
				out = append(out, "Result="+result+"\nId="+u+".service\nLoadState="+load+"\nActiveState="+state+"\nUnitFileState="+file)
			}
			return strings.Join(out, "\n\n"), nil
		case strings.HasPrefix(line, "systemctl restart "):
			units[last] = "active"
		case strings.HasPrefix(line, "systemctl is-active "):
			return units[last], nil
		}
		return "", nil
	}
	return a, units, calls, fail
}

func did(calls *[]string, want string) (n int) {
	for _, c := range *calls {
		if c == want {
			n++
		}
	}
	return n
}

func TestServerDoctorModes(t *testing.T) {
	a, units, calls, _ := sickServer(t)
	const restart = "systemctl restart nginx"
	if a.loadHeal().Mode != healAuto {
		t.Fatal("it should repair by itself until somebody chooses otherwise")
	}
	choose := func(mode string) {
		if _, err := a.serverDoctorAction("mode", mode); err != nil {
			t.Fatal(err)
		}
	}
	page := func() string {
		w := httptest.NewRecorder()
		a.serverDoctor(w, httptest.NewRequest("GET", "/server-doctor", nil))
		return w.Body.String()
	}

	choose(healOff)
	units["nginx"] = "failed"
	*calls = nil
	a.checkIfOn(time.Now())
	if len(*calls) != 0 || !strings.Contains(page(), "Server Doctor is off.") {
		t.Errorf("it looks although it is off: %v", *calls)
	}

	choose(healAsk)
	a.checkIfOn(time.Now())
	if did(calls, restart) != 0 || len(a.loadHeal().List) != 0 {
		t.Fatal("it repaired without asking")
	}
	if p := page(); !strings.Contains(p, "Nginx has stopped") || !strings.Contains(p, `name="value" value="nginx"><button class="btn primary" name="action" value="repair">Repair<`) {
		t.Error("it does not ask")
	}
	w := httptest.NewRecorder()
	a.dashboard(w, httptest.NewRequest("GET", "/", nil))
	if !strings.Contains(w.Body.String(), "Nginx has stopped.") {
		t.Error("Home does not say so")
	}
	units["mariadb"] = "failed"
	if msg, err := a.serverDoctorAction("repair", "nginx"); err != nil || !strings.Contains(msg, "Started Nginx again") || units["nginx"] != "active" {
		t.Errorf("%q %v", msg, err)
	}
	if units["mariadb"] != "failed" {
		t.Error("permission for one repair was used for another")
	}

	choose(healAuto)
	a.checkIfOn(time.Now())
	if units["mariadb"] != "active" {
		t.Error("it does not repair by itself")
	}
	if list := a.loadHeal().List; len(list) != 2 || !list[0].OK || !strings.Contains(list[0].Note, "crashed") {
		t.Errorf("%+v", list)
	}
	if p := page(); !strings.Contains(p, "Started MariaDB again") || !strings.Contains(p, "Everything is working") {
		t.Error("the page does not show what was repaired")
	}
	if _, err := a.serverDoctorAction("mode", "x"); err == nil {
		t.Error("unknown mode")
	}
	if _, err := a.serverDoctorAction("start", "ssh; reboot"); err == nil {
		t.Error("a service that is not ours can be started")
	}
}

func TestServerDoctorLeavesAlone(t *testing.T) {
	a, units, calls, fail := sickServer(t)
	put(t, onServer(redisStore.Program), "")
	units["redis-server"], units["fail2ban"] = "inactive", "disabled" // stopped by hand, and never turned on
	r := a.checkServer(repairAll, true, time.Now())
	for _, c := range *calls {
		if strings.Contains(c, "restart") || strings.Contains(c, "reset-failed") {
			t.Error("not wanted: " + c)
		}
	}
	if r.Bad() != 1 || !strings.Contains(r.Checks[len(r.Checks)-1].Title+r.Checks[1].Title, "Redis is stopped") && !hasCheck(r, "Redis is stopped") {
		t.Errorf("%+v", r.Checks)
	}

	// What does not start is not tried for ever.
	units["mariadb"], fail["systemctl restart mariadb"] = "failed", errors.New("no space, password=geheim")
	now := time.Now()
	for i := 0; i < 20; i++ {
		a.checkServer(repairAll, false, now.Add(time.Duration(i)*time.Minute))
	}
	if n := did(calls, "systemctl restart mariadb"); n != healTries {
		t.Errorf("%d attempts", n)
	}
	list := a.loadHeal().List
	if len(list) != healTries || list[0].OK || strings.Contains(list[0].Note, "geheim") || !strings.Contains(list[0].Note, "waits up to an hour") {
		t.Errorf("%+v", list)
	}
	a.checkServer(repairAll, false, now.Add(90*time.Minute))
	if n := did(calls, "systemctl restart mariadb"); n != healTries+1 {
		t.Errorf("%d attempts after an hour", n)
	}

	// Nothing is repaired in the middle of an update.
	delete(fail, "systemctl restart mariadb")
	healing.tried = map[string][]time.Time{}
	if err := a.writeUpdateState(UpdateState{State: "running", Started: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	*calls = nil
	if a.checkServer(repairAll, false, time.Now()); a.updateState().Running() && did(calls, "systemctl restart mariadb") != 0 {
		t.Error("it repairs during an update")
	}
}

func hasCheck(r DoctorReport, title string) bool {
	for _, c := range r.Checks {
		if c.Title == title {
			return true
		}
	}
	return false
}

// One mistake in the settings of one website keeps all of them offline.
func TestServerDoctorBrokenSettings(t *testing.T) {
	a, units, _, _ := sickServer(t)
	for _, d := range []string{"one.com", "two.com"} {
		addTestSite(t, a, SiteMeta{Domain: d})
	}
	a.seedConfBackups()
	live := filepath.Join(a.cfg.NginxSitesDir, "one.com")
	good := readFile(t, live)
	const mine = "server { listen 80; my work }"
	run := tuneRun
	elsewhere := false
	tuneRun = func(name string, args ...string) (string, error) {
		if name == "nginx" {
			if data, _ := os.ReadFile(live); strings.Contains(string(data), "my work") {
				return "", errors.New("unknown directive \"my\" in " + filepath.ToSlash(a.enabledLinkPath("one.com")) + ":1")
			} else if elsewhere {
				return "", errors.New("unknown directive in /etc/nginx/nginx.conf:3")
			}
		}
		return run(name, args...)
	}
	put(t, live, mine)
	r := a.checkServer(repairAll, true, time.Now())
	if readFile(t, live) != mine || !hasCheck(r, "The settings of Nginx have a mistake") {
		t.Fatal("while Nginx is running, somebody may still be working on it")
	}
	units["nginx"] = "failed"
	a.checkServer(repairAll, false, time.Now())
	if readFile(t, live) != good || units["nginx"] != "active" {
		t.Fatalf("not repaired: %+v", a.loadHeal().List)
	}
	kept, _ := filepath.Glob(filepath.Join(a.cfg.DataDir, "broken-settings", "one.com-*"))
	if len(kept) != 1 || readFile(t, kept[0]) != mine {
		t.Error("somebody's work is lost")
	}

	elsewhere, units["nginx"] = true, "failed"
	before := readFile(t, filepath.Join(a.cfg.NginxSitesDir, "two.com"))
	a.checkServer(repairAll, false, time.Now())
	if units["nginx"] != "failed" || a.loadHeal().List[0].OK || readFile(t, filepath.Join(a.cfg.NginxSitesDir, "two.com")) != before {
		t.Error("a mistake that is not in a website was not reported as such")
	}
}

func TestServerDoctorDiskAndAnswers(t *testing.T) {
	a, _, calls, _ := sickServer(t)
	diskNow = func(string) (int, string) { return 97, "" }
	if r := a.checkServer(repairNothing, false, time.Now()); !hasCheck(r, "The disk is 97% full") || len(a.loadHeal().List) != 0 {
		t.Errorf("%+v", r.Checks)
	}
	diskNow = func(string) (int, string) { return 90, "" }
	if r := a.checkServer(repairAll, false, time.Now()); r.Bad() != 1 || len(a.loadHeal().List) != 0 {
		t.Error("it clears the disk too early")
	}
	diskNow = func(string) (int, string) { return 10, "" }

	webAnswers = func() bool { return false }
	const restart = "systemctl restart nginx"
	now := time.Now()
	for i := 0; i < 5; i++ {
		a.checkServer(repairAll, false, now) // somebody presses Check now
	}
	for i, want := range []int{0, 0, 1} {
		if a.checkServer(repairAll, false, now.Add(time.Duration(i)*time.Minute)); did(calls, restart) != want {
			t.Errorf("minute %d: %d restarts", i+1, did(calls, restart))
		}
	}
	webAnswers = func() bool { return true }

	// The database is never restarted by itself.
	run := tuneRun
	tuneRun = func(name string, args ...string) (string, error) {
		if len(args) > 0 && args[len(args)-1] == "SELECT 1" {
			return "", errors.New("too many connections")
		}
		return run(name, args...)
	}
	var r DoctorReport
	for i := 0; i < 5; i++ {
		r = a.checkServer(repairAll, false, now.Add(time.Duration(i)*time.Minute))
	}
	if !hasCheck(r, "The database is running but does not answer") || did(calls, "systemctl restart mariadb") != 0 {
		t.Errorf("%+v", r.Checks)
	}
}

func TestServerDoctorFindsLostSockets(t *testing.T) {
	a, units, calls, _ := sickServer(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com", PHPVersion: "8.4"})
	for _, backend := range []string{"apache", "nginx"} { // both use the same connection
		if err := a.setSiteBackend("one.com", backend); err != nil {
			t.Fatal(err)
		}
		if lost := a.lostSockets(map[string]unitState{"php8.4-fpm": {Active: "active"}}); len(lost["8.4"]) != 1 {
			t.Errorf("%s: %v", backend, lost)
		}
	}
	now := time.Now()
	for i := 0; i < 9; i++ {
		a.checkServer(repairAll, false, now.Add(time.Duration(i)*time.Minute))
	}
	if n := did(calls, "systemctl restart php8.4-fpm"); n != healTries || a.loadHeal().List[0].OK {
		t.Errorf("%d restarts although they do not help", n)
	}
	run := tuneRun
	tuneRun = func(name string, args ...string) (string, error) {
		if strings.Join(args, " ") == "restart php8.4-fpm" {
			put(t, onServer("/run/php/php8.4-fpm.sock"), "")
		}
		return run(name, args...)
	}
	if a.checkServer(repairAll, false, now.Add(2*time.Hour)); !a.loadHeal().List[0].OK {
		t.Errorf("PHP was not connected again: %v", *calls)
	}
	*calls = nil
	a.checkServer(repairAll, false, time.Now())
	if did(calls, "systemctl restart php8.4-fpm") != 0 {
		t.Error("restarted without a reason")
	}
	units["php8.4-fpm"] = "inactive"
	_ = os.Remove(onServer("/run/php/php8.4-fpm.sock"))
	if a.checkServer(repairAll, false, time.Now()); units["php8.4-fpm"] != "inactive" {
		t.Error("started although somebody stopped it")
	}
}

func TestServerDoctorFolders(t *testing.T) {
	all := needFolders
	a, _, calls, _ := sickServer(t)
	put(t, onServer("/etc/nginx/nginx.conf"), "")
	put(t, onServer("/var/log/syslog"), "")
	needFolders = nil
	for _, f := range all {
		if !f.always {
			needFolders = append(needFolders, f)
		}
	}
	if r := a.checkServer(repairNothing, false, time.Now()); !hasCheck(r, "Folders of the system are missing or closed") || system.FileExists(onServer("/var/log/nginx")) {
		t.Error("without permission it only says so")
	}
	a.checkServer(repairAll, false, time.Now())
	if !system.FileExists(onServer("/var/log/nginx")) || did(calls, "chown root:adm "+onServer("/var/log/nginx")) != 1 || did(calls, "chmod 755 "+onServer("/var/log/nginx")) != 1 {
		t.Errorf("%v", *calls)
	}
	if system.FileExists(onServer("/run/php")) {
		t.Error("a folder for PHP although there is none")
	}
}

// Only silence counts as no answer.
func TestWebAnswers(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	says := "HTTP/1.1 404 Not Found\r\nContent-Length: 0\r\n\r\n"
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			_, _ = c.Read(make([]byte, 512))
			if says != "silence" {
				_, _ = c.Write([]byte(says))
				c.Close()
			}
		}
	}()
	address := "http://" + l.Addr().String() + "/"
	if !answersWithin(address, time.Second) {
		t.Error("an error page is an answer")
	}
	says = ""
	if !answersWithin(address, time.Second) {
		t.Error("closing the connection is an answer")
	}
	says = "silence"
	if answersWithin(address, 200*time.Millisecond) {
		t.Error("silence is no answer")
	}
	if !answersWithin("http://127.0.0.1:1/", time.Second) {
		t.Error("a web server on another address is no reason to restart it")
	}
}

func TestNginxStartsAgain(t *testing.T) {
	a, _, calls, _ := sickServer(t)
	path := onServer("/etc/systemd/system/nginx.service.d/hostq-restart.conf")
	mine := filepath.Join(filepath.Dir(path), "mine.conf")
	put(t, mine, "[Service]\nLimitNOFILE=9\n")
	a.checkIfOn(time.Now())
	if system.FileExists(path) {
		t.Error("written although there is no Nginx")
	}
	put(t, onServer("/etc/nginx/nginx.conf"), "")
	for _, c := range []struct {
		mode    string
		there   bool
		reloads int
	}{{healAuto, true, 1}, {healAsk, false, 2}, {healOff, false, 2}, {healAuto, true, 3}} {
		if _, err := a.serverDoctorAction("mode", c.mode); err != nil {
			t.Fatal(err)
		}
		a.checkIfOn(time.Now())
		if n := did(calls, "systemctl daemon-reload"); system.FileExists(path) != c.there || n != c.reloads {
			t.Errorf("%s: there %v, %d reloads", c.mode, system.FileExists(path), n)
		}
	}
	if !system.FileExists(mine) {
		t.Error("somebody else's settings are gone")
	}
}
