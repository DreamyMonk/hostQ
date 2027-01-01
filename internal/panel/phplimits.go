package panel

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/tuner"
)

// Every website with a user of its own has a limit for how many visitors PHP answers at
// once. All websites start with the same. Here hostQ finds the ones that keep reaching
// theirs, and gives them more as far as the memory goes. It happens when somebody presses
// the button, or at night if the operator turned that on.

// phpLimits is what hostQ remembers about it. A website that is not in Limits has the
// usual number, see poolWorkers.
type phpLimits struct {
	Limits map[string]int `json:"limits,omitempty"`
	Night  bool           `json:"night,omitempty"`
	Ran    string         `json:"ran,omitempty"` // the day of the last night run
	When   time.Time      `json:"when"`
	Did    []string       `json:"did,omitempty"` // what changed then
	// Raised is when a busy website got more. It keeps that for a month, or it would go
	// up and down again on a full server.
	Raised map[string]time.Time `json:"raised,omitempty"`
}

const keepRaised = 30 * 24 * time.Hour

// limitsText says in one line what changed.
func limitsText(did []string) string {
	if len(did) > 3 {
		return fmt.Sprintf("%d websites have a new limit", len(did))
	}
	return strings.Join(did, "; ")
}

func (l phpLimits) Text() string { return limitsText(l.Did) }

func (a *App) phpLimitsPath() string { return filepath.Join(a.cfg.DataDir, "php-limits.json") }

func (a *App) loadPHPLimits() phpLimits {
	var l phpLimits
	data, _ := os.ReadFile(a.phpLimitsPath())
	_ = json.Unmarshal(data, &l)
	return l
}

func (a *App) savePHPLimits(l phpLimits) error {
	data, _ := json.MarshalIndent(l, "", "  ")
	return system.WriteFileAtomic(a.phpLimitsPath(), data, 0600)
}

// of is the limit for one website.
func (l phpLimits) of(domain string, memMB int) int {
	if n := l.Limits[domain]; n >= tuner.LeastWorkers && n <= 200 {
		return n
	}
	return poolWorkers(memMB)
}

var poolLimitRe = regexp.MustCompile(`(?m)^pm\.max_children = (\d+)$`)

// writtenWorkers is the limit that PHP really has for a website, 0 when it has none.
func writtenWorkers(m SiteMeta) int {
	n := 0
	if f := poolLimitRe.FindStringSubmatch(readServer(poolPath(m.PHPVersion, m.Domain))); f != nil {
		n, _ = strconv.Atoi(f[1])
	}
	return n
}

// ownWorkers is how many visitors PHP answers at once for all of them together.
func (a *App) ownWorkers(memMB int) int {
	n, limits := 0, a.loadPHPLimits()
	for _, m := range a.listSiteMeta() {
		if m.User == "" || !m.usesPHP() {
			continue
		}
		if now := writtenWorkers(m); now > 0 {
			n += now
		} else {
			n += limits.of(m.Domain, memMB)
		}
	}
	return n
}

// phpWait counts the minutes in which visitors of a website had to wait for PHP, for each
// day, and for the limit that it had then. After a new limit it starts again.
//
// PHP also writes a line in its log, but only one while a website stays busy, and none when
// all visitors come in the same moment.
type phpWait struct {
	Limit int            `json:"limit"`
	Days  map[string]int `json:"days"`
}

const (
	waitTick = 10 * time.Second
	waitDays = 7
	waitDay  = "2006-01-02"
)

func (w phpWait) minutes(now time.Time) int {
	n := 0
	for i := 0; i < waitDays; i++ {
		n += w.Days[now.AddDate(0, 0, -i).Format(waitDay)]
	}
	return n
}

func (a *App) phpWaitsPath() string { return filepath.Join(a.cfg.DataDir, "php-waits.json") }

func (a *App) loadPHPWaits() map[string]phpWait {
	out := map[string]phpWait{}
	data, _ := os.ReadFile(a.phpWaitsPath())
	_ = json.Unmarshal(data, &out)
	return out
}

// waitingFor reads the list of sockets (ss -xlH). The third column is how many visitors
// wait there at this moment.
func waitingFor(list string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(list, "\n") {
		f := strings.Fields(line)
		if len(f) < 5 || f[1] != "LISTEN" || !phpSockRe.MatchString(f[4]) {
			continue
		}
		if n, err := strconv.Atoi(f[2]); err == nil && n > 0 {
			out[f[4]] = true
		}
	}
	return out
}

// sharedWait is the name for the websites that share their PHP.
const sharedWait = "shared"

