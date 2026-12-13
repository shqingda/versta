package view

import (
	"fmt"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

type TaskView struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Status  string    `json:"status"`
	Checks  string    `json:"checks"`
	Note    string    `json:"note,omitempty"`
	Rows    []TaskRow `json:"rows"`
	Action  string    `json:"action,omitempty"`
	Label   string    `json:"label,omitempty"`
	Accept  bool      `json:"accept,omitempty"`
	Pending bool      `json:"pending,omitempty"`
}

type TaskRow struct {
	Text     string   `json:"text"`
	Status   string   `json:"status"`
	State    string   `json:"state"`
	Note     string   `json:"note,omitempty"`
	Evidence []string `json:"evidence,omitempty"`
}

func (v *Versta) ActOnPlan(id, action string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.ActOnPlan(id, action) })
}

func (s *Store) taskView() *TaskView {
	c := s.c
	p := c.Plan
	if p == nil || c.Current == nil || c.Current.Engine != "" || len(c.Approvals) > 0 {
		return nil
	}
	v := &TaskView{ID: p.ID, Title: p.Title, Checks: locales.PlanChecks(p.Validation), Pending: c.PlanPending}
	done := 0
	commands, failed := false, false
	statuses := map[string]string{"pending": locales.TaskPending(), "in_progress": locales.Running(), "completed": locales.Done(), "blocked": locales.TaskBlocked(), "skipped": locales.Skipped(), "failed": locales.Failed(), "cancelled": locales.Stopped(), "unknown": locales.TaskUnknown()}
	details := map[string]string{}
	for _, e := range c.Entries {
		if e.Role == client.Tool {
			details[e.CallID] = e.Detail
		}
	}
	add := func(step proto.PlanStep) {
		row := TaskRow{Text: step.Text, State: step.Status, Status: statuses[step.Status], Note: step.Note}
		ev := step.Evidence
		if ev.Reliable+ev.Observed > 0 {
			row.Evidence = append(row.Evidence, locales.TaskChanges(ev.Reliable, ev.Observed))
		}
		for _, tool := range ev.Tools {
			if tool.Name == "update_plan_step" {
				continue
			}
			status := statuses[tool.Status]
			if tool.Name == "shell" || tool.Name == "run_command" {
				commands = true
				failed = failed || tool.Status == "failed"
			}
			line := strings.TrimSpace(tool.Name + " " + details[tool.CallID])
			row.Evidence = append(row.Evidence, strings.TrimSpace(fmt.Sprintf("%s · %s  %s", status, line, tool.Preview)))
		}
		if step.Status == "in_progress" && !c.Busy {
			row.Status = locales.TaskPaused()
		}
		if p.Approved && step.Status != "" && len(row.Evidence) == 0 {
			row.Evidence = []string{locales.TaskNoEvidence()}
		}
		if step.Status != "" || len(row.Evidence) > 0 {
			v.Rows = append(v.Rows, row)
		}
	}
	for _, step := range p.Steps {
		if step.Status == "completed" {
			done++
		}
		add(step)
	}
	if u := p.Unassigned; u.Reliable+u.Observed > 0 || len(u.Tools) > 0 {
		add(proto.PlanStep{Text: locales.TaskOther(), Evidence: u})
	}
	v.Status = locales.PlanProgress(len(p.Steps), done)
	switch {
	case p.Accepted:
		v.Status = locales.TaskAccepted()
	case !p.Approved:
		v.Status = locales.TaskReview()
		if !c.Busy {
			v.Action, v.Label = "approve", locales.TaskApprove()
		}
	case c.Busy:
		v.Action, v.Label = "pause", locales.TaskPause()
	default:
		v.Action, v.Label = "resume", locales.TaskResume()
		v.Accept = p.Complete()
		v.Note = c.PlanStop
	}
	if p.Approved && !c.Busy {
		if failed {
			v.Note = strings.TrimSpace(v.Note + " " + locales.TaskFailedChecks())
		} else if !commands {
			v.Note = strings.TrimSpace(v.Note + " " + locales.TaskNoChecks())
		}
	}
	if p.Incomplete {
		v.Note = strings.TrimSpace(v.Note + " " + locales.TaskIncomplete())
	}
	return v
}
