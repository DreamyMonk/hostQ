package panel

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Source of truth. Before this file, the only record that a site existed with a
// given docroot / PHP version / cache setting was the generated Nginx vhost
// itself — so when those vhosts went to zero bytes in the 2026-07-18 incident,
// the panel had nothing to regenerate from. SiteMeta fixes that: every site is
// described by a small JSON record under /etc/hostq/sites/<domain>.json, and
// the Nginx config is a disposable artifact rebuilt from it on demand.
//
// The other inputs writeNginxSite needs (backend, aliases, per-site php.ini,
// custom Nginx snippet, SSL certs) are already persisted as their own sidecar
// files under /etc/hostq or /etc/letsencrypt, so {domain, root, cache, php}
// plus those sidecars fully reconstruct the vhost — making generation
// idempotent and recoverable from metadata alone.

type SiteMeta struct {
	Domain     string `json:"domain"`
	Root       string `json:"root"`
	Cache      bool   `json:"cache"`
	CacheMin   int    `json:"cacheMin,omitempty"` // minutes that a page is kept, 0 is the usual ten
	Smart      bool   `json:"smart,omitempty"`    // the plugin in WordPress says what changed, see smartcache.go
	WebP       bool   `json:"webp,omitempty"`     // smaller copies of pictures, see webp.go
	PHPVersion string `json:"php"`
	Suspended  bool   `json:"suspended,omitempty"`
	User       string `json:"user,omitempty"` // its own Linux user, see separate.go
	// Protections, see guard.go and codelock.go.
	Locked     bool `json:"locked,omitempty"`     // its PHP cannot change the code
	NoPrograms bool `json:"noPrograms,omitempty"` // its PHP cannot start other programs
	// Extensions of PHP that only this website loads, see phppolicy.go.
	Extensions []string `json:"extensions,omitempty"`
	// Paused: offline because its traffic for this month is used up. The admin can
	// let it go on for the rest of the month named in TrafficPass. See limits.go.
	Paused      bool   `json:"paused,omitempty"`
	TrafficPass string `json:"trafficPass,omitempty"`
	// A website can be an app, see siteapps.go, or have no program at all.
	App   *SiteApp   `json:"app,omitempty"`
	NoPHP bool       `json:"noPHP,omitempty"`
	Test  *TestCopy  `json:"test,omitempty"` // it is a copy of another website, see testcopy.go
	Git   *GitDeploy `json:"git,omitempty"`  // where its code comes from, see gitdeploy.go
	// Hidden are the hints on the overview that somebody closed for good.
	Hidden  []string `json:"hidden,omitempty"`
	Updated string   `json:"updated,omitempty"`
}

func (m SiteMeta) usesPHP() bool { return m.App == nil && !m.NoPHP }

// php is the PHP version that this website needs now, "" for none. PHPVersion also
// remembers the one from before.
func (m SiteMeta) php() string {
	if m.usesPHP() {
		return m.PHPVersion
	}
	return ""
}

// noPHP is a choice next to the versions.
const noPHP = "none"

// cacheMinutes tells how long the page cache keeps a page.
func (m SiteMeta) cacheMinutes() int {
	if m.CacheMin < 1 || m.CacheMin > 60 {
		return 10
	}
	return m.CacheMin
}

// siteMetaPath returns /etc/hostq/sites/<domain>.json for a valid domain.
func (a *App) siteMetaPath(domain string) string {
	if !domainRe.MatchString(domain) {
		return ""
	}
	return filepath.Join(a.cfg.DataDir, "sites", domain+".json")
}

