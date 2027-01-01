package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/stack"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/tuner"
)

// Everything the tuner sets is in small files of its own, next to those of the
// packages. Each part of the server is changed by itself: write, test, apply,
// look whether it runs. If any of that fails, that part gets its old files back.

// Replaced by the tests.
var (
	tuneRoot = "/"
	tuneRun  = func(name string, args ...string) (string, error) {
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			err = system.CommandError(out, err)
		}
		return strings.TrimSpace(string(out)), err
	}
	tuneWait = time.Second
)

func onServer(path string) string { return filepath.Join(tuneRoot, path) }

func readServer(path string) string {
	data, _ := os.ReadFile(onServer(path))
	return string(data)
}

func globServer(pattern string) []string {
	found, _ := filepath.Glob(onServer(pattern))
	return found
}

const (
	nginxTuneFile     = "/etc/nginx/conf.d/hostq-tuning.conf"
	nginxMainTuneFile = "/etc/nginx/modules-enabled/99-hostq-tuning.conf"
	nginxMainFile     = "/etc/nginx/nginx.conf"
	mariadbUnitFile   = "/etc/systemd/system/mariadb.service.d/hostq-tuning.conf"
	sysctlTuneFile    = "/etc/sysctl.d/60-hostq-tuning.conf"
)

var (
	mariadbTuneFile = distro.Here.DBSettings + "/zz-hostq-tuning.cnf"
	apacheTuneFile  = distro.Here.ApacheDir + "/conf-enabled/hostq-tuning.conf"
)

func phpTuneFiles(v string) (pool, ini, unit string) {
	return distro.Here.PHPPools(v) + "/zz-hostq-tuning.conf", distro.Here.PHPSettings(v) + "/99-hostq-tuning.ini", "/etc/systemd/system/" + distro.Here.PHPUnit(v) + ".service.d/hostq-tuning.conf"
}

// TuneState remembers what to put back.
type TuneState struct {
	Applied    time.Time         `json:"applied"`
	MemMB      int               `json:"mem"`
	StoppedPHP []string          `json:"stoppedPHP,omitempty"`
	Sysctl     map[string]string `json:"sysctl,omitempty"` // the values before
}

func (a *App) tuneStatePath() string { return filepath.Join(a.cfg.DataDir, "tuning.json") }

func (a *App) tuneState() (TuneState, bool) {
	var s TuneState
	data, err := os.ReadFile(a.tuneStatePath())
	return s, err == nil && json.Unmarshal(data, &s) == nil && !s.Applied.IsZero()
}

func (a *App) saveTuneState(s TuneState) error {
	data, _ := json.MarshalIndent(s, "", "  ")
	return system.WriteFileAtomic(a.tuneStatePath(), data, 0600)
}

// tunePart is one program that is changed by itself. A file without text is
// removed.
type tunePart struct {
	Name   string
	Files  map[string]string
	Test   func() error
	Apply  func() error
	Health func() error
}

type savedFile struct {
	data   []byte
	exists bool
	mode   os.FileMode
	owner  func(string)
}

func saveFile(path string) savedFile {
	f := savedFile{mode: 0644, owner: func(string) {}}
	if info, err := os.Stat(path); err == nil {
		f.mode, f.owner = info.Mode().Perm(), siteuser.OwnerOf(path)
		f.data, err = os.ReadFile(path)
		f.exists = err == nil
	}
	return f
}

func (f savedFile) putBack(path string) error {
	if !f.exists {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	return f.write(path, f.data)
}

func (f savedFile) write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	if err := system.WriteFileAtomic(path, data, f.mode); err != nil {
		return err
	}
	f.owner(path)
	return nil
}

