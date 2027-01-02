package panel

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// backupBase is the folder a backup holds. Apps such as Laravel serve only
// their public/ folder; the app itself is one level up.
func (a *App) backupBase(root string) string {
	up := filepath.Dir(root)
	if filepath.Base(root) == "public" && a.inWebRoot(up) && (system.FileExists(filepath.Join(up, "artisan")) || system.FileExists(filepath.Join(up, "composer.json"))) {
		return up
	}
	return root
}

// createSiteBackup saves a website. Visitors go first, so it may take longer.
func (a *App) createSiteBackup(site Site) (path string, err error) {
	gently(func() { path, err = a.makeSiteBackup(site) })
	if err == nil {
		a.noteBackup(site.Domain, nil)
	}
	return path, err
}

func (a *App) makeSiteBackup(site Site) (string, error) {
	if err := os.MkdirAll(a.backupRoot(site.Domain), 0750); err != nil {
		return "", err
	}
	size := int64(0)
	if list := a.listBackups(site.Domain); len(list) > 0 {
		size = list[0].Bytes // the next one will be about as large
	}
	if err := roomFor(a.backupRoot(site.Domain), size); err != nil {
		return "", err
	}
	target := filepath.Join(a.backupRoot(site.Domain), fmt.Sprintf("%s-%s.zip", site.Domain, time.Now().Format("2006-01-02-150405")))
	// An unfinished backup must never look like a finished one.
	partial := target + ".partial"
	defer os.Remove(partial)
	dbs, dbErr := a.databasesToBackUp(site)
	if dbErr == nil {
		err := a.writeBackup(partial, site, dbs, "")
		if !errors.As(err, &dumpError{}) {
			if err == nil {
				err = os.Rename(partial, target)
			}
			if err != nil {
				return "", err
			}
			a.dropIncompleteBackups(site.Domain, "")
			a.pruneBackups(site.Domain, a.backupPolicy(site.Domain).Keep)
			return target, nil
		}
		dbErr = err
	}
	if diskIsLow(dbErr) {
		return "", dbErr
	}
	// The files alone are better than nothing, but this is still a failure, and
	// it must not push out older, complete backups.
	err := a.writeBackup(partial, site, nil, "database")
	if err == nil {
		err = os.Rename(partial, target)
	}
	if err != nil {
		return "", fmt.Errorf("%v; the files were not saved either: %w", dbErr, err)
	}
	a.dropIncompleteBackups(site.Domain, target)
	return "", fmt.Errorf("%w. Only the files were saved, in %s", dbErr, filepath.Base(target))
}

type dumpError struct{ err error }

func (e dumpError) Unwrap() error { return e.err }

func (e dumpError) Error() string { return "the database could not be saved: " + e.err.Error() }

func (a *App) dropIncompleteBackups(domain, except string) {
	for _, b := range a.listBackups(domain) {
		if b.Path == except {
			continue
		}
		if zr, err := zip.OpenReader(b.Path); err == nil {
			missing := readManifest(zr.File)["missing"]
			zr.Close()
			if missing != "" {
				_ = os.Remove(b.Path)
			}
		}
	}
}

func readManifest(files []*zip.File) map[string]string {
	manifest := map[string]string{}
	for _, f := range files {
		if f.Name == "manifest.json" {
			if src, err := f.Open(); err == nil {
				_ = json.NewDecoder(io.LimitReader(src, 1<<20)).Decode(&manifest)
				src.Close()
			}
			break
		}
	}
	return manifest
}

// writeBackup saves the files and databases of a website. missing names what had
// to be left out.
func (a *App) writeBackup(target string, site Site, dbs []string, missing string) (err error) {
	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(&spaceWriter{w: file, dir: filepath.Dir(target)})
	defer func() {
		for _, finish := range []func() error{zw.Close, file.Close} {
			if e := finish(); err == nil {
				err = e
			}
		}
	}()
	base := a.backupBase(site.Root)
	manifest := map[string]string{
		"domain":    site.Domain,
		"root":      site.Root,
		"createdAt": time.Now().Format(time.RFC3339),
		"format":    "hostq-site-backup-v1",
		"databases": strings.Join(dbs, " "),
	}
	if missing != "" {
		manifest["missing"] = missing
	}
	if base != site.Root {
		manifest["webFolder"] = filepath.Base(site.Root)
	}
	data, _ := json.MarshalIndent(manifest, "", "  ")
	if err := addZipBytes(zw, "manifest.json", data); err != nil {
		return err
	}
	real, err := a.realPath(base)
	if err != nil {
		return err
	}
	if err := addZipDirectory(zw, real, "files", site.App != ""); err != nil {
		return err
	}
	if len(dbs) == 0 {
		return nil
	}
	w, err := zw.Create("database.sql")
	if err != nil {
		return err
	}
	// Written straight into the archive: a large dump does not fit in memory.
	cmd := exec.Command(mysqldumpBin(), append([]string{"--single-transaction", "--skip-lock-tables", "--routines", "--events", "--databases"}, dbs...)...)
	var errText strings.Builder
	cmd.Stderr = &errText
	dump, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return dumpError{err}
	}
	// Copied here, not by the os/exec package: this thread has a low priority.
	_, copyErr := io.Copy(w, dump)
	if copyErr != nil {
		_ = cmd.Process.Kill()
	}
	if err := cmd.Wait(); copyErr != nil {
		return dumpError{copyErr}
	} else if err != nil {
		return dumpError{system.CommandError([]byte(errText.String()), err)}
	}
	return nil
}

