package panel

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlannedPostsNeedNoVisitors(t *testing.T) {
	a := siteTestApp(t)
	for _, d := range []string{"one.com", "folder.com", "plain.com", "off.com"} {
		addTestSite(t, a, SiteMeta{Domain: d})
		if d != "off.com" {
			put(t, a.enabledLinkPath(d), "")
		}
	}
	a.cache.invalidate("sites")
	wp := func(dir string) {
		for _, f := range []string{"wp-load.php", "wp-config.php", "wp-cron.php"} {
			put(t, filepath.Join(dir, f), "<?php")
		}
	}
	root := func(d string) string { s, _ := a.findSite(d); return s.Root }
	wp(root("one.com"))
	wp(filepath.Join(root("folder.com"), "blog"))
	wp(root("off.com"))
	off, _ := a.findSite("off.com")
	if p := a.wpCronPath(off); p != "" {
		t.Error("a suspended website is asked:", p)
	}
	got := map[string]string{}
	var again int
	a.runWPCron(func(host, uri string, https bool, _ time.Duration) (int, string, error) {
		got[host] = uri
		again += a.runWPCron(askSite) // a second round at the same time does nothing
		return 200, "", nil
	})
	if got["one.com"] != "/wp-cron.php?doing_wp_cron" || got["folder.com"] != "/blog/wp-cron.php?doing_wp_cron" || got["plain.com"] != "" || again != 0 {
		t.Error(got, again)
	}
}

func TestTheCacheIsFilledAgain(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com", Cache: true})
	site, _ := a.findSite("one.com")
	front := `<a class="x" href="https://one.com/about/">A</a> <a href='/news/'>N</a> <a href="/about/">again</a>
<a href="https://other.com/x/">no</a> <a href="/cart/">no</a> <a href="/file.pdf">no</a> <a href="mailto:a@one.com">no</a>
<a href="/?s=x">no</a> <a href="http://www.one.com/shop/">S</a> <a href="#top">no</a> <a href="/wp-login.php">no</a>`
	got := a.fillPages(site, nil, func(u string) string {
		if u == "https://one.com/" {
			return front
		}
		return `<a href="/deeper/">not followed</a>`
	}, func() bool { return true })
	if s := strings.Join(got, " "); s != "/ /about/ /news/ /shop/" {
		t.Error(s)
	}
	n := 0
	got = a.fillPages(site, nil, func(string) string { return front }, func() bool { n++; return n < 3 })
	if len(got) != 2 {
		t.Error("an older round goes on:", got)
	}
	many := ""
	for i := 0; i < 100; i++ {
		many += `<a href="/p` + itoa(i) + `">`
	}
	if l := pageLinks(many, "one.com", nil); len(l) != fillPages {
		t.Error(len(l))
	}
}
