package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestRoomForUploads(t *testing.T) {
	siteTestApp(t)
	had := tuneRoot
	tuneRoot = t.TempDir()
	defer func() { tuneRoot = had }()
	main, mine := onServer(distro.Here.PHPMainConfig("8.4")), onServer(uploadsPath("8.4"))
	put(t, main, "; upload_max_filesize = 900M\nupload_max_filesize = 2M\npost_max_size = 8M\n")
	put(t, mine, uploadsConf)
	if ownUploads("8.4") || serverUploadMB("8.4") != 64 {
		t.Error("the packaged limit counts as chosen:", serverUploadMB("8.4"))
	}
	_ = os.Remove(mine)
	if serverUploadMB("8.4") != 2 {
		t.Error(serverUploadMB("8.4"))
	}
	put(t, main, "upload_max_filesize = 20M\npost_max_size = 8M\n")
	if !ownUploads("8.4") || serverUploadMB("8.4") != 20 {
		t.Error("the operator's limit is not seen")
	}
	put(t, main, "upload_max_filesize = 2M\npost_max_size = 8M\n")
	put(t, filepath.Join(filepath.Dir(mine), "99-mine.ini"), "post_max_size=\"1G\"\n")
	if !ownUploads("8.4") {
		t.Error("a small file of the operator is not seen")
	}
}

func TestWebsitesCannotClearCompiledPHP(t *testing.T) {
	siteTestApp(t)
	had := tuneRoot
	tuneRoot = t.TempDir()
	defer func() { tuneRoot = had }()
	small := onServer(distro.Here.PHPSettings("8.4") + "/x.ini")
	put(t, small, "opcache.validate_timestamps=1\n")
	if !seesNewFiles("8.4") {
		t.Error("1 is off")
	}
	put(t, small, "opcache.validate_timestamps = Off\n")
	if seesNewFiles("8.4") {
		t.Error("nobody could show new files")
	}
}

func TestDeletedWebsitesAreThrownAway(t *testing.T) {
	a := siteTestApp(t)
	folder := filepath.Join(a.cfg.WebRoot, "one.com")
	put(t, filepath.Join(folder, "htdocs", "index.php"), "<?php")
	done, err := workOnFiles("one.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workOnFiles("one.com"); err == nil {
		t.Error("two things work on the same files")
	}
	if _, err := a.deleteSite(Site{Domain: "one.com"}); err != errFilesBusy || !system.FileExists(folder) {
		t.Error("deleted while something works on it:", err)
	}
	done()
	if err := a.throwAway(folder); err != nil || system.FileExists(folder) || !system.FileExists(a.trashDir()) {
		t.Error("the name is not free:", err)
	}
	if err := a.throwAway(folder); err != nil {
		t.Error("nothing there:", err)
	}
	if err := a.emptyTrash(); err != nil || system.FileExists(a.trashDir()) {
		t.Error("files are left:", err)
	}
}

func TestEveryWebsiteHasItsOwnStore(t *testing.T) {
	a := siteTestApp(t)
	one := a.renderSite(SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4", Cache: true}, true, false)
	if !strings.Contains(one, "/hostq-site-one.com levels=1:2 keys_zone=hostq_one.com:2m") || !strings.Contains(one, "fastcgi_cache hostq_one.com;") || strings.Contains(one, "HOSTQ_FASTCGI") {
		t.Error(one)
	}
	if off := a.renderSite(SiteMeta{Domain: "one.com", Root: "/var/www/one.com/htdocs", PHPVersion: "8.4"}, true, false); strings.Contains(off, "fastcgi_cache") {
		t.Error("a store without the cache")
	}
	for _, c := range [][3]int{{25000, 1, 512}, {25000, 10, 250}, {25000, 100, 128}, {500000, 50, 512}} {
		if got := shareOfDisk(c[0], c[1]); got != c[2] {
			t.Errorf("%d MB for %d websites: %d", c[0], c[1], got)
		}
	}
}