// applyPart reports whether anything was changed. After an error, everything is
// as it was before.
func (a *App) applyPart(p tunePart, backup string) (bool, error) {
	old := map[string]savedFile{}
	names := []string{}
	for name, text := range p.Files {
		f := saveFile(onServer(name))
		if f.exists && string(f.data) == text || !f.exists && text == "" {
			continue
		}
		old[name] = f
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return false, nil
	}
	run := func(steps ...func() error) error {
		for _, step := range steps {
			if step != nil {
				if err := step(); err != nil {
					return err
				}
			}
		}
		return nil
	}
	var err error
	for _, name := range names {
		if !old[name].exists || backup == "" {
			continue
		}
		dst := filepath.Join(backup, name)
		if err = os.MkdirAll(filepath.Dir(dst), 0700); err == nil {
			err = system.WriteFileAtomic(dst, old[name].data, 0600)
		}
		if err != nil {
			return false, fmt.Errorf("no copy could be made, so nothing was changed: %w", err)
		}
	}
	for _, name := range names {
		if text := p.Files[name]; text == "" {
			err = os.Remove(onServer(name))
		} else {
			err = old[name].write(onServer(name), []byte(text))
		}
		if err != nil {
			break
		}
	}
	applied := false
	if err == nil {
		err = run(p.Test)
	}
	if err == nil {
		applied = true
		err = run(p.Apply, p.Health)
	}
	if err == nil {
		return true, nil
	}
	for _, name := range names {
		if e := old[name].putBack(onServer(name)); e != nil {
			err = fmt.Errorf("%w; %s could not be put back: %v", err, name, e)
		}
	}
	if applied {
		if e := run(p.Apply, p.Health); e != nil {
			err = fmt.Errorf("%w; it did not start again with the old settings either: %v", err, e)
		}
	}
	return false, err
}

// ---- What is on this server -------------------------------------------------

func unitActive(unit string) bool {
	out, _ := tuneRun("systemctl", "is-active", unit)
	return out == "active"
}

var phpSockRe = regexp.MustCompile(`/run/php/(?:php|` + siteuser.Prefix + `[0-9a-f]+-)(\d\.\d)(?:-fpm)?\.sock`)

func fpmVersions() []string {
	return installedVersions(func(v string) string { return onServer(distro.Here.PHPPools(v)) })
}

// phpInUse finds the PHP versions that this server needs. When in doubt, a
// version counts as needed.
func (a *App) phpInUse() []tuner.PHPUse {
	sites, own := map[string]int{}, map[string]int{}
	for _, s := range a.listSites() {
		sites[s.PHPVersion]++
	}
	for _, m := range a.listSiteMeta() {
		if m.User != "" {
			own[m.php()]++
		}
	}
	admin := map[string]bool{}
	for _, pattern := range []string{"/etc/nginx/nginx.conf", "/etc/nginx/conf.d/*", "/etc/nginx/snippets/*", "/etc/nginx/sites-enabled/*", distro.Here.ApacheDir + "/conf-enabled/*", distro.Here.ApacheDir + "/sites-enabled/*"} {
		for _, path := range globServer(pattern) {
			data, _ := os.ReadFile(path)
			for _, m := range phpSockRe.FindAllStringSubmatch(string(data), -1) {
				if filepath.Base(path) == "hostq-pma.conf" {
					admin[m[1]] = true
				} else if sites[m[1]] == 0 {
					sites[m[1]] = 1
				}
			}
		}
	}
	out := []tuner.PHPUse{}
	for _, v := range fpmVersions() {
		for _, path := range globServer(distro.Here.PHPPools(v) + "/*.conf") {
			base := filepath.Base(path)
			if base == pmaPoolName {
				admin[v] = true
			}
			if base == "zz-hostq-tuning.conf" || strings.HasPrefix(base, "hostq-") {
				continue
			}
			data, _ := os.ReadFile(path)
			// Something else may reach a pool of its own, or one on a port.
			if base != "www.conf" || !strings.Contains(string(data), "/run/php/php"+v+"-fpm.sock") {
				if sites[v] == 0 {
					sites[v] = 1
				}
			}
		}
		if sites[v] > 0 || admin[v] {
			out = append(out, tuner.PHPUse{Version: v, Sites: sites[v], Own: own[v], Admin: sites[v] == 0})
		}
	}
	if len(out) == 0 {
		for _, v := range fpmVersions() {
			if v == defaultPHPVersion() {
				out = append(out, tuner.PHPUse{Version: v, Admin: true})
			}
		}
	}
	return out
}

