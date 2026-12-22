package store

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestTidy(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, now := t.Context(), time.Now()

	// As databases of earlier versions have them, with rows.
	if _, err := s.db.Exec(`CREATE TABLE change_blobs (hash TEXT PRIMARY KEY, data BLOB NOT NULL) WITHOUT ROWID;
		CREATE TABLE file_changes (id INTEGER PRIMARY KEY, before_hash TEXT REFERENCES change_blobs(hash));
		INSERT INTO change_blobs VALUES ('h', 'x'); INSERT INTO file_changes VALUES (1, 'h')`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"old", "new"} {
		if err := s.ClaimCommand(ctx, Receipt{ID: id, Method: "m", Status: "completed"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec(`UPDATE receipts SET at=? WHERE id='old'`, now.Add(-keepReceipts-time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	for name, days := range map[string]int{
		".versta.db.upgrade-1.bak": 90, ".versta.db.upgrade-2.bak": 60, ".versta.db.upgrade-3": 40,
		".versta.db.upgrade-4": 0, "mine.bak": 90, ".other.db.upgrade-1.bak": 90,
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		at := now.AddDate(0, 0, -days)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}

	for range 2 { // again with nothing left to do
		if err := s.Tidy(ctx, now); err != nil {
			t.Fatal(err)
		}
	}
	var receipts, keys, tables int
	if err := s.db.QueryRow(`SELECT (SELECT count(*) FROM receipts), (SELECT count(*) FROM command_keys),
		(SELECT count(*) FROM sqlite_schema WHERE name IN ('file_changes','change_blobs'))`).Scan(&receipts, &keys, &tables); err != nil {
		t.Fatal(err)
	}
	if receipts != 1 || keys != 1 || tables != 0 {
		t.Errorf("%d receipts, %d keys, %d tables left", receipts, keys, tables)
	}
	if _, err := s.GetReceipt(ctx, "new"); err != nil {
		t.Errorf("the new receipt: %v", err)
	}
	var left []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if e.Name() != "versta.db" && e.Name() != "versta.db-wal" && e.Name() != "versta.db-shm" {
			left = append(left, e.Name())
		}
	}
	// The newest whole copy stays, however old.
	if want := []string{".other.db.upgrade-1.bak", ".versta.db.upgrade-2.bak", ".versta.db.upgrade-4", "mine.bak"}; !slices.Equal(left, want) {
		t.Errorf("files left: %v", left)
	}
}
