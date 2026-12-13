package view

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

type Remark struct {
	File string `json:"file"`
	Path string `json:"path"`
	Side string `json:"side"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

func (s *Store) lastTurn() int64 {
	if n := len(s.c.Turns); n > 0 {
		return s.c.Turns[n-1].Seq
	}
	return 0
}

func (v *Versta) ReviewLine(file, side string, line int, text string) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		if !s.c.CanAct() || line < 1 || side != "old" && side != "new" {
			return nil, errNoRequest
		}
		if s.remarks == nil {
			s.remarks = map[string][]Remark{}
		}
		id := s.currentID()
		notes := s.remarks[id]
		next := slices.DeleteFunc(slices.Clone(notes), func(r Remark) bool { return r.File == file && r.Side == side && r.Line == line })
		if text = strings.TrimSpace(text); text != "" {
			_, files := s.inspectorView()
			i := slices.IndexFunc(files, func(f ChangedFile) bool { return f.ID == file })
			if i < 0 {
				return nil, errNoRequest
			}
			next = append(next, Remark{file, files[i].Path, side, line, text})
		}
		s.remarks[id] = next
		return nil, nil
	})
}

func (v *Versta) FinishReview(send bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		id := s.currentID()
		notes := s.remarks[id]
		if !send {
			delete(s.remarks, id)
			return nil, nil
		}
		if len(notes) == 0 || !s.c.CanAct() || s.c.Busy {
			return nil, errNoRequest
		}
		var b strings.Builder
		b.WriteString(locales.RemarksIntro())
		for _, r := range notes {
			fmt.Fprintf(&b, "\n- %s:%d (%s) %s", r.Path, r.Line, r.Side, r.Text)
		}
		cmds, err := s.c.Prompt(b.String())
		if err == nil {
			delete(s.remarks, id)
		}
		return cmds, err
	})
}

// Resolve the header against the current diff instead of trusting client ranges.
func (v *Versta) UndoChange(file, header string) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		if s.c.Busy || !s.c.Can(proto.CanRevert) {
			return nil, client.ErrNotReady
		}
		_, files := s.inspectorView()
		for _, f := range files {
			if f.ID != file || f.TurnSeq == 0 || f.Reverted || f.Diff == nil || f.Diff.Truncated > 0 {
				continue
			}
			for _, h := range f.Diff.Hunks {
				if h.Header != header {
					continue
				}
				var a, b, c, d int
				if n, _ := fmt.Sscanf(header, "@@ -%d,%d +%d,%d @@", &a, &b, &c, &d); n == 4 {
					return s.c.RevertHunk(f.TurnSeq, f.Abs, a, b, c, d, func(q proto.ChangeQuery) {
						s.undoHunk, s.hunkUntil = &q, s.now().Add(undoFor)
					})
				}
			}
		}
		return nil, errNoRequest
	})
}

// RedoChange puts back the hunk UndoChange last took out.
func (v *Versta) RedoChange() error {
	return v.s.act(func() ([]proto.Command, error) {
		q := v.s.undoHunk
		if q == nil || v.s.c.Current == nil || q.SessionID != v.s.c.Current.ID {
			return nil, errNoRequest
		}
		cmds, err := v.s.c.RedoHunk(*q)
		if err == nil {
			v.s.undoHunk = nil
		}
		return cmds, err
	})
}

// SelectCommitHunk keeps the selection bound to the text that was reviewed.
func (v *Versta) SelectCommitHunk(path, header string, selected bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		w := &v.s.c.Workspace
		d, ok := w.Diffs[path]
		if !ok || w.Committing || d.Before == nil || d.After == nil {
			return nil, errNoRequest
		}
		if w.Excluded == nil {
			w.Excluded = map[string]bool{}
		}
		if w.Partial == nil {
			w.Partial = map[string]proto.PartialFile{}
		}
		old := w.Partial[path]
		if len(old.Skip) > 0 && (old.Before != *d.Before || old.After != *d.After) {
			return nil, errNoRequest
		}
		p := proto.PartialFile{Before: *d.Before, After: *d.After}
		edits, _ := myers(splitLines(p.Before), splitLines(p.After))
		groups := hunks(edits, contextLines)
		found := false
		for _, h := range groups {
			skip := w.Excluded[path] || slices.Contains(old.Skip, h.head())
			if h.head() == header {
				found = true
				skip = !selected
			}
			if skip {
				p.Skip = append(p.Skip, h.head())
			}
		}
		if !found {
			return nil, errNoRequest
		}
		delete(w.Partial, path)
		w.Excluded[path] = len(p.Skip) == len(groups)
		if !w.Excluded[path] && len(p.Skip) > 0 {
			p.Text = partialText(p, groups)
			w.Partial[path] = p
		}
		return nil, nil
	})
}

// Splice complete lines, including their original line endings.
func partialText(p proto.PartialFile, groups []hunk) string {
	a, b := strings.SplitAfter(p.Before, "\n"), strings.SplitAfter(p.After, "\n")
	var buf strings.Builder
	pos := 0
	for _, g := range groups {
		if slices.Contains(p.Skip, g.head()) {
			continue
		}
		old, newStart := max(0, g.oldStart-1), max(0, g.newStart-1)
		buf.WriteString(strings.Join(a[pos:old], ""))
		buf.WriteString(strings.Join(b[newStart:newStart+g.newLen], ""))
		pos = old + g.oldLen
	}
	buf.WriteString(strings.Join(a[pos:], ""))
	return buf.String()
}
