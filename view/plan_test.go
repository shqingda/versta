package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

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
	if v := task(proto.Plan{Approved: true, Steps: steps("in_progress", "pending")}, true); v.Action != "pause" || v.Rows[0].Status != locales.Running() {
		t.Fatalf("under way: %+v", v)
	}
	pause := &proto.PlanPause{Kind: "cancelled", StepIndex: 2}
	v := task(proto.Plan{Approved: true, Pause: pause, Steps: steps("completed", "in_progress")}, false)
	if v.Action != "resume" || v.Tone != ToneWarn || !strings.Contains(v.Summary, locales.PauseReasonCancelled()) || v.Rows[1].Status != locales.TaskPaused() {
		t.Fatalf("paused: %+v", v)
	}
	// Over is over, however the steps went.
	for _, list := range [][]proto.PlanStep{steps("completed", "completed"), steps("completed", "blocked", "skipped")} {
		for _, busy := range []bool{true, false} {
			if v := task(proto.Plan{Approved: true, Steps: list}, busy); v.Status != fmt.Sprintf("%d/%d", len(list), len(list)) || v.Action != "" || v.Summary != "" || v.Tone != "" || v.Review {
				t.Fatalf("over: %+v", v)
			}
		}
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
		if v := task(list, busy); v == nil || v.Action != "" || v.Tone != "" || v.Status != "1/2" {
			t.Fatalf("a list: %+v", v)
		}
	}
	s.c.Turns = append(s.c.Turns, client.Turn{Seq: 3})
	if task(list, true) == nil || task(list, false) != nil {
		t.Fatal("a list of the turn before")
	}
}
