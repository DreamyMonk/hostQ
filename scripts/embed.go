// Package scripts holds the shell scripts that the panel brings along. The
// installer and the updater run some of them from this folder too, also those of
// earlier versions, so their names must stay.
package scripts

import _ "embed"

var (
	//go:embed hostq-update.sh
	Update string

	//go:embed hostq-mariadb.sh
	MariaDB string

	//go:embed hostq-php-source.sh
	PHPSource string

	//go:embed hostq-swap.sh
	Swap string
)
