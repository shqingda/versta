package view

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Pages the main window shows in place of a session.
const (
	PageSession     = ""
	PageAutomations = "automations"
)

// AutomationsView is the scheduled tasks page, nil when another page shows.
// Its rows are the collection "automations".
type TaskRun struct {
	ID      string `json:"id"`
	Started string `json:"started"`
	Session string `json:"session"`
	Status  string `json:"status"`
	Error   string `json:"error"`
}
type AutomationsView struct {
	// Task belongs to the open sheet.
	Task      *TaskModels `json:"task,omitempty"`
	HistoryID string      `json:"historyId,omitempty"`
	Runs      []TaskRun   `json:"runs,omitempty"`
	Before    int64       `json:"before,omitempty"`
	// Subtitle sums the page up: "2 个已开启，下一个在明天 09:00".
	Subtitle string `json:"subtitle"`
	Loading  bool   `json:"loading,omitempty"`
	Foot     string `json:"foot"`
}

// AutomationRow is a scheduled task, laid out as the Clock app's alarms.
type AutomationRow struct {
	Prompt string `json:"prompt"`
	Cwd    string `json:"cwd"`
	Next   string `json:"next"`
	Notify string `json:"notify"`
	ID     string `json:"id"`
	// Time is the big text: "09:00", or "每小时" for what has no time of day.
	Time    string `json:"time"`
	Name    string `json:"name"`
	Meta    string `json:"meta"` // "每天，calc，自动"
	Last    string `json:"last"` // "上次：今天 09:00，成功"
	Bad     bool   `json:"bad,omitempty"`
	Running bool   `json:"running,omitempty"`
	// Session is the session of the last run, for its link.
	Session string `json:"session,omitempty"`
	Enabled bool   `json:"enabled"`
}

func (r AutomationRow) key() string { return r.ID }

// Trigger is a schedule as the sheet edits it, so the user need not know
// cron: Repeat is "daily", "weekdays", "weekly", "hourly", "every" or
// "cron"; At is "09:00"; Weekday 0 (Sunday) to 6; Every "30m"; Cron the
// expression for "cron".
type Trigger struct {
	Repeat  string `json:"repeat"`
	At      string `json:"at,omitempty"`
	Weekday int    `json:"weekday,omitempty"`
	Every   string `json:"every,omitempty"`
	Cron    string `json:"cron,omitempty"`
}

// AutomationForm is the sheet that makes or edits a scheduled task.
type taskPick struct{ engine, model string }

// TaskModels is what the agent and model that the sheet has picked offer.
type TaskModels struct {
	Engine string   `json:"engine"`
	Model  string   `json:"model"`
	Models []Option `json:"models"`
	// Default is the model a task with none picked runs with.
	Default string   `json:"default"`
	Efforts []Option `json:"efforts"`
	Effort  string   `json:"effort"` // the level with none picked
}
type AutomationForm struct {
	Agents      []Option `json:"agents"`
	Engine      string   `json:"engine"`
	Model       string   `json:"model"`
	Effort      string   `json:"effort"`
	Notify      string   `json:"notify"`
	ConfirmFull bool     `json:"confirmFull,omitempty"`
	ID          string   `json:"id,omitempty"`
	Name        string   `json:"name"`
	Prompt      string   `json:"prompt"`
	Cwd         string   `json:"cwd"`
	Mode        string   `json:"mode"`
	Trigger     Trigger  `json:"trigger"`
	Enabled     bool     `json:"enabled"`
}

// automationsPage is the page's state in the store.
func (s *Store) automationsView() (*AutomationsView, []AutomationRow) {
	rows := []AutomationRow{}
	if s.page != PageAutomations {
		return nil, rows
	}
	c := s.c
	v := &AutomationsView{Foot: locales.AutomationsFoot(), Task: s.taskModels()}
	if c.Automations == nil {
		v.Loading = true
		return v, rows
	}
	if history := c.TaskHistory; history != nil {
		v.HistoryID = c.HistoryQuery.ID
		v.Before = history.Before
		runs := history.Items
		if len(runs) == 0 && c.HistoryQuery.Before == 0 {
			if a := s.automation(v.HistoryID); a != nil && !a.LastRunAt.IsZero() {
				runs = []proto.AutomationRun{{ID: a.ID, Started: a.LastRunAt, Session: a.LastSessionID, Status: a.LastStatus, Error: a.LastError}}
			}
		}
		for _, r := range runs {
			v.Runs = append(v.Runs, TaskRun{ID: r.ID, Started: r.Started.Local().Format("2006-01-02 15:04:05"), Session: r.Session, Status: r.Status, Error: locales.Error(r.Error)})
		}
	}
	now := s.now()
	on := 0
	var next time.Time
	for _, a := range c.Automations.Items {
		rows = append(rows, s.automationRow(a, now))
		if a.Enabled {
			on++
			if !a.NextRunAt.IsZero() && (next.IsZero() || a.NextRunAt.Before(next)) {
				next = a.NextRunAt
			}
		}
	}
	v.Subtitle = locales.AutomationsOn(on)
	if !next.IsZero() {
		v.Subtitle += locales.ClauseSeparator() + locales.NextRunIn(when(now, next))
	}
	return v, rows
}

