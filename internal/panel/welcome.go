package panel

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Two sliders for the administrator. "What's new" opens by itself once after an
// update. "Security setup" goes through the settings that protect the server
// and shows which ones are done. Neither of them changes anything.

// newsFor is the release that the slides in slides.go describe. Raise it
// together with them; a release without new slides opens nothing.
const newsFor = "v0.29.0"

// welcomeState is what the administrator has already seen.
type welcomeState struct {
	News  string `json:"news"`  // the slides of this release
	Setup bool   `json:"setup"` // Security setup was opened
}

func (a *App) welcomePath() string { return filepath.Join(a.cfg.DataDir, "welcome.json") }

func (a *App) loadWelcome() (s welcomeState) {
	if data, err := os.ReadFile(a.welcomePath()); err == nil {
		_ = json.Unmarshal(data, &s)
	}
	return s
}

func (a *App) saveWelcome(change func(*welcomeState)) error {
	s := a.loadWelcome()
	before := s
	if change(&s); s == before {
		return nil
	}
	data, _ := json.Marshal(s)
	return system.WriteFileAtomic(a.welcomePath(), data, 0600)
}

func newsSeen(s *welcomeState) { s.News = newsFor }

// NewsSlide is one slide of What's new.
type NewsSlide struct {
	Icon, Title, Text string
	Points            []string
	Href, Button      string
}

// showNews returns the slides if nobody has seen those of this release, or if
// somebody asks for them. old counts the websites that wait for a refresh.
func (a *App) showNews(r *http.Request, old int) []NewsSlide {
	seen := a.loadWelcome().News
	if r.URL.Query().Get("news") == "" && seen != "" && !newerVersion(newsFor, seen) {
		return nil
	}
	last := NewsSlide{Icon: "backup", Title: "Finish in a few minutes", Text: "These steps are yours. hostQ does not do them by itself:",
		Points: []string{"Go through Security setup. It shows what is already done", "Choose a place outside this server for your backups", "Run " + distro.AsRoot("hostq tune --check") + " to see what tuning would change"},
		Href:   "/security-setup", Button: "Start Security setup"}
	if old > 0 {
		last.Points = append([]string{"Press Refresh all websites. " + websites(old, "still has", "still have") + " the old settings, without the new speed and protection"}, last.Points...)
		last.Href, last.Button = "/sites", "Go to the websites"
	}
	return append(append([]NewsSlide{}, newsSlides...), last)
}

// news remembers that the slides were closed.
func (a *App) news(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Redirect(w, r, "/?news=1", http.StatusSeeOther)
		return
	}
	if err := a.saveWelcome(newsSeen); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- Security setup ----------------------------------------------------------------

// SecStep is one slide of Security setup.
type SecStep struct {
	Icon, Name, Why string
	State           string // what is true now
	Done            bool
	Optional        bool // not for everybody, so it does not count
	Href, Button    string
	Links           []SecLink // the websites that are left
}

type SecLink struct{ Name, Href string }

const secLinksMax = 6

// openSites lists the websites that a step still has to do.
func (s *SecStep) openSites(sites []Site, tab string) {
	for i, site := range sites {
		if i == secLinksMax {
			s.Links = append(s.Links, SecLink{fmt.Sprintf("and %d more", len(sites)-i), "/sites"})
			return
		}
		s.Links = append(s.Links, SecLink{site.Domain, "/site?domain=" + queryEscape(site.Domain) + "&tab=" + tab})
	}
}

// websites counts them in a sentence: "1 website uses …", "2 websites use …".
func websites(n int, one, many string) string {
	if n == 1 {
		return "1 website " + one
	}
	return fmt.Sprintf("%d websites %s", n, many)
}

