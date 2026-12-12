package view

import (
	"fmt"

	"github.com/shqingda/versta/proto"
)

// modelInfo is what is known of the open session's model from the account's list.
func (s *Store) modelInfo() (proto.Model, bool) {
	cur := s.c.Current
	if cur == nil || cur.Model == "" {
		return proto.Model{}, false
	}
	acc := cur.Account
	if acc == "" {
		acc = s.account()
	}
	for _, m := range s.models[acc] {
		if m.ID == cur.Model {
			return m, true
		}
	}
	for _, m := range s.c.Models {
		if m.ID == cur.Model {
			return m, true
		}
	}
	return proto.Model{}, false
}

// turnCost is what a turn's usage cost, "" when unknown or free.
func (s *Store) turnCost(u proto.Usage) string {
	m, ok := s.modelInfo()
	if !ok {
		return ""
	}
	return formatCost(costOf(m, u))
}

func costOf(m proto.Model, u proto.Usage) float64 {
	fresh := max(0, u.Input-u.CacheRead-u.CacheWrite)
	return (float64(fresh)*m.Input + float64(u.Output)*m.Output +
		float64(u.CacheRead)*m.CacheRead + float64(u.CacheWrite)*m.CacheWrite) / 1e6
}

func formatCost(d float64) string {
	if d <= 0 {
		return ""
	}
	if d < 0.01 {
		return "<$0.01"
	}
	return fmt.Sprintf("$%.2f", d)
}
