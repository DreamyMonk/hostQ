package panel

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/nginxrules"
	"github.com/DreamyMonk/hostQ/internal/oldserver"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// siteCopy brings one website here. It can run again: then it fetches the files that
// changed, and the databases once more.
//
// The old server is not trusted. Files go through the same checks as those of a
// backup, databases are loaded by a user who can open nothing else, and settings are
// only taken when a customer could have made them too.
type siteCopy struct {
	a      *App
	ctx    context.Context
	server oldserver.Server
	from   oldserver.Site
	told   []string
}

func (c *siteCopy) tell(format string, args ...any) {
	c.told = append(c.told, fmt.Sprintf(format, args...))
}

func (c *siteCopy) edit(change func(*MoveSite)) { _ = c.a.editMoveSite(c.from.Domain, change) }

func (c *siteCopy) step(text string) { c.edit(func(s *MoveSite) { s.Step = text }) }

// progress is only kept in memory: it changes all the time.
func (c *siteCopy) progress(done, total int64) {
	c.a.move.mu.Lock()
	defer c.a.move.mu.Unlock()
	if s := c.a.moveState().site(c.from.Domain); s != nil {
		s.Done, s.Total = done, total
	}
}

func webUserOf(m SiteMeta) string {
	if m.User != "" {
		return m.User
	}
	return distro.Here.WebUser
}

func (c *siteCopy) run() error {
	c.told = append(c.told, c.from.Notes...)
	for _, step := range []struct {
		name string
		do   func() error
	}{
		{"Making the website here", c.makeSite},
		{"Starting Redis", c.redis},
		{"Copying files", c.files},
		{"Copying databases", c.databases},
		{"Copying settings", c.settings},
		{"Comparing both websites", c.compare},
	} {
		c.step(step.name)
		if err := step.do(); err != nil {
			return err
		}
		if err := c.ctx.Err(); err != nil {
			return err
		}
	}
	c.edit(func(s *MoveSite) { s.Told = c.told })
	return nil
}

func (c *siteCopy) site() (Site, error) {
	c.a.cache.invalidate("sites")
	site, ok := c.a.findSite(c.from.Domain)
	if !ok {
		return Site{}, errors.New("the website is no longer on this server")
	}
	return site, nil
}

// ---- The website ----------------------------------------------------------------

func (c *siteCopy) makeSite() (err error) {
	a, f := c.a, c.from
	into, okInto := cleanFolder(f.Into)
	docroot, okRoot := cleanDocroot(f.Docroot)
	if !okRoot || !okInto || !path.IsAbs(f.Folder) || into != f.Into {
		return errors.New("its folder has a name that cannot be used here")
	}
	php := f.PHP
	if !phpVersionRe.MatchString(php) || !phpInstalled(php) {
		php = a.newSitePHP()
		if oldPHPRe.MatchString(f.PHP) {
			for _, v := range installedVersions(phpDaemonPath) {
				if phpInstalled(v) {
					php = v // the oldest is the closest one
					break
				}
			}
			c.tell("It had PHP %s, which is too old for hostQ, and runs with PHP %s now. Click through the website: old plugins and programs can fail with it.", f.PHP, php)
		} else if f.PHP != "" {
			c.tell("It had PHP %s, which is not installed here, so it runs with PHP %s. You can install PHP %s on the Services page and then choose it for this website.", system.Shorten(f.PHP, 5), php, system.Shorten(f.PHP, 5))
		}
	}
	if php == "" {
		return errors.New("PHP is not installed on this server. Install it on the Services page first")
	}
	a.withConfigLock(func() {
		a.cache.invalidate("sites")
		m := a.moveNow()
		known := m.site(f.Domain)
		if known == nil {
			err = errors.New("the move has ended")
			return
		}
		if why := a.copyBlocked(*known); why != "" {
			err = errors.New(why)
			return
		}
		if _, here := a.findSite(f.Domain); here {
			return
		}
		// From here on it is ours, also when something goes wrong halfway.
		c.edit(func(s *MoveSite) { s.Ours, s.Set = true, false })
		root := filepath.Join(a.cfg.WebRoot, f.Domain, filepath.FromSlash(docroot))
		if err = a.makeSiteFolder(root); err != nil {
			return
		}
		if err = a.writeNginxSite(f.Domain, root, false, php); err != nil {
			return
		}
		if warning := a.separateNew(f.Domain); warning != "" {
			c.tell("%s", strings.TrimSpace(warning))
		}
	})
	return err
}

