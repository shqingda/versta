package store

import (
	"context"
	"encoding/json"

	"github.com/shqingda/versta/proto"
)

// PendingPrompt keeps the original idempotency key and attachment bytes.
// Running-turn state (including steering) never survives a restart.
type PendingPrompt struct {
	ID, Text, CommandID string
	Images              []proto.Image
}

func (s *Store) Enqueue(ctx context.Context, session string, p PendingPrompt) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "INSERT INTO queued_prompts(id,session_id,payload) VALUES(?,?,?)", p.ID, session, data)
	return err
}

// UpdatePrompt keeps the original rowid (FIFO), attachments and command ID.
func (s *Store) UpdatePrompt(ctx context.Context, session string, p PendingPrompt) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	result, err := s.db.ExecContext(ctx, "UPDATE queued_prompts SET payload=? WHERE session_id=? AND id=?", data, session, p.ID)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) Dequeue(ctx context.Context, session, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM queued_prompts WHERE session_id=? AND id=?", session, id)
	return err
}

func (s *Store) PendingPrompts(ctx context.Context, session string) ([]PendingPrompt, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT payload FROM queued_prompts WHERE session_id=? ORDER BY rowid", session)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PendingPrompt
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var p PendingPrompt
		if err := json.Unmarshal(data, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
