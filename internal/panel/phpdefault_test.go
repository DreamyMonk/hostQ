package panel

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultPHPVersion(t *testing.T) {
	old := phpFPMDir
	defer func() { phpFPMDir = old }()
	phpFPMDir = t.TempDir()
	if got := defaultPHPVersion(); got != "8.4" {
		t.Fatalf("nothing installed: got %s", got)
	}
	for _, step := range []struct{ install, want string }{{"8.2", "8.2"}, {"8.5", "8.5"}, {"8.4", "8.4"}} {
		if err := os.WriteFile(filepath.Join(phpFPMDir, "php-fpm"+step.install), nil, 0755); err != nil {
			t.Fatal(err)
		}
		if got := defaultPHPVersion(); got != step.want {
			t.Fatalf("after installing %s: got %s, want %s", step.install, got, step.want)
		}
	}
}

func TestCertHostnames(t *testing.T) {
	dns := map[string][]string{
		"example.com":       {"203.0.113.5", "2001:db8::5"},
		"www.example.com":   {"203.0.113.5"},
		"alias.example.net": {"203.0.113.5"},
		"moved.example.org": {"198.51.100.9"},
	}
	lookup := func(h string) ([]string, error) {
		if ips, ok := dns[h]; ok {
			return ips, nil
		}
		return nil, os.ErrNotExist
	}
	got := certHostnames("example.com", []string{"alias.example.net", "moved.example.org", "nodns.example.org", "www.example.com"}, lookup)
	want := []string{"example.com", "www.example.com", "alias.example.net"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := certHostnames("nodns.example.org", nil, lookup); !reflect.DeepEqual(got, []string{"nodns.example.org"}) {
		t.Fatalf("main domain must always be requested, got %v", got)
	}
}
