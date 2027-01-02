package panel

import (
	"strings"

	"github.com/DreamyMonk/hostQ/internal/ui"
)

// The panel has two areas. Inside a website the menu holds only that website's
// pages; the Admin area holds the server and everything that spans websites.
// Customers have no Admin area.

type NavItem struct {
	Key, Name, Icon, Href string
	On                    bool
	Count                 int
	Bad                   bool // the count is about something dangerous
}

// A group without a name is always open. The others fold, so that the menu stays
// short, and the one with the open page is unfolded.
type NavGroup struct {
	Name, Icon string
	Items      []NavItem
}

func (g NavGroup) Open() bool {
	for _, i := range g.Items {
		if i.On {
			return true
		}
	}
	return false
}

// Count is what a folded group has to tell.
func (g NavGroup) Count() (n int) {
	for _, i := range g.Items {
		n += i.Count
	}
	return n
}

func (g NavGroup) Bad() bool {
	for _, i := range g.Items {
		if i.Bad && i.Count > 0 {
			return true
		}
	}
	return false
}

type SiteLink struct {
	Site
	Href string
	On   bool
}

type Nav struct {
	Domain string // the website whose pages are open, "" elsewhere
	Title  string // name of the open page
	Groups []NavGroup
	Hidden bool // the open page is not in the menu
	Switch []SiteLink
}

// siteViews are the pages that belong to one website.
var siteViews = map[string]bool{"site": true, "c-site": true, "backups": true, "files": true, "fileedit": true}

func buildNav(data map[string]any) Nav {
	view, _ := data["View"].(string)
	customer, _ := data["Customer"].(string)
	site, inSite := data["Site"].(Site)
	inSite = inSite && siteViews[view]
	n := Nav{}
	page := view
	switch {
	case inSite:
		if tab, _ := data["Tab"].(string); tab != "" {
			page = tab
		}
		switch page {
		case "fileedit":
			page = "files"
		case "ssl":
			page = "domains"
		case "usage", "analytics":
			page = "stats"
		}
		n.Domain = site.Domain
		tools, _ := data["Tools"].(bool)
		all := siteNav(site.Domain, customer == "", customer == "" || tools)
		kept, _ := data["Kept"].(map[string]bool)
		n.Groups = navFor(all, site, kept)
		if pageName(n.Groups, page) == "" {
			n.Title, n.Hidden = pageName(all, page), true
			if page == "type" {
				n.Title = "Type of website"
			}
			page = "overview"
		}
	case customer != "":
		tools, _ := data["Tools"].(bool)
		if n.Domain, _ = data["Back"].(string); n.Domain != "" {
			back := Site{Domain: n.Domain}
			own, _ := data["PaletteSites"].([]Site)
			for _, s := range own {
				if s.Domain == n.Domain {
					back = s
				}
			}
			n.Groups = navFor(siteNav(n.Domain, false, tools), back, nil)
			break
		}
		n.Groups = customerNav()
	default:
		updates, _ := data["Updates"].(int)
		bad, _ := data["SecBad"].(int)
		n.Groups = adminNav(updates, bad)
		switch page {
		case "site", "siteadd", "backups", "moving":
			page = "sites"
		case "fileedit":
			page = "files"
		}
	}
	for g := range n.Groups {
		for i := range n.Groups[g].Items {
			if item := &n.Groups[g].Items[i]; item.Key == page {
				item.On = true
				if !n.Hidden {
					n.Title = item.Name
				}
			}
		}
	}
	list, _ := data["PaletteSites"].([]Site)
	for _, s := range list {
		// Changing the website keeps the page, so two of them are easy to compare,
		// unless the other one has no such page.
		href := "/site?domain=" + s.Domain
		for _, g := range n.Groups {
			for _, item := range g.Items {
				if inSite && item.On && !foreignPages(s.Type())[item.Key] {
					href = siteHref(s.Domain, item.Key)
				}
			}
		}
		n.Switch = append(n.Switch, SiteLink{Site: s, Href: href, On: s.Domain == n.Domain})
	}
	return n
}

// siteHref is the address of one page of a website.
func siteHref(domain, key string) string {
	switch key {
	case "overview":
		return "/site?domain=" + domain
	case "files":
		return "/files?path=/" + domain + "/htdocs"
	case "stats":
		key = "analytics"
	}
	return "/site?domain=" + domain + "&tab=" + key
}

// siteNav are all pages that a website can have. navFor takes those of its type.
func siteNav(domain string, admin, tools bool) []NavGroup {
	item := func(key, name, icon string) NavItem {
		n := NavItem{Key: key, Name: name, Icon: icon, Href: siteHref(domain, key)}
		if key == "backups" && admin {
			n.Href = "/backups?site=" + domain
		}
		return n
	}
	only := func(show bool, items ...NavItem) []NavItem {
		if show {
			return items
		}
		return nil
	}
	site := []NavItem{item("overview", "Overview", "home")}
	site = append(site, only(tools, item("wordpress", "WordPress", "wordpress"), item("app", "App settings", "nodejs"), item("files", "Files", "folder"), item("git", "Git", "branch"), item("database", "Databases", "database"))...)
	site = append(site, item("backups", "Backups", "archive"))
	if admin || tools {
		site = append(site, item("domains", "Domains & HTTPS", "globe"))
	} else {
		https := item("domains", "HTTPS", "lock")
		https.Href = siteHref(domain, "ssl")
		site = append(site, https)
	}

	settings := only(tools, item("sftp", "SFTP & FTP", "upload"))
	settings = append(settings, only(admin || tools, item("cloudflare", "Cloudflare", "cloudflare"))...)
	settings = append(settings, only(tools, item("php", "PHP", "php"))...)
	settings = append(settings, item("cache", "Caching", "layers"))
	settings = append(settings, only(tools, item("cron", "Scheduled tasks", "clock"))...)
	settings = append(settings, only(admin || tools, item("nginx", "Web server", "server"))...)

	health := []NavItem{item("stats", "Statistics", "bar"), item("logs", "Logs", "activity")}
	health = append(health, only(admin || tools, item("doctor", "Site Doctor", "doctor"), item("security", "Malware scan", "shield"))...)
	return []NavGroup{{Items: site}, {"Settings", "sliders", settings}, {"Monitoring", "bar", health}}
}

