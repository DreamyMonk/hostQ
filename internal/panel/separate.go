package panel

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/tuner"
)

// By default every website runs as www-data, so one hacked website can read the
// files of the others. A separated website has a Linux user and a PHP pool of its
// own, and a top folder that only that user and Nginx can open.

const siteUserPrefix = "hqs-"

var webRootDir = env("WEB_ROOT", "/var/www")

// siteTop returns the folder of the website that path is in, directly in the web
// root, or "" for a path outside.
func siteTop(path string) string { return topFolder(webRootDir, path) }

func topFolder(root, path string) string {
	root = filepath.Clean(root)
	rel, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return ""
	}
	return filepath.Join(root, strings.SplitN(rel, string(os.PathSeparator), 2)[0])
}

func siteUserName(domain string) string {
	sum := sha256.Sum256([]byte(domain))
	return siteUserPrefix + hex.EncodeToString(sum[:])[:12]
}

// phpSocket is where Nginx and Apache reach a website's PHP.
func phpSocket(phpVersion, user string) string {
	if user != "" {
		// One for each PHP version, so that a change of version has no gap.
		return "/run/php/" + user + "-" + phpVersion + ".sock"
	}
	return "/run/php/php" + phpVersion + "-fpm.sock"
}

const phpRunFolder = `# hostQ: the packages give this folder to www-data. A website with that user could
# then put its own socket in the place of another one's.
d /run/php 0755 root root - -
`

// closePHPFolder gives the folder of PHP's sockets to root, now and after a
// restart of the server. PHP makes its sockets there as root.
func closePHPFolder() {
	if os.Geteuid() != 0 || !system.FileExists("/run/php") {
		return
	}
	const path = "/etc/tmpfiles.d/00-hostq-php.conf"
	if old, _ := os.ReadFile(path); string(old) != phpRunFolder {
		_ = os.MkdirAll(filepath.Dir(path), 0755)
		if err := system.WriteFileAtomic(path, []byte(phpRunFolder), 0644); err != nil {
			log.Printf("the folder of PHP's sockets: %v", err)
			return
		}
	}
	if err := os.Lchown("/run/php", 0, 0); err != nil {
		log.Printf("the folder of PHP's sockets: %v", err)
	}
}

func poolPath(phpVersion, domain string) string {
	return filepath.Join("/etc/php", phpVersion, "fpm/pool.d", "hostq-"+domain+".conf")
}

// poolWorkers is how many visitors PHP answers at once for one separated website.
// Each website has its own limit, so that none can take the place of another.
func poolWorkers(memMB int) int {
	if memMB <= 0 {
		return 5
	}
	return system.Min(system.Max(memMB/450, 2), 5)
}

// sharedLimitRe finds the limit that an earlier beta set for all websites
// together. On a small server it left some of them without PHP.
var sharedLimitRe = regexp.MustCompile(`(?m)^\[global\]\nprocess\.max = \d+\n`)

func dropSharedLimit(phpVersion string) {
	pool, _, _ := phpTuneFiles(phpVersion)
	if text := readServer(pool); strings.Contains(text, tuner.Mark) && sharedLimitRe.MatchString(text) {
		if err := system.WriteFileAtomic(onServer(pool), []byte(sharedLimitRe.ReplaceAllString(text, "")), 0644); err != nil {
			log.Printf("shared PHP limit: %v", err)
		}
	}
}

// poolConf starts PHP only when a visitor comes, so that a separated website
// that is idle costs no memory.
func poolConf(domain, phpVersion, user string, workers int, extensions ...string) string {
	conf := fmt.Sprintf(`; hostQ managed: %s runs as its own user.
[%s]
user = %s
group = %s
listen = %s
listen.owner = www-data
listen.group = www-data
listen.mode = 0660
pm = ondemand
pm.max_children = %d
pm.process_idle_timeout = 10s
pm.max_requests = 500
; Compiled PHP is kept in memory that all websites share. This makes PHP check
; that the website may read a file before it uses the stored copy.
php_admin_value[opcache.validate_permission] = 1
`, domain, user, user, user, phpSocket(phpVersion, user), workers)
	for _, name := range extensions {
		if phpExtRe.MatchString(name) {
			conf += "php_admin_value[extension] = " + name + ".so\n"
		}
	}
	return conf
}

// poolFor adds the protections of a website to its pool.
func (a *App) poolFor(m SiteMeta) string {
	conf := poolConf(m.Domain, m.PHPVersion, m.User, poolWorkers(serverMemMB()), a.loadedExtensions(m)...)
	if run := m.phpUser(); run != m.User {
		conf = strings.Replace(conf, "\nuser = "+m.User+"\ngroup = "+m.User+"\n", "\nuser = "+run+"\ngroup = "+run+"\n", 1)
	}
	if m.NoPrograms {
		conf += noProgramsLine
	}
	return conf
}