// addZipDirectory saves a folder that has no links in its own path. It keeps every
// folder open while it is in it, so that a website cannot swap one for a link and
// get files of the server into its backup.
func addZipDirectory(zw *zip.Writer, root, prefix string, app bool) error {
	dir, err := siteuser.OpenDir(root)
	if err != nil {
		return err
	}
	return addZipFolder(zw, dir, prefix, app)
}

func addZipFolder(zw *zip.Writer, dir *siteuser.Dir, prefix string, app bool) error {
	defer dir.Close()
	if strings.Count(prefix, "/") > siteuser.MaxDepth {
		return fmt.Errorf("a folder has more than %d others inside each other", siteuser.MaxDepth)
	}
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		if name == webpFolder || !app && name == ".maintenance" { // made again, or only for a moment
			continue
		}
		if list := appPackages[name]; app && list != "" && system.PathTaken(filepath.Join(dir.Path, list)) {
			continue // the page App settings installs them again
		}
		if err := addZipEntry(zw, dir, name, prefix+"/"+name, app); err != nil {
			return err
		}
	}
	return nil
}

// goneMeanwhile: caches come and go while a backup runs.
func goneMeanwhile(err error) bool { return os.IsNotExist(err) || errors.Is(err, os.ErrInvalid) }

// alreadySmall lists kinds of files that are compressed as they are. Doing it
// again takes most of the time of a backup and saves nothing.
var alreadySmall = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true, ".avif": true, ".heic": true,
	".mp3": true, ".m4a": true, ".ogg": true, ".mp4": true, ".m4v": true, ".mov": true, ".webm": true, ".mkv": true,
	".zip": true, ".gz": true, ".tgz": true, ".bz2": true, ".xz": true, ".zst": true, ".br": true, ".7z": true, ".rar": true,
	".woff": true, ".woff2": true, ".docx": true, ".xlsx": true, ".pptx": true, ".jar": true,
}

func addZipEntry(zw *zip.Writer, dir *siteuser.Dir, name, zipName string, app bool) error {
	p := filepath.Join(dir.Path, name)
	info, err := os.Lstat(p)
	if err != nil {
		if goneMeanwhile(err) {
			return nil
		}
		return err
	}
	h, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	h.Name = zipName
	switch {
	case info.IsDir():
		sub, err := dir.Child(name)
		if err != nil {
			// Removed, or replaced by something that is not a folder.
			if now, e := os.Lstat(p); e != nil || !now.IsDir() {
				return nil
			}
			return err
		}
		h.Name += "/"
		if _, err := zw.CreateHeader(h); err != nil {
			sub.Close()
			return err
		}
		return addZipFolder(zw, sub, zipName, app)
	case info.Mode()&os.ModeSymlink != 0:
		// Links are kept as links. Following them could copy files of the
		// server into the backup.
		to, err := os.Readlink(p)
		if err != nil {
			return nil
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, filepath.ToSlash(to))
		return err
	case !info.Mode().IsRegular():
		return nil
	}
	src, err := openRegular(p, info)
	if err != nil {
		if goneMeanwhile(err) {
			return nil
		}
		return err
	}
	defer src.Close()
	h.Method = zip.Deflate
	if alreadySmall[strings.ToLower(filepath.Ext(name))] {
		h.Method = zip.Store
	}
	w, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	// Not more than was there at the start: a file can grow for ever.
	_, err = io.Copy(w, io.LimitReader(src, info.Size()))
	return err
}

func addZipBytes(zw *zip.Writer, name string, data []byte) error {
	writer, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}

