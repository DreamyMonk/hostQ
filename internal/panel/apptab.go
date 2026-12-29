package panel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// The page App settings of a website.

// AppUse is what that page shows.
type AppUse struct {
	On, OwnUser, Running, Answers, Stopped, Public bool
	Kind, Name, ID, Start, Env, State, Used        string
	Log, Installed                                 string
	MemMB, Port                                    int
	Runtimes                                       []AppRuntime
	Mems                                           []int
	Packages                                       string // the file that lists them, if there is one
	Build                                          bool   // package.json has a build step
	Behind                                         string // what is in the way of turning it on
}

type appPackageFile struct {
	Scripts map[string]string `json:"scripts"`
}

// appPackage reads package.json. The website can write anything there.
func (a *App) appPackage(root string) (p appPackageFile) {
	if data, err := a.readSmall(filepath.Join(root, "package.json")); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	return p
}

func (a *App) appUse(site Site, m SiteMeta, log bool) AppUse {
	u := AppUse{On: m.App != nil, OwnUser: m.User != "", Runtimes: a.appRuntimes()}
	for _, mb := range appMemChoices {
		if mem := serverMemMB(); mem <= 0 || mb <= mem*3/4 {
			u.Mems = append(u.Mems, mb)
		}
	}
	if !u.On {
		switch {
		case !u.OwnUser:
			u.Behind = "The website needs its own user first."
		case m.Locked:
			u.Behind = "Its code is locked. Unlock it first."
		case site.Backend == "apache":
			u.Behind = "Switch it from Apache to Nginx first."
		}
		return u
	}
	app := *m.App
	u.Kind, u.ID, u.Name, u.Start, u.Env, u.MemMB, u.Port, u.Stopped = app.Kind, app.Kind+":"+app.Version, app.name(), app.Start, strings.Join(app.Env, "\n"), app.MemMB, app.Port, app.Stopped
	state := map[string]string{}
	out, _ := tuneRun("systemctl", "show", "-p", "ActiveState,SubState,MemoryCurrent", siteAppUnit(m.User))
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			state[k] = v
		}
	}
	u.Running = state["ActiveState"] == "active"
	if n, err := strconv.ParseInt(state["MemoryCurrent"], 10, 64); u.Running && err == nil {
		u.Used = humanSize(n)
	}
	u.Answers = u.Running && appAnswers(app.Port, 0)
	u.Public = u.Answers && listensToAll(app.Port, readServer("/proc/net/tcp")+readServer("/proc/net/tcp6"))
	switch {
	case m.Suspended:
		u.State = "Off, because the website is suspended"
	case app.Stopped:
		u.State = "Stopped"
	case u.Answers:
		u.State = "Running"
	case u.Running:
		u.State = "Started, but it does not listen on its port"
	default:
		u.State = "It ends right after it starts"
	}
	for _, name := range map[string][]string{"node": {"package.json"}, "python": {"requirements.txt"}}[app.Kind] {
		if system.PathTaken(filepath.Join(site.Root, name)) {
			u.Packages = name
		}
	}
	u.Build = app.Kind == "node" && a.appPackage(site.Root).Scripts["build"] != ""
	if log {
		u.Log = secretRe.ReplaceAllString(siteAppLog(m.User, 80), "${1}[hidden]")
		data, _ := os.ReadFile(a.appInstallLog(site.Domain))
		u.Installed = string(data)
	}
	return u
}

// listensToAll reads the tables of the system: whether something waits on this port for
// connections from outside too.
func listensToAll(port int, tables string) bool {
	end := fmt.Sprintf(":%04X", port)
	for _, line := range strings.Split(tables, "\n") {
		if f := strings.Fields(line); len(f) > 3 && f[3] == "0A" && strings.HasSuffix(f[1], end) && strings.Trim(strings.TrimSuffix(f[1], end), "0") == "" {
			return true
		}
	}
	return false
}

func (a *App) appTab(site Site, data map[string]any) {
	m, _ := a.loadSiteMeta(site.Domain)
	use := a.appUse(site, m, true)
	if data["Customer"] != nil {
		use.Log, use.Installed = a.hidePaths(use.Log), a.hidePaths(use.Installed)
	}
	data["App"] = use
}

// ---- What the forms do ------------------------------------------------------------

