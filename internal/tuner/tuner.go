// Package tuner works out what PHP, the database, the web server and Redis may use on
// a server of a given size. It only calculates: the panel reads the server and
// writes the files.
package tuner

import (
	"fmt"
	"html/template"
	"math"
	"sort"
	"strconv"
	"strings"
)

// SiteRedisMB is how much one website may keep. It is only taken when it is used.
func SiteRedisMB(memMB int) int {
	switch {
	case memMB < 1400:
		return 32
	case memMB < 2800:
		return 64
	}
	return 128
}

// PHPUse is a PHP version that something on this server needs.
type PHPUse struct {
	Version string
	Sites   int
	Own     int  // how many of them have workers of their own
	Admin   bool // only phpMyAdmin uses it
}

// idle: every website has workers of its own, so nobody asks the shared ones.
func (u PHPUse) idle() bool { return !u.Admin && u.Own > 0 && u.Own >= u.Sites }

type Input struct {
	MemMB, CPUs   int
	PHP           []PHPUse
	Redis, Apache bool
	OwnRedis      int // websites with their own Redis
	OwnApache     int // websites with their own Apache
	ApacheWAF     int // how many of those have ModSecurity
	OwnWorkers    int // how many visitors PHP answers at once for all websites with their own user
	AppsMB        int // what the apps of websites may use
	Apps          int // how many there are
	// PeakConnections is the most database connections seen at once.
	PeakConnections int
}

type phpShare struct {
	Version            string
	Workers, OPcacheMB int
	Admin              bool
	Idle               bool // nobody uses these workers, so they take no memory
}

// Plan holds every value the tuner decides. All sizes are in MB.
type Plan struct {
	Tier           string
	MemMB, CPUs    int
	ReserveMB      int // the system, Nginx, hostQ and room for file caching
	BufferPoolMB   int
	DBOtherMB      int // what MariaDB uses beside its buffer pool
	MaxConnections int
	TmpTableMB     int
	RedoLogMB      int // 0 keeps MariaDB's own size
	WorkerMB       int // what one PHP worker is expected to use
	SiteWorkers    int // of the websites that have their own, as they are now
	SiteRoom       int // how many of those fit beside everything else
	PHP            []phpShare
	RedisMB        int
	OwnRedisMB     int // what websites with their own Redis may use together
	AppsMB         int // for websites that are an app
	ApacheMB       int
	ApacheWorkers  int
	OnDemand       bool // PHP workers start only when a visitor comes
	SmallDB        bool // turn off what costs MariaDB memory
}

type tuneTier struct {
	name                                             string
	reserve, pool, dbOther, opcache, redis, tmp, log int
	worker, apacheMB, apacheWorkers                  int
}

func tierFor(mem int) tuneTier {
	switch {
	case mem < 700:
		return tuneTier{"512 MB", 150, 48, 70, 32, 24, 8, 0, 48, 20, 25}
	case mem < 1400:
		return tuneTier{"1 GB", 200, 128, 90, 64, 64, 16, 0, 56, 30, 50}
	case mem < 2800:
		return tuneTier{"2 GB", 320, 384, 120, 128, 128, 16, 0, 56, 40, 75}
	case mem < 6000:
		return tuneTier{"4 GB", 550, 1024, 180, 192, 256, 32, 256, 56, 60, 100}
	}
	return tuneTier{"8 GB or more", 300 + mem/10, mem * 28 / 100, 300, 256, Min(mem*6/100, 2048), 64, 512, 60, 80, 150}
}

// siteApacheMB is what the Apache of one website takes while few visitors come.
const siteApacheMB = 12

// apacheWAFMB is what the rules of ModSecurity add to it.
const apacheWAFMB = 37

