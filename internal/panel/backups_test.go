package panel

import (
	"archive/zip"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestBackupSchedule(t *testing.T) {
	at := func(day, hour, min int) time.Time { return time.Date(2026, 6, day, hour, min, 0, 0, time.Local) }
	run := func(p BackupPolicy, days int) (ran []int) {
		for h := 0; h < days*24; h++ {
			now := at(1, h, 17)
			if backupDue(p, now) {
				ran = append(ran, now.Day())
				p.LastRun = now.Add(90 * time.Second).Format(time.RFC3339)
			}
		}
		return ran
	}
	if got := run(BackupPolicy{Frequency: "daily", Hour: 3}, 6); !reflect.DeepEqual(got, []int{1, 2, 3, 4, 5, 6}) {
		t.Errorf("daily ran on %v", got)
	}
	if got := run(BackupPolicy{Frequency: "weekly", Hour: 23}, 20); len(got) != 3 || got[2]-got[1] != 7 {
		t.Errorf("weekly ran on %v", got)
	}
	// The first one is late for the evening before.
	if got := run(BackupPolicy{Frequency: "daily", Hour: 23}, 4); !reflect.DeepEqual(got, []int{1, 1, 2, 3, 4}) {
		t.Errorf("late daily ran on %v", got)
	}
}

func TestBackupAndRestore(t *testing.T) {
	a := siteTestApp(t)
	app := filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")
	site := Site{Domain: "one.com", Root: filepath.Join(app, "public")}
	put(t, filepath.Join(app, "artisan"), "a")
	put(t, filepath.Join(app, ".env"), "KEY=1")
	put(t, filepath.Join(app, "public", "index.php"), "old")
	hasLink := os.Symlink("index.php", filepath.Join(app, "public", "link.php")) == nil
	archive := filepath.Join(t.TempDir(), "b.zip")
	if err := a.writeBackup(archive, site, nil, ""); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(app, ".env"), "KEY=2")
	put(t, filepath.Join(app, "public", "index.php"), "new")
	if hasLink {
		if err := os.Remove(filepath.Join(app, "public", "link.php")); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.restoreBackup(site, archive, "files"); err != nil {
		t.Fatal(err)
	}
	if text(filepath.Join(app, ".env")) != "KEY=1" || text(filepath.Join(app, "public", "index.php")) != "old" {
		t.Error("the files did not come back")
	}
	if hasLink {
		if to, err := os.Readlink(filepath.Join(app, "public", "link.php")); err != nil || to != "index.php" {
			t.Errorf("link came back as %q %v", to, err)
		}
	}
	if said := a.notInBackup(site, archive); said != "" {
		t.Errorf("nothing was new, but it says %q", said)
	}
	put(t, filepath.Join(app, "a-photo.jpg"), "new")
	put(t, filepath.Join(app, "public", "zz", "shell.php"), "new")
	if said := a.notInBackup(site, archive); !strings.HasPrefix(said, ". 2 files not in this backup") || !strings.Contains(said, `example "public/zz/shell.php", "a-photo.jpg"`) {
		t.Errorf("it says %q", said)
	}
	if a.restoreBackup(site, archive, "database") == nil {
		t.Error("restoring a database that is not there reported success")
	}
}

func TestRestoreRefusesUnsafeNames(t *testing.T) {
	a := siteTestApp(t)
	site := Site{Domain: "one.com", Root: filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")}
	names := []string{"files/../../evil.php", "files/a/../../../evil.php", "files//evil.php"}
	if os.PathSeparator == '\\' { // an ordinary character elsewhere
		names = append(names, `files/..\evil.php`)
	}
	for _, name := range names {
		archive := filepath.Join(t.TempDir(), "b.zip")
		f, err := os.Create(archive)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		for _, n := range []string{"files/fine.php", name} {
			if err := addZipBytes(zw, n, []byte("x")); err != nil {
				t.Fatal(err)
			}
		}
		_ = zw.Close()
		_ = f.Close()
		if a.restoreBackup(site, archive, "files") == nil {
			t.Errorf("%s was restored", name)
		}
		if system.FileExists(filepath.Join(site.Root, "fine.php")) {
			t.Errorf("%s: files were written before the check", name)
		}
	}
}

func TestIncompleteBackupIsMarkedAndReported(t *testing.T) {
	a := siteTestApp(t)
	site := Site{Domain: "one.com", Root: filepath.Join(a.cfg.WebRoot, "one.com")}
	put(t, filepath.Join(site.Root, "a.txt"), "x")
	archive := filepath.Join(t.TempDir(), "b.zip")
	if err := a.writeBackup(archive, site, nil, "database"); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(site.Root, "a.txt")); err != nil {
		t.Fatal(err)
	}
	if err := a.restoreBackup(site, archive, "full"); err == nil {
		t.Error("a full restore without the database reported success")
	}
	if text(filepath.Join(site.Root, "a.txt")) != "x" {
		t.Error("the files did not come back")
	}
	if err := a.restoreBackup(site, archive, "files"); err != nil {
		t.Error(err)
	}
}

func TestBackupNamesCannotLeaveTheFolder(t *testing.T) {
	a := siteTestApp(t)
	root := a.backupRoot("one.com")
	for _, name := range []string{"../two.com/b.zip", "../../../../etc/shadow", "/etc/shadow", "..", "."} {
		if p := a.backupPath("one.com", name); filepath.Dir(p) != root && p != root && p != filepath.Dir(root) || strings.Contains(p, "two.com") || strings.HasSuffix(p, "etc/shadow") && filepath.Dir(p) != root {
			t.Errorf("%q leads to %s", name, p)
		}
	}
	// A download of anything that is not a plain file there is refused.
	for _, name := range []string{"..", ".", "../../../../etc/passwd", "missing.zip"} {
		w := httptest.NewRecorder()
		a.downloadBackup(w, httptest.NewRequest("GET", "/backups", nil), Site{Domain: "one.com"}, name)
		if w.Code != http.StatusNotFound {
			t.Errorf("download of %q: %d", name, w.Code)
		}
	}
}
