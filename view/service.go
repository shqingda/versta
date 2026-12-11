package view

import (
	"context"

	"github.com/shqingda/versta/proto"
)

// Versta is what the page may ask of the app: each method is something the
// user did. The page learns what came of it from the patches, not from the
// method's result.
type Versta struct {
	s *Store
}

// NewService returns the service of a store, for the page to call.
func NewService(s *Store) *Versta { return &Versta{s: s} }

// Snapshot returns the whole view; the patches that follow it have greater
// revisions.
func (v *Versta) Snapshot() View { return v.s.Snapshot() }

// NewSession starts a session in the folder cwd, or the app's folder when
// cwd is empty, and opens it.
func (v *Versta) NewSession(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if cwd == "" {
			return v.s.c.NewSession()
		}
		return v.s.c.NewSessionIn(cwd)
	})
}

// ChooseFolder asks the user for a folder and starts a session there. It
// returns false when the user canceled.
func (v *Versta) ChooseFolder(ctx context.Context) (bool, error) {
	if v.s.host == nil {
		return false, nil
	}
	dir, err := v.s.host.ChooseFolder(ctx)
	if err != nil || dir == "" {
		return false, err
	}
	return true, v.NewSession(dir)
}

// OpenSession shows the session id.
func (v *Versta) OpenSession(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Open(id) })
}

// Prompt sends text to the open session. It returns once the kernel has
// it: the turn runs on, and its progress arrives as patches.
func (v *Versta) Prompt(sessionID, text string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.c.Prompt(text)
	})
}

// Cancel stops the open session's turn.
func (v *Versta) Cancel(sessionID string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.c.Cancel()
	})
}

// isCurrent checks that an action on sessionID applies to the open session.
func (s *Store) isCurrent(sessionID string) error {
	if s.c.Current == nil || s.c.Current.ID != sessionID {
		return errNoSession
	}
	return nil
}