// oldPHPRe are the versions before those that hostQ has.
var oldPHPRe = regexp.MustCompile(`^([4-7]\.\d|8\.[01])$`)

// redis comes before the files: WordPress would find nothing where they say it is.
func (c *siteCopy) redis() error {
	if !c.from.Settings.Redis || hasSiteRedis(c.from.Domain) {
		return nil
	}
	site, err := c.site()
	if err != nil {
		return err
	}
	c.a.withConfigLock(func() { _, err = c.a.setSiteRedis(site, true) })
	if err != nil {
		c.tell("Redis is off for it: %s. WordPress works without it. Another app needs it in its settings.", system.Shorten(strings.TrimSuffix(err.Error(), "."), 200))
	}
	return nil
}

func cleanFolder(folder string) (string, bool) {
	if folder == "" {
		return "", true
	}
	return cleanDocroot(folder)
}

// ---- Files ------------------------------------------------------------------------

func (c *siteCopy) base() string {
	return filepath.Join(c.a.cfg.WebRoot, c.from.Domain, filepath.FromSlash(c.from.Into))
}

// wanted goes through the list of the old server, and writes down which files are
// missing here or are different. Links are kept for the end, so that no file is
// written through one.
type wanted struct {
	names *os.File
	count int
	bytes int64
	links map[string]string
	first string // one of the files, for a message
}

func (c *siteCopy) compareFiles(missingOnly bool) (w wanted, err error) {
	w.links = map[string]string{}
	if w.names, err = os.CreateTemp("", "hostq-move-*"); err != nil {
		return w, err
	}
	_ = os.Remove(w.names.Name()) // it stays until it is closed
	out := bufio.NewWriter(w.names)
	base := c.base()
	err = c.server.List(c.ctx, c.from.Folder, c.from.Only, c.from.Skip, func(e oldserver.Entry) error {
		rel, ok := restorePath("files/" + e.Name)
		if !ok {
			return fmt.Errorf("unsafe file name: %q", system.Shorten(e.Name, 100))
		}
		if strings.HasPrefix(rel+"/", webpFolder+"/") || strings.Contains("/"+rel+"/", "/"+webpFolder+"/") {
			return nil // hostQ makes these again
		}
		here := filepath.Join(base, filepath.FromSlash(rel))
		info, statErr := os.Lstat(here)
		switch e.Kind {
		case "d":
			if statErr == nil && info.IsDir() {
				return nil
			}
			dir, err := c.a.pinFolder(here)
			if err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			defer dir.Close()
			return dir.Chmod(movedMode(e.Mode) | 0700)
		case "l":
			if len(w.links) >= 100000 {
				return errors.New("the website has too many links")
			}
			w.links[rel] = e.Link
		case "f":
			same := statErr == nil && info.Mode().IsRegular() && (missingOnly || info.Size() == e.Size && info.ModTime().Unix() == e.Time)
			if same {
				return nil
			}
			w.count++
			w.bytes += e.Size
			if w.first == "" {
				w.first = rel
			}
			_, err := out.WriteString(e.Name + "\x00")
			return err
		}
		return nil
	})
	if err == nil {
		err = out.Flush()
	}
	if err == nil {
		_, err = w.names.Seek(0, io.SeekStart)
	}
	if err != nil {
		w.names.Close()
	}
	return w, err
}

// movedMode keeps the rights of a file. Where the web server could read it through
// its group, it needs the right for others here, because the group is another one.
func movedMode(old os.FileMode) os.FileMode {
	old = old.Perm() &^ 0002
	return old | old&0050>>3 | 0400
}

