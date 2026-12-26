package panel

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// The system rotates the logs of Nginx, Apache and PHP once a day, whatever
// their size. A busy day, or an attack, can fill a small disk before that. The
// hourly backup run therefore also rotates any log that has grown too large.

const logCapBytes = 100 << 20

const logCapConf = `# hostQ managed: used every hour, and only for logs above 100 MB.
/var/log/nginx/*.log {
	size 100M
	rotate 14
	missingok
	notifempty
	compress
	delaycompress
	create 0640 www-data adm
	sharedscripts
	postrotate
		invoke-rc.d nginx rotate >/dev/null 2>&1 || true
	endscript
}
/var/log/apache2/*.log {
	size 100M
	rotate 14
	missingok
	notifempty
	compress
	delaycompress
	create 0640 root adm
	sharedscripts
	postrotate
		invoke-rc.d apache2 reload >/dev/null 2>&1 || true
	endscript
}
/var/log/php*-fpm.log {
	su root adm
	size 100M
	rotate 12
	missingok
	notifempty
	compress
	delaycompress
	sharedscripts
	postrotate
		for f in /usr/lib/php/php*-fpm-reopenlogs; do [ -x "$f" ] && "$f" || true; done
	endscript
}
`

func (a *App) capLogs() {
	large := false
	for _, pattern := range []string{"/var/log/nginx/*.log", "/var/log/apache2/*.log", "/var/log/php*-fpm.log"} {
		files, _ := filepath.Glob(pattern)
		for _, f := range files {
			if info, err := os.Stat(f); err == nil && info.Size() > logCapBytes {
				large = true
			}
		}
	}
	if !large {
		return
	}
	conf := filepath.Join(a.cfg.DataDir, "logrotate.conf")
	err := system.WriteFileAtomic(conf, []byte(logCapConf), 0600)
	if err == nil {
		var out []byte
		if out, err = exec.Command("logrotate", "-s", filepath.Join(a.cfg.DataDir, "logrotate.state"), conf).CombinedOutput(); err != nil {
			err = system.CommandError(out, err)
		}
	}
	if err != nil {
		log.Printf("large logs were not rotated: %v", err)
	}
}
