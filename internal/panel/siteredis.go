package panel

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Redis for one website. The shared Redis has no password, so the code of every
// website can read and change what the others keep there. A website's own Redis
// runs as the user of that website and has no network: it answers only on a socket
// in a folder that no other website can open. It is a cache and nothing else. It
// never writes to the disk, and it forgets the oldest entries when it is full.

var siteRedisDir = "/var/lib/hostq-redis"

const (
	redisProgram    = "/usr/bin/redis-server"
	redisPluginLine = "Plugin Name: Redis Object Cache"
)

func siteRedisUnit(user string) string   { return "hostq-redis-" + user + ".service" }
func siteRedisFile(user string) string   { return onServer("/etc/systemd/system/" + siteRedisUnit(user)) }
func siteRedisSocket(user string) string { return siteRedisDir + "/" + user + "/redis.sock" }

// siteRedisMB is how much one website may keep. It is only taken when it is used.
func siteRedisMB(memMB int) int {
	switch {
	case memMB < 1400:
		return 32
	case memMB < 2800:
		return 64
	}
	return 128
}

// siteRedisConf is the service. The options are on the command line, so there is
// no file that the website could change.
func siteRedisConf(domain, user string, mb int) string {
	dir := siteRedisDir + "/" + user
	return fmt.Sprintf(`# hostQ managed: the Redis of %[1]s
[Unit]
Description=Redis of the website %[1]s (hostQ)
After=network.target
StartLimitIntervalSec=0

[Service]
User=%[2]s
Group=%[2]s
UMask=0077
ExecStart=%[5]s --port 0 --unixsocket %[3]s/redis.sock --unixsocketperm 777 --dir %[3]s --save "" --appendonly no --daemonize no --supervised no --databases 4 --maxmemory %[4]dmb --maxmemory-policy allkeys-lru --logfile ""
Restart=always
RestartSec=100ms
MemoryMax=%[6]dM
OOMScoreAdjust=300
NoNewPrivileges=yes
PrivateNetwork=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectHome=yes
ProtectSystem=strict
ReadWritePaths=%[3]s
RestrictAddressFamilies=AF_UNIX
CapabilityBoundingSet=

[Install]
WantedBy=multi-user.target
`, domain, user, dir, mb, redisProgram, mb*2+32)
}

// siteRedisUsers lists the websites' users that have a Redis of their own.
func siteRedisUsers() (users []string) {
	found, _ := filepath.Glob(siteRedisFile("*"))
	for _, f := range found {
		users = append(users, strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "hostq-redis-"), ".service"))
	}
	return users
}

func hasSiteRedis(domain string) bool { return fileExists(siteRedisFile(siteUserName(domain))) }

// RedisUse is what the page Caching shows about a website's own Redis.
type RedisUse struct {
	On, Running, OwnUser, WP, Plugged bool
	Socket, Used                      string
	MB                                int
}

func (a *App) redisUse(site Site) RedisUse {
	user := siteUserName(site.Domain)
	u := RedisUse{On: hasSiteRedis(site.Domain), OwnUser: a.ownUser(site.Domain), Socket: siteRedisSocket(user), MB: siteRedisMB(serverMemMB())}
	root, wp := a.siteWP(site)
	u.WP = wp
	if !u.On {
		return u
	}
	u.Plugged = wp && a.redisDropIn(root) == "ours"
	if u.Running = unitActive(siteRedisUnit(user)); u.Running {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "redis-cli", "-s", u.Socket, "INFO", "memory").Output(); err == nil {
			// The website could answer here itself, so only a number is believed.
			if n, err := strconv.ParseInt(parseRedisInfo(string(out))["used_memory"], 10, 64); err == nil && n > 0 {
				u.Used = humanSize(n)
			}
		}
	}
	return u
}

// redisDropIn tells whose file answers for WordPress' cache: "" for none.
func (a *App) redisDropIn(root string) string {
	p := filepath.Join(root, "wp-content", "object-cache.php")
	if !pathTaken(p) {
		return ""
	}
	if data, err := a.readSmall(p); err == nil && strings.Contains(string(data), redisPluginLine) {
		return "ours"
	}
	return "other"
}

