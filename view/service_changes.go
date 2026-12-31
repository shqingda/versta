package view

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// 改动审查：撤销、提交、推送和建 PR。

// RevertTurn undoes what the turn seq changed, or redoes it; path limits
// it to one file.
func (v *Versta) RevertTurn(seq int64, path string, redo bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Revert(seq, path, redo) })
}

// RevertFile takes back what the turn seq did to the file path (absolute),
// or puts it back with redo.
func (v *Versta) RevertFile(seq int64, path string, redo bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Revert(seq, path, redo) })
}

// RevertAll takes back every change of the session's turns not yet taken
// back, the latest first.
func (v *Versta) RevertAll() error {
	return v.s.act(func() ([]proto.Command, error) {
		c := v.s.c
		var out []proto.Command
		for i := len(c.Changes.Turns) - 1; i >= 0; i-- {
			t := c.Changes.Turns[i]
			if v.s.insp.scope == ScopeTurn && t.TurnSeq != v.s.lastTurn() {
				continue
			}
			if len(t.Files) == 0 || c.Changes.Reverted[t.TurnSeq] {
				continue
			}
			cmds, err := c.Revert(t.TurnSeq, "", false)
			if err != nil {
				return out, err
			}
			out = append(out, cmds...)
		}
		return out, nil
	})
}

// Commit commits the selected changes with message; push
// then pushes the branch.
func (v *Versta) Commit(message string, push bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		message = strings.TrimSpace(message)
		if message == "" {
			return nil, errorString(locales.CommitMessageRequired())
		}
		next := ""
		if push {
			next = "push"
		}
		return v.s.c.CommitSelection(message, next)
	})
}

// Push pushes the session's branch.
func (v *Versta) Push() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Push() })
}

// ReadDiff reads the change of the inspector's file id, as it comes into sight.
func (v *Versta) ReadDiff(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.readDiff(id) })
}

// Discard takes a file of the session's folder (absolute) back to its last
// commit, deleting it if the commit lacks it; "" takes every file.
func (v *Versta) Discard(path string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoRequest
		}
		var paths []string
		if path != "" {
			paths = []string{path}
		}
		return v.s.c.Discard(paths)
	})
}

// CommitAndPR commits the selection, if there is one, and opens a pull
// request, once the command test has passed on that commit if it is given.
func (v *Versta) CommitAndPR(title, body, test string) error {
	return v.s.act(func() ([]proto.Command, error) {
		title = strings.TrimSpace(title)
		if title == "" {
			return nil, errorString(locales.CommitMessageRequired())
		}
		if v.s.c.Workspace.PR != nil && v.s.c.Workspace.PR.State == "open" {
			return nil, errNoRequest
		}
		return v.s.c.Publish(client.PublishPR{Title: title, Body: strings.TrimSpace(body), Test: strings.TrimSpace(test)})
	})
}

// DraftMessage has the model write the commit message, or the pull
// request's title and body.
func (v *Versta) DraftMessage(pr bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.DraftMessage(pr) })
}

// FixPR has the agent see to the pull request's failed checks, conflicts
// and review comments.
func (v *Versta) FixPR() error {
	return v.s.act(v.s.c.FixPR)
}

func (v *Versta) SelectCommitFile(path string, selected bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		w := &v.s.c.Workspace
		if w.Committing || !slices.ContainsFunc(w.Files, func(f proto.ChangeFile) bool { return f.Path == path }) {
			return nil, errNoRequest
		}
		if w.Excluded == nil {
			w.Excluded = map[string]bool{}
		}
		delete(w.Partial, path)
		if selected {
			delete(w.Excluded, path)
		} else {
			w.Excluded[path] = true
		}
		return nil, nil
	})
}

func (v *Versta) TestRevision(head, command string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.TestRevision(head, strings.TrimSpace(command)) })
}

// RefreshTestStatus rechecks the workspace when returning from an editor.
// It never runs the test again.
func (v *Versta) RefreshTestStatus() error {
	// A focus notification must not clear errors from the last user action.
	var err error
	v.s.call(func() {
		c := v.s.c
		w := &c.Workspace
		if !c.CanAct() || c.Busy || w.LastCheck == nil || w.Testing || w.Committing || w.Pushing || w.Refreshing {
			return
		}
		var cmds []proto.Command
		cmds, err = c.ReadWorkspace()
		v.s.send(cmds)
		v.s.dirty = true
	})
	return err
}

func (v *Versta) PublishChecked(head string) error {
	return v.s.act(func() ([]proto.Command, error) {
		w := &v.s.c.Workspace
		if !v.s.c.CanPublishChecked(head) || w.Pushing || w.Committing || len(w.Commits) == 0 || w.PR != nil {
			return nil, errNoRequest
		}
		return v.s.c.CreatePR(w.Commits[0].Subject, "")
	})
}

func (v *Versta) LookupPR() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.ReadPR(true) })
}

func (v *Versta) MergePR(url, head, strategy string) error {
	return v.s.act(func() ([]proto.Command, error) {
		c := v.s.c
		w := &c.Workspace
		if c.Busy || w.Pushing || w.Committing || w.PR == nil || w.PR.State != "open" || w.PR.URL != url || head == "" || w.Head != head || (strategy != "merge" && strategy != "squash") {
			return nil, errNoRequest
		}
		return c.MergePR(proto.MergePR{URL: url, Head: head, Strategy: strategy})
	})
}

func (v *Versta) ShowEditDiff(session, path string, turn int64) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		if session == "" || session != s.currentID() || path == "" {
			return nil, errNoRequest
		}
		s.front(TabChanges)
		cmds, err := s.showInspector(true, ScopeSession)
		s.insp.jumpSession, s.insp.jumpPath, s.insp.jumpTurn = session, filepath.Clean(path), turn
		s.insp.jumpRev++
		return cmds, err
	})
}

// ShowFileDiff shows a file among the changes the panel compares now.
func (v *Versta) ShowFileDiff(path string) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		if s.c.Current == nil || path == "" {
			return nil, errNoRequest
		}
		s.front(TabChanges)
		s.insp.jumpSession, s.insp.jumpPath, s.insp.jumpTurn = s.currentID(), filepath.Join(s.folder(), path), 0
		s.insp.jumpRev++
		return nil, nil
	})
}