type countReader struct {
	io.Reader
	add func(int)
}

func (r countReader) Read(b []byte) (int, error) {
	n, err := r.Reader.Read(b)
	r.add(n)
	return n, err
}

func (c *siteCopy) files() error {
	site, err := c.site()
	if err != nil {
		return err
	}
	defer siteuser.Relock(site.Root)
	var links map[string]string
	var done int64
	refused := ""
	for pass := 1; pass <= 3; pass++ {
		w, err := c.compareFiles(pass == 3)
		if err != nil {
			return err
		}
		if w.count == 0 || pass == 3 {
			w.names.Close()
			if w.count > 0 {
				return fmt.Errorf("%d files could not be copied, for example %s. %s", w.count, system.Shorten(w.first, 100), refused)
			}
			links = w.links
			break
		}
		total, last := done+w.bytes, time.Time{}
		c.progress(done, total)
		err = c.server.Fetch(c.ctx, c.from.Folder, w.names, func(h *tar.Header, r io.Reader) error {
			rel, ok := restorePath("files/" + strings.TrimPrefix(h.Name, "./"))
			if !ok {
				return fmt.Errorf("unsafe file name: %q", system.Shorten(h.Name, 100))
			}
			if h.Typeflag != tar.TypeReg {
				return nil
			}
			in := countReader{r, func(n int) {
				if done += int64(n); time.Since(last) > 300*time.Millisecond {
					last = time.Now()
					c.progress(done, system.Max(total, done))
				}
			}}
			err := c.a.putEntry(in, filepath.Join(c.base(), filepath.FromSlash(rel)), false, movedMode(h.FileInfo().Mode()), h.ModTime)
			if errors.Is(err, syscall.ENOSPC) {
				return errors.New("the disk of this server is full")
			}
			if errors.Is(err, io.ErrUnexpectedEOF) || c.ctx.Err() != nil {
				return errors.New("the copy broke off")
			}
			if err != nil { // the others can still come
				refused = system.Shorten(err.Error(), 200)
			}
			return nil
		})
		w.names.Close()
		if err != nil {
			return err
		}
		c.progress(done, system.Max(total, done))
	}
	return c.links(links)
}

func (c *siteCopy) links(links map[string]string) error {
	left := 0
	for rel, to := range links {
		where := filepath.Join(c.base(), filepath.FromSlash(rel))
		if in, ok := c.from.Inside(to); ok { // the folder has another place here
			to = filepath.ToSlash(c.base()) + in
		}
		if now, err := os.Readlink(where); err == nil && filepath.ToSlash(now) == to {
			continue
		}
		if err := c.a.putEntry(strings.NewReader(to), where, true, 0, time.Time{}); err != nil {
			left++
		}
	}
	if left > 0 {
		c.tell("Left out, because it leads out of the website: %s.", certs.Plural(left, "link"))
	}
	return nil
}

// ---- Databases ----------------------------------------------------------------------

// dbChange is what settings files have to say otherwise here.
type dbChange struct{ OldDB, DB, OldUser, User, Password string }

func (c *siteCopy) databases() error {
	a, f := c.a, c.from
	if len(f.Databases) == 0 {
		return nil
	}
	site, err := c.site()
	if err != nil {
		return err
	}
	here, err := databaseNames()
	if err != nil {
		return fmt.Errorf("the database server of this server did not answer: %w", err)
	}
	m := a.moveNow()
	names := map[string]string{}
	if known := m.site(f.Domain); known != nil {
		for k, v := range known.Names {
			names[k] = v
		}
	}
	for i, old := range f.Databases {
		c.step(fmt.Sprintf("Copying database %d of %d", i+1, len(f.Databases)))
		db := names[old.Name]
		if db == "" || !dbNameRe.MatchString(db) || !system.Has(here, db) {
			if db = old.Name; !dbNameRe.MatchString(db) || takenName(db, here) {
				db = freeDBName(dbPrefixForSite(f.Domain), here)
			}
			if _, err := runSQL(createDBSQL(db)); err != nil {
				return err
			}
			here = append(here, db)
			names[old.Name] = db
			c.edit(func(s *MoveSite) {
				if s.Names == nil {
					s.Names = map[string]string{}
				}
				s.Names[old.Name] = db
			})
		}
		if err := a.attachDBToSite(f.Domain, db); err != nil {
			return err
		}
		changes, err := c.database(site, old, db)
		if err != nil {
			return fmt.Errorf("the database %s was not copied: %w", system.Shorten(old.Name, 64), err)
		}
		for _, ch := range changes {
			if err := c.useDatabase(site, ch); err != nil {
				return err
			}
		}
	}
	a.forgetObjects(site)
	return nil
}

