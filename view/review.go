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
					return s.c.RevertHunk(f.TurnSeq, f.Abs, a, b, c, d)
				}
			}
		}
		return nil, errNoRequest
	})
}
