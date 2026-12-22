package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestP4FilePreviewImageAndSearch(t *testing.T) {
	// 1. 512 KiB text preview & image preview data URL.
	dir := t.TempDir()
	bigText := strings.Repeat("a", 300<<10) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), []byte(bigText), 0o600); err != nil {
		t.Fatal(err)
	}
	p := readPreview(dir, "big.txt", false)
	if p.Note != "" || len(p.Lines) != 1 || len(p.Lines[0]) != 300<<10 {
		t.Fatalf("300 KiB text should not be truncated under 512 KiB limit: note=%q lines=%d", p.Note, len(p.Lines))
	}
	if err := os.WriteFile(filepath.Join(dir, "img.png"), png, 0o600); err != nil {
		t.Fatal(err)
	}
	imgPrev := readPreview(dir, "img.png", false)
	if !strings.HasPrefix(imgPrev.ImageData, "data:image/png;base64,") {
		t.Fatalf("expected image preview data URL, got %+v", imgPrev)
	}

	// 2. searchProjectFiles must exclude .gocache, node_modules, and cache dirs.
	for _, rel := range []string{
		".gocache/00/abcdef1234",
		"node_modules/pkg/index.js",
		"dist/bundle.js",
		"src/app.go",
	} {
		full := filepath.Join(dir, rel)
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		_ = os.WriteFile(full, []byte("x"), 0o600)
	}
	found := searchProjectFiles(dir, "", 50)
	for _, p := range found {
		if strings.Contains(p, ".gocache") || strings.Contains(p, "node_modules") || strings.Contains(p, "dist/") {
			t.Fatalf("cache/dependency path leaked into file search: %q", p)
		}
	}
	if !strings.Contains(strings.Join(found, ","), "src/app.go") {
		t.Fatalf("expected src/app.go in search results, got %v", found)
	}
}
