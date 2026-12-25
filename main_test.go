package main

import (
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve caller")
	}
	return filepath.Dir(file)
}

func TestLayoutTemplateParses(t *testing.T) {
	if _, err := template.New("hostq-test").Funcs(templateFuncs()).Parse(uiTemplates); err != nil {
		t.Fatalf("layout template must parse: %v", err)
	}
}

func readRepoFile(t *testing.T, parts ...string) string {
	data, err := os.ReadFile(filepath.Join(append([]string{repoRoot(t)}, parts...)...))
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
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "*.go"))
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

// A form inside a form is dropped by browsers, which silently disconnects the
// buttons after it.
func TestNoNestedForms(t *testing.T) {
	for _, def := range strings.Split(uiTemplates, "{{define ")[1:] {
		depth := 0
		for _, part := range strings.SplitAfter(def, ">") {
			if strings.Contains(part, "<form") {
				depth++
			}
			if strings.Contains(part, "</form>") {
				depth--
			}
			if depth > 1 {
				t.Fatalf("nested form in %.40q near %q", def, part)
			}
		}
	}
}

func TestStylesCoverToolIcons(t *testing.T) {
	for _, m := range regexp.MustCompile(`{{tico "([a-z]+)"}}`).FindAllStringSubmatch(layoutTemplate, -1) {
		if toolIcons[m[1]] == "" && brandIcons[m[1]] == "" {
			t.Errorf("no tool icon %q", m[1])
		}
	}
	for _, m := range regexp.MustCompile(`{{icon "([a-zA-Z]+)"}}`).FindAllStringSubmatch(uiTemplates, -1) {
		if lucideIcons[m[1]] == "" && brandIcons[m[1]] == "" {
			t.Errorf("no icon %q", m[1])
		}
	}
}

func TestShortName(t *testing.T) {
	dir := t.TempDir()
	program, link := filepath.Join(dir, "hostq-panel"), filepath.Join(dir, "hostq")
	if err := shortName(program, link); err != nil || fileExists(link) {
		t.Error("a name for nothing", err)
	}
	put(t, program, "x")
	if err := os.Symlink(program, filepath.Join(dir, "try")); err != nil {
		t.Skip("no links here")
	}
	if err := shortName(program, link); err != nil || !fileExists(link) {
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
