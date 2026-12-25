package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/shqingda/versta/proto"
)

// Before changing an existing database, snapshot committed pages including WAL.
// The private temporary file is published only after VACUUM succeeds.
func prepareUpgrade(db *sql.DB, path string) error {
	if path == ":memory:" {
		return nil
	}
	var need bool
	err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='sessions') AND (
 NOT EXISTS(SELECT 1 FROM sqlite_master WHERE name='command_keys')
 OR (SELECT user_version FROM pragma_user_version)<2
 OR (SELECT count(*) FROM pragma_table_info('sessions') WHERE name IN ('pinned','archived','mark','agent','engine','remote_id','ogma_session','snoozed_until','resume_at'))<9)`).Scan(&need)
	if err != nil || !need {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".upgrade-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Close(); err != nil {
		return err
	}
	if _, err = db.Exec("VACUUM INTO ?", name); err != nil {
		return err
	}
	return os.Rename(name, name+".bak")
}

// ClaimCommand reserves an ID and its receipt in one transaction. Never store
// the request body here: it can contain API keys or large attachments.
func (s *Store) ClaimCommand(ctx context.Context, r Receipt, params []byte) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	digest := sha256.Sum256(params)
	result, err := tx.ExecContext(ctx, `INSERT INTO receipts(id,session_id,method,status,at) VALUES(?,?,?,?,?) ON CONFLICT(id) DO NOTHING`, r.ID, r.SessionID, r.Method, r.Status, time.Now().UnixMilli())
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil {
		return err
	} else if count == 0 {
		var same bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM receipts JOIN command_keys USING(id) WHERE id=? AND method=? AND digest=?)`, r.ID, r.Method, digest[:]).Scan(&same); err != nil {
			return err
		}
		if same {
			return proto.Errorf("duplicate", "command already received; check its receipt")
		}
		return proto.Errorf("id_conflict", "command ID already used for another request")
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO command_keys(id,digest) VALUES(?,?)", r.ID, digest[:]); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) UnseenReceipts(ctx context.Context) ([]proto.Receipt, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,method FROM command_keys JOIN receipts USING(id) WHERE unseen=1 ORDER BY at,id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []proto.Receipt
	for rows.Next() {
		var r proto.Receipt
		if err = rows.Scan(&r.ID, &r.Method); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) Acknowledge(ctx context.Context, id string) error {
	if id == "" {
		return fmt.Errorf("empty receipt id")
	}
	_, err := s.db.ExecContext(ctx, "UPDATE command_keys SET unseen=0 WHERE id=? AND unseen=1", id)
	return err
}

// SaveDraft compares and replaces a single slot in the same transaction.
// A text save cannot clobber an attachment change or vice versa.
func (s *Store) SaveDraft(ctx context.Context, key string, data []byte, expected string) error {
	return s.WriteDraft(ctx, key, data, expected, "")
}

// DraftSnapshot reads both draft content and revision token in one statement
// so a concurrent writer cannot change the base between reads.
func (s *Store) DraftSnapshot(ctx context.Context, id string) (string, string, error) {
	key := DraftKey(id)
	var data, token []byte
	err := s.db.QueryRowContext(ctx,
		"SELECT (SELECT value FROM settings WHERE key=?),(SELECT value FROM settings WHERE key=?)",
		key, "revision:"+key,
	).Scan(&data, &token)
	return string(data), proto.DraftBase(data, string(token)), err
}

func (s *Store) WriteDraft(ctx context.Context, key string, data []byte, expected, writeID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if expected != "" {
		var old []byte
		err = tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", key).Scan(&old)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		var previous []byte
		if err = tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", "revision:"+key).Scan(&previous); err != nil && err != sql.ErrNoRows {
			return err
		}
		current := proto.DraftBase(old, string(previous))
		// Only an exact tokenized replay can succeed with a stale base.
		// Without a writeID, identical content does not prove write ownership.
		if current != expected && (writeID == "" || current != proto.DraftBase(data, writeID)) {
			return proto.Errorf("draft_conflict", "the draft was changed elsewhere and was not overwritten; copy this text, then reopen the session")
		}
	}
	if writeID != "" {
		if expected == "" || len(writeID) > 80 {
			return proto.Errorf("bad_request", "invalid draft identity")
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", "revision:"+key, []byte(writeID)); err != nil {
			return err
		}
	} else {
		if _, err = tx.ExecContext(ctx, "DELETE FROM settings WHERE key=?", "revision:"+key); err != nil {
			return err
		}
	}
	if len(data) == 0 {
		_, err = tx.ExecContext(ctx, "DELETE FROM settings WHERE key=?", key)
	} else {
		_, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, data)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
