package panel

import (
	"net/http"
	"os/exec"
	"strconv"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func (a *App) redis(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.redisAction(w, r)
		return
	}
	a.render(w, "redis", map[string]any{
		"Title": "Redis Cache",
		"Stats": a.redisStats(),
		"Own":   a.sitesWithRedis(),
	})
}

func (a *App) redisAction(w http.ResponseWriter, r *http.Request) {
	action := r.FormValue("action")
	output := ""
	switch action {
	case "flush":
		if err := exec.Command(store().CLI, "FLUSHALL").Run(); err != nil {
			output = "flush failed: " + err.Error()
		} else {
			output = store().Name + " cache flushed."
			a.audit("redis.flush", "success", "")
		}
	case "restart":
		if err := exec.Command("systemctl", "restart", store().unit()).Run(); err != nil {
			output = "restart failed: " + err.Error()
		} else {
			output = store().Name + " restarted."
			a.audit("redis.restart", "success", "")
		}
	case "start":
		// Auto-install if the package isn't on the box yet, so the empty-state
		// "Start Redis" button on the /redis page works on a stock install.
		if !isAptInstalled(store().Package) {
			out, err := aptInstall(store().Package)
			if err != nil {
				output = "auto-install failed: " + system.Tail(string(out), 200)
				a.audit("redis.install", "failure", "")
				break
			}
			a.audit("redis.install", "success", "")
		}
		if err := exec.Command("systemctl", "enable", "--now", store().unit()).Run(); err != nil {
			output = "start failed: " + err.Error()
		} else {
			// Also when it was installed for a website before, and has no limit yet. The
			// plan counts it only while it runs.
			a.withConfigLock(func() { a.tuneNew("redis") })
			output = store().Name + " is installed and running."
			a.audit("redis.start", "success", "")
		}
	case "stop":
		if err := exec.Command("systemctl", "stop", store().unit()).Run(); err != nil {
			output = "stop failed: " + err.Error()
		} else {
			output = store().Name + " stopped."
			a.audit("redis.stop", "success", "")
		}
	}
	http.Redirect(w, r, "/redis?output="+queryEscape(output), http.StatusSeeOther)
}

func (a *App) sitesWithRedis() (domains []string) {
	for _, s := range a.listSites() {
		if hasSiteRedis(s.Domain) {
			domains = append(domains, s.Domain)
		}
	}
	return domains
}

// redisStats shells out to redis-cli once for INFO and once for DBSIZE. Both
// return immediately when redis is down so the page still renders.
func (a *App) redisStats() RedisStats {
	stats := RedisStats{Name: store().Name, Service: store().unit(), HitRate: "n/a", UptimeDays: "n/a", Installed: isAptInstalled(store().Package)}
	if data, err := exec.Command("systemctl", "is-active", store().unit()).Output(); err == nil {
		stats.Active = strings.TrimSpace(string(data)) == "active"
	}
	if !stats.Active {
		return stats
	}
	out, err := exec.Command(store().CLI, "INFO").Output()
	if err != nil {
		return stats
	}
	info := parseRedisInfo(string(out))
	stats.Version = info["redis_version"]
	if v := info["valkey_version"]; v != "" { // the other one is the Redis that it stands in for
		stats.Version = v
	}
	stats.UptimeDays = info["uptime_in_days"]
	stats.UsedMemory = info["used_memory_human"]
	stats.PeakMemory = info["used_memory_peak_human"]
	stats.Clients = info["connected_clients"]
	stats.OpsPerSec = info["instantaneous_ops_per_sec"]
	stats.EvictedKeys = info["evicted_keys"]
	hits, _ := strconv.ParseFloat(info["keyspace_hits"], 64)
	misses, _ := strconv.ParseFloat(info["keyspace_misses"], 64)
	if hits+misses > 0 {
		stats.HitRate = strconv.FormatFloat(100*hits/(hits+misses), 'f', 1, 64) + "%"
	}
	if dbs, err := exec.Command(store().CLI, "DBSIZE").Output(); err == nil {
		n, _ := strconv.Atoi(strings.TrimSpace(string(dbs)))
		stats.TotalKeys = n
	}
	return stats
}

func parseRedisInfo(s string) map[string]string {
	info := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		info[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
	}
	return info
}
