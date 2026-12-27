package panel

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// docs/STRUCTURE.md is of no use when it forgets files or names old ones.
func TestStructureIsWrittenDown(t *testing.T) {
	doc := readFile(t, "../../docs/STRUCTURE.md")
	_, doc, _ = strings.Cut(doc, "\n## internal/panel")
	known := map[string]bool{}
	for _, m := range regexp.MustCompile("`([a-z0-9_*]+\\.go)`").FindAllStringSubmatch(doc, -1) {
		found, _ := filepath.Glob(m[1])
		if len(found) == 0 {
			t.Errorf("%s does not exist", m[1])
		}
		for _, f := range found {
			known[f] = true
		}
	}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if !strings.HasSuffix(f, "_test.go") && !known[f] {
			t.Errorf("%s is missing in docs/STRUCTURE.md", f)
		}
	}
}