// ensurePool makes sure that a separated website's user and PHP pool exist
// before Nginx is sent there.
func (a *App) ensurePool(m SiteMeta) error {
	if m.User != siteUserName(m.Domain) || !phpVersionRe.MatchString(m.PHPVersion) {
		return errors.New("the website's own user is not valid")
	}
	if err := addSystemUser(m.User); err != nil {
		return err
	}
	if _, ok := lookupRunner(m.phpUser()); !ok { // lost with an old server
		if err := addSystemUser(m.phpUser()); err != nil {
			return err
		}
		relock(siteFolder(a.cfg.WebRoot, m.Domain))
	}
	sock := phpSocket(m.PHPVersion, m.User)
	path, want := poolPath(m.PHPVersion, m.Domain), a.poolFor(m)
	old, err := os.ReadFile(path)
	if err == nil && string(old) == want && system.PathTaken(sock) {
		return nil
	}
	if !system.FileExists(filepath.Dir(path)) {
		return fmt.Errorf("PHP %s is not installed", m.PHPVersion)
	}
	if err := system.WriteFileAtomic(path, []byte(want), confMode); err != nil {
		return err
	}
	// A pool that worked before comes back when the new one is refused.
	undo := func() {
		if err == nil {
			_ = system.WriteFileAtomic(path, old, confMode)
		} else {
			_ = os.Remove(path)
		}
	}
	dropSharedLimit(m.PHPVersion)
	unit := "php" + m.PHPVersion + "-fpm"
	if err := testServiceConfig(unit); err != nil {
		undo()
		return err
	}
	if out, err := exec.Command("systemctl", "reload-or-restart", unit).CombinedOutput(); err != nil {
		undo()
		_ = exec.Command("systemctl", "restart", unit).Run()
		return system.CommandError(out, err)
	}
	for i := 0; i < 50 && !system.PathTaken(sock); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if !system.PathTaken(sock) {
		return errors.New("PHP did not start for this website. Look at: journalctl -u " + unit)
	}
	return nil
}

// dropPools removes a website's PHP pools, except the one of the version named.
func (a *App) dropPools(domain, except string) {
	found, _ := filepath.Glob(poolPath("*", domain))
	for _, p := range found {
		version := filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(p))))
		if version == except {
			continue
		}
		if os.Remove(p) == nil {
			_ = exec.Command("systemctl", "reload-or-restart", "php"+version+"-fpm").Run()
		}
	}
}

// separateSite gives a website its own user (on) or makes it use www-data again.
// The caller holds the configuration lock.
func (a *App) separateSite(site Site, on bool) error {
	m, ok := a.siteMetaOf(site.Domain)
	if !ok {
		return errors.New("the website was not found")
	}
	if on == (m.User != "") {
		return nil
	}
	if !on && m.Locked {
		return errors.New("unlock the code of this website first")
	}
	if !on && len(a.fileUsers(site.Domain)) > 0 {
		return errors.New("delete the SFTP logins of this website first")
	}
	if !on && hasSiteRedis(site.Domain) {
		return errors.New("turn off Redis on the page Caching of this website first")
	}
	top := filepath.Join(a.cfg.WebRoot, site.Domain)
	if on {
		if !strings.HasPrefix(site.Root, top+string(os.PathSeparator)) {
			return fmt.Errorf("the website's files must be in %s first", top)
		}
		for _, other := range a.listSites() {
			if other.Domain != site.Domain && (other.Root == top || strings.HasPrefix(other.Root, top+string(os.PathSeparator))) {
				return fmt.Errorf("%s uses files in the same folder", other.Domain)
			}
		}
	}
	real, err := filepath.EvalSymlinks(top)
	if err != nil {
		return err
	}
	if !a.staysInWebRoot(top) {
		return errors.New("the website folder is outside the web root")
	}
	old := m
	if m.User, m.NoPrograms = "", false; on {
		m.User = siteUserName(site.Domain)
		if err := a.ensurePool(m); err != nil {
			a.dropPools(site.Domain, "")
			return err
		}
	}
	give := func(name string) error {
		run, ok := lookupRunner(name)
		if !ok {
			return errNoWebUser
		}
		err := chownTree(real, run)
		if err == nil && !run.Own {
			err = os.Chmod(real, 0755)
		}
		return err
	}
	names := map[bool]string{true: siteUserName(site.Domain), false: "www-data"}
	if err = give(names[on]); err == nil {
		if err = a.applySite(m, a.hasCert(site.Domain), false); err == nil {
			a.moveCronJobs(site.Domain, names[!on], names[on])
			a.closeSecrets(site.Domain)
			if !on {
				a.removeSiteUser(site.Domain)
			}
			return nil
		}
	}
	// Put everything back as it was.
	if e := give(names[!on]); e != nil {
		return fmt.Errorf("%v. The files could not be given back either: %w", err, e)
	}
	if e := a.applySite(old, a.hasCert(site.Domain), false); e != nil {
		return fmt.Errorf("%v. The old settings did not come back either: %w", err, e)
	}
	if on {
		a.removeSiteUser(site.Domain)
	}
	return err
}

