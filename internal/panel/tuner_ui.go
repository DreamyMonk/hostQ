package panel

import (
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// BudgetRow is one line of the memory budget.
type BudgetRow struct {
	Name, Note string
	LimitMB    int
	Percent    int          // of all memory
	Color      template.CSS // the name of a colour of the panel
	Now        string
}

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

func mbText(mb int) string {
	if mb >= 1024 {
		return strconv.FormatFloat(float64(mb)/1024, 'f', 1, 64) + " GB"
	}
	return strconv.Itoa(mb) + " MB"
}

// memoryNow adds up what the programs of each kind use, in KB. Memory that they
// share is counted once ("Pss"), which a plain sum of RSS gets wrong for PHP.
func memoryNow() map[string]int {
	sums := map[string]int{}
	for _, dir := range globServer("/proc/[0-9]*") {
		comm, _ := os.ReadFile(filepath.Join(dir, "comm"))
		name := strings.TrimSpace(string(comm))
		kind := ""
		switch {
		case strings.HasPrefix(name, "php-fpm"):
			kind = "php"
		case strings.HasPrefix(name, "mariadb"), strings.HasPrefix(name, "mysqld"):
			kind = "db"
		case strings.HasPrefix(name, "redis-server"):
			kind = "redis"
		case strings.HasPrefix(name, "apache2"):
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

func (p TunePlan) budget(now map[string]int) []BudgetRow {
	used := func(kinds ...string) string {
		kb := 0
		for _, k := range kinds {
			kb += now[k]
		}
		if kb == 0 {
			return "not running"
		}
		return mbText((kb + 512) / 1024)
	}
	plural := "s"
	if p.Workers() == 1 {
		plural = ""
	}
	rows := []BudgetRow{
		{Name: "PHP", Note: fmt.Sprintf("%d worker%s at once, about %d MB each", p.Workers(), plural, p.WorkerMB), LimitMB: p.PHPMB(), Color: "--c-purple", Now: used("php")},
		{Name: "MariaDB", Note: fmt.Sprintf("%s for data, %d connections", mbText(p.BufferPoolMB), p.MaxConnections), LimitMB: p.DBMB(), Color: "--brand-2", Now: used("db")},
	}
	if p.OwnRedisMB > 0 {
		row := BudgetRow{Name: "Redis of websites", Note: "for those that have their own", LimitMB: p.OwnRedisMB, Color: "--c-salmon"}
		if p.RedisMB == 0 { // all that runs is theirs
			row.Now = used("redis")
		}
		rows = append(rows, row)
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
		rows[i].Percent = rows[i].LimitMB * 100 / maxInt(p.MemMB, p.TotalMB())
	}
	return rows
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
		data["Plan"], data["Budget"], data["Total"], data["Free"] = p, p.budget(memoryNow()), mbText(p.TotalMB()), mbText(maxInt(p.FreeMB(), 0))
		data["Mem"], data["Over"] = mbText(p.MemMB), p.FreeMB() < 0
		data["Tuned"], data["When"] = tuned, state.Applied
		data["Was"], data["Changed"] = mbText(state.MemMB), tuned && state.changedSize(p.MemMB)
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
		_ = writeFileAtomic(a.tuneReportPath(), []byte(rep.String()+"\n"), 0600)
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
	fmt.Printf("%s of memory, %d processor core(s)\n\n", mbText(p.MemMB), p.CPUs)
	for _, row := range p.budget(memoryNow()) {
		fmt.Printf("  %-26s at most %-8s now %-12s %s\n", row.Name, mbText(row.LimitMB), row.Now, row.Note)
	}
	for _, s := range p.PHP {
		fmt.Printf("  PHP %s: %d worker(s), %d MB for compiled code\n", s.Version, s.Workers, s.OPcacheMB)
	}
	fmt.Printf("  %-26s %s of %s\n", "Together", mbText(p.TotalMB()), mbText(p.MemMB))
	if p.FreeMB() < 0 {
		fmt.Println("\n  This is more than the server has. It will lean on swap when busy.")
	}
	if mode == "--check" {
		fmt.Println("\nNothing was changed. To apply this: sudo hostq tune")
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

const tunerTemplates = `
{{define "performance"}}
<div class="page-head">
  <div><h1>Performance</h1><p>Divides this server's memory, so that everything still fits when it is busy.</p></div>
  {{if .Plan}}<div class="actions">{{if .Tuned}}<form method="post" action="/performance" data-busy="Going back…" data-confirm="Go back to the settings from before? PHP and the database restart, which takes a few seconds."><button class="btn" name="action" value="undo">Undo</button></form>{{end}}
  <form method="post" action="/performance" data-busy="Tuning…" data-confirm="Tune this server now? PHP and the database restart, so websites may show an error for a few seconds. A part that does not work with the new settings gets its old ones back."><button class="btn primary" name="action" value="tune">{{icon "activity"}} {{if .Tuned}}Tune again{{else}}Tune this server{{end}}</button></form></div>{{end}}
</div>
{{if .Error}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>There is nothing to tune here.</b> {{.Error}}</div></div>{{else}}
{{if .Changed}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>The memory changed from {{.Was}} to {{.Mem}}.</b> Tune again to use the new size.</div></div>
{{else if .Tuned}}<div class="pk-alert ok">{{icon "check"}}<div class="grow"><b>Tuned for {{.Mem}}.</b> {{.When.Format "Jan 02, 2006 15:04"}}</div></div>
{{else}}<div class="pk-alert">{{icon "info"}}<div class="grow"><b>Not tuned yet.</b> Below is what hostQ would set. Nothing changes until you press the button.</div></div>{{end}}
{{if .Over}}<div class="pk-alert warn">{{icon "alert"}}<div class="grow"><b>This is more than the server has.</b> It works, but leans on swap when it is busy. Fewer PHP versions, no Redis, or a larger server helps.</div></div>{{end}}

<div class="pk-box"><div class="pk-box-h">Memory budget</div><div class="pk-box-b">
  <p style="margin:0 0 10px"><b>{{.Total}}</b> of {{.Mem}} when everything is at its limit{{if not .Over}}, {{.Free}} to spare{{end}}</p>
  <div aria-hidden="true" style="display:flex;gap:2px;height:14px;border-radius:4px;overflow:hidden;background:var(--surface-2)">{{range .Budget}}<div title="{{.Name}}" style="width:{{.Percent}}%;background:var({{.Color}})"></div>{{end}}</div>
</div>
<div style="overflow-x:auto"><table><thead><tr><th>Part</th><th>At most</th><th>Now</th><th>What that means</th></tr></thead><tbody>
  {{range .Budget}}<tr><td><span aria-hidden="true" style="display:inline-block;width:10px;height:10px;border-radius:2px;margin-right:8px;background:var({{.Color}})"></span><b>{{.Name}}</b></td><td>{{.LimitMB}} MB</td><td>{{.Now}}</td><td class="muted">{{.Note}}</td></tr>{{end}}
</tbody></table></div></div>

<div class="pk-box"><div class="pk-box-h">PHP versions <a href="/php">Choose for each website</a></div>
<table><thead><tr><th>Version</th><th>Workers</th><th>Compiled code</th><th></th></tr></thead><tbody>
  {{range .Plan.PHP}}<tr><td><b>PHP {{.Version}}</b></td><td>{{.Workers}}</td><td>{{.OPcacheMB}} MB</td><td class="muted">{{if .Admin}}Only for phpMyAdmin{{else}}Used by websites{{end}}</td></tr>{{end}}
</tbody></table>
<div class="pk-box-b"><p class="muted" style="margin:0">Versions that nothing uses are switched off. They start by themselves when a website needs them.</p></div></div>

<div class="pk-box"><div class="pk-box-h">What else it does</div><div class="pk-box-b"><ul style="margin:0;padding-left:18px">
  <li>Nginx compresses styles, scripts and data, not only pages, and takes more visitors at once.</li>
  <li>If memory still runs out, the system ends a PHP worker before the database.</li>
  <li>Settings that you made yourself in the files of PHP, MariaDB, Nginx, Redis or Linux stay as they are.</li>
  <li>It never runs by itself. After you change the size of the server, come back here.</li>
</ul></div></div>
{{end}}
{{if .Report}}<details class="up-rel pk-box"><summary><b>Details of the last run</b></summary><pre class="pk-log">{{range .Report}}{{.}}
{{end}}</pre></details>{{end}}
<p class="muted" style="font-size:12px">The console works too: <span class="mono">sudo hostq tune --check</span></p>
{{end}}
`
