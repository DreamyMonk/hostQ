package panel

import (
	"errors"
	"net/http"
	"path/filepath"
	"runtime"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Every website has a type. It follows from what the website is, so nothing is
// stored and websites of an older hostQ have one too. The menu and the pages show
// only what fits the type.

const (
	typeWordPress = "wordpress"
	typePHP       = "php"
	typeStatic    = "static"
	typeNode      = "node"
	typePython    = "python"
)

func (s Site) Type() string {
	switch {
	case s.App == "Python":
		return typePython
	case s.App != "":
		return typeNode
	case s.NoPHP:
		return typeStatic
	case s.WP:
		return typeWordPress
	}
	return typePHP
}

func (s Site) TypeName() string {
	switch s.Type() {
	case typeWordPress:
		return "WordPress"
	case typeStatic:
		return "Static files"
	case typePHP:
		if s.PHPVersion == "" {
			return "PHP"
		}
		return "PHP " + s.PHPVersion
	}
	return s.App
}

func (s Site) TypeIcon() string {
	if t := s.Type(); t != typeStatic {
		return serviceIcon(t)
	}
	return "code"
}

// UsesPHP is for the parts of a page that only PHP needs.
func (s Site) UsesPHP() bool { return s.App == "" && !s.NoPHP }

// foreignPages are the pages of a website that make no sense for its type.
func foreignPages(kind string) map[string]bool {
	switch kind {
	case typeWordPress:
		return map[string]bool{"app": true, "git": true}
	case typeStatic:
		return map[string]bool{"app": true, "wordpress": true, "php": true, "cache": true, "database": true, "cron": true}
	case typeNode, typePython:
		return map[string]bool{"wordpress": true, "php": true, "cache": true}
	}
	return map[string]bool{"app": true, "wordpress": true}
}

// keptPages are pages that do not fit the type but hold something: a website that
// became static can still have a database and scheduled tasks that run.
func (a *App) keptPages(site Site, customer bool) map[string]bool {
	kept := map[string]bool{}
	if site.Type() != typeStatic {
		return kept
	}
	kept["cron"] = len(a.siteCrons(site.Domain, customer)) > 0
	if names, err := databaseNames(); err == nil {
		kept["database"] = len(a.databasesOf(site, names)) > 0
	}
	return kept
}

// TypeCard is one choice on "Add website" or on the page "Type of website".
type TypeCard struct {
	Mode, Name, Icon, Text string
	Missing                string // a program that this server lacks
	Why                    string // why it cannot be chosen now
	Current                bool
	Href                   string // or a form with these
	Action, Runtime        string
	Ask, Busy, Hint        string
}

func (c TypeCard) Off() bool { return c.Missing != "" || c.Why != "" }

func missingPHP() string {
	if runtime.GOOS == "linux" && len(installedPHP()) == 0 {
		return "PHP"
	}
	return ""
}

func firstOf(list ...string) string {
	for _, s := range list {
		if s != "" {
			return s
		}
	}
	return ""
}

// typeChoices are the types of this server. Customers see only apps that they may
// have; the administrator also sees that there could be some.
func typeChoices(kinds []AppRuntime, customer bool) []TypeCard {
	php := missingPHP()
	out := []TypeCard{
		{Mode: "wordpress", Name: "WordPress", Icon: "wordpress", Text: "Installed for you, with its database and your login.", Missing: firstOf(php, missingProgram("wp"))},
		{Mode: "blank", Name: "PHP", Icon: "php", Text: "Your own PHP code, or a program such as Drupal or Joomla.", Missing: php},
		{Mode: "static", Name: "Static files", Icon: "code", Text: "Only HTML, CSS, scripts and pictures. No program runs."},
		{Mode: "laravel", Name: "Laravel", Icon: "laravel", Text: "A new project, with its database and settings in place.", Missing: firstOf(php, missingProgram("composer"))},
	}
	for _, app := range []TypeCard{{Mode: typeNode, Name: "Node.js"}, {Mode: typePython, Name: "Python"}} {
		app.Icon, app.Text, app.Missing = serviceIcon(app.Mode), "A small app that runs at once. Replace it with yours.", app.Name
		for _, k := range kinds {
			if k.Kind == app.Mode {
				app.Name, app.Runtime, app.Missing = k.Name, k.ID, ""
			}
		}
		if app.Missing == "" || !customer {
			out = append(out, app)
		}
	}
	return out
}

// typeCards are the choices for a website that exists.
func (a *App) typeCards(site Site, customer bool, kinds []AppRuntime) []TypeCard {
	m, _ := a.loadSiteMeta(site.Domain)
	now, blank, isApp := site.Type(), siteIsBlank(site.Root), site.App != ""
	page := "/site?domain=" + site.Domain
	out := []TypeCard{}
	for _, c := range typeChoices(kinds, customer) {
		switch c.Mode {
		case "wordpress":
			c.Href = page + "&tab=wordpress"
			if isApp {
				c.Why = "Make it a PHP website first."
			} else if !blank {
				c.Why = "Needs an empty website. This one has files."
			}
		case "blank":
			c.Current, c.Action, c.Busy = now == typePHP, "type-php", "Changing…"
			if c.Current && blank {
				c.Href, c.Text = siteHref(site.Domain, "files"), "Upload your own PHP code, or a program such as Drupal or Joomla."
			}
		case "static":
			c.Current, c.Action, c.Busy = now == typeStatic, "type-static", "Changing…"
			if c.Current && blank {
				c.Href, c.Text = siteHref(site.Domain, "files"), "Upload your HTML, CSS, scripts and pictures."
			}
			switch {
			case site.Backend == "apache":
				c.Why = "Switch it from Apache to Nginx first."
			case !c.Current && system.PathTaken(filepath.Join(site.Root, "index.php")):
				c.Why = "It has a file index.php, which needs PHP."
			}
		case "laravel":
			if !blank || isApp {
				continue
			}
			c.Action, c.Busy, c.Hint = "app-laravel", "Installing Laravel…", "This takes a few minutes. You can leave this page open."
			c.Ask = "Install Laravel on " + site.Domain + "?"
			if site.NoPHP {
				c.Why = "Choose PHP first."
			} else if site.Backend == "apache" {
				c.Why = "Switch it from Apache to Nginx first."
			}
		default:
			c.Current, c.Action, c.Busy = now == c.Mode, "run-on", "Starting the app…"
			if !blank {
				c.Text = "Your program answers every visitor. The files stay."
				c.Ask = "Make " + site.Domain + " an app? The app then answers every visitor."
			}
			if isApp {
				c.Why = "Make it a PHP website first."
			} else {
				c.Why = a.appUse(site, m, false).Behind
			}
			if c.Current {
				c.Name = site.App
			}
		}
		if isApp && (c.Mode == "blank" || c.Mode == "static") {
			c.Ask = "End the app of " + site.Domain + "? Visitors can then open the files in its folder."
		}
		if c.Current { // never greyed out
			c.Why, c.Missing = "", ""
		}
		out = append(out, c)
	}
	return out
}

// typeTab fills the page "Type of website".
func (a *App) typeTab(r *http.Request, site Site, data map[string]any) {
	c, customer := customerOf(r)
	kinds := a.appKinds()
	if customer && !c.Apps {
		kinds = nil
	}
	data["Types"], data["FixedType"] = a.typeCards(site, customer, kinds), customer && !c.Apps && site.App != ""
}

// typeTool makes a website one with PHP, or one that has only files. Apps have
// their own actions, see runTool, and WordPress and Laravel have installers.
func (a *App) typeTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	if action != "type-php" && action != "type-static" {
		return res, errUnknownAction
	}
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		now, ok := a.findSite(site.Domain) // changed while this request waited
		m, known := a.siteMetaOf(site.Domain)
		if !ok || !known || customer && !now.Enabled {
			err = errors.New("the website is not available")
			return
		}
		version := noPHP
		switch {
		case now.WP && now.App == "":
			err = errWPInTheWay
			return
		case action == "type-php":
			version = m.PHPVersion
			if !hasWord(a.offeredPHP("", customer), version) {
				version = a.newSitePHP()
			}
			if !phpInstalled(version) {
				err = errors.New("PHP is not installed on this server")
				return
			}
		case system.PathTaken(filepath.Join(now.Root, "index.php")): // before the app ends
			err = errors.New("this website has a file index.php, which needs PHP")
			return
		}
		if now.App != "" {
			if c, _ := customerOf(r); customer && !c.Apps {
				err = errors.New("your account cannot change apps. Ask your administrator")
				return
			}
			if err = a.endApp(now); err != nil {
				return
			}
			a.cache.invalidate("sites")
		}
		if err = a.switchPHP(site.Domain, version); err != nil {
			return
		}
		res.msg = site.Domain + " is now a PHP website."
		if version == noPHP {
			res.msg = site.Domain + " now has only static files. No program runs for it."
		}
	})
	a.cache.invalidate("sites", "answer:"+site.Domain)
	a.dropPicture(site.Domain)
	return res, err
}

var errWPInTheWay = errors.New("WordPress is installed here. Delete it first")
