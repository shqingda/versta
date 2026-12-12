package view

import (
	"cmp"
	"slices"
	"strings"

	"github.com/shqingda/versta/proto"
)

type FindView struct {
	Query string `json:"query"`
	Index int    `json:"index"`
	Count int    `json:"count"`
}

type findState struct {
	FindView
	session string
	hits    []proto.SearchHit
}

func (s *Store) closeFind() {
	s.find = findState{}
	s.jump.session = ""
	s.jump.target = ""
}

func (s *Store) stepFind(delta int) {
	f := &s.find
	if f.Count == 0 || f.session != s.currentID() {
		return
	}
	f.Index = (f.Index-1+delta+f.Count)%f.Count + 1
	_, _ = s.jumpTo(f.session, f.hits[f.Index-1].Seq)
}

func (v *Versta) Find(query string, closeBar bool) error {
	s := v.s
	return s.act(func() ([]proto.Command, error) { return s.findMessages(query, closeBar) })
}

func (s *Store) findMessages(query string, closeBar bool) ([]proto.Command, error) {
	s.closeFind()
	if closeBar || !s.c.CanAct() {
		return nil, nil
	}
	id := s.currentID()
	s.find = findState{session: id, FindView: FindView{Query: query}}
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	return s.c.FindMessages(proto.SearchQuery{SessionID: id, Query: query, Limit: 2000}, func(hits []proto.SearchHit) {
		if s.currentID() != id || s.find.session != id || s.find.Query != query {
			return
		}
		slices.SortFunc(hits, func(a, b proto.SearchHit) int { return cmp.Compare(a.Seq, b.Seq) })
		s.find.hits = hits
		s.find.Count = len(hits)
		s.stepFind(1)
	}), nil
}