// removeSiteUser removes a website's PHP pool and user. Nothing may belong to it
// any more: the next user could get the same number.
func (a *App) removeSiteUser(domain string) {
	name := siteUserName(domain)
	dropSiteRedis(domain)
	defer dropSystemUser(readerName(domain)) // after the pool that uses it
	if _, ok := lookupRunner(name); !ok {
		return
	}
	a.dropPools(domain, "")
	// One task of a user that is gone makes cron ignore the whole file.
	_ = dropCronJobs(func(j CronJob) bool { return j.User == name })
	_ = exec.Command("pkill", "-KILL", "-u", name).Run()
	_ = os.RemoveAll(webHomeOf(name))
	_ = exec.Command("userdel", name).Run()
}

// moveCronJobs lets a website's scheduled tasks run as its new user.
func (a *App) moveCronJobs(domain, from, to string) {
	if len(a.listCronJobs()) == 0 {
		return
	}
	_ = editCronJobs(func(jobs []CronJob) []CronJob {
		for i := range jobs {
			if jobs[i].User == from && (strings.HasPrefix(from, siteUserPrefix) || cronJobOf(jobs[i], domain)) {
				jobs[i].User = to
			}
		}
		return jobs
	})
}

// cronUser returns the user a new task runs as: tasks of a separated website run
// as that website's user, not as www-data.
func (a *App) cronUser(job CronJob) string {
	if job.User == "www-data" {
		for _, m := range a.listSiteMeta() {
			if m.User != "" && cronJobOf(job, m.Domain) {
				return m.User
			}
		}
	}
	return job.User
}

// realPath resolves the links in a path that a website could have changed, and
// refuses one that then leaves the website: the panel works there with root
// rights, and the next folder belongs to somebody else.
func (a *App) realPath(path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if a.inWebRoot(path) {
		// The top folder itself can be a link of the operator, to another disk.
		top, err := filepath.EvalSymlinks(topFolder(a.cfg.WebRoot, path))
		if err != nil {
			return "", err
		}
		if !a.staysInWebRoot(real) || real != top && !strings.HasPrefix(real, top+string(os.PathSeparator)) {
			return "", errors.New("a link in the website leads out of its folder")
		}
	}
	return real, nil
}

// makeSiteFolder creates a website's folder and gives it to the website.
func (a *App) makeSiteFolder(dir string) error {
	top := topFolder(a.cfg.WebRoot, dir)
	if top == "" || !a.staysInWebRoot(dir) {
		return errors.New("the website folder is outside the web root")
	}
	if !system.PathTaken(top) {
		if err := os.Mkdir(top, 0755); err != nil {
			return err
		}
	}
	if info, err := os.Lstat(top); err == nil && info.IsDir() && madeByRoot(top) {
		chownToWebUser(top) // made just now, or by an older hostQ
	}
	var err error
	if e := asFileOwner(dir, func() { err = mkdirOwned(dir) }); e != nil {
		return e
	}
	return err
}

// ownSiteFolder creates a website's folder if needed and makes everything in it
// belong to the website.
func (a *App) ownSiteFolder(dir string) error {
	if err := a.makeSiteFolder(dir); err != nil {
		return err
	}
	real, err := a.realPath(dir)
	if err != nil {
		return err
	}
	return giveToSite(real)
}

// pinFolder opens a folder of a website so that it cannot be swapped for a link
// while the panel works in it. Folders that are missing are created with the
// owner of the one they are in.
func (a *App) pinFolder(dir string) (*safeDir, error) {
	real, err := a.realPath(dir)
	if err == nil {
		return openSafeDir(real)
	}
	if !os.IsNotExist(err) || system.PathTaken(dir) || filepath.Dir(dir) == dir {
		return nil, err
	}
	parent, err := a.pinFolder(filepath.Dir(dir))
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	p := filepath.Join(parent.Path, filepath.Base(dir))
	if err := os.Mkdir(p, 0755); err != nil && !os.IsExist(err) {
		return nil, err
	}
	parent.owner()(p)
	return parent.Child(filepath.Base(dir))
}

// owner gives another path the owner of this folder.
func (d *safeDir) owner() func(string) { return ownerOf(d.Path + "/.") }

// fixModes sets the owner and modes of a website's files. chmod follows links, so
// it runs as the website's user: as root, a site could swap in a link and open a
// file of the server.
func (a *App) fixModes(base, dirMode, fileMode string) error {
	real, err := a.realPath(base)
	if err != nil {
		return err
	}
	if err := giveToSite(real); err != nil {
		return err
	}
	for _, args := range [][]string{
		{base, "-type", "d", "-exec", "chmod", dirMode, "{}", ";"},
		{base, "-type", "f", "-exec", "chmod", fileMode, "{}", "+"},
	} {
		cmd := exec.Command("find", append([]string{"-H"}, args...)...)
		cmd.Dir = siteTop(base)
		if !asWebUser(cmd) {
			return errNoWebUser
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			return system.CommandError(out, err)
		}
	}
	if name := runnerName(base); name != "" && filepath.Clean(base) == siteTop(base) {
		if err := os.Chmod(real, 0750); err != nil { // still closed for other websites
			return err
		}
	}
	relock(base)
	return nil
}
