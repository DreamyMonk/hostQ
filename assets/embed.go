// Package assets holds the files that hostQ puts into websites.
package assets

import _ "embed"

var (
	//go:embed visitor-page.html
	VisitorPage string // what visitors see where there are no pages, see visitorpages.go

	//go:embed blank-site-v0.26.html
	OldBlankSite string // the first page of a website that hostQ v0.26 or older made

	//go:embed hostq-cache.php
	CachePlugin string // the WordPress plugin that empties the page cache

	//go:embed hostq-speed.php
	SpeedPlugin string // the WordPress plugin with the switches of the page Speed

	//go:embed hostq-measure.php
	MeasurePlugin string // is in a WordPress for some seconds to find slow plugins

	//go:embed hostq-copy.php
	CopyPlugin string // the WordPress plugin that keeps a test copy quiet

	//go:embed hostq-lock.php
	LockPlugin string // the WordPress plugin of websites with locked code
)
