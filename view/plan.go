package view

import (
	"fmt"
	"slices"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func (v *Versta) ActOnPlan(id, action string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.ActOnPlan(id, action) })
}

func pauseReasonText(pause *proto.PlanPause, fallbackStop string) string {
	var reason string
	if pause != nil {
		switch pause.Kind {
		case "turn_ended":
			reason = locales.TaskTurnEnded()
		case "cancelled":
			reason = locales.PauseReasonCancelled()
		case "step_limit":
			reason = locales.PauseReasonStepLimit()
		case "max_tokens":
			reason = locales.PauseReasonMaxTokens()
		case "refusal":
			reason = locales.PauseReasonRefusal()
		case "error":
			if strings.TrimSpace(pause.Reason) != "" {
				reason = locales.PauseReasonError(strings.TrimSpace(pause.Reason))
			} else {
				reason = locales.PauseReasonUnknown()
			}
		case "interrupted":
			if strings.TrimSpace(pause.Reason) != "" {
				reason = locales.PauseReasonInterrupted(strings.TrimSpace(pause.Reason))
			} else {
				reason = locales.PauseReasonUnknown()
			}
		case "unknown":
			if strings.TrimSpace(fallbackStop) != "" {
				reason = strings.TrimSpace(fallbackStop)
			} else {
				reason = locales.PauseReasonUnknown()
			}
		default:
			if strings.TrimSpace(pause.Reason) != "" {
				reason = strings.TrimSpace(pause.Reason)
			} else if strings.TrimSpace(fallbackStop) != "" {
				reason = strings.TrimSpace(fallbackStop)
			} else {
				reason = locales.PauseReasonUnknown()
			}
		}
		if pause.StepIndex > 0 {
			return locales.PausedAtStep(pause.StepIndex, reason)
		}
		return reason
	}
	if strings.TrimSpace(fallbackStop) != "" {
		return strings.TrimSpace(fallbackStop)
	}
	return locales.TaskTurnEnded()
}

// taskView is the checklist of the current plan. A plan is over once no step
// is left: whether the work is right is for the user to see, not for it to say.
func (s *Store) taskView() *TaskView {
	c := s.c
	p := c.Plan
	if p == nil || c.Current == nil || len(c.Approvals) > 0 {
		return nil
	}
	if (p.Complete() || p.TurnSeq > 0) && s.pastPlan() {
		return nil
	}
	v := &TaskView{ID: p.ID, Title: p.Title, Pending: c.PlanPending}
	statuses := map[string]string{
		"pending":     locales.TaskPending(),
		"in_progress": locales.Running(),
		"completed":   locales.Done(),
		"blocked":     locales.TaskBlocked(),
		"skipped":     locales.Skipped(),
		"failed":      locales.Failed(),
		"cancelled":   locales.Stopped(),
	}
	done := 0
	for _, step := range p.Steps {
		row := TaskRow{Text: step.Text, State: step.Status, Status: statuses[step.Status]}
		if row.Status == "" {
			row.Status = locales.TaskUnknown()
		}
		switch {
		case step.Status == "in_progress" && !c.Busy:
			row.Status = locales.TaskPaused()
		case step.Status != "pending" && step.Status != "in_progress":
			done++
		}
		v.Rows = append(v.Rows, row)
	}
	v.Status = fmt.Sprintf("%d/%d", done, len(p.Steps))
	switch {
	case !p.Approved:
		v.Status, v.Review = locales.TaskReview(), true
		if !c.Busy {
			v.Action, v.Label = "approve", locales.TaskApprove()
		}
	case p.Complete():
	case c.Busy:
		v.Action, v.Label = "pause", locales.TaskPause()
	default:
		v.Status = locales.TaskPaused() + " " + v.Status
		v.Tone = ToneWarn
		v.Summary = pauseReasonText(p.Pause, c.PlanStop)
		v.Action, v.Label = "resume", locales.TaskResume()
	}
	return v
}

// pastPlan tells whether a turn began after the one that worked on the plan
// last: a plan that is over then makes room.
func (s *Store) pastPlan() bool {
	if seq := s.c.Plan.TurnSeq; seq > 0 && len(s.c.Turns) > 0 {
		return s.c.Turns[len(s.c.Turns)-1].Seq > seq
	}
	for _, e := range slices.Backward(s.c.Entries) {
		if e.Role == client.Tool && e.Text == "update_plan_step" {
			return e.Turn < len(s.c.Turns)-1
		}
	}
	return len(s.c.Turns) > 0
}
