package siteuser

import (
	"path/filepath"
	"testing"
)

func TestSiteTop(t *testing.T) {
	old := WebRoot
	WebRoot = filepath.FromSlash("/var/www")
	defer func() { WebRoot = old }()
	for in, want := range map[string]string{
		"/var/www/one.example/htdocs/a": "/var/www/one.example", "/var/www/one.example": "/var/www/one.example",
		"/var/www": "", "/": "", "/var/www2/x": "", "/var/www/../etc": "",
	} {
		if got := Top(filepath.FromSlash(in)); got != filepath.FromSlash(want) {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
