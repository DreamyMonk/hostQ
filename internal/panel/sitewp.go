package panel

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/stack"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// The WordPress manager of one website. Every command is WP-CLI, run as the
// website's own user.

type WPItem struct {
	Name, Title, Status, Version, NewVersion string
}

func (i WPItem) Active() bool { return strings.HasPrefix(i.Status, "active") }

// Fixed is for what WordPress loads by itself: it cannot be switched here.
func (i WPItem) Fixed() bool { return i.Status == "must-use" || i.Status == "dropin" }

type WPState struct {
	Path, Version, NewVersion, URL string
	Plugins, Themes                []WPItem
	Users                          []WordPressUser
	Broken                         bool // WP-CLI could not start it
}

func (s WPState) Updates() (n int) {
	for _, list := range [][]WPItem{s.Plugins, s.Themes} {
		for _, i := range list {
			if i.NewVersion != "" {
				n++
			}
		}
	}
	return n
}

// wpJSON reads a list from WP-CLI. PHP warnings may come before it.
func wpJSON(out string, into any) error {
	i := strings.Index(out, "[")
	for ; i >= 0; i = nextBracket(out, i) {
		if json.Unmarshal([]byte(out[i:]), into) == nil {
			return nil
		}
	}
	return errors.New("no list")
}

func nextBracket(s string, i int) int {
	if n := strings.Index(s[i+1:], "["); n >= 0 {
		return i + 1 + n
	}
	return -1
}

func parseWPItems(out string) ([]WPItem, error) {
	var rows []struct {
		Name, Title, Status, Version string
		NewVersion                   string `json:"update_version"`
	}
	if err := wpJSON(out, &rows); err != nil {
		return nil, err
	}
	items := []WPItem{}
	for _, r := range rows {
		i := WPItem{Name: r.Name, Title: r.Title, Status: r.Status, Version: r.Version, NewVersion: r.NewVersion}
		if i.Title == "" {
			i.Title = i.Name
		}
		items = append(items, i)
	}
	sort.SliceStable(items, func(x, y int) bool {
		if items[x].Active() != items[y].Active() {
			return items[x].Active()
		}
		return strings.ToLower(items[x].Title) < strings.ToLower(items[y].Title)
	})
	return items, nil
}

func wpStateKey(domain string) string { return "wpstate:" + domain }

// wpState asks WordPress what it has. That takes seconds, so the answer is kept
// until something changes here, for five minutes at most.
func (a *App) wpState(site Site) (WPState, bool) {
	root, ok := a.siteWP(site)
	if !ok {
		return WPState{}, false
	}
	if v, ok := a.cache.get(wpStateKey(site.Domain)); ok {
		return v.(WPState), true
	}
	s := WPState{Path: root, Version: a.wpVersion(root)}
	const fields = "--fields=name,title,status,version,update_version"
	var bad [2]error
	var core string
	var wg sync.WaitGroup
	for _, f := range []func(){
		func() { s.Plugins, bad[0] = parseWPItems(wpValue(root, "plugin", "list", fields, "--format=json")) },
		func() { s.Themes, bad[1] = parseWPItems(wpValue(root, "theme", "list", fields, "--format=json")) },
		func() { s.Users = a.listWPUsers(root) },
		func() {
			s.URL = wpValue(root, "option", "get", "siteurl")
			core = wpValue(root, "core", "check-update", "--force-check", "--field=version", "--format=json")
		},
	} {
		wg.Add(1)
		go func(f func()) { defer wg.Done(); f() }(f)
	}
	wg.Wait()
	if v := newestVersion(core); v != "" && (s.Version == "" || stack.CompareVersions(v, s.Version) > 0) {
		s.NewVersion = v
	}
	s.Broken = bad[0] != nil && bad[1] != nil
	if !s.Broken {
		a.cache.set(wpStateKey(site.Domain), s, 5*time.Minute)
	}
	return s, true
}

var wpNumberRe = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?`)

func newestVersion(text string) string {
	best := ""
	for _, v := range wpNumberRe.FindAllString(text, -1) {
		if best == "" || stack.CompareVersions(v, best) > 0 {
			best = v
		}
	}
	return best
}

func (a *App) wpTab(site Site, data map[string]any) {
	s, ok := a.wpState(site)
	data["HasWP"], data["WP"], data["NoCLI"] = ok, s, !wpCLIInstalled()
	part, _ := data["Part"].(string)
	if part == "speed" && ok {
		data["Speed"] = a.speedView(site, s.Path, data["Customer"] != nil)
		return
	}
	if part == "copy" && ok && data["Customer"] == nil {
		data["Copy"] = a.copyView(site)
		return
	}
	if part != "themes" && part != "users" && part != "tools" {
		part = "plugins"
	}
	data["Part"] = part
	if ok {
		data["Updated"] = a.loadUpdates(site.Domain)
		data["WPHosts"] = a.siteHosts(site.Domain)
	}
}

func wpCLIInstalled() bool {
	_, err := exec.LookPath("wp")
	return err == nil
}

var (
	wpItemRe   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,100}$`)
	wpFolderRe = regexp.MustCompile(`^(/[A-Za-z0-9_-][A-Za-z0-9._-]*)*/?$`)
	wpUserRe   = regexp.MustCompile(`^[0-9]{1,12}$`)
)