func serverMemMB() int {
	total, _, _ := parseMemInfo(readServer("/proc/meminfo"))
	return int(total / 1024)
}

// parseMemInfo returns the total and the available memory in KB.
func parseMemInfo(text string) (total, available int64, ok bool) {
	for _, line := range strings.Split(text, "\n") {
		if f := strings.Fields(line); len(f) > 1 {
			v, _ := strconv.ParseInt(f[1], 10, 64)
			switch f[0] {
			case "MemTotal:":
				total = v
			case "MemAvailable:":
				available = v
			}
		}
	}
	return total, available, total > 0
}

func hasRedis() bool {
	return system.FileExists(onServer(store().Config)) && system.FileExists(onServer(store().Program))
}
func hasApache() bool { return system.FileExists(onServer(distro.Here.ApacheProgram)) }

func (a *App) currentPlan() (tuner.Plan, error) {
	mem := serverMemMB()
	if mem < 200 {
		return tuner.Plan{}, errors.New("the size of this server's memory could not be read")
	}
	in := tuner.Input{MemMB: mem, CPUs: runtime.NumCPU(), PHP: a.phpInUse(), Redis: hasRedis() && (unitActive(store().unit()) || len(siteRedisUsers()) == 0), OwnRedis: len(siteRedisUsers()), Apache: hasApache(), OwnApache: len(siteApacheUsers()), OwnWorkers: a.ownWorkers(mem)}
	in.Apps, in.AppsMB = a.appsHere()
	if wafInApache() && wafReady() {
		in.ApacheWAF = len(a.sitesOn(wafID))
	}
	if out, err := tuneRun(mysqlBin(), "-N", "-B", "-e", "SHOW GLOBAL STATUS LIKE 'Max_used_connections'"); err == nil {
		if f := strings.Fields(out); len(f) == 2 {
			in.PeakConnections, _ = strconv.Atoi(f[1])
		}
	}
	return tuner.Make(in), nil
}

// ---- The parts --------------------------------------------------------------

func ownNginx() map[string]bool {
	own := tuner.HTTPDirectives(readServer(nginxMainFile), false)
	for _, path := range globServer("/etc/nginx/conf.d/*.conf") {
		if filepath.Base(path) == filepath.Base(nginxTuneFile) {
			continue
		}
		data, _ := os.ReadFile(path)
		for k := range tuner.HTTPDirectives(string(data), true) {
			own[k] = true
		}
	}
	return own
}

func ownMariaDB() map[string]bool {
	own := map[string]bool{}
	for _, pattern := range distro.Here.DBFiles() {
		for _, path := range globServer(pattern) {
			if filepath.Base(path) == filepath.Base(mariadbTuneFile) {
				continue
			}
			data, _ := os.ReadFile(path)
			for k := range tuner.IniKeys(string(data), "server", "mysqld", "mariadb") {
				own[k] = true
			}
		}
	}
	return own
}

// ownPHP finds what the operator set. opcache.ini is hostQ's own, from install.sh.
func ownPHP(v string) map[string]bool {
	own := map[string]bool{}
	for _, path := range append(globServer(distro.Here.PHPSettings(v)+"/*.ini"), onServer(distro.Here.PHPMainConfig(v))) {
		if base := filepath.Base(path); base == "99-hostq-tuning.ini" || strings.HasSuffix(base, "-opcache.ini") {
			continue
		}
		data, _ := os.ReadFile(path)
		for k := range tuner.IniKeys(string(data)) {
			own[k] = true
		}
	}
	return own
}

var poolValueRe = regexp.MustCompile(`(?m)^\s*(pm|pm\.max_children|pm\.max_requests)\s*=\s*(\S+)`)

