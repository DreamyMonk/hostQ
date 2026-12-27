package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUninstall(t *testing.T) {
	for _, c := range []struct {
		name, typed string
		args        []string
		panel, data bool // are they still there?
	}{
		{"wrong word", "yes\n", nil, true, true},
		{"nobody answers", "", nil, true, true},
		{"the small word is not enough", "uninstall\n", []string{"--all"}, true, true},
		{"panel only", "uninstall\n", nil, false, true},
		{"everything", "delete everything\n", []string{"--all"}, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			a := &App{cfg: Config{DataDir: filepath.Join(dir, "data"), WebRoot: filepath.Join(dir, "www"), NginxSitesDir: filepath.Join(dir, "nginx")}}
			oldRoot, oldRun := tuneRoot, uninstallRun
			defer func() { tuneRoot, uninstallRun = oldRoot, oldRun }()
			tuneRoot = filepath.Join(dir, "server")
			ran := []string{}
			uninstallRun = func(name string, args ...string) error {
				ran = append(ran, name+" "+strings.Join(args, " "))
				return nil
			}
			files := map[string]string{
				"panel": onServer("/usr/local/bin/hostq-panel"), "backup": onServer("/var/backups/hostq/sites/a.zip"),
				"tasks": onServer("/etc/cron.d/hostq-user-jobs"), "settings": filepath.Join(a.cfg.DataDir, "admin.json"),
				"other": onServer("/usr/local/bin/wp"), "website": filepath.Join(a.cfg.WebRoot, "not-hostq", "index.html"),
			}
			for _, f := range files {
				_ = os.MkdirAll(filepath.Dir(f), 0755)
				if err := os.WriteFile(f, []byte("x"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var out strings.Builder
			_ = a.runUninstall(c.args, strings.NewReader(c.typed), &out) // there is no Nginx to test here
			for name, want := range map[string]bool{"panel": c.panel, "backup": c.data, "tasks": c.data, "settings": c.data, "other": true, "website": true} {
				if _, err := os.Stat(files[name]); (err == nil) != want {
					t.Errorf("%s: there = %v, want %v\n%s", name, err == nil, want, out.String())
				}
			}
			if c.panel != (len(ran) == 0) {
				t.Errorf("these were started: %q", ran)
			}
		})
	}
	a := &App{cfg: Config{DataDir: t.TempDir()}}
	if err := a.runUninstall([]string{"--al"}, strings.NewReader("uninstall\n"), &strings.Builder{}); err == nil {
		t.Error("a mistyped option must do nothing")
	}
}

func TestPanelPorts(t *testing.T) {
	status := "22/tcp   ALLOW   Anywhere   # SSH\n8090/tcp   ALLOW   Anywhere   # hostQ\n8090/tcp (v6)   ALLOW   Anywhere (v6)   # hostQ\n"
	if got := strings.Join(panelPorts(status), ","); got != "8090/tcp" {
		t.Errorf("ports %q", got)
	}
}