// Make is deliberately careful: a visitor who waits a moment is better than
// a database that the system kills.
func Make(in Input) Plan {
	if in.CPUs < 1 {
		in.CPUs = 1
	}
	t := tierFor(in.MemMB)
	p := Plan{
		Tier: t.name, MemMB: in.MemMB, CPUs: in.CPUs, ReserveMB: t.reserve,
		BufferPoolMB: t.pool, DBOtherMB: t.dbOther, TmpTableMB: t.tmp, RedoLogMB: t.log, WorkerMB: t.worker,
		OnDemand: in.MemMB < 2800, SmallDB: in.MemMB < 2800,
	}
	if in.Redis {
		p.RedisMB = t.redis
	}
	// Few of them fill up at the same time.
	p.OwnRedisMB = in.OwnRedis * SiteRedisMB(in.MemMB) / 2
	// The rest still has to work when they are allowed more than there is.
	p.AppsMB = Min(in.AppsMB, in.MemMB/2)
	if in.Apache {
		p.ApacheMB, p.ApacheWorkers = t.apacheMB+in.OwnApache*siteApacheMB+in.ApacheWAF*apacheWAFMB, t.apacheWorkers
	}
	uses := append([]PHPUse{}, in.PHP...)
	if len(uses) == 0 {
		uses = []PHPUse{{Version: "8.4", Admin: true}}
	}
	sort.Slice(uses, func(i, j int) bool { return uses[i].Version < uses[j].Version })
	free := in.MemMB - p.ReserveMB - p.BufferPoolMB - p.DBOtherMB - p.RedisMB - p.OwnRedisMB - p.AppsMB - p.ApacheMB
	for _, u := range uses {
		s := phpShare{Version: u.Version, Workers: 1, OPcacheMB: t.opcache, Admin: u.Admin, Idle: u.idle()}
		if u.Admin {
			s.OPcacheMB = Max(t.opcache/4, 16)
		}
		free -= s.OPcacheMB
		p.PHP = append(p.PHP, s)
	}
	// A small server that runs a lot gets less room for stored database pages, so
	// that there is still one worker for each PHP version.
	if short := len(uses)*p.WorkerMB - free; short > 0 {
		less := Min(short, Max(p.BufferPoolMB-48, 0))
		p.BufferPoolMB -= less
		free += less
	}
	// One WordPress takes about 20 MB of compiled code. When the room is full, PHP
	// does not throw anything out: every website that came later is compiled again
	// for each visitor, and is several times slower. So it grows with the websites,
	// as long as three workers are left, or more with several versions of PHP. Memory is only taken when it is filled.
	most := Min(in.MemMB/4, 512)
	for i, u := range uses {
		s := &p.PHP[i]
		for !u.Admin && s.OPcacheMB < u.Sites*24+16 && s.OPcacheMB+32 <= most && free-32 >= (len(uses)+2)*p.WorkerMB {
			s.OPcacheMB += 32
			free -= 32
		}
	}
	// Websites with workers of their own come first. The shared ones keep at least half
	// of the room while a website still needs them.
	fit := Max(free/p.WorkerMB, 0)
	workers := Min(Max(fit-in.OwnWorkers, (fit+1)/2), 20*in.CPUs)
	// Everybody has one. The rest goes, one at a time, to whoever has the most
	// websites for each worker. phpMyAdmin counts for little.
	for given := len(uses); given < workers; given++ {
		best, most := -1, 0.0
		for i, u := range uses {
			if u.idle() {
				continue
			}
			weight := math.Max(float64(u.Sites-u.Own), 1)
			if u.Admin {
				if weight = 0.5; p.PHP[i].Workers >= 3 && len(uses) > 1 {
					continue
				}
			}
			if v := weight / float64(p.PHP[i].Workers); v > most {
				best, most = i, v
			}
		}
		if best < 0 {
			break
		}
		p.PHP[best].Workers++
	}
	p.SiteWorkers, p.SiteRoom = in.OwnWorkers, Max(fit-p.sharedWorkers(), 0)
	// Every PHP worker holds one connection, some hold two; commands and backups
	// need a few as well.
	p.MaxConnections = Max(30, 2*p.Workers()+15)
	// Websites with their own user have workers of their own. Every connection can take
	// memory, so a server that is full of them stops somewhere.
	if in.OwnWorkers+in.Apps > 0 { // and room for a website that needs more later
		need := in.OwnWorkers
		if need > 0 {
			need = Max(need, Min(p.SiteRoom, 20*in.CPUs))
		}
		// An app keeps some open all the time, usually up to ten.
		p.MaxConnections = Max(p.MaxConnections, Min(need+10*in.Apps+15, in.MemMB/16))
	}
	if in.PeakConnections > 0 {
		p.MaxConnections = Max(p.MaxConnections, in.PeakConnections+10)
	}
	p.MaxConnections = Min(p.MaxConnections, 500)
	return p
}

