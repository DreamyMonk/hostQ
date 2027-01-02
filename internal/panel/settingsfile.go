package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/oldserver"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// All settings of the websites of a server in one file that people can read, compare and
// keep. On a new server, hostQ makes the websites again from it. Their files and databases
// are in the backups.
//
// There is no password in it, and no key or token. A file like this gets copied around.
//
// Nobody knows who wrote a file that comes in. It goes through the same checks as the
// settings of a server that websites are moved from.

const settingsFormat = 1

type SettingsFile struct {
	Format   int            `json:"hostq_settings"`
	Version  string         `json:"version"`
	Server   string         `json:"server"`
	Made     string         `json:"made,omitempty"`
	Websites []FileSite     `json:"websites"`
	People   []FileCustomer `json:"customers,omitempty"`
}

type FileSite struct {
	Domain       string       `json:"domain"`
	Aliases      []string     `json:"aliases,omitempty"`
	Folder       string       `json:"folder"` // what visitors see, below the folder of the website
	PHP          string       `json:"php,omitempty"`
	App          *FileApp     `json:"app,omitempty"`
	Suspended    bool         `json:"suspended,omitempty"`
	Apache       bool         `json:"apache,omitempty"`
	Cache        bool         `json:"page_cache,omitempty"`
	CacheMinutes int          `json:"page_cache_minutes,omitempty"`
	Smart        bool         `json:"smart_clearing,omitempty"`
	WebP         bool         `json:"smaller_pictures,omitempty"`
	Redis        bool         `json:"redis,omitempty"`
	Locked       bool         `json:"code_locked,omitempty"`
	FreePrograms bool         `json:"php_may_start_programs,omitempty"`
	Extensions   []string     `json:"php_extensions,omitempty"`
	PHPSettings  []string     `json:"php_settings,omitempty"`
	WebServer    *WebRules    `json:"web_server,omitempty"`
	Nginx        []string     `json:"nginx,omitempty"`
	Git          *FileGit     `json:"git,omitempty"`
	Tasks        []FileTask   `json:"tasks,omitempty"`
	Backups      *FileBackups `json:"backups,omitempty"`
}

type FileApp struct {
	Kind     string   `json:"kind"`
	Version  string   `json:"version"`
	Start    string   `json:"start"`
	MemoryMB int      `json:"memory_mb"`
	Settings []string `json:"settings,omitempty"` // only the names: the values can be passwords
}

type FileGit struct {
	Repo   string   `json:"repository"`
	Branch string   `json:"branch,omitempty"`
	Web    string   `json:"web_folder,omitempty"`
	Steps  []string `json:"commands,omitempty"`
	Auto   bool     `json:"deploy_by_itself,omitempty"`
}

type FileTask struct {
	Name     string `json:"name"`
	Schedule string `json:"schedule"`
	Command  string `json:"command"`
}

type FileBackups struct {
	Every      string `json:"every"`
	Keep       int    `json:"keep"`
	Hour       int    `json:"hour"`
	MaxLoad    string `json:"max_load,omitempty"`
	Storage    string `json:"storage,omitempty"` // its name
	KeepRemote int    `json:"keep_in_storage,omitempty"`
}

type FileCustomer struct {
	Username  string   `json:"username"`
	Sites     []string `json:"websites"`
	Tools     bool     `json:"tools,omitempty"`
	Apache    bool     `json:"apache,omitempty"`
	Apps      bool     `json:"apps,omitempty"`
	DiskMB    int      `json:"disk_mb,omitempty"`
	TrafficGB int      `json:"traffic_gb,omitempty"`
	MaxSites  int      `json:"may_create,omitempty"`
}

// ---- Out ------------------------------------------------------------------------------

