package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestFileTokens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ogma", "mcp-credentials.json")
	f := &fileTokens{path: path}
	if _, err := f.Get("a"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("no sign-in: %v", err)
	}
	if err := errors.Join(f.Delete("a"), f.Set("a", []byte("one")), f.Set("b", []byte("two")), f.Delete("a")); err != nil {
		t.Fatal(err)
	}
	again := &fileTokens{path: path}
	if b, err := again.Get("b"); err != nil || string(b) != "two" {
		t.Fatalf("after a restart: %q, %v", b, err)
	}
	if _, err := again.Get("a"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a deleted sign-in: %v", err)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("others can read it: %v %v", st, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.Set("c", nil); err == nil {
		t.Fatal("replaced a damaged file")
	}
}
