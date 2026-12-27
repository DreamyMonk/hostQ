package panel

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/tuner"
)

func redisTestApp(t *testing.T) (*App, Site) {
	a := siteTestApp(t)
	oldRoot, oldDir := tuneRoot, siteRedisDir
	tuneRoot, siteRedisDir = t.TempDir(), filepath.ToSlash(filepath.Join(t.TempDir(), "redis"))
	t.Cleanup(func() { tuneRoot, siteRedisDir = oldRoot, oldDir })
	addTestSite(t, a, SiteMeta{Domain: "one.com"})
	put(t, filepath.Join(a.cfg.WebRoot, "one.com", "htdocs", "wp-load.php"), "<?php")
	put(t, filepath.Join(a.cfg.WebRoot, "one.com", "htdocs", "wp-config.php"), "<?php")
	site, _ := a.findSite("one.com")
	return a, site
}

func TestRedisOfAWebsiteIsClosed(t *testing.T) {
	user := siteuser.Name("one.com")
	conf := siteRedisConf("one.com", user, 64)
	for _, want := range []string{"\nUser=" + user + "\n", "--port 0 ", "--unixsocket " + siteRedisSocket(user), "--maxmemory 64mb", "allkeys-lru",
		"PrivateNetwork=yes", "NoNewPrivileges=yes", "MemoryMax=160M", `--save ""`, "\nCapabilityBoundingSet=\n"} {
		if !strings.Contains(conf, want) {
			t.Errorf("%q is missing", want)
		}
	}
	if strings.Contains(conf, "%!") || strings.Contains(conf, "6379") {
		t.Error(conf)
	}
	if siteRedisSocket(siteuser.Name("two.com")) == siteRedisSocket(user) {
		t.Error("two websites share a socket")
	}
}

func TestRedisNeedsAnOwnUser(t *testing.T) {
	a, site := redisTestApp(t)
	if u := a.redisUse(site); u.On || u.OwnUser || !u.WP {
		t.Errorf("%+v", u)
	}
	if _, err := a.setSiteRedis(site, true); err == nil || !strings.Contains(err.Error(), "own user") {
		t.Error(err)
	}
	r := httptest.NewRequest("POST", "/site-tool", nil)
	if _, err := a.redisTool(r, site, true, "redis-on"); err == nil {
		t.Error("a customer may take the server's memory")
	}
	if _, err := a.redisTool(r, site, false, "redis-flush"); err != errUnknownAction {
		t.Error(err)
	}
}

func TestCacheFileOfAnotherPluginStays(t *testing.T) {
	a, site := redisTestApp(t)
	root, _ := a.siteWP(site)
	file := filepath.Join(root, "wp-content", "object-cache.php")
	if got := a.redisDropIn(root); got != "" {
		t.Error(got)
	}
	put(t, file, "<?php // Memcached")
	if got := a.redisDropIn(root); got != "other" {
		t.Error(got)
	}
	if err := a.unplugRedis(site); err != nil || !system.FileExists(file) {
		t.Error("somebody else's file is gone", err)
	}
	put(t, file, "<?php\n/*\n * Plugin Name: Redis Object Cache Drop-In\n */")
	if got := a.redisDropIn(root); got != "ours" {
		t.Error(got)
	}
	if err := a.unplugRedis(site); err != nil || system.FileExists(file) {
		t.Error("WordPress still asks Redis", err)
	}
}

// The files of a restored backup or of a copy can name a Redis that is not there.
func TestWordPressIsNotLeftWithoutItsRedis(t *testing.T) {
	a, site := redisTestApp(t)
	root, _ := a.siteWP(site)
	file := filepath.Join(root, "wp-content", "object-cache.php")
	config := filepath.Join(root, "wp-config.php")
	for _, c := range []struct {
		path string
		stay bool
	}{
		{"/run/redis/redis.sock", true}, // the owner's own Redis
		{siteRedisSocket(siteuser.Name("two.com")), false},
		{siteRedisSocket(siteuser.Name("one.com")), false},
	} {
		put(t, file, "<?php // Plugin Name: Redis Object Cache Drop-In")
		put(t, config, "<?php\ndefine( 'WP_REDIS_PATH', '"+c.path+"' );\n")
		changed, err := a.checkSiteRedis(site, 0)
		if err != nil || changed == c.stay || system.FileExists(file) != c.stay {
			t.Errorf("%s: changed %v, %v", c.path, changed, err)
		}
	}
}

// Suspending, sharing again or deleting a website must not leave its Redis behind.
func TestRedisGoesWithItsWebsite(t *testing.T) {
	a, site := redisTestApp(t)
	user := siteuser.Name("one.com")
	put(t, siteRedisFile(user), siteRedisConf("one.com", user, 32))
	put(t, filepath.Join(siteRedisDir, user, "redis.sock"), "")
	if !hasSiteRedis("one.com") || hasSiteRedis("two.com") || strings.Join(siteRedisUsers(), ",") != user {
		t.Fatal(siteRedisUsers())
	}
	if got := a.sitesWithRedis(); len(got) != 1 || got[0] != "one.com" {
		t.Error(got)
	}
	a.removeSiteUser(site.Domain)
	if _, err := os.Stat(filepath.Join(siteRedisDir, user)); err == nil || hasSiteRedis("one.com") {
		t.Error("something is left")
	}
	dropSiteRedis("one.com") // twice is fine
}

func TestPlanKeepsRoomForOwnRedis(t *testing.T) {
	none := tuner.Make(tuner.Input{MemMB: 2000, CPUs: 2, PHP: []tuner.PHPUse{{Version: "8.4", Sites: 3}}})
	some := tuner.Make(tuner.Input{MemMB: 2000, CPUs: 2, PHP: []tuner.PHPUse{{Version: "8.4", Sites: 3}}, OwnRedis: 4})
	if none.OwnRedisMB != 0 || some.OwnRedisMB != 128 || some.Workers() >= none.Workers() || some.TotalMB() > 2000 {
		t.Error(none.OwnRedisMB, some.OwnRedisMB, none.Workers(), some.Workers(), some.TotalMB())
	}
}