func lines(text string) []string {
	out := []string{}
	for _, l := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (a *App) settingsFile() SettingsFile {
	f := SettingsFile{Format: settingsFormat, Version: panelVersion, Server: serverName(), Websites: []FileSite{}}
	a.cache.invalidate("sites")
	for _, site := range a.listSites() {
		m, ok := a.siteMetaOf(site.Domain)
		if !ok || m.Test != nil { // a test copy is nothing without the website that it is of
			continue
		}
		f.Websites = append(f.Websites, a.fileSite(site, m))
	}
	sort.Slice(f.Websites, func(i, j int) bool { return f.Websites[i].Domain < f.Websites[j].Domain })
	list, _ := a.readCustomers()
	for _, c := range list {
		f.People = append(f.People, FileCustomer{Username: c.Username, Sites: append([]string{}, c.Sites...), Tools: c.Tools, Apache: c.Apache, Apps: c.Apps, DiskMB: c.DiskMB, TrafficGB: c.TrafficGB, MaxSites: c.MaxSites})
	}
	return f
}

func (a *App) fileSite(site Site, m SiteMeta) FileSite {
	folder, err := filepath.Rel(siteFolder(a.cfg.WebRoot, m.Domain), m.Root)
	if folder = filepath.ToSlash(folder); err != nil || folder == "." || strings.HasPrefix(folder, "..") {
		folder = "htdocs"
	}
	s := FileSite{Domain: m.Domain, Aliases: a.loadAliases(m.Domain), Folder: folder, PHP: m.php(), Suspended: m.Suspended,
		Apache: site.Backend == "apache", Cache: m.Cache, CacheMinutes: m.CacheMin, Smart: m.Smart, WebP: m.WebP, Redis: hasSiteRedis(m.Domain),
		Locked: m.Locked, FreePrograms: m.User != "" && !m.NoPrograms, Extensions: m.Extensions,
		PHPSettings: phpIniLines(a.loadSitePHPIni(m.Domain)), Nginx: lines(a.loadExtraNginx(m.Domain))}
	if system.FileExists(a.webRulesPath(m.Domain)) {
		rules := a.loadWebRules(m.Domain)
		s.WebServer = &rules
	}
	if m.App != nil {
		app := FileApp{Kind: m.App.Kind, Version: m.App.Version, Start: m.App.Start, MemoryMB: m.App.MemMB}
		for _, e := range m.App.Env {
			name, _, _ := strings.Cut(e, "=")
			app.Settings = append(app.Settings, name)
		}
		s.App = &app
	}
	if m.Git != nil {
		s.Git = &FileGit{Repo: m.Git.Repo, Branch: m.Git.Branch, Web: m.Git.Web, Steps: lines(m.Git.Steps), Auto: m.Git.Auto}
	}
	user := a.siteRunsAs(m.Domain)
	for _, job := range a.siteCrons(m.Domain, false) {
		if job.User == user {
			s.Tasks = append(s.Tasks, FileTask{Name: job.Name, Schedule: job.Schedule, Command: strings.TrimPrefix(job.Command, a.cronPrefix(m.Domain))})
		}
	}
	p := a.backupPolicy(m.Domain)
	s.Backups = &FileBackups{Every: p.Frequency, Keep: p.Keep, Hour: p.Hour, MaxLoad: p.MaxLoad}
	if d, ok := a.findDest(p.Destination); ok {
		s.Backups.Storage, s.Backups.KeepRemote = d.Name, p.RemoteKeep
	}
	return s
}

func (f SettingsFile) text() []byte {
	data, _ := json.MarshalIndent(f, "", "  ")
	return append(data, '\n')
}

// settingsAway keeps the file in every storage that gets backups: it is needed when the
// server is gone. It is copied only when something has changed.
func (a *App) settingsAway() {
	used := map[string]bool{}
	for _, s := range a.listSites() {
		if d := a.backupPolicy(s.Domain).Destination; d != "" {
			used[d] = true
		}
	}
	if len(used) == 0 {
		return
	}
	f := a.settingsFile()
	sum := sha256.Sum256(f.text())
	now := hex.EncodeToString(sum[:])
	state, had := filepath.Join(a.cfg.DataDir, "settings-away.json"), map[string]string{}
	if data, err := os.ReadFile(state); err == nil {
		_ = json.Unmarshal(data, &had)
	}
	f.Made = time.Now().UTC().Format(time.RFC3339)
	tmp, err := os.CreateTemp("", "hostq-settings-*")
	if err != nil {
		log.Printf("the copy of the settings: %v", err)
		return
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(f.text())
	if e := tmp.Close(); err == nil {
		err = e
	}
	done := map[string]string{}
	for id := range used {
		if had[id] == now {
			done[id] = now
			continue
		}
		d, ok := a.findDest(id)
		if !ok || err != nil {
			continue
		}
		if _, e := a.rclone(5*time.Minute, "copyto", tmp.Name(), d.SitePath(settingsAwayName())); e != nil {
			log.Printf("the settings were not copied to %s: %v", d.Name, e)
			continue
		}
		done[id] = now
	}
	data, _ := json.Marshal(done)
	_ = system.WriteFileAtomic(state, data, 0600)
}

func settingsAwayName() string {
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '.' {
			return r
		}
		return '-'
	}, strings.ToLower(serverName()))
	return "hostq-settings-" + strings.Trim(name, ".-") + ".json"
}

