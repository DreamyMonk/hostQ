package panel

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestScanKeepsTheWorst(t *testing.T) {
	r := ScanReport{Domain: "one.com"}
	for i := 0; i < 1200; i++ {
		f := ScanFinding{Path: fmt.Sprintf("%05d.php", i), Severity: "medium"}
		if i%100 == 99 {
			f.Severity = "critical"
		}
		r.count(f.Severity, 1)
		r.Findings = append(r.Findings, f)
		if len(r.Findings) >= 2*scanKeep {
			r.shorten()
		}
	}
	r.shorten()
	if len(r.Findings) != scanKeep || r.More != 700 || r.Critical != 12 || r.Medium != 1188 {
		t.Fatalf("%d kept, %d more, %d critical, %d medium", len(r.Findings), r.More, r.Critical, r.Medium)
	}
	if r.Findings[11].Severity != "critical" || r.Findings[12].Path != "00000.php" {
		t.Errorf("%+v", r.Findings[11:13])
	}
	a := siteTestApp(t)
	r.Findings[0].AbsPath = "/x"
	if err := a.saveScanReport(r); err != nil {
		t.Fatal(err)
	}
	a.removeFinding("one.com", "/x")
	if now, _ := a.loadScanReport("one.com"); now.Critical != 11 || now.Medium != 1188 || now.More != 700 {
		t.Errorf("%d %d %d", now.Critical, now.Medium, now.More)
	}
}

func TestScanSaysWhatItDidNotDo(t *testing.T) {
	a := siteTestApp(t)
	root := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	site := Site{Domain: "one.com", Root: root}
	if err := os.MkdirAll(root, 0755); err != nil {
		t.Fatal(err)
	}
	if r, err := a.runSiteScan(site); err != nil || r.Failed == "" {
		t.Errorf("no file was read, but it says %+v %v", r, err)
	}
	put(t, filepath.Join(root, "index.php"), "<?php")
	if r, err := a.runSiteScan(site); err != nil || r.Failed != "" || r.words() != "Scan finished: nothing suspicious in 1 files." {
		t.Errorf("%+v %v %s", r, err, r.words())
	}
	old := scanTime
	defer func() { scanTime = old }()
	scanTime = -1
	if r, _ := a.runSiteScan(site); !r.Cut || r.Failed != "" || !strings.Contains(r.words(), "before the end") {
		t.Errorf("%+v %s", r, r.words())
	}
	scanMu.Lock()
	_, err := a.runSiteScan(site)
	scanMu.Unlock()
	if err != errScanBusy {
		t.Errorf("two scans at once: %v", err)
	}
}

func TestSSHPorts(t *testing.T) {
	for _, c := range []struct {
		settings, listening, socket string
		want                        []int
	}{
		{"port 22\nlistenaddress [::]:22\nlistenaddress 0.0.0.0:22\n", "", "", []int{22}},
		{"port 22\nlistenaddress 0.0.0.0:2222\n", "", "", []int{2222}},
		{"port 2222\n", "LISTEN 0 128 0.0.0.0:22 0.0.0.0:* users:((\"sshd\",pid=1,fd=7))\n", "", []int{2222, 22}},
		{"port 22\n", "LISTEN 0 128 0.0.0.0:80 0.0.0.0:* users:((\"nginx\",pid=1,fd=7))\n", "Listen=0.0.0.0:2200 (Stream)", []int{22, 2200}},
		{"", "", "", nil},
	} {
		if got := readSSHPorts(c.settings, c.listening, c.socket); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: got %v, want %v", c.settings, got, c.want)
		}
	}
}

func TestSSHJail(t *testing.T) {
	got := sshJail([]int{22, 2222}, true)
	for _, want := range []string{"[sshd]\nenabled = true\nbackend = systemd\nport = 22,2222\n", "nftables[type=multiport]"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in\n%s", want, got)
		}
	}
	if strings.Contains(sshJail([]int{22}, false), "banaction") {
		t.Error("nftables is not here")
	}
	if !(Fail2banState{Running: true}).NoSSH() || (Fail2banState{}).NoSSH() || (Fail2banState{Running: true, Jails: []Fail2banJail{{Name: "sshd"}}}).NoSSH() {
		t.Error("NoSSH")
	}
}

