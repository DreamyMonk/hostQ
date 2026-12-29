package panel

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/tuner"
)

// tuneNotice is shown on Home while the memory is not divided, or was divided
// for a server of another size.
func (a *App) tuneNotice() string {
	mem := serverMemMB()
	if mem == 0 {
		return ""
	}
	state, tuned := a.tuneState()
	switch {
	case !tuned:
		return "This server is not tuned for its memory."
	case state.changedSize(mem):
		return "This server's memory changed since it was tuned."
	}
	return ""
}

func (s TuneState) changedSize(mem int) bool {
	return s.MemMB > 0 && (mem > s.MemMB*115/100 || mem < s.MemMB*85/100)
}

// memoryNow adds up what the programs of each kind use, in KB. Memory that they
// share is counted once ("Pss"), which a plain sum of RSS gets wrong for PHP.
func memoryNow() map[string]int {
	sums := map[string]int{}
	for _, path := range globServer("/sys/fs/cgroup/system.slice/hostq-app-*.service/memory.current") {
		data, _ := os.ReadFile(path)
		if n, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
			sums["apps"] += n / 1024
		}
	}
	for _, dir := range globServer("/proc/[0-9]*") {
		comm, _ := os.ReadFile(filepath.Join(dir, "comm"))
		name := strings.TrimSpace(string(comm))
		kind := ""
		switch {
		case strings.HasPrefix(name, "php-fpm"):
			kind = "php"
		case strings.HasPrefix(name, "mariadb"), strings.HasPrefix(name, "mysqld"):
			kind = "db"
		case strings.HasPrefix(name, "redis-server"), strings.HasPrefix(name, "valkey-server"):
			kind = "redis"
		case strings.HasPrefix(name, "apache2"), name == "httpd":
			kind = "apache"
		case strings.HasPrefix(name, "nginx"):
			kind = "nginx"
		case strings.HasPrefix(name, "hostq-panel"):
			kind = "hostq"
		default:
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, "smaps_rollup"))
		field := "Pss:"
		if err != nil {
			data, _ = os.ReadFile(filepath.Join(dir, "status"))
			field = "VmRSS:"
		}
		for _, line := range strings.Split(string(data), "\n") {
			if f := strings.Fields(line); len(f) > 1 && f[0] == field {
				kb, _ := strconv.Atoi(f[1])
				sums[kind] += kb
				break
			}
		}
	}
	return sums
}

func (a *App) performance(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.performanceAction(w, r)
		return
	}
	data := map[string]any{"Title": "Performance"}
	p, err := a.currentPlan()
	if err != nil {
		data["Error"] = err.Error()
	} else {
		state, tuned := a.tuneState()
		data["Plan"], data["Budget"], data["Total"], data["Free"] = p, p.Budget(memoryNow()), tuner.SizeText(p.TotalMB()), tuner.SizeText(system.Max(p.FreeMB(), 0))
		data["Mem"], data["Over"] = tuner.SizeText(p.MemMB), p.FreeMB() < 0
		data["Tuned"], data["When"] = tuned, state.Applied
		data["Was"], data["Changed"] = tuner.SizeText(state.MemMB), tuned && state.changedSize(p.MemMB)
	}
	data["Report"] = a.takeTuneReport()
	a.render(w, "performance", data)
}

func (a *App) tuneReportPath() string { return filepath.Join(a.cfg.DataDir, "tuning-report.txt") }

// takeTuneReport returns the lines of the last run, until the next one.
func (a *App) takeTuneReport() []string {
	data, err := os.ReadFile(a.tuneReportPath())
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func (a *App) performanceAction(w http.ResponseWriter, r *http.Request) {
	action, msg := r.FormValue("action"), ""
	var rep TuneReport
	var err error
	switch action {
	case "tune":
		a.withConfigLock(func() { rep, err = a.tuneServer() })
		msg = "The server is tuned for its memory."
	case "undo":
		a.withConfigLock(func() { rep = a.untuneServer() })
		msg = "The settings from before the tuning are back."
	default:
		err = errors.New("unknown action")
	}
	if len(rep.Lines) > 0 {
		_ = system.WriteFileAtomic(a.tuneReportPath(), []byte(rep.String()+"\n"), 0600)
	}
	status := "success"
	if err != nil {
		msg = "Failed: " + err.Error()
	} else if rep.Failed {
		msg = "Some parts failed and kept their old settings. See the details on this page."
	}
	if err != nil || rep.Failed {
		status = "failure"
		w.Header().Set(resultHeader, "failed")
	}
	a.audit("performance."+action, status, "")
	http.Redirect(w, r, "/performance?output="+queryEscape(msg), http.StatusSeeOther)
}

// runTuneCLI is: hostq tune [--check | --undo]
func (a *App) runTuneCLI(args []string) error {
	mode := ""
	if len(args) > 0 {
		mode = args[0]
	}
	if len(args) > 1 || mode != "" && mode != "--check" && mode != "--undo" {
		return errors.New("usage: hostq tune [--check | --undo]")
	}
	if mode == "--undo" {
		var rep TuneReport
		a.withConfigLock(func() { rep = a.untuneServer() })
		fmt.Println(rep)
		if rep.Failed {
			return errors.New("not everything could be put back")
		}
		return nil
	}
	p, err := a.currentPlan()
	if err != nil {
		return err
	}
	fmt.Printf("%s of memory, %d processor core(s)\n\n", tuner.SizeText(p.MemMB), p.CPUs)
	for _, row := range p.Budget(memoryNow()) {
		fmt.Printf("  %-26s at most %-8s now %-12s %s\n", row.Name, tuner.SizeText(row.LimitMB), row.Now, row.Note)
	}
	for _, s := range p.PHP {
		fmt.Printf("  PHP %s: %d worker(s), %d MB for compiled code\n", s.Version, s.Workers, s.OPcacheMB)
	}
	fmt.Printf("  %-26s %s of %s\n", "Together", tuner.SizeText(p.TotalMB()), tuner.SizeText(p.MemMB))
	if p.FreeMB() < 0 {
		fmt.Println("\n  This is more than the server has. It will lean on swap when busy.")
	}
	if mode == "--check" {
		fmt.Println("\nNothing was changed. To apply this: " + distro.AsRoot("hostq tune"))
		return nil
	}
	var rep TuneReport
	a.withConfigLock(func() { rep, err = a.tuneServer() })
	fmt.Printf("\n%s\n", rep)
	if err == nil && rep.Failed {
		err = errors.New("some parts kept their old settings")
	}
	return err
}