// ---- In --------------------------------------------------------------------------------

func readSettingsFile(text string) (f SettingsFile, err error) {
	if len(text) > 8<<20 {
		return f, errors.New("the file is too large")
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(text, "\ufeff")), &f); err != nil || f.Format == 0 {
		return f, errors.New("this is not a settings file of hostQ")
	}
	if f.Format > settingsFormat {
		return f, errors.New("this file is from a newer hostQ. Update this server first")
	}
	return f, nil
}

// SettingsPlan is what an import would do.
type SettingsPlan struct {
	From, Made string
	Sites      []PlanSite
	People     []PlanPerson
	Missing    []string // what the websites need and this server does not have
	New        int
}

type PlanSite struct {
	FileSite
	Kind string
	Not  string // why it is left as it is
}

type PlanPerson struct{ Name, Not string }

func (s FileSite) kind() string {
	switch {
	case s.App != nil && s.App.Kind == "python":
		return "Python"
	case s.App != nil:
		return "Node.js " + s.App.Version
	case s.PHP == "":
		return "Static files"
	}
	return "PHP " + s.PHP
}

func (a *App) planSettings(f SettingsFile) SettingsPlan {
	p := SettingsPlan{From: f.Server, Made: f.Made}
	if t, err := time.Parse(time.RFC3339, f.Made); err == nil {
		p.Made = t.Local().Format("2 January 2006, 15:04")
	}
	need := map[string]bool{}
	for _, s := range f.Websites {
		one := PlanSite{FileSite: s, Kind: s.kind()}
		if one.Not = a.cannotMake(s); one.Not == "" {
			p.New++
			switch {
			case s.App != nil:
				if _, ok := a.appRuntime(s.App.Kind + ":" + s.App.Version); !ok {
					need[s.kind()] = true
				}
			case s.PHP != "" && !phpInstalled(s.PHP):
				need["PHP "+s.PHP] = true
			}
			if s.Apache && !apacheInstalled() {
				need["Apache"] = true
			}
		}
		p.Sites = append(p.Sites, one)
	}
	for _, c := range f.People {
		one := PlanPerson{Name: system.Shorten(c.Username, 40)}
		if _, here := a.findCustomer(c.Username); here {
			one.Not = "is here already"
		} else if !a.canBeCustomer(c.Username) {
			one.Not = "cannot be used as a name here"
		}
		p.People = append(p.People, one)
	}
	for name := range need {
		p.Missing = append(p.Missing, name)
	}
	sort.Strings(p.Missing)
	return p
}

func (a *App) cannotMake(s FileSite) string {
	if !domainRe.MatchString(s.Domain) || s.Domain != strings.ToLower(s.Domain) {
		return "this is not a domain"
	}
	if _, ok := cleanDocroot(s.Folder); !ok {
		return "its folder has a name that cannot be used here"
	}
	if _, here := a.findSite(s.Domain); here {
		return "is here already, and stays as it is"
	}
	if err := a.checkNewSite(s.Domain); err != nil {
		return err.Error()
	}
	return ""
}

func (a *App) canBeCustomer(name string) bool {
	acc, err := a.readAccount()
	return customerNameRe.MatchString(name) && err == nil && !strings.EqualFold(acc.Username, name)
}

type BroughtSite struct {
	Domain, Err string
	Told        []string // what is left to do
}

type BroughtPerson struct{ Name, Password, Err string }

type Brought struct {
	Sites  []BroughtSite
	People []BroughtPerson
}

func (b Brought) Made() (n int) {
	for _, s := range b.Sites {
		if s.Err == "" {
			n++
		}
	}
	return n
}

