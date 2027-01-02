package view

import (
	"fmt"
	"slices"
	"strings"
	"time"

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
		return reason
	}
	if strings.TrimSpace(fallbackStop) != "" {
		return strings.TrimSpace(fallbackStop)
	}
	return locales.TaskTurnEnded()
}

// Keep successful calls in the row detail. Surface exceptions even when the
// plan is collapsed. A later retry can succeed, so report counts, not a verdict.
type taskCounts []string

func (parts *taskCounts) add(n int, label func(int) string) {
	if n > 0 {
		*parts = append(*parts, label(n))
	}
}

func (parts *taskCounts) exceptions(e proto.PlanEvidence) {
	parts.add(e.Failed, locales.TaskToolFailures)
	parts.add(e.Cancelled, locales.TaskToolCancelled)
	parts.add(e.Unknown, locales.TaskToolUnknown)
}

func taskDetail(e proto.PlanEvidence) string {
	var parts taskCounts
	parts.exceptions(e)
	parts.add(e.Completed, locales.TaskToolCompleted)
	parts.add(e.Recorded, locales.TaskRecordedEdits)
	parts.add(e.Observed, locales.TaskObservedChanges)
	return strings.Join(parts, locales.ClauseSeparator())
}

func revisionSummary(check *proto.RevisionCheck, stale bool) string {
	head := check.Head[:min(len(check.Head), 8)]
	result := locales.RevisionFailed(head)
	if check.Passed {
		result = locales.RevisionPassed(head)
	}
	if stale {
		return locales.RevisionRetest() + locales.ClauseSeparator() + result
	}
	return result
}

func taskOutcome(p *proto.Plan, check *proto.RevisionCheck, stale bool) string {
	var parts taskCounts
	var failed, blocked, skipped, cancelled, unknown int
	totals := p.Unassigned
	for _, st := range p.Steps {
		switch st.Status {
		case "failed":
			failed++
		case "blocked":
			blocked++
		case "skipped":
			skipped++
		case "cancelled":
			cancelled++
		case "unreported":
			unknown++
		}
		totals.Failed += st.Evidence.Failed
		totals.Cancelled += st.Evidence.Cancelled
		totals.Unknown += st.Evidence.Unknown
	}
	parts.add(failed, locales.TaskStepsFailed)
	parts.add(blocked, locales.TaskStepsBlocked)
	parts.add(skipped, locales.TaskStepsSkipped)
	parts.add(cancelled, locales.TaskStepsCancelled)
	parts.add(unknown, locales.TaskStepsUnknown)
	parts.exceptions(totals)
	if p.EvidenceIncomplete {
		parts = append(parts, locales.TaskIncompleteRecords())
	}
	// A test of the same commit can be useful without proving an arbitrary
	// natural-language acceptance criterion. Keep that distinction visible.
	related := check != nil && check.PlanID != "" && check.PlanID == p.ID && !p.List
	if related {
		parts = append(parts, revisionSummary(check, stale))
	}
	if p.Validation != "" && (!related || !check.Matches(p.Validation)) {
		parts = append(parts, locales.TaskCheckPending())
	}
	return strings.Join(parts, locales.ClauseSeparator())
}

// Step reports do not include timestamps. Time only intervals we observe
// while this plan is open, never infer elapsed time from a completion count.
type planTiming struct {
	session, plan string
	rows          []stepTiming
}

type stepTiming struct {
	text    string
	start   time.Time
	elapsed time.Duration
}

func (p *planTiming) measure(session string, task *TaskView, now time.Time, running bool) {
	if p.session != session || p.plan != task.ID || len(p.rows) != len(task.Rows) {
		*p = planTiming{session: session, plan: task.ID, rows: make([]stepTiming, len(task.Rows))}
	}
	for i := range task.Rows {
		row, timer := &task.Rows[i], &p.rows[i]
		if row.Text != timer.text || row.State == "pending" {
			*timer = stepTiming{text: row.Text}
		}
		if running && row.State == "in_progress" {
			if timer.start.IsZero() {
				timer.start = now
			}
			row.Since = timer.start.Add(-timer.elapsed).UnixMilli()
			continue
		}
		if !timer.start.IsZero() {
			timer.elapsed += max(0, now.Sub(timer.start))
			timer.start = time.Time{}
		}
		if timer.elapsed > 0 {
			row.Took = clock(timer.elapsed)
		}
	}
}

