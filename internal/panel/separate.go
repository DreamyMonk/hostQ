package panel

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/tuner"
)

// By default every website runs as www-data, so one hacked website can read the
// files of the others. A separated website has a Linux user and a PHP pool of its
// own, and a top folder that only that user and Nginx can open.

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
	for path, text := range map[string]string{"/etc/tmpfiles.d/00-hostq-php.conf": phpRunFolder, "/etc/tmpfiles.d/hostq-php-temp.conf": siteTempsClean} {
		if old, _ := os.ReadFile(path); string(old) != text {
			_ = os.MkdirAll(filepath.Dir(path), 0755)
			if err := system.WriteFileAtomic(path, []byte(text), 0644); err != nil {
				log.Printf("the folders of PHP: %v", err)
				return
			}
		}
	}
	if err := os.Lchown("/run/php", 0, 0); err != nil {
		log.Printf("the folder of PHP's sockets: %v", err)
	}
}

func poolPath(phpVersion, domain string) string {
	return filepath.Join(distro.Here.PHPPools(phpVersion), "hostq-"+domain+".conf")
}

// poolWorkers is how many visitors PHP answers at once for one separated website.
// Each website has its own limit, so that none can take the place of another.
func poolWorkers(memMB int) int {
	if memMB <= 0 {
		return 5
	}
	return system.Min(system.Max(memMB/450, 2), 5)
}

// ownWorkers is that for all of them together.
func (a *App) ownWorkers(memMB int) int {
	n := 0
	for _, m := range a.listSiteMeta() {
		if m.User != "" {
			n += poolWorkers(memMB)
		}
	}
	return n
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
listen.owner = %s
listen.group = %s
listen.mode = 0660
pm = ondemand
pm.max_children = %d
pm.process_idle_timeout = 10s
pm.max_requests = 500
; Compiled PHP is kept in memory that all websites share. This makes PHP check
; that the website may read a file before it uses the stored copy.
php_admin_value[opcache.validate_permission] = 1
`, domain, user, user, user, phpSocket(phpVersion, user), distro.Here.WebUser, distro.Here.WebUser, workers)
	for _, name := range extensions {
		if phpExtRe.MatchString(name) {
			conf += "php_admin_value[extension] = " + name + ".so\n"
		}
	}
	return conf
}

// ownMemoryLine: clearing the memory with compiled PHP would slow down every website, and
// its list has the names of all their files. PHP answers false, and changed files are
// noticed within two seconds anyway.
const ownMemoryLine = "php_admin_value[opcache.restrict_api] = /var/lib/hostq\n"

var staleRe = regexp.MustCompile(`(?mi)^[ \t]*opcache\.validate_timestamps[ \t]*=[ \t]*"?(?:0|off|no|false)\b`)

// seesNewFiles is false where the operator turned that off. Websites then have to clear
// the memory themselves after each change.
func seesNewFiles(v string) bool {
	for _, path := range append(globServer(distro.Here.PHPSettings(v)+"/*.ini"), onServer(distro.Here.PHPMainConfig(v))) {
		if data, _ := os.ReadFile(path); staleRe.Match(data) {
			return false
		}
	}
	return true
}

// poolFor adds the protections of a website to its pool.
func (a *App) poolFor(m SiteMeta) string {
	conf := poolConf(m.Domain, m.PHPVersion, m.User, poolWorkers(serverMemMB()), a.loadedExtensions(m)...)
	if run := m.phpUser(); run != m.User {
		conf = strings.Replace(conf, "\nuser = "+m.User+"\ngroup = "+m.User+"\n", "\nuser = "+run+"\ngroup = "+run+"\n", 1)
	}
	if a.siteBackend(m.Domain) == "apache" { // see socketFor
		conf = strings.Replace(conf, "\nlisten.owner = "+distro.Here.WebUser+"\n", "\nlisten.owner = "+m.phpUser()+"\n", 1)
	}
	temp := siteTempOf(m.User)
	conf += "php_admin_value[upload_tmp_dir] = " + temp + "\nphp_admin_value[sys_temp_dir] = " + temp + "\nenv[TMPDIR] = " + temp + "\n"
	if seesNewFiles(m.PHPVersion) {
		conf += ownMemoryLine
	}
	if m.NoPrograms {
		conf += noProgramsLine
	}
	return conf
}

// A website keeps its temporary files in a folder of its own. In /tmp, one website can
// see the files of another, and a big import can fill it for all of them.
const siteTemps = "/var/lib/php/hostq-tmp"

const siteTempsClean = "# hostQ: temporary files of websites that were left behind.\ne " + siteTemps + "/* - - - 10d\n"

func siteTempOf(user string) string { return siteTemps + "/" + user }

// makeSiteTemp makes that folder for the user that PHP runs as, which is another one
// while the code is locked.
func makeSiteTemp(m SiteMeta) error {
	dir := onServer(siteTempOf(m.User))
	if siteuser.RunnerName(dir) == m.phpUser() {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0711); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return err
	}
	siteuser.ChownToRunner(dir, m.phpUser())
	distro.Relabel(onServer(siteTemps), dir)
	return nil
}

