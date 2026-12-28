package panel

import (
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// On Rocky Linux the pool in use was deleted too, and the website broke when the
// server started again.
func TestDropPoolsKeepsTheOneInUse(t *testing.T) {
	here, root, run := distro.Here, tuneRoot, tuneRun
	t.Cleanup(func() { distro.Here, tuneRoot, tuneRun = here, root, run })
	for _, s := range []distro.System{distro.Debian, distro.RHEL} {
		distro.Here, tuneRoot = s, t.TempDir()
		calls := []string{}
		tuneRun = func(name string, args ...string) (string, error) {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return "", nil
		}
		file := func(v, domain string) string { return onServer(poolPath(v, domain)) }
		for _, v := range []string{"8.2", "8.4"} {
			put(t, file(v, "one.com"), "x")
			put(t, file(v, "two.com"), "x")
		}
		a := &App{}
		a.dropPools("one.com", "8.4")
		if !system.FileExists(file("8.4", "one.com")) || system.FileExists(file("8.2", "one.com")) || !system.FileExists(file("8.2", "two.com")) {
			t.Errorf("%s: the wrong files are gone", s.Family)
		}
		if want := "systemctl reload-or-restart " + s.PHPUnit("8.2"); len(calls) != 1 || calls[0] != want {
			t.Errorf("%s: %q", s.Family, calls)
		}
		a.dropPools("one.com", "")
		if system.FileExists(file("8.4", "one.com")) || !system.FileExists(file("8.4", "two.com")) {
			t.Errorf("%s: after the website is deleted", s.Family)
		}
	}
}

func TestWebsitesKeepWhatTheyRunOn(t *testing.T) {
	a, _, _, _ := sickServer(t)
	addTestSite(t, a, SiteMeta{Domain: "one.com", PHPVersion: "8.4"})
	addTestSite(t, a, SiteMeta{Domain: "two.com", PHPVersion: "8.3"})
	if err := a.setSiteBackend("two.com", "apache"); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"php84": "one.com", "php83": "two.com", "php82": "", "apache": "two.com", "redis": ""} {
		if got := strings.Join(a.sitesOn(id), " "); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}