func (a *App) siteRedisFolder(m SiteMeta) error {
	return folderForSite(siteRedisDir, siteUserName(m.Domain), m)
}

// startSiteRedis makes the service and waits until it answers.
func (a *App) startSiteRedis(m SiteMeta) error {
	user, mem := siteUserName(m.Domain), serverMemMB()
	mb := siteRedisMB(mem)
	if others := len(siteRedisUsers()); !hasSiteRedis(m.Domain) && mem > 0 && (others+1)*mb > mem/4 {
		return fmt.Errorf("%d websites have a Redis of their own already, and this server has no memory left for one more", others)
	}
	if !fileExists(onServer(redisProgram)) {
		shared := isAptInstalled("redis-server")
		if out, err := aptInstall("redis-server"); err != nil {
			return fmt.Errorf("Redis could not be installed: %w", commandError(out, err))
		}
		if !shared { // the package starts one for everybody, which nobody asked for
			_ = exec.Command("systemctl", "disable", "--now", "redis-server").Run()
		}
	}
	if err := a.siteRedisFolder(m); err != nil {
		return err
	}
	if err := writeFileAtomic(siteRedisFile(user), []byte(siteRedisConf(m.Domain, user, mb)), 0644); err != nil {
		return err
	}
	unit := siteRedisUnit(user)
	_ = exec.Command("systemctl", "daemon-reload").Run()
	if out, err := exec.Command("systemctl", "enable", unit).CombinedOutput(); err != nil {
		return commandError(out, err)
	}
	if out, err := exec.Command("systemctl", "restart", unit).CombinedOutput(); err != nil {
		return commandError(out, err)
	}
	if !siteRedisAnswers(user, 5*time.Second) {
		return errors.New("Redis did not start for this website. Look at: journalctl -u " + unit)
	}
	return nil
}

// siteRedisAnswers waits for an answer, as long as it may take.
func siteRedisAnswers(user string, wait time.Duration) bool {
	for end := time.Now().Add(wait); ; time.Sleep(50 * time.Millisecond) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		out, _ := exec.CommandContext(ctx, "redis-cli", "-s", siteRedisSocket(user), "PING").Output()
		cancel()
		if strings.TrimSpace(string(out)) == "PONG" {
			return true
		}
		if time.Now().After(end) {
			return false
		}
	}
}

var redisPathRe = regexp.MustCompile(`(?m)^\s*define\(\s*['"]WP_REDIS_PATH['"]\s*,\s*['"]([^'"]+)['"]`)

// redisPathOf returns the socket in wp-config.php if it is one that hostQ made.
func (a *App) redisPathOf(root string) string {
	config := filepath.Join(root, "wp-config.php")
	if !fileExists(config) { // WordPress also looks one folder up
		config = filepath.Join(filepath.Dir(root), "wp-config.php")
	}
	data, err := a.readSmall(config)
	if err != nil {
		return ""
	}
	if m := redisPathRe.FindSubmatch(data); m != nil && strings.HasPrefix(string(m[1]), siteRedisDir+"/") {
		return string(m[1])
	}
	return ""
}

// checkSiteRedis keeps a website online whose WordPress cannot reach its Redis:
// the plugin shows an error page instead of the website. That also happens to a
// restored backup and to a copy, whose files still name the Redis of before. It
// starts Redis again, and disconnects WordPress if that does not help. The caller
// holds the configuration lock.
func (a *App) checkSiteRedis(site Site, wait time.Duration) (changed bool, err error) {
	root, ok := a.siteWP(site)
	if !ok || a.redisDropIn(root) != "ours" {
		return false, nil
	}
	path := a.redisPathOf(root)
	if path == "" { // connected by somebody else
		return false, nil
	}
	user := siteUserName(site.Domain)
	if path == siteRedisSocket(user) && hasSiteRedis(site.Domain) {
		if siteRedisAnswers(user, wait) {
			return false, nil
		}
		_ = exec.Command("systemctl", "restart", siteRedisUnit(user)).Run()
		if siteRedisAnswers(user, wait) {
			return true, nil
		}
	}
	defer relock(site.Root)
	return true, a.unplugRedis(site)
}

