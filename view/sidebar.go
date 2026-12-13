package view

import (
	"slices"
	"time"

	"github.com/shqingda/versta/proto"
)

// undoFor is how long what was just done offers to be undone.
const undoFor = 6 * time.Second

func (s *Store) archive(id string, archived bool) ([]proto.Command, error) {
	cmds, err := s.c.Flag(proto.SessionFlag{SessionID: id, Archived: &archived})
	if err == nil {
		if archived {
			s.undoArchive = id
			s.undoUntil = s.now().Add(undoFor)
		} else if s.undoArchive == id {
			s.undoArchive = ""
		}
	}
	return cmds, err
}

// RemoveProject hides recent sessions only. Picking the folder in the
// filter restores them; pending approvals and running tasks stay visible.
func (v *Versta) RemoveProject(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.hideProject(cwd, true) })
}

func (s *Store) hideProject(cwd string, hide bool) ([]proto.Command, error) {
	if s.c.Settings == nil || cwd == "" {
		return nil, errNoRequest
	}
	set := *s.c.Settings
	set.HiddenProjects = slices.DeleteFunc(slices.Clone(set.HiddenProjects), func(x string) bool { return x == cwd })
	if hide {
		set.HiddenProjects = append(set.HiddenProjects, cwd)
		if s.filter == cwd {
			s.filter = ""
		}
	}
	return s.c.SaveSettings(set)
}
