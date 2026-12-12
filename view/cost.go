package view

import (
	"fmt"
	"strings"

	"github.com/shqingda/versta/locales"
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

// contextUsage is what fills the open session's context.
func (s *Store) contextUsage() *ContextUsage {
	c := s.c
	u := &ContextUsage{Parts: []ContextPart{}, QuotaPct: -1,
		CanCompact: !c.Busy && len(c.Entries) > 0 && c.Can(proto.CanCompact)}
	x := c.Context
	if x == nil {
		return u
	}
	u.Used = tokens(x.Used)
	if x.Window > 0 {
		u.Limit = tokens(x.Window)
		if x.CompactAt > 0 {
			u.Note = locales.CompactsAt(fmt.Sprint(x.CompactAt * 100 / x.Window))
		}
	}
	for _, p := range []struct {
		id, name string
		n        int
	}{
		{"messages", locales.ContextMessages(), x.Messages},
		{"images", locales.ContextImages(), x.Images},
		{"tools", locales.ContextTools(), x.Tools},
		{"system", locales.ContextSystem(), x.System},
	} {
		if p.n <= 0 {
			continue
		}
		part := ContextPart{ID: p.id, Name: p.name, Tokens: tokens(p.n)}
		if x.Window > 0 {
			part.Share = float64(p.n) / float64(x.Window)
		}
		u.Parts = append(u.Parts, part)
	}
	return u
}

// tokens is a count of tokens to read: 820, 18.2K, 200K, 1M.
func tokens(n int) string {
	short := func(f float64, unit string) string {
		if f >= 100 {
			return fmt.Sprintf("%.0f", f) + unit
		}
		return strings.TrimSuffix(fmt.Sprintf("%.1f", f), ".0") + unit
	}
	switch {
	case n >= 999_500:
		return short(float64(n)/1e6, "M")
	case n >= 1000:
		return short(float64(n)/1e3, "K")
	}
	return fmt.Sprint(n)
}
