package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

const automationsKey = "automations:v1"

// Runner is the part of a kernel that starts sessions and their turns.
type Runner interface {
	Create(ctx context.Context, p proto.SessionCreate) (proto.Session, error)
	Prompt(ctx context.Context, p proto.Prompt, receipt string) (proto.PromptResult, error)
}

// StartAutomations starts the background scheduler loop until ctx is cancelled.
// The loop also tidies the database: soon after the start, not during it, and
// then once a day.
func (h *Host) StartAutomations(ctx context.Context) {
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		var tidied time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				h.tickAutomations(ctx, now)
				h.resumeDue(ctx, now)
				if now.Sub(tidied) >= 24*time.Hour {
					tidied = now
					_ = h.Store.Tidy(ctx, now) // what is left goes the next day
				}
			}
		}
	}()
}

// WaitAutomations waits for the scheduler to stop once its context is cancelled.
func (h *Host) WaitAutomations() { h.wg.Wait() }

func (h *Host) loadAutomations(ctx context.Context) ([]proto.Automation, error) {
	b, err := h.Store.Setting(ctx, automationsKey)
	if err != nil || len(b) == 0 {
		return nil, err
	}
	var items []proto.Automation
	if err := json.Unmarshal(b, &items); err != nil {
		return nil, err
	}
	// Older forms silently enabled schedules. Do not run those records until
	// the user explicitly enables them with the existing task switch.
	for i := range items {
		if !items[i].ScheduleApproved {
			items[i].Enabled = false
			items[i].NextRunAt = time.Time{}
		}
	}
	return items, nil
}

// ListAutomations returns all configured background/scheduled automations.
func (h *Host) ListAutomations(ctx context.Context) (proto.AutomationList, error) {
	items, err := h.loadAutomations(ctx)
	if err != nil {
		return proto.AutomationList{}, err
	}
	return proto.AutomationList{Items: items}, nil
}

func (h *Host) updateTask(ctx context.Context, id string, fn func(*proto.Automation) error) (out proto.Automation, err error) {
	err = h.Store.UpdateAutomations(ctx, automationsKey, func(items *[]proto.Automation) error {
		for i := range *items {
			a := &(*items)[i]
			if a.ID != id {
				continue
			}
			if err := fn(a); err != nil {
				return err
			}
			out = *a
			return nil
		}
		return proto.Errorf("not_found", "automation %q not found", id)
	})
	return
}

// UpsertAutomation never accepts run state from a client.
func (h *Host) UpsertAutomation(ctx context.Context, a proto.Automation) (proto.Automation, error) {
	a.Name = strings.TrimSpace(a.Name)
	a.Prompt = strings.TrimSpace(a.Prompt)
	a.Schedule = strings.TrimSpace(a.Schedule)
	a.Model = strings.TrimSpace(a.Model)
	if a.Name == "" || a.Prompt == "" {
		return proto.Automation{}, proto.Errorf("bad_request", "name and prompt required")
	}
	if a.Schedule == "" {
		a.Schedule = "@daily"
	}
	if a.Mode == "" {
		a.Mode = "auto"
	}
	if !ValidMode(a.Mode) || a.Engine == "default" || !slices.Contains([]string{"", "all", "attention", "off"}, a.Notify) {
		return proto.Automation{}, proto.Errorf("bad_request", "invalid automation settings")
	}
	if a.Cwd == "" {
		a.Cwd, _ = os.UserHomeDir()
	}
	next, err := NextCronRun(a.Schedule, time.Now())
	if err != nil {
		return proto.Automation{}, proto.Errorf("bad_request", "invalid schedule: %v", err)
	}
	confirmed := a.ConfirmFull
	a.ConfirmFull = false
	a.Enabled = a.Enabled && a.ScheduleApproved
	a.ScheduleApproved = a.Enabled
	a.NextRunAt = time.Time{}
	if a.Enabled {
		a.NextRunAt = next
	}
	err = h.Store.UpdateAutomations(ctx, automationsKey, func(items *[]proto.Automation) error {
		var old proto.Automation
		i := len(*items)
		if a.ID == "" {
			a.ID = NewID()
			*items = append(*items, proto.Automation{})
		} else {
			i = slices.IndexFunc(*items, func(x proto.Automation) bool { return x.ID == a.ID })
			if i < 0 {
				return proto.Errorf("not_found", "automation not found")
			}
			old = (*items)[i]
		}
		if a.Mode == "full" && !confirmed && (old.Mode != "full" || old.Prompt != a.Prompt || old.Cwd != a.Cwd || old.Engine != a.Engine || old.Model != a.Model || old.Effort != a.Effort) {
			return proto.Errorf("bad_request", "confirm full access before saving")
		}
		if old.ScheduleApproved && old.Enabled && a.Enabled && old.Schedule == a.Schedule && !old.NextRunAt.IsZero() {
			a.NextRunAt = old.NextRunAt
		}
		a.RunID, a.LastRunAt, a.LastSessionID, a.LastStatus, a.LastError = old.RunID, old.LastRunAt, old.LastSessionID, old.LastStatus, old.LastError
		(*items)[i] = a
		return nil
	})
	return a, err
}