// wpSteps turns a button into WP-CLI commands. grows marks those that add files.
func wpSteps(action, name string) (steps [][]string, msg string, grows bool, err error) {
	kind := ""
	for _, k := range []string{"plugin", "theme"} {
		if strings.HasPrefix(action, "wp-"+k+"-") {
			kind = k
		}
	}
	if kind == "" {
		switch action {
		case "wp-flush":
			return [][]string{{"cache", "flush"}, wpForgetLinks}, "Cache and links refreshed.", false, nil
		}
		return nil, "", false, errUnknownAction
	}
	name = strings.TrimSpace(name)
	if !wpItemRe.MatchString(name) {
		return nil, "", false, errors.New("type the short name from the address on wordpress.org, for example contact-form-7")
	}
	do := strings.TrimPrefix(action, "wp-"+kind+"-")
	switch do {
	case "install":
		steps = [][]string{{kind, "install", name}}
		if kind == "plugin" {
			steps[0] = append(steps[0], "--activate")
		}
		return steps, name + " installed.", true, nil
	case "activate":
		return [][]string{{kind, "activate", name}}, name + " is active.", false, nil
	case "deactivate":
		if kind == "plugin" {
			return [][]string{{kind, "deactivate", name}}, name + " is off.", false, nil
		}
	case "delete":
		if kind == "plugin" {
			steps = append(steps, []string{kind, "deactivate", name})
		}
		return append(steps, []string{kind, "delete", name}), name + " deleted.", false, nil
	}
	return nil, "", false, errUnknownAction
}

func (a *App) wpTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	defer a.cache.invalidate(wpStateKey(site.Domain), wpWaitingKey(site.Domain))
	if action == "wp-refresh" {
		return toolResult{msg: "Checked again."}, nil
	}
	if action == "wp-install" {
		return a.wpInstallTool(r, site)
	}
	if strings.HasPrefix(action, "wp-copy-") {
		return a.copyTool(r, site, customer, action)
	}
	root, ok := a.siteWP(site)
	if !ok {
		return res, errors.New("no WordPress was found on this website")
	}
	failed := func(out string, err error) error {
		return system.CommandError([]byte(cleanWPOutput(out)), err)
	}
	switch action {
	case "wp-user-password":
		id := r.FormValue("user")
		if !wpUserRe.MatchString(id) {
			return res, errors.New("choose a user")
		}
		password := randomToken()[:20]
		if out, err := wpSecret(root, "user_pass", password, "user", "update", id, "--skip-email"); err != nil {
			return res, failed(out, err)
		}
		return toolResult{msg: "New password set.", note: map[string]string{"WPUser": r.FormValue("login"), "WPPass": password}}, nil
	case "wp-address":
		u, err := a.ownAddress(site.Domain, r.FormValue("url"))
		if err != nil || !wpFolderRe.MatchString(u.Path) || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			return res, errors.New("the address must be one of this website's own names, for example https://" + site.Domain)
		}
		return toolResult{msg: "WordPress now uses " + u.String() + "."}, a.wpMove(root, u)
	}
	if strings.HasPrefix(action, "wp-speed-") {
		return a.speedTool(site, root, customer, action)
	}
	name := r.FormValue("name")
	switch action {
	case "wp-update-all", "wp-core-update", "wp-plugin-update", "wp-theme-update":
		if err := a.roomFor(site.Domain, 0); err != nil {
			return res, err
		}
		msg, err := a.safeUpdate(site, root, customer, action, name)
		return toolResult{msg: msg}, err
	}
	steps, msg, grows, err := wpSteps(action, name)
	if err != nil {
		return res, err
	}
	if grows {
		if err := a.roomFor(site.Domain, 0); err != nil {
			return res, err
		}
	}
	for i, step := range steps {
		out, err := wpExec(root, step...)
		// Deactivating a plugin that is broken may fail; it is deleted anyway.
		if err != nil && !(strings.HasSuffix(action, "-delete") && i < len(steps)-1) {
			return res, failed(out, err)
		}
	}
	return toolResult{msg: msg}, nil
}

// wpMove changes the address of a WordPress, also inside its pages.
func (a *App) wpMove(root string, to *url.URL) error {
	address := strings.TrimRight(to.String(), "/")
	old := strings.TrimRight(wpValue(root, "option", "get", "siteurl"), "/")
	steps := [][]string{{"option", "update", "siteurl", address}, {"option", "update", "home", address}}
	if u, err := url.Parse(old); err == nil && u.Host != "" && old != address {
		steps = append(steps, []string{"search-replace", old, address, "--all-tables-with-prefix", "--skip-columns=guid", "--report-changed-only"})
	}
	for _, step := range append(steps, []string{"cache", "flush"}) {
		if out, err := wpExec(root, step...); err != nil {
			return system.CommandError([]byte(cleanWPOutput(out)), err)
		}
	}
	return nil
}

func (a *App) wpInstallTool(r *http.Request, site Site) (res toolResult, err error) {
	p := WPInstallParams{Domain: site.Domain, Title: strings.TrimSpace(r.FormValue("wp_title")), AdminUser: safeName(r.FormValue("wp_user")),
		AdminPass: strings.TrimSpace(r.FormValue("wp_pass")), AdminEmail: strings.TrimSpace(r.FormValue("wp_email"))}
	if err := checkWPInput(&p); err != nil {
		return res, err
	}
	if err := a.roomFor(site.Domain, 100*mb); err != nil {
		return res, err
	}
	// The installer writes over files with the same names.
	entries, _ := os.ReadDir(site.Root)
	for _, e := range entries {
		if e.Name() != "index.html" || !isBlankSitePage(filepath.Join(site.Root, e.Name())) {
			return res, errors.New("the website is not empty. Move its files away first, then install WordPress")
		}
	}
	installMu.Lock()
	defer installMu.Unlock()
	if out, err := a.installWordPress(p); err != nil {
		return res, system.CommandError([]byte(out), err)
	}
	return toolResult{msg: "WordPress is installed. Sign in with the username and password you chose."}, nil
}