// securitySteps looks at the server. It only reads.
func (a *App) securitySteps() []SecStep {
	sites := a.listSites()
	var shared, unlocked, unsaved []Site
	wordpress := 0
	for _, s := range sites {
		if m, ok := a.siteMetaOf(s.Domain); ok && m.User == "" {
			shared = append(shared, s)
		}
		if g := a.guardUse(s); g.WP {
			if wordpress++; !g.Locked {
				unlocked = append(unlocked, s)
			}
		}
		if p := a.backupPolicy(s.Domain); p.Destination == "" || p.LastUploadErr != "" {
			unsaved = append(unsaved, s)
		}
	}
	acc, _ := a.readAccount()
	host, fw, old := a.loadPanelHostState(), ufwState(), oldConfigs(sites)

	login := SecStep{Icon: "ssl", Name: "Two-step login", Href: "/account#two-step", Button: "Set up two-step login",
		Why:   "Signing in then needs your password and a code from your phone. A stolen password alone is no longer enough to take over the server.",
		State: "Off. Your password is the only lock.", Done: acc != nil && acc.TOTPSecret != ""}
	if login.Done {
		login.State = "On."
	}

	address := SecStep{Icon: "domains", Name: "Your own panel address", Href: "/account#panel-address", Button: "Choose the address",
		Why:   "Give the panel a name such as panel.example.com with a free certificate. The browser stops warning, so you notice when a warning is real.",
		State: "The panel uses a certificate that it made itself.", Done: host.Hostname != "" && host.SSL}
	if address.Done {
		address.State = "The panel opens at https://" + host.Hostname + "."
	}

	wall := SecStep{Icon: "scan", Name: "Firewall", Href: "/firewall", Button: "Open the firewall",
		Why:   "It closes every port that you do not need. hostQ keeps SSH, your websites and the panel reachable.",
		State: "Off.", Done: fw.Active}
	switch {
	case fw.Active:
		wall.State = "On."
	case !fw.Installed:
		wall.State = "The firewall program UFW is not installed."
	}

	fixes := SecStep{Icon: "cache", Name: "Security fixes", Href: "/security-updates", Button: "Look at the fixes",
		Why:   "Nginx, PHP and OpenSSL are what visitors talk to. hostQ compares their versions with the known security problems.",
		State: "hostQ is still checking the versions. Open this page again in a minute."}
	if rep, ok := a.peekStackReport(); ok {
		switch {
		case !rep.Supported:
			fixes.State = "This system cannot be checked."
		case rep.Bad == 0:
			fixes.Done, fixes.State = true, "No important fix is missing."
		default:
			fixes.State = fmt.Sprintf("%d important fixes are missing.", rep.Bad)
			if rep.Bad == 1 {
				fixes.State = "1 important fix is missing."
			}
		}
	}

	rules := SecStep{Icon: "files", Name: "Newest protection", Href: "/sites", Button: "Refresh the websites",
		Why:   "PHP files among the uploads do not run, and guessing WordPress passwords is slowed down. Websites from an older hostQ get this with Refresh all websites.",
		State: "All websites use the newest settings.", Done: old == 0}
	if old > 0 {
		rules.State = websites(old, "still has", "still have") + " the settings of an older hostQ."
	}

	own := SecStep{Icon: "analytics", Name: "Separate websites", Href: "/sites", Button: "Separate the websites",
		Why:   "With a user of its own, a hacked website cannot read the files and passwords of the others. New websites have this from the start.",
		State: "Every website has its own user.", Done: len(shared) == 0}
	if !own.Done {
		own.State = websites(len(shared), "still uses", "still use") + " the common user."
		own.openSites(shared, "nginx")
		if len(sites) == 1 { // the button on the list needs a second website
			own.Href, own.Button = own.Links[0].Href, "Give it its own user"
		}
	}

	copies := SecStep{Icon: "backup", Name: "Backups in another place", Href: "/backup-storage", Button: "Choose a place",
		Why:   "If the server is hacked or lost, only a copy somewhere else helps. Add a place such as Cloudflare R2 or Google Drive, then choose it on the Backups page of each website.",
		State: "Every website is also saved in another place.", Done: len(unsaved) == 0}
	switch {
	case len(sites) == 0:
		copies.Done = len(a.loadDests()) > 0
		if copies.State = "No place for copies yet."; copies.Done {
			copies.State = "A place for copies is ready for your first website."
		}
	case !copies.Done:
		copies.State = websites(len(unsaved), "has", "have") + " no working copy outside this server."
		copies.openSites(unsaved, "backups")
	}

	lock := SecStep{Icon: "ssl", Name: "Lock code", Optional: true, Done: wordpress > 0 && len(unlocked) == 0,
		Why:   "A locked WordPress can read its code but not change it, so an intruder cannot hide in it. Good for websites where nobody installs plugins inside WordPress. Updates go on through hostQ.",
		State: "No website has WordPress yet."}
	if lock.Done {
		lock.State = "Every WordPress website is locked."
	} else if len(unlocked) > 0 {
		lock.State = websites(len(unlocked), "with WordPress is", "with WordPress are") + " not locked."
		lock.openSites(unlocked, "nginx")
		lock.Href, lock.Button = lock.Links[0].Href, "Open "+lock.Links[0].Name
	}

	list := a.loadAdminAllowlist()
	allow := SecStep{Icon: "logs", Name: "Only from your address", Optional: true, Href: "/account#allowlist", Button: "Choose the addresses",
		Why:   "Only the addresses you list can open the administrator pages. Use it if your internet address stays the same, or you lock yourself out.",
		State: "Off. The administrator can sign in from anywhere.", Done: list.Enabled}
	if list.Enabled {
		allow.State = "On."
	}
	return []SecStep{login, address, wall, fixes, rules, own, copies, lock, allow}
}

func (a *App) securitySetup(w http.ResponseWriter, r *http.Request) {
	steps := a.securitySteps()
	done, needed, first := 0, 0, -1
	for i, s := range steps {
		if s.Optional {
			continue
		}
		needed++
		if s.Done {
			done++
		} else if first < 0 {
			first = i
		}
	}
	if first < 0 {
		first = 0
	}
	_ = a.saveWelcome(func(s *welcomeState) { s.Setup = true })
	a.render(w, "secsetup", map[string]any{"Title": "Security setup", "Steps": steps, "Done": done, "Needed": needed, "First": first})
}
