package panel

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

// limitsForTest has websites with PHP pools of their own on a server of 2 GB.
func limitsForTest(t *testing.T, connections string, domains ...string) (*App, func(domain string, times, limit int)) {
	t.Helper()
	a, _, _ := tuneServerForTest(t)
	if domains[0] != "mixed.com" { // its own website shares its PHP with others
		_ = os.Remove(a.siteMetaPath("one.com"))
		_ = os.Remove(filepath.Join(a.cfg.NginxSitesDir, "one.com"))
		a.cache.invalidate()
	}
	put(t, onServer("/proc/meminfo"), "MemTotal: 2007000 kB\n")
	run := tuneRun
	tuneRun = func(name string, args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "'max_connections'") {
			return "max_connections\t" + connections, nil
		}
		return run(name, args...)
	}
	old := rewritePools
	t.Cleanup(func() { rewritePools = old })
	rewritePools = func(a *App, metas []SiteMeta) {
		for _, m := range metas {
			put(t, onServer(poolPath(m.PHPVersion, m.Domain)), poolConf(m.Domain, m.PHPVersion, m.User, a.loadPHPLimits().of(m.Domain, serverMemMB())))
		}
	}
	for _, d := range domains {
		m := SiteMeta{Domain: d, PHPVersion: "8.4", User: siteuser.Name(d)}
		addTestSite(t, a, m)
		rewritePools(a, []SiteMeta{m})
	}
	if rep, err := a.tuneServer(); err != nil || rep.Failed {
		t.Fatal(err, rep)
	}
	return a, func(domain string, minutes, limit int) {
		at := time.Now().Add(-time.Duration(minutes) * time.Minute)
		if at.Day() != time.Now().Day() {
			at = time.Now() // short after midnight; the minutes may lie ahead
		}
		pool := onServer(poolPath("8.4", domain))
		before := text(pool)
		put(t, pool, poolLimitRe.ReplaceAllString(before, "pm.max_children = "+strconv.Itoa(limit)))
		seen := map[string]int64{}
		for i := 0; i < minutes; i++ {
			for _, second := range []int{0, 1} { // twice in a minute counts once
				a.noteWaits(map[string]bool{phpSocket("8.4", siteuser.Name(domain)): true}, seen, at.Add(time.Duration(i)*time.Minute+time.Duration(second)*time.Nanosecond))
			}
		}
		put(t, pool, before)
		a.cache.invalidate("limits")
	}
}

func written(a *App, domain string) int {
	m, _ := a.loadSiteMeta(domain)
	return writtenWorkers(m)
}

func TestBusyWebsiteGetsMorePHP(t *testing.T) {
	a, full := limitsForTest(t, "99", "shop.com", "quiet.com")
	if text := a.limitNotice(); text != "" || written(a, "shop.com") != 4 {
		t.Fatal(text, written(a, "shop.com"))
	}
	full("shop.com", 9, 3) // from before the limit was raised
	full("shop.com", 4, 4)
	if text := a.limitNotice(); text != "" {
		t.Error("four minutes are not often:", text)
	}
	full("shop.com", 1, 4)
	if text := a.limitNotice(); !strings.Contains(text, "shop.com keeps reaching") {
		t.Error(text)
	}
	if written(a, "shop.com") != 4 {
		t.Error("looking at it changed something")
	}
	did, err := a.shareLimits(false)
	if err != nil || strings.Join(did, "") != "shop.com: 4 before, 6 now" || written(a, "shop.com") != 6 || written(a, "quiet.com") != 4 {
		t.Fatal(did, err, written(a, "shop.com"), written(a, "quiet.com"))
	}
	// The old minutes do not raise it again, and a new pool keeps the limit.
	if did, err := a.shareLimits(false); err != nil || len(did) != 0 {
		t.Error("changed again:", did, err)
	}
	m, _ := a.loadSiteMeta("shop.com")
	if pool := a.poolFor(m); !strings.Contains(pool, "pm.max_children = 6\n") {
		t.Error(pool)
	}
	if p, _ := a.currentPlan(); p.SiteWorkers != 10 {
		t.Error("the plan counts", p.SiteWorkers)
	}
	if rep := a.untuneServer(); rep.Failed || written(a, "shop.com") != 4 {
		t.Error("undo leaves the limit at", written(a, "shop.com"), rep)
	}
}