// taskView distinguishes a step the assistant reports complete from a
// terminal step and from independent verification of the plan.
func (s *Store) taskView() *TaskView {
	c := s.c
	p := c.Plan
	if p == nil || c.Current == nil || !s.planShown() {
		s.stepTimes = planTiming{}
		return nil
	}
	v := &TaskView{ID: p.ID, Title: p.Title, Pending: c.PlanPending, Now: -1, Review: !p.Approved,
		Check: p.Validation, Rows: make([]TaskRow, 0, len(p.Steps))}
	if b := p.Budget; p.Approved && b != nil && b.MaxCalls > 0 && b.Calls >= 0 && b.Cost >= 0 && b.MaxCost > 0 {
		v.Budget = locales.TaskBudget(fmt.Sprintf("%d/%d", b.Calls, b.MaxCalls), fmt.Sprintf("$%.4f/$%g", b.Cost, b.MaxCost))
	}
	if p.List {
		v.Title = locales.Checklist()
	}
	statuses := map[string]string{
		"pending":     locales.TaskPending(),
		"in_progress": locales.Running(),
		"paused":      locales.TaskPaused(),
		"asking":      waitingFor(c.Approvals),
		"completed":   locales.TaskReportedDone(),
		"unreported":  locales.TaskUnreported(),
		"blocked":     locales.TaskBlocked(),
		"skipped":     locales.Skipped(),
		"failed":      locales.Failed(),
		"cancelled":   locales.Stopped(),
	}
	next := -1
	for i, step := range p.Steps {
		row := TaskRow{Text: step.Text, State: step.Status, Note: step.Note, Detail: taskDetail(step.Evidence)}
		switch step.Status {
		case "in_progress":
			if p.Approved {
				v.Now = i
				switch {
				case len(c.Approvals) > 0:
					row.State = "asking"
				case !c.Busy || c.Phase != client.Ready:
					row.State = "paused"
				}
			}
		case "pending":
			if next < 0 {
				next = i
			}
		case "completed":
			v.Done++
		}
		row.Status = or(statuses[row.State], locales.TaskUnknown())
		v.Rows = append(v.Rows, row)
	}
	if v.Now < 0 && p.Approved && next >= 0 {
		v.Next = locales.NextStep(v.Rows[next].Text)
	}
	if p.Approved {
		s.stepTimes.measure(c.Current.ID, v, s.now(), c.Phase == client.Ready && c.Busy && len(c.Approvals) == 0)
	}
	switch {
	case v.Review:
		v.Open = s.proposed() != nil
		if !c.Busy {
			v.Action, v.Label = "approve", locales.TaskApprove()
		}
	case p.Complete():
		check, stale := c.RevisionCheck()
		v.Summary = taskOutcome(p, check, stale)
	case p.List:
	case c.Busy:
		v.Action, v.Label = "pause", locales.TaskPause()
	default:
		v.Paused = true
		v.Summary = pauseReasonText(p.Pause, c.PlanStop)
		v.Action, v.Label = "resume", locales.TaskResume()
	}
	return v
}

// proposed is the call that made the plan under review, nil when the agent
// only wrote it as its reply. The card shows it then, not the transcript.
func (s *Store) proposed() *client.Entry {
	p := s.c.Plan
	if p == nil || p.Approved {
		return nil
	}
	for _, e := range slices.Backward(s.c.Entries) {
		if planText(e) != "" {
			return e
		}
	}
	return nil
}

// planShown tells whether the plan still has a place. One that is over makes
// room for the next turn; a list of the agent's own does once a whole turn
// went by without it.
func (s *Store) planShown() bool {
	p, turns := s.c.Plan, s.c.Turns
	if !p.Complete() && p.TurnSeq == 0 && !p.List {
		return true
	}
	last := len(turns) - 1
	worked := -1
	if p.TurnSeq > 0 {
		worked = slices.IndexFunc(turns, func(t client.Turn) bool { return t.Seq == p.TurnSeq })
	} else {
		for _, e := range slices.Backward(s.c.Entries) {
			if e.Role == client.Tool && (e.Text == "update_plan_step" || e.Text == "update_plan") {
				worked = e.Turn
				break
			}
		}
	}
	return worked == last || p.List && !p.Complete() && s.c.Busy && worked == last-1
}
