package oldserver

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Found is what a server has.
type Found struct {
	Panel string // the name of its panel
	Sites []Site
}

// Site is a website of the old server.
type Site struct {
	Domain  string
	Host    string // its name on the old server, when that is another one
	Aliases []string
	// Folder is copied to Into, a folder below the one of the website here. Docroot
	// is what the web server shows, also below the folder of the website.
	Folder, Into, Docroot string
	OldNames              []string // other names of Folder there, through links
	Only                  []string // what is copied of Folder, when that is not everything
	Skip                  []string // and what is not
	PHP                   string
	Size                  int64
	Databases             []Database
	Jobs                  []Job
	Cert, Key             string // files of its certificate
	Renews                bool   // that one is from Let's Encrypt
	HTTPS                 bool   // it answers there, with or without a real certificate
	Not                   string // why it cannot be copied
	Suspended             bool
	Settings              Settings
	Notes                 []string // what cannot come along
}

// Settings are those that hostQ has too.
type Settings struct {
	Cache, Smart, WebP, Apache, Locked, FreePrograms, Redis bool
	CacheMin                                                int
	Extensions                                              []string
	PHPIni, WebRules, Nginx                                 string
	App                                                     *App // nil for an ordinary website
	NoPHP                                                   bool
}

// App says how a website runs that is a program in Node.js or Python.
type App struct {
	Kind, Version, Start string   // Start is empty when the old panel does not know it
	Env                  []string `json:"env"`
	MemMB                int
	OldPort              int
}

type Database struct {
	Name  string
	Size  int64
	Users []User
}

// User can sign in to a database. Its password is known when a settings file of the
// website has it, otherwise there is only the checksum. Neither is ever stored here.
type User struct {
	Name     string
	Password string `json:"-"`
	Hash     string `json:"-"`
}

// Job is a scheduled task.
type Job struct{ Name, Schedule, Command string }

// helpers are functions for the scripts below. Every line that they print starts
// with what it is about.
const helpers = dbLogin + `file() { [ -f "$1" ] && [ "$(stat -c %s -- "$1")" -le 300000 ] && printf 'file\t%s\t%s\n' "$(printf %s "$1" | base64 -w0)" "$(base64 -w0 < "$1")"; return 0; }
sql() { local c; c=$(command -v mariadb || command -v mysql) || return 0; "$c" "${login[@]}" -N -B -e "$2" 2>/dev/null | sed "s/^/$1\t/"; return 0; }
databases() {
  sql db "SELECT s.schema_name, COALESCE(SUM(t.data_length+t.index_length),0) FROM information_schema.schemata s LEFT JOIN information_schema.tables t ON t.table_schema=s.schema_name GROUP BY s.schema_name"
  sql grant "SELECT Db, User FROM mysql.db WHERE User<>''"
  sql user "SELECT User, plugin, authentication_string FROM mysql.user WHERE User<>''"
}
`

// dbLogin is for a panel where root needs a password to open the databases. It gets
// into the environment, where other users cannot see it.
const dbLogin = `login=()
if [ -d /home/clp ] && command -v clpctl >/dev/null; then
  m=$(clpctl db:show:master-credentials 2>/dev/null)
  v() { sed -n "s/^| $1 *| \(.*[^ ]\) *|\$/\1/p" <<<"$m" | head -n1; }
  MYSQL_PWD=$(v Password); [ -n "$MYSQL_PWD" ] && export MYSQL_PWD && login=("-h$(v Host)" "-P$(v Port)" "-u$(v 'User Name')")
elif [ -r /usr/local/ispconfig/server/lib/mysql_clientdb.conf ] && command -v php >/dev/null; then
  v() { php -n -r 'error_reporting(0); include "/usr/local/ispconfig/server/lib/mysql_clientdb.conf"; echo ${"clientdb_" . $argv[1]};' -- "$1" 2>/dev/null; }
  MYSQL_PWD=$(v password); [ -n "$MYSQL_PWD" ] && export MYSQL_PWD && login=("-h$(v host)" "-u$(v user)")
fi
`

// facts is what a script told.
type facts struct {
	files  map[string]string
	lines  map[string][][]string // by their first word
	hashes map[string]string     // checksums of the passwords of database users
}

func readFacts(out string) facts {
	f := facts{files: map[string]string{}, lines: map[string][][]string{}, hashes: map[string]string{}}
	for _, line := range strings.Split(out, "\n") {
		part := strings.Split(line, "\t")
		if part[0] == "file" && len(part) == 3 {
			name, err1 := base64.StdEncoding.DecodeString(part[1])
			data, err2 := base64.StdEncoding.DecodeString(part[2])
			if err1 == nil && err2 == nil {
				f.files[string(name)] = string(data)
			}
			continue
		}
		f.lines[part[0]] = append(f.lines[part[0]], part[1:])
	}
	for _, u := range f.lines["user"] {
		if len(u) == 3 && u[1] == "mysql_native_password" && nativeHashRe.MatchString(u[2]) {
			f.hashes[u[0]] = u[2]
		}
	}
	return f
}

