package panel

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/phpmyadmin"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// phpMyAdmin runs as a Linux user of its own. Before v0.23.0 it was www-data, like
// websites that were never separated, so their code could read its passwords and
// change its stored files.
//
// Nginx is www-data too: a socket that Nginx may open is open to those websites as
// well. So the panel, the only visitor phpMyAdmin has, talks to its PHP itself
// (pmafcgi.go), over a socket that only root can open.
const (
	pmaUser     = "hostq-pma"
	pmaPoolName = "hostq-pma.conf"

	pmaHome    = "/var/lib/hostq-pma"
	pmaOwnConf = pmaConfDDir + "/hostq-user.php"
)

// pmaSecrets are the files with phpMyAdmin's own passwords. The packages give them
// to the group www-data when they make them.
var pmaSecrets = []string{pmaConfigDBPath, "/var/lib/phpmyadmin/blowfish_secret.inc.php", pmaConfDPath}

func pmaPoolPath(version string) string {
	return filepath.Join("/etc/php", version, "fpm/pool.d", pmaPoolName)
}

// pmaPoolConf starts PHP only while somebody uses phpMyAdmin. The folders are the
// ones that Debian and Ubuntu allow it.
func pmaPoolConf() string {
	return `; hostQ managed: phpMyAdmin runs as its own user. Only the panel can reach it.
[hostq-pma]
user = ` + pmaUser + `
group = ` + pmaUser + `
listen = ` + phpmyadmin.Socket + `
listen.owner = root
listen.group = root
listen.mode = 0600
pm = ondemand
pm.max_children = 4
pm.process_idle_timeout = 30s
pm.max_requests = 500
; PHP keeps compiled files in memory that all websites share. A file that a website
; with other settings compiled can fail here, so phpMyAdmin does without.
php_admin_value[opcache.enable] = 0
php_admin_value[open_basedir] = /usr/share/phpmyadmin/:/usr/share/doc/phpmyadmin/:/etc/phpmyadmin/:/var/lib/phpmyadmin/:/usr/share/php/:/usr/share/javascript/:` + pmaHome + `/
php_admin_value[upload_tmp_dir] = ` + pmaHome + `/tmp
php_admin_value[sys_temp_dir] = ` + pmaHome + `/tmp
php_admin_value[session.save_path] = ` + pmaHome + `/sessions
php_admin_value[session.gc_probability] = 1
php_admin_value[session.gc_divisor] = 100
` + noProgramsLine
}

// pmaOwnSettings has a condition, because an older hostQ that is put back runs
// phpMyAdmin as www-data again. It cannot use this folder.
const pmaOwnSettings = "<?php\n// hostQ managed: phpMyAdmin runs as its own user and keeps its files there.\nif (is_writable('" + pmaHome + "/tmp')) {\n    $cfg['TempDir'] = '" + pmaHome + "/tmp';\n}\n"

// pmaVersion picks the PHP version for phpMyAdmin: the best one that is running or
// starts with the server. Without any, the one it had, else one that is installed.
func (a *App) pmaVersion() string {
	had, installed := "", ""
	for _, v := range a.pmaVersions() {
		if !system.FileExists(filepath.Join(phpFPMDir, "php-fpm"+v)) || !system.FileExists(filepath.Dir(pmaPoolPath(v))) {
			continue
		}
		if system.PathTaken(phpSocket(v, "")) {
			return v
		}
		if out, _ := tuneRun("systemctl", "is-enabled", "php"+v+"-fpm"); out == "enabled" {
			return v
		}
		if had == "" && system.FileExists(pmaPoolPath(v)) {
			had = v
		}
		if installed == "" {
			installed = v
		}
	}
	if had != "" {
		return had
	}
	return installed
}

// dropPMAPools takes phpMyAdmin away from every PHP version except the one named.
func dropPMAPools(except string) {
	found, _ := filepath.Glob(pmaPoolPath("*"))
	for _, p := range found {
		v := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(p))))
		if v == except || os.Remove(p) != nil {
			continue
		}
		if unit := "php" + v + "-fpm"; unitActive(unit) {
			_ = exec.Command("systemctl", "reload-or-restart", unit).Run()
		}
	}
}

