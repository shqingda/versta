package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/shqingda/versta/proto"
)

// PlanStateRecord is persisted as JSON under PlanStateKey(sessionID).
type PlanStateRecord struct {
	PlanID string           `json:"planId"`
	Pause  *proto.PlanPause `json:"pause,omitempty"`
	// Plan is the whole plan where the agent keeps none itself.
	Plan *proto.Plan `json:"plan,omitempty"`
}

// ReadPlanState loads why the plan of a session stopped for sessionID.
func (s *Store) ReadPlanState(ctx context.Context, sessionID string) (PlanStateRecord, error) {
	raw, err := s.Setting(ctx, PlanStateKey(sessionID))
	if err != nil {
		return PlanStateRecord{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return PlanStateRecord{}, nil
	}
	var st PlanStateRecord
	if err := json.Unmarshal(trimmed, &st); err != nil {
		return PlanStateRecord{}, fmt.Errorf("store: decode plan state: %w", err)
	}
	return st, nil
}

// SavePlanState persists why the plan of a session stopped for sessionID.
func (s *Store) SavePlanState(ctx context.Context, sessionID string, st PlanStateRecord) error {
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, PlanStateKey(sessionID), data)
}
