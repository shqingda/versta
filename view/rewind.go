package view

import (
	"strconv"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

type RewindView struct {
	Seq     int64    `json:"seq"`
	Prompt  string   `json:"prompt"`
	Turns   []Option `json:"turns"`
	Actions []Option `json:"actions"`
}

func (s *Store) rewindView(seq int64) *RewindView {
	c := s.c
	if !c.CanAct() || c.Busy {
		return nil
	}
	r := &RewindView{}
	seen := map[int64]bool{}
	for _, e := range c.Entries {
		if e.Role != client.User || e.Turn < 0 || e.Turn >= len(c.Turns) {
			continue
		}
		turn := c.Turns[e.Turn]
		if turn.Seq <= 0 || seen[turn.Seq] {
			continue
		}
		seen[turn.Seq] = true
		r.Turns = append(r.Turns, Option{strconv.FormatInt(turn.Seq, 10), string([]rune(e.Text)[:min(55, len([]rune(e.Text)))])})
		if seq == 0 || seq == turn.Seq {
			r.Seq = turn.Seq
			r.Prompt = e.Text
		}
	}
	if r.Seq == 0 {
		return nil
	}
	if c.Can(proto.CanRevert) && c.Current.Engine == "" { // an external agent keeps no copy of its edits
		r.Actions = append(r.Actions, Option{"both", locales.RewindCodeAndChat()}, Option{"code", locales.RewindCode()})
	}
	r.Actions = append(r.Actions, Option{"conversation", locales.RewindChat()})
	if c.Can(proto.CanCompact) {
		r.Actions = append(r.Actions,
			Option{"summarize", locales.RewindSummarize()},
			Option{"summarize_before", locales.RewindSummarizeBefore()},
		)
	}
	r.Actions = append(r.Actions, Option{"edit", locales.EditAndResend()})
	return r
}

func (s *Store) showRewind(seq int64) error {
	r := s.rewindView(seq)
	if r == nil {
		return errorString(locales.RewindEmpty())
	}
	s.rewind = r
	s.rewindSession = s.currentID()
	return nil
}

func (v *Versta) ApplyRewind(session string, seq int64, action, text string) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		if action == "cancel" {
			s.rewind = nil
			return nil, nil
		}
		if session != s.currentID() || s.rewindSession != session || s.rewind == nil || s.rewind.Seq != seq {
			return nil, errNoRequest
		}
		r := s.rewindView(seq)
		if r == nil {
			return nil, errNoRequest
		}
		for _, opt := range r.Actions {
			if opt.ID != action {
				continue
			}
			if action == "edit" && strings.TrimSpace(text) == "" {
				return nil, errNoRequest
			}
			s.rewind = nil
			if action == "edit" {
				return s.c.RetryEdited(seq, "conversation", text)
			}
			return s.c.Rewind(seq, action)
		}
		return nil, errNoRequest
	})
}
