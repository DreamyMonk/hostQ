package ui

import (
	"html/template"
	"regexp"
	"strings"
	"testing"
)

func TestPagesParse(t *testing.T) {
	none := func(...interface{}) string { return "" }
	pages, err := Parse(template.FuncMap{"has": none, "missing": none, "svcicon": none, "humanBytes": none, "asroot": none, "ago": none, "sentence": none})
	if err != nil {
		t.Fatal(err)
	}
	// Every part that a page uses exists, and has one place only.
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`{{define "([\w-]+)"}}`).FindAllStringSubmatch(Source(), -1) {
		if seen[m[1]] {
			t.Errorf("%q is there twice", m[1])
		}
		seen[m[1]] = true
	}
	for _, m := range regexp.MustCompile(`{{template "([\w-]+)"`).FindAllStringSubmatch(Source(), -1) {
		if pages.Lookup(m[1]) == nil {
			t.Errorf("there is no %q", m[1])
		}
	}
	if len(seen) < 90 {
		t.Errorf("only %d parts", len(seen))
	}
}

func TestSharedFilesAreComplete(t *testing.T) {
	for _, f := range assets {
		if strings.Contains(string(f.body), "{{") || strings.Contains(string(f.body), "\r") || len(f.body) < 20000 {
			t.Errorf("%s is not complete", f.name)
		}
	}
}

// The rules for the browser refuse scripts inside a tag.
func TestNoHandlersInTags(t *testing.T) {
	if found := regexp.MustCompile(`<[^>]*\son[a-z]+=`).FindString(Source()); found != "" {
		t.Errorf("the browser would refuse this handler: %s", found)
	}
}

// A form inside a form is dropped by browsers, which silently disconnects the
// buttons after it.
func TestNoNestedForms(t *testing.T) {
	for _, def := range strings.Split(Source(), "{{define ")[1:] {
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
	for _, m := range regexp.MustCompile(`{{tico "([a-z]+)"}}`).FindAllStringSubmatch(Source(), -1) {
		if !HasToolIcon(m[1]) {
			t.Errorf("no tool icon %q", m[1])
		}
	}
	for _, m := range regexp.MustCompile(`{{icon "([a-zA-Z]+)"}}`).FindAllStringSubmatch(Source(), -1) {
		if !HasIcon(m[1]) {
			t.Errorf("no icon %q", m[1])
		}
	}
}
