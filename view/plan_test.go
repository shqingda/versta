package view

import (
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func TestPlanStepTiming(t *testing.T) {
	s := composing(t)
	now := time.Unix(1700000000, 0)
	s.now = func() time.Time { return now }
	s.c.Busy = true
	s.c.Plan = &proto.Plan{ID: "p", Approved: true, Steps: []proto.PlanStep{
		{Text: "read", Status: "completed"}, {Text: "edit", Status: "in_progress"}, {Text: "test", Status: "pending"},
	}}
	check := func(since int64, took string) {
		t.Helper()
		rows := s.taskView().Rows
		if rows[1].Since != since || rows[1].Took != took || rows[0].Took != "" || rows[0].Since != 0 || rows[2].Since != 0 {
			t.Fatalf("wanted %d, %q for edit, got %+v", since, took, rows)
		}
	}
	check(now.UnixMilli(), "")
	now = now.Add(12 * time.Second)
	s.c.Approvals = []proto.Approval{{ID: "approve"}}
	check(0, "0:12")
	if v := s.taskView(); v.Now != 1 || v.Done != 1 || v.Rows[1].State != "asking" || v.Rows[1].Status != waitingFor(s.c.Approvals) {
		t.Fatalf("waiting for approval: %+v", v)
	}
	now = now.Add(time.Minute)
	s.c.Approvals = nil
	check(now.Add(-12*time.Second).UnixMilli(), "")
	now = now.Add(5 * time.Second)
	s.c.Busy = false
	check(0, "0:17")
	now = now.Add(time.Minute)
	s.c.Busy = true
	check(now.Add(-17*time.Second).UnixMilli(), "")
	now = now.Add(44 * time.Second)
	s.c.Plan.Steps[1].Status = "completed"
	check(0, "1:01")
	if v := s.taskView(); v.Now != -1 || v.Next != locales.NextStep("test") || v.Done != 2 {
		t.Fatalf("between steps: %+v", v)
	}
	s.c.Current.ID = "other"
	check(0, "")
}

func TestPlanRevisionCheck(t *testing.T) {
	s := composing(t)
	c := s.c
	p := &proto.Plan{ID: "p", Approved: true, Validation: "go test ./...", Steps: []proto.PlanStep{{Status: "completed"}}}
	c.Plan = p
	w := &c.Workspace
	w.Head = "0123456789abcdef"
	q := proto.CommitTest{SessionID: c.Current.ID, Cwd: c.Current.Cwd, Head: w.Head, PlanID: p.ID, Command: p.Validation}
	r := q.Check(true)
	w.LastCheck = &r
	expect := func(want ...string) {
		t.Helper()
		if v := s.taskView(); v == nil || v.Summary != strings.Join(want, locales.ClauseSeparator()) {
			t.Fatalf("expected %q, got %+v", want, v)
		}
	}
	pass := locales.RevisionPassed("01234567")
	expect(pass)
	if c.CanPublishChecked(w.Head) {
		t.Fatal("a restored receipt enabled publication")
	}
	w.Dirty = true
	expect(locales.RevisionRetest(), pass)
	w.Dirty, w.Head = false, "other"
	expect(locales.RevisionRetest(), pass)
	w.Head = q.Head
	p.Validation = "All tests are green"
	expect(pass, locales.TaskCheckPending())
	p.ID = "other"
	expect(locales.TaskCheckPending())
	p.ID, p.Validation = q.PlanID, q.Command
	p.Unassigned.Failed = 1
	r.Passed = false
	expect(locales.TaskToolFailures(1), locales.RevisionFailed("01234567"))
	r.SessionID = "other"
	expect(locales.TaskToolFailures(1), locales.TaskCheckPending())
}

func TestPlanCard(t *testing.T) {
	s := composing(t)
	steps := func(statuses ...string) (list []proto.PlanStep) {
		for _, st := range statuses {
			list = append(list, proto.PlanStep{Text: st, Status: st})
		}
		return list
	}
	task := func(p proto.Plan, busy bool) *TaskView {
		p.ID, p.Title = "p", "Fix"
		s.c.Plan, s.c.Busy = &p, busy
		return s.taskView()
	}
	if v := task(proto.Plan{Steps: steps("pending")}, false); !v.Review || v.Action != "approve" {
		t.Fatalf("proposed: %+v", v)
	}
	if v := task(proto.Plan{Approved: true, Steps: steps("pending")}, true); v.Now != -1 || v.Next != locales.NextStep("pending") || v.Done != 0 {
		t.Fatalf("not started: %+v", v)
	}
	if v := task(proto.Plan{Approved: true, Steps: steps("in_progress", "pending")}, true); v.Action != "pause" || v.Rows[0].Status != locales.Running() {
		t.Fatalf("under way: %+v", v)
	}
	budget := &proto.TaskBudget{Calls: 3, MaxCalls: 6, Cost: 0.25, MaxCost: 5}
	if v := task(proto.Plan{Approved: true, Steps: steps("in_progress"), Budget: budget}, true); !strings.Contains(v.Budget, "3/6") || !strings.Contains(v.Budget, "$0.2500/$5") {
		t.Fatalf("task usage: %+v", v)
	}
	pause := &proto.PlanPause{Kind: "cancelled", StepIndex: 2}
	v := task(proto.Plan{Approved: true, Pause: pause, Steps: steps("completed", "in_progress")}, false)
	if v.Action != "resume" || !v.Paused || v.Now != 1 || !strings.Contains(v.Summary, locales.PauseReasonCancelled()) || v.Rows[1].Status != locales.TaskPaused() {
		t.Fatalf("paused: %+v", v)
	}
	// A terminal step may not count towards delivery.
	for _, tc := range []struct {
		steps   []proto.PlanStep
		done    int
		summary string
	}{
		{steps("completed", "completed"), 2, ""},
		{steps("completed", "blocked", "skipped"), 1, locales.TaskStepsBlocked(1) + locales.ClauseSeparator() + locales.TaskStepsSkipped(1)},
		{steps("failed", "cancelled"), 0, locales.TaskStepsFailed(1) + locales.ClauseSeparator() + locales.TaskStepsCancelled(1)},
		{steps("unreported", "unreported"), 0, locales.TaskStepsUnknown(2)},
	} {
		for _, busy := range []bool{true, false} {
			if v := task(proto.Plan{Approved: true, Steps: tc.steps}, busy); v.Done != tc.done || v.Now != -1 || v.Action != "" || v.Summary != tc.summary || v.Paused || v.Review {
				t.Fatalf("over: %+v", v)
			}
		}
	}
	p := proto.Plan{Approved: true, Steps: steps("completed"), Validation: "Run tests"}
	if v := task(p, false); v.Check != p.Validation || v.Summary != locales.TaskCheckPending() {
		t.Fatalf("self-report counted as validation: %+v", v)
	}
	p.Steps[0].Evidence = proto.PlanEvidence{Recorded: 1, Observed: 2, Completed: 3, Failed: 1}
	p.Unassigned = proto.PlanEvidence{Unknown: 1, Failed: 1}
	p.EvidenceIncomplete = true
	v = task(p, false)
	for _, want := range []string{locales.TaskToolFailures(2), locales.TaskToolUnknown(1), locales.TaskIncompleteRecords()} {
		if !strings.Contains(v.Summary, want) {
			t.Errorf("missing %q from %q", want, v.Summary)
		}
	}
	for _, want := range []string{locales.TaskToolFailures(1), locales.TaskToolCompleted(3), locales.TaskRecordedEdits(1), locales.TaskObservedChanges(2)} {
		if !strings.Contains(v.Rows[0].Detail, want) {
			t.Errorf("missing %q from row %+v", want, v.Rows[0])
		}
	}
	if strings.Contains(v.Rows[0].Detail, locales.TaskToolUnknown(1)) {
		t.Fatal("attributed an unassigned tool to a step")
	}

	// It stays while its turn is the last one, and then makes room.
	over := proto.Plan{Approved: true, Steps: steps("completed")}
	s.c.Turns = []client.Turn{{Seq: 1, Done: true}}
	s.c.Entries = []*client.Entry{{Role: client.Tool, Text: "update_plan_step", Turn: 0}}
	if task(over, false) == nil {
		t.Fatal("gone with its own turn")
	}
	s.c.Turns = append(s.c.Turns, client.Turn{Seq: 2})
	if task(over, true) != nil {
		t.Fatal("in the way of the next turn")
	}
	if task(proto.Plan{Approved: true, Steps: steps("completed", "pending")}, false) == nil {
		t.Fatal("lost an unfinished plan")
	}

	// The agent's own list asks for nothing, stays when a question comes up,
	// and is gone once a turn went by without it.
	list := proto.Plan{Approved: true, List: true, Steps: steps("completed", "in_progress")}
	s.c.Entries = append(s.c.Entries, &client.Entry{Role: client.Tool, Text: "update_plan", Turn: 1})
	s.c.Approvals = []proto.Approval{{CallID: "c"}}
	for _, busy := range []bool{true, false} {
		if v := task(list, busy); v == nil || v.Action != "" || v.Paused || v.Done != 1 || v.Now != 1 {
			t.Fatalf("a list: %+v", v)
		}
	}
	s.c.Turns = append(s.c.Turns, client.Turn{Seq: 3})
	if task(list, true) == nil || task(list, false) != nil {
		t.Fatal("a list of the turn before")
	}
}
