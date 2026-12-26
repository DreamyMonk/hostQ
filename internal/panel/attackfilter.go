package panel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The basic attack filter. Nginx refuses addresses that only an attacker opens,
// and hostQ blocks a visitor for a while who keeps trying. It is made to be cheap
// and to stay out of the way: it looks at the address of a page, not at what
// somebody sends in a form, so that writing about SQL in a shop still works. It
// does not replace updates of WordPress and its plugins.
//
// It is off until somebody turns it on for a website.

var (
	filterPath = "/etc/nginx/conf.d/hostq-filter.conf"
	filterLog  = filepath.Join(nginxLogDir, "hostq-filter.log")
)

const (
	filterTries  = 10               // so many refused addresses
	filterWindow = 10 * time.Minute // within this time
	filterFirst  = time.Hour        // block for so long
	filterAgain  = 24 * time.Hour   // and somebody who comes back within a week
	filterMemory = 7 * 24 * time.Hour
	filterMax    = 2000 // blocked at once
	filterAttack = 200  // refused in ten minutes is worth a message
	adminMemory  = 30 * 24 * time.Hour
)

// Every rule names what only an attacker writes. None of them has parts that can
// match the same text in several ways, which would make a long address slow.
const filterRules = `# hostQ managed. The basic attack filter, see attackfilter.go.
map $args $hostq_probe_args {
    default "";
    "~*(?:%27|'|%22|\)|%29|[0-9])(?:%20|\+|%0a|%09|/\*[^*]{0,20}\*/){0,20}union(?:%20|\+|%0a|%09|/\*[^*]{0,20}\*/){1,20}(?:all(?:%20|\+){1,5})?(?:select|\(|%28)" sql;
    "~*(?:%27|')(?:%20|\+){1,5}(?:or|and)(?:%20|\+){1,5}(?:%27|')?[0-9a-z]{1,10}(?:%27|')?(?:%20|\+){0,3}(?:=|%3d)" sql;
    "~*(?:sleep|benchmark|extractvalue|updatexml|load_file)(?:\(|%28)(?:[0-9'%]|0x)" sql;
    "~*information_schema" sql;
    "~*(?:<|%3c)(?:%20|\+|/|%2f){0,5}(?:script|iframe|svg|object|embed)(?:[^a-z]|$)" script;
    "~*(?:%20|\+|%22|%27|/|%2f)on(?:error|load|mouseover|focus)(?:%20|\+){0,5}(?:=|%3d)" script;
    "~*(?:\.|%2e){2}(?:/|%2f|\\\\|%5c)(?:\.|%2e){2}(?:/|%2f|\\\\|%5c)" path;
    "~*etc(?:/|%2f)passwd" path;
    "~*(?:/|%2f)wp-config\.php" path;
    "~*=(?:php|phar|expect|data|zip|glob)(?::|%3a)(?:/|%2f){2}" code;
    "~*(?:<|%3c)(?:\?|%3f)(?:php|=|%3d)" code;
    "~*(?:\$|%24)(?:\{|%7b)jndi" code;
    "~*allow_url_include" code;
}
map $http_user_agent $hostq_probe_tool {
    default $hostq_probe_args;
    "~*(?:sqlmap|nikto|nuclei|acunetix|masscan|zgrab|gobuster|dirbuster)" tool;
}
map $uri $hostq_probe {
    default $hostq_probe_tool;
    "~*\.(?:sql|sql\.gz|sql\.zip|bak|swp)$" file;
    "~*/wp-config\.(?:php.+|txt|inc|old|save)$" file;
    "~*/\.(?:env|git|svn|hg|aws|ssh)(?:[./]|$)" file;
    "~*/(?:nginx\.conf|php\.ini|eval-stdin\.php)$" file;
}
map $uri $hostq_page_visitor {
    default $binary_remote_addr;
    "~*\.(?:css|js|mjs|map|jpe?g|png|gif|webp|avif|svg|ico|woff2?|ttf|otf|eot|mp4|webm|mp3)$" "";
}
limit_req_zone $hostq_page_visitor zone=HOSTQ_FLOOD:4m rate=10r/s;
log_format hostq_filter "$time_iso8601\t$remote_addr\t$server_name\t$hostq_probe\t$request_method $request_uri";
geo $hostq_blocked {
    default 0;
`