// forgetObjects empties WordPress' cache after a restore: what it remembers is
// from the website of before.
func (a *App) forgetObjects(site Site) {
	if _, err := a.checkSiteRedis(site, 5*time.Second); err != nil {
		log.Printf("Redis of %s: %v", site.Domain, err)
	}
	if root, ok := a.siteWP(site); ok && a.redisDropIn(root) != "" {
		if out, err := wpExec(root, "cache", "flush"); err != nil {
			log.Printf("cache of %s: %v", site.Domain, commandError([]byte(cleanWPOutput(out)), err))
		}
	}
}

const siteRedisEvery = 20 * time.Second

// watchSiteRedis runs for as long as hostQ does.
func (a *App) watchSiteRedis() {
	for {
		time.Sleep(siteRedisEvery)
		for _, site := range a.listSites() {
			if root, ok := a.siteWP(site); !ok || a.redisDropIn(root) != "ours" {
				continue
			}
			a.withConfigLock(func() {
				if changed, err := a.checkSiteRedis(site, 2*time.Second); err != nil {
					log.Printf("Redis of %s: %v", site.Domain, err)
				} else if changed {
					a.audit("server.repair", "success", site.Domain+": its Redis did not answer")
				}
			})
		}
	}
}

// dropSiteRedis removes the service of a website. It does nothing without one.
func dropSiteRedis(domain string) {
	user := siteUserName(domain)
	if fileExists(siteRedisFile(user)) {
		_ = exec.Command("systemctl", "disable", "--now", siteRedisUnit(user)).Run()
		_ = os.Remove(siteRedisFile(user))
		_ = exec.Command("systemctl", "daemon-reload").Run()
	}
	dropFolderForSite(siteRedisDir, user)
}

// plugRedis tells WordPress to use the socket. The plugin Redis Object Cache does
// the work; its file in wp-content is what WordPress asks.
func (a *App) plugRedis(site Site, root string) error {
	do := func(args ...string) error {
		if out, err := wpExec(root, args...); err != nil {
			return commandError([]byte(cleanWPOutput(out)), err)
		}
		return nil
	}
	set := func(name, value string) error {
		return do("config", "set", name, value, "--type=constant", "--quiet")
	}
	err := firstError(set("WP_REDIS_SCHEME", "unix"), set("WP_REDIS_PATH", siteRedisSocket(siteUserName(site.Domain))))
	if err == nil {
		err = do("plugin", "install", "redis-cache", "--activate")
	}
	if err != nil {
		return err
	}
	content := filepath.Join(root, "wp-content")
	if e := asFileOwner(content, func() {
		var data []byte
		if data, err = os.ReadFile(filepath.Join(content, "plugins", "redis-cache", "includes", "object-cache.php")); err != nil {
			return
		}
		if !strings.Contains(string(data), redisPluginLine) {
			err = errors.New("the plugin Redis Object Cache looks different from what hostQ knows")
			return
		}
		err = writeFileAtomic(filepath.Join(content, "object-cache.php"), data, 0644)
	}); e != nil {
		return e
	}
	return err
}

// unplugRedis comes before the service stops, or WordPress would look for it.
func (a *App) unplugRedis(site Site) error {
	root, ok := a.siteWP(site)
	if !ok {
		return nil
	}
	var err error
	if a.redisDropIn(root) == "ours" {
		p := filepath.Join(root, "wp-content", "object-cache.php")
		if e := asFileOwner(p, func() { err = os.Remove(p) }); e != nil {
			err = e
		}
	}
	if err != nil {
		return fmt.Errorf("WordPress still uses Redis: %w", err)
	}
	if a.redisPathOf(root) != "" {
		for _, name := range []string{"WP_REDIS_PATH", "WP_REDIS_SCHEME"} {
			_, _ = wpExec(root, "config", "delete", name, "--type=constant", "--quiet")
		}
		_, _ = wpExec(root, "plugin", "deactivate", "redis-cache", "--quiet")
	}
	return nil
}

