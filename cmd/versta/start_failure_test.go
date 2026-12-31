package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/shqingda/versta/host/store"
)

func TestDiagnosticErrorOmitsContent(t *testing.T) {
	const body = "private request and response"
	const key = "sk-fixture-test-secret"
	cause := &os.PathError{Op: "open", Path: "/private/" + body, Err: syscall.EACCES}
	wrapped := fmt.Errorf("Authorization: Bearer %s: %w", key, cause)
	for _, err := range []error{cause, wrapped, errors.New(body + "\n" + key)} {
		got := diagnosticError(err)
		if got == "" || strings.Contains(got, key) || strings.Contains(got, body) || strings.Contains(got, "/private/") {
			t.Fatal("diagnostic retained private content or was empty")
		}
	}
	if !strings.Contains(diagnosticError(wrapped), "errno") {
		t.Fatal("lost the system error code")
	}
}

// A transient store failure on first launch after an update must not leave
// the runtime lock held or change the existing draft. No desktop or provider.
func TestUpgradeRestartAfterStoreFailure(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("VERSTA_DEMO_MODE", "offline")
	t.Setenv("VERSTA_OGMA_CMD", "/usr/bin/false")
	fixture := filepath.Join(root, "fixture.mjs")
	if err := os.WriteFile(fixture, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VERSTA_DEMO_FIXTURE", fixture)
	path := filepath.Join(dataDir(root), "versta.db")
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if err := db.CreateSession(ctx, store.Session{ID: "s", Title: "Existing", Cwd: root}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetSetting(ctx, store.DraftKey("s"), []byte("saved draft")); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	// Prevent SQLite from opening its journal, without modifying the database.
	blocker := path + "-wal"
	if err := os.Mkdir(blocker, 0700); err != nil {
		t.Fatal(err)
	}
	if _, stop, err := startOgma(root); err == nil {
		stop()
		t.Fatal("expected journal error")
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		_, stop, err := startOgma(root)
		if err != nil {
			t.Fatal(err)
		}
		stop()
	}
	restored, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if s, err := restored.GetSession(ctx, "s"); err != nil || s.Title != "Existing" {
		t.Fatalf("lost session after failed startup: %v", err)
	}
	if draft, _, err := restored.DraftSnapshot(ctx, "s"); err != nil || draft != "saved draft" {
		t.Fatalf("lost draft after failed startup: %v", err)
	}
}
