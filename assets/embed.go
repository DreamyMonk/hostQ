// Package assets holds the files that hostQ puts into websites.
package assets

import _ "embed"

var (
	//go:embed blank-site.html
	BlankSite string // the first page of a new website

	//go:embed hostq-cache.php
	CachePlugin string // the WordPress plugin that empties the page cache

	//go:embed hostq-lock.php
	LockPlugin string // the WordPress plugin of websites with locked code
)