func Min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func Max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (p Plan) Workers() int {
	n := 0
	for _, s := range p.PHP {
		n += s.Workers
	}
	return n
}

// sharedWorkers leaves out those that nobody uses.
func (p Plan) sharedWorkers() int {
	n := 0
	for _, s := range p.PHP {
		if !s.Idle {
			n += s.Workers
		}
	}
	return n
}

func (p Plan) PHPMB() int {
	n := (p.sharedWorkers() + p.SiteWorkers) * p.WorkerMB
	for _, s := range p.PHP {
		n += s.OPcacheMB
	}
	return n
}

func (p Plan) DBMB() int { return p.BufferPoolMB + p.DBOtherMB }

func (p Plan) TotalMB() int {
	return p.ReserveMB + p.DBMB() + p.PHPMB() + p.RedisMB + p.OwnRedisMB + p.AppsMB + p.ApacheMB
}

func (p Plan) FreeMB() int { return p.MemMB - p.TotalMB() }

func (p Plan) Share(version string) (phpShare, bool) {
	for _, s := range p.PHP {
		if s.Version == version {
			return s, true
		}
	}
	return phpShare{}, false
}

// ---- The files -------------------------------------------------------------

const Mark = "hostQ managed: written by the tuner (hostq tune). To go back: hostq tune --undo"

// PHPPoolConf changes the standard pool from a second file, which PHP reads as
// a continuation of the first one. The packaged file stays as it is.
func (p Plan) PHPPoolConf(version string, ownPool bool) string {
	s, used := p.Share(version)
	if !used {
		s.Workers = 2 // off; this holds until the tuner shares the memory again
	}
	b := "; " + Mark + "\n"
	if ownPool {
		return b + "; www.conf has numbers of its own, so nothing is changed here.\n"
	}
	// No process.max: PHP counts the waiting workers of all separated websites
	// towards it, and the website that asks last gets none at all.
	b += "[www]\n"
	if p.OnDemand || !used || s.Workers < 4 {
		b += fmt.Sprintf("pm = ondemand\npm.max_children = %d\npm.process_idle_timeout = 30s\n", s.Workers)
	} else {
		b += fmt.Sprintf("pm = dynamic\npm.max_children = %d\npm.start_servers = 2\npm.min_spare_servers = 2\npm.max_spare_servers = %d\n", s.Workers, Min(Max(3, s.Workers/4), s.Workers))
	}
	return b + "pm.max_requests = 500\n"
}

// PHPIni sizes the memory that keeps compiled PHP code. The JIT compiler stays
// off: it helps calculations, not websites that wait for a database.
func (p Plan) PHPIni(version string, own map[string]bool) string {
	mb := 32
	if s, ok := p.Share(version); ok {
		mb = s.OPcacheMB
	}
	strs, files := 8, 10000
	if mb >= 128 {
		strs, files = 16, 20000
	}
	b := "; " + Mark + "\n"
	for _, kv := range [][2]string{
		{"opcache.enable", "1"},
		{"opcache.memory_consumption", fmt.Sprint(mb)},
		{"opcache.interned_strings_buffer", fmt.Sprint(strs)},
		{"opcache.max_accelerated_files", fmt.Sprint(files)},
		{"opcache.validate_timestamps", "1"},
		{"opcache.revalidate_freq", "2"},
		{"opcache.jit", "disable"},
		{"opcache.jit_buffer_size", "0"},
		{"realpath_cache_size", "4096K"},
		{"realpath_cache_ttl", "120"},
	} {
		if !own[kv[0]] {
			b += kv[0] + " = " + kv[1] + "\n"
		}
	}
	return b
}

