package view

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// The inspector's scopes: what the session's turns changed, or what the
// folder has not committed.
const (
	ScopeSession     = "session"
	ScopeUncommitted = "uncommitted"
)

// maxInspectorDiffs bounds the diffs read for the inspector at once.
const maxInspectorDiffs = 40

// InspectorView is the inspector beside the session, nil when it is shut.
// Its files are the collection "changes".
type InspectorView struct {
	Scope   string `json:"scope"`
	Loading bool   `json:"loading,omitempty"`
	Error   string `json:"error,omitempty"`
	// Files, Added and Removed sum up the files listed.
	Files   int    `json:"files"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Branch  string `json:"branch,omitempty"`
	// CanCommit is there being something to commit; Committing and Pushing
	// are those on their way.
	CanCommit  bool `json:"canCommit,omitempty"`
	CanPush    bool `json:"canPush,omitempty"`
	Committing bool `json:"committing,omitempty"`
	Pushing    bool `json:"pushing,omitempty"`
	// CanRevert is there being changes of turns to take back.
	CanRevert bool `json:"canRevert,omitempty"`
}

// ChangedFile is a file of the inspector.
type ChangedFile struct {
	ID string `json:"id"`
	// Path is relative to the session's folder; Abs is as the kernel has it.
	Path     string `json:"path"`
	Abs      string `json:"abs"`
	Added    int    `json:"added"`
	Removed  int    `json:"removed"`
	TurnSeq  int64  `json:"turnSeq,omitempty"`
	Reverted bool   `json:"reverted,omitempty"`
	// Diff is nil while it is read.
	Diff *FileDiff `json:"diff,omitempty"`
}

func (f ChangedFile) key() string { return f.ID }

// inspector is the inspector's state in the store.
type inspector struct {
	open  bool
	scope string
	asked map[string]bool // diffs requested
}

func (s *Store) inspectorView() (*InspectorView, []ChangedFile) {
	files := []ChangedFile{}
	if !s.insp.open || s.c.Current == nil || s.page != PageSession {
		return nil, files
	}
	c := s.c
	v := &InspectorView{Scope: s.insp.scope, Branch: c.Workspace.Branch}
	rel := relTo(c.Current.Cwd)
	if s.insp.scope == ScopeUncommitted {
		v.Loading = c.Workspace.Read == 0
		for _, f := range c.Workspace.Files {
			cf := ChangedFile{ID: "w:" + f.Path, Path: rel(f.Path), Abs: f.Path, Added: f.Added, Removed: f.Removed}
			if d, ok := c.Workspace.Diffs[f.Path]; ok {
				d.Path = cf.Path
				cf.Diff = changeDiff(d)
			}
			files = append(files, cf)
		}
		v.CanCommit = len(files) > 0 && !c.Busy
		v.CanPush = c.Workspace.Ahead > 0
		v.Committing, v.Pushing = c.Workspace.Committing, c.Workspace.Pushing
	} else {
		v.Loading, v.Error = c.Changes.Loading, c.Changes.Err
		turns := c.Changes.Turns
		for i := len(turns) - 1; i >= 0; i-- {
			t := turns[i]
			for _, f := range t.Files {
				key := client.DiffKey(t.TurnSeq, f.Path)
				cf := ChangedFile{ID: "t:" + key, Path: rel(f.Path), Abs: f.Path, Added: f.Added, Removed: f.Removed, TurnSeq: t.TurnSeq, Reverted: c.Changes.FileReverted(t.TurnSeq, f.Path)}
				if d, ok := c.Changes.Diffs[key]; ok {
					d.Path = cf.Path
					cf.Diff = changeDiff(d)
				}
				if !cf.Reverted {
					v.CanRevert = !c.Busy
				}
				files = append(files, cf)
			}
		}
	}
	for _, f := range files {
		if !f.Reverted {
			v.Files++
			v.Added += f.Added
			v.Removed += f.Removed
		}
	}
	return v, files
}

// follow asks the kernel for what the view lacks: the workspace when it is
// stale, and the inspector's lists and diffs.
func (s *Store) follow() []proto.Command {
	c := s.c
	if c.Phase != client.Ready || c.Current == nil {
		return nil
	}
	var out []proto.Command
	add := func(cmds []proto.Command, err error) {
		if err == nil {
			out = append(out, cmds...)
		}
	}
	if c.Workspace.BranchStale {
		add(c.ReadWorkspace())
	}
	if !s.insp.open {
		return out
	}
	if s.insp.asked == nil {
		s.insp.asked = map[string]bool{}
	}
	ask := func(key string, read func() ([]proto.Command, error)) {
		if s.insp.asked[key] || len(s.insp.asked) >= maxInspectorDiffs {
			return
		}
		s.insp.asked[key] = true
		add(read())
	}
	if s.insp.scope == ScopeUncommitted {
		for _, f := range c.Workspace.Files {
			if _, ok := c.Workspace.Diffs[f.Path]; !ok && c.Workspace.Diffs != nil {
				path := f.Path
				ask("w"+strconv.Itoa(c.Workspace.Read)+":"+path, func() ([]proto.Command, error) { return c.DiffUncommitted(path) })
			}
		}
		return out
	}
	if c.Changes.Stale && !c.Changes.Loading {
		add(c.ListChanges())
		clear(s.insp.asked)
		return out
	}
	for _, t := range c.Changes.Turns {
		for _, f := range t.Files {
			key := client.DiffKey(t.TurnSeq, f.Path)
			if _, ok := c.Changes.Diffs[key]; !ok {
				seq, path := t.TurnSeq, f.Path
				ask(key, func() ([]proto.Command, error) { return c.DiffChange(seq, path) })
			}
		}
	}
	return out
}

// showInspector opens the inspector on scope, or shuts it.
func (s *Store) showInspector(open bool, scope string) ([]proto.Command, error) {
	if !slices.Contains([]string{ScopeSession, ScopeUncommitted}, scope) {
		scope = ScopeSession
	}
	reopen := open && (!s.insp.open || s.insp.scope != scope)
	s.insp.open, s.insp.scope = open, scope
	if !reopen {
		return nil, nil
	}
	s.insp.asked = map[string]bool{}
	if scope == ScopeUncommitted {
		return s.c.ReadWorkspace()
	}
	return s.c.ListChanges()
}

// relTo returns a function that shows a path relative to the folder cwd,
// as the kernel may name it by its real path (macOS's /var is /private/var).
func relTo(cwd string) func(string) string {
	roots := []string{cwd}
	if real, err := filepath.EvalSymlinks(cwd); err == nil && real != cwd {
		roots = append(roots, real)
	}
	return func(p string) string {
		for _, root := range roots {
			if r, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(r, "..") {
				return r
			}
		}
		return p
	}
}