var (
	appKeyRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,99}$`)
	appKeysOurs = map[string]bool{"PORT": true, "HOME": true, "PATH": true}
)

// parseAppEnv reads one NAME=value in each line, as in a file .env.
func parseAppEnv(text string) ([]string, error) {
	env := []string{}
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if line = strings.TrimSpace(line); line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case !ok || !appKeyRe.MatchString(key):
			return nil, fmt.Errorf("%q is not a setting. Write one NAME=value in each line", system.Shorten(key, 40))
		case appKeysOurs[key]:
			return nil, fmt.Errorf("%s is set by hostQ. Leave it out", key)
		case len(value) > 8000 || strings.ContainsAny(value, "\x00"):
			return nil, fmt.Errorf("the value of %s is too long", key)
		}
		if n := len(value); n > 1 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		}
		if env = append(env, key+"="+value); len(env) > 100 {
			return nil, errors.New("an app can have 100 settings")
		}
	}
	return env, nil
}

func checkAppStart(start string) (string, error) {
	start = strings.TrimSpace(start)
	if start == "" {
		return "", errors.New("write the command that starts the app")
	}
	if len(start) > 1000 || strings.ContainsAny(start, "\n\r\x00") {
		return "", errors.New("the command has to be one line")
	}
	return start, nil
}

// runTool answers the forms of the page App settings. The administrator
// decides who may turn websites into apps, and how much memory they get, because they
// take from the whole server.
func (a *App) runTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	if customer {
		if c, _ := customerOf(r); !c.Apps && (action == "run-on" || action == "run-off") {
			return res, errors.New("ask your administrator to change this")
		}
		defer func() { err = a.customerError(err) }()
	}
	if action == "run-install" {
		return a.appInstall(r, site)
	}
	wait := false
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		now, ok := a.findSite(site.Domain)
		m, known := a.siteMetaOf(site.Domain)
		if !ok || !known || customer && !now.Enabled {
			err = errors.New("the website is not available")
			return
		}
		if m.App == nil && action != "run-on" {
			err = errors.New("this website is not an app")
			return
		}
		var app SiteApp
		if m.App != nil {
			app = *m.App
		}
		switch action {
		case "run-on":
			if m.App != nil {
				err = errors.New("this website is an app already")
				return
			}
			if now.WP {
				err = errWPInTheWay
				return
			}
			res.msg, err = a.turnIntoApp(now, r.FormValue("runtime"))
			wait = err == nil
			return
		case "run-off":
			res.msg, err = site.Domain+" is an ordinary website again.", a.endApp(now)
			return
		case "run-save":
			if app.Start, err = checkAppStart(r.FormValue("start")); err != nil {
				return
			}
			if app.Env, err = parseAppEnv(r.FormValue("env")); err != nil {
				return
			}
			if id := r.FormValue("runtime"); id != "" {
				run, there := a.appRuntime(id)
				if !there || run.Kind != app.Kind {
					err = errors.New("this version is not on the server")
					return
				}
				app.Version = run.Version
			}
			if mb, e := strconv.Atoi(r.FormValue("mem")); e == nil && !customer {
				for _, choice := range a.appUse(now, SiteMeta{}, false).Mems {
					if choice == mb {
						app.MemMB = mb
					}
				}
			}
			res.msg, wait = "Saved.", !app.Stopped
			err = a.setSiteApp(now, &app)
		case "run-start", "run-restart":
			app.Stopped = false
			m.App = &app
			if err = a.runSiteApp(m, action == "run-restart"); err == nil {
				res.msg, wait, err = "The app runs.", true, a.saveSiteMeta(m)
			}
		case "run-stop":
			app.Stopped = true
			m.App = &app
			if err = a.runSiteApp(m, false); err == nil {
				res.msg, err = "The app is stopped. Visitors see an error page until you start it.", a.saveSiteMeta(m)
			}
		default:
			err = errUnknownAction
		}
	})
	a.cache.invalidate("sites", "answer:"+site.Domain)
	if err == nil && wait {
		err = a.appIsUp(site.Domain)
	}
	return res, err
}

// turnIntoApp also fills a website that is still empty with a small app.
func (a *App) turnIntoApp(site Site, id string) (string, error) {
	run, ok := a.appRuntime(id)
	if !ok {
		return "", errors.New("turn on Node.js or Python on the page Services first")
	}
	if siteIsBlank(site.Root) {
		if err := writeAppStarter(site.Root, run.Kind); err != nil {
			return "", err
		}
	}
	app := a.appDefaults(site, run)
	if err := a.setSiteApp(site, &app); err != nil {
		return "", err
	}
	return site.Domain + " is now a " + run.Name + " app.", nil
}

// appIsUp waits for the app, outside the lock, and says what it wrote when it does not
// start.
func (a *App) appIsUp(domain string) error {
	m, ok := a.loadSiteMeta(domain)
	if !ok || m.App == nil || m.App.Stopped || m.Suspended {
		return nil
	}
	for until := time.Now().Add(30 * time.Second); time.Now().Before(until); {
		if appAnswers(m.App.Port, 2*time.Second) {
			return nil
		}
		// One that ended twice will do so again.
		out, _ := tuneRun("systemctl", "show", "-p", "NRestarts", "--value", siteAppUnit(m.User))
		if n, _ := strconv.Atoi(strings.TrimSpace(out)); n > 1 {
			break
		}
	}
	return errors.New("the settings are saved, but the app does not listen on the port in PORT. What it wrote is at the end of this page")
}

func (a *App) appInstallLog(domain string) string {
	return filepath.Join(a.cfg.DataDir, "sites", domain+".app.log")
}

// ---- Packages -----------------------------------------------------------------------

// appInstallSteps are the commands that fetch what an app needs, and build it.
func appInstallSteps(kind string, has func(name string) bool, build bool) [][]string {
	if kind == "python" {
		steps := [][]string{}
		if !has(".venv/bin/python3") {
			steps = append(steps, []string{"/usr/bin/python3", "-m", "venv", ".venv"})
		}
		return append(steps, []string{".venv/bin/python3", "-m", "pip", "install", "--disable-pip-version-check", "-r", "requirements.txt"})
	}
	install := []string{"npm", "install", "--no-audit", "--no-fund"}
	switch {
	case has("package-lock.json"):
		install[1] = "ci"
	case has("pnpm-lock.yaml"):
		install = []string{"npx", "--yes", "pnpm", "install", "--frozen-lockfile"}
	case has("yarn.lock"):
		install = []string{"npx", "--yes", "yarn", "install"}
	}
	steps := [][]string{install}
	if build {
		steps = append(steps, []string{"npm", "run", "build"})
	}
	return steps
}

// lastVictim makes the system end these commands first when the memory runs out, and
// not the database or another website.
const lastVictim = `echo 800 > /proc/self/oom_score_adj 2>/dev/null; exec nice -n 10 "$@"`

// appInstall runs them as the user of the website, and then restarts the app. Nothing
// else has to wait for it.
func (a *App) appInstall(r *http.Request, site Site) (res toolResult, err error) {
	m, ok := a.loadSiteMeta(site.Domain)
	if !ok || m.App == nil {
		return res, errors.New("this website is not an app")
	}
	unlock, free := a.tryLock("app-" + m.User)
	if !free {
		return res, errors.New("this is running already")
	}
	defer unlock()
	if err := a.roomFor(site.Domain, 0); err != nil {
		return res, err
	}
	has := func(name string) bool { return system.PathTaken(filepath.Join(m.Root, filepath.FromSlash(name))) }
	if need := map[string]string{"node": "package.json", "python": "requirements.txt"}[m.App.Kind]; !has(need) {
		return res, fmt.Errorf("there is no %s in the folder of the website", need)
	}
	build := r.FormValue("build") == "1" && a.appPackage(m.Root).Scripts["build"] != ""
	log := ""
	for _, step := range appInstallSteps(m.App.Kind, has, build) {
		cmd, cancel, ok := webCommand(15*time.Minute, m.Root, "/bin/sh", append([]string{"-c", lastVictim, "sh"}, step...)...)
		if !ok {
			cancel()
			return res, siteuser.ErrNoWebUser
		}
		cmd.Env = append(cmd.Env, "PATH="+appPath(m.Root, *m.App), "CI=1")
		cmd.Env = append(cmd.Env, m.App.Env...)
		out, e := siteOutput(cmd, true)
		cancel()
		log += "$ " + strings.Join(step, " ") + "\n" + strings.TrimSpace(string(out)) + "\n\n"
		if e != nil {
			err = fmt.Errorf("%s did not work. What it wrote is on this page", strings.Join(step[:system.Min(len(step), 3)], " "))
			break
		}
	}
	log = plainLog(system.Tail(log, 20000))
	_ = system.WriteFileAtomic(a.appInstallLog(site.Domain), []byte(log), 0600)
	if err != nil {
		return res, err
	}
	a.withConfigLock(func() {
		if now, ok := a.siteMetaOf(site.Domain); ok && now.App != nil && !now.App.Stopped {
			err = a.runSiteApp(now, true)
		}
	})
	if err == nil {
		err = a.appIsUp(site.Domain)
	}
	res.msg = "The packages are installed, and the app was restarted."
	return res, err
}

var colourRe = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")

// plainLog takes out what only a terminal understands.
func plainLog(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(colourRe.ReplaceAllString(s, ""), "\r", "\n"))
}