var nativeHashRe = regexp.MustCompile(`^\*[0-9A-F]{40}$`)

// NativeHash is how MariaDB stores a password.
func NativeHash(password string) string {
	one := sha1.Sum([]byte(password))
	two := sha1.Sum(one[:])
	return "*" + strings.ToUpper(hex.EncodeToString(two[:]))
}

// serverDatabases belong to the database server or to a panel.
var serverDatabases = map[string]bool{"information_schema": true, "performance_schema": true, "mysql": true, "sys": true, "phpmyadmin": true}

// database describes one database. words are the texts in the settings files of the
// website: one of them is usually the password.
func (f facts) database(name string, words map[string]bool) (Database, bool) {
	db := Database{Name: name}
	found := false
	for _, l := range f.lines["db"] {
		if len(l) == 2 && l[0] == name && !serverDatabases[strings.ToLower(name)] {
			db.Size, _ = strconv.ParseInt(l[1], 10, 64)
			found = true
		}
	}
	seen := map[string]bool{"root": true, "phpmyadmin": true}
	for _, g := range f.lines["grant"] {
		if len(g) != 2 || seen[g[1]] || !grantFits(g[0], name) {
			continue
		}
		seen[g[1]] = true
		u := User{Name: g[1], Hash: f.hashes[g[1]]}
		for w := range words {
			if u.Hash != "" && NativeHash(w) == u.Hash {
				u.Password = w
			}
		}
		db.Users = append(db.Users, u)
	}
	// The user that the website signs in with comes first.
	sort.SliceStable(db.Users, func(i, j int) bool { return words[db.Users[i].Name] && !words[db.Users[j].Name] })
	return db, found
}

// grantFits compares a database with the name in a grant, where \_ is a plain _.
// The client shows the backslash twice.
func grantFits(grant, db string) bool {
	return strings.ReplaceAll(strings.ReplaceAll(grant, `\\`, `\`), `\`, "") == db
}

var (
	quotedRe = regexp.MustCompile(`'((?:[^'\\\n]|\\.){1,200})'|"((?:[^"\\\n]|\\.){1,200})"`)
	envRe    = regexp.MustCompile(`(?m)^\s*[A-Z_][A-Z0-9_]*\s*=[ \t]*([^\s'"#]{1,200})`)
	slashRe  = regexp.MustCompile(`\\(.)`)
)

// wordsIn collects the values in a settings file, whatever kind of file it is.
func wordsIn(text string, words map[string]bool) {
	for _, m := range quotedRe.FindAllStringSubmatch(text, 5000) {
		words[slashRe.ReplaceAllString(m[1]+m[2], "$1")] = true
	}
	for _, m := range envRe.FindAllStringSubmatch(text, 5000) {
		words[m[1]] = true
	}
}

// settingsFiles are where websites keep the name of their database, in the folder
// that is shown and in the one above it.
const (
	settingsNames = "wp-config.php .env config.php configuration.php settings.php includes/config.php config/database.php app/etc/env.php sites/default/settings.php .htaccess"
	settingsFiles = `for d in "$root" "${root%/*}"; do for n in ` + settingsNames + `; do file "$d/$n"; done; done
`
)

// Look finds out which panel the old server has, and its websites.
func (s Server) Look(ctx context.Context) (Found, error) {
	out, err := s.run(ctx, `[ "$(id -u)" = 0 ] || exit 1; [ -d /etc/hostq ] && echo hostq; [ -d /home/clp ] && echo cloudpanel; [ -d /usr/local/ispconfig ] && echo ispconfig; echo end`)
	if err != nil {
		return Found{}, err
	}
	switch panel, _, _ := strings.Cut(out, "\n"); panel {
	case "hostq":
		sites, err := s.lookHostQ(ctx)
		return Found{Panel: "hostQ", Sites: sites}, err
	case "cloudpanel":
		sites, err := s.lookCloudPanel(ctx)
		return Found{Panel: "CloudPanel", Sites: sites}, err
	case "ispconfig":
		sites, err := s.lookISPConfig(ctx)
		return Found{Panel: "ISPConfig", Sites: sites}, err
	}
	return Found{}, errors.New("hostQ, CloudPanel and ISPConfig were not found on the old server. Websites of other panels cannot be moved yet")
}