func (s *Store) automationRow(a proto.Automation, now time.Time) AutomationRow {
	t := triggerOf(a.Schedule)
	r := AutomationRow{ID: a.ID, Name: a.Name, Enabled: a.Enabled, Session: a.LastSessionID, Time: t.At}
	repeat := t.describe()
	if r.Time == "" {
		r.Time, repeat = repeat, ""
	}
	r.Prompt, r.Cwd, r.Notify = a.Prompt, a.Cwd, a.Notify
	if a.Enabled && !a.NextRunAt.IsZero() {
		r.Next = locales.NextRunPreview(when(now, a.NextRunAt))
	}
	effort := a.Effort
	for _, e := range efforts {
		if effort != "" && effort == e.id {
			effort = e.name.text()
			break
		}
	}
	r.Meta = joinNonEmpty(locales.ClauseSeparator(), repeat, projectName(a.Cwd), engineName(a.Engine), a.Model, effort, modeLabel(a.Mode))
	switch {
	case a.LastStatus == "waiting":
		r.Bad, r.Running, r.Last = true, true, locales.NotifyWait()
	case a.LastStatus == "running":
		r.Running, r.Last = true, locales.RunningNow()
	case a.LastStatus == "error":
		r.Bad, r.Last = true, locales.LastFailed(locales.Error(firstLine(a.LastError)))
	case !a.LastRunAt.IsZero():
		r.Last = locales.LastRun(when(now, a.LastRunAt), locales.Succeeded())
	default:
		r.Last = locales.NeverRun()
	}
	return r
}

// automationForm is the sheet for the task id, or a new one in the
// current session's folder.
func (s *Store) automationForm(id string) AutomationForm {
	var agents []Option
	opts := s.engineOptions()
	if len(opts) == 0 {
		opts = []Option{{"", "Ogma"}}
	}
	for _, opt := range opts {
		if isProtectedCLI(opt.ID, "") {
			continue
		}
		agents = append(agents, opt)
	}
	c := s.c
	if c.Automations != nil {
		for _, a := range c.Automations.Items {
			if a.ID == id {
				return AutomationForm{Agents: agents, Engine: a.Engine, Model: a.Model, Effort: a.Effort, Notify: or(a.Notify, "all"), ID: a.ID, Name: a.Name, Prompt: a.Prompt, Cwd: a.Cwd, Mode: or(a.Mode, "auto"), Trigger: triggerOf(a.Schedule), Enabled: a.Enabled}
			}
		}
	}
	cwd := c.Cwd
	if c.Current != nil && c.Current.Cwd != "" {
		cwd = c.Current.Cwd
	}
	engine := ""
	if c.Settings != nil && slices.ContainsFunc(agents, func(a Option) bool { return a.ID == c.Settings.DefaultEngine }) {
		engine = c.Settings.DefaultEngine
	}
	return AutomationForm{Agents: agents, Engine: engine, Notify: "all", Cwd: cwd, Mode: "auto", Trigger: Trigger{Repeat: "daily", At: "09:00", Weekday: 1, Every: "1h"}, Enabled: false}
}

// taskAccount is whose models a task with the agent may use. A task names no
// account, so Ogma's are those of the default one.
func (s *Store) taskAccount(engine string) string {
	if engine != "" {
		return "engine:" + engine
	}
	return s.account()
}

// taskModel is the model as the list has it, false when it has none.
func (s *Store) taskModel(engine, model string) (proto.Model, bool) {
	account := s.taskAccount(engine)
	if engine == "" {
		model = s.effortKey(account, model).model
	}
	m := s.catalogModel(account, model)
	return m, m.ID != ""
}

func (s *Store) keepTaskModels() []proto.Command {
	if s.task == nil {
		return nil
	}
	cmds := s.requestModels(s.taskAccount(s.task.engine))
	if m, ok := s.taskModel(s.task.engine, s.task.model); ok {
		cmds = append(cmds, s.requestEfforts(s.taskAccount(s.task.engine), m.ID, "")...)
	}
	return cmds
}

