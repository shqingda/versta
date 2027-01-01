package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/shqingda/versta/proto"
)

// PanelState only keeps the guest's JSON value. Its parent event owns its
// lifetime, including a session deletion or truncation during rewind.
func (s *Store) PanelState(ctx context.Context, p proto.PanelState) (string, error) {
	if p.SessionID == "" || p.Seq <= 0 || len(p.Key) != 32 {
		return "", ErrNotFound
	}
	if p.State == nil {
		var state string
		err := s.db.QueryRowContext(ctx, `SELECT state FROM panel_states
			WHERE session_id=? AND seq=? AND revision=?`, p.SessionID, p.Seq, p.Key).Scan(&state)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return state, err
	}
	if *p.State == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM panel_states WHERE session_id=? AND seq=? AND revision=?`, p.SessionID, p.Seq, p.Key)
		return "", err
	}
	if len(*p.State) > 12*1024 || !json.Valid([]byte(*p.State)) {
		return "", errors.New("invalid panel state")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO panel_states(session_id,seq,revision,state)
		VALUES (?,?,?,?) ON CONFLICT(session_id,seq) DO UPDATE SET
		revision=excluded.revision,state=excluded.state`, p.SessionID, p.Seq, p.Key, *p.State)
	return "", err
}
