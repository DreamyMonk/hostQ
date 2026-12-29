package panel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/DreamyMonk/hostQ/internal/remote"
)

func setSpace(t *testing.T, free, reserve int64) {
	old := backupSpace
	t.Cleanup(func() { backupSpace = old })
	backupSpace = func(string) (int64, int64, bool) { return free, reserve, true }
}

func TestBackupsLeaveSpaceForTheWebsites(t *testing.T) {
	if got := backupReserve(20 << 30); got != 1<<30 {
		t.Errorf("20 GB disk keeps %d", got)
	}
	if backupReserve(4<<30) != 512<<20 || backupReserve(4<<40) != 5<<30 {
		t.Error("the smallest and the largest reserve are wrong")
	}
	setSpace(t, 3<<30, 1<<30)
	if err := roomFor("/x", 1<<30); err != nil {
		t.Error(err)
	}
	err := roomFor("/x", 3<<30)
	if !diskIsLow(err) || !strings.Contains(err.Error(), "about 3") {
		t.Errorf("%v", err)
	}
	if !diskIsLow(dumpError{fmt.Errorf("writing: %w", syscall.ENOSPC)}) || diskIsLow(errors.New("wrong password")) {
		t.Error("a full disk is not told from other errors")
	}

	a := siteTestApp(t)
	site := Site{Domain: "one.com", Root: filepath.Join(a.cfg.WebRoot, "one.com", "htdocs")}
	put(t, filepath.Join(site.Root, "index.html"), "x")
	setSpace(t, 1<<20, 1<<30)
	if err := (func() error { _, err := (&spaceWriter{w: os.Stderr, dir: "/x"}).Write(make([]byte, 0)); return err })(); err != nil {
		t.Error("it asks for the space at every small piece")
	}
	if _, err := (&spaceWriter{w: os.Stderr, dir: "/x"}).Write(make([]byte, 16<<20)); !diskIsLow(err) {
		t.Errorf("writing goes on: %v", err)
	}
}

func TestAFullDiskWaitsUntilTomorrow(t *testing.T) {
	a := siteTestApp(t)
	at := func(day, hour int) time.Time { return time.Date(2026, 6, day, hour, 17, 0, 0, time.Local) }
	p := BackupPolicy{Domain: "one.com", Frequency: "daily", Hour: 3, LastRun: at(1, 3).Format(time.RFC3339)}
	if !backupDue(p, at(2, 3)) || !backupDue(p, at(2, 5)) {
		t.Fatal("it should be due")
	}
	p.NoSpace = at(2, 3).Format(time.RFC3339)
	if backupDue(p, at(2, 4)) || !backupDue(p, at(3, 3)) {
		t.Error("after a full disk, the next try must be tomorrow")
	}
	a.noteBackup("one.com", fmt.Errorf("x: %w", errDiskLow))
	if got := a.backupPolicy("one.com"); got.NoSpace == "" || got.LastErr == "" {
		t.Errorf("%+v", got)
	}
	a.noteBackup("one.com", errors.New("other"))
	if got := a.backupPolicy("one.com"); got.NoSpace != "" || got.LastErr != "other" {
		t.Errorf("%+v", got)
	}
}

func TestWhichBackupsGo(t *testing.T) {
	b := func(stamp string) BackupInfo {
		name := "one.com-" + stamp + ".zip"
		return BackupInfo{Name: name, Taken: backupTaken(name, time.Now())}
	}
	names := func(list []BackupInfo) (out []string) {
		for _, x := range list {
			out = append(out, strings.TrimSuffix(strings.TrimPrefix(x.Name, "one.com-2026-"), ".zip"))
		}
		return out
	}
	list := []BackupInfo{b("2026-06-05-140000"), b("2026-06-05-120000"), b("2026-06-05-030000"), b("2026-06-04-030000"), b("2026-06-03-030000")}
	if got := names(surplusBackups(list, 3)); !reflect.DeepEqual(got, []string{"06-05-030000", "06-05-120000"}) {
		t.Errorf("the days before must stay: %v", got)
	}
	if got := names(surplusBackups(list, 2)); !reflect.DeepEqual(got, []string{"06-05-030000", "06-05-120000", "06-03-030000"}) {
		t.Errorf("%v", got)
	}
	if got := surplusBackups(list, 9); got != nil {
		t.Errorf("%v", got)
	}
	if got := surplusBackups(list, 0); len(got) != 4 {
		t.Error("the newest must always stay")
	}
	if len(list) != 5 || list[0].Name != "one.com-2026-06-05-140000.zip" {
		t.Error("the list of the caller was changed")
	}
}

