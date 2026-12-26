package panel

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
)

// Fact is one row of the server details on the Monitoring page.
type Fact struct{ Name, Value string }

// serverFacts describes the machine and the software on it. Rows that cannot
// be read here are left out.
func (a *App) serverFacts() (machine, software []Fact) {
	add := func(list *[]Fact, name, value string) {
		if value != "" && value != "n/a" {
			*list = append(*list, Fact{name, value})
		}
	}
	of := func(used, total string) string {
		if total == "" || total == "n/a" {
			return ""
		}
		return used + " of " + total + " used"
	}
	read := func(path string) string {
		data, _ := os.ReadFile(path)
		return string(data)
	}
	s := a.systemStats()
	add(&machine, "Hostname", s.Hostname)
	add(&machine, "IP address", strings.Join(certs.PublicIPs(), ", "))
	add(&machine, "Operating system", parseOSName(read("/etc/os-release")))
	add(&machine, "Kernel", strings.TrimSpace(read("/proc/sys/kernel/osrelease")))
	cores := strconv.Itoa(s.CPUCount) + " core"
	if s.CPUCount != 1 {
		cores += "s"
	}
	if model := parseCPUModel(read("/proc/cpuinfo")); model != "" {
		cores = model + ", " + cores
	}
	add(&machine, "Processor", cores+" ("+runtime.GOARCH+")")
	add(&machine, "Memory", of(s.MemUsed, s.MemTotal))
	add(&machine, "Swap", parseSwap(read("/proc/meminfo")))
	add(&machine, "Disk", of(s.DiskUsed, s.DiskTotal))
	add(&machine, "Load average", s.LoadAvg)
	add(&machine, "Running for", s.Uptime)
	add(&machine, "Server time", time.Now().Format("Jan 02, 2006 15:04 MST"))

	add(&software, "hostQ", panelVersion)
	add(&software, "Nginx", toolVersion("nginx", "-v"))
	php := []string{}
	fpm, _ := filepath.Glob(filepath.Join(phpFPMDir, "php-fpm*"))
	for _, path := range fpm {
		if v := strings.TrimPrefix(filepath.Base(path), "php-fpm"); phpVersionRe.MatchString(v) {
			php = append(php, v)
		}
	}
	add(&software, "PHP", strings.Join(php, ", "))
	add(&software, "Database", toolVersion(mysqlBin(), "--version"))
	add(&software, "Certbot", toolVersion("certbot", "--version"))
	return machine, software
}

func parseOSName(osRelease string) string {
	for _, line := range strings.Split(osRelease, "\n") {
		if strings.HasPrefix(line, "PRETTY_NAME=") {
			return strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"\r ")
		}
	}
	return ""
}

// parseCPUModel is empty on most ARM servers, which do not report a name.
func parseCPUModel(cpuinfo string) string {
	for _, line := range strings.Split(cpuinfo, "\n") {
		if kv := strings.SplitN(line, ":", 2); len(kv) == 2 && strings.TrimSpace(kv[0]) == "model name" {
			return strings.Join(strings.Fields(kv[1]), " ")
		}
	}
	return ""
}

func parseSwap(meminfo string) string {
	kb := map[string]int64{}
	for _, line := range strings.Split(meminfo, "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			kb[f[0]], _ = strconv.ParseInt(f[1], 10, 64)
		}
	}
	total, known := kb["SwapTotal:"]
	switch {
	case !known:
		return ""
	case total == 0:
		return "None"
	}
	return humanSize((total-kb["SwapFree:"])*1024) + " of " + humanSize(total*1024) + " used"
}

var (
	// MariaDB's client prints its own number first and the release after "Distrib"
	// (10.x) or "from" (11 and later).
	dbVersionRe   = regexp.MustCompile(`(?:Distrib|from) (\d+\.\d+\.\d+)(-MariaDB)?`)
	toolVersionRe = regexp.MustCompile(`\d+\.\d+(\.\d+)*`)
)

func parseToolVersion(out string) string {
	if m := dbVersionRe.FindStringSubmatch(out); m != nil {
		if m[2] != "" {
			return "MariaDB " + m[1]
		}
		return m[1]
	}
	return toolVersionRe.FindString(out)
}

func toolVersion(name string, args ...string) string {
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, args...).CombinedOutput()
	if err != nil {
		return ""
	}
	return parseToolVersion(string(out))
}
