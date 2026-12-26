package panel

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/tuner"
)

func TestSeparatedWebsiteUsesItsOwnPHP(t *testing.T) {
	a := updateTestApp(t)
	user := siteUserName("one.example")
	if len(user) > 32 || user == siteUserName("two.example") || !strings.HasPrefix(user, siteUserPrefix) {
		t.Fatalf("bad user name %q", user)
	}
	m := SiteMeta{Domain: "one.example", Root: "/var/www/one.example/htdocs", PHPVersion: "8.3"}
	if conf := a.renderSite(m, false, false); !strings.Contains(conf, "fastcgi_pass unix:/run/php/php8.3-fpm.sock;") {
		t.Error("a normal website uses the shared PHP")
	}
	m.User = user
	sock := "/run/php/" + user + "-8.3.sock"
	if conf := a.renderSite(m, false, false); !strings.Contains(conf, "fastcgi_pass unix:"+sock+";") {
		t.Error("Nginx must use the website's own PHP")
	}
	pool := poolConf(m.Domain, m.PHPVersion, m.User, 3)
	for _, want := range []string{"user = " + user + "\n", "listen = " + sock + "\n", "listen.owner = www-data\n", "listen.mode = 0660\n", "pm = ondemand\n"} {
		if !strings.Contains(pool, want) {
			t.Errorf("no %q in the pool", want)
		}
	}
	m.User = "root"
	if err := a.ensurePool(m); err == nil {
		t.Error("only the website's own user may be used")
	}
}

// On a server with 1 GB, two waiting workers of other websites once used up the
// limit of all, and the next website did not answer for half a minute.
func TestNoWebsiteTakesThePHPOfAnother(t *testing.T) {
	for mem, want := range map[int]int{0: 5, 480: 2, 961: 2, 2000: 4, 8000: 5} {
		if got := poolWorkers(mem); got != want {
			t.Errorf("%d MB: %d workers, want %d", mem, got, want)
		}
	}
	old := tuneRoot
	tuneRoot = t.TempDir()
	defer func() { tuneRoot = old }()
	pool, _, _ := phpTuneFiles("8.4")
	clean := tuner.Make(tuner.Input{MemMB: 961, CPUs: 1}).PHPPoolConf("8.4", false)
	if strings.Contains(clean, "process.max") {
		t.Error("one limit for all websites is back")
	}
	put(t, onServer(pool), strings.Replace(clean, "[www]\n", "[global]\nprocess.max = 2\n[www]\n", 1))
	if dropSharedLimit("8.4"); readServer(pool) != clean {
		t.Errorf("%s", readServer(pool))
	}
	put(t, onServer(pool), "[global]\nprocess.max = 9\n")
	if dropSharedLimit("8.4"); !strings.Contains(readServer(pool), "= 9") {
		t.Error("changed a file of the operator")
	}
}

func TestSiteTop(t *testing.T) {
	old := webRootDir
	webRootDir = filepath.FromSlash("/var/www")
	defer func() { webRootDir = old }()
	for in, want := range map[string]string{
		"/var/www/one.example/htdocs/a": "/var/www/one.example", "/var/www/one.example": "/var/www/one.example",
		"/var/www": "", "/": "", "/var/www2/x": "", "/var/www/../etc": "",
	} {
		if got := siteTop(filepath.FromSlash(in)); got != filepath.FromSlash(want) {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
