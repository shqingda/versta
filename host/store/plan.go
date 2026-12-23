package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/shqingda/versta/proto"
)

const (
	// PlanAcceptanceSchemaVersion is the current strict version-bound schema.
	PlanAcceptanceSchemaVersion = 2
	// PlanStateSchemaVersion is the schema version for PlanStateRecord.
	PlanStateSchemaVersion = 1

	maxPlanAcceptanceHistory = 50
	maxPlanCheckHistory      = 200
	maxPlanReviewHistory     = 50
)

// PlanAcceptanceEnvelope is persisted as JSON under AcceptedPlanKey(sessionID).
// Legacy 0.3.2 raw plan-ID strings are surfaced only in LegacyAcceptedID and
// NEVER populate Current.
type PlanAcceptanceEnvelope struct {
	SchemaVersion    int                          `json:"schemaVersion"`
	Current          *proto.PlanAcceptanceRecord  `json:"current,omitempty"`
	History          []proto.PlanAcceptanceRecord `json:"history,omitempty"`
	LegacyAcceptedID string                       `json:"legacyAcceptedId,omitempty"`
}

// PlanStateRecord is persisted as JSON under PlanStateKey(sessionID).
type PlanStateRecord struct {
	SchemaVersion     int                `json:"schemaVersion"`
	PlanID            string             `json:"planId"`
	PlanHash          string             `json:"planHash,omitempty"`
	ExecutorActorID   string             `json:"executorActorId,omitempty"`
	ExecutorSessionID string             `json:"executorSessionId,omitempty"`
	Checks            []proto.PlanCheck  `json:"checks,omitempty"`
	CheckHistory      []proto.PlanCheck  `json:"checkHistory,omitempty"`
	Reviews           []proto.PlanReview `json:"reviews,omitempty"`
	Pause             *proto.PlanPause   `json:"pause,omitempty"`
}

func parsePlanAcceptance(raw []byte) (PlanAcceptanceEnvelope, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return PlanAcceptanceEnvelope{}, nil
	}
	// Legacy 0.3.2 persisted the bare plan ID string under AcceptedPlanKey.
	// Treat it as historical-only and NEVER populate Current.
	if trimmed[0] != '{' {
		return PlanAcceptanceEnvelope{LegacyAcceptedID: strings.TrimSpace(string(trimmed))}, nil
	}
	var env PlanAcceptanceEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return PlanAcceptanceEnvelope{}, fmt.Errorf("store: decode plan acceptance: %w", err)
	}
	if env.SchemaVersion < PlanAcceptanceSchemaVersion {
		if env.Current != nil {
			env.History = append(env.History, *env.Current)
			env.Current = nil
		}
	} else if env.Current != nil && env.Current.SchemaVersion < PlanAcceptanceSchemaVersion {
		env.History = append(env.History, *env.Current)
		env.Current = nil
	}
	return env, nil
}

// ReadPlanAcceptance reads the strict acceptance envelope for sessionID.
// Corrupt JSON fails closed with an error.
func (s *Store) ReadPlanAcceptance(ctx context.Context, sessionID string) (PlanAcceptanceEnvelope, error) {
	raw, err := s.Setting(ctx, AcceptedPlanKey(sessionID))
	if err != nil {
		return PlanAcceptanceEnvelope{}, err
	}
	return parsePlanAcceptance(raw)
}

// SavePlanAcceptance atomically records a strict v2 user acceptance while
// preserving prior acceptances in History and any LegacyAcceptedID.
func (s *Store) SavePlanAcceptance(ctx context.Context, sessionID string, rec proto.PlanAcceptanceRecord) error {
	if rec.Binding.Digest == "" || rec.ReviewID == "" || rec.ConfirmedBy == "" {
		return proto.Errorf("bad_request", "invalid plan acceptance record")
	}
	rec.SchemaVersion = PlanAcceptanceSchemaVersion

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	key := AcceptedPlanKey(sessionID)
	var raw []byte
	err = tx.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, key).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	env, err := parsePlanAcceptance(raw)
	if err != nil {
		return err
	}
	if env.Current != nil {
		env.History = append(env.History, *env.Current)
		if len(env.History) > maxPlanAcceptanceHistory {
			env.History = env.History[len(env.History)-maxPlanAcceptanceHistory:]
		}
	}
	recCopy := rec
	env.SchemaVersion = PlanAcceptanceSchemaVersion
	env.Current = &recCopy

	data, err := json.Marshal(env)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, data); err != nil {
		return err
	}
	return tx.Commit()
}

// ReadPlanState loads durable verification, review, and pause metadata for sessionID.
// Corrupt JSON fails closed with an error.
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

// SavePlanState persists durable verification, review, and pause metadata for sessionID.
func (s *Store) SavePlanState(ctx context.Context, sessionID string, st PlanStateRecord) error {
	if st.SchemaVersion == 0 {
		st.SchemaVersion = PlanStateSchemaVersion
	}
	if len(st.CheckHistory) > maxPlanCheckHistory {
		st.CheckHistory = st.CheckHistory[len(st.CheckHistory)-maxPlanCheckHistory:]
	}
	if len(st.Reviews) > maxPlanReviewHistory {
		st.Reviews = st.Reviews[len(st.Reviews)-maxPlanReviewHistory:]
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, PlanStateKey(sessionID), data)
}