func takenName(db string, here []string) bool {
	low := strings.ToLower(db)
	if systemDBs[low] || low == "phpmyadmin" {
		return true
	}
	for _, name := range here {
		if strings.ToLower(name) == low {
			return true
		}
	}
	return false
}

func setHashSQL(user, hash string) string {
	return fmt.Sprintf("ALTER USER %s@'localhost' IDENTIFIED VIA mysql_native_password USING %s;", sqlString(user), sqlString(hash))
}

// database loads one database with its users.
func (c *siteCopy) database(site Site, old oldserver.Database, db string) (changes []dbChange, err error) {
	users := old.Users
	if len(users) == 0 {
		users = []oldserver.User{{}}
	}
	if len(users) > 10 {
		users = users[:10]
	}
	mine := map[string]bool{}
	for _, u := range c.a.listDBUsers(db) {
		mine[u.Login] = true
	}
	loader, password, later := "", "", ""
	for i, u := range users {
		name, known := u.Name, true
		if !dbUserNameRe.MatchString(name) {
			known = false
		} else if !mine[name] {
			taken, err := dbUserExists(name)
			if err != nil {
				return nil, err
			}
			known = !taken
		}
		pass, after := u.Password, ""
		if !known {
			if name, pass = dbUserFor(db), ""; i > 0 {
				c.tell("The database user %s was left out, because this server has another one with that name.", system.Shorten(u.Name, 64))
				continue
			}
			if taken, err := dbUserExists(name); err != nil {
				return nil, err
			} else if taken && !mine[name] {
				name = db[:system.Min(len(db), 20)] + "_" + strings.TrimPrefix(siteuser.Name(c.from.Domain), siteuser.Prefix)
			}
		}
		if pass == "" {
			pass = randomToken()[:24]
			if known && u.Hash != "" {
				after = setHashSQL(name, u.Hash) // nobody knows the password, only that it stays the same
			}
		}
		if _, err := runSQL(setUserSQL(name, pass) + grantSQL(db, name) + "FLUSH PRIVILEGES;"); err != nil {
			return nil, err
		}
		if after == "" {
			c.a.rememberCred(name, pass, c.from.Domain)
		}
		if i == 0 {
			loader, password, later = name, pass, after
			if db != old.Name || name != u.Name || u.Password == "" && after == "" {
				changes = append(changes, dbChange{old.Name, db, u.Name, name, pass})
			}
		} else if after != "" {
			if _, err := runSQL(after); err != nil {
				return nil, err
			}
		} else if u.Password == "" {
			c.tell("The database user %s has a new password. You find it on the page Databases of the website.", name)
		}
	}
	err = c.load(site, old.Name, db, loader, password)
	if later != "" {
		if _, e := runSQL(later); err == nil {
			err = e
		}
	}
	return changes, err
}

var dbUserNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

func (c *siteCopy) load(site Site, from, db, user, password string) error {
	return c.a.loadDatabase(c.ctx, site.Domain, db, user, password, func(w io.Writer) error { return c.server.Dump(c.ctx, from, w) })
}

