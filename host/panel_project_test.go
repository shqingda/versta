package host

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// A project immediately after scaffolding, before its first commit.
func BenchmarkPanelProject(b *testing.B) {
	dir := b.TempDir()
	if err := gitCommand(b.Context(), dir, "init", "-q", "-b", "main").Run(); err != nil {
		b.Fatal(err)
	}
	const files = 1024
	for i := range files {
		path := filepath.Join(dir, fmt.Sprintf("item-%04d.go", i))
		if err := os.WriteFile(path, []byte("package example\n\nvar x = 1\n"), 0600); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		w, err := ReadPanelWorkspace(b.Context(), dir)
		if err != nil || w.Files != files || w.Added != 3*files {
			b.Fatalf("snapshot: %+v %v", w, err)
		}
	}
}
