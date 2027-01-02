package panel

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

var hostqCronFile = "/etc/cron.d/hostq-user-jobs"

var (
	cronPartRe = regexp.MustCompile(`^(?:\*|(\d{1,2})(?:-(\d{1,2}))?)(?:/(\d{1,2}))?$`)
	cronEnvRe  = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*=`)
	cronLineRe = regexp.MustCompile(`^((?:\S+\s+){4}\S+)\s+(\S+)\s+(.*)$`)
	cronMu     sync.Mutex
)

func (a *App) cron(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		a.cronAction(w, r)
		return
	}
	a.render(w, "cron", map[string]any{
		"Title":  "Scheduled Tasks",
		"Jobs":   a.listCronJobs(),
		"Output": r.URL.Query().Get("output"),
	})
}

func (a *App) cronAction(w http.ResponseWriter, r *http.Request) {
	action := r.FormValue("action")
	output := ""
	switch action {
	case "create":
		job, err := cronJobFrom(r)
		if err != nil {
			output = "Failed: " + err.Error()
			break
		}
		job.User = cleanCronUser(r.FormValue("user"))
		if err := a.addCronJob(job); err != nil {
			output = "Cron save failed: " + err.Error()
		} else {
			output = "Cron job added."
			a.audit("cron.create", "success", job.Name)
		}
	case "delete":
		id := strings.TrimSpace(r.FormValue("id"))
		if err := a.deleteCronJob(id); err != nil {
			output = "Cron delete failed: " + err.Error()
		} else {
			output = "Cron job deleted."
			a.audit("cron.delete", "success", id)
		}
	}
	http.Redirect(w, r, "/cron?output="+url.QueryEscape(output), http.StatusSeeOther)
}

func (a *App) listCronJobs() []CronJob {
	jobs := []CronJob{}
	jobs = append(jobs, readHostQCronFile("/etc/cron.d/hostq-backups", "hostQ backups")...)
	jobs = append(jobs, readHostQCronFile(hostqCronFile, "managed")...)
	sort.Slice(jobs, func(i, j int) bool {
		if jobs[i].Source == jobs[j].Source {
			return jobs[i].Name < jobs[j].Name
		}
		return jobs[i].Source < jobs[j].Source
	})
	return jobs
}

func readHostQCronFile(path, source string) []CronJob {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return parseCronJobs(string(data), source)
}

func parseCronJobs(data, source string) []CronJob {
	jobs := []CronJob{}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || cronEnvRe.MatchString(line) {
			continue
		}
		m := cronLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		fields, command := strings.Fields(m[1]), m[3]
		id := ""
		name := source
		if marker := strings.LastIndex(command, "# hostq:"); marker >= 0 {
			meta := strings.TrimSpace(strings.TrimPrefix(command[marker:], "# hostq:"))
			command = strings.TrimSpace(command[:marker])
			parts := strings.SplitN(meta, ":", 2)
			id = strings.TrimSpace(parts[0])
			if len(parts) > 1 {
				name = strings.TrimSpace(parts[1])
			}
		}
		if id == "" {
			id = source + "-" + strings.ReplaceAll(fields[0]+"-"+fields[1]+"-"+fields[2]+"-"+fields[3]+"-"+fields[4], "*", "x")
		}
		jobs = append(jobs, CronJob{
			ID:       id,
			Name:     name,
			Schedule: strings.Join(fields, " "),
			User:     m[2],
			Command:  strings.ReplaceAll(command, `\%`, "%"),
			Source:   source,
		})
	}
	return jobs
}

// editCronJobs changes hostQ's own jobs. When the file cannot be read, nothing is
// written: the other jobs would be lost.
func editCronJobs(change func([]CronJob) []CronJob) error {
	cronMu.Lock()
	defer cronMu.Unlock()
	data, err := os.ReadFile(hostqCronFile)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return system.WriteFileAtomic(hostqCronFile, []byte(renderCronJobs(change(parseCronJobs(string(data), "managed")))), cronMode)
}

func (a *App) addCronJob(job CronJob) error {
	job.User = a.cronUser(job)
	return editCronJobs(func(jobs []CronJob) []CronJob { return append(jobs, job) })
}

// maxCronCommand: cron gives up on the whole file at a line of about 1000.
const maxCronCommand = 800

// cronJobFrom reads a new task from a form, without its user.
func cronJobFrom(r *http.Request) (CronJob, error) {
	job := CronJob{
		ID:       fmt.Sprintf("%d", time.Now().UnixNano()),
		Name:     cleanCronName(r.FormValue("name")),
		Schedule: cleanCronSchedule(r.FormValue("minute"), r.FormValue("hour"), r.FormValue("day"), r.FormValue("month"), r.FormValue("weekday")),
		Command:  cleanCronCommand(r.FormValue("command")),
		Source:   "managed",
	}
	return job, checkCronJob(job)
}

func checkCronJob(job CronJob) error {
	if job.Name == "" || job.Command == "" || job.Schedule == "" {
		return errors.New("a task needs a name, a command, and a valid schedule. Minutes go from 0 to 59, hours 0 to 23, days 1 to 31, months 1 to 12, weekdays 0 to 7")
	}
	if len(strings.ReplaceAll(job.Command, "%", `\%`)) > maxCronCommand || len(job.Name) > 60 {
		return errors.New("the command is too long. Put it in a script and run that")
	}
	return nil
}

func (a *App) deleteCronJob(id string) error {
	return dropCronJobs(func(job CronJob) bool { return job.ID == id })
}

func dropCronJobs(gone func(CronJob) bool) error {
	if !system.FileExists(hostqCronFile) {
		return nil
	}
	return editCronJobs(func(jobs []CronJob) []CronJob {
		kept := []CronJob{}
		for _, job := range jobs {
			if !gone(job) {
				kept = append(kept, job)
			}
		}
		return kept
	})
}

func renderCronJobs(jobs []CronJob) string {
	var b strings.Builder
	b.WriteString("SHELL=/bin/bash\n")
	b.WriteString("PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n")
	b.WriteString("# Managed by hostQ. Edit it on the Scheduled Tasks page.\n")
	for _, job := range jobs {
		// cron ends the command at a bare percent sign.
		command := strings.ReplaceAll(job.Command, "%", `\%`)
		b.WriteString(fmt.Sprintf("%s %s %s # hostq:%s:%s\n", job.Schedule, job.User, command, job.ID, job.Name))
	}
	return b.String()
}

func cleanCronSchedule(minute, hour, day, month, weekday string) string {
	fields := []string{
		cleanCronField(minute, 0, 59),
		cleanCronField(hour, 0, 23),
		cleanCronField(day, 1, 31),
		cleanCronField(month, 1, 12),
		cleanCronField(weekday, 0, 7),
	}
	for _, field := range fields {
		if field == "" {
			return ""
		}
	}
	return strings.Join(fields, " ")
}

// cleanCronField accepts *, 5, 1-5, */10 and lists of those. One value cron does
// not accept makes it ignore the whole file, with every other job in it.
func cleanCronField(value string, min, max int) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "*"
	}
	for _, part := range strings.Split(value, ",") {
		m := cronPartRe.FindStringSubmatch(part)
		if m == nil {
			return ""
		}
		num := func(s string, fallback int) int {
			if s == "" {
				return fallback
			}
			n, _ := strconv.Atoi(s)
			return n
		}
		lo := num(m[1], min)
		hi := num(m[2], lo)
		step := num(m[3], 1)
		if lo < min || hi > max || lo > hi || step < 1 || step > max {
			return ""
		}
		if m[3] != "" && m[1] != "" && m[2] == "" {
			return "" // a step needs a range
		}
	}
	return value
}

func cleanCronName(value string) string {
	value = strings.TrimSpace(value)
	value = regexp.MustCompile(`[^a-zA-Z0-9._ -]+`).ReplaceAllString(value, "-")
	return strings.Trim(value, ". -")
}

func cleanCronUser(value string) string {
	switch strings.TrimSpace(value) {
	case distro.Here.WebUser:
		return distro.Here.WebUser
	default:
		return "root"
	}
}

func cleanCronCommand(value string) string {
	value = strings.TrimSpace(value)
	return strings.Map(func(c rune) rune {
		if c < ' ' && c != '\t' || c == 0x7f {
			return -1
		}
		return c
	}, value)
}

// cronJobOf reports whether a task belongs to a website: its command names the
// website's folder or address.
func cronJobOf(job CronJob, domain string) bool {
	return regexp.MustCompile(`(^|[/\s"'=.])` + regexp.QuoteMeta(domain) + `($|[/\s"':?])`).MatchString(job.Command)
}