// ensurePMAPool gives phpMyAdmin its user, its folders and its PHP.
func (a *App) ensurePMAPool() error {
	if !pmaInstalled() {
		dropPMAPools("")
		return errors.New("phpmyadmin package not installed")
	}
	version := a.pmaVersion()
	if version == "" {
		return errors.New("no PHP-FPM found, install PHP first")
	}
	if _, ok := siteuser.LookupRunner(pmaUser); !ok {
		if err := siteuser.Add(pmaUser); err != nil {
			return err
		}
	}
	run, ok := siteuser.LookupRunner(pmaUser)
	if !ok {
		return errors.New("the user " + pmaUser + " was not found")
	}
	// The folder above stays root's, so that nothing in it can be swapped.
	for _, dir := range []string{pmaHome, pmaHome + "/tmp", pmaHome + "/sessions"} {
		if err := os.MkdirAll(dir, 0750); err != nil {
			return err
		}
		owner, mode := run.UID, os.FileMode(0700)
		if dir == pmaHome {
			owner, mode = 0, 0750
		}
		if err := os.Lchown(dir, owner, run.GID); err != nil {
			return err
		}
		if err := os.Chmod(dir, mode); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(pmaConfDDir, 0755); err != nil {
		return err
	}
	if old, _ := os.ReadFile(pmaOwnConf); string(old) != pmaOwnSettings {
		if err := system.WriteFileAtomic(pmaOwnConf, []byte(pmaOwnSettings), 0644); err != nil {
			return err
		}
	}
	if err := startPHP(version); err != nil {
		return err
	}
	path, want, unit := pmaPoolPath(version), pmaPoolConf(), "php"+version+"-fpm"
	old, err := os.ReadFile(path)
	if err != nil || string(old) != want || !system.PathTaken(phpmyadmin.Socket) {
		dropPMAPools(version) // two versions cannot have the same socket
		had := err == nil
		if err := system.WriteFileAtomic(path, []byte(want), confMode); err != nil {
			return err
		}
		undo := func() {
			if had {
				_ = system.WriteFileAtomic(path, old, confMode)
			} else {
				_ = os.Remove(path)
			}
		}
		if err := testServiceConfig(unit); err != nil {
			undo()
			return err
		}
		if out, err := exec.Command("systemctl", "reload-or-restart", unit).CombinedOutput(); err != nil {
			undo()
			_ = exec.Command("systemctl", "restart", unit).Run()
			return system.CommandError(out, err)
		}
		for i := 0; i < 50 && !system.PathTaken(phpmyadmin.Socket); i++ {
			time.Sleep(100 * time.Millisecond)
		}
		if !system.PathTaken(phpmyadmin.Socket) {
			return fmt.Errorf("PHP did not start for phpMyAdmin. Look at: journalctl -u %s", unit)
		}
		a.audit("pma.user", "success", "phpMyAdmin runs as "+pmaUser+" with PHP "+version)
	}
	dropPMAPools(version)
	return closePMASecrets()
}

// closePMASecrets lets only phpMyAdmin itself read its passwords.
func closePMASecrets() error {
	run, ok := siteuser.LookupRunner(pmaUser)
	if !ok {
		return nil
	}
	for _, p := range pmaSecrets {
		if info, err := os.Lstat(p); err != nil || !info.Mode().IsRegular() || siteuser.GroupOf(info) == run.GID && info.Mode().Perm() == 0640 {
			continue
		}
		if err := os.Lchown(p, 0, run.GID); err != nil {
			return err
		}
		if err := os.Chmod(p, 0640); err != nil {
			return err
		}
	}
	return nil
}

var pmaSetup struct {
	sync.Mutex
	tried time.Time
}

// readyPMA repairs phpMyAdmin when somebody opens it: it can be installed after the
// panel started, lose its PHP version, or get its files' rights reset by an update.
func (a *App) readyPMA() {
	if system.PathTaken(phpmyadmin.Socket) {
		if err := closePMASecrets(); err != nil {
			log.Printf("phpMyAdmin's passwords: %v", err)
		}
		return
	}
	pmaSetup.Lock()
	defer pmaSetup.Unlock()
	if system.PathTaken(phpmyadmin.Socket) || time.Since(pmaSetup.tried) < 10*time.Second {
		return
	}
	if err := a.ensurePMADefaultVhost(); err != nil && pmaInstalled() {
		log.Printf("phpMyAdmin is not ready: %v", err)
	}
	pmaSetup.tried = time.Now()
}

// pmaSnippet is what is left of the time when Nginx served phpMyAdmin. Websites and
// settings that somebody made by hand may still name the file.
const pmaSnippet = `# hostQ: phpMyAdmin is only in the panel, at /phpmyadmin/ on the panel's address.
# The panel serves it itself. Nginx has nothing to do with it any more.
`

func writePMASnippet() error {
	const path = "/etc/nginx/snippets/hostq-pma.conf"
	if old, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(old)) == strings.TrimSpace(pmaSnippet) {
		return nil
	}
	_ = os.MkdirAll(filepath.Dir(path), 0755)
	return system.WriteFileAtomic(path, []byte(pmaSnippet), 0644)
}
