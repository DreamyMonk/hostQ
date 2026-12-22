package main

import (
	_ "embed"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// blankSiteHTML is the starter page of a new website. It is a complete page
// for example.com, so it can be opened in a browser as it is.
//
//go:embed assets/blank-site.html
var blankSiteHTML string

func blankSitePage(domain string) string {
	page := strings.Replace(blankSiteHTML, "--letters:11", "--letters:"+strconv.Itoa(len(domain)), 1)
	return strings.ReplaceAll(page, "example.com", html.EscapeString(domain))
}

// writeBlankSite puts the starter page in a new document root, unless the site
// already has a front page.
func writeBlankSite(root, domain string) error {
	for _, name := range []string{"index.html", "index.php"} {
		if _, err := os.Stat(filepath.Join(root, name)); err == nil {
			return nil
		}
	}
	return os.WriteFile(filepath.Join(root, "index.html"), []byte(blankSitePage(domain)), 0644)
}
