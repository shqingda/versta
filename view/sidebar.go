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
			s.undoArchive, s.undoProject = id, ""
			s.undoUntil = s.now().Add(undoFor)
		} else if s.undoArchive == id {
			s.undoArchive = ""
		}
	}
	return cmds, err
}

// RemoveProject puts a project out of the sidebar and deletes nothing.
// Pending approvals and running tasks stay visible. For a moment it can be
// undone; later, picking the folder in the filter or starting a session in it
// brings the project back.
func (v *Versta) RemoveProject(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) {
		cmds, err := v.s.hideProject(cwd, true)
		if err == nil {
			v.s.undoProject, v.s.undoArchive = cwd, ""
			v.s.undoUntil = v.s.now().Add(undoFor)
		}
		return cmds, err
	})
}

// RestoreProject brings back a project RemoveProject put away.
func (v *Versta) RestoreProject(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.showProject(cwd) })
}

func (s *Store) projectHidden(cwd string) bool {
	return s.c.Settings != nil && slices.Contains(s.c.Settings.HiddenProjects, cwd)
}

// showProject brings a project back if it was removed.
func (s *Store) showProject(cwd string) ([]proto.Command, error) {
	if s.undoProject == cwd {
		s.undoProject = ""
	}
	if !s.projectHidden(cwd) {
		return nil, nil
	}
	return s.hideProject(cwd, false)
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
