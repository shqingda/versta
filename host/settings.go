package host

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/shqingda/versta/proto"
)

// ValidMode reports whether mode is a permission mode a session can have.
func ValidMode(mode string) bool { return mode == "ask" || mode == "auto" || mode == "full" }

// Settings reads what new sessions start with.
func (h *Host) Settings(ctx context.Context) (proto.Settings, error) {
	var s proto.Settings
	b, err := h.Store.Setting(ctx, "defaults")
	if err == nil && b != nil {
		err = json.Unmarshal(b, &s)
	}
	return s, err
}

// SetSettings changes what new sessions start with.
func (h *Host) SetSettings(ctx context.Context, s proto.Settings) (proto.Settings, error) {
	if s.MaxConcurrent < 0 {
		return s, proto.Errorf("bad_request", "negative concurrency limit")
	}
	if s.Mode != "" && !ValidMode(s.Mode) {
		return proto.Settings{}, proto.Errorf("bad_request", "unknown permission mode %q", s.Mode)
	}
	if s.Account == "" {
		s.Model = ""
	}
	b, _ := json.Marshal(s)
	return s, h.Store.SetSetting(ctx, "defaults", b)
}

// AddRule keeps a rule the user allowed for good.
func (h *Host) AddRule(ctx context.Context, rule proto.Rule) {
	set, err := h.Settings(ctx)
	if err == nil && !slices.Contains(set.Rules, rule) {
		set.Rules = append(set.Rules, rule)
		h.SetSettings(ctx, set)
	}
}
