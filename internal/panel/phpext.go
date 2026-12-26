package panel

import "regexp"

// commonPHPExtensions is the curated set surfaced on the panel for one-click
// install even when the apt package isn't on disk yet. Each one is available
// on Ubuntu/Debian as php<ver>-<name>.
var commonPHPExtensions = []string{
	"bcmath", "bz2", "curl", "gd", "gmp",
	"imagick", "imap", "intl",
	"ldap", "mbstring", "memcached", "mongodb", "mysql",
	"opcache", "pgsql", "redis", "soap", "sqlite3",
	"tidy", "xdebug", "xml", "xsl", "zip",
}

var phpExtRe = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)