// ownPHPPool reports whether the standard pool has other numbers than those it
// is packaged with, or is not there at all.
func ownPHPPool(v string) bool {
	text := readServer(distro.Here.PHPPools(v) + "/www.conf")
	if !strings.Contains(text, "[www]") {
		return true
	}
	for _, m := range poolValueRe.FindAllStringSubmatch(text, -1) {
		if want := map[string]string{"pm": "dynamic", "pm.max_children": "5"}[m[1]]; m[2] != want {
			return true
		}
	}
	return false
}

var (
	workerConnRe    = regexp.MustCompile(`(?m)^(\s*worker_connections\s+)768;`)
	workerConnOurRe = regexp.MustCompile(`(?m)^(\s*worker_connections\s+)2048; # hostQ: was 768`)
)

func (a *App) nginxPart(p tuner.Plan, undo bool) tunePart {
	main := readServer(nginxMainFile)
	files := map[string]string{nginxTuneFile: "", nginxMainTuneFile: ""}
	if undo {
		if workerConnOurRe.MatchString(main) {
			files[nginxMainFile] = workerConnOurRe.ReplaceAllString(main, "${1}768;")
		}
	} else {
		own, moreFiles := ownNginx(), regexp.MustCompile(`(?m)^\s*worker_rlimit_nofile\s`).MatchString(main)
		// More connections need more open files, and that goes in a file which
		// only the packages of Debian and Ubuntu read.
		if strings.Contains(main, "/etc/nginx/modules-enabled/*.conf;") && !moreFiles {
			moreFiles = true
			files[nginxMainTuneFile] = tuner.NginxMainConf
			if workerConnRe.MatchString(main) {
				files[nginxMainFile] = workerConnRe.ReplaceAllString(main, "${1}2048; # hostQ: was 768")
			}
		}
		if !moreFiles || own["open_file_cache"] {
			// Kept files count towards the usual limit of 1024 open files.
			own["open_file_cache"], own["open_file_cache_valid"], own["open_file_cache_min_uses"] = true, true, true
		}
		files[nginxTuneFile] = p.NginxConf(own)
	}
	return tunePart{Name: "Nginx", Files: files,
		Test: func() error { _, err := tuneRun("nginx", "-t"); return err },
		Apply: func() error {
			if !unitActive("nginx") {
				return nil
			}
			_, err := tuneRun("systemctl", "reload", "nginx")
			return err
		}}
}

func (a *App) phpPart(p tuner.Plan, v string, undo bool) tunePart {
	pool, ini, unit := phpTuneFiles(v)
	files := map[string]string{pool: "", ini: "", unit: ""}
	if !undo {
		files[pool] = p.PHPPoolConf(v, ownPHPPool(v))
		files[ini] = p.PHPIni(v, ownPHP(v))
		files[unit] = tuner.PHPUnitConf
	}
	name := distro.Here.PHPUnit(v)
	return tunePart{Name: "PHP " + v, Files: files,
		Test: func() error { _, err := tuneRun(distro.Here.PHPDaemon(v), "-t"); return err },
		Apply: func() error {
			_, _ = tuneRun("systemctl", "daemon-reload")
			if !unitActive(name) {
				return nil // off, or stopped by the operator
			}
			_, err := tuneRun("systemctl", "reload-or-restart", name)
			return err
		},
		Health: func() error {
			if out, _ := tuneRun("systemctl", "is-failed", name); out == "failed" {
				_, _ = tuneRun("systemctl", "reset-failed", name)
				_, _ = tuneRun("systemctl", "start", name)
				return errors.New("PHP " + v + " did not start")
			}
			return nil
		}}
}

