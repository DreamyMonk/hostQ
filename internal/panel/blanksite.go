package panel

import (
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/DreamyMonk/hostQ/assets"
	"github.com/DreamyMonk/hostQ/internal/siteuser"
)

// blankSitePage is the starter page of a new website.
func blankSitePage(domain string) string { return pageNew.page(domain, len(domain)) }

// olderBlankSitePage is the one that hostQ v0.26 and older made. It is still known as a
// starter page.
func olderBlankSitePage(domain string) string {
	page := strings.Replace(assets.OldBlankSite, "--letters:11", "--letters:"+strconv.Itoa(len(domain)), 1)
	return strings.ReplaceAll(page, "example.com", html.EscapeString(domain))
}

// isBlankSitePage reports whether a file is a starter page nobody has changed.
func isBlankSitePage(path string) bool {
	data, err := readPlain(path)
	if err != nil {
		return false
	}
	title := strings.SplitN(string(data), "<title>", 2)
	if len(title) != 2 {
		return false
	}
	domain := strings.SplitN(title[1], "</title>", 2)[0]
	return string(data) == blankSitePage(domain) || string(data) == olderBlankSitePage(domain)
}

// writeBlankSite puts the starter page in a new document root, unless the site
// already has a front page.
func writeBlankSite(root, domain string) error {
	for _, name := range []string{"index.html", "index.php"} {
		if _, err := os.Stat(filepath.Join(root, name)); err == nil {
			return nil
		}
	}
	index := filepath.Join(root, "index.html")
	if err := os.WriteFile(index, []byte(blankSitePage(domain)), 0644); err != nil {
		return err
	}
	siteuser.OwnerOf(root)(index)
	return nil
}