// filterKinds says what a rule means.
var filterKinds = map[string]string{
	"sql": "Tried to reach the database", "script": "Tried to put a script into a page", "path": "Tried to read files of the server",
	"code": "Tried to run a program", "file": "Looked for backups or passwords", "tool": "A program that searches for holes",
}

type filterBlock struct {
	Addr  string    `json:"addr"` // an address, or a /64 of IPv6
	Until time.Time `json:"until"`
	Site  string    `json:"site"`
	Kind  string    `json:"kind"`
	Times int       `json:"times"`
}

func (b filterBlock) What() string { return filterKinds[b.Kind] }
func (b filterBlock) Show() string { return strings.TrimSuffix(b.Addr, "/32") }

type filterState struct {
	Blocks []filterBlock         `json:"blocks,omitempty"` // also those that ended within a week
	Admins map[string]time.Time  `json:"admins,omitempty"` // where administrators signed in from
	Waves  map[string]filterWave `json:"waves,omitempty"`  // websites whose visitors are checked
}

type filterTry struct {
	since time.Time
	count int
}

// filtering is what the watcher remembers between two looks.
var filtering = struct {
	mu     sync.Mutex
	offset int64
	tries  map[string]*filterTry
	recent map[string][]int // refused requests of a website in the last minutes
	admins map[string]time.Time
}{offset: -1, tries: map[string]*filterTry{}, recent: map[string][]int{}, admins: map[string]time.Time{}}

func (a *App) filterFile() string { return filepath.Join(a.cfg.DataDir, "attack-filter.json") }

func (a *App) loadFilter() (s filterState) {
	if data, err := os.ReadFile(a.filterFile()); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

func (a *App) saveFilter(s filterState) error {
	data, _ := json.Marshal(s)
	return writeFileAtomic(a.filterFile(), data, 0600)
}

// filterConf adds the addresses that are blocked now.
func (a *App) filterConf(s filterState, now time.Time) string {
	list := []string{}
	for _, b := range s.Blocks {
		if _, err := netip.ParsePrefix(b.Addr); err == nil && now.Before(b.Until) {
			list = append(list, "    "+b.Addr+" 1;\n")
		}
	}
	sort.Strings(list)
	return filterRules + strings.Join(list, "") + "}\n" + a.waveConf(s, now)
}

// ensureFilter runs at the start, before any website may use the names in it.
func (a *App) ensureFilter() {
	if err := ensureNginxPart(filterPath, a.filterConf(a.loadFilter(), time.Now())); err != nil {
		log.Printf("attack filter: %v", err)
	}
}

// filterLines are for the server block of a website.
func filterLines(web WebRules, extra string) string {
	if !web.Filter || !fileExists(filterPath) {
		return ""
	}
	lines := `    if ($hostq_blocked) { return 403; }
    if ($hostq_probe) { return 403; }
    access_log ` + filepath.ToSlash(filterLog) + ` hostq_filter if=$hostq_probe;
`
	if !strings.Contains(extra, "limit_req_status") {
		lines += "    limit_req zone=HOSTQ_FLOOD burst=100 nodelay;\n"
		if web.FreeLogins || !fileExists(loginLimitPath) { // otherwise loginRules says it
			lines += "    limit_req_status 429;\n"
		}
	}
	return lines
}

// ---- Who is blocked -------------------------------------------------------------

// blockRange is what gets blocked for an address: with IPv6, one connection has
// a whole /64 to choose from.
func blockRange(ip string) (string, bool) {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "", false
	}
	addr = addr.Unmap().WithZone("")
	bits := 32
	if addr.Is6() {
		bits = 64
	}
	p, err := addr.Prefix(bits)
	return p.String(), err == nil
}

// neverBlocked protects the people who run this server, the server itself and
// whatever stands in front of it.
func (a *App) neverBlocked(ip string, s filterState, now time.Time) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsUnspecified() || isCloudflare(ip) {
		return true
	}
	mine, _ := blockRange(ip)
	for admin, seen := range s.Admins {
		if r, ok := blockRange(admin); ok && r == mine && now.Sub(seen) < adminMemory {
			return true
		}
	}
	for _, e := range a.loadAdminAllowlist().Entries {
		if ipMatchesEntry(ip, e.CIDR) {
			return true
		}
	}
	own, _ := net.InterfaceAddrs()
	for _, o := range own {
		if n, ok := o.(*net.IPNet); ok && n.IP.Equal(net.ParseIP(ip)) {
			return true
		}
	}
	return searchEngine(ip)
}

