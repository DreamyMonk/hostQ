package panel

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestPhpMyAdminOfRockyReadsOurSettings(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	put(t, dir+"/config.inc.php", "<?php\n$cfg['blowfish_secret'] = '1a2b';\n?>\n")
	put(t, dir+"/conf.d/other.php", "<?php\n")
	gid := os.Getgid()
	if gid < 0 {
		gid = 0 // Windows
	}
	read := func(name string) string { data, _ := os.ReadFile(dir + name); return string(data) }
	if err := joinPMASettings(dir, gid); err != nil && os.Getuid() == 0 {
		t.Fatal(err)
	}
	main, secret := read("/config.inc.php"), read("/conf.d/hostq-secret.php")
	if strings.Contains(main, "?>") || strings.Count(main, "/conf.d/*.php") != 1 || !strings.HasPrefix(main, "<?php\n$cfg['blowfish_secret'] = '1a2b';\n") {
		t.Error(main)
	}
	if !regexp.MustCompile(`= '[A-Za-z0-9_-]{32}';`).MatchString(secret) {
		t.Error(secret)
	}
	_ = joinPMASettings(dir, gid)
	if read("/config.inc.php") != main || read("/conf.d/hostq-secret.php") != secret {
		t.Error("the second time changed something")
	}
}
