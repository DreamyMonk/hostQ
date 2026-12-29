package panel

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// hostQ switches off a PHP version that no website uses. Home must not call that a fault.
func TestServiceThatIsOffIsNoFault(t *testing.T) {
	run, root := tuneRun, tuneRoot
	t.Cleanup(func() { tuneRun, tuneRoot = run, root })
	a, _, _ := newTestApp(t)
	put(t, filepath.Join(a.cfg.DataDir, "sites", "shop.test.json"), `{"domain":"shop.test","php":"8.4"}`)
	files := map[string]string{"nginx": "disabled", "php8.2-fpm": "disabled", "php8.3-fpm": "enabled", "php8.4-fpm": "disabled", "pure-ftpd": "generated", "redis-server": "disabled"}
	tuneRoot = t.TempDir()
	put(t, siteRedisFile(siteuser.Name("shop.test")), "[Service]\n")
	active := map[string]string{"php8.5-fpm": "failed"}
	tuneRun = func(name string, args ...string) (string, error) {
		if args[0] == "is-enabled" {
			return "Synchronizing state of pure-ftpd.service\ndisabled", nil
		}
		blocks := []string{}
		for _, u := range args[3:] {
			state := active[u]
			if state == "" {
				state = "inactive"
			}
			blocks = append(blocks, "LoadState=loaded\nActiveState="+state+"\nUnitFileState="+files[u])
		}
		return strings.Join(blocks, "\n\n"), nil
	}
	list := []PackageInfo{}
	for _, p := range [][2]string{{"nginx", "nginx"}, {"php82", "php8.2-fpm"}, {"php83", "php8.3-fpm"}, {"php84", "php8.4-fpm"}, {"php85", "php8.5-fpm"}, {"pureftpd", "pure-ftpd"}, {"redis", "redis-server"}} {
		list = append(list, PackageInfo{PackageDef: PackageDef{ID: p[0], Service: p[1]}, Installed: true})
	}
	a.markOff(list)
	for i, want := range []bool{false, true, false, false, false, true, true} {
		if list[i].Off != want {
			t.Errorf("%s: off %v, want %v", list[i].ID, list[i].Off, want)
		}
	}
}

// A reload of PHP ended the pages that it was making, also those of other websites.
func TestPHPFinishesItsPagesBeforeItReloads(t *testing.T) {
	here, root, run := distro.Here, tuneRoot, tuneRun
	t.Cleanup(func() { distro.Here, tuneRoot, tuneRun = here, root, run })
	for _, s := range []distro.System{distro.Debian, distro.RHEL} {
		distro.Here, tuneRoot = s, t.TempDir()
		reloads := []string{}
		tuneRun = func(name string, args ...string) (string, error) {
			if line := strings.Join(args, " "); strings.HasPrefix(line, "reload ") {
				reloads = append(reloads, line)
			}
			return "active", nil
		}
		main := func(v string) string { return strings.TrimSuffix(s.PHPPools(v), "/pool.d") + "/php-fpm.conf" }
		if s.UsesDNF() {
			main = func(v string) string { return strings.TrimSuffix(s.PHPPools(v), "/php-fpm.d") + "/php-fpm.conf" }
		}
		for _, v := range []string{"8.3", "8.4"} {
			put(t, onServer(s.PHPPools(v)+"/www.conf"), "[www]\n")
			put(t, onServer(main(v)), "[global]\n;process_control_timeout = 0\n")
		}
		put(t, onServer(main("8.3")), "[global]\nprocess_control_timeout = 30s\n")
		letPagesFinish()
		letPagesFinish()
		if system.FileExists(onServer(phpFinishPath("8.3"))) {
			t.Error("the time that the operator chose has to stay")
		}
		if readServer(phpFinishPath("8.4")) != phpFinishes {
			t.Errorf("%s: PHP 8.4 did not get the setting", s.Family)
		}
		if len(reloads) != 1 || reloads[0] != "reload "+s.PHPUnit("8.4") {
			t.Errorf("%s: reloads %q, want one of PHP 8.4", s.Family, reloads)
		}
	}
}

// A page that takes too much memory ended PHP for all websites, unless the server was
// tuned.
func TestOneHeavyPageDoesNotStopPHP(t *testing.T) {
	root, run := tuneRoot, tuneRun
	t.Cleanup(func() { tuneRoot, tuneRun = root, run })
	tuneRoot = t.TempDir()
	calls := 0
	tuneRun = func(name string, args ...string) (string, error) {
		if strings.Join(args, " ") != "daemon-reload" {
			t.Errorf("%s %q: PHP must not start again for this", name, args)
		}
		calls++
		return "", nil
	}
	put(t, onServer(distro.Here.PHPPools("8.4")+"/www.conf"), "[www]\n")
	phpCarriesOn()
	phpCarriesOn()
	unit := "/etc/systemd/system/" + distro.Here.PHPUnit("8.4") + ".service.d/10-hostq-memory.conf"
	if readServer(unit) != phpMemoryConf || calls != 1 {
		t.Errorf("%q after %d calls", readServer(unit), calls)
	}
}

