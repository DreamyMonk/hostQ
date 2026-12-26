package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/system"
)

func TestBlankSite(t *testing.T) {
	page := blankSitePage("my-shop.co.uk")
	if strings.Contains(page, "example.com") || strings.Count(page, "my-shop.co.uk") != 2 || !strings.Contains(page, "--letters:13") {
		t.Errorf("the domain is not filled in:\n%s", page)
	}
	if strings.Contains(page, "http") {
		t.Error("the starter page must not load anything from elsewhere")
	}
	root := t.TempDir()
	if err := writeBlankSite(root, "a.com"); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(root, "index.html")
	if data, _ := os.ReadFile(index); !strings.Contains(string(data), "<title>a.com</title>") {
		t.Error("no starter page was written")
	}
	// Existing pages are never touched.
	_ = os.WriteFile(index, []byte("mine"), 0644)
	_ = writeBlankSite(root, "a.com")
	if data, _ := os.ReadFile(index); string(data) != "mine" {
		t.Error("the owner's page was overwritten")
	}
	php := t.TempDir()
	_ = os.WriteFile(filepath.Join(php, "index.php"), nil, 0644)
	_ = writeBlankSite(php, "a.com")
	if system.FileExists(filepath.Join(php, "index.html")) {
		t.Error("a site with index.php does not need a starter page")
	}
}