// bringSettings makes the websites that are not here yet, and then the customers. Nothing
// that exists is changed, except that a customer who is here gets their new websites.
func (a *App) bringSettings(f SettingsFile, want func(domain string) bool, people bool) (b Brought) {
	made := map[string]bool{}
	for _, s := range f.Websites {
		if !want(s.Domain) || a.cannotMake(s) != "" {
			continue
		}
		told, err := a.bringSite(s)
		one := BroughtSite{Domain: s.Domain, Told: told}
		if err != nil {
			one.Err = err.Error()
		}
		_, made[s.Domain] = a.findSite(s.Domain)
		b.Sites = append(b.Sites, one)
		a.audit("settings.import", map[bool]string{true: "success", false: "failure"}[err == nil], s.Domain)
	}
	for _, c := range f.People {
		own := []string{}
		for _, d := range c.Sites {
			if made[d] && !system.Has(own, d) {
				own = append(own, d)
			}
		}
		if !people {
			continue
		}
		if _, here := a.findCustomer(c.Username); here {
			for _, d := range own {
				a.giveToManager(d, c.Username)
			}
			continue
		}
		if !a.canBeCustomer(c.Username) {
			continue
		}
		one := BroughtPerson{Name: c.Username, Password: randomToken()[:20]}
		hash, err := hashPassword(one.Password)
		if err == nil {
			err = a.updateCustomers(func(list []Customer) ([]Customer, error) {
				return append(list, Customer{Username: c.Username, PasswordHash: hash, Created: time.Now().Format("2006-01-02"), Sites: own, Tools: c.Tools, Apache: c.Apache && c.Tools, Apps: c.Apps && c.Tools,
					DiskMB: system.Max(c.DiskMB, 0), TrafficGB: system.Max(c.TrafficGB, 0), MaxSites: system.Min(system.Max(c.MaxSites, 0), 1000)}), nil
			})
		}
		if err != nil {
			one.Err, one.Password = err.Error(), ""
		} else if c.Tools {
			if failed := a.prepareTools(own); len(failed) > 0 {
				one.Err = "These websites have no user of their own yet, so the tools stay closed: " + strings.Join(failed, "; ")
			}
		}
		a.audit("customer.create", map[bool]string{true: "success", false: "failure"}[one.Password != ""], c.Username)
		b.People = append(b.People, one)
	}
	a.syncFileUsers()
	a.cache.invalidate("sites")
	return b
}

func (s FileSite) asMoved() oldserver.Site {
	set := oldserver.Settings{Cache: s.Cache, CacheMin: s.CacheMinutes, WebP: s.WebP, Apache: s.Apache, FreePrograms: s.FreePrograms, Redis: s.Redis,
		Extensions: s.Extensions, PHPIni: strings.Join(s.PHPSettings, "\n"), Nginx: strings.Join(s.Nginx, "\n"), NoPHP: s.PHP == "" && s.App == nil}
	if s.WebServer != nil {
		data, _ := json.Marshal(s.WebServer)
		set.WebRules = string(data)
	}
	if s.App != nil {
		app := oldserver.App{Kind: s.App.Kind, Version: s.App.Version, Start: s.App.Start, MemMB: s.App.MemoryMB}
		for _, name := range s.App.Settings {
			app.Env = append(app.Env, name+"=")
		}
		set.App = &app
	}
	return oldserver.Site{Domain: s.Domain, Aliases: s.Aliases, Docroot: s.Folder, PHP: s.PHP, Settings: set}
}

