package view

import (
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/shqingda/versta/proto"
)

// undoFor is how long what was just done offers to be undone.
const undoFor = 6 * time.Second

// ProjectRemovalInfo summarizes what removing a project's Versta data affects.
// Source code files on disk are never deleted.
type ProjectRemovalInfo struct {
	Cwd           string `json:"cwd"`
	Name          string `json:"name"`
	Sessions      int    `json:"sessions"`
	Running       int    `json:"running,omitempty"`
	BusyTerminals int    `json:"busyTerminals,omitempty"`
}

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

func (s *Store) projectSessionsAndDirs(cwd string) ([]proto.Session, []string) {
	roots := []string{cwd}
	var sessions []proto.Session
	for _, x := range s.c.Sessions {
		if x.Cwd == cwd || x.Repo == cwd || dirOverlaps(x.Cwd, cwd) {
			sessions = append(sessions, x)
			if x.Cwd != "" && !slices.Contains(roots, x.Cwd) {
				roots = append(roots, x.Cwd)
			}
		}
	}
	return sessions, roots
}

// ProjectRemovalInfo inspects sessions and busy terminals under cwd before
// removing project data from Versta.
func (v *Versta) ProjectRemovalInfo(cwd string) (ProjectRemovalInfo, error) {
	var info ProjectRemovalInfo
	err := v.s.act(func() ([]proto.Command, error) {
		if cwd == "" {
			return nil, errNoRequest
		}
		sessions, roots := v.s.projectSessionsAndDirs(cwd)
		running := 0
		for _, x := range sessions {
			if x.State == "run" || x.State == "wait" {
				running++
			}
		}
		info = ProjectRemovalInfo{
			Cwd:           cwd,
			Name:          filepath.Base(cwd),
			Sessions:      len(sessions),
			Running:       running,
			BusyTerminals: v.s.busyTerminalsIn(roots),
		}
		return nil, nil
	})
	return info, err
}

// DeleteProjectData removes all Versta sessions and metadata for cwd and
// closes its terminals, while preserving project source files on disk.
// When busy terminals exist, forceTerminals must be true.
func (v *Versta) DeleteProjectData(cwd string, forceTerminals bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		return v.s.deleteProjectData(cwd, forceTerminals)
	})
}

func (s *Store) deleteProjectData(cwd string, forceTerminals bool) ([]proto.Command, error) {
	if cwd == "" {
		return nil, errNoRequest
	}
	sessions, roots := s.projectSessionsAndDirs(cwd)
	if busy := s.busyTerminalsIn(roots); busy > 0 && !forceTerminals {
		return nil, errorString(fmt.Sprintf("busy_terminals: %d", busy))
	}
	_ = s.closeTerminalsIn(roots)
	var all []proto.Command
	for _, x := range sessions {
		cmds, err := s.c.Delete(x.ID)
		if err != nil {
			return nil, err
		}
		all = append(all, cmds...)
	}
	if s.filter == cwd {
		s.filter = ""
	}
	if s.c.Settings != nil && slices.Contains(s.c.Settings.HiddenProjects, cwd) {
		cmds, err := s.hideProject(cwd, false)
		if err == nil {
			all = append(all, cmds...)
		}
	}
	return all, nil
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