// saveSiteMeta writes the authoritative record for a site, once Nginx has
// accepted the settings: a refused change must not come back with a rebuild.
func (a *App) saveSiteMeta(m SiteMeta) error {
	p := a.siteMetaPath(m.Domain)
	if p == "" {
		return fmt.Errorf("invalid domain %q", m.Domain)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	// Atomic write so a crash mid-save never leaves a truncated metadata file.
	return system.WriteFileAtomic(p, data, 0640)
}

// loadSiteMeta reads a single site's record.
func (a *App) loadSiteMeta(domain string) (SiteMeta, bool) {
	p := a.siteMetaPath(domain)
	if p == "" {
		return SiteMeta{}, false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return SiteMeta{}, false
	}
	var m SiteMeta
	if json.Unmarshal(data, &m) != nil || !strings.EqualFold(m.Domain, domain) {
		return SiteMeta{}, false
	}
	return m, true
}

// knownMeta is loadSiteMeta for changing a website. A record that is there but
// cannot be used is an error: without it the website would lose its own user and
// its protections.
func (a *App) knownMeta(domain string) (SiteMeta, error) {
	m, ok := a.loadSiteMeta(domain)
	if p := a.siteMetaPath(domain); !ok && p != "" && system.FileExists(p) {
		return m, fmt.Errorf("the settings of %s in %s are damaged. Nothing was changed", domain, p)
	}
	return m, nil
}

// noSiteAt keeps the settings of one website from replacing the record of
// another that an older release let somebody add under that name.
func (a *App) noSiteAt(name string) error {
	if _, ok := a.loadSiteMeta(name); ok {
		return fmt.Errorf("the website %s is in the way: its name is that of a settings file. Remove it first", name)
	}
	return nil
}

// removeSiteMeta deletes a site's record (called on site deletion).
func (a *App) removeSiteMeta(domain string) {
	if p := a.siteMetaPath(domain); p != "" {
		_ = os.Remove(p)
	}
}

// listSiteMeta returns every site record, sorted by domain.
func (a *App) listSiteMeta() []SiteMeta {
	dir := filepath.Join(a.cfg.DataDir, "sites")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	metas := []SiteMeta{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		domain := strings.TrimSuffix(e.Name(), ".json")
		if m, ok := a.loadSiteMeta(domain); ok {
			metas = append(metas, m)
		}
	}
	sort.Slice(metas, func(i, j int) bool { return metas[i].Domain < metas[j].Domain })
	return metas
}

// backfillSiteMeta seeds metadata for any managed vhost that predates the
// metadata store, parsing the site facts back out of the current generated
// config. Runs once at startup so `hostq rebuild` works for existing sites.
func (a *App) backfillSiteMeta() {
	for _, s := range a.listSites() {
		if _, ok := a.loadSiteMeta(s.Domain); ok {
			continue
		}
		if s.Root == "" {
			continue
		}
		_ = a.saveSiteMeta(SiteMeta{
			Domain:     s.Domain,
			Root:       s.Root,
			Cache:      s.Cache,
			PHPVersion: s.PHPVersion,
		})
	}
}

// RebuildResult records the outcome of regenerating one site from metadata.
type RebuildResult struct {
	Domain string
	OK     bool
	Err    string
}

// rebuildFromMetadata regenerates every site's Nginx config from its JSON
// record. All of them are tried together first: when two are broken, fixing them
// one at a time fails on the other one. If that is refused, each site goes
// through the safe writer on its own, so a bad one does not stop the rest.
// relink also brings back lost links in sites-enabled, except of suspended sites.
func (a *App) rebuildFromMetadata(relink bool) []RebuildResult {
	return a.rebuildSites(a.listSiteMeta(), relink)
}

func (a *App) rebuildSites(metas []SiteMeta, relink bool) []RebuildResult {
	for i := range metas {
		if !phpVersionRe.MatchString(metas[i].PHPVersion) {
			metas[i].PHPVersion = defaultPHPVersion()
		}
	}
	results := []RebuildResult{}
	a.refreshPools(metas)
	if a.rebuildTogether(metas, relink) == nil {
		for _, m := range metas {
			results = append(results, RebuildResult{Domain: m.Domain, OK: true})
		}
		return results
	}
	for _, m := range metas {
		err := a.applySite(m, a.hasCert(m.Domain), relink)
		r := RebuildResult{Domain: m.Domain, OK: err == nil}
		if err != nil {
			r.Err = err.Error()
		}
		results = append(results, r)
	}
	return results
}

func (a *App) rebuildTogether(metas []SiteMeta, relink bool) error {
	nginxWriteMu.Lock()
	defer nginxWriteMu.Unlock()
	undo := []func(){}
	fail := func(err error) error {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
		a.writeNoWebsite()
		return err
	}
	names := []string{filepath.Base(panelVhostPath)}
	for _, m := range metas {
		names = append(names, m.Domain)
	}
	ssl6 := a.sslOverIPv6(names...)
	if host := a.loadPanelHostState().Hostname; host != "" {
		if old, err := os.ReadFile(panelVhostPath); err == nil {
			undo = append(undo, func() { _ = system.WriteFileAtomic(panelVhostPath, old, confMode) })
			if err := system.WriteFileAtomic(panelVhostPath, []byte(a.panelProxyVhost(host, a.certExists(host), ssl6)), confMode); err != nil {
				return fail(err)
			}
		}
	}
	confs := map[string][]byte{}
	for _, m := range metas {
		live, link := filepath.Join(a.cfg.NginxSitesDir, m.Domain), a.enabledLinkPath(m.Domain)
		old, readErr := os.ReadFile(live)
		linked := system.PathTaken(link)
		undo = append(undo, func() {
			if readErr == nil {
				_ = system.WriteFileAtomic(live, old, confMode)
			} else {
				_ = os.Remove(live)
			}
			if !linked {
				_ = os.Remove(link)
			}
		})
		if a.siteBackend(m.Domain) == "apache" && apacheInstalled() {
			if err := a.writeApacheSite(m); err != nil {
				log.Printf("%s: apache vhost: %v", m.Domain, err)
			}
		}
		if m.App != nil {
			if err := a.readyApp(m); err != nil {
				log.Printf("%s: app: %v", m.Domain, err)
			}
		}
		conf := []byte(a.renderSite(m, a.hasCert(m.Domain), ssl6))
		if err := system.WriteFileAtomic(live, conf, confMode); err != nil {
			return fail(err)
		}
		if relink || linked || readErr != nil || isBlankConf(old) {
			a.ensureEnabledLink(m.Domain)
		}
		confs[m.Domain] = conf
	}
	a.writeNoWebsite()
	if out, err := exec.Command("nginx", "-t").CombinedOutput(); err != nil {
		return fail(system.CommandError(out, err))
	}
	if isNginxActive() { // a repair may run while Nginx is down
		if out, err := exec.Command("systemctl", "reload", "nginx").CombinedOutput(); err != nil {
			return fail(system.CommandError(out, err))
		}
	}
	for domain, conf := range confs {
		a.saveGoodConf(domain, conf)
	}
	for _, m := range metas {
		a.tidyApache(m)
	}
	a.cache.invalidate("sites")
	return nil
}