// MariaDBConf leaves innodb_flush_log_at_trx_commit alone (no order may be lost
// in a crash) and does not turn on skip_name_resolve: database users here are
// made for "localhost", and apps that connect to 127.0.0.1 would be refused.
func (p Plan) MariaDBConf(own map[string]bool) string {
	b := "# " + Mark + "\n[mysqld]\n"
	set := [][2]string{
		{"innodb_buffer_pool_size", fmt.Sprintf("%dM", p.BufferPoolMB)},
		{"max_connections", fmt.Sprint(p.MaxConnections)},
		// One website cannot take them all. This does not count for root.
		{"max_user_connections", fmt.Sprint(p.MaxConnections * 2 / 3)},
		{"tmp_table_size", fmt.Sprintf("%dM", p.TmpTableMB)},
		{"max_heap_table_size", fmt.Sprintf("%dM", p.TmpTableMB)},
	}
	if p.RedoLogMB > 0 {
		set = append(set, [2]string{"innodb_log_file_size", fmt.Sprintf("%dM", p.RedoLogMB)})
	}
	if p.SmallDB {
		set = append(set, [][2]string{{"performance_schema", "OFF"}, {"key_buffer_size", "16M"}, {"aria_pagecache_buffer_size", "32M"}}...)
	}
	for _, kv := range set {
		if !own[kv[0]] {
			b += kv[0] + " = " + kv[1] + "\n"
		}
	}
	return b
}

// NginxConf is read inside http { }. own names what the operator has set there
// already: Nginx refuses most of these twice.
func (p Plan) NginxConf(own map[string]bool) string {
	if own["fastcgi_buffers"] || own["fastcgi_buffer_size"] || own["fastcgi_busy_buffers_size"] {
		own["fastcgi_buffers"], own["fastcgi_buffer_size"] = true, true // they depend on each other
	}
	b := "# " + Mark + "\n"
	for _, kv := range [][2]string{
		{"gzip", "on"},
		{"gzip_comp_level", "4"},
		{"gzip_min_length", "1024"},
		{"gzip_vary", "on"},
		{"gzip_proxied", "any"},
		{"gzip_types", "text/plain text/css text/xml text/javascript application/javascript application/x-javascript application/json application/ld+json application/manifest+json application/xml application/rss+xml application/atom+xml image/svg+xml font/ttf font/otf application/vnd.ms-fontobject application/wasm"},
		{"keepalive_timeout", "30s"},
		{"reset_timedout_connection", "on"},
		// Errors are not kept, and the rest only for moments, so that new and
		// edited files show up at once.
		{"open_file_cache", "max=2000 inactive=20s"},
		{"open_file_cache_valid", "5s"},
		{"open_file_cache_min_uses", "2"},
		// The usual 4 KB is too small for the headers of some plugins, which
		// then end in a 502 error.
		{"fastcgi_buffer_size", "16k"},
		{"fastcgi_buffers", "16 16k"},
	} {
		if !own[kv[0]] {
			b += kv[0] + " " + kv[1] + ";\n"
		}
	}
	return b
}

const NginxMainConf = "# " + Mark + "\nworker_rlimit_nofile 8192;\n"

func (p Plan) ApacheConf() string {
	per := 25
	return fmt.Sprintf(`# %s
KeepAlive On
KeepAliveTimeout 2
<IfModule mpm_event_module>
    StartServers 1
    ServerLimit %d
    ThreadsPerChild %d
    MinSpareThreads 5
    MaxSpareThreads 35
    MaxRequestWorkers %d
    MaxConnectionsPerChild 2000
</IfModule>
<IfModule mpm_prefork_module>
    StartServers 2
    MinSpareServers 2
    MaxSpareServers 5
    MaxRequestWorkers %d
    MaxConnectionsPerChild 1000
</IfModule>
`, Mark, p.ApacheWorkers/per+2, per, p.ApacheWorkers, Max(10, p.ApacheWorkers/5))
}

func (p Plan) RedisConf(policy string, mb int) string {
	return fmt.Sprintf("# %s\nmaxmemory %dmb\nmaxmemory-policy %s\n", Mark, mb, policy)
}

func SysctlConf(set [][2]string) string {
	b := "# " + Mark + "\n"
	for _, kv := range set {
		b += kv[0] + " = " + kv[1] + "\n"
	}
	return b
}

const (
	MariaDBUnitConf = "# " + Mark + "\n# When memory runs out, the system ends something else before the database.\n[Service]\nOOMScoreAdjust=-600\n"
	PHPUnitConf     = "# " + Mark + "\n# When one worker is ended for using too much memory, the others carry on.\n[Service]\nOOMPolicy=continue\n"
)

// ---- What the operator has set ----------------------------------------------