func (s *Store) taskModels() *TaskModels {
	if s.task == nil {
		return nil
	}
	v := &TaskModels{Engine: s.task.engine, Model: s.task.model, Models: []Option{}, Efforts: []Option{}}
	for _, m := range s.models[s.taskAccount(v.Engine)] {
		v.Models = append(v.Models, Option{m.ID, or(m.Name, m.ID)})
	}
	if m, ok := s.taskModel(v.Engine, ""); ok {
		v.Default = or(m.Name, m.ID)
	}
	if m, ok := s.taskModel(v.Engine, v.Model); ok {
		x := s.modelForEffort(proto.Session{Engine: v.Engine, Account: s.taskAccount(""), Model: m.ID})
		v.Efforts = effortOptions(x, v.Engine == "")
		if v.Effort = x.DefaultEffort; v.Engine == "" && v.Effort == "auto" {
			v.Effort = ""
		}
	}
	return v
}

// saveAutomation checks the sheet and hands it to the kernel.
func (s *Store) saveAutomation(f AutomationForm) ([]proto.Command, error) {
	f.Name, f.Prompt = strings.TrimSpace(f.Name), strings.TrimSpace(f.Prompt)
	if f.Name == "" || f.Prompt == "" {
		return nil, errorString(locales.AutomationNeedsName())
	}
	sched, err := f.Trigger.schedule()
	if err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"ask", "auto", "full"}, f.Mode) {
		f.Mode = "auto"
	}
	if f.Mode == "full" && !f.ConfirmFull {
		return nil, errorString(locales.ModeFullWarn())
	}
	// Never save a level that the model is known not to take.
	if m, ok := s.taskModel(f.Engine, f.Model); ok && f.Effort != "" {
		x := s.modelForEffort(proto.Session{Engine: f.Engine, Account: s.taskAccount(""), Model: m.ID})
		if len(x.Efforts) > 0 && !slices.Contains(x.Efforts, f.Effort) {
			f.Effort = ""
		}
	}
	a := proto.Automation{Engine: f.Engine, Model: f.Model, Effort: f.Effort, Notify: f.Notify, ConfirmFull: f.ConfirmFull, ID: f.ID, Name: f.Name, Prompt: f.Prompt, Cwd: f.Cwd, Schedule: sched, Mode: f.Mode}
	// Saving a form never enables a schedule. Only the row switch can do so.
	if old := s.automation(f.ID); old != nil {
		a.Enabled = old.Enabled && old.Engine == a.Engine && old.Model == a.Model && old.Cwd == a.Cwd && old.Prompt == a.Prompt && old.Mode == a.Mode && old.Schedule == a.Schedule && old.Effort == a.Effort
		a.ScheduleApproved = a.Enabled && old.ScheduleApproved
		a.LastRunAt, a.LastSessionID, a.LastStatus, a.LastError = old.LastRunAt, old.LastSessionID, old.LastStatus, old.LastError
	}
	return s.c.UpsertAutomation(a)
}

func (s *Store) automation(id string) *proto.Automation {
	if id == "" || s.c.Automations == nil {
		return nil
	}
	for i := range s.c.Automations.Items {
		if s.c.Automations.Items[i].ID == id {
			return &s.c.Automations.Items[i]
		}
	}
	return nil
}

// nextRun tells when the trigger would next run, for the sheet's hint.
func (s *Store) nextRun(t Trigger) (string, error) {
	sched, err := t.schedule()
	if err != nil {
		return "", err
	}
	now := s.now()
	next := now
	var times []string
	for range 3 {
		next, err = host.NextCronRun(sched, next)
		if err != nil {
			return "", errorString(locales.BadSchedule(locales.Error(err.Error())))
		}
		times = append(times, when(now, next))
	}
	return strings.Join(times, locales.ListSeparator()), nil
}