// searchEngine asks the name service whether an address belongs to Google or
// Bing. They follow every link, also one that somebody made to get them blocked.
var searchEngine = func(ip string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(ctx, ip)
	if err != nil {
		return false
	}
	for _, name := range names {
		n := strings.ToLower(strings.TrimSuffix(name, "."))
		if !strings.HasSuffix(n, ".googlebot.com") && !strings.HasSuffix(n, ".google.com") && !strings.HasSuffix(n, ".search.msn.com") {
			continue
		}
		// Anybody can give an address such a name. Only the owner of the name can
		// make it lead back.
		if back, err := net.DefaultResolver.LookupHost(ctx, n); err == nil && hasString(back, ip) {
			return true
		}
	}
	return false
}

// knowAdmin remembers where an administrator works from. The watcher saves it and
// frees that address.
func knowAdmin(ip string, now time.Time) {
	if net.ParseIP(ip) == nil {
		return
	}
	filtering.mu.Lock()
	defer filtering.mu.Unlock()
	if len(filtering.admins) < 1000 {
		filtering.admins[ip] = now
	}
}

// addAdmins puts the addresses into the state. It reports whether that is news.
func (s *filterState) addAdmins(seen map[string]time.Time, now time.Time) (news bool) {
	if s.Admins == nil {
		s.Admins = map[string]time.Time{}
	}
	for ip, at := range s.Admins {
		if now.Sub(at) > adminMemory {
			delete(s.Admins, ip)
			news = true
		}
	}
	for ip, at := range seen {
		if at.Sub(s.Admins[ip]) > 12*time.Hour {
			s.Admins[ip], news = at, true
		}
		mine, _ := blockRange(ip)
		if left := withoutBlock(*s, mine, ""); len(left.Blocks) != len(s.Blocks) {
			s.Blocks, news = left.Blocks, true
		}
	}
	return news
}

func withoutBlock(s filterState, addr, site string) filterState {
	kept := []filterBlock{}
	for _, b := range s.Blocks {
		if b.Addr != addr || site != "" && b.Site != site {
			kept = append(kept, b)
		}
	}
	s.Blocks = kept
	return s
}

// applyFilter saves the state and tells Nginx. The caller holds the configuration
// lock.
func (a *App) applyFilter(s filterState, now time.Time) error {
	if err := a.saveFilter(s); err != nil {
		return err
	}
	if !fileExists(filterPath) {
		return nil
	}
	return ensureNginxPart(filterPath, a.filterConf(s, now))
}

// ---- Watching -------------------------------------------------------------------

func (a *App) watchFilter() {
	if info, err := os.Stat(filterLog); err == nil {
		filtering.offset = info.Size()
	} else {
		filtering.offset = 0
	}
	for {
		time.Sleep(time.Minute) // every change makes Nginx load its settings again
		func() {
			defer func() {
				if p := recover(); p != nil {
					noteCrash("Attack filter", p)
				}
			}()
			if err := a.filterLook(time.Now()); err != nil {
				log.Printf("attack filter: %v", err)
			}
		}()
	}
}

type filterHit struct{ When, IP, Site, Kind, What string }

func readHit(line string) (h filterHit, ok bool) {
	f := strings.SplitN(line, "\t", 5)
	if len(f) != 5 || filterKinds[f[3]] == "" {
		return h, false
	}
	return filterHit{When: f[0], IP: f[1], Site: f[2], Kind: f[3], What: f[4]}, true
}

