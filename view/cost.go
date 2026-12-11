package view

import (
	"fmt"
	"strings"

	"github.com/shqingda/versta/llm"
	"github.com/shqingda/versta/proto"
)

// modelInfo is what is known of the open session's model: from the
// account's list, or the built-in table.
func (s *Store) modelInfo() (proto.Model, bool) {
	cur := s.c.Current
	if cur == nil || cur.Model == "" {
		return proto.Model{}, false
	}
	for _, m := range s.c.Models {
		if m.ID == cur.Model {
			return m, true
		}
	}
	provider, _, _ := strings.Cut(cur.Account, "/")
	if m, ok := llm.FindModel(provider, cur.Model); ok {
		return proto.Model{
			ID: m.ID, Name: m.Name, Context: m.Context, Reasoning: m.Reasoning, Images: m.Images,
			Input: m.Price.Input, Output: m.Price.Output, CacheRead: m.Price.CacheRead, CacheWrite: m.Price.CacheWrite,
		}, true
	}
	return proto.Model{}, false
}

// turnCost is what a turn's usage cost, "" when unknown or free.
func (s *Store) turnCost(u llm.Usage) string {
	m, ok := s.modelInfo()
	if !ok {
		return ""
	}
	return formatCost(costOf(m, u))
}

func costOf(m proto.Model, u llm.Usage) float64 {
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