func (a *App) mariadbPart(p tuner.Plan, undo bool) tunePart {
	files := map[string]string{mariadbTuneFile: "", mariadbUnitFile: ""}
	if !undo {
		files[mariadbTuneFile] = p.MariaDBConf(ownMariaDB())
		files[mariadbUnitFile] = tuner.MariaDBUnitConf
	}
	running, client := unitActive("mariadb"), mysqlBin()
	return tunePart{Name: "MariaDB", Files: files,
		// Reads the settings and stops; a setting it does not know is an error.
		Test: func() error {
			out, err := tuneRun(firstBin("mariadbd", "mysqld"), "--verbose", "--help")
			if err != nil {
				for _, line := range strings.Split(out, "\n") {
					if strings.Contains(line, "[ERROR]") {
						return errors.New(line)
					}
				}
			}
			return err
		},
		Apply: func() error {
			_, _ = tuneRun("systemctl", "daemon-reload")
			if !running {
				return nil
			}
			_, _ = tuneRun("systemctl", "reset-failed", "mariadb")
			_, err := tuneRun("systemctl", "restart", "mariadb")
			return err
		},
		Health: func() error {
			if !running {
				return nil
			}
			var err error
			for i := 0; i < 30; i++ {
				if _, err = tuneRun(client, "-N", "-B", "-e", "SELECT 1"); err == nil {
					return nil
				}
				time.Sleep(tuneWait)
			}
			return fmt.Errorf("MariaDB does not answer: %w", err)
		}}
}

var redisOwnRe = regexp.MustCompile(`(?mi)^\s*maxmemory\s+(\S+)`)

// redisPolicy keeps what must not get lost. A Laravel queue is work that waits
// to be done, and "allkeys-lru" would throw it away when memory is full.
func (a *App) redisPolicy() string {
	for _, s := range a.listSites() {
		for _, dir := range []string{s.Root, filepath.Dir(s.Root)} {
			data, _ := readPlain(filepath.Join(dir, ".env"))
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(line)), `"`, "")
				if line == "queue_connection=redis" || line == "queue_driver=redis" || line == "session_driver=redis" {
					return "volatile-lru"
				}
			}
		}
	}
	if out, err := tuneRun(store().CLI, "INFO", "keyspace"); err == nil && strings.Contains(out, "keys=") {
		if q, err := tuneRun("bash", "-c", `for db in $(`+store().CLI+` INFO keyspace | sed -n 's/^db\([0-9]*\):.*/\1/p'); do `+store().CLI+` -n "$db" --scan --pattern '*queues:*' | head -n 1; done`); err == nil && q != "" {
			return "volatile-lru"
		}
	}
	return "allkeys-lru"
}

func (a *App) redisPart(p tuner.Plan, undo bool) tunePart {
	kv := store()
	redisMainFile, redisTuneFile, redisInclude := kv.Config, kv.Tuning, kv.include()
	main := readServer(redisMainFile)
	plain := strings.TrimSuffix(strings.ReplaceAll(main, "\n# "+tuner.Mark+"\n"+redisInclude+"\n", "\n"), "\n") + "\n"
	files := map[string]string{redisTuneFile: ""}
	if undo {
		if strings.Contains(main, redisInclude) {
			files[redisMainFile] = plain
		}
		return tunePart{Name: "Redis", Files: files, Apply: func() error {
			for _, kv := range [][2]string{{"maxmemory", "0"}, {"maxmemory-policy", "noeviction"}} {
				_, _ = tuneRun(store().CLI, "CONFIG", "SET", kv[0], kv[1])
			}
			return nil
		}}
	}
	if m := redisOwnRe.FindStringSubmatch(main); m != nil && m[1] != "0" {
		return tunePart{Name: "Redis"} // the operator has set a limit
	}
	if p.RedisMB <= 0 {
		return tunePart{Name: "Redis"} // not in the plan, and 0 would mean no limit
	}
	policy, mb := a.redisPolicy(), p.RedisMB
	if policy == "volatile-lru" {
		// Queues cannot be thrown away, so a full Redis would refuse new work.
		if out, err := tuneRun(store().CLI, "INFO", "memory"); err == nil {
			if used, _ := strconv.Atoi(parseRedisInfo(out)["used_memory"]); used>>20 >= mb {
				mb = used>>20 + 32
			}
		}
	}
	files[redisTuneFile] = p.RedisConf(policy, mb)
	if !strings.Contains(main, redisInclude) {
		files[redisMainFile] = strings.TrimSuffix(main, "\n") + "\n# " + tuner.Mark + "\n" + redisInclude + "\n"
	}
	return tunePart{Name: "Redis", Files: files,
		// Takes effect at once, so nothing in Redis is lost by a restart.
		Apply: func() error {
			if !unitActive(store().unit()) {
				return nil
			}
			for _, kv := range [][2]string{{"maxmemory-policy", policy}, {"maxmemory", strconv.Itoa(mb) + "mb"}} {
				if out, err := tuneRun(store().CLI, "CONFIG", "SET", kv[0], kv[1]); err != nil || out != "OK" {
					return fmt.Errorf("Redis did not take the new limit: %s", out)
				}
			}
			return nil
		}}
}

