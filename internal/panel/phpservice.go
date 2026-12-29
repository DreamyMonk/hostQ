package panel

import (
	"log"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// All websites of a PHP version share one service. A new website or a changed setting
// makes it read its settings again, and without this it then ends every page that it is
// making at that moment, also those of other websites: their visitors see error 502.
//
// New visitors wait while PHP finishes, so it must not be long.
const phpFinishes = `; Written by hostQ. When PHP reads its settings again, it first finishes the pages that
; it is making. After 5 seconds it goes on without them.
[global]
process_control_timeout = 5s
`

// phpReloadWait is how long PHP may need to be back after that.
const phpReloadWait = 15 * time.Second

var ownFinishRe = regexp.MustCompile(`(?m)^[ \t]*process_control_timeout[ \t]*=`)

func phpFinishPath(v string) string { return distro.Here.PHPPools(v) + "/hostq-reload.conf" }

// letPagesFinish gives every PHP version that setting. A value of the operator stays.
func letPagesFinish() {
	for _, v := range fpmVersions() {
		path := phpFinishPath(v)
		if readServer(path) == phpFinishes || ownFinish(v) {
			continue
		}
		if err := system.WriteFileAtomic(onServer(path), []byte(phpFinishes), 0644); err != nil {
			log.Printf("PHP %s: %v", v, err)
			continue
		}
		unit := distro.Here.PHPUnit(v)
		err := testServiceConfig(unit)
		if err == nil && unitActive(unit) {
			_, err = tuneRun("systemctl", "reload", unit)
		}
		if err != nil {
			_ = os.Remove(onServer(path))
			log.Printf("PHP %s does not wait for open pages when its settings change: %v", v, err)
		}
	}
}

// forgetSharedCode empties PHP's memory with compiled files, after a website moved from
// the shared PHP to its own. PHP 8.4 and 8.5 call functions there by their place in a
// list, and that list is shorter where functions are switched off (noProgramsLine). A
// file that the shared PHP compiled in the moment before then calls wrong functions, until
// PHP reads its settings again: https://github.com/php/php-src/issues/24661
func forgetSharedCode(m SiteMeta) {
	if found, _ := filepath.Glob(filepath.Join(m.Root, "*.php")); len(found) == 0 {
		return // nothing that the shared PHP could have compiled
	}
	time.Sleep(nginxLetsGo)
	unit := distro.Here.PHPUnit(m.PHPVersion)
	if out, err := tuneRun("systemctl", "reload-or-restart", unit); err != nil {
		log.Printf("%s: PHP keeps what it compiled before: %v", m.Domain, system.CommandError([]byte(out), err))
		return
	}
	for until := time.Now().Add(phpReloadWait); !system.PathTaken(phpSocket(m.PHPVersion, m.User)) && time.Now().Before(until); {
		time.Sleep(100 * time.Millisecond)
	}
}

// nginxLetsGo is how long the old processes of Nginx may still take visitors after it
// read its settings again. They send them to the shared PHP.
var nginxLetsGo = 500 * time.Millisecond

// ownFinish reports whether the operator chose a time.
func ownFinish(v string) bool {
	pools := distro.Here.PHPPools(v)
	for _, path := range append(globServer(pools+"/*.conf"), onServer(filepath.Dir(pools)+"/php-fpm.conf")) {
		if data, _ := os.ReadFile(path); filepath.Base(path) != "hostq-reload.conf" && ownFinishRe.Match(data) {
			return true
		}
	}
	return false
}

// phpCarriesOn: systemd ends a service when the system ends one of its processes for
// using too much memory. For PHP that is every website of the version, because of one
// heavy page. The tuner writes this too, but not every server is tuned.
func phpCarriesOn() {
	changed := false
	for _, v := range fpmVersions() {
		_, _, tuned := phpTuneFiles(v)
		path := filepath.ToSlash(filepath.Dir(tuned)) + "/10-hostq-memory.conf"
		if readServer(path) == phpMemoryConf {
			continue
		}
		err := os.MkdirAll(filepath.Dir(onServer(path)), 0755)
		if err == nil {
			err = system.WriteFileAtomic(onServer(path), []byte(phpMemoryConf), 0644)
		}
		if err != nil {
			log.Printf("PHP %s: %v", v, err)
			continue
		}
		changed = true
	}
	if changed { // enough: PHP does not have to start again for it
		_, _ = tuneRun("systemctl", "daemon-reload")
	}
}

const phpMemoryConf = "# Written by hostQ. When one page is ended for using too much memory, the others carry on.\n[Service]\nOOMPolicy=continue\n"

// readyRockyPHP gives a PHP version that was just installed the user of Nginx, and its
// socket the name that hostQ expects. scripts/hostq-rhel.sh does the same.
func readyRockyPHP(v string) error {
	pool := distro.Here.PHPPools(v) + "/www.conf"
	old := readServer(pool)
	if !distro.Here.UsesDNF() || old == "" {
		return nil
	}
	const sessions = "; hostQ: the same place on every system\nsession.save_path = \"/var/lib/php/sessions\"\n"
	if err := system.WriteFileAtomic(onServer(distro.Here.PHPSettings(v)+"/90-hostq-sessions.ini"), []byte(sessions), 0644); err != nil {
		return err
	}
	if conf := rockyPool(old, v); conf != old {
		return system.WriteFileAtomic(onServer(pool), []byte(conf), 0644)
	}
	return nil
}

var (
	rockyPoolUserRe   = regexp.MustCompile(`(?m)^(user|group) = apache$`)
	rockyPoolListenRe = regexp.MustCompile(`(?m)^listen = /var/opt/.*$`)
	rockyPoolOffRe    = regexp.MustCompile(`(?m)^(listen\.acl_users|php_value\[session\.save_path\])`)
)

func rockyPool(conf, v string) string {
	conf = rockyPoolUserRe.ReplaceAllString(conf, "${1} = nginx")
	conf = rockyPoolListenRe.ReplaceAllLiteralString(conf, "listen = "+phpSocket(v, "")+"\nlisten.owner = nginx\nlisten.group = nginx\nlisten.mode = 0660")
	return rockyPoolOffRe.ReplaceAllString(conf, ";${1}")
}
