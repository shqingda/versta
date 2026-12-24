package ogma

import (
	"context"
	"encoding/json"

	"github.com/shqingda/versta/proto"
)

// recordOutcome writes one notice into the session. A second report of the
// same command id does nothing. The original command is not run again.
func (s *Server) recordOutcome(ctx context.Context, n proto.OutcomeNote) error {
	if n.ID == "" || n.SessionID == "" || n.Text == "" {
		return proto.Errorf("bad_request", "outcome needs an id, a session and text")
	}
	if _, err := s.host.Session(ctx, n.SessionID); err != nil {
		return err
	}
	evs, err := s.opts.Store.Events(ctx, n.SessionID, 0, 0, proto.EventOutcome)
	if err != nil {
		return err
	}
	for _, e := range evs {
		var old proto.OutcomeNote
		if json.Unmarshal(e.Data, &old) == nil && old.ID == n.ID {
			return nil
		}
	}
	return s.host.Record(ctx, n.SessionID, proto.EventOutcome, n)
}