func TestPHPStaysBelowTheDatabase(t *testing.T) {
	a, full := limitsForTest(t, "19", "shop.com", "quiet.com")
	full("shop.com", 5, 4)
	if did, err := a.shareLimits(false); err != nil || strings.Join(did, "") != "shop.com: 4 before, 5 now" {
		t.Error("nine workers fit beside ten connections for the rest:", did, err)
	}
	a, full = limitsForTest(t, "", "shop.com")
	full("shop.com", 5, 4)
	if did, err := a.shareLimits(false); err != nil || len(did) != 0 {
		t.Error("raised without knowing the database:", did, err)
	}
}

func TestTooManyWebsitesGetLess(t *testing.T) {
	names := []string{}
	for i := 0; i < 8; i++ {
		names = append(names, "site"+strconv.Itoa(i)+".com")
	}
	a, _ := limitsForTest(t, "99", names[:2]...)
	for _, d := range names[2:] {
		m := SiteMeta{Domain: d, PHPVersion: "8.4", User: siteuser.Name(d)}
		addTestSite(t, a, m)
		rewritePools(a, []SiteMeta{m})
	}
	a.cache.invalidate()
	if text := a.limitNotice(); !strings.Contains(text, "more memory together") {
		t.Error(text)
	}
	if _, err := a.shareLimits(false); err != nil {
		t.Fatal(err)
	}
	p, _ := a.currentPlan()
	if p.SiteWorkers > 20 || p.SiteWorkers < 16 {
		t.Error(p.SiteWorkers, "workers")
	}
	if text := a.limitNotice(); text != "" {
		t.Error("still asks although nothing helps:", text)
	}
}

func TestSharedPHPKeepsItsHalf(t *testing.T) {
	a, _ := limitsForTest(t, "99", "mixed.com", "quiet.com", "calm.com")
	p, _ := a.currentPlan()
	s, _ := p.Share("8.4")
	if s.Idle || s.Workers < 5 || p.FreeMB() < 0 {
		t.Errorf("%+v, %d MB free", s, p.FreeMB())
	}
	for _, d := range []string{"mixed.com", "quiet.com", "calm.com"} {
		if n := written(a, d); n < 2 || n > 4 {
			t.Error(d, n)
		}
	}
}

func TestRaisedLimitStaysOnAFullServer(t *testing.T) {
	names := []string{}
	for i := 0; i < 12; i++ {
		names = append(names, "site"+strconv.Itoa(i)+".com")
	}
	a, full := limitsForTest(t, "99", names...)
	if written(a, "site3.com") != 2 {
		t.Fatal(written(a, "site3.com"), "on a full server")
	}
	full("site3.com", 5, 2)
	if did, err := a.shareLimits(false); err != nil || strings.Join(did, "") != "site3.com: 2 before, 3 now" {
		t.Fatal(did, err)
	}
	if did, err := a.shareLimits(false); err != nil || len(did) != 0 {
		t.Error("the next night takes it back:", did, err)
	}
	l := a.loadPHPLimits()
	l.Raised["site3.com"] = time.Now().Add(-keepRaised)
	if err := a.savePHPLimits(l); err != nil {
		t.Fatal(err)
	}
	if did, _ := a.shareLimits(false); len(did) != 1 {
		t.Error("quiet for a month, and it still keeps it:", did)
	}
}

func TestPHPThatRefusesKeepsItsLimit(t *testing.T) {
	a, full := limitsForTest(t, "99", "shop.com")
	full("shop.com", 5, 4)
	rewritePools = func(*App, []SiteMeta) {}
	if did, err := a.shareLimits(false); err == nil || len(did) != 0 {
		t.Error(did, err)
	}
	if n := a.loadPHPLimits().of("shop.com", 1960); n != 4 {
		t.Error("remembers", n)
	}
}