// noteWaits adds this minute for every website in the list. seen has the last minute
// that was counted for each.
func (a *App) noteWaits(waiting map[string]bool, seen map[string]int64, now time.Time) {
	if len(waiting) == 0 {
		return
	}
	mem, limits, minute := serverMemMB(), a.loadPHPLimits(), now.Unix()/60
	var waits map[string]phpWait
	count := func(name string, limit int) {
		if seen[name] == minute {
			return
		}
		seen[name] = minute
		if waits == nil {
			waits = a.loadPHPWaits()
		}
		w := waits[name]
		if w.Limit != limit || w.Days == nil {
			w = phpWait{Limit: limit, Days: map[string]int{}}
		}
		w.Days[now.Format(waitDay)]++
		for day := range w.Days {
			if day <= now.AddDate(0, 0, -waitDays).Format(waitDay) {
				delete(w.Days, day)
			}
		}
		waits[name] = w
	}
	known := map[string]bool{sharedWait: true}
	for _, m := range a.listSiteMeta() {
		known[m.Domain] = true
		if m.User == "" || !m.usesPHP() || !waiting[phpSocket(m.PHPVersion, m.User)] {
			continue
		}
		limit := writtenWorkers(m)
		if limit == 0 {
			limit = limits.of(m.Domain, mem)
		}
		count(m.Domain, limit)
	}
	for _, v := range fpmVersions() {
		if waiting[phpSocket(v, "")] {
			count(sharedWait, 0)
		}
	}
	if waits == nil {
		return
	}
	for name := range waits {
		if !known[name] {
			delete(waits, name)
		}
	}
	data, _ := json.Marshal(waits)
	if err := system.WriteFileAtomic(a.phpWaitsPath(), data, 0600); err != nil {
		log.Printf("visitors that wait for PHP: %v", err)
	}
}

// watchWaits looks at it every ten seconds. Nothing is asked of the websites.
func (a *App) watchWaits() {
	seen := map[string]int64{}
	for {
		time.Sleep(waitTick)
		if out, err := tuneRun("ss", "-xlH"); err == nil {
			a.noteWaits(waitingFor(out), seen, time.Now())
		}
	}
}

// limitRow is a website whose limit changes, or that keeps reaching it.
type limitRow struct {
	Domain          string
	Now, Next, Full int
	Note            string
}

// limitPlan is what hostQ would do now.
type limitPlan struct {
	Rows    []limitRow
	Next    map[string]int
	Busy    []string // websites that keep reaching their limit
	Changes int
	Same    int // websites that stay as they are
	OverMB  int // how much the limits of everything are above the memory
	Helps   bool
	Shared  int // minutes in which visitors of websites that share their PHP waited
}

// limitsNow works out the limits. It only reads.
func (a *App) limitsNow(p tuner.Plan) limitPlan {
	now, usual := time.Now(), poolWorkers(p.MemMB)
	out, sites := limitPlan{OverMB: system.Max(-p.FreeMB(), 0)}, []tuner.SitePHP{}
	limits, waits := a.loadPHPLimits(), a.loadPHPWaits()
	out.Shared = waits[sharedWait].minutes(now)
	for _, m := range a.listSiteMeta() {
		if m.User == "" || !m.usesPHP() {
			continue
		}
		s := tuner.SitePHP{Domain: m.Domain, Now: writtenWorkers(m), Usual: usual, Keep: now.Sub(limits.Raised[m.Domain]) < keepRaised}
		if s.Now == 0 {
			s.Now = limits.of(m.Domain, p.MemMB)
		}
		// After a limit was raised, it has to prove too low again.
		if w := waits[m.Domain]; w.Limit == s.Now {
			s.Full = w.minutes(now)
		}
		sites = append(sites, s)
	}
	connections := databaseConnections()
	// More than about eight at once only wait for the same processor core.
	most := system.Min(system.Max(usual, system.Min(8*p.CPUs, 40)), system.Max(connections/2, usual))
	out.Next = tuner.ShareSites(sites, p.SiteRoom, most, connections-10)
	sum := 0
	for _, s := range sites {
		next := out.Next[s.Domain]
		sum += next - s.Now
		row := limitRow{Domain: s.Domain, Now: s.Now, Next: next, Full: s.Full}
		if s.Busy() {
			out.Busy = append(out.Busy, s.Domain)
		}
		switch {
		case next > s.Now && s.Busy():
			row.Note = "Visitors wait, because its limit is reached."
		case next > s.Now:
			row.Note = "There is room for the usual limit."
		case next < s.Now:
			row.Note = "Quiet. Makes room for the others."
		case s.Busy() && s.Now >= most:
			row.Note = "Already has as many as help on this server. Faster pages or more processor cores would."
		case s.Busy():
			row.Note = "Needs more, but there is no memory or no database connection left."
		default:
			out.Same++
			continue
		}
		if next != s.Now {
			out.Changes++
		}
		out.Rows = append(out.Rows, row)
	}
	sort.SliceStable(out.Rows, func(i, j int) bool { return out.Rows[i].Full > out.Rows[j].Full })
	out.Helps = out.OverMB > 0 && sum < 0
	return out
}

// databaseConnections is how many the running database allows. Websites must not need
// more, or they show an error instead of a page.
func databaseConnections() int {
	if !system.FileExists(onServer(filepath.Dir(mariadbTuneFile))) {
		return 1000 // no database here
	}
	if out, err := tuneRun(mysqlBin(), "-N", "-B", "-e", "SHOW GLOBAL VARIABLES LIKE 'max_connections'"); err == nil {
		if f := strings.Fields(out); len(f) == 2 {
			if n, err := strconv.Atoi(f[1]); err == nil {
				return n
			}
		}
	}
	return 0 // not known, so nothing is raised
}

