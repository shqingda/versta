package view

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestP4FilePreviewImageAndBrowserExtras(t *testing.T) {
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

	// 2. Browser history, suggestions, selective clear, and HTTP fallback snapshot.
	var bh BrowserHistoryStore
	bh.RecordVisit("https://example.com/docs", "Example Docs")
	bh.RecordVisit("https://versta.local/app", "Versta App")
	bh.RecordDownload(BrowserDownloadEntry{ID: "d1", Name: "report.pdf", URL: "https://example.com/report.pdf", Path: "/tmp/report.pdf"})
	if got := bh.Suggest("docs", 5); len(got) != 1 || got[0].Title != "Example Docs" {
		t.Fatalf("Suggest: %+v", got)
	}
	bh.DeleteVisit("https://example.com/docs")
	if got := bh.Suggest("", 5); len(got) != 1 {
		t.Fatalf("after DeleteVisit: %+v", got)
	}
	bh.ClearSelective(true, false)
	if len(bh.Suggest("", 5)) != 0 || len(bh.Downloads()) != 1 {
		t.Fatalf("selective clear failed: history=%d downloads=%d", len(bh.Suggest("", 5)), len(bh.Downloads()))
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte("<html><head><title>Snap Title</title></head><body>Hello Snapshot</body></html>"))
	}))
	defer ts.Close()
	snap := FetchBrowserSnapshot(context.Background(), ts.URL)
	if snap.Status != http.StatusTeapot || snap.Title != "Snap Title" || !strings.Contains(snap.Text, "Hello Snapshot") {
		t.Fatalf("FetchBrowserSnapshot: %+v", snap)
	}

	// 3. searchProjectFiles must exclude .gocache, node_modules, and cache dirs.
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
