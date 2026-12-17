package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveArgCwd(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := resolveArgCwd("--help", ""); got != "" {
		t.Fatalf("flag --help became cwd %q", got)
	}
	if got := resolveArgCwd("-psn_0_12345", "/fallback"); got != "/fallback" {
		t.Fatalf("LaunchServices flag became cwd %q", got)
	}
	if got := resolveArgCwd(filepath.Join(dir, "does-not-exist"), "/fallback"); got != "/fallback" {
		t.Fatalf("missing dir became cwd %q", got)
	}
	if got := resolveArgCwd(file, "/fallback"); got != "/fallback" {
		t.Fatalf("regular file became cwd %q", got)
	}
	if got := resolveArgCwd(dir, "/fallback"); got != dir {
		t.Fatalf("valid dir got %q, want %q", got, dir)
	}
}