// navFor leaves out the pages that do not fit the type of the website. Folding one
// or two pages away would save nothing, so they join the pages above them.
func navFor(groups []NavGroup, site Site, kept map[string]bool) []NavGroup {
	foreign, out := foreignPages(site.Type()), []NavGroup{}
	for _, g := range groups {
		items := []NavItem{}
		for _, item := range g.Items {
			if foreign[item.Key] && !kept[item.Key] {
				continue
			}
			if item.Key == "app" {
				item.Icon = site.TypeIcon()
			}
			items = append(items, item)
		}
		if len(out) > 0 && len(items) < 3 {
			out[0].Items = append(out[0].Items, items...)
			continue
		}
		out = append(out, NavGroup{g.Name, g.Icon, items})
	}
	return out
}

// pageName is "" for a page that is not among them.
func pageName(groups []NavGroup, key string) string {
	for _, g := range groups {
		for _, item := range g.Items {
			if item.Key == key {
				return item.Name
			}
		}
	}
	return ""
}

// customerNav is the menu of a customer who has no website yet.
func customerNav() []NavGroup {
	return []NavGroup{{Items: []NavItem{
		{Key: "c-home", Name: "Start", Icon: "home", Href: "/"},
		{Key: "c-account", Name: "Password & Login", Icon: "key", Href: "/account"},
	}}}
}

func adminNav(updates, bad int) []NavGroup {
	return []NavGroup{
		{Items: []NavItem{
			{Key: "dashboard", Name: "Home", Icon: "home", Href: "/"},
			{Key: "sites", Name: "Websites", Icon: "globe", Href: "/sites"},
			{Key: "customers", Name: "Customers", Icon: "users", Href: "/customers"},
		}},
		{"Website tools", "box", []NavItem{
			{Key: "files", Name: "File Manager", Icon: "folder", Href: "/files?path=/"},
			{Key: "databases", Name: "Databases", Icon: "database", Href: "/databases"},
			{Key: "wordpress", Name: "WordPress", Icon: "wordpress", Href: "/wordpress"},
			{Key: "ssl", Name: "Certificates", Icon: "lock", Href: "/ssl"},
			{Key: "cron", Name: "Scheduled Tasks", Icon: "clock", Href: "/cron"},
			{Key: "backupstorage", Name: "Backup Storage", Icon: "archive", Href: "/backup-storage"},
		}},
		{"Server", "server", []NavItem{
			{Key: "monitoring", Name: "Monitoring", Icon: "bar", Href: "/monitoring"},
			{Key: "performance", Name: "Performance", Icon: "cpu", Href: "/performance"},
			{Key: "serverdoctor", Name: "Server Doctor", Icon: "doctor", Href: "/server-doctor"},
			{Key: "services", Name: "Services", Icon: "layers", Href: "/services"},
			{Key: "php", Name: "PHP", Icon: "php", Href: "/php"},
			{Key: "redis", Name: "Redis Cache", Icon: "redis", Href: "/redis"},
		}},
		{"Security", "shield", []NavItem{
			{Key: "secsetup", Name: "Security setup", Icon: "check", Href: "/security-setup"},
			{Key: "secupdates", Name: "Security Updates", Icon: "download", Href: "/security-updates", Count: bad, Bad: true},
			{Key: "firewall", Name: "Firewall", Icon: "sliders", Href: "/firewall"},
			{Key: "attacks", Name: "Attacks", Icon: "alert", Href: "/attacks"},
			{Key: "audit", Name: "Activity Log", Icon: "activity", Href: "/audit"},
		}},
		{"Panel", "settings", []NavItem{
			{Key: "updates", Name: "Updates", Icon: "refresh", Href: "/updates", Count: updates},
			{Key: "alerts", Name: "Alerts", Icon: "mail", Href: "/alerts"},
			{Key: "account", Name: "Account & Access", Icon: "key", Href: "/account"},
			{Key: "export", Name: "Export & import", Icon: "archive", Href: "/export"},
			{Key: "support", Name: "Send a report", Icon: "info", Href: "/support"},
		}},
	}
}

// serviceIcon picks the picture of a package on the Services page.
func serviceIcon(id string) string {
	switch {
	case strings.HasPrefix(id, "node"):
		return "nodejs"
	case strings.HasPrefix(id, "php") && id != "phpmyadmin":
		return "php"
	case ui.IsBrand(id):
		return id
	case id == "wpcli":
		return "wordpress"
	case id == "certbot":
		return "lock"
	case id == "pureftpd":
		return "upload"
	case id == "rclone":
		return "archive"
	}
	return "box"
}
