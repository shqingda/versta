package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"
)

const (
	// A client asks for a receipt when it reconnects, never weeks later.
	keepReceipts = 30 * 24 * time.Hour
	keepBackups  = 30 * 24 * time.Hour
)

// Tidy removes what nothing reads any more: old receipts, the tables of file
// changes that Ogma keeps itself now, and old copies made before upgrades.
func (s *Store) Tidy(ctx context.Context, now time.Time) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM receipts WHERE at<?`, now.Add(-keepReceipts).UnixMilli())
	// file_changes refers to change_blobs, so it goes first.
	for _, table := range []string{"file_changes", "change_blobs"} {
		_, e := s.db.ExecContext(ctx, `DROP TABLE IF EXISTS `+table)
		err = errors.Join(err, e)
	}
	return errors.Join(err, s.tidyBackups(now))
}

// tidyBackups keeps the newest copy whatever its age, and removes the others
// once they are old, along with what an interrupted copy left.
func (s *Store) tidyBackups(now time.Time) error {
	if s.path == ":memory:" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Dir(s.path))
	if err != nil {
		return err
	}
	old := map[string]time.Time{}
	newest := ""
	for _, e := range entries {
		// The names that prepareUpgrade gives.
		whole, _ := filepath.Match("."+filepath.Base(s.path)+".upgrade-*.bak", e.Name())
		partial, _ := filepath.Match("."+filepath.Base(s.path)+".upgrade-*", e.Name())
		info, err := e.Info()
		if err != nil || !partial || !info.Mode().IsRegular() {
			continue
		}
		old[e.Name()] = info.ModTime()
		if whole && (newest == "" || info.ModTime().After(old[newest])) {
			newest = e.Name()
		}
	}
	for name, at := range old {
		if name != newest && now.Sub(at) > keepBackups {
			err = errors.Join(err, os.Remove(filepath.Join(filepath.Dir(s.path), name)))
		}
	}
	return err
}