func (a *App) apachePart(p tuner.Plan, undo bool) tunePart {
	files := map[string]string{apacheTuneFile: ""}
	if !undo {
		files[apacheTuneFile] = p.ApacheConf()
	}
	return tunePart{Name: "Apache", Files: files,
		Test: func() error {
			test := distro.Here.ApacheTest()
			_, err := tuneRun(test[0], test[1:]...)
			return err
		},
		Apply: func() error {
			if !unitActive(distro.Here.Unit("apache2")) {
				return nil
			}
			_, err := tuneRun("systemctl", "restart", distro.Here.Unit("apache2"))
			return err
		}}
}

// The firewall remembers every connection, also for a while after it ended. With
// 1 GB Linux has room for 8192 of them, for two minutes each: at about 70 new
// visitors a second it turns everybody away, SSH too, while the processor idles.
// A full table of this size takes 16 MB. Linux only knows these settings once the
// module is loaded, so it has to come before the settings when the server starts.
const conntrackKey = "net.netfilter.nf_conntrack_"

var modulesTuneFile = "/etc/modules-load.d/hostq-tuning.conf"

// sysctlWanted lists only what would improve this server and what the operator
// has not set.
func sysctlWanted() [][2]string {
	own := map[string]bool{}
	for _, path := range append(globServer("/etc/sysctl.d/*.conf"), onServer("/etc/sysctl.conf")) {
		if filepath.Base(path) == filepath.Base(sysctlTuneFile) {
			continue
		}
		data, _ := os.ReadFile(path)
		for k := range tuner.IniKeys(string(data)) {
			own[k] = true
		}
	}
	mine := tuner.IniKeys(readServer(sysctlTuneFile))
	set := [][2]string{}
	for _, kv := range [][2]string{{"vm.swappiness", "10"}, {"net.core.somaxconn", "4096"}, {conntrackKey + "max", "65536"}, {conntrackKey + "tcp_timeout_time_wait", "30"}} {
		now, err := strconv.Atoi(strings.TrimSpace(readServer("/proc/sys/" + strings.ReplaceAll(kv[0], ".", "/"))))
		want, _ := strconv.Atoi(kv[1])
		less := kv[0] == "vm.swappiness" || strings.HasSuffix(kv[0], "time_wait")
		better := err == nil && (less && now > want || !less && now < want)
		if !own[kv[0]] && (better || mine[kv[0]]) {
			set = append(set, kv)
		}
	}
	return set
}

func sysctlPart(set [][2]string) tunePart {
	text, modules := "", ""
	if len(set) > 0 {
		text = tuner.SysctlConf(set)
	}
	if strings.Contains(text, conntrackKey) {
		modules = "# hostQ managed: written by the tuner (hostq tune). To go back: hostq tune --undo\nnf_conntrack\n"
	}
	return tunePart{Name: "Linux", Files: map[string]string{sysctlTuneFile: text, modulesTuneFile: modules}, Apply: func() error {
		if !system.FileExists(onServer(sysctlTuneFile)) {
			return nil // undone
		}
		for _, kv := range set {
			if _, err := tuneRun("sysctl", "-q", "-w", kv[0]+"="+kv[1]); err != nil {
				return err
			}
		}
		return nil
	}}
}