func TestSSHIsProtectedOnlyWhereNeeded(t *testing.T) {
	oldRoot, oldRun, oldWait := tuneRoot, tuneRun, tuneWait
	defer func() { tuneRoot, tuneRun, tuneWait = oldRoot, oldRun, oldWait }()
	oldInstall := installPackages
	defer func() { installPackages = oldInstall }()
	installPackages = func(string) ([]byte, error) { return nil, nil }
	tuneRoot, tuneWait = t.TempDir(), 0
	if err := os.MkdirAll(filepath.Dir(onServer(sshJailFile)), 0755); err != nil {
		t.Fatal(err)
	}
	without := true // the settings of the system already protect SSH
	tuneRun = func(name string, args ...string) (string, error) {
		switch strings.Join(append([]string{name}, args...), " ") {
		case "fail2ban-client ping":
			return "Server replied: pong", nil
		case "fail2ban-client status sshd":
			if without || strings.Contains(readServer(sshJailFile), "enabled = true") {
				return "", nil
			}
			return "", os.ErrNotExist
		}
		return "", nil
	}
	if err := protectSSH(); err != nil || readServer(sshJailFile) != "" {
		t.Errorf("%v, and it wrote %q", err, readServer(sshJailFile))
	}
	without = false
	if err := protectSSH(); err != nil || readServer(sshJailFile) == "" {
		t.Errorf("%v", err)
	}
}

func TestOldLogsOnRocky(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.com.access.log")
	for _, n := range []string{"a.com.access.log", "a.com.access.log.1", "a.com.access.log.2.gz", "a.com.access.log-20261229", "a.com.access.log-20261228.gz", "a.com.access.log.bak", "www.a.com.access.log.1"} {
		put(t, filepath.Join(dir, n), "x")
	}
	got := []string{}
	for _, f := range oldLogsOf(path) {
		got = append(got, strings.TrimPrefix(filepath.Base(f), "a.com.access.log"))
	}
	if !reflect.DeepEqual(got, []string{"-20261228.gz", "-20261229", ".1", ".2.gz"}) {
		t.Errorf("%v", got)
	}
	if files, _ := rotatedLogs(dir); len(files) != 5 {
		t.Errorf("%v", files)
	}
}

func TestTrafficIsNotCountedTwice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.access.log")
	// An old file of another rotation, larger than what was read today.
	appendTo(t, path+".1", strings.Repeat(hit(200, 1000), 50))
	appendTo(t, path, hit(200, 1))
	c := &logCursor{}
	var p metricPoint
	c.sampleLog(path, &p)
	appendTo(t, path, hit(200, 100))
	if err := os.Rename(path, path+"-20261229"); err != nil {
		t.Fatal(err)
	}
	// The new one is already longer than the old one was.
	appendTo(t, path, strings.Repeat(hit(200, 3), 5))
	if !c.sampleLog(path, &p) || p.V != [4]float64{6, 115, 0, 0} {
		t.Errorf("got %v, want 6 requests and 115 bytes", p.V)
	}
	// Emptied instead of moved away.
	if err := os.Truncate(path, 0); err != nil {
		t.Fatal(err)
	}
	appendTo(t, path, hit(200, 7))
	p = metricPoint{}
	if !c.sampleLog(path, &p) || p.V != [4]float64{1, 7, 0, 0} {
		t.Errorf("after emptying: %v", p.V)
	}
}

func TestAnInstallationThatHangs(t *testing.T) {
	a := siteTestApp(t)
	stackJob.mu.Lock()
	stackJob.running = true
	stackJob.mu.Unlock()
	defer func() {
		stackJob.mu.Lock()
		stackJob.running = false
		stackJob.mu.Unlock()
		a.changing(time.Now())
	}()
	now := time.Now()
	if a.changing(now) == "" || a.changing(now.Add(50*time.Minute)) == "" {
		t.Error("alerts must wait for an installation")
	}
	if got := a.changing(now.Add(61 * time.Minute)); got != "" {
		t.Errorf("one that hangs keeps alerts back: %q", got)
	}
}
