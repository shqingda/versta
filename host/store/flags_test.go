package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/proto"
)

// A database made before the sidebar's columns gains them, and keeping a
// session's flags leaves its time.
func TestFlags(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "versta.db")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(`CREATE TABLE sessions (id TEXT PRIMARY KEY, title TEXT NOT NULL DEFAULT '', cwd TEXT NOT NULL,
		account TEXT NOT NULL DEFAULT '', model TEXT NOT NULL DEFAULT '', effort TEXT NOT NULL DEFAULT '', mode TEXT NOT NULL DEFAULT 'ask',
		parent_id TEXT NOT NULL DEFAULT '', created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
		INSERT INTO sessions (id, cwd, created_at, updated_at) VALUES ('old', '/w', 1, 2)`); err != nil {
		t.Fatal(err)
	}
	old.Close()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".versta.db.upgrade-*.bak"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("backups %v: %v", backups, err)
	}
	snapshot, err := sql.Open("sqlite", "file:"+backups[0]+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer snapshot.Close()
	var id string
	if err := snapshot.QueryRow("SELECT id FROM sessions WHERE NOT EXISTS (SELECT 1 FROM pragma_table_info('sessions') WHERE name='pinned')").Scan(&id); err != nil || id != "old" {
		t.Fatalf("pre-upgrade snapshot: %v %q", err, id)
	}
	x, err := s.GetSession(ctx, "old")
	if err != nil || x.Pinned || x.Mark != "" {
		t.Fatalf("old session %+v, %v", x, err)
	}
	x.Pinned, x.Archived, x.Mark = true, true, "fail"
	if err := s.SetFlags(ctx, x); err != nil {
		t.Fatal(err)
	}
	y, _ := s.GetSession(ctx, "old")
	if !y.Pinned || !y.Archived || y.Mark != "fail" || !y.Updated.Equal(x.Updated) {
		t.Fatalf("flagged %+v", y)
	}
}

func TestDraftConflict(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	key := DraftKey("s")
	expected := proto.DraftRevision(nil)
	if err := s.SaveDraft(t.Context(), key, []byte("first"), expected); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveDraft(t.Context(), key, nil, expected); err == nil {
		t.Fatal("stale delete accepted")
	}
	if data, err := s.Setting(t.Context(), key); err != nil || string(data) != "first" {
		t.Fatalf("draft: %s %v", data, err)
	}
}
