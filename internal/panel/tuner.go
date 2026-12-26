package panel

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

// The tuner divides the server's memory between the programs that serve
// websites, so that all of them at their limit still fit. This file only
// calculates and writes text; tuneapply.go puts it on the server.

// phpUse is a PHP version that something on this server needs.
type phpUse struct {
	Version string
	Sites   int
	Admin   bool // only phpMyAdmin uses it
}

type tuneInput struct {
	MemMB, CPUs   int
	PHP           []phpUse
	Redis, Apache bool
	OwnRedis      int // websites with their own Redis
	// PeakConnections is the most database connections seen at once.
	PeakConnections int
}

type phpShare struct {
	Version            string
	Workers, OPcacheMB int
	Admin              bool
}

// TunePlan holds every value the tuner decides. All sizes are in MB.
type TunePlan struct {
	Tier           string
	MemMB, CPUs    int
	ReserveMB      int // the system, Nginx, hostQ and room for file caching
	BufferPoolMB   int
	DBOtherMB      int // what MariaDB uses beside its buffer pool
	MaxConnections int
	TmpTableMB     int
	RedoLogMB      int // 0 keeps MariaDB's own size
	WorkerMB       int // what one PHP worker is expected to use
	PHP            []phpShare
	RedisMB        int
	OwnRedisMB     int // what websites with their own Redis may use together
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
	return tuneTier{"8 GB or more", 300 + mem/10, mem * 28 / 100, 300, 256, minInt(mem*6/100, 2048), 64, 512, 60, 80, 150}
}

