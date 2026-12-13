package view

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

// isCurrent checks that an action on sessionID applies to the open session.
func (s *Store) isCurrent(sessionID string) error {
	if s.c.Current == nil || s.c.Current.ID != sessionID {
		return errNoSession
	}
	return nil
}