// setSiteRedis turns a website's own Redis on or off. The caller holds the
// configuration lock.
func (a *App) setSiteRedis(site Site, on bool) (string, error) {
	m, ok := a.siteMetaOf(site.Domain)
	if !ok {
		return "", errors.New("the website was not found")
	}
	defer relock(site.Root)
	if !on {
		if err := a.unplugRedis(site); err != nil {
			return "", err
		}
		dropSiteRedis(site.Domain)
		return "Redis is off for " + site.Domain + ".", nil
	}
	if !a.ownUser(site.Domain) {
		return "", errors.New("the website needs its own user first. Give it one on its page Web server")
	}
	root, wp := a.siteWP(site)
	if wp && a.redisDropIn(root) == "other" {
		return "", errors.New("another plugin already answers for WordPress' cache (wp-content/object-cache.php). Turn that one off first")
	}
	had := hasSiteRedis(site.Domain)
	err := a.startSiteRedis(m)
	if err == nil && wp {
		if err = a.plugRedis(site, root); err != nil {
			_ = a.unplugRedis(site)
		} else if code := a.siteAnswer(site); code >= 500 {
			_ = a.unplugRedis(site)
			err = errors.New("the website did not work with it, so WordPress goes on without Redis")
		}
	}
	if err != nil {
		if !had {
			dropSiteRedis(site.Domain)
		}
		return "", err
	}
	if wp {
		return "Redis is on, and WordPress uses it.", nil
	}
	return "Redis is on. Give your app the address on this page.", nil
}

func (a *App) redisTool(r *http.Request, site Site, customer bool, action string) (res toolResult, err error) {
	on := action == "redis-on"
	if !on && action != "redis-off" {
		return res, errUnknownAction
	}
	if customer { // it takes memory of the whole server
		return res, errors.New("ask your administrator to change this")
	}
	a.withConfigLock(func() { res.msg, err = a.setSiteRedis(site, on) })
	a.cache.invalidate(wpStateKey(site.Domain), "answer:"+site.Domain)
	return res, err
}

const siteRedisTemplates = `
{{define "rediscard"}}{{$u := .Use}}{{if or .Admin $u.On}}<div class="card"><div class="sw-head"><h3>Object cache (Redis) {{if and $u.On (not $u.Running)}}<span class="badge bad">stopped</span>{{end}}</h3>
  {{if and .Admin (or $u.OwnUser $u.On)}}{{template "switch" (dict "To" "/site-tool" "D" .D "N" "Object cache" "On" $u.On "A" "redis-on" "B" "redis-off")}}{{end}}</div>
  <p class="muted">Remembers results of the database. It helps shops, forums and busy admin areas. A small blog hardly gains from it, because the page cache already answers its visitors.</p>
  {{if $u.On}}<table class="kv"><tbody>
    <tr><td>Used by</td><td>{{if $u.Plugged}}WordPress, with the plugin Redis Object Cache{{else if $u.WP}}Nobody. Turn it off and on again to connect WordPress{{else}}Your app, once it knows the address{{end}}</td></tr>
    <tr><td>Address</td><td class="mono" style="overflow-wrap:anywhere">unix:{{$u.Socket}}{{template "copy" (dict "T" $u.Socket "N" "address")}}</td></tr>
    <tr><td>Memory</td><td>{{if $u.Used}}{{$u.Used}} of {{end}}{{$u.MB}} MB at most</td></tr></tbody></table>
  <p class="muted" style="margin-bottom:0">Only this website can open it. It is a cache: when it is full it forgets the oldest entries, and after a restart it is empty.</p>
  {{else if $u.OwnUser}}<p class="muted" style="margin-bottom:0">{{.D}} gets a Redis of its own that no other website can open, with up to {{$u.MB}} MB.{{if $u.WP}} hostQ also installs the plugin Redis Object Cache and connects it.{{end}}</p>
  {{else}}<p style="margin-bottom:0">For a Redis that no other website can open, {{.D}} needs its own user first. <a href="/site?domain={{.D}}&tab=nginx">Give it one</a></p>{{end}}</div>{{end}}{{end}}
`
