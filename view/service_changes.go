package view

import (
	"slices"
	"strings"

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

// CommitAndPR commits the selection with message and opens a pull request
// titled with it.
func (v *Versta) CommitAndPR(message string) error {
	return v.s.act(func() ([]proto.Command, error) {
		message = strings.TrimSpace(message)
		if message == "" {
			return nil, errorString(locales.CommitMessageRequired())
		}
		return v.s.c.CommitSelection(message, "pr")
	})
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

func (v *Versta) PublishChecked(head string) error {
	return v.s.act(func() ([]proto.Command, error) {
		w := &v.s.c.Workspace
		if w.Test == nil || !w.Test.Passed || w.Test.Head != head || w.Head != head || w.Pushing || w.Committing || len(w.Commits) == 0 || w.PR != nil {
			return nil, errNoRequest
		}
		return v.s.c.CreatePR(w.Commits[0].Subject, "Tests passed on "+head+".")
	})
}
