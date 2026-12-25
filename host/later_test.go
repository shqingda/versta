package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

type promptRunner struct{ got []proto.Prompt }

func (*promptRunner) Create(context.Context, proto.SessionCreate) (proto.Session, error) {
	return proto.Session{}, errors.New("no")
}
func (r *promptRunner) Prompt(_ context.Context, p proto.Prompt, _ string) (proto.PromptResult, error) {
	r.got = append(r.got, p)
	return proto.PromptResult{}, nil
}

func TestResumeAtItsTime(t *testing.T) {
	h, _ := taskHost(t)
	r := &promptRunner{}
	h.Runner = r
	ctx := t.Context()
	now := time.Now().Truncate(time.Millisecond)
	set := func(id string, at time.Time) {
		t.Helper()
		if s, err := h.Flag(ctx, proto.SessionFlag{SessionID: id, Resume: &at}); err != nil || !s.ResumeAt.Equal(at) {
			t.Fatal(s, err)
		}
	}
	for _, id := range []string{"due", "late", "stirred", "cancelled", "away"} {
		if err := h.Store.CreateSession(ctx, store.Session{ID: id, Cwd: "/w"}); err != nil {
			t.Fatal(err)
		}
		set(id, now.Add(time.Hour))
	}
	set("late", now.Add(-48*time.Hour))
	set("cancelled", time.Time{})
	yes := true
	if s, err := h.Flag(ctx, proto.SessionFlag{SessionID: "away", Archived: &yes}); err != nil || s.ResumeAt.IsZero() {
		t.Fatal("another flag took the time", s, err)
	}
	h.resumeDue(ctx, now)
	if len(r.got) != 0 || h.PendingResumes(ctx) != 3 {
		t.Fatal("before its time", r.got, h.PendingResumes(ctx))
	}
	if err := h.Record(ctx, "stirred", proto.EventTurnStart, struct{}{}); err != nil {
		t.Fatal(err)
	}
	h.resumeDue(ctx, now.Add(2*time.Hour))
	h.resumeDue(ctx, now.Add(2*time.Hour))
	if len(r.got) != 1 || r.got[0].SessionID != "due" || r.got[0].Text != locales.ContinuePrompt() || h.PendingResumes(ctx) != 0 {
		t.Fatal(r.got, h.PendingResumes(ctx))
	}
}

func TestSnoozeEndsWithATurn(t *testing.T) {
	h, _ := taskHost(t)
	ctx := t.Context()
	h.Store.CreateSession(ctx, store.Session{ID: "x", Cwd: "/w"})
	until := time.Now().Add(time.Hour).Truncate(time.Millisecond)
	if s, err := h.Flag(ctx, proto.SessionFlag{SessionID: "x", Snooze: &until}); err != nil || !s.SnoozedUntil.Equal(until) {
		t.Fatal(s, err)
	}
	h.Record(ctx, "x", proto.EventTurnStart, struct{}{})
	if x, err := h.Session(ctx, "x"); err != nil || !x.SnoozedUntil.IsZero() {
		t.Fatal(x, err)
	}
}
