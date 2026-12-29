package panel

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// PHP comes with a limit of 2 MB for an upload, which is less than one photo of a phone.
// hostQ raises it for the whole server, as long as nobody has chosen another one. What a
// website has on its page PHP, or in a file .user.ini, still comes first.
const uploadsConf = `; Written by hostQ. The largest upload when nothing else is chosen; PHP alone allows 2 MB.
; You can change the numbers here. hostQ then leaves this file alone. If you choose a
; limit in php.ini instead, hostQ removes this file within an hour.
upload_max_filesize = 64M
post_max_size = 72M
`

var uploadKeyRe = regexp.MustCompile(`(?m)^[ \t]*(upload_max_filesize|post_max_size)[ \t]*=[ \t]*"?([0-9]+[KMGkmg]?)`)

func uploadsPath(v string) string { return distro.Here.PHPSettings(v) + "/90-hostq-uploads.ini" }

// ownUploads reports whether somebody chose a limit for a PHP version.
func ownUploads(v string) bool {
	for _, path := range append(globServer(distro.Here.PHPSettings(v)+"/*.ini"), onServer(distro.Here.PHPMainConfig(v))) {
		if filepath.Base(path) == filepath.Base(uploadsPath(v)) {
			continue
		}
		data, _ := os.ReadFile(path)
		for _, m := range uploadKeyRe.FindAllStringSubmatch(string(data), -1) {
			if packaged := map[string]string{"upload_max_filesize": "2M", "post_max_size": "8M"}[m[1]]; strings.ToUpper(m[2]) != packaged {
				return true
			}
		}
	}
	return false
}

// serverUploadMB is what a website may upload when it chose nothing itself.
func serverUploadMB(v string) int {
	mb := 2
	// PHP reads php.ini first and then the small files by their names. The last one counts.
	for _, path := range append([]string{onServer(distro.Here.PHPMainConfig(v))}, globServer(distro.Here.PHPSettings(v)+"/*.ini")...) {
		data, _ := os.ReadFile(path)
		for _, m := range uploadKeyRe.FindAllStringSubmatch(string(data), -1) {
			if m[1] == "upload_max_filesize" {
				mb = sizeMB(m[2])
			}
		}
	}
	return mb
}

// roomForUploads gives every PHP version that limit, and takes it back when the operator
// chose one. The caller holds lockConfig.
func roomForUploads() {
	for _, v := range fpmVersions() {
		path := uploadsPath(v)
		now, want := readServer(path), uploadsConf
		if ownUploads(v) {
			want = ""
		}
		if now == want || now != "" && now != uploadsConf {
			continue
		}
		if err := setUploads(v, path, want); err != nil {
			_ = os.Remove(onServer(path))
			log.Printf("PHP %s: the limit for uploads was not changed: %v", v, err)
		}
	}
}

func setUploads(v, path, text string) error {
	if text == "" {
		if err := os.Remove(onServer(path)); err != nil {
			return err
		}
	} else if err := system.WriteFileAtomic(onServer(path), []byte(text), 0644); err != nil {
		return err
	}
	unit := distro.Here.PHPUnit(v)
	if err := testServiceConfig(unit); err != nil {
		return err
	}
	if !unitActive(unit) {
		return nil
	}
	_, err := tuneRun("systemctl", "reload", unit)
	return err
}

func (a *App) watchUploads() {
	for {
		a.withConfigLock(roomForUploads)
		time.Sleep(time.Hour)
	}
}

func uploadText(mb int) string { return fmt.Sprintf("Uploads are limited to %d MB.", mb) }
