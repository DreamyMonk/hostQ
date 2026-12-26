package panel

import (
	"os"
	"os/exec"
	"strings"

	"github.com/DreamyMonk/hostQ/scripts"
)

// MariaDB 11+ renamed its client tools: the packages ship `mariadb` and
// `mariadb-dump`, and the classic `mysql` / `mysqldump` names only exist when
// the optional *-compat packages are installed. Always resolve the name here
// rather than hard-coding it, so backups and database management work on every
// supported version.

// mysqlBin returns the SQL client command available on this server.
func mysqlBin() string { return firstBin("mariadb", "mysql") }

// mysqldumpBin returns the dump command available on this server.
func mysqldumpBin() string { return firstBin("mariadb-dump", "mysqldump") }

// firstBin returns the first name found on PATH, or the last one so callers
// get a readable "not found" error for the familiar name.
func firstBin(names ...string) string {
	for _, n := range names {
		if _, err := exec.LookPath(n); err == nil {
			return n
		}
	}
	return names[len(names)-1]
}

// mariadbScript is shared with install.sh, which runs it before the panel
// binary exists. Embedding it means `hostq upgrade-mariadb` always matches the
// running panel version.
var mariadbScript = scripts.MariaDB

// runMariaDBUpgrade moves an existing server to the current MariaDB LTS series.
// Operator-initiated only: it is never called at boot, by cron or by the UI.
func runMariaDBUpgrade(args []string) error {
	script := strings.ReplaceAll(mariadbScript, "\r\n", "\n")
	cmd := exec.Command("bash", append([]string{"-c", script, "hostq-mariadb", "upgrade"}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