// loadDatabase reads a database as a user who can open only this one. The program runs
// as the website, because a dump can also hold commands for the program itself.
func (a *App) loadDatabase(ctx context.Context, domain, db, user, password string, dump func(io.Writer) error) error {
	cmd := exec.CommandContext(ctx, mysqlBin(), "--batch", "--default-character-set=utf8mb4", "--max-allowed-packet=1G", "-u", user, db)
	cmd.Dir = filepath.Join(a.cfg.WebRoot, domain)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/nonexistent", "MYSQL_PWD=" + password, "LANG=C.UTF-8"}
	if !siteuser.AsWebUser(cmd) {
		return siteuser.ErrNoWebUser
	}
	cmd.Dir = "/"
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = io.Discard, &said
	if err := cmd.Start(); err != nil {
		return err
	}
	dumpErr := dump(in)
	if dumpErr != nil {
		_ = cmd.Process.Kill() // half a database must not look like a whole one
	}
	_ = in.Close()
	err = cmd.Wait()
	if dumpErr != nil && !errors.Is(dumpErr, syscall.EPIPE) {
		return dumpErr
	}
	if err != nil || dumpErr != nil {
		return system.CommandError([]byte(system.Shorten(said.String(), 500)), firstError(err, dumpErr))
	}
	return nil
}

// useDatabase writes the new names into the settings of WordPress, or of an app with
// a .env file.
func (c *siteCopy) useDatabase(site Site, ch dbChange) error {
	files := []string{filepath.Join(site.Root, ".env"), filepath.Join(filepath.Dir(site.Root), ".env")}
	if wp, ok := c.a.siteWP(site); ok {
		files = []string{filepath.Join(wp, "wp-config.php"), filepath.Join(filepath.Dir(wp), "wp-config.php")}
	}
	for _, p := range files {
		data, err := c.a.readSmall(p)
		if err != nil {
			continue
		}
		text, ok := swapDatabase(string(data), ch)
		if !ok {
			continue
		}
		err = nil
		if e := siteuser.AsFileOwner(p, func() { err = saveEditedFile(p, text) }); e != nil {
			err = e
		}
		return err
	}
	c.tell("The website uses the database %s here, with the user %s. Type them into its settings file. The password is on the page Databases of the website.", ch.DB, ch.User)
	return nil
}

var (
	wpDBLineRe  = regexp.MustCompile(`(?m)^([ \t]*define\s*\(\s*['"]DB_(NAME|USER|PASSWORD)['"]\s*,\s*)(?:'(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*")(\s*\))`)
	envDBLineRe = regexp.MustCompile(`(?m)^([ \t]*DB_(DATABASE|USERNAME|PASSWORD)[ \t]*=)[^\r\n]*`)
)

// swapDatabase changes the settings only when they name the old database.
func swapDatabase(text string, ch dbChange) (string, bool) {
	named := false
	put := func(re *regexp.Regexp, quote string) func(string) string {
		return func(line string) string {
			m := re.FindStringSubmatch(line)
			value := map[string]string{"NAME": ch.DB, "DATABASE": ch.DB, "USER": ch.User, "USERNAME": ch.User, "PASSWORD": ch.Password}[m[2]]
			end := ""
			if len(m) > 3 {
				end = m[3]
			}
			return m[1] + quote + value + quote + end
		}
	}
	for _, kind := range []struct {
		re    *regexp.Regexp
		quote string
	}{{wpDBLineRe, "'"}, {envDBLineRe, ""}} {
		for _, m := range kind.re.FindAllStringSubmatch(text, -1) {
			if (m[2] == "NAME" || m[2] == "DATABASE") && strings.Contains(strings.TrimPrefix(m[0], m[1]), ch.OldDB) {
				named = true
			}
		}
		text = kind.re.ReplaceAllStringFunc(text, put(kind.re, kind.quote))
	}
	return text, named
}

// ---- Settings -------------------------------------------------------------------------