func TestAFetchedBackupStays(t *testing.T) {
	a := siteTestApp(t)
	now := time.Now()
	add := func(taken, changed time.Time) {
		p := a.backupPath("one.com", "one.com-"+taken.Format("2006-01-02-150405")+".zip")
		put(t, p, "x")
		if err := os.Chtimes(p, changed, changed); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 3; i++ {
		add(now.AddDate(0, 0, -i), now.AddDate(0, 0, -i))
	}
	add(now.AddDate(0, 0, -60), now.Add(time.Minute)) // came back from another place just now
	a.pruneBackups("one.com", 3)
	list := a.listBackups("one.com")
	if len(list) != 3 || !list[0].Taken.Before(now.AddDate(0, 0, -59)) {
		t.Errorf("%+v", list)
	}
	if last := a.lastBackup(BackupPolicy{Domain: "one.com"}); now.Sub(last) > time.Minute {
		t.Errorf("an old backup that came back counts as new: %v", last)
	}
	if h := a.siteHealth(Site{Domain: "one.com"}); h.BackupOld {
		t.Error("the newest backup is of today")
	}
}

func TestLoadLimit(t *testing.T) {
	if loadLimit("3") != "3" || loadLimit("") == "" {
		t.Error("limit")
	}
	a := siteTestApp(t)
	if err := a.saveBackupPolicy(BackupPolicy{Domain: "one.com", Frequency: "daily", Keep: 7, MaxLoad: "1.50"}); err != nil {
		t.Fatal(err)
	}
	if p := a.backupPolicy("one.com"); p.MaxLoad != "" {
		t.Errorf("the old fixed limit stays: %q", p.MaxLoad)
	}
}

func TestOldestBackupFirst(t *testing.T) {
	a := siteTestApp(t)
	for i, d := range []string{"a.com", "b.com", "c.com"} {
		if d == "c.com" {
			continue // never had one
		}
		_ = a.saveBackupPolicy(BackupPolicy{Domain: d, Keep: 7, LastRun: time.Now().Add(-time.Duration(i+1) * time.Hour).Format(time.RFC3339)})
	}
	got := []string{}
	for _, s := range a.oldestBackupFirst([]Site{{Domain: "a.com"}, {Domain: "b.com"}, {Domain: "c.com"}}) {
		got = append(got, s.Domain)
	}
	if !reflect.DeepEqual(got, []string{"c.com", "b.com", "a.com"}) {
		t.Errorf("%v", got)
	}
}

func TestAWebsiteWithoutAnyBackupIsNoticed(t *testing.T) {
	a := siteTestApp(t)
	addTestSite(t, a, SiteMeta{Domain: "new.com"})
	now := time.Now()
	if got := a.backupProblems(now); len(got) != 0 {
		t.Errorf("a new website: %v", got)
	}
	if got := a.backupProblems(now.Add(24 * time.Hour)); len(got) != 0 {
		t.Errorf("after a day: %v", got)
	}
	if got := a.backupProblems(now.Add(50 * time.Hour)); !strings.Contains(got["backup new.com"].Title, "still no backup") {
		t.Errorf("%v", got)
	}
}

func TestUploadsAreTriedAgain(t *testing.T) {
	a := siteTestApp(t)
	now := time.Now()
	older, newest := "one.com-2026-06-01-030000.zip", "one.com-2026-06-02-030000.zip"
	for i, n := range []string{older, newest} {
		put(t, a.backupPath("one.com", n), "x")
		at := now.Add(time.Duration(i-5) * time.Hour)
		_ = os.Chtimes(a.backupPath("one.com", n), at, at)
	}
	p := BackupPolicy{Domain: "one.com", Destination: "x"}
	if got := a.uploadWaiting(p, now); got != "" {
		t.Errorf("nothing waits, but it says %q", got)
	}
	p.LastUploadErr = "refused" // from an older hostQ, which did not note the name
	if got := a.uploadWaiting(p, now); got != newest {
		t.Errorf("%q", got)
	}
	p.Upload = older
	if got := a.uploadWaiting(p, now); got != older {
		t.Errorf("%q", got)
	}
	p.Upload = "one.com-2025-01-01-030000.zip" // gone meanwhile
	if got := a.uploadWaiting(p, now); got != newest {
		t.Errorf("%q", got)
	}
	p.UploadTries, p.LastUpload = 6, now.Add(-time.Hour).Format("2006-01-02 15:04")
	if got := a.uploadWaiting(p, now); got != "" {
		t.Error("it is tried every hour for ever")
	}
	if got := a.uploadWaiting(p, now.Add(12*time.Hour)); got == "" {
		t.Error("it is never tried again")
	}
	p.Destination = ""
	if got := a.uploadWaiting(p, now.Add(12*time.Hour)); got != "" {
		t.Error("there is no storage")
	}
	a.setUploadStatus("one.com", older, errors.New("refused"))
	a.setUploadStatus("one.com", newest, nil)
	if got := a.backupPolicy("one.com"); got.LastUploadErr != "" || got.UploadTries != 0 {
		t.Errorf("%+v", got)
	}
	if !storageAway(fmt.Errorf("%w for 45s", errRcloneTime)) || storageAway(errors.New("AccessDenied")) {
		t.Error("storageAway")
	}
	if copyTime(1<<20) != 3*time.Hour || copyTime(20<<30) < 20*time.Hour || copyTime(1<<42) != 24*time.Hour {
		t.Error("copyTime")
	}
}

func TestRemovingAStorage(t *testing.T) {
	a := siteTestApp(t)
	if err := a.saveDests([]remote.Dest{{ID: "aa", Name: "A"}, {ID: "bb", Name: "B"}}); err != nil {
		t.Fatal(err)
	}
	for d, id := range map[string]string{"one.com": "aa", "two.com": "bb"} {
		_ = a.saveBackupPolicy(BackupPolicy{Domain: d, Frequency: "weekly", Keep: 7, Destination: id, LastUploadErr: "refused", Upload: "x.zip"})
	}
	if !a.destGone("cc") || a.destGone("aa") {
		t.Error("destGone")
	}
	_ = a.deleteDest("aa") // rclone is not here, which is no matter
	if p := a.backupPolicy("one.com"); p.Destination != "" || p.LastUploadErr != "" || p.Upload != "" || p.Frequency != "weekly" {
		t.Errorf("%+v", p)
	}
	if p := a.backupPolicy("two.com"); p.Destination != "bb" || p.LastUploadErr == "" {
		t.Errorf("%+v", p)
	}
	if err := os.WriteFile(a.destsPath(), []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if a.destGone("bb") {
		t.Error("a list that cannot be read must not remove anything")
	}
}