func TestLimitsAtNight(t *testing.T) {
	a, full := limitsForTest(t, "99", "shop.com")
	full("shop.com", 5, 4)
	at := func(hour int) time.Time {
		n := time.Now()
		return time.Date(n.Year(), n.Month(), n.Day(), hour, 10, 0, 0, time.Local)
	}
	a.nightLimits(at(3))
	if written(a, "shop.com") != 4 {
		t.Fatal("it is off until somebody turns it on")
	}
	if err := a.runTuneCLI([]string{"--night", "on"}); err != nil {
		t.Fatal(err)
	}
	for _, hour := range []int{0, 2, 5, 12, 23} {
		a.nightLimits(at(hour))
	}
	if written(a, "shop.com") != 4 {
		t.Fatal("it ran by day")
	}
	a.nightLimits(at(4))
	if written(a, "shop.com") != 6 {
		t.Fatal("it did not run at night")
	}
	full("shop.com", 5, 6)
	a.nightLimits(at(4))
	if written(a, "shop.com") != 6 {
		t.Error("it ran twice in one night")
	}
	if err := a.runTuneCLI([]string{"--night", "off"}); err != nil || a.loadPHPLimits().Night || a.loadPHPLimits().Limits["shop.com"] != 6 {
		t.Error("turning it off", err, a.loadPHPLimits())
	}
	if a.runTuneCLI([]string{"--night"}) == nil || a.runTuneCLI([]string{"--night", "maybe"}) == nil {
		t.Error("a wrong command was taken")
	}
}

func TestWhoWaitsForPHP(t *testing.T) {
	shop, quiet := phpSocket("8.4", siteuser.Name("shop.com")), phpSocket("8.4", siteuser.Name("quiet.com"))
	got := waitingFor("u_str LISTEN 3      4096           " + shop + " 23621   * 0\n" +
		"u_str LISTEN 0      4096           " + quiet + " 7122    * 0\n" +
		"u_str LISTEN 2      4096           /run/mysqld/mysqld.sock 7122    * 0\n" +
		"u_str LISTEN 1      511            /run/php/php8.4-fpm.sock 7122    * 0\n\nnonsense\n")
	if len(got) != 2 || !got[shop] || !got["/run/php/php8.4-fpm.sock"] {
		t.Fatal(got)
	}
	a, _ := limitsForTest(t, "99", "shop.com", "quiet.com")
	now := time.Now()
	a.noteWaits(got, map[string]int64{}, now.AddDate(0, 0, -8))
	a.noteWaits(got, map[string]int64{}, now.AddDate(0, 0, -6))
	a.noteWaits(got, map[string]int64{}, now)
	w := a.loadPHPWaits()
	if len(w) != 2 || w["shop.com"].minutes(now) != 2 || w["shop.com"].Limit != 4 || w[sharedWait].minutes(now) != 2 || len(w["shop.com"].Days) != 2 {
		t.Error(w)
	}
	_ = os.Remove(a.siteMetaPath("shop.com"))
	a.noteWaits(map[string]bool{quiet: true}, map[string]int64{}, now)
	if w := a.loadPHPWaits(); w["shop.com"].Limit != 0 || w["quiet.com"].minutes(now) != 1 {
		t.Error("a deleted website is remembered", w)
	}
}

func TestLimitsOnThePage(t *testing.T) {
	a, full := limitsForTest(t, "99", "shop.com", "quiet.com")
	page := func() string {
		w := httptest.NewRecorder()
		a.performance(w, httptest.NewRequest("GET", "/performance", nil))
		return w.Body.String()
	}
	post := func(action string) string {
		r := httptest.NewRequest("POST", "/performance", strings.NewReader("action="+action))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		a.performance(w, r)
		return w.Header().Get(resultHeader) + w.Header().Get("Location")
	}
	if p := page(); !strings.Contains(p, "Every website has a limit that fits") || strings.Contains(p, `value="limits"`) || !strings.Contains(p, `value="night-on"`) {
		t.Error("a calm server")
	}
	full("shop.com", 6, 4)
	if p := page(); !strings.Contains(p, `value="limits"`) || !strings.Contains(p, "in 6 minutes of 7 days") || !strings.Contains(p, "1 other website stays as it is") {
		t.Error("a busy website")
	}
	if to := post("limits"); !strings.HasPrefix(to, "/performance") || written(a, "shop.com") != 6 {
		t.Error(to, written(a, "shop.com"))
	}
	if to := post("night-on"); !strings.HasPrefix(to, "/performance") || !strings.Contains(page(), `value="night-off"`) || !strings.Contains(page(), "shop.com: 4 before, 6 now") {
		t.Error(to)
	}
}