func (c *siteCopy) settings() error {
	a, f := c.a, c.from
	c.certificate()
	site, err := c.site()
	if err != nil {
		return err
	}
	m := a.moveNow()
	known := m.site(f.Domain)
	first := known != nil && !known.Set
	a.closeSecrets(f.Domain)
	if p, ok := a.lockPluginPath(site); ok && system.PathTaken(p) {
		if meta, _ := a.loadSiteMeta(f.Domain); !meta.Locked {
			_ = siteuser.AsFileOwner(filepath.Dir(p), func() { _ = os.Remove(p) })
		}
	}
	a.withConfigLock(func() {
		if first {
			err = c.firstSettings(site)
		} else if meta, ok := a.siteMetaOf(f.Domain); ok {
			err = a.applySite(meta, a.hasCert(f.Domain), false)
		}
		if err != nil {
			return
		}
		a.cache.invalidate("sites")
		if site, err = c.site(); err != nil {
			return
		}
		c.speed(site, first)
	})
	if err != nil {
		return err
	}
	_ = a.clearPages(site, nil)
	c.edit(func(s *MoveSite) { s.Set = true })
	return nil
}

// firstSettings needs the configuration lock.
func (c *siteCopy) firstSettings(site Site) error {
	a, f, set := c.a, c.from, c.from.Settings
	for _, name := range f.Aliases {
		if name = strings.ToLower(strings.TrimSpace(name)); name == "www."+f.Domain || name == f.Domain {
			continue
		}
		if err := a.addAlias(f.Domain, name); err != nil {
			c.tell("The extra domain %s was left out: %s.", system.Shorten(name, 100), err)
		}
	}
	if ini, left := safePHPIni(set.PHPIni); ini != "" || len(left) > 0 {
		if err := a.saveSitePHPIni(f.Domain, ini); err != nil {
			return err
		}
		if len(left) > 0 {
			c.tell("These PHP settings were left out: %s. You can set them on the page PHP of the website.", system.Shorten(strings.Join(left, ", "), 200))
		}
	}
	if rules, ok := safeWebRules(set.WebRules); !ok {
		c.tell("Some rules of the page Web server were left out. Compare that page on both servers.")
	} else if err := a.saveWebRules(f.Domain, rules); err != nil {
		return err
	}
	if text := strings.TrimSpace(set.Nginx); text != "" {
		if _, err := nginxrules.Build(text); err != nil {
			c.tell("Its own Nginx rules were left out, because rules like these can open other files of this server. If you wrote them yourself, copy them on the page Web server.")
		} else if err := a.saveExtraNginx(f.Domain, text); err != nil {
			return err
		}
	}
	m, ok := a.siteMetaOf(f.Domain)
	if !ok {
		return errors.New("the website is no longer on this server")
	}
	m.Cache, m.WebP = set.Cache && !set.Apache, set.WebP
	if set.CacheMin > 0 {
		m.CacheMin = system.Min(set.CacheMin, 60)
	}
	if m.User != "" && set.FreePrograms {
		m.NoPrograms = false
	}
	if err := a.applySite(m, a.hasCert(f.Domain), false); err != nil {
		// The rules are the only part that Nginx could refuse.
		_ = a.saveExtraNginx(f.Domain, "")
		if e := a.applySite(m, a.hasCert(f.Domain), false); e != nil {
			return err
		}
		c.tell("Its own Nginx rules were left out, because Nginx does not accept them here.")
	}
	a.cache.invalidate("sites")
	if len(set.Extensions) > 0 {
		if err := a.setSiteExtensions(site, set.Extensions); err != nil {
			c.tell("Its extra PHP extensions are off: %s.", err)
		} else if missing := a.missingExtensions(f.Domain, set.Extensions); len(missing) > 0 {
			c.tell("It used the PHP extensions %s, which are not installed here.", system.Shorten(strings.Join(missing, ", "), 200))
		}
	}
	if set.Apache {
		if !apacheInstalled() {
			c.tell("It used Apache. Install Apache on the Services page, then switch the website to it on its page Web server.")
		} else if err := a.setBackend(site, "apache"); err != nil {
			c.tell("It used Apache, and runs on Nginx here: %s.", err)
		}
	}
	if set.App != nil {
		if err := c.app(site, *set.App); err != nil {
			return fmt.Errorf("it is an app, and could not be set up as one: %w", err)
		}
	} else if set.NoPHP {
		if err := a.switchPHP(f.Domain, noPHP); err != nil {
			c.tell("It did not use PHP before, and does here: %s.", err)
		}
	}
	if set.Locked {
		c.tell("Its code was locked. Lock it again when everything is here.")
	}
	return nil
}

