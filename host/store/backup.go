package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	"github.com/shqingda/versta/proto"
)

// Backup is local conversation history. It deliberately carries no
// credentials, remote session binding, worktree or permission grants.
type Backup struct {
	HistorySeed string          `json:"-"`
	Format      string          `json:"format"`
	Title       string          `json:"title"`
	Events      []Event         `json:"events"`
	Draft       string          `json:"draft,omitempty"`
	Images      []proto.Image   `json:"images,omitempty"`
	Queue       []PendingPrompt `json:"queue,omitempty"`
}

const BackupFormat = "versta/session/1"

// Restore creates a separate local history in the chosen project.
func (s *Store) Restore(ctx context.Context, id, cwd string, b Backup) error {
	if b.Format != BackupFormat || cwd == "" {
		return errors.New("invalid Versta session backup")
	}
	if err := s.WaitSearchReady(ctx); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().UnixMilli()
	if _, err = tx.ExecContext(ctx, "INSERT INTO sessions(id,title,cwd,created_at,updated_at) VALUES(?,?,?,?,?)", id, b.Title, cwd, now, now); err != nil {
		return err
	}
	seq := int64(0)
	for _, ev := range b.Events {
		switch ev.Type {
		case proto.EventSession, proto.EventApprovalRequest, proto.EventApprovalResolved, proto.EventFallback:
			continue
		}
		seq++
		if _, err = tx.ExecContext(ctx, "INSERT INTO events(session_id,seq,type,data,at) VALUES(?,?,?,?,?)", id, seq, ev.Type, []byte(ev.Data), ev.At.UnixMilli()); err != nil {
			return err
		}
		if ev.Type == MessageEvent {
			if err = indexMessage(ctx, tx, id, seq, ev.Data); err != nil {
				return err
			}
		}
	}
	if b.HistorySeed != "" {
		if _, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?)", HistorySeedKey(id), []byte(b.HistorySeed)); err != nil {
			return err
		}
	}
	if b.Draft != "" {
		if _, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?)", DraftKey(id), []byte(b.Draft)); err != nil {
			return err
		}
	}
	if len(b.Images) > 0 {
		data, err := json.Marshal(b.Images)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO settings(key,value) VALUES(?,?)", DraftImagesKey(id), data); err != nil {
			return err
		}
	}
	for _, q := range b.Queue {
		q.ID, q.CommandID = rand.Text(), rand.Text()
		data, err := json.Marshal(q)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO queued_prompts(id,session_id,payload) VALUES(?,?,?)", q.ID, id, data); err != nil {
			return err
		}
	}
	return tx.Commit()
}
