package panel

import (
	"errors"
	"net/http"
)

// The line "Caching" in the health list of a WordPress website. What is off on purpose can
// be closed with the X, and then stays closed for this website.
const (
	hintPlugin = "cache-plugin" // it is turned on, but the plugin is gone
	hintRedis  = "cache-redis"  // Redis runs for nobody
	hintPages  = "cache-pages"  // the page cache is off
	hintSmart  = "cache-smart"  // smart clearing is off
)

var hints = map[string]bool{hintPlugin: true, hintRedis: true, hintPages: true, hintSmart: true}

func (m SiteMeta) hides(hint string) bool {
	for _, h := range m.Hidden {
		if h == hint {
			return true
		}
	}
	return false
}

func (a *App) cachingRow(site Site, m SiteMeta) (HealthRow, bool) {
	root, wp := a.siteWP(site)
	if !wp {
		return HealthRow{}, false
	}
	smart, apache := a.smartUse(site), site.Backend == "apache"
	found := []HealthRow{}
	if smart.Missing {
		found = append(found, HealthRow{Level: "warn", Text: "The cache plugin of hostQ is missing or was changed, so pages are only stored for a short time.", Do: "smart-on", Label: "Put it back", Hint: hintPlugin})
	}
	if hasSiteRedis(site.Domain) && a.redisDropIn(root) != "ours" {
		found = append(found, HealthRow{Level: "warn", Text: "This website has Redis, but WordPress does not use it.", Tab: "cache", Label: "Open caching", Hint: hintRedis})
	}
	if !site.Cache && !apache {
		found = append(found, HealthRow{Level: "tip", Text: "The page cache is off, so every visitor waits for PHP.", Tab: "cache", Label: "Open caching", Hint: hintPages})
	}
	if smart.Fits && !smart.On {
		found = append(found, HealthRow{Level: "tip", Text: "Pages can stay stored for hours. A small plugin clears them when something changes.", Do: "smart-on", Label: "Turn on", Hint: hintSmart})
	}
	for _, row := range found {
		if !m.hides(row.Hint) {
			row.Title = "Caching"
			return row, true
		}
	}
	if len(found) > 0 || apache {
		return HealthRow{}, false // closed, or nothing that can be said for sure
	}
	return HealthRow{Level: "ok", Title: "Caching", Text: "Pages are stored, and cleared when something changes."}, true
}

// hintTool closes a hint for good.
func (a *App) hintTool(r *http.Request, site Site, _ bool, _ string) (res toolResult, err error) {
	hint := r.FormValue("hint")
	if !hints[hint] {
		return res, errors.New("this hint is not known")
	}
	a.withConfigLock(func() {
		m, ok := a.siteMetaOf(site.Domain)
		if !ok {
			err = errors.New("the website was not found")
			return
		}
		if !m.hides(hint) {
			m.Hidden = append(m.Hidden, hint)
			err = a.saveSiteMeta(m)
		}
	})
	return toolResult{msg: "This hint stays closed for " + site.Domain + ". You find the settings on its page Caching."}, err
}
