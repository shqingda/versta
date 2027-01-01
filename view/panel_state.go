package view

import (
	"context"
	"strconv"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func (v *Versta) ReadPanelState(ctx context.Context, session, message, key string) (string, error) {
	return v.s.panelState(ctx, session, message, key, nil)
}

func (v *Versta) SavePanelState(ctx context.Context, session, message, key, state string) error {
	_, err := v.s.panelState(ctx, session, message, key, &state)
	return err
}

// An older message may resume a local calculation, but cannot recover host
// access. Project-aware programs can carry repository data, so stay in RAM.
func (s *Store) panelState(ctx context.Context, session, message, key string, state *string) (string, error) {
	row, err := strconv.Atoi(strings.TrimPrefix(message, "e"))
	if err != nil || session == "" || key == "" {
		return "", errNoRequest
	}
	type result struct {
		value string
		err   error
	}
	done := make(chan result, 1)
	s.call(func() {
		if s.c.Phase == client.Ready && s.currentID() == session {
			for i := len(s.c.Entries) - 1; i >= 0; i-- {
				e := s.c.Entries[i]
				if e.Key != row || e.Role != client.Assistant || panelKey(session, e) != key {
					continue
				}
				if project, ok := panelApp(e.Text); !ok || project {
					break
				}
				p := proto.PanelState{SessionID: session, Seq: e.Seq, Key: key, State: state}
				cmd := s.c.PanelState(p, func(value string, err error) { done <- result{value, err} })
				s.send([]proto.Command{cmd})
				return
			}
		}
		done <- result{err: errNoRequest}
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-done:
		return r.value, r.err
	}
}