func (a *App) bringSite(s FileSite) (told []string, err error) {
	c := siteCopy{a: a, ctx: context.Background(), from: s.asMoved()}
	tell := c.tell
	defer func() { told = c.told }()
	php := s.PHP
	if !phpInstalled(php) {
		if php = a.newSitePHP(); s.PHP != "" && php != "" {
			tell("It had PHP %s, which is not installed here, so it runs with PHP %s.", system.Shorten(s.PHP, 5), php)
		}
	}
	if php == "" && s.PHP != "" {
		return nil, errors.New("PHP is not installed on this server")
	}
	a.withConfigLock(func() {
		if err = a.checkNewSite(s.Domain); err != nil {
			return
		}
		docroot, _ := cleanDocroot(s.Folder)
		root := filepath.Join(a.cfg.WebRoot, s.Domain, filepath.FromSlash(docroot))
		if err = a.makeSiteFolder(root); err != nil {
			return
		}
		if entries, e := os.ReadDir(root); e == nil && len(entries) == 0 {
			_ = siteuser.AsFileOwner(root, func() { _ = writeBlankSite(root, s.Domain) })
		}
		first := php
		if first == "" {
			first = noPHP
		}
		if err = a.writeNginxSite(s.Domain, root, false, first); err != nil {
			return
		}
		if warning := strings.TrimSpace(a.separateNew(s.Domain)); warning != "" {
			tell("%s", warning)
		}
	})
	if err != nil {
		return nil, err
	}
	if err := c.redis(); err != nil {
		return nil, err
	}
	site, err := c.site()
	if err != nil {
		return nil, err
	}
	a.withConfigLock(func() { err = c.firstSettings(site) })
	a.cache.invalidate("sites")
	if err != nil {
		return nil, fmt.Errorf("the website is here, but not all of its settings: %w", err)
	}
	if s.App != nil && len(s.App.Settings) > 0 {
		tell("Enter the values of %s on its page App settings. They are not in the file, because they can be passwords.", system.Shorten(strings.Join(s.App.Settings, ", "), 200))
	}
	if s.Smart {
		tell("Turn on smart clearing on its page Caching when WordPress is back.")
	}
	if s.Locked {
		tell("Its code was locked. Lock it again on its page Security when WordPress is back.")
	}
	a.bringGit(s, tell)
	a.bringTasks(s, tell)
	a.bringBackups(s, tell)
	if s.Suspended {
		a.withConfigLock(func() { err = a.setOffline(s.Domain, true, false) })
		if err != nil {
			return nil, fmt.Errorf("the website was suspended, and could not be taken offline here: %w", err)
		}
		tell("It is suspended, as it was before.")
	}
	return nil, nil
}

func (a *App) bringGit(s FileSite, tell func(string, ...any)) {
	if s.Git == nil {
		return
	}
	repo, err := cleanRepo(s.Git.Repo, false)
	branch, err2 := cleanBranch(s.Git.Branch)
	web, ok := strings.Trim(s.Git.Web, "/"), true
	if web != "" {
		web, ok = cleanDocroot(web)
	}
	steps := strings.Join(s.Git.Steps, "\n")
	if err != nil || err2 != nil || !ok || len(steps) > 4000 {
		tell("Its repository was left out, because its address or branch cannot be used.")
		return
	}
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		m, known := a.siteMetaOf(s.Domain)
		if !known || m.User == "" {
			err = errors.New("the website has no user of its own")
			return
		}
		m.Git = &GitDeploy{Repo: repo, Branch: branch, Web: web, Steps: steps, Auto: s.Git.Auto, Base: a.gitBase(m)}
		err = a.saveSiteMeta(m)
	})
	switch {
	case err != nil:
		tell("Its repository was left out: %s.", err)
	case (GitDeploy{Repo: repo}).needsKey():
		tell("Its code comes from Git. Add the new key on its page Git to the repository, then press Deploy now.")
	default:
		tell("Its code comes from Git. Press Deploy now on its page Git.")
	}
}

func (a *App) bringTasks(s FileSite, tell func(string, ...any)) {
	for i, t := range s.Tasks {
		if i == 200 {
			break
		}
		f := strings.Fields(t.Schedule)
		job := CronJob{ID: fmt.Sprint(time.Now().UnixNano()), Name: cleanCronName(t.Name), Command: cleanCronCommand(t.Command), Source: "managed", User: a.siteRunsAs(s.Domain)}
		if len(f) == 5 {
			job.Schedule = cleanCronSchedule(f[0], f[1], f[2], f[3], f[4])
		}
		if err := checkCronJob(job); err != nil {
			tell("The task %s was left out: %s.", system.Shorten(t.Name, 60), err)
			continue
		}
		job.Command = a.cronPrefix(s.Domain) + job.Command
		if err := a.addCronJob(job); err != nil {
			tell("The task %s was left out: %s.", job.Name, err)
		}
	}
}

func (a *App) bringBackups(s FileSite, tell func(string, ...any)) {
	b := s.Backups
	if b == nil {
		return
	}
	dest := ""
	for _, d := range a.loadDests() {
		if b.Storage != "" && d.Name == b.Storage {
			dest = d.ID
		}
	}
	if b.Storage != "" && dest == "" {
		tell("Its backups went to the storage %s, which is not here. Add it on the page Backup Storage and choose it on its page Backups.", system.Shorten(b.Storage, 60))
	}
	if err := a.editPolicy(s.Domain, func(p *BackupPolicy) {
		p.Frequency = cleanBackupFrequency(b.Every)
		p.Keep, p.Hour = system.Min(system.Max(b.Keep, 1), 365), system.Min(system.Max(b.Hour, 0), 23)
		if p.MaxLoad = ""; isLoad(b.MaxLoad) {
			p.MaxLoad = b.MaxLoad
		}
		if dest != "" {
			p.Destination, p.RemoteKeep = dest, system.Min(system.Max(b.KeepRemote, 1), 3650)
		}
	}); err != nil {
		tell("Its backup plan was left out: %s.", err)
	}
}

