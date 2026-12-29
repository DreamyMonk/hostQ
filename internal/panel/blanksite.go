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

// blankSiteHTML is the starter page of a new website. It is a complete page
// for example.com, so it can be opened in a browser as it is.
var blankSiteHTML = assets.BlankSite

func blankSitePage(domain string) string {
	page := strings.Replace(blankSiteHTML, "--letters:11", "--letters:"+strconv.Itoa(len(domain)), 1)
	return strings.ReplaceAll(page, "example.com", html.EscapeString(domain))
}

// olderBlankSite gives the page of an older hostQ the colours of today, so that it is
// still known as a starter page.
var olderBlankSite = strings.NewReplacer("--blue:#1a8bc4", "--blue:#1f69f0", "--blue:#28aade", "--blue:#6ea2ff")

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
	return olderBlankSite.Replace(string(data)) == blankSitePage(strings.SplitN(title[1], "</title>", 2)[0])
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