// ---- The commands -----------------------------------------------------------

func (a *App) tuneBackupDir() string {
	return onServer("/var/backups/hostq/tuning-" + time.Now().Format("20060102-150405"))
}

// TuneReport says how each part went.
type TuneReport struct {
	Lines  []string
	Failed bool
}

func (r *TuneReport) add(name string, changed bool, err error) {
	switch {
	case err != nil:
		r.Failed = true
		r.Lines = append(r.Lines, name+": failed, the old settings are back. "+err.Error())
	case changed:
		r.Lines = append(r.Lines, name+": tuned")
	default:
		r.Lines = append(r.Lines, name+": nothing to change")
	}
}

func (r TuneReport) String() string { return strings.Join(r.Lines, "\n") }

// tuneServer sizes everything for this server's memory. It only runs when
// somebody asks for it, or on a new server. The caller holds lockConfig.
func (a *App) tuneServer() (TuneReport, error) {
	a.cache.invalidate()
	p, err := a.currentPlan()
	if err != nil {
		return TuneReport{}, err
	}
	state, _ := a.tuneState()
	backup, rep := a.tuneBackupDir(), TuneReport{}
	do := func(part tunePart) {
		changed, err := a.applyPart(part, backup)
		rep.add(part.Name, changed, err)
	}
	for _, v := range fpmVersions() {
		if _, used := p.Share(v); used {
			if err := startPHP(v); err != nil {
				rep.add("PHP "+v, false, err)
				continue
			}
			do(a.phpPart(p, v, false))
			state.StoppedPHP = without(state.StoppedPHP, v)
			continue
		}
		// Settings first, so that it is small when a website starts it again.
		if _, err := a.applyPart(a.phpPart(p, v, false), backup); err != nil {
			rep.add("PHP "+v, false, err)
			continue
		}
		if unit := distro.Here.PHPUnit(v); unitActive(unit) {
			_, err := tuneRun("systemctl", "disable", "--now", unit)
			if err == nil {
				state.StoppedPHP = append(without(state.StoppedPHP, v), v)
				rep.Lines = append(rep.Lines, "PHP "+v+": switched off, because nothing uses it. It starts when a website needs it")
				continue
			}
			rep.add("PHP "+v, false, err)
		}
	}
	if system.FileExists(onServer(nginxMainFile)) {
		do(a.nginxPart(p, false))
	}
	if system.FileExists(onServer(filepath.Dir(mariadbTuneFile))) {
		do(a.mariadbPart(p, false))
	}
	if hasRedis() {
		do(a.redisPart(p, false))
	}
	if hasApache() {
		do(a.apachePart(p, false))
	}
	set := sysctlWanted()
	if state.Sysctl == nil {
		state.Sysctl = map[string]string{}
	}
	for _, kv := range set {
		if _, known := state.Sysctl[kv[0]]; !known {
			state.Sysctl[kv[0]] = strings.TrimSpace(readServer("/proc/sys/" + strings.ReplaceAll(kv[0], ".", "/")))
		}
	}
	do(sysctlPart(set))
	state.Applied, state.MemMB = time.Now(), p.MemMB
	if err := a.saveTuneState(state); err != nil {
		return rep, fmt.Errorf("the server is tuned, but hostQ could not remember it: %w", err)
	}
	did, err := a.shareLimits(false)
	rep.add("PHP limits of the websites", len(did) > 0, err)
	a.keepTuneBackups(5)
	a.cache.invalidate()
	return rep, nil
}

