package view

import (
	"encoding/base64"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// project builds the view from the client's state.
func (s *Store) project() View {
	v := View{App: s.appView()}
	s.projectSidebar(&v)
	s.projectSession(&v)
	v.Inspector, v.Changes = s.inspectorView()
	v.Palette = s.paletteView()
	v.AutoPage, v.Automations = s.automationsView()
	v.Settings = s.settingsView()
	return v
}

func (s *Store) projectSidebar(v *View) {
	v.Sessions, v.Projects = s.sessionRows(), s.projectRows()
	for _, r := range v.Sessions {
		if r.State == StateRequiresAction {
			v.App.Waiting++
		}
	}
}

func (s *Store) projectSession(v *View) {
	c := s.c
	v.Items = []Item{}
	v.Permissions, v.Composer = s.permissions(), s.composer()
	if cur := c.Current; cur != nil {
		v.Current = s.current(*cur)
		v.Current.Rewind = s.rewind
		if s.find.session == cur.ID {
			f := s.find.FindView
			v.Current.Find = &f
		}
		if s.jump.session == cur.ID && s.jump.target != "" {
			v.Current.JumpID, v.Current.JumpRequest = s.jump.target, s.jump.request
		}
		v.Items = s.items()
		if s.continues(v.Items, v.Composer) {
			key := "⏎"
			if s.c.Settings != nil && s.c.Settings.ReturnKey == "newline" {
				key = "⌘⏎"
			}
			v.Composer.ContinueItem = lastNotice(v.Items).ID
			v.Composer.Continues, v.Composer.Placeholder = true, locales.ComposerContinuePlaceholder(key)
		}
		v.Composer.Resume = s.resumeView(v.Items)
		v.Composer.Task = s.taskView()
		// A plan that stopped has its own way to go on.
		if r := restView(v.Items); r != nil && r.Item != s.restClosed[cur.ID] &&
			(r.Action == RestStop || v.Composer.Task == nil || v.Composer.Task.Action != "resume") {
			v.Composer.Rest = r
		}
		if n := lastNotice(v.Items); v.Composer.Task != nil && n != nil && n.Error != nil {
			v.Composer.Task.Summary = "" // the notice right above tells it
		}
	}
}

func (s *Store) appView() AppView {
	c := s.c
	a := AppView{Control: s.control, ControlRev: s.controlRev, Cwd: c.Cwd, Project: projectName(c.Cwd), Error: s.err, Filter: s.filter, ShowArchived: s.showArchived, Page: s.page, Missing: c.Missing, OpenApps: installedOpenApps()}
	for _, x := range c.Sessions {
		if x.ID == s.undoArchive && x.Archived {
			a.UndoArchive = x.ID
			a.UndoLabel = locales.ArchivedSession(sessionTitle(x))
			break
		}
	}
	if s.undoProject != "" && s.projectHidden(s.undoProject) {
		a.UndoProject = s.undoProject
		a.UndoLabel = locales.RemovedProject(projectName(s.undoProject))
	}
	if c.Phase == client.Ready && c.Accounts != nil && len(c.Accounts) == 0 && c.AccountsErr == "" {
		a.LoginEntry = &LoginEntry{Providers: s.providers(), SignIn: s.signInView()}
	}
	switch c.Phase {
	case client.Starting, client.Handshaking:
		a.Connection = ConnStarting
	case client.Syncing:
		a.Connection = ConnSyncing
	case client.Ready:
		a.Connection = ConnReady
	default:
		a.Connection = ConnDisconnected
	}
	if a.Error == "" {
		a.Error = c.Err
	}
	if c.Current != nil && c.Current.Engine != "" {
		a.LoginEntry = nil
	}
	s.accountFooter(&a)
	if c.Settings != nil {
		set := c.Settings
		setLanguage(set.Language)
		if opts := s.agentOptions(); len(opts) > 1 || len(opts) == 1 && len(opts[0].Providers) > 1 {
			a.Engines = opts
			a.DefaultEngine = set.DefaultEngine
		}
		a.TextSize, a.ReduceMotion = set.TextSize, set.ReduceMotion
		a.SidebarWidth, a.InspectorWidth, a.Overview = set.SidebarWidth, set.InspectorWidth, set.Overview
		a.WindowTheme = or(set.Theme, "system")
		a.Accent = set.Accent
		a.ReturnKey, a.CodeTheme, a.Language = set.ReturnKey, set.CodeTheme, set.Language
	}
	return a
}

func (s *Store) current(cur proto.Session) *CurrentView {
	c := s.c
	v := &CurrentView{
		ID:         cur.ID,
		Title:      sessionTitle(cur),
		Project:    projectName(cur.Cwd),
		Cwd:        cur.Cwd,
		ProjectDir: projectDir(cur),
		State:      s.currentState(),
		Model:      cur.Model,
		Mode:       cur.Mode,
		Effort:     cur.Effort,
		Older:      c.Older,
		Pinned:     cur.Pinned,
		Archived:   cur.Archived,
		Changes:    changeTotals(c.Changes.Turns),
	}
	if w := c.Worktrees; w != nil && w.SessionID == cur.ID {
		v.Worktrees = w
	}
	v.Subtitle = v.Project
	if b := c.Workspace.Branch; b != "" {
		v.Subtitle += locales.ListSeparator() + b
		v.Branch = b
	}
	if cur.Engine != "" {
		v.EngineID = cur.Engine
		v.External = engineName(cur.Engine)
	}
	v.Overview = s.overview(cur, v.Changes)
	s.pickers(v, cur)
	v.Start = s.startView()
	if cur.Worktree {
		v.Worktree = tildePath(cur.Cwd)
	}
	if v.State == StateRequiresAction {
		v.Asking = waitingFor(c.Approvals)
	}
	v.Jobs = s.jobRows(cur.ID)
	if c.Busy && len(c.Turns) > 0 && !c.Turns[len(c.Turns)-1].Done {
		v.Since = c.Turns[len(c.Turns)-1].Start.UnixMilli()
	}
	turnStatus, lastAct, _ := s.turnStatus()
	v.TurnStatus = turnStatus
	if v.State == StateRunning {
		v.Activity = s.turnActivity()
	}
	if !lastAct.IsZero() {
		v.LastActivity = lastAct.UnixMilli()
	}
	if e, ok := preferredEditor(); ok {
		v.Editor = locales.OpenWith(e.label)
	}
	if cur.Engine == "" && v.Start == nil && !c.Busy && (c.Workspace.Branch != "" || cur.Worktree) {
		v.Handoff = locales.HandoffToWorktree()
		if cur.Worktree {
			v.Handoff = locales.HandoffToLocal()
		}
	}
	if cur.Engine == "" {
		if m, ok := s.modelInfo(); ok && m.Name != "" {
			v.Model = m.Name
		}
	}
	u := s.contextUsage()
	if x := c.Context; x != nil && x.Window > 0 {
		v.Context = min(float64(x.Used)/float64(x.Window), 1)
	}
	if cur.Engine != "" {
		u.Account = engineName(cur.Engine)
		if q := c.EngineQuotas[s.engineQuotaID(cur)]; q != nil && q.RemainingPct >= 0 {
			u.QuotaPct = q.RemainingPct
			u.QuotaReset = quotaReset(s.now(), q.ResetAt)
		}
	} else {
		accID := cur.Account
		if accID == "" {
			accID = s.account()
		}
		for _, a := range c.Accounts {
			if a.ID == accID {
				u.Account = a.Name
				if a.Quota != nil && a.Quota.RemainingPct >= 0 {
					u.QuotaPct = a.Quota.RemainingPct
					u.QuotaReset = quotaReset(s.now(), a.Quota.ResetAt)
				}
				break
			}
		}
	}
	v.Usage = u
	return v
}

// currentState is how the open session's turn stands.
func (s *Store) currentState() SessionState {
	switch {
	case len(s.c.Approvals) > 0:
		return StateRequiresAction
	case s.c.Busy:
		return StateRunning
	}
	return StateIdle
}

// mark is a session's status: "wait", "run", "unread", "fail" or "".
func (s *Store) mark(x proto.Session) string {
	c := s.c
	if c.Current == nil || c.Current.ID != x.ID {
		return c.Marks[x.ID]
	}
	switch s.currentState() {
	case StateRequiresAction:
		return "wait"
	case StateRunning:
		return "run"
	}
	return x.Mark
}

// sessionRows are the sidebar's sessions in the order shown: those at work or
// waiting on the user, then the rest, pinned first, newest first.
// Archived sessions show only when asked for, last, and the project filter
// keeps one project's.
func (s *Store) sessionRows() []SessionRow {
	c := s.c
	now := s.now()
	rows := make([]SessionRow, 0, len(c.Sessions))
	names := s.projectNames()
	for _, x := range wokenFirst(now, c.Sessions) {
		dir := projectDir(x)
		snoozed := s.snoozed(x)
		if snoozed && !s.showArchived || x.Empty || x.Archived && !s.showArchived || s.filter != "" && dir != s.filter {
			continue
		}
		current := c.Current != nil && c.Current.ID == x.ID
		r := SessionRow{
			ID:       x.ID,
			Title:    sessionTitle(x),
			Project:  names[dir],
			Cwd:      dir,
			State:    StateIdle,
			Group:    GroupRecent,
			Pinned:   x.Pinned,
			Archived: x.Archived,
			Selected: current && s.page != PageAutomations,
			Ago:      s.rowAgo(now, x),
		}
		if x.Archived {
			r.Group = GroupArchived
		} else if snoozed {
			r.Group, r.Ago = GroupSnoozed, laterClock(now, x.SnoozedUntil)
		}
		if x.Worktree {
			r.Worktree = tildePath(x.Cwd)
		}
		switch s.mark(x) {
		case "wait":
			// It keeps the place it had at work.
			r.State, r.Group = StateRequiresAction, GroupRunning
			r.Waiting = locales.NeedsApproval()
			if current {
				r.Waiting = waitingFor(c.Approvals)
			}
		case "run":
			r.State, r.Group = StateRunning, GroupRunning
		case "unread":
			r.Unread = true
		case "fail":
			r.Failed = true
		}
		if (r.Group == GroupRecent || r.Group == GroupArchived || r.Group == GroupSnoozed) && s.projectHidden(dir) {
			continue
		}
		rows = append(rows, r)
	}
	rank := func(r SessionRow) int {
		switch {
		case r.Group == GroupRunning:
			return 1
		case r.Group == GroupSnoozed:
			return 4
		case r.Group == GroupArchived:
			return 5
		case r.Pinned:
			return 2
		}
		return 3
	}
	slices.SortStableFunc(rows, func(a, b SessionRow) int { return rank(a) - rank(b) })
	return rows
}

// projectRows are the folders of the sessions, for the sidebar's filter,
// in the order first seen (newest session first).
func (s *Store) projectRows() []ProjectRow {
	var rows []ProjectRow
	at := map[string]int{}
	names := s.projectNames()
	for _, x := range s.c.Sessions {
		dir := projectDir(x)
		if dir == "" || isNoProject(dir) || x.Archived && !s.showArchived {
			continue
		}
		i, ok := at[dir]
		if !ok {
			i = len(rows)
			at[dir] = i
			rows = append(rows, ProjectRow{Omitted: s.folderOmitted(dir), Name: names[dir], Cwd: dir, Selected: dir == s.filter})
		}
		rows[i].Sessions++
	}
	if rows == nil {
		rows = []ProjectRow{}
	}
	return rows
}

// continues is the last turn having stopped before it was done, with nothing
// else to answer first: it failed, ran out of steps or gave no reply. A turn
// the user stopped is not one, nor one that would fail the same way again.
func (s *Store) continues(items []Item, v ComposerView) bool {
	c := s.c
	if !v.CanSend || c.Busy || v.Plan || c.Plan != nil && !c.Plan.List && !c.Plan.Complete() || len(c.Approvals) > 0 || len(c.Queued) > 0 || len(items) == 0 || len(c.Entries) == 0 {
		return false
	}
	it := lastNotice(items)
	if it == nil {
		return false
	}
	if it.Error == nil {
		return it.Detail == "continue" || it.Detail == "missing_end"
	}
	return c.Entries[len(c.Entries)-1].Note == "turn_fail" &&
		it.Error.Category != proto.ErrContextBudget && it.Error.Category != proto.ErrUncertain
}

// composer is what the composer holds and offers.
func (s *Store) composer() ComposerView {
	c := s.c
	v := ComposerView{Queued: []QueuedPrompt{}, Commands: s.commands()}
	if c.Current == nil {
		v.Placeholder = locales.ComposerPlaceholder()
		v.CanSend = c.Phase == client.Ready
		v.CanEdit = c.Phase == client.Ready
		if c.Cwd == "" {
			// Nothing to work in until a folder is picked.
			v.Placeholder, v.CanSend, v.CanEdit = locales.PickProjectFirst(), false, false
		}
		return v
	}
	v.DraftBase = c.DraftBase(c.Current.ID)
	v.Draft, v.DraftFor, v.DraftRev = c.Draft, c.Current.ID, c.Redrafts
	if r := c.LastResolvedSend(c.Current.ID); r != nil {
		v.ResolvedSend = &SendResolutionView{
			ID:        r.ID,
			SessionID: r.SessionID,
			Method:    r.Method,
			Status:    r.Status,
			Text:      r.Text,
			Error:     r.Error,
		}
	}
	v.Plan = c.Current.Agent == proto.AgentPlan
	v.Goal = c.Current.Agent == proto.AgentGoal
	hasImage := false
	for i, a := range c.DraftImages {
		kind := attachmentKind(a)
		preview := ""
		if a.IsImage() {
			kind = "image"
			hasImage = true
			if len(a.Data) > 0 && len(a.Data) <= 512<<10 {
				preview = "data:" + a.MediaType + ";base64," + base64.StdEncoding.EncodeToString(a.Data)
			}
		}
		v.Attachments = append(v.Attachments, Attachment{DownloadKey: attachmentKey(s.currentID(), -1, i, a), ID: a.ID, Name: a.Name, Kind: kind, Preview: preview})
	}
	if hasImage && s.blind() {
		v.ImageWarning = locales.NoImageSupport()
	}
	if c.SideQuestion != "" && c.SideSession == c.Current.ID {
		v.Side = &SideView{Question: c.SideQuestion, Answer: c.SideAnswer, Err: c.SideErr}
	}
	v.Busy = c.Busy
	v.CanEdit = true
	v.CanSend = c.Phase == client.Ready && s.composerWrites[c.Current.ID] == 0
	for _, q := range c.Queued {
		label := client.QueuedLabel(q)
		if q.WaitingFor != "" {
			for _, other := range c.Sessions {
				if other.ID == q.WaitingFor {
					label = locales.WaitingFor(sessionTitle(other)) + locales.ClauseSeparator() + label
					break
				}
			}
		}
		v.ResumeQueue = v.ResumeQueue || q.Paused
		v.Queued = append(v.Queued, QueuedPrompt{ID: q.ID, Text: label, Original: q.Text, Editable: !q.Steer, Sendable: sendable(c, q)})
	}
	if !c.Busy && len(c.Approvals) == 0 {
		v.Suggestion = strings.TrimSpace(c.Suggestion)
	}
	switch {
	case len(c.Approvals) > 0 && c.Approvals[0].Kind == "question":
		v.Placeholder = locales.ComposerAnswerPlaceholder()
	case len(c.Approvals) > 0:
		v.Placeholder = locales.ComposerDenyPlaceholder()
	case c.Busy:
		// The other of the two ways to send; see Versta.Steer.
		key := "⌘⏎"
		if c.Settings != nil && c.Settings.ReturnKey == "newline" {
			key = "⇧⌘⏎"
		}
		switch {
		case !c.Can(proto.CanSteer):
			v.Placeholder = locales.ComposerQueueOnlyPlaceholder()
		case s.enterSteers():
			v.Placeholder = locales.ComposerSteerPlaceholder(key)
		default:
			v.Placeholder = locales.ComposerQueuePlaceholder(key)
		}
	case v.Plan:
		v.Suggestion = ""
		v.Placeholder = locales.TaskGoal()
		if c.Plan != nil {
			v.Placeholder = locales.TaskRevise()
		}
	case v.Suggestion != "":
		v.Placeholder = v.Suggestion
	case len(c.Entries) > 0:
		v.Placeholder = locales.ComposerFollowUp()
	default:
		v.Placeholder = locales.ComposerPlaceholder()
	}
	s.freshComposer(&v)
	return v
}

// ago says how long ago t was, for a sidebar row: "刚刚", "3 分", "周二".
func ago(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	y1, m1, d1 := now.Date()
	y2, m2, d2 := t.Date()
	sameDay := y1 == y2 && m1 == m2 && d1 == d2
	switch {
	case d < time.Minute:
		return locales.JustNow()
	case d < time.Hour:
		return locales.AgoMinutes(int(d.Minutes()))
	case sameDay:
		return locales.AgoHours(int(d.Hours()))
	case now.AddDate(0, 0, -1).Day() == d2 && d < 48*time.Hour:
		return locales.Yesterday()
	case d < 6*24*time.Hour:
		return i18n.Weekdays(i18n.Locale(), i18n.Abbreviated, true)[t.Weekday()]
	case y1 == y2:
		return i18n.Months(i18n.Locale(), i18n.Abbreviated, true)[m2-1]
	}
	return locales.YearOnly(y2)
}

func sessionTitle(x proto.Session) string {
	if x.Title != "" {
		return x.Title
	}
	return locales.NewSession()
}

// projectDir is the folder of a session's project: what its worktree was
// made from, if it has one.
func projectDir(x proto.Session) string {
	return or(x.Repo, x.Cwd)
}

// projectNames are the names of the listed sessions' projects by folder.
// Those that share one also say where they are.
func (s *Store) projectNames() map[string]string {
	names, dirs := map[string]string{}, map[string]string{}
	shared := map[string]bool{}
	for _, x := range s.c.Sessions {
		if x.Archived && !s.showArchived {
			continue
		}
		dir := projectDir(x)
		name := projectName(dir)
		if other, ok := dirs[name]; ok && other != dir {
			shared[name] = true
		}
		dirs[name], names[dir] = dir, name
	}
	for dir, name := range names {
		if shared[name] {
			names[dir] = name + " — " + projectName(filepath.Dir(dir))
		}
	}
	return names
}

func projectName(cwd string) string {
	if cwd == "" || isNoProject(cwd) {
		return ""
	}
	return filepath.Base(cwd)
}

// modelSupportsImages returns true unless the selected model is explicitly
// known from the account's model catalog to not accept images.
func (s *Store) modelSupportsImages(account, modelID string) bool {
	if modelID == "" {
		return true
	}
	for acc, list := range s.models {
		if account != "" && acc != account {
			continue
		}
		for _, m := range list {
			if m.ID == modelID {
				return m.Images
			}
		}
	}
	return true
}

// sendable is whether the kernel would take a queued prompt now rather than
// refuse it: one already going in, or one waiting for another session, it
// refuses; into a running turn only where the agent steers.
func sendable(c *client.Client, q proto.Queued) bool {
	if q.Steer || q.WaitingFor != "" {
		return false
	}
	return !c.Busy || c.Can(proto.CanSteer)
}