// schedule writes the trigger as the kernel's schedule: a cron expression,
// @hourly or @every.
func (t Trigger) schedule() (string, error) {
	bad := func(err string) error { return errorString(locales.BadSchedule(err)) }
	hm := func() (int, int, error) {
		h, m, ok := strings.Cut(strings.TrimSpace(t.At), ":")
		hh, err1 := strconv.Atoi(h)
		mm, err2 := strconv.Atoi(m)
		if !ok || err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
			return 0, 0, bad(t.At)
		}
		return hh, mm, nil
	}
	switch t.Repeat {
	case "daily", "weekdays", "weekly":
		h, m, err := hm()
		if err != nil {
			return "", err
		}
		dow := "*"
		if t.Repeat == "weekdays" {
			dow = "1-5"
		} else if t.Repeat == "weekly" {
			if t.Weekday < 0 || t.Weekday > 6 {
				return "", bad(strconv.Itoa(t.Weekday))
			}
			dow = strconv.Itoa(t.Weekday)
		}
		return fmt.Sprintf("%d %d * * %s", m, h, dow), nil
	case "hourly":
		return "@hourly", nil
	case "every":
		d, err := time.ParseDuration(strings.TrimSpace(t.Every))
		if err != nil || d < time.Minute {
			return "", bad(t.Every)
		}
		return "@every " + compactDuration(d), nil
	case "cron":
		expr := strings.TrimSpace(t.Cron)
		if _, err := host.NextCronRun(expr, time.Now()); err != nil {
			return "", bad(err.Error())
		}
		return expr, nil
	}
	return "", bad(t.Repeat)
}

// triggerOf reads a schedule back as the sheet shows it; what the sheet
// has no control for stays "cron".
func triggerOf(sched string) Trigger {
	sched = strings.TrimSpace(sched)
	switch {
	case sched == "@hourly" || sched == "0 * * * *":
		return Trigger{Repeat: "hourly"}
	case sched == "@daily" || sched == "@midnight":
		return Trigger{Repeat: "daily", At: "00:00"}
	case sched == "@weekly":
		return Trigger{Repeat: "weekly", At: "00:00", Weekday: 0}
	case strings.HasPrefix(sched, "@every "):
		return Trigger{Repeat: "every", Every: strings.TrimSpace(strings.TrimPrefix(sched, "@every "))}
	}
	f := strings.Fields(sched)
	if len(f) == 5 && f[2] == "*" && f[3] == "*" {
		m, err1 := strconv.Atoi(f[0])
		h, err2 := strconv.Atoi(f[1])
		if err1 == nil && err2 == nil && m >= 0 && m < 60 && h >= 0 && h < 24 {
			at := fmt.Sprintf("%02d:%02d", h, m)
			switch dow, err := strconv.Atoi(f[4]); {
			case f[4] == "*":
				return Trigger{Repeat: "daily", At: at}
			case f[4] == "1-5":
				return Trigger{Repeat: "weekdays", At: at}
			case err == nil && dow >= 0 && dow <= 6:
				return Trigger{Repeat: "weekly", At: at, Weekday: dow}
			}
		}
	}
	return Trigger{Repeat: "cron", Cron: sched}
}

// describe names how often the trigger runs: "每天", "每周五", "每 30 分钟".
func (t Trigger) describe() string {
	switch t.Repeat {
	case "daily":
		return locales.RepeatDaily()
	case "weekdays":
		return locales.RepeatWeekdays()
	case "weekly":
		return locales.RepeatWeekly(weekday(t.Weekday))
	case "hourly":
		return locales.RepeatHourly()
	case "every":
		return locales.RepeatEvery(t.Every)
	}
	return t.Cron
}

func weekday(d int) string {
	names := []func() string{locales.Weekday0, locales.Weekday1, locales.Weekday2, locales.Weekday3, locales.Weekday4, locales.Weekday5, locales.Weekday6}
	return names[((d%7)+7)%7]()
}

// when names a moment near now: "今天 09:00", "明天 09:00", "周五 09:00",
// or "12-20 09:00".
func when(now, t time.Time) string {
	now, t = now.Local(), t.Local()
	clock := t.Format("15:04")
	day := func(x time.Time) time.Time { y, m, d := x.Date(); return time.Date(y, m, d, 0, 0, 0, 0, time.Local) }
	switch days := int(day(t).Sub(day(now)).Hours() / 24); {
	case days == 0:
		return locales.Today() + " " + clock
	case days == 1:
		return locales.Tomorrow() + " " + clock
	case days == -1:
		return locales.Yesterday() + " " + clock
	case days > 1 && days < 7, days < -1 && days > -7:
		return weekday(int(t.Weekday())) + " " + clock
	}
	return t.Format("01-02 15:04")
}

// compactDuration writes d as the sheet does: "30m", "2h", "1h30m".
func compactDuration(d time.Duration) string {
	s := d.Round(time.Minute).String()
	s = strings.TrimSuffix(s, "0s")
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

func modeLabel(mode string) string {
	switch mode {
	case "ask":
		return locales.ModeAsk()
	case "full":
		return locales.ModeFull()
	case "auto", "":
		return locales.ModeAuto()
	}
	return mode
}

func joinNonEmpty(sep string, parts ...string) string {
	out := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	return s
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