// untuneServer takes away every file of the tuner. The caller holds lockConfig.
func (a *App) untuneServer() TuneReport {
	state, _ := a.tuneState()
	backup, rep := a.tuneBackupDir(), TuneReport{}
	do := func(part tunePart) {
		changed, err := a.applyPart(part, backup)
		if err == nil && changed {
			rep.Lines = append(rep.Lines, part.Name+": back to the settings before")
			return
		}
		rep.add(part.Name, changed, err)
	}
	for _, v := range fpmVersions() {
		do(a.phpPart(tuner.Plan{}, v, true))
	}
	for _, v := range state.StoppedPHP {
		if _, err := tuneRun("systemctl", "enable", "--now", distro.Here.PHPUnit(v)); err != nil {
			rep.add("PHP "+v, false, err)
		}
	}
	if system.FileExists(onServer(nginxMainFile)) {
		do(a.nginxPart(tuner.Plan{}, true))
	}
	if system.FileExists(onServer(mariadbTuneFile)) || system.FileExists(onServer(mariadbUnitFile)) {
		do(a.mariadbPart(tuner.Plan{}, true))
	}
	if system.FileExists(onServer(store().Tuning)) {
		do(a.redisPart(tuner.Plan{}, true))
	}
	if system.FileExists(onServer(apacheTuneFile)) {
		do(a.apachePart(tuner.Plan{}, true))
	}
	changed, err := a.applyPart(sysctlPart(nil), backup)
	for k, v := range state.Sysctl {
		if v != "" {
			_, _ = tuneRun("sysctl", "-q", "-w", k+"="+v)
		}
	}
	rep.add("Linux", changed, err)
	if !rep.Failed {
		_ = os.Remove(a.tuneStatePath())
	}
	a.dropPHPLimits()
	a.keepTuneBackups(5)
	a.cache.invalidate()
	return rep
}

func without(list []string, v string) []string {
	out := []string{}
	for _, x := range list {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func (a *App) keepTuneBackups(n int) {
	found := globServer("/var/backups/hostq/tuning-*")
	sort.Strings(found)
	for i := 0; i < len(found)-n; i++ {
		_ = os.RemoveAll(found[i])
	}
}

// unitWasOff reports whether an installed PHP version is not running.
func unitWasOff(v string) bool {
	return system.FileExists(phpDaemonPath(v)) && !system.PathTaken(phpSocket(v, ""))
}

// startPHP turns a PHP version on when a website is about to use it. The tuner
// switches off the ones that nothing uses.
func startPHP(v string) error {
	unit := distro.Here.PHPUnit(v)
	if !unitWasOff(v) || unitActive(unit) {
		return nil
	}
	if _, err := tuneRun("systemctl", "enable", "--now", unit); err != nil {
		return fmt.Errorf("PHP %s did not start: %w", v, err)
	}
	return nil
}

// restartPHP restarts a PHP version, but does not wake one that is switched off.
func restartPHP(w io.Writer, v string) {
	unit := distro.Here.PHPUnit(v)
	if out, _ := tuneRun("systemctl", "is-enabled", unit); out == "disabled" && !unitActive(unit) {
		return
	}
	_ = stack.RunLogged(w, "systemctl", "restart", unit)
}

// retunePHP shares the memory again after a website started using another PHP
// version. The caller holds lockConfig.
func (a *App) retunePHP() {
	if _, tuned := a.tuneState(); !tuned {
		return
	}
	p, err := a.currentPlan()
	if err != nil {
		return
	}
	for _, v := range fpmVersions() {
		_, _ = a.applyPart(a.phpPart(p, v, false), "")
	}
}

// tuneNew gives software that was just installed its share. Redis always gets a
// limit: without one it grows until the server runs out of memory.
func (a *App) tuneNew(id string) {
	_, tuned := a.tuneState()
	if !tuned && id != "redis" {
		return
	}
	p, err := a.currentPlan()
	if err != nil {
		return
	}
	switch {
	case id == "redis" && hasRedis():
		_, _ = a.applyPart(a.redisPart(p, false), "")
	case id == "apache" && hasApache():
		_, _ = a.applyPart(a.apachePart(p, false), "")
	case id == "mariadb":
		_, _ = a.applyPart(a.mariadbPart(p, false), "")
	case strings.HasPrefix(id, "php") && id != "phpmyadmin":
		a.retunePHP()
	}
}