func (a *App) missingExtensions(domain string, want []string) (missing []string) {
	m, _ := a.loadSiteMeta(domain)
	_, loaded := phpExtFiles(m.php())
	for _, name := range want {
		if !loaded[name] && !hasWord(m.Extensions, name) {
			missing = append(missing, name)
		}
	}
	return missing
}

// app sets a website up as the app that it was. Without it, visitors could open the code
// of the app like pictures. It waits until somebody installed what it needs.
func (c *siteCopy) app(site Site, old oldserver.App) error {
	a := c.a
	if m, ok := a.siteMetaOf(site.Domain); ok && m.App != nil {
		return nil // an earlier round did this
	}
	guessed := old.Start == ""
	if guessed {
		old.Start = a.appDefaults(site, AppRuntime{Kind: old.Kind, Version: old.Version}).Start
	}
	start, err := checkAppStart(old.Start)
	if err != nil {
		return err
	}
	env, err := parseAppEnv(strings.Join(old.Env, "\n"))
	if err != nil {
		return err
	}
	if old.Kind != "python" || old.Version != "3" {
		if old.Kind != "node" || !nodeLineRe.MatchString(old.Version) {
			return errors.New("hostQ does not know what it runs on")
		}
	}
	app := SiteApp{Kind: old.Kind, Version: old.Version, Start: start, Env: env, MemMB: defaultAppMB(serverMemMB()), Stopped: true}
	for _, mb := range appMemChoices {
		if mb == old.MemMB && mb <= serverMemMB()*3/4 {
			app.MemMB = mb
		}
	}
	if err := a.setSiteApp(site, &app); err != nil {
		return err
	}
	if _, ok := a.appRuntime(app.Kind + ":" + app.Version); !ok {
		c.tell("It is a %s app. Turn on %s on the page Services first.", app.name(), app.name())
	}
	if guessed {
		c.tell("The old server does not say how it starts. hostQ will use \"%s\". Change that on its page App settings if it is wrong.", system.Shorten(start, 100))
		c.tell("It has to listen on the port that hostQ gives it in PORT. On the old server that was always %d.", old.OldPort)
	}
	c.tell("It is an app and does not run yet. On its page App settings, press Install packages, and then Start.")
	return nil
}

// speed turns on what WordPress uses, or takes out what would not work here. It
// needs the configuration lock.
func (c *siteCopy) speed(site Site, first bool) {
	a := c.a
	if root, ok := a.siteWP(site); ok && a.redisDropIn(root) == "ours" && (!hasSiteRedis(site.Domain) || a.redisPathOf(root) == "") {
		_, err := a.setSiteRedis(site, true)
		if err != nil {
			if e := a.unplugRedis(site); e != nil {
				err = e
			}
			c.tell("Redis is off for it: %s.", system.Shorten(err.Error(), 200))
		}
	}
	if m, _ := a.loadSiteMeta(site.Domain); first && c.from.Settings.Smart || m.Smart {
		if err := a.setSmart(site, true); err != nil {
			c.tell("Smart clearing of its cache is off: %s.", err)
		}
	} else {
		a.removeSmartPlugin(site)
	}
}

// safePHPIni keeps the lines that a customer may write too.
func safePHPIni(text string) (keep string, left []string) {
	for _, line := range phpIniLines(text) {
		key, value, _ := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.Trim(strings.TrimSpace(value), `"'`)
		if checkPHPValue(key, value) != nil {
			left = append(left, system.Shorten(key, 40))
			continue
		}
		keep += key + " = " + value + "\n"
	}
	return keep, left
}