// filterLook reads what was refused since the last time and blocks who tries on.
func (a *App) filterLook(now time.Time) error {
	filtering.mu.Lock()
	counts, block := map[string]int{}, map[string]filterHit{}
	for i := 0; i < 16; i++ {
		chunk, err := readLog(filterLog, filtering.offset)
		if err != nil || !chunk.Exists {
			break
		}
		for _, line := range chunk.Lines {
			h, ok := readHit(line)
			if !ok {
				continue
			}
			counts[h.Site]++
			key, ok := blockRange(h.IP)
			if !ok {
				continue
			}
			t := filtering.tries[key]
			if t == nil || now.Sub(t.since) > filterWindow {
				if len(filtering.tries) >= 20000 { // an attack from everywhere must not fill the memory
					filtering.tries = map[string]*filterTry{}
				}
				t = &filterTry{since: now}
				filtering.tries[key] = t
			}
			if t.count++; t.count >= filterTries {
				block[key] = h
				delete(filtering.tries, key)
			}
		}
		done := chunk.Offset == filtering.offset || len(chunk.Lines) == 0
		filtering.offset = chunk.Offset
		if done {
			break
		}
	}
	for key, t := range filtering.tries {
		if now.Sub(t.since) > filterWindow {
			delete(filtering.tries, key)
		}
	}
	for site := range filtering.recent {
		if _, ok := counts[site]; !ok {
			counts[site] = 0
		}
	}
	for site, n := range counts {
		last := append(filtering.recent[site], n)
		if len(last) > 10 {
			last = last[len(last)-10:]
		}
		if filtering.recent[site] = last; sumOf(last) == 0 {
			delete(filtering.recent, site)
		}
	}
	admins := filtering.admins
	filtering.admins = map[string]time.Time{}
	filtering.mu.Unlock()

	s := a.loadFilter()
	news := s.addAdmins(admins, now)
	if len(block)+len(s.Blocks) == 0 && !news {
		return nil
	}
	// The name service may be slow, so this is asked before anything is locked.
	for key, h := range block {
		if a.neverBlocked(h.IP, s, now) {
			delete(block, key)
		}
	}
	var err error
	a.withConfigLock(func() {
		s := a.loadFilter()
		news := s.addAdmins(admins, now)
		kept, changed := []filterBlock{}, news || len(block) > 0
		for _, b := range s.Blocks {
			h, again := block[b.Addr]
			switch {
			case again:
				b.Times, b.Until, b.Site, b.Kind = b.Times+1, now.Add(filterAgain), h.Site, h.Kind
				delete(block, b.Addr)
			case now.Sub(b.Until) > filterMemory:
				changed = true
				continue
			}
			kept = append(kept, b)
		}
		said := 0
		for key, h := range block {
			kept = append(kept, filterBlock{Addr: key, Until: now.Add(filterFirst), Site: h.Site, Kind: h.Kind, Times: 1})
			if said++; said <= 20 { // the log must stay readable
				a.audit("filter.block", "success", h.Site+": "+key)
			}
		}
		sort.SliceStable(kept, func(i, j int) bool { return kept[i].Until.After(kept[j].Until) })
		if len(kept) > filterMax {
			kept = kept[:filterMax]
		}
		s.Blocks = kept
		if changed {
			err = a.applyFilter(s, now)
		} else if fileExists(filterPath) { // some may have ended
			err = ensureNginxPart(filterPath, a.filterConf(s, now))
		}
	})
	return err
}

func sumOf(list []int) (n int) {
	for _, v := range list {
		n += v
	}
	return n
}

// attackProblems are for the alerts.
func attackProblems() map[string]problem {
	filtering.mu.Lock()
	defer filtering.mu.Unlock()
	found := map[string]problem{}
	for site, last := range filtering.recent {
		if n := sumOf(last); n >= filterAttack {
			found["attack "+site] = problem{Title: site + " is being attacked", At: true,
				Text: fmt.Sprintf("hostQ refused %d harmful requests in the last ten minutes and blocks the addresses that keep trying. The website stays online. Check that WordPress and its plugins are up to date.", n)}
		}
	}
	return found
}

// ---- The page -------------------------------------------------------------------

type FilterView struct {
	On, Ready bool
	Wave      filterWave // visitors are checked
	Fits      bool
	Blocks    []filterBlock
	Hits      []filterHit
}

func (h filterHit) Means() string { return filterKinds[h.Kind] }

func (a *App) filterView(site Site, web WebRules) FilterView {
	domain := site.Domain
	v, now := FilterView{On: web.Filter, Ready: fileExists(filterPath)}, time.Now()
	if !v.On {
		return v
	}
	s := a.loadFilter()
	if w := s.Waves[domain]; now.Before(w.Until) {
		w.Until = w.Until.Local()
		v.Wave = w
	}
	own, _ := os.ReadFile(a.ownRulesPath(domain))
	v.Fits = waveFits(web, site.Backend, a.loadExtraNginx(domain)+string(own))
	for _, b := range s.Blocks {
		if b.Site == domain && now.Before(b.Until) && len(v.Blocks) < 50 {
			b.Until = b.Until.Local()
			v.Blocks = append(v.Blocks, b)
		}
	}
	chunk, _ := readLog(filterLog, -1)
	for i := len(chunk.Lines) - 1; i >= 0 && len(v.Hits) < 20; i-- {
		if h, ok := readHit(chunk.Lines[i]); ok && h.Site == domain {
			if t, err := time.Parse(time.RFC3339, h.When); err == nil {
				h.When = t.Local().Format("2 Jan, 15:04")
			}
			h.What = tailCut(h.What, 160)
			v.Hits = append(v.Hits, h)
		}
	}
	return v
}