func (h *Host) DeleteAutomation(ctx context.Context, id string) error {
	return h.Store.UpdateAutomations(ctx, automationsKey, func(items *[]proto.Automation) error {
		*items = slices.DeleteFunc(*items, func(a proto.Automation) bool { return a.ID == id })
		return nil
	})
}

func (h *Host) RunAutomationNow(ctx context.Context, id string) (proto.Automation, error) {
	return h.executeAutomation(ctx, id, time.Now(), false)
}

func (h *Host) tickAutomations(ctx context.Context, now time.Time) {
	items, err := h.loadAutomations(ctx)
	if err != nil {
		return
	}
	for _, a := range items {
		if a.Enabled && !a.NextRunAt.IsZero() && !now.Before(a.NextRunAt) && !activeTask(a) {
			_, _ = h.executeAutomation(ctx, a.ID, now, true)
		}
	}
}

func activeTask(a proto.Automation) bool {
	return a.LastStatus == "running" || a.LastStatus == "waiting"
}

func (h *Host) executeAutomation(ctx context.Context, id string, now time.Time, scheduled bool) (proto.Automation, error) {
	a, err := h.updateTask(ctx, id, func(a *proto.Automation) error {
		if activeTask(*a) {
			return proto.Errorf("busy", "automation is running")
		}
		if scheduled {
			if !a.ScheduleApproved || !a.Enabled || a.NextRunAt.IsZero() || now.Before(a.NextRunAt) {
				return proto.Errorf("busy", "not due")
			}
			// Skip missed slots in one step, keeping the interval anchored.
			next, err := NextCronRun(a.Schedule, now)
			if err != nil {
				return err
			}
			if strings.HasPrefix(a.Schedule, "@every ") {
				d := next.Sub(now)
				next = next.Add(-(now.Sub(a.NextRunAt) % d))
			}
			a.NextRunAt = next
		}
		a.RunID, a.LastRunAt, a.LastStatus, a.LastError, a.LastSessionID = NewID(), now, "running", "", ""
		return nil
	})
	if err != nil {
		return a, err
	}
	bg := context.WithoutCancel(ctx)
	fail := func(cause error) (proto.Automation, error) {
		return h.transition(bg, a, "error", cause.Error())
	}
	prompt := a.Prompt
	s, err := h.Runner.Create(ctx, proto.SessionCreate{Title: a.Name, Cwd: a.Cwd, Mode: a.Mode, Engine: a.Engine, Model: a.Model, Effort: a.Effort})
	if err != nil {
		return fail(err)
	}
	a, err = h.updateTask(bg, id, func(x *proto.Automation) error {
		if x.RunID != a.RunID {
			return proto.Errorf("busy", "automation changed")
		}
		x.LastSessionID = s.ID
		return nil
	})
	if err != nil {
		return a, err
	}
	h.taskSessions.Store(s.ID, a)
	h.Broadcast(proto.EventAutomation, a)
	if _, err = h.Runner.Prompt(ctx, proto.Prompt{SessionID: s.ID, Text: prompt}, ""); err != nil {
		return fail(err)
	}
	return a, nil
}

func (h *Host) transition(ctx context.Context, a proto.Automation, status, msg string) (proto.Automation, error) {
	out, err := h.updateTask(ctx, a.ID, func(x *proto.Automation) error {
		if x.RunID != a.RunID || !activeTask(*x) {
			return proto.Errorf("busy", "run already finished")
		}
		x.LastStatus, x.LastError = status, RedactSecrets(msg)
		return nil
	})
	if status != "running" && status != "waiting" {
		h.taskSessions.Delete(a.LastSessionID)
	}
	if err == nil {
		h.Broadcast(proto.EventAutomation, out)
	}
	return out, err
}

func (h *Host) taskEvent(ctx context.Context, e store.Event) {
	switch e.Type {
	case proto.EventApprovalRequest, proto.EventApprovalResolved, proto.EventTurnEnd:
	default:
		return
	}
	v, ok := h.taskSessions.Load(e.SessionID)
	if !ok {
		return
	}
	a := v.(proto.Automation)
	status, msg := "waiting", ""
	switch e.Type {
	case proto.EventApprovalResolved:
		status = "running"
	case proto.EventTurnEnd:
		status, msg = taskResult(e.Data)
	}
	_, _ = h.transition(context.WithoutCancel(ctx), a, status, msg)
}