// restorePath checks a name from an archive; ok is false for names that would
// leave the folder. On Linux a backslash is an ordinary character.
func restorePath(name string) (rel string, ok bool) {
	rel = strings.TrimSuffix(strings.TrimPrefix(name, "files/"), "/")
	return rel, rel != "" && (os.PathSeparator == '/' || !strings.Contains(rel, "\\")) && path.Clean("/"+rel) == "/"+rel
}

func (a *App) restoreBackup(site Site, archivePath, mode string) error {
	defer func() { _ = a.clearPages(site, nil) }() // they show the website from before
	defer a.forgetObjects(site)
	defer siteuser.Relock(site.Root)
	if mode != "full" && mode != "files" && mode != "database" {
		return fmt.Errorf("invalid restore mode")
	}
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer zr.Close()
	var dump *zip.File
	for _, f := range zr.File {
		if f.Name == "database.sql" {
			dump = f
		}
	}
	manifest := readManifest(zr.File)
	if mode == "database" && dump == nil {
		return fmt.Errorf("this backup has no database")
	}
	if mode != "files" && dump != nil {
		for _, db := range strings.Fields(manifest["databases"]) {
			if other := a.sharedWith(site.Domain, db); other != "" && !a.ownsDatabase(site.Domain, db) {
				return fmt.Errorf("nothing was restored: the database %s is also used by %s, which would go back to its old content too. Restore the files only, or link the database to %s first if that is what you want", db, other, site.Domain)
			}
		}
	}
	if mode != "database" {
		base := site.Root
		if sub := manifest["webFolder"]; sub != "" {
			if filepath.Base(site.Root) != sub {
				return fmt.Errorf("this backup holds a whole app that is served from its %q folder. Set the document root to a folder called %q first", sub, sub)
			}
			base = filepath.Dir(site.Root)
		}
		blank := siteIsBlank(site.Root)
		if err := a.restoreFiles(zr.File, base); err != nil {
			return err
		}
		if first := filepath.Join(site.Root, "index.html"); blank && isBlankSitePage(first) && !hasName(zr.File, "files/"+manifest["webFolder"], "index.html") {
			_ = siteuser.AsFileOwner(first, func() { _ = os.Remove(first) })
		}
	}
	if mode == "full" && manifest["missing"] != "" {
		return fmt.Errorf("the files were restored, but this backup has no database: it could not be saved at the time")
	}
	if mode == "files" || dump == nil {
		return nil
	}
	src, err := dump.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	cmd := exec.Command(mysqlBin())
	cmd.Stdin = src
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the database was not restored: %w", system.CommandError(out, err))
	}
	return nil
}

func hasName(files []*zip.File, folder, name string) bool {
	want := path.Join(folder, name)
	for _, f := range files {
		if f.Name == want {
			return true
		}
	}
	return false
}

// loginAfterRestore is for a backup of another server. It brings a database, but the user
// that the website signs in with never was on this one. A user that is here is left alone.
func (a *App) loginAfterRestore(site Site, archivePath string) (note string) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return ""
	}
	defer zr.Close()
	dbs := strings.Fields(readManifest(zr.File)["databases"])
	files := []string{filepath.Join(site.Root, ".env"), filepath.Join(a.backupBase(site.Root), ".env")}
	if wp, ok := a.siteWP(site); ok {
		files = []string{filepath.Join(wp, "wp-config.php"), filepath.Join(filepath.Dir(wp), "wp-config.php")}
	}
	for _, p := range files {
		data, err := a.readSmall(p)
		if err != nil {
			continue
		}
		db, user, pass := dbLogin(string(data))
		if !system.Has(dbs, db) || !dbNameRe.MatchString(db) || a.sharedWith(site.Domain, db) != "" {
			continue
		}
		if here, err := dbUserExists(user); err != nil || here {
			return ""
		}
		if !dbUserNameRe.MatchString(user) || systemDBUsers[strings.ToLower(user)] || pass == "" {
			return ". The website signs in to its database as a user that this server does not have. Make one on its page Database, and enter it in the settings file of the website"
		}
		if _, err := runSQL(setUserSQL(user, pass) + grantSQL(db, user) + "FLUSH PRIVILEGES;"); err != nil {
			return ". The database user of the website could not be made: " + err.Error()
		}
		a.rememberCred(user, pass, site.Domain)
		if !a.ownsDatabase(site.Domain, db) {
			_ = a.attachDBToSite(site.Domain, db)
		}
		return ". The database user of the website was missing on this server, and is here now"
	}
	return ""
}

