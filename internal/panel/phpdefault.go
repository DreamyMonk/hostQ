package panel

import (
	"os"
	"path/filepath"
)

// phpFPMDir is where Debian and Ubuntu install the php-fpmX.Y daemons.
var phpFPMDir = "/usr/sbin"

// defaultPHPVersion picks the PHP version for new sites: 8.4 when installed,
// otherwise the newest one that is. Assuming 8.4 would give every new site a
// 502 on a server that does not have it.
func defaultPHPVersion() string {
	for _, v := range []string{"8.4", "8.5", "8.3", "8.2"} {
		if _, err := os.Stat(filepath.Join(phpFPMDir, "php-fpm"+v)); err == nil {
			return v
		}
	}
	return "8.4"
}