var listenOwnerRe = regexp.MustCompile(`(?m)^listen\.owner = .*$`)

// sameButOwner reports whether two pools differ at most in who owns the socket.
func sameButOwner(a, b string) bool {
	return listenOwnerRe.ReplaceAllString(a, "") == listenOwnerRe.ReplaceAllString(b, "")
}

// ensurePool makes sure that a separated website's user and PHP pool exist
// before Nginx is sent there.
func (a *App) ensurePool(m SiteMeta) error {
	if !phpVersionRe.MatchString(m.PHPVersion) {
		return errors.New("the PHP version of the website is not valid")
	}
	if err := a.ensureUser(m); err != nil {
		return err
	}
	return a.writePool(m)
}

// ensureUser makes sure that the user of a website is there, with its folder for
// temporary files.
func (a *App) ensureUser(m SiteMeta) error {
	if m.User != siteuser.Name(m.Domain) {
		return errors.New("the website's own user is not valid")
	}
	if err := siteuser.Add(m.User); err != nil {
		return err
	}
	if _, ok := siteuser.LookupRunner(m.phpUser()); !ok { // lost with an old server
		if err := siteuser.Add(m.phpUser()); err != nil {
			return err
		}
		siteuser.Relock(siteFolder(a.cfg.WebRoot, m.Domain))
	}
	return makeSiteTemp(m)
}