// IniKeys lists the settings in an ini file, or in one of its sections.
func IniKeys(text string, sections ...string) map[string]bool {
	keys, in := map[string]bool{}, len(sections) == 0
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' || line[0] == '!' {
			continue
		}
		if line[0] == '[' {
			if len(sections) > 0 {
				in = false
				for _, s := range sections {
					in = in || strings.HasPrefix(line, "["+s)
				}
			}
			continue
		}
		if in {
			if i := strings.IndexAny(line, "= \t"); i > 0 {
				line = line[:i]
			}
			// MariaDB reads max-connections and max_connections as the same.
			keys[strings.ReplaceAll(strings.TrimPrefix(line, "loose_"), "-", "_")] = true
		}
	}
	return keys
}

// HTTPDirectives lists the names of the directives directly inside http { }.
// Files from conf.d are inside it already.
func HTTPDirectives(text string, inHTTP bool) map[string]bool {
	names, stack, word, first := map[string]bool{}, []string{}, "", ""
	end := func() {
		if first == "" {
			first = word
		}
		word = ""
	}
	var quote rune
	comment := false
	for _, c := range text {
		switch {
		case comment:
			comment = c != '\n'
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#' && word == "":
			comment = true
		case c == ';' || c == '{':
			end()
			if inHTTP && len(stack) == 0 || !inHTTP && len(stack) == 1 && stack[0] == "http" {
				names[first] = true
			}
			if c == '{' {
				stack = append(stack, first)
			}
			first = ""
		case c == '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			word, first = "", ""
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			if word != "" {
				end()
			}
		default:
			word += string(c)
		}
	}
	return names
}

// BudgetRow is one line of the memory budget.
type BudgetRow struct {
	Name, Note string
	LimitMB    int
	Percent    int          // of all memory
	Color      template.CSS // the name of a colour of the panel
	Now        string
}

func SizeText(mb int) string {
	if mb >= 1024 {
		return strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64) + " GB"
	}
	return strconv.Itoa(mb) + " MB"
}

func (p Plan) Budget(now map[string]int) []BudgetRow {
	used := func(kinds ...string) string {
		kb := 0
		for _, k := range kinds {
			kb += now[k]
		}
		if kb == 0 {
			return "not running"
		}
		return SizeText((kb + 512) / 1024)
	}
	workers, plural := p.sharedWorkers()+p.SiteWorkers, "s"
	if workers == 1 {
		plural = ""
	}
	rows := []BudgetRow{
		{Name: "PHP", Note: fmt.Sprintf("%d worker%s at once, about %d MB each", workers, plural, p.WorkerMB), LimitMB: p.PHPMB(), Color: "--c-purple", Now: used("php")},
		{Name: "MariaDB", Note: fmt.Sprintf("%s for data, %d connections", SizeText(p.BufferPoolMB), p.MaxConnections), LimitMB: p.DBMB(), Color: "--brand-2", Now: used("db")},
	}
	if p.OwnRedisMB > 0 {
		row := BudgetRow{Name: "Redis of websites", Note: "for those that have their own", LimitMB: p.OwnRedisMB, Color: "--c-salmon"}
		if p.RedisMB == 0 { // all that runs is theirs
			row.Now = used("redis")
		}
		rows = append(rows, row)
	}
	if p.AppsMB > 0 {
		rows = append(rows, BudgetRow{Name: "Apps", Note: "websites with Node.js or Python", LimitMB: p.AppsMB, Color: "--ok", Now: used("apps")})
	}
	if p.RedisMB > 0 {
		rows = append(rows, BudgetRow{Name: "Redis", Note: "oldest entries go first when it is full", LimitMB: p.RedisMB, Color: "--c-salmon", Now: used("redis")})
	}
	if p.ApacheMB > 0 {
		rows = append(rows, BudgetRow{Name: "Apache", Note: fmt.Sprintf("%d requests at once", p.ApacheWorkers), LimitMB: p.ApacheMB, Color: "--c-cyan", Now: used("apache")})
	}
	note := "kept free, also for files that Linux remembers"
	if now["hostq"] > 0 {
		note = "hostQ itself uses " + used("hostq")
	}
	rows = append(rows, BudgetRow{Name: "System, Nginx and hostQ", Note: note, LimitMB: p.ReserveMB, Color: "--ink-muted", Now: used("nginx", "hostq")})
	for i := range rows {
		rows[i].Percent = rows[i].LimitMB * 100 / Max(p.MemMB, p.TotalMB())
	}
	return rows
}