func safeWebRules(text string) (r WebRules, ok bool) {
	if strings.TrimSpace(text) == "" {
		return r, true
	}
	if json.Unmarshal([]byte(text), &r) != nil {
		return WebRules{}, false
	}
	if len(r.Redirects) > maxWebRules || len(r.Blocked) > maxWebRules {
		return WebRules{}, false
	}
	for _, d := range r.Redirects {
		if checkRedirect(d.From, d.To) != nil {
			return WebRules{}, false
		}
	}
	for i, b := range r.Blocked {
		ip, err := nginxrules.BlockedAddress(b)
		if err != nil {
			return WebRules{}, false
		}
		r.Blocked[i] = ip
	}
	if _, err := nginxrules.Build(r.Rules); err != nil {
		return WebRules{}, false
	}
	r.Filter = r.Filter && system.FileExists(filterPath)
	if !wafReady() || r.WAF != "watch" && r.WAF != "block" {
		r.WAF = ""
	}
	if len(r.WAFAllow) > wafMaxAllow {
		return WebRules{}, false
	}
	for _, allow := range r.WAFAllow {
		if checkWAFAllow(allow) != nil {
			return WebRules{}, false
		}
	}
	return r, true
}

// certificate brings the certificate, so that HTTPS works from the first visitor on.
func (c *siteCopy) certificate() {
	if c.from.Cert == "" || c.from.Key == "" || c.a.certExists(c.from.Domain) {
		return
	}
	cert, key, err := c.server.ReadPair(c.ctx, c.from.Cert, c.from.Key)
	if err == nil {
		err = checkMovedCert(c.from.Domain, cert, key, time.Now())
	}
	if err == nil {
		err = os.MkdirAll(filepath.Dir(c.a.movedCertPath(c.from.Domain, "key")), 0700)
	}
	for end, data := range map[string][]byte{"crt": cert, "key": key} {
		if err == nil {
			err = system.WriteFileAtomic(c.a.movedCertPath(c.from.Domain, end), data, 0600)
		}
	}
	if err != nil {
		c.tell("Its certificate was not copied: %s. It gets a new one when it is live here.", err)
	}
}

func checkMovedCert(domain string, cert, key []byte, now time.Time) error {
	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		return errors.New("it cannot be read")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return errors.New("it cannot be read")
	}
	if now.After(leaf.NotAfter) {
		return errors.New("it has expired")
	}
	if leaf.VerifyHostname(domain) != nil {
		return errors.New("it is for another domain")
	}
	return nil
}

// ---- Is it the same? ---------------------------------------------------------------------

func (c *siteCopy) compare() error {
	site, err := c.site()
	if err != nil {
		return err
	}
	host := c.from.Host
	if host == "" {
		host = site.Domain
	}
	oldCode, oldBody := c.server.Page(c.ctx, host, c.from.Cert != "" || c.from.HTTPS)
	newCode, newBody := ownPage(host, site.SSL)
	old, now := pageSays(oldCode, oldBody), pageSays(newCode, newBody)
	c.edit(func(s *MoveSite) { s.Old, s.New, s.Same = old, now, oldCode != 0 && old == now })
	return nil
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>\s*(.*?)\s*</title>`)

func pageSays(code int, body string) string {
	if code == 0 {
		return "no answer"
	}
	text := fmt.Sprint(code)
	if m := titleRe.FindStringSubmatch(body); m != nil && m[1] != "" {
		text += ", \"" + system.Shorten(strings.Join(strings.Fields(m[1]), " "), 80) + "\""
	}
	return text
}

// ownPage asks this server for a front page, whatever DNS says.
func ownPage(domain string, https bool) (int, string) {
	scheme, dial := "http", "127.0.0.1:80"
	if https {
		scheme, dial = "https", "127.0.0.1:443"
	}
	tr := &http.Transport{DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, ServerName: domain}, // Nginx is on this machine
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", dial)
		}}
	client := &http.Client{Timeout: 30 * time.Second, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s://%s/?hostq=%d", scheme, domain, time.Now().Unix()), nil)
	if err != nil {
		return 0, ""
	}
	req.Header.Set("User-Agent", "hostQ")
	resp, err := client.Do(req)
	if err != nil {
		return 0, ""
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 400000))
	return resp.StatusCode, string(body)
}