func (a *App) writePool(m SiteMeta) error {
	defer a.socketFor(m)
	sock := phpSocket(m.PHPVersion, m.User)
	path, want := poolPath(m.PHPVersion, m.Domain), a.poolFor(m)
	old, err := os.ReadFile(path)
	if err == nil && string(old) == want && system.PathTaken(sock) {
		return nil
	}
	if err == nil && sameButOwner(string(old), want) && system.PathTaken(sock) {
		// PHP reads this line only when it makes the socket, and socketFor changes the one
		// that is there. A reload would cut off the pages that PHP is making.
		return system.WriteFileAtomic(path, []byte(want), confMode)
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
	unit := distro.Here.PHPUnit(m.PHPVersion)
	if err := testServiceConfig(unit); err != nil {
		undo()
		return err
	}
	if out, err := exec.Command("systemctl", "reload-or-restart", unit).CombinedOutput(); err != nil {
		undo()
		_ = exec.Command("systemctl", "restart", unit).Run()
		return system.CommandError(out, err)
	}
	for until := time.Now().Add(phpReloadWait); !system.PathTaken(sock) && time.Now().Before(until); {
		time.Sleep(100 * time.Millisecond)
	}
	if !system.PathTaken(sock) {
		return errors.New("PHP did not start for this website. Look at: journalctl -u " + unit)
	}
	return nil
}

// refreshPools writes the PHP pools of several websites and makes each PHP version read
// them once. A version that does not accept them keeps the old ones.
func (a *App) refreshPools(metas []SiteMeta) {
	type change struct {
		m   SiteMeta
		old []byte
	}
	todo := map[string][]change{}
	for _, m := range metas {
		if m.User == "" || !m.usesPHP() {
			continue
		}
		path := poolPath(m.PHPVersion, m.Domain)
		old, err := os.ReadFile(path)
		if err != nil || string(old) == a.poolFor(m) || a.ensureUser(m) != nil {
			continue
		}
		if err := system.WriteFileAtomic(path, []byte(a.poolFor(m)), confMode); err != nil {
			log.Printf("%s: PHP settings: %v", m.Domain, err)
			continue
		}
		todo[m.PHPVersion] = append(todo[m.PHPVersion], change{m, old})
	}
	for v, list := range todo {
		unit := distro.Here.PHPUnit(v)
		if err := testServiceConfig(unit); err != nil {
			for _, c := range list {
				_ = system.WriteFileAtomic(poolPath(v, c.m.Domain), c.old, confMode)
			}
			log.Printf("PHP %s keeps the old settings of the websites: %v", v, err)
			continue
		}
		if out, err := exec.Command("systemctl", "reload-or-restart", unit).CombinedOutput(); err != nil {
			log.Printf("PHP %s: %v", v, system.CommandError(out, err))
		}
		for _, c := range list {
			for until := time.Now().Add(phpReloadWait); !system.PathTaken(phpSocket(v, c.m.User)) && time.Now().Before(until); {
				time.Sleep(100 * time.Millisecond)
			}
			a.socketFor(c.m)
		}
	}
}

// dropPools removes a website's PHP pools, except the one of the version named.
func (a *App) dropPools(domain, except string) {
	path := func(v string) string { return onServer(poolPath(v, domain)) }
	for _, v := range installedVersions(path) {
		if v != except && os.Remove(path(v)) == nil {
			_, _ = tuneRun("systemctl", "reload-or-restart", distro.Here.PHPUnit(v))
		}
	}
}

// separateSite gives a website its own user. There is no way back: a website that shares
// its user can be read by the others. The caller holds the configuration lock.
func (a *App) separateSite(site Site) error { return a.giveOwnUser(site, false) }

// giveOwnUser can also keep the website from starting other programs, so that PHP reads
// its settings once and not twice.
func (a *App) giveOwnUser(site Site, noPrograms bool) error {
	m, ok := a.siteMetaOf(site.Domain)
	if !ok {
		return errors.New("the website was not found")
	}
	if m.User != "" {
		return nil
	}
	finished, err := workOnFiles(site.Domain)
	if err != nil {
		return err
	}
	defer finished()
	top := filepath.Join(a.cfg.WebRoot, site.Domain)
	if !strings.HasPrefix(site.Root, top+string(os.PathSeparator)) {
		return fmt.Errorf("the website's files must be in %s first", top)
	}
	for _, other := range a.listSites() {
		if other.Domain != site.Domain && (other.Root == top || strings.HasPrefix(other.Root, top+string(os.PathSeparator))) {
			return fmt.Errorf("%s uses files in the same folder", other.Domain)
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
	m.User, m.NoPrograms = siteuser.Name(site.Domain), m.NoPrograms || noPrograms
	ready := a.ensurePool
	if !m.usesPHP() {
		ready = a.ensureUser
	}
	if err := ready(m); err != nil {
		a.dropPools(site.Domain, "")
		return err
	}
	give := func(name string) error {
		run, ok := siteuser.LookupRunner(name)
		if !ok {
			return siteuser.ErrNoWebUser
		}
		err := siteuser.ChownTree(real, run)
		if err == nil && !run.Own {
			err = os.Chmod(real, 0755)
		}
		return err
	}
	if err = give(m.User); err == nil {
		if err = a.applySite(m, a.hasCert(site.Domain), false); err == nil {
			a.moveCronJobs(site.Domain, distro.Here.WebUser, m.User)
			a.closeSecrets(site.Domain)
			if m.NoPrograms && m.usesPHP() {
				forgetSharedCode(m)
			}
			return nil
		}
	}
	// Put everything back as it was.
	if e := give(distro.Here.WebUser); e != nil {
		return fmt.Errorf("%v. The files could not be given back either: %w", err, e)
	}
	if e := a.applySite(old, a.hasCert(site.Domain), false); e != nil {
		return fmt.Errorf("%v. The old settings did not come back either: %w", err, e)
	}
	a.removeSiteUser(site.Domain)
	return err
}

// removeSiteUser removes a website's PHP pool and user. Nothing may belong to it
// any more: the next user could get the same number.
func (a *App) removeSiteUser(domain string) {
	name := siteuser.Name(domain)
	dropSiteApache(domain)
	dropSiteRedis(domain)
	dropSiteApp(name)
	defer siteuser.Drop(siteuser.ReaderName(domain)) // after the pool that uses it
	if _, ok := siteuser.LookupRunner(name); !ok {
		return
	}
	a.dropPools(domain, "")
	// One task of a user that is gone makes cron ignore the whole file.
	_ = dropCronJobs(func(j CronJob) bool { return j.User == name })
	_ = exec.Command("pkill", "-KILL", "-u", name).Run()
	_ = os.RemoveAll(webHomeOf(name))
	_ = os.RemoveAll(onServer(siteTempOf(name)))
	_ = exec.Command("userdel", name).Run()
}

// moveCronJobs lets a website's scheduled tasks run as its new user.
func (a *App) moveCronJobs(domain, from, to string) {
	if len(a.listCronJobs()) == 0 {
		return
	}
	_ = editCronJobs(func(jobs []CronJob) []CronJob {
		for i := range jobs {
			if jobs[i].User == from && (strings.HasPrefix(from, siteuser.Prefix) || cronJobOf(jobs[i], domain)) {
				jobs[i].User = to
			}
		}
		return jobs
	})
}

// cronUser returns the user a new task runs as: tasks of a separated website run
// as that website's user, not as www-data.
func (a *App) cronUser(job CronJob) string {
	if job.User == distro.Here.WebUser {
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
		top, err := filepath.EvalSymlinks(siteuser.TopFolder(a.cfg.WebRoot, path))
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
	top := siteuser.TopFolder(a.cfg.WebRoot, dir)
	if top == "" || !a.staysInWebRoot(dir) {
		return errors.New("the website folder is outside the web root")
	}
	if !system.PathTaken(top) {
		if err := os.Mkdir(top, 0755); err != nil {
			return err
		}
	}
	if info, err := os.Lstat(top); err == nil && info.IsDir() && siteuser.MadeByRoot(top) {
		siteuser.ChownToWebUser(top) // made just now, or by an older hostQ
	}
	var err error
	if e := siteuser.AsFileOwner(dir, func() { err = mkdirOwned(dir) }); e != nil {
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
	return siteuser.Give(real)
}

// pinFolder opens a folder of a website so that it cannot be swapped for a link
// while the panel works in it. Folders that are missing are created with the
// owner of the one they are in.
func (a *App) pinFolder(dir string) (*siteuser.Dir, error) {
	real, err := a.realPath(dir)
	if err == nil {
		return siteuser.OpenDir(real)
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
	parent.Owner()(p)
	return parent.Child(filepath.Base(dir))
}

// fixModes sets the owner and modes of a website's files. chmod follows links, so
// it runs as the website's user: as root, a site could swap in a link and open a
// file of the server.
func (a *App) fixModes(base, dirMode, fileMode string) error {
	real, err := a.realPath(base)
	if err != nil {
		return err
	}
	if err := siteuser.Give(real); err != nil {
		return err
	}
	for _, args := range [][]string{
		{base, "-type", "d", "-exec", "chmod", dirMode, "{}", ";"},
		{base, "-type", "f", "-exec", "chmod", fileMode, "{}", "+"},
	} {
		cmd := exec.Command("find", append([]string{"-H"}, args...)...)
		cmd.Dir = siteuser.Top(base)
		if !siteuser.AsWebUser(cmd) {
			return siteuser.ErrNoWebUser
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			return system.CommandError(out, err)
		}
	}
	if name := siteuser.RunnerName(base); name != "" && filepath.Clean(base) == siteuser.Top(base) {
		if err := os.Chmod(real, 0750); err != nil { // still closed for other websites
			return err
		}
	}
	siteuser.Relock(base)
	return nil
}
