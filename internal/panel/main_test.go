package panel

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

func readRepoFile(t *testing.T, parts ...string) string {
	data, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, parts...)...))
	if err != nil {
		t.Fatalf("read %v: %v", parts, err)
	}
	return string(data)
}

func TestDeploymentScripts(t *testing.T) {
	setup := readRepoFile(t, "install.sh")
	update := readRepoFile(t, "scripts", "hostq-update.sh")

	for name, content := range map[string]string{"install.sh": setup, "hostq-update.sh": update} {
		if !strings.Contains(content, "go build") {
			t.Fatalf("%s must build the panel", name)
		}
	}
	if !strings.Contains(setup, "hostq-panel.service") {
		t.Fatal("install script must install hostq-panel.service")
	}
	if !strings.Contains(update, "systemctl restart hostq-panel") {
		t.Fatal("hostq-update must restart the panel service")
	}
}

func TestPanelIncludesCoreHostingModules(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	source := b.String()
	required := []string{
		"func (a *App) wordpress",
		"func (a *App) php",
		"func (a *App) ssl",
		"CREATE DATABASE IF NOT EXISTS",
		"DROP DATABASE IF EXISTS",
		"removeBrokenNginxSSL",
		"blockedFileName",
		"hostq_session",
		"bcrypt.CompareHashAndPassword",
	}
	for _, needle := range required {
		if !strings.Contains(source, needle) {
			t.Fatalf("panel missing %q", needle)
		}
	}
}

func TestShortName(t *testing.T) {
	dir := t.TempDir()
	program, link := filepath.Join(dir, "hostq-panel"), filepath.Join(dir, "hostq")
	if err := shortName(program, link); err != nil || system.FileExists(link) {
		t.Error("a name for nothing", err)
	}
	put(t, program, "x")
	if err := os.Symlink(program, filepath.Join(dir, "try")); err != nil {
		t.Skip("no links here")
	}
	if err := shortName(program, link); err != nil || !system.FileExists(link) {
		t.Error("no short name", err)
	}
	_ = os.Remove(link)
	put(t, link, "somebody else's")
	if err := shortName(program, link); err != nil {
		t.Error(err)
	}
	if data, _ := os.ReadFile(link); string(data) != "somebody else's" {
		t.Error("another program was replaced")
	}
}

// sudo on Rocky Linux and AlmaLinux does not look in /usr/local/bin.
func TestSudoFindsHostQ(t *testing.T) {
	if len(sudoLinks(distro.Debian)) != 0 {
		t.Error("Debian needs no second name")
	}
	links := sudoLinks(distro.RHEL)
	for _, name := range []string{"hostq", "hostq-panel", "hostq-update"} {
		if links["/usr/bin/"+name] != "/usr/local/bin/"+name {
			t.Errorf("%s: %q", name, links["/usr/bin/"+name])
		}
	}
	// The sign-in page shows the command that works here.
	app := updateTestApp(t)
	w := httptest.NewRecorder()
	app.render(w, "login", map[string]any{"Title": "Sign in", "Host": "panel.test"})
	if want := `<code class="mono">` + distro.AsRoot("hostq reset-password") + "</code>"; !strings.Contains(w.Body.String(), want) {
		t.Errorf("not on the sign-in page: %s", want)
	}
}
