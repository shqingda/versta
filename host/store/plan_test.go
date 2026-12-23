package store

import (
	"context"
	"testing"

	"github.com/shqingda/versta/proto"
)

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
	if err := s.SavePlanState(ctx, "s1", PlanStateRecord{PlanID: "p1", Pause: &proto.PlanPause{Kind: "cancelled"}}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ReadPlanState(ctx, "s1"); err != nil || got.PlanID != "p1" || got.Pause == nil || got.Pause.Kind != "cancelled" {
		t.Fatalf("%+v, %v", got, err)
	}
	// Written by an earlier version.
	if err := s.SetSetting(ctx, AcceptedPlanKey("s1"), []byte("p1")); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSession(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{PlanStateKey("s1"), AcceptedPlanKey("s1")} {
		if raw, err := s.Setting(ctx, key); err != nil || len(raw) != 0 {
			t.Fatalf("left %s = %q (%v)", key, raw, err)
		}
	}
}