// dbLogin reads the login of a database from a wp-config.php or .env. pass is empty when it
// is written in a way that only PHP understands.
func dbLogin(text string) (db, user, pass string) {
	got := map[string]string{}
	for _, m := range wpDBLineRe.FindAllStringSubmatchIndex(text, -1) {
		quoted := text[m[3]:m[6]]
		v := quoted[1 : len(quoted)-1]
		if quoted[0] == '\'' {
			v = strings.NewReplacer(`\\`, `\`, `\'`, `'`).Replace(v)
		} else if strings.ContainsAny(v, `\$`) {
			v = ""
		}
		got[text[m[4]:m[5]]] = v
	}
	for _, m := range envDBLineRe.FindAllStringSubmatchIndex(text, -1) {
		v := strings.TrimSpace(text[m[3]:m[1]])
		if n := len(v); n > 1 && (v[0] == '"' || v[0] == '\'') && v[n-1] == v[0] {
			if v = v[1 : n-1]; v != "" && strings.ContainsAny(v, `\$`) && text[m[3]:m[1]][0] != '\'' {
				v = ""
			}
		} else if strings.ContainsAny(v, " #$\"'\\") {
			v = ""
		}
		got[map[string]string{"DATABASE": "NAME", "USERNAME": "USER", "PASSWORD": "PASSWORD"}[text[m[4]:m[5]]]] = v
	}
	return got["NAME"], got["USER"], got["PASSWORD"]
}

// notInBackup names the files that came after the backup. A restore leaves them:
// they can be new pictures or orders, but also what an attacker put there, so the
// administrator has to know of them.
func (a *App) notInBackup(site Site, archivePath string) string {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return ""
	}
	defer zr.Close()
	base := site.Root
	if readManifest(zr.File)["webFolder"] != "" {
		base = filepath.Dir(site.Root)
	}
	if !a.inWebRoot(base) || !a.staysInWebRoot(base) {
		return ""
	}
	known := map[string]bool{}
	for _, f := range zr.File {
		known[strings.TrimSuffix(f.Name, "/")] = true
	}
	dir, err := siteuser.OpenDir(base)
	if err != nil {
		return ""
	}
	code, other, count := []string{}, []string{}, 0
	newFiles(dir, "files", known, func(name string) {
		count++
		name = strconv.Quote(system.Shorten(strings.TrimPrefix(name, "files/"), 80))
		if strings.Contains(strings.ToLower(name), ".ph") { // these can run
			if len(code) < 3 {
				code = append(code, name)
			}
		} else if len(other) < 3 {
			other = append(other, name)
		}
	})
	if count == 0 {
		return ""
	}
	names := append(code, other...)
	if len(names) > 3 {
		names = names[:3]
	}
	return ". " + certs.Plural(count, "file") + " not in this backup stayed in place, for example " + strings.Join(names, ", ") + ". If the website was hacked, check them"
}

func newFiles(dir *siteuser.Dir, prefix string, known map[string]bool, found func(string)) {
	defer dir.Close()
	names, err := dir.Readdirnames(-1)
	if err != nil || strings.Count(prefix, "/") > siteuser.MaxDepth {
		return
	}
	sort.Strings(names)
	for _, name := range names {
		full := prefix + "/" + name
		info, err := os.Lstat(filepath.Join(dir.Path, name))
		switch {
		case err != nil || name == webpFolder:
		case info.IsDir():
			if sub, err := dir.Child(name); err == nil {
				newFiles(sub, full, known, found)
			}
		case !known[full]:
			found(full)
		}
	}
}

func (a *App) restoreFiles(files []*zip.File, base string) error {
	todo := []*zip.File{}
	for _, f := range files {
		if !strings.HasPrefix(f.Name, "files/") || f.Name == "files/" {
			continue
		}
		if path.Base(f.Name) == ".maintenance" { // it would close the website
			continue
		}
		// Every name is checked before the first file is written.
		if _, ok := restorePath(f.Name); !ok {
			return fmt.Errorf("unsafe file in backup: %s", f.Name)
		}
		todo = append(todo, f)
	}
	if !a.inWebRoot(base) || !a.staysInWebRoot(base) {
		return fmt.Errorf("the website folder is outside %s", a.cfg.WebRoot)
	}
	if !system.PathTaken(base) {
		if err := a.makeSiteFolder(base); err != nil {
			return err
		}
	}
	// Links last, so that no file is written through one from the archive.
	isLink := func(f *zip.File) bool { return f.Mode()&os.ModeSymlink != 0 }
	sort.SliceStable(todo, func(i, j int) bool { return !isLink(todo[i]) && isLink(todo[j]) })
	for _, f := range todo {
		rel, _ := restorePath(f.Name)
		target := filepath.Join(base, filepath.FromSlash(rel))
		if err := a.restoreEntry(f, target, isLink(f)); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
	}
	return nil
}

func (a *App) restoreEntry(f *zip.File, where string, link bool) error {
	if strings.HasSuffix(f.Name, "/") {
		dir, err := a.pinFolder(where)
		if err == nil {
			dir.Close()
		}
		return err
	}
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	mode := os.FileMode(0644)
	if f.CreatorVersion>>8 == 3 { // older backups did not store the mode
		mode = f.Mode().Perm()
	}
	err = a.putEntry(src, where, link, mode, time.Time{})
	if err == errLinkLeads {
		return nil
	}
	return err
}

var errLinkLeads = errors.New("the link leads out of the web root")

// putEntry writes a file into a website, or a link to the text in src. The time is
// kept when there is one.
func (a *App) putEntry(src io.Reader, where string, link bool, mode os.FileMode, changed time.Time) error {
	dir, err := a.pinFolder(filepath.Dir(where))
	if err != nil {
		return err
	}
	defer dir.Close()
	target := filepath.Join(dir.Path, filepath.Base(where))
	own := dir.Owner()
	if old, err := os.Lstat(target); err == nil {
		if old.IsDir() {
			if link {
				return nil
			}
			return errors.New("a folder is in the way")
		}
		own = siteuser.OwnerOf(target)
	}
	if link {
		to, err := io.ReadAll(io.LimitReader(src, 4096))
		if err != nil {
			return err
		}
		dest := filepath.FromSlash(string(to))
		full := dest
		if !filepath.IsAbs(full) {
			full = filepath.Join(filepath.Dir(where), dest)
		}
		if !a.inWebRoot(full) || !a.staysInWebRoot(full) {
			return errLinkLeads
		}
		_ = os.Remove(target)
		if err := os.Symlink(dest, target); err != nil {
			return err
		}
		own(target)
		return nil
	}
	// Written next to the old file and then swapped in, so that a full disk
	// leaves the old one, and a link at this place is replaced, not followed.
	tmp := target + ".hostq-restore"
	_ = os.Remove(tmp)
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, src); err == nil && runtime.GOOS != "windows" {
		err = out.Chmod(mode)
	}
	if e := out.Close(); err == nil {
		err = e
	}
	if err == nil && !changed.IsZero() {
		err = os.Chtimes(tmp, changed, changed)
	}
	if err == nil {
		own(tmp)
		err = os.Rename(tmp, target)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}

// backupWindow is how long after the chosen hour a backup may still start, for
// example because the server was busy or switched off.
const backupWindow = 6 * time.Hour

// backupDue compares the last run with the time it was planned for. Comparing it
// with "24 hours ago" skipped every other day: a run always ends a little after
// it started.
func backupDue(policy BackupPolicy, now time.Time) bool {
	start := time.Date(now.Year(), now.Month(), now.Day(), policy.Hour, 0, 0, 0, now.Location())
	if start.After(now) {
		start = start.AddDate(0, 0, -1)
	}
	if now.Sub(start) >= backupWindow {
		return false
	}
	if full, err := time.Parse(time.RFC3339, policy.NoSpace); err == nil && !full.Before(start) {
		return false // trying again each hour would only write the disk full again
	}
	last, err := time.Parse(time.RFC3339, policy.LastRun)
	if err != nil {
		return true
	}
	planned := start
	switch policy.Frequency {
	case "weekly":
		planned = start.AddDate(0, 0, -6)
	case "monthly":
		last = last.In(now.Location())
		return last.Before(start) && (last.Year() != start.Year() || last.Month() != start.Month())
	}
	return last.Before(planned)
}

// noteBackup keeps the reason of a failure until a backup succeeds. The alerts
// of the panel read it: scheduled backups run in a process of their own.
func (a *App) noteBackup(domain string, err error) {
	_ = a.editPolicy(domain, func(p *BackupPolicy) {
		p.LastErr, p.NoSpace = "", ""
		if err != nil {
			p.LastErr = system.Shorten(err.Error(), 400)
		}
		if diskIsLow(err) {
			p.NoSpace = time.Now().Format(time.RFC3339)
		}
	})
}

func (a *App) runScheduledBackups() error {
	// The log is only for the administrator: it has names and errors of websites.
	if info, err := os.Stdout.Stat(); err == nil && info.Mode().IsRegular() {
		_ = os.Stdout.Chmod(0600)
	}
	// The timer starts this every hour; a long run must not be started twice.
	if release, ok := a.tryLock("backups.lock"); ok {
		dropLeftovers(time.Now())
		a.backUpDue()
		release()
	} else {
		fmt.Println("The previous backup run has not finished yet.")
	}
	a.copyWaiting()
	a.settingsAway()
	return nil
}
