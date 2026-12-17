package host

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

type taskRunner struct {
	db      *store.Store
	created chan proto.SessionCreate
	fail    bool
}

func (r *taskRunner) Create(ctx context.Context, p proto.SessionCreate) (proto.Session, error) {
	if r.fail {
		return proto.Session{}, errors.New("unavailable")
	}
	r.created <- p
	id := NewID()
	return proto.Session{ID: id}, r.db.CreateSession(ctx, store.Session{ID: id, Cwd: p.Cwd})
}
func (r *taskRunner) Prompt(context.Context, proto.Prompt, string) (proto.PromptResult, error) {
	return proto.PromptResult{}, nil
}

func taskHost(t *testing.T) (*Host, *taskRunner) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	r := &taskRunner{db: db, created: make(chan proto.SessionCreate, 10)}
	return &Host{Store: db, Runner: r}, r
}

func TestAutomationLifecycle(t *testing.T) {
	h, r := taskHost(t)
	ctx := t.Context()
	a := proto.Automation{Name: "check", Prompt: "test", Cwd: t.TempDir(), Schedule: "@every 1h", Mode: "full", Engine: "codex", Model: "fixture", Effort: "high", Notify: "attention", Enabled: true}
	if _, err := h.UpsertAutomation(ctx, a); err == nil {
		t.Fatal("unconfirmed full access")
	}
	a.ConfirmFull = true
	a.ScheduleApproved = true
	a, err := h.UpsertAutomation(ctx, a)
	if err != nil || a.ConfirmFull {
		t.Fatal(a, err)
	}
	now := a.NextRunAt.Add(7*time.Hour + 5*time.Minute)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { h.tickAutomations(ctx, now) })
	}
	wg.Wait()
	if len(r.created) != 1 {
		t.Fatalf("created %d sessions", len(r.created))
	}
	if p := <-r.created; p.Engine != a.Engine || p.Model != a.Model || p.Effort != a.Effort || p.Mode != a.Mode {
		t.Fatal(p)
	}
	check := func(status string) proto.Automation {
		t.Helper()
		list, err := h.ListAutomations(ctx)
		if err != nil || len(list.Items) != 1 || list.Items[0].LastStatus != status {
			t.Fatal(list, err)
		}
		return list.Items[0]
	}
	run := check("running")
	if !run.NextRunAt.Equal(now.Add(55 * time.Minute)) {
		t.Fatal(run.NextRunAt)
	}
	if _, err = h.RunAutomationNow(ctx, a.ID); err == nil {
		t.Fatal("overlap")
	}
	record := func(typ string, data any) {
		t.Helper()
		if err = h.Record(ctx, run.LastSessionID, typ, data); err != nil {
			t.Fatal(err)
		}
	}
	record(proto.EventApprovalRequest, struct{}{})
	check("waiting")
	record(proto.EventApprovalResolved, struct{}{})
	check("running")
	record(proto.EventTurnEnd, proto.TurnEnd{Error: "fixture error"})
	record(proto.EventTurnEnd, proto.TurnEnd{})
	check("error")
	run, err = h.RunAutomationNow(ctx, a.ID)
	if err != nil || !run.NextRunAt.Equal(now.Add(55*time.Minute)) {
		t.Fatal(run, err)
	}
	record(proto.EventTurnEnd, proto.TurnEnd{})
	check("ok")
	r.fail = true
	failed, err := h.RunAutomationNow(ctx, a.ID)
	if err != nil || failed.LastSessionID != "" || failed.LastStatus != "error" {
		t.Fatal(failed, err)
	}
	history, err := h.Store.AutomationHistory(ctx, proto.AutomationQuery{ID: a.ID})
	if err != nil || len(history.Items) != 3 || history.Items[0].Error != "unavailable" || history.Items[1].Status != "ok" || history.Items[2].Error != "fixture error" {
		t.Fatal(history, err)
	}
}

func TestAutomationLegacyHistoryAndRecovery(t *testing.T) {
	h, r := taskHost(t)
	ctx := t.Context()
	old := proto.Automation{ID: "legacy", Name: "old", Prompt: "test", Cwd: t.TempDir(), LastStatus: "ok", LastSessionID: "old", LastRunAt: time.Now().Add(-time.Hour)}
	raw, _ := json.Marshal([]proto.Automation{old})
	if err := h.Store.SetSetting(ctx, automationsKey, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := h.RunAutomationNow(ctx, old.ID); err != nil {
		t.Fatal(err)
	}
	if err := h.RecoverAutomations(ctx); err != nil {
		t.Fatal(err)
	}
	r.fail = true
	for range 50 {
		if _, err := h.RunAutomationNow(ctx, old.ID); err != nil {
			t.Fatal(err)
		}
	}
	q := proto.AutomationQuery{ID: old.ID}
	first, err := h.Store.AutomationHistory(ctx, q)
	if err != nil || len(first.Items) != 50 || first.Before == 0 {
		t.Fatal(err, first.Before)
	}
	q.Before = first.Before
	second, err := h.Store.AutomationHistory(ctx, q)
	if err != nil || len(second.Items) != 2 || second.Items[0].Error != "Interrupted" || second.Items[1].Session != "old" {
		t.Fatal(second, err)
	}
	if err = h.DeleteAutomation(ctx, q.ID); err != nil {
		t.Fatal(err)
	}
	if page, err := h.Store.AutomationHistory(ctx, q); err != nil || len(page.Items) != 0 {
		t.Fatal(page, err)
	}
}

func TestA0LegacyAutomationNeedsOptIn(t *testing.T) {
	h, r := taskHost(t)
	a := proto.Automation{ID: "legacy", Name: "old", Prompt: "fixture", Schedule: "@hourly", Engine: "codex", Enabled: true, NextRunAt: time.Now().Add(-time.Hour)}
	raw, _ := json.Marshal([]proto.Automation{a})
	if err := h.Store.SetSetting(t.Context(), automationsKey, raw); err != nil {
		t.Fatal(err)
	}
	h.tickAutomations(t.Context(), time.Now())
	if _, err := h.executeAutomation(t.Context(), a.ID, time.Now(), true); err == nil {
		t.Fatal("unapproved run claimed")
	}
	list, err := h.ListAutomations(t.Context())
	if err != nil || len(list.Items) != 1 || list.Items[0].Enabled || len(r.created) != 0 {
		t.Fatal(list, err)
	}
	a.ScheduleApproved = true
	enabled, err := h.UpsertAutomation(t.Context(), a)
	if err != nil || !enabled.Enabled || !enabled.NextRunAt.After(time.Now()) {
		t.Fatal(enabled, err)
	}
	h.tickAutomations(t.Context(), enabled.NextRunAt)
	if len(r.created) != 1 {
		t.Fatal("approved run missing")
	}
}
