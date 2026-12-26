package panel

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waveTest(t *testing.T) (a *App, visits func(from, n int, status, took, cache, unknown string)) {
	a, _ = filterTest(t)
	oldLog, oldLoad := waveLog, loadPerCPU
	waveLog = filepath.Join(t.TempDir(), "visits.log")
	loadPerCPU = func() float64 { return 0 }
	t.Cleanup(func() { waveLog, loadPerCPU = oldLog, oldLoad })
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	if err := a.saveWebRules("one.com", WebRules{Filter: true}); err != nil {
		t.Fatal(err)
	}
	return a, func(from, n int, status, took, cache, unknown string) {
		b := strings.Builder{}
		for i := 0; i < n; i++ {
			fmt.Fprintf(&b, "one.com\t203.0.113.%d\t%s\t%s\t%s\t%s\n", i%from, status, took, cache, unknown)
		}
		f, err := os.OpenFile(waveLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		_, _ = f.WriteString(b.String())
	}
}

func TestManyVisitorsAreCheckedOnlyWhenNeeded(t *testing.T) {
	a, visits := waveTest(t)
	now := time.Now()
	wave := func() filterWave {
		t.Helper()
		if err := a.waveLook(now); err != nil {
			t.Fatal(err)
		}
		return a.loadFilter().Waves["one.com"]
	}
	for what, do := range map[string]func(){
		"a busy website that keeps up":    func() { visits(200, 2000, "200", "0.2", "MISS", "0") },
		"stored pages":                    func() { visits(200, 9000, "200", "9", "HIT", "0") },
		"one visitor with slow pages":     func() { visits(3, 100, "200", "9", "BYPASS", "0") },
		"a few slow pages":                func() { visits(200, 19, "200", "9", "MISS", "0") },
		"a website that is a little slow": func() { visits(200, 400, "200", "2.1", "MISS", "0") },
		"slow pages among many":           func() { visits(200, 25, "200", "9", "MISS", "0"); visits(200, 500, "200", "0.1", "MISS", "0") },
		"nothing":                         func() {},
	} {
		if do(); wave().Token != "" {
			t.Errorf("%s: visitors are checked", what)
		}
	}
	visits(100, 60, "200", "3.7", "MISS", "0")
	visits(100, 50, "200", "1", "MISS", "0")
	w := wave()
	if !waveTokenRe.MatchString(w.Token) || w.Hand || a.waveProblems(now)["wave one.com"].Title == "" {
		t.Fatalf("not checked %+v", w)
	}
	if !strings.Contains(a.filterConf(a.loadFilter(), now), "    one.com "+w.Token+";\n") {
		t.Error("Nginx does not hear of it")
	}
	if info, err := os.Stat(waveLog); err != nil || info.Size() != 0 {
		t.Error("the list of visits grows", err)
	}
	// It stays while it is needed, with the same token, and ends ten minutes later.
	for i := 0; i < 30; i++ {
		now = now.Add(time.Minute)
		visits(100, 300, "503", "0", "", "1")
		if got := wave(); got.Token != w.Token {
			t.Fatalf("ended after %d minutes of attack", i)
		}
	}
	now = now.Add(5 * time.Minute)
	visits(60, 60, "503", "0", "", "1") // people, who go on
	visits(60, 90, "200", "0.3", "MISS", "0")
	if wave().Token == "" {
		t.Error("ended too early")
	}
	if now = now.Add(6 * time.Minute); wave().Token != "" || strings.Contains(a.filterConf(a.loadFilter(), now), w.Token) {
		t.Error("does not end")
	}
	visits(100, 30, "502", "0", "MISS", "0")
	if visits(100, 90, "200", "1", "MISS", "0"); wave().Token == "" {
		t.Error("PHP that gives up is not seen")
	}
	if now = now.Add(time.Hour); wave().Token != "" {
		t.Error("does not end the second time")
	}
	loadPerCPU = func() float64 { return 6 }
	if visits(100, 80, "200", "2", "MISS", "0"); wave().Token == "" {
		t.Error("a very busy server is not seen")
	}
}

func TestManyVisitorsButton(t *testing.T) {
	a, _ := waveTest(t)
	now := time.Now()
	site := Site{Domain: "one.com", Backend: "nginx"}
	if _, err := a.setWave(site, true, now); err == nil {
		t.Error("on without support by Nginx")
	}
	put(t, filterPath, "old")
	// Without Nginx on this computer the file is put back, but the choice is saved.
	_, _ = a.setWave(site, true, now)
	if w := a.loadFilter().Waves["one.com"]; !w.Hand || w.Until.Sub(now) != waveByHand || len(a.waveProblems(now)) != 0 {
		t.Errorf("%+v", w)
	}
	_, _ = a.setWave(site, false, now)
	if len(a.loadFilter().Waves) != 0 {
		t.Error("cannot be ended")
	}
	if _, err := a.setWave(Site{Domain: "one.com", Backend: "apache"}, true, now); err == nil {
		t.Error("on for Apache")
	}
}

func TestManyVisitorsLines(t *testing.T) {
	a, _ := waveTest(t)
	m := SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4"}
	if s := a.renderSite(m, false, false); strings.Contains(s, "hostq_php") || strings.Contains(s, "@hostq_check") {
		t.Error("names a map that does not exist")
	}
	put(t, filterPath, "x")
	s := a.renderSite(m, false, false)
	for _, want := range []string{"set $hostq_php unix:/run/php/php8.4-fpm.sock;", "fastcgi_pass $hostq_php;", "error_page 502 = @hostq_check;", "zone=HOSTQ_API"} {
		if strings.Count(s, want) != 1 {
			t.Errorf("%d times %s", strings.Count(s, want), want)
		}
	}
	if strings.ContainsAny(wavePage, "'\\\n") || strings.Count(wavePage, "$") != 2 || len(wavePage) > 3500 {
		t.Error("Nginx cannot read the page")
	}
	if err := a.saveWebRules("one.com", WebRules{Filter: true, Rules: "error_page 502 /busy.html;"}); err != nil {
		t.Fatal(err)
	}
	if s = a.renderSite(m, false, false); strings.Contains(s, "hostq_php") {
		t.Error("takes the website's own error page away")
	}
}