// rewritePools is replaced by the tests.
var rewritePools = func(a *App, metas []SiteMeta) { a.refreshPools(metas) }

// shareLimits gives the websites the limits that fit. PHP reads its settings again and
// finishes the pages that it is making; nothing restarts. The caller holds lockConfig.
func (a *App) shareLimits(night bool) (did []string, err error) {
	p, err := a.currentPlan()
	if err != nil {
		return nil, err
	}
	plan, limits := a.limitsNow(p), a.loadPHPLimits()
	old := limits.Limits
	limits.Limits = map[string]int{}
	metas := []SiteMeta{}
	for _, m := range a.listSiteMeta() {
		next, ok := plan.Next[m.Domain]
		if !ok {
			continue
		}
		if next != poolWorkers(p.MemMB) {
			limits.Limits[m.Domain] = next
		}
		if next != writtenWorkers(m) {
			metas = append(metas, m)
		}
	}
	if night {
		limits.Ran = time.Now().Format("2006-01-02")
	}
	if err := a.savePHPLimits(limits); err != nil {
		return nil, err
	}
	if len(metas) == 0 {
		return nil, nil
	}
	rewritePools(a, metas)
	was, busy, raised := map[string]int{}, map[string]bool{}, map[string]time.Time{}
	for _, r := range plan.Rows {
		was[r.Domain], busy[r.Domain] = r.Now, r.Full >= tuner.OftenFull
	}
	for d, at := range limits.Raised {
		if _, here := plan.Next[d]; here && time.Since(at) < keepRaised {
			raised[d] = at
		}
	}
	failed := []string{}
	for _, m := range metas {
		next := plan.Next[m.Domain]
		if now := writtenWorkers(m); now != next {
			failed = append(failed, m.Domain)
			delete(limits.Limits, m.Domain)
			if n, ok := old[m.Domain]; ok {
				limits.Limits[m.Domain] = n
			}
			continue
		}
		if busy[m.Domain] && next > was[m.Domain] {
			raised[m.Domain] = time.Now()
		}
		did = append(did, fmt.Sprintf("%s: %d before, %d now", m.Domain, was[m.Domain], next))
	}
	limits.When, limits.Did, limits.Raised = time.Now(), did, raised
	if err := a.savePHPLimits(limits); err != nil {
		return did, err
	}
	a.cache.invalidate("limits")
	if len(failed) > 0 {
		return did, fmt.Errorf("PHP did not take the new limit for %s, so the old one stays", strings.Join(failed, ", "))
	}
	return did, nil
}

// dropPHPLimits goes back to the usual limit for every website.
func (a *App) dropPHPLimits() {
	limits := a.loadPHPLimits()
	if os.Remove(a.phpLimitsPath()) != nil || len(limits.Limits) == 0 {
		return
	}
	metas := []SiteMeta{}
	for _, m := range a.listSiteMeta() {
		if limits.Limits[m.Domain] > 0 && m.User != "" && m.usesPHP() {
			metas = append(metas, m)
		}
	}
	rewritePools(a, metas)
}

func (a *App) setNightLimits(on bool) error {
	limits := a.loadPHPLimits()
	limits.Night = on
	return a.savePHPLimits(limits)
}

// nightDue: between three and five in the morning, once.
func (l phpLimits) nightDue(now time.Time) bool {
	return l.Night && now.Hour() >= 3 && now.Hour() < 5 && l.Ran != now.Format("2006-01-02")
}

func (a *App) watchPHPLimits() {
	for {
		time.Sleep(15 * time.Minute)
		a.nightLimits(time.Now())
	}
}

func (a *App) nightLimits(now time.Time) {
	if _, tuned := a.tuneState(); !tuned || !a.loadPHPLimits().nightDue(now) {
		return
	}
	var did []string
	var err error
	a.withConfigLock(func() { did, err = a.shareLimits(true) })
	status := "success"
	if err != nil {
		status = "failure"
		log.Printf("PHP limits at night: %v", err)
	}
	if len(did) > 0 || err != nil {
		a.audit("performance.night", status, limitsText(did))
	}
}

// limitNotice is for Home. It is quiet when a button would not change anything.
func (a *App) limitNotice() string {
	if v, ok := a.cache.get("limits"); ok {
		return v.(string)
	}
	text := ""
	if _, tuned := a.tuneState(); tuned {
		if p, err := a.currentPlan(); err == nil {
			plan := a.limitsNow(p)
			raise := []string{}
			for _, r := range plan.Rows {
				if r.Next > r.Now && r.Full >= tuner.OftenFull {
					raise = append(raise, r.Domain)
				}
			}
			switch {
			case len(raise) == 1:
				text = raise[0] + " keeps reaching its PHP limit."
			case len(raise) > 1:
				text = fmt.Sprintf("%d websites keep reaching their PHP limit.", len(raise))
			case plan.Helps:
				text = "The websites may use more memory together than this server has."
			}
		}
	}
	a.cache.set("limits", text, 10*time.Minute)
	return text
}
