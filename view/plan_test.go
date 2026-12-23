package view

import (
	"fmt"
	"strings"
	"testing"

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
}