func TestPHPThatIsInstalledAgainOnRocky(t *testing.T) {
	here, root := distro.Here, tuneRoot
	t.Cleanup(func() { distro.Here, tuneRoot = here, root })
	distro.Here, tuneRoot = distro.RHEL, t.TempDir()
	pool := distro.Here.PHPPools("8.3") + "/www.conf"
	put(t, onServer(distro.Here.PHPSettings("8.3")+"/20-x.ini"), "")
	put(t, onServer(pool), "[www]\nuser = apache\ngroup = apache\nlisten = /var/opt/remi/php83/run/php-fpm/www.sock\nlisten.acl_users = apache\nphp_value[session.save_path]    = /x\npm = dynamic\n")
	for i := 0; i < 2; i++ {
		if err := readyRockyPHP("8.3"); err != nil {
			t.Fatal(err)
		}
	}
	want := "[www]\nuser = nginx\ngroup = nginx\nlisten = /run/php/php8.3-fpm.sock\nlisten.owner = nginx\nlisten.group = nginx\nlisten.mode = 0660\n;listen.acl_users = apache\n;php_value[session.save_path]    = /x\npm = dynamic\n"
	if got := readServer(pool); got != want {
		t.Errorf("%s", got)
	}
	if phpOfPackage("php83") != "8.3" || phpOfPackage("phpmyadmin") != "" || phpOfPackage("redis") != "" {
		t.Error("wrong version of PHP")
	}
}

func TestWebsitesHaveTheirOwnTempFolder(t *testing.T) {
	a := updateTestApp(t)
	root := tuneRoot
	t.Cleanup(func() { tuneRoot = root })
	tuneRoot = t.TempDir()
	m := SiteMeta{Domain: "one.example", PHPVersion: "8.4", User: "hqs-0123456789ab"}
	pool, temp := a.poolFor(m), "/var/lib/php/hostq-tmp/hqs-0123456789ab"
	for _, want := range []string{"[upload_tmp_dir] = " + temp, "[sys_temp_dir] = " + temp, "env[TMPDIR] = " + temp} {
		if !strings.Contains(pool, want+"\n") {
			t.Errorf("no %q in the pool", want)
		}
	}
	if err := makeSiteTemp(m); err != nil || !system.FileExists(onServer(temp)) {
		t.Errorf("the folder was not made: %v", err)
	}
}

// Old processes of Nginx could stay for days, and an attack made more of them.
func TestOldNginxProcessesEnd(t *testing.T) {
	root, run := tuneRoot, tuneRun
	t.Cleanup(func() { tuneRoot, tuneRun = root, run })
	tuneRun = func(string, ...string) (string, error) { return "", nil }
	const path = "/etc/nginx/modules-enabled/98-hostq-shutdown.conf"
	for main, want := range map[string]bool{
		"include /etc/nginx/modules-enabled/*.conf;\nevents {}\n":                              true,
		"worker_shutdown_timeout 5m;\ninclude /etc/nginx/modules-enabled/*.conf;\nevents {}\n": false,
		"events {}\n": false,
	} {
		tuneRoot = t.TempDir()
		put(t, onServer(nginxMainFile), main)
		put(t, onServer("/etc/nginx/modules-enabled/50-other.conf"), "")
		if ensureNginxEnds(); (readServer(path) != "") != want {
			t.Errorf("%q: written %v, want %v", main, !want, want)
		}
	}
}

// PHP 8.4 calls wrong functions in files that another PHP pool compiled.
func TestNewWebsiteForgetsSharedCode(t *testing.T) {
	run, wait := tuneRun, nginxLetsGo
	t.Cleanup(func() { tuneRun, nginxLetsGo = run, wait })
	var ran []string
	tuneRun = func(name string, args ...string) (string, error) {
		ran = append(ran, name+" "+strings.Join(args, " "))
		return "", errors.New("not here")
	}
	nginxLetsGo = 0
	m := SiteMeta{Domain: "one.example", Root: t.TempDir(), PHPVersion: "8.4", User: "x"}
	put(t, filepath.Join(m.Root, "index.html"), "x")
	if forgetSharedCode(m); len(ran) > 0 {
		t.Errorf("an empty website made PHP read its settings again: %v", ran)
	}
	put(t, filepath.Join(m.Root, "index.php"), "<?php")
	if forgetSharedCode(m); len(ran) != 1 || !strings.HasPrefix(ran[0], "systemctl reload-or-restart ") {
		t.Errorf("ran %v", ran)
	}
}