// ---- The page and the command ---------------------------------------------------------

func (a *App) settingsPage(w http.ResponseWriter, r *http.Request) {
	data := map[string]any{"Title": "Export & import", "Count": len(a.listSites())}
	if r.Method == http.MethodGet {
		if r.URL.Query().Get("get") == "file" {
			f := a.settingsFile()
			f.Made = time.Now().UTC().Format(time.RFC3339)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Disposition", `attachment; filename="`+settingsAwayName()+`"`)
			_, _ = w.Write(f.text())
			a.audit("settings.export", "success", certs.Plural(len(f.Websites), "website"))
			return
		}
		a.render(w, "export", data)
		return
	}
	text := r.FormValue("text")
	f, err := readSettingsFile(text)
	if err != nil {
		w.Header().Set(resultHeader, "failed")
		data["Error"] = sentence(err.Error())
		a.render(w, "export", data)
		return
	}
	if r.FormValue("action") != "import" {
		data["Plan"], data["Text"] = a.planSettings(f), text
		a.render(w, "export", data)
		return
	}
	picked := map[string]bool{}
	for _, d := range r.Form["site"] {
		picked[d] = true
	}
	b := a.bringSettings(f, func(d string) bool { return picked[d] }, r.FormValue("people") == "1")
	data["Brought"] = b
	if b.Made() < len(b.Sites) {
		w.Header().Set(resultHeader, "failed")
	}
	a.render(w, "export", data)
}

func (a *App) runSettingsCLI(args []string) error {
	usage := errors.New("usage: hostq settings export [file] | check <file> | import <file>")
	if len(args) == 0 || len(args) > 2 || args[0] != "export" && len(args) != 2 {
		return usage
	}
	if args[0] == "export" {
		f := a.settingsFile()
		f.Made = time.Now().UTC().Format(time.RFC3339)
		if len(args) == 1 {
			_, err := os.Stdout.Write(f.text())
			return err
		}
		if err := system.WriteFileAtomic(args[1], f.text(), 0600); err != nil {
			return err
		}
		fmt.Printf("The settings of %s are in %s.\n", certs.Plural(len(f.Websites), "website"), args[1])
		return nil
	}
	if args[0] != "check" && args[0] != "import" {
		return usage
	}
	data, err := os.ReadFile(args[1])
	if err != nil {
		return err
	}
	f, err := readSettingsFile(string(data))
	if err != nil {
		return err
	}
	plan := a.planSettings(f)
	if args[0] == "check" {
		fmt.Printf("Settings of %s, %s:\n", plan.From, plan.Made)
		for _, s := range plan.Sites {
			fmt.Printf("  %-40s %s\n", system.Shorten(s.Domain, 100), firstOf(s.Not, "would be made, "+s.Kind))
		}
		for _, p := range plan.People {
			fmt.Printf("  customer %-31s %s\n", p.Name, firstOf(p.Not, "would be made"))
		}
		if len(plan.Missing) > 0 {
			fmt.Println("\nInstall first on the page Services: " + strings.Join(plan.Missing, ", "))
		}
		fmt.Println("\nNothing was changed. To do it: " + distro.AsRoot("hostq settings import "+args[1]))
		return nil
	}
	b := a.bringSettings(f, func(string) bool { return true }, true)
	for _, s := range b.Sites {
		fmt.Println(s.Domain + ": " + firstOf(s.Err, "made"))
		for _, t := range s.Told {
			fmt.Println("  - " + t)
		}
	}
	for _, p := range b.People {
		if p.Password != "" {
			fmt.Println("customer " + p.Name + ", new password: " + p.Password)
		}
		if p.Err != "" {
			fmt.Println("customer " + p.Name + ": " + p.Err)
		}
	}
	fmt.Printf("%s made. Now bring their files and databases back from your backups.\n", certs.Plural(b.Made(), "website"))
	if b.Made() < len(b.Sites) {
		return errors.New("not every website could be made")
	}
	return nil
}