// unblock frees an address that this website's visitors were blocked for.
func (a *App) unblock(site Site, addr string) error {
	s := a.loadFilter()
	left := withoutBlock(s, addr, site.Domain)
	if len(left.Blocks) == len(s.Blocks) {
		return errors.New("this address is not blocked any more")
	}
	return a.applyFilter(left, time.Now())
}

const filterTemplates = `
{{define "filtercard"}}{{$f := .Filter}}{{$d := .Site.Domain}}<div class="card"><h3>Attack filter <span class="badge{{if $f.On}} ok{{end}}">{{if $f.On}}{{icon "check"}} on{{else}}off{{end}}</span></h3>
  <p>Refuses addresses that only attackers open, slows down visitors who open far too many pages, and blocks those who keep trying: for one hour, or for a day if they go on. It does not make the website slower.</p>
  <p class="muted">It is a basic protection. It does not see what is sent in forms and does not replace updates of WordPress and plugins. Your own address and those of Google and Bing are never blocked.</p>
  {{if or $f.On $f.Ready}}<form method="post" action="/site-tool" data-busy="Saving…"><input type="hidden" name="domain" value="{{$d}}">
  {{if $f.On}}<button class="btn" name="action" value="web-filter-off">Turn off</button>{{else}}<button class="btn primary" name="action" value="web-filter-on">{{icon "shield"}} Turn on</button>{{end}}</form>
  {{else}}<p class="muted">The web server here does not support it yet.</p>{{end}}
  {{if $f.On}}{{if $f.Fits}}<hr class="sep"><p><b>Very many visitors at once</b> <span class="badge{{if $f.Wave.Token}} warn{{end}}">{{if $f.Wave.Token}}visitors are checked{{else}}watching{{end}}</span></p>
  <p class="muted">When the website can no longer keep up, new visitors see a check for about a second. Simple attack programs do not pass it. Stored pages stay open to everybody. It ends by itself after ten calm minutes.</p>
  <form method="post" action="/site-tool" data-busy="Working…"><input type="hidden" name="domain" value="{{$d}}">
  {{if $f.Wave.Token}}<p>On since {{$f.Wave.Since.Local.Format "15:04"}}, at least until {{$f.Wave.Until.Format "15:04"}}.</p><button class="btn" name="action" value="web-wave-off">Stop checking</button>{{else}}<button class="btn" name="action" value="web-wave-on" data-confirm="Check every new visitor of {{$d}} for one hour?">Check visitors now</button>{{end}}</form>{{end}}
  <hr class="sep"><p><b>Blocked now</b></p>
  {{if $f.Blocks}}<div style="overflow-x:auto"><table><thead><tr><th>Address</th><th>Why</th><th>Until</th><th></th></tr></thead><tbody>
  {{range $f.Blocks}}<tr><td class="mono">{{.Show}}</td><td>{{.What}}</td><td>{{.Until.Format "2 Jan, 15:04"}}</td><td class="right-col"><form method="post" action="/site-tool"><input type="hidden" name="domain" value="{{$d}}"><input type="hidden" name="addr" value="{{.Addr}}"><button class="btn mini" name="action" value="web-unblock">Unblock</button></form></td></tr>{{end}}</tbody></table></div>
  {{else}}<p class="muted">Nobody.</p>{{end}}
  <p><b>Refused last</b></p>
  {{if $f.Hits}}<div style="overflow-x:auto"><table><thead><tr><th>When</th><th>Address</th><th>What it was</th><th>Request</th></tr></thead><tbody>
  {{range $f.Hits}}<tr><td>{{.When}}</td><td class="mono">{{.IP}}</td><td>{{.Means}}</td><td class="mono" style="overflow-wrap:anywhere">{{.What}}</td></tr>{{end}}</tbody></table></div>
  {{else}}<p class="muted">Nothing yet.</p>{{end}}{{end}}</div>{{end}}
`
