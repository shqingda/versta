package view

import (
	"strings"

	"github.com/shqingda/versta/proto"
)

// 定时任务。

// ShowAutomations shows the scheduled tasks page in place of the session,
// or goes back to the session.
func (v *Versta) ShowAutomations(open bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.page = PageSession
		if !open {
			return nil, nil
		}
		v.s.page = PageAutomations
		return v.s.c.ReadAutomations()
	})
}

// AutomationForm is the sheet for the scheduled task id, or for a new one
// when id is empty.
func (v *Versta) AutomationForm(id string) AutomationForm {
	var f AutomationForm
	v.s.call(func() { f = v.s.automationForm(id) })
	return f
}

// PickTaskModel has the page tell what the agent and model picked in the
// sheet offer; a closed sheet picks nothing.
func (v *Versta) PickTaskModel(open bool, engine, model string) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.task = nil
		if open {
			v.s.task = &taskPick{engine, strings.TrimSpace(model)}
		}
		return nil, nil
	})
}

// NextRun tells when the trigger would next run, or why it cannot.
func (v *Versta) NextRun(t Trigger) (string, error) {
	var (
		out string
		err error
	)
	v.s.call(func() { out, err = v.s.nextRun(t) })
	return out, err
}

// SaveAutomation makes the scheduled task of the sheet, or changes it.
func (v *Versta) SaveAutomation(f AutomationForm) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.saveAutomation(f) })
}

// EnableAutomation turns the scheduled task id on or off.
func (v *Versta) EnableAutomation(id string, on bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		a := v.s.automation(id)
		if a == nil {
			return nil, errNoRequest
		}
		b := *a
		b.Enabled, b.ScheduleApproved = on, on
		return v.s.c.UpsertAutomation(b)
	})
}

// DuplicateAutomation makes a copy of the scheduled task id, turned off.
func (v *Versta) DuplicateAutomation(id string) error {
	return v.s.act(func() ([]proto.Command, error) {
		a := v.s.automation(id)
		if a == nil {
			return nil, errNoRequest
		}
		mode := a.Mode
		if mode == "full" {
			mode = "ask"
		}
		return v.s.c.UpsertAutomation(proto.Automation{Name: a.Name + " 2", Prompt: a.Prompt, Cwd: a.Cwd, Schedule: a.Schedule, Mode: mode, Engine: a.Engine, Model: a.Model, Effort: a.Effort, Notify: a.Notify})
	})
}

// RunAutomation runs the scheduled task id now.
func (v *Versta) RunAutomation(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.RunAutomation(id) })
}

// DeleteAutomation deletes the scheduled task id.
func (v *Versta) DeleteAutomation(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.DeleteAutomation(id) })
}

// AutomationHistory opens a page of past runs, newest first.
func (v *Versta) AutomationHistory(id string, before int64) error {
	return v.s.act(func() ([]proto.Command, error) {
		return v.s.c.ReadAutomationHistory(proto.AutomationQuery{ID: id, Before: before})
	})
}
