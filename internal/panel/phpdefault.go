package panel

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// phpFPMDir is where Debian and Ubuntu install the php-fpmX.Y daemons.
var phpFPMDir = "/usr/sbin"

// phpDaemonPath is the file that is there when a PHP version is installed.
func phpDaemonPath(v string) string {
	name := distro.Here.PHPDaemon(v)
	if strings.HasPrefix(name, "/") {
		return onServer(name)
	}
	return filepath.Join(phpFPMDir, name)
}

// installedVersions are the PHP versions for which file gives a file that is there.
func installedVersions(file func(v string) string) []string {
	out := []string{}
	for major := '5'; major <= '9'; major++ {
		for minor := '0'; minor <= '9'; minor++ {
			if v := string(major) + "." + string(minor); system.FileExists(file(v)) {
				out = append(out, v)
			}
		}
	}
	return out
}

// defaultPHPVersion picks the PHP version for new sites: 8.4 when installed,
// otherwise the newest one that is. Assuming 8.4 would give every new site a
// 502 on a server that does not have it.
func defaultPHPVersion() string {
	for _, v := range []string{"8.4", "8.5", "8.3", "8.2"} {
		if _, err := os.Stat(phpDaemonPath(v)); err == nil {
			return v
		}
	}
	return "8.4"
}
