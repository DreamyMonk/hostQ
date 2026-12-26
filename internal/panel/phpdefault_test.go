package panel

import (
	"os"
	"path/filepath"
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
