package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/shqingda/versta/proto"
)

// UpdateAutomations locks the schedule before reading it. Claiming a due
// slot and recording the run must commit together, even across processes.
func (s *Store) UpdateAutomations(ctx context.Context, key string, change func(*[]proto.Automation) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "UPDATE settings SET value=value WHERE key=?", key); err != nil {
		return err
	}
	var raw []byte
	var items []proto.Automation
	err = tx.QueryRowContext(ctx, "SELECT value FROM settings WHERE key=?", key).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if len(raw) > 0 {
		if err = json.Unmarshal(raw, &items); err != nil {
			return err
		}
	}
	old := map[string]proto.Automation{}
	for i, a := range items {
		if a.RunID == "" && !a.LastRunAt.IsZero() {
			items[i].RunID = "legacy:" + a.ID
		}
		old[a.ID] = a
	}
	if err = change(&items); err != nil {
		return err
	}
	for _, a := range items {
		prev := old[a.ID]
		delete(old, a.ID)
		if a.RunID == "" || (a.RunID == prev.RunID && a.LastStatus == prev.LastStatus && a.LastSessionID == prev.LastSessionID && a.LastError == prev.LastError) {
			continue
		}
		if prev.RunID == "" && !prev.LastRunAt.IsZero() && a.RunID != "legacy:"+a.ID {
			prev.RunID = "legacy:" + a.ID
			if err = saveRun(ctx, tx, prev); err != nil {
				return err
			}
		}
		if err = saveRun(ctx, tx, a); err != nil {
			return err
		}
	}
	for id := range old {
		if _, err = tx.ExecContext(ctx, "DELETE FROM automation_runs WHERE task=?", id); err != nil {
			return err
		}
	}
	raw, err = json.Marshal(items)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, raw); err != nil {
		return err
	}
	return tx.Commit()
}

func saveRun(ctx context.Context, tx *sql.Tx, a proto.Automation) error {
	b, err := json.Marshal(proto.AutomationRun{ID: a.RunID, Started: a.LastRunAt, Session: a.LastSessionID, Status: a.LastStatus, Error: a.LastError})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO automation_runs(task,run,data) VALUES(?,?,?) ON CONFLICT(run) DO UPDATE SET data=excluded.data", a.ID, a.RunID, b)
	return err
}

func (s *Store) AutomationHistory(ctx context.Context, q proto.AutomationQuery) (proto.AutomationHistory, error) {
	var page proto.AutomationHistory
	rows, err := s.db.QueryContext(ctx, "SELECT seq,data FROM automation_runs WHERE task=? AND (?=0 OR seq<?) ORDER BY seq DESC LIMIT 51", q.ID, q.Before, q.Before)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	var seq int64
	for rows.Next() {
		if len(page.Items) == 50 {
			page.Before = seq
			break
		}
		var b []byte
		if err = rows.Scan(&seq, &b); err != nil {
			return page, err
		}
		var r proto.AutomationRun
		if err = json.Unmarshal(b, &r); err != nil {
			return page, err
		}
		page.Items = append(page.Items, r)
	}
	return page, rows.Err()
}