// makePlan is deliberately careful: a visitor who waits a moment is better than
// a database that the system kills.
func makePlan(in tuneInput) TunePlan {
	if in.CPUs < 1 {
		in.CPUs = 1
	}
	t := tierFor(in.MemMB)
	p := TunePlan{
		Tier: t.name, MemMB: in.MemMB, CPUs: in.CPUs, ReserveMB: t.reserve,
		BufferPoolMB: t.pool, DBOtherMB: t.dbOther, TmpTableMB: t.tmp, RedoLogMB: t.log, WorkerMB: t.worker,
		OnDemand: in.MemMB < 2800, SmallDB: in.MemMB < 2800,
	}
	if in.Redis {
		p.RedisMB = t.redis
	}
	// Few of them fill up at the same time.
	p.OwnRedisMB = in.OwnRedis * siteRedisMB(in.MemMB) / 2
	if in.Apache {
		p.ApacheMB, p.ApacheWorkers = t.apacheMB, t.apacheWorkers
	}
	uses := append([]phpUse{}, in.PHP...)
	if len(uses) == 0 {
		uses = []phpUse{{Version: "8.4", Admin: true}}
	}
	sort.Slice(uses, func(i, j int) bool { return uses[i].Version < uses[j].Version })
	free := in.MemMB - p.ReserveMB - p.BufferPoolMB - p.DBOtherMB - p.RedisMB - p.OwnRedisMB - p.ApacheMB
	for _, u := range uses {
		s := phpShare{Version: u.Version, Workers: 1, OPcacheMB: t.opcache, Admin: u.Admin}
		if u.Admin {
			s.OPcacheMB = maxInt(t.opcache/4, 16)
		}
		free -= s.OPcacheMB
		p.PHP = append(p.PHP, s)
	}
	// A small server that runs a lot gets less room for stored database pages, so
	// that there is still one worker for each PHP version.
	if short := len(uses)*p.WorkerMB - free; short > 0 {
		less := minInt(short, maxInt(p.BufferPoolMB-48, 0))
		p.BufferPoolMB -= less
		free += less
	}
	// One WordPress takes about 20 MB of compiled code. When the room is full, PHP
	// does not throw anything out: every website that came later is compiled again
	// for each visitor, and is several times slower. So it grows with the websites,
	// as long as three workers are left, or more with several versions of PHP. Memory is only taken when it is filled.
	most := minInt(in.MemMB/4, 512)
	for i, u := range uses {
		s := &p.PHP[i]
		for !u.Admin && s.OPcacheMB < u.Sites*24+16 && s.OPcacheMB+32 <= most && free-32 >= (len(uses)+2)*p.WorkerMB {
			s.OPcacheMB += 32
			free -= 32
		}
	}
	workers := minInt(free/p.WorkerMB, 20*in.CPUs)
	// Everybody has one. The rest goes, one at a time, to whoever has the most
	// websites for each worker. phpMyAdmin counts for little.
	for given := len(uses); given < workers; given++ {
		best, most := -1, 0.0
		for i, u := range uses {
			weight := math.Max(float64(u.Sites), 1)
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
	// Every PHP worker holds one connection, some hold two; commands and backups
	// need a few as well.
	p.MaxConnections = maxInt(30, 2*p.Workers()+15)
	if in.PeakConnections > 0 {
		p.MaxConnections = maxInt(p.MaxConnections, in.PeakConnections+10)
	}
	p.MaxConnections = minInt(p.MaxConnections, 500)
	return p
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (p TunePlan) Workers() int {
	n := 0
	for _, s := range p.PHP {
		n += s.Workers
	}
	return n
}

func (p TunePlan) PHPMB() int {
	n := p.Workers() * p.WorkerMB
	for _, s := range p.PHP {
		n += s.OPcacheMB
	}
	return n
}

func (p TunePlan) DBMB() int { return p.BufferPoolMB + p.DBOtherMB }
func (p TunePlan) TotalMB() int {
	return p.ReserveMB + p.DBMB() + p.PHPMB() + p.RedisMB + p.OwnRedisMB + p.ApacheMB
}
func (p TunePlan) FreeMB() int { return p.MemMB - p.TotalMB() }

func (p TunePlan) share(version string) (phpShare, bool) {
	for _, s := range p.PHP {
		if s.Version == version {
			return s, true
		}
	}
	return phpShare{}, false
}

// ---- The files -------------------------------------------------------------

const tuneMark = "hostQ managed: written by the tuner (hostq tune). To go back: hostq tune --undo"

// phpPoolConf changes the standard pool from a second file, which PHP reads as
// a continuation of the first one. The packaged file stays as it is.
func (p TunePlan) phpPoolConf(version string, ownPool bool) string {
	s, used := p.share(version)
	if !used {
		s.Workers = 2 // off; this holds until the tuner shares the memory again
	}
	b := "; " + tuneMark + "\n"
	if ownPool {
		return b + "; www.conf has numbers of its own, so nothing is changed here.\n"
	}
	// No process.max: PHP counts the waiting workers of all separated websites
	// towards it, and the website that asks last gets none at all.
	b += "[www]\n"
	if p.OnDemand || !used || s.Workers < 4 {
		b += fmt.Sprintf("pm = ondemand\npm.max_children = %d\npm.process_idle_timeout = 30s\n", s.Workers)
	} else {
		b += fmt.Sprintf("pm = dynamic\npm.max_children = %d\npm.start_servers = 2\npm.min_spare_servers = 2\npm.max_spare_servers = %d\n", s.Workers, minInt(maxInt(3, s.Workers/4), s.Workers))
	}
	return b + "pm.max_requests = 500\n"
}

// phpIni sizes the memory that keeps compiled PHP code. The JIT compiler stays
// off: it helps calculations, not websites that wait for a database.
func (p TunePlan) phpIni(version string, own map[string]bool) string {
	mb := 32
	if s, ok := p.share(version); ok {
		mb = s.OPcacheMB
	}
	strs, files := 8, 10000
	if mb >= 128 {
		strs, files = 16, 20000
	}
	b := "; " + tuneMark + "\n"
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

// mariadbConf leaves innodb_flush_log_at_trx_commit alone (no order may be lost
// in a crash) and does not turn on skip_name_resolve: database users here are
// made for "localhost", and apps that connect to 127.0.0.1 would be refused.
func (p TunePlan) mariadbConf(own map[string]bool) string {
	b := "# " + tuneMark + "\n[mysqld]\n"
	set := [][2]string{
		{"innodb_buffer_pool_size", fmt.Sprintf("%dM", p.BufferPoolMB)},
		{"max_connections", fmt.Sprint(p.MaxConnections)},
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

// nginxConf is read inside http { }. own names what the operator has set there
// already: Nginx refuses most of these twice.
func (p TunePlan) nginxConf(own map[string]bool) string {
	if own["fastcgi_buffers"] || own["fastcgi_buffer_size"] || own["fastcgi_busy_buffers_size"] {
		own["fastcgi_buffers"], own["fastcgi_buffer_size"] = true, true // they depend on each other
	}
	b := "# " + tuneMark + "\n"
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

const nginxMainConf = "# " + tuneMark + "\nworker_rlimit_nofile 8192;\n"

func (p TunePlan) apacheConf() string {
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
`, tuneMark, p.ApacheWorkers/per+2, per, p.ApacheWorkers, maxInt(10, p.ApacheWorkers/5))
}

func (p TunePlan) redisConf(policy string, mb int) string {
	return fmt.Sprintf("# %s\nmaxmemory %dmb\nmaxmemory-policy %s\n", tuneMark, mb, policy)
}

func sysctlConf(set [][2]string) string {
	b := "# " + tuneMark + "\n"
	for _, kv := range set {
		b += kv[0] + " = " + kv[1] + "\n"
	}
	return b
}

const (
	mariadbUnitConf = "# " + tuneMark + "\n# When memory runs out, the system ends something else before the database.\n[Service]\nOOMScoreAdjust=-600\n"
	phpUnitConf     = "# " + tuneMark + "\n# When one worker is ended for using too much memory, the others carry on.\n[Service]\nOOMPolicy=continue\n"
)

// ---- What the operator has set ----------------------------------------------

// iniKeys lists the settings in an ini file, or in one of its sections.
func iniKeys(text string, sections ...string) map[string]bool {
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

// httpDirectives lists the names of the directives directly inside http { }.
// Files from conf.d are inside it already.
func httpDirectives(text string, inHTTP bool) map[string]bool {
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
