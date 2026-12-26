package system

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileAtomicReplacesWhole(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "conf")
	if err := os.WriteFile(p, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(p, []byte("new-content"), 0644); err != nil {
		t.Fatalf("atomic write: %v", err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "new-content" {
		t.Fatalf("got %q want %q", got, "new-content")
	}
	// No leftover temp files beside it.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("expected only the target file, found %d entries", len(entries))
	}
}
