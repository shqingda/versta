package view

import (
	"path/filepath"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// project builds the view from the client's state.
func (s *Store) project() View {
	c := s.c
	v := View{
		App:         s.appView(),
		Sessions:    s.sessionRows(),
		Items:       []Item{},
		Permissions: []PermissionRequest{},
	}
	if cur := c.Current; cur != nil {
		v.Current = &CurrentView{
			ID:      cur.ID,
			Title:   sessionTitle(*cur),
			Project: projectName(cur.Cwd),
			Cwd:     cur.Cwd,
			State:   s.currentState(),
		}
	}
	return v
}

func (s *Store) appView() AppView {
	c := s.c
	a := AppView{Cwd: c.Cwd, Project: projectName(c.Cwd), Error: s.err}
	switch c.Phase {
	case client.Starting, client.Handshaking:
		a.Connection = ConnStarting
	case client.Syncing:
		a.Connection = ConnSyncing
	case client.Ready:
		a.Connection = ConnReady
	default:
		a.Connection = ConnDisconnected
	}
	if a.Error == "" {
		a.Error = c.Err
	}
	return a
}

// currentState is how the open session's turn stands.
func (s *Store) currentState() SessionState {
	switch {
	case len(s.c.Approvals) > 0:
		return StateRequiresAction
	case s.c.Busy:
		return StateRunning
	}
	return StateIdle
}

// mark is a session's status: "wait", "run", "unread", "fail" or "".
func (s *Store) mark(x proto.Session) string {
	c := s.c
	if c.Current == nil || c.Current.ID != x.ID {
		return c.Marks[x.ID]
	}
	switch s.currentState() {
	case StateRequiresAction:
		return "wait"
	case StateRunning:
		return "run"
	}
	return ""
}

func (s *Store) sessionRows() []SessionRow {
	c := s.c
	rows := make([]SessionRow, 0, len(c.Sessions))
	for _, x := range c.Sessions {
		r := SessionRow{
			ID:       x.ID,
			Title:    sessionTitle(x),
			Project:  projectName(x.Cwd),
			Cwd:      x.Cwd,
			State:    StateIdle,
			Group:    GroupRecent,
			Pinned:   x.Pinned,
			Archived: x.Archived,
			Selected: c.Current != nil && c.Current.ID == x.ID,
		}
		switch s.mark(x) {
		case "wait":
			r.State, r.Group = StateRequiresAction, GroupWaiting
		case "run":
			r.State, r.Group = StateRunning, GroupRunning
		case "unread":
			r.Unread = true
		case "fail":
			r.Failed = true
		}
		rows = append(rows, r)
	}
	return rows
}

func sessionTitle(x proto.Session) string {
	if x.Title != "" {
		return x.Title
	}
	return locales.NewSession()
}

func projectName(cwd string) string {
	if cwd == "" {
		return ""
	}
	return filepath.Base(cwd)
}