func taskResult(data []byte) (string, string) {
	var end proto.TurnEnd
	if err := json.Unmarshal(data, &end); err != nil {
		return "error", err.Error()
	}
	switch {
	case end.Error != "":
		return "error", end.Error
	case end.Stopped:
		return "error", "Stopped"
	case end.Limit:
		return "error", "Step limit reached"
	}
	return "ok", ""
}

// RecoverAutomations runs under the exclusive startup lock. Never replay
// a prompt that may already have produced side effects.
func (h *Host) RecoverAutomations(ctx context.Context) error {
	items, err := h.loadAutomations(ctx)
	if err != nil {
		return err
	}
	for _, a := range items {
		if !activeTask(a) {
			continue
		}
		status, msg := "error", "Interrupted"
		if a.LastSessionID != "" {
			events, err := h.Store.Events(ctx, a.LastSessionID, 0, 1, proto.EventTurnEnd)
			if err != nil {
				return err
			}
			if len(events) > 0 {
				status, msg = taskResult(events[0].Data)
			}
		}
		if _, err = h.transition(ctx, a, status, msg); err != nil {
			return err
		}
	}
	return nil
}

// NextCronRun computes the next run time strictly after from for a schedule
// expression (@hourly, @daily, @weekly, @every <duration>, or 5-field cron).
func NextCronRun(expr string, from time.Time) (time.Time, error) {
	expr = strings.TrimSpace(expr)
	switch {
	case expr == "@hourly":
		expr = "0 * * * *"
	case expr == "@daily" || expr == "@midnight":
		expr = "0 0 * * *"
	case expr == "@weekly":
		expr = "0 0 * * 0"
	case strings.HasPrefix(expr, "@every "):
		d, err := time.ParseDuration(strings.TrimSpace(strings.TrimPrefix(expr, "@every ")))
		if err != nil || d <= 0 {
			return time.Time{}, fmt.Errorf("invalid interval %q", expr)
		}
		return from.Add(d), nil
	}
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return time.Time{}, fmt.Errorf("expected 5 cron fields, got %d", len(fields))
	}
	mins, err := parseCronField(fields[0], 0, 59)
	if err != nil {
		return time.Time{}, err
	}
	hours, err := parseCronField(fields[1], 0, 23)
	if err != nil {
		return time.Time{}, err
	}
	doms, err := parseCronField(fields[2], 1, 31)
	if err != nil {
		return time.Time{}, err
	}
	months, err := parseCronField(fields[3], 1, 12)
	if err != nil {
		return time.Time{}, err
	}
	dows, err := parseCronField(fields[4], 0, 7)
	if err != nil {
		return time.Time{}, err
	}

	dows[0] = dows[0] || dows[7] // Sunday is either
	// As in cron: with both days given, either one will do.
	either := !strings.HasPrefix(fields[2], "*") && !strings.HasPrefix(fields[4], "*")
	day := func(t time.Time) bool {
		dom, dow := doms[t.Day()], dows[int(t.Weekday())]
		return months[int(t.Month())] && (dom && dow || either && (dom || dow))
	}

	t := from.Truncate(time.Minute).Add(time.Minute)
	limit := t.AddDate(5, 0, 0) // a leap day is at most so far, but around 2100
	for !t.After(limit) {
		switch {
		case !day(t):
			t = time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
		case !hours[t.Hour()]:
			t = t.Add(time.Duration(60-t.Minute()) * time.Minute)
		case !mins[t.Minute()]:
			t = t.Add(time.Minute)
		default:
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("no matching time within 5 years for %q", expr)
}

func parseCronField(field string, minVal, maxVal int) (map[int]bool, error) {
	out := make(map[int]bool)
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, fmt.Errorf("empty cron field")
		}
		step, stepped := 1, false
		if base, stepStr, ok := strings.Cut(part, "/"); ok {
			s, err := strconv.Atoi(stepStr)
			if err != nil || s <= 0 {
				return nil, fmt.Errorf("invalid step %q", part)
			}
			step, stepped = s, true
			part = base
		}
		var lo, hi int
		switch {
		case part == "*":
			lo, hi = minVal, maxVal
		case strings.Contains(part, "-"):
			a, b, _ := strings.Cut(part, "-")
			v1, err1 := strconv.Atoi(a)
			v2, err2 := strconv.Atoi(b)
			if err1 != nil || err2 != nil || v1 < minVal || v2 > maxVal || v1 > v2 {
				return nil, fmt.Errorf("invalid range %q", part)
			}
			lo, hi = v1, v2
		default:
			v, err := strconv.Atoi(part)
			if err != nil || v < minVal || v > maxVal {
				return nil, fmt.Errorf("invalid value %q", part)
			}
			lo, hi = v, v
			if stepped { // 5/10 is every tenth from the fifth on
				hi = maxVal
			}
		}
		for v := lo; v <= hi; v += step {
			out[v] = true
		}
	}
	return out, nil
}
