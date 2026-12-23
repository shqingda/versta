package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func TestPlanAcceptanceLegacyAndStrictPersistence(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "plan.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSession(ctx, Session{ID: "s1", Cwd: "/work"}); err != nil {
		t.Fatal(err)
	}

	// Empty returns zero envelope.
	env, err := s.ReadPlanAcceptance(ctx, "s1")
	if err != nil || env.Current != nil || env.LegacyAcceptedID != "" {
		t.Fatalf("empty envelope = %+v, %v", env, err)
	}

	// Legacy 0.3.2 plain plan-ID string is historical-only and NEVER grants Current.
	if err := s.SetSetting(ctx, AcceptedPlanKey("s1"), []byte("3f8c-legacy-plan")); err != nil {
		t.Fatal(err)
	}
	env, err = s.ReadPlanAcceptance(ctx, "s1")
	if err != nil {
		t.Fatalf("read legacy: %v", err)
	}
	if env.Current != nil {
		t.Fatalf("legacy plain string must never populate Current: %+v", env.Current)
	}
	if env.LegacyAcceptedID != "3f8c-legacy-plan" {
		t.Fatalf("LegacyAcceptedID = %q, want 3f8c-legacy-plan", env.LegacyAcceptedID)
	}

	// Invalid record fails closed on save.
	if err := s.SavePlanAcceptance(ctx, "s1", proto.PlanAcceptanceRecord{}); err == nil {
		t.Fatal("empty acceptance record should be rejected")
	}

	// Strict v2 save preserves LegacyAcceptedID and stores Current.
	rec1 := proto.PlanAcceptanceRecord{
		Binding: proto.PlanBinding{
			SessionID:     "s1",
			PlanID:        "p1",
			PlanHash:      "ph1",
			WorkspaceHash: "wh1",
			EvidenceHash:  "eh1",
			Digest:        "d1",
		},
		ReviewID:    "rev-1",
		ConfirmedBy: "user",
		ConfirmedAt: time.Now().UTC().Truncate(time.Second),
	}
	if err := s.SavePlanAcceptance(ctx, "s1", rec1); err != nil {
		t.Fatal(err)
	}

	// Second save moves rec1 into History and updates Current.
	rec2 := rec1
	rec2.Binding.WorkspaceHash = "wh2"
	rec2.Binding.Digest = "d2"
	rec2.ReviewID = "rev-2"
	if err := s.SavePlanAcceptance(ctx, "s1", rec2); err != nil {
		t.Fatal(err)
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Reopen DB and verify persistence.
	s, err = Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	env, err = s.ReadPlanAcceptance(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if env.SchemaVersion != PlanAcceptanceSchemaVersion {
		t.Fatalf("schemaVersion = %d, want %d", env.SchemaVersion, PlanAcceptanceSchemaVersion)
	}
	if env.LegacyAcceptedID != "3f8c-legacy-plan" {
		t.Fatalf("lost legacy ID: %q", env.LegacyAcceptedID)
	}
	if env.Current == nil || env.Current.Binding.Digest != "d2" || env.Current.ReviewID != "rev-2" {
		t.Fatalf("Current = %+v", env.Current)
	}
	if len(env.History) != 1 || env.History[0].Binding.Digest != "d1" {
		t.Fatalf("History = %+v", env.History)
	}

	// Schema < 2 JSON is downgraded to historical-only.
	if err := s.SetSetting(ctx, AcceptedPlanKey("s1"), []byte(`{"schemaVersion":1,"current":{"schemaVersion":1,"binding":{"digest":"old"},"reviewId":"r","confirmedBy":"user"}}`)); err != nil {
		t.Fatal(err)
	}
	env, err = s.ReadPlanAcceptance(ctx, "s1")
	if err != nil || env.Current != nil || len(env.History) != 1 {
		t.Fatalf("v1 downgrade = %+v, %v", env, err)
	}

	// Corrupt JSON fails closed.
	if err := s.SetSetting(ctx, AcceptedPlanKey("s1"), []byte(`{"schemaVersion":2,"current":`)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadPlanAcceptance(ctx, "s1"); err == nil {
		t.Fatal("corrupt acceptance JSON must fail closed")
	}
}

func TestPlanStateAndDeleteSessionCleanup(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.CreateSession(ctx, Session{ID: "s1", Cwd: "/work"}); err != nil {
		t.Fatal(err)
	}

	zero := 0
	st := PlanStateRecord{
		PlanID:            "p1",
		PlanHash:          "ph1",
		ExecutorActorID:   "ogma:exec-1",
		ExecutorSessionID: "exec-1",
		Checks: []proto.PlanCheck{{
			ID:            "test",
			Title:         "go test",
			Required:      true,
			Phase:         "verification",
			Status:        proto.CheckPassed,
			ExitCode:      &zero,
			OutputState:   "full",
			PlanHash:      "ph1",
			WorkspaceHash: "wh1",
		}},
		Pause: &proto.PlanPause{
			Kind:      "cancelled",
			Reason:    "user stopped",
			StepIndex: 2,
			StepText:  "Run tests",
			TurnSeq:   14,
		},
	}
	if err := s.SavePlanState(ctx, "s1", st); err != nil {
		t.Fatal(err)
	}
	got, err := s.ReadPlanState(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if got.PlanID != "p1" || got.ExecutorActorID != "ogma:exec-1" || got.Pause == nil || got.Pause.Kind != "cancelled" || got.Pause.StepIndex != 2 {
		t.Fatalf("ReadPlanState = %+v", got)
	}

	// Corrupt state JSON fails closed.
	if err := s.SetSetting(ctx, PlanStateKey("s1"), []byte("{bad json")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadPlanState(ctx, "s1"); err == nil {
		t.Fatal("corrupt plan state JSON must fail closed")
	}

	// Restore valid state + acceptance and verify DeleteSession cleans up both keys.
	if err := s.SavePlanState(ctx, "s1", st); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePlanAcceptance(ctx, "s1", proto.PlanAcceptanceRecord{
		Binding:     proto.PlanBinding{SessionID: "s1", PlanID: "p1", PlanHash: "ph1", WorkspaceHash: "wh1", EvidenceHash: "eh1", Digest: "d1"},
		ReviewID:    "rev1",
		ConfirmedBy: "user",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSession(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{PlanStateKey("s1"), AcceptedPlanKey("s1")} {
		raw, err := s.Setting(ctx, key)
		if err != nil || len(raw) != 0 {
			t.Fatalf("DeleteSession left %s = %q (%v)", key, raw, err)
		}
	}
}
