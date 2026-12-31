package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/shqingda/versta/proto"
)

func revisionCheckKey(id string) string { return "revision-check:" + id }

// Starting a new test invalidates any old pass immediately, including across
// a crash. A later test or session deletion prevents an old writer winning.
func (s *Store) BeginRevisionCheck(ctx context.Context, id, cwd string) ([]byte, error) {
	token := []byte(rand.Text())
	r, err := s.db.ExecContext(ctx, `INSERT INTO settings(key,value)
		SELECT ?,? FROM sessions WHERE id=? AND cwd=?
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, revisionCheckKey(id), token, id, cwd)
	if err != nil {
		return nil, err
	}
	if n, err := r.RowsAffected(); err != nil || n != 1 {
		return nil, proto.Errorf("conflict", "test workspace changed")
	}
	return token, nil
}

func (s *Store) FinishRevisionCheck(ctx context.Context, token []byte, check proto.RevisionCheck) error {
	data, err := json.Marshal(check)
	if err != nil {
		return err
	}
	r, err := s.db.ExecContext(ctx, `UPDATE settings SET value=? WHERE key=? AND value=?
		AND EXISTS(SELECT 1 FROM sessions WHERE id=? AND cwd=?)`, data, revisionCheckKey(check.SessionID), token, check.SessionID, check.Cwd)
	if err != nil {
		return err
	}
	if n, err := r.RowsAffected(); err != nil || n != 1 {
		return proto.Errorf("conflict", "test superseded")
	}
	return nil
}

func (s *Store) LastRevisionCheck(ctx context.Context, id, cwd string) (*proto.RevisionCheck, error) {
	var raw []byte
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?
		AND EXISTS(SELECT 1 FROM sessions WHERE id=? AND cwd=?)`, revisionCheckKey(id), id, cwd).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var check proto.RevisionCheck
	if json.Unmarshal(raw, &check) != nil || !check.ValidFor(id, cwd) {
		return nil, nil
	}
	return &check, nil
}
