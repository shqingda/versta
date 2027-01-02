package view

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/i18n"
	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// tool is how the transcript names a tool: the verb of its row, and its
// ACP kind.
type tool struct {
	verb func() string
	kind ToolKind
}

// pageTool is the one agents use the pages they made with.
const pageTool = "mcp__versta__page"

var tools = map[string]tool{
	"read_file":        {locales.ToolRead, KindRead},
	"write_file":       {locales.ToolWrite, KindEdit},
	"edit_file":        {locales.ToolEdit, KindEdit},
	"list_dir":         {locales.ToolList, KindSearch},
	"search":           {locales.ToolSearch, KindSearch},
	"shell":            {locales.ToolRun, KindExecute},
	"git_status":       {func() string { return "git status" }, KindRead},
	"git_diff":         {func() string { return "git diff" }, KindRead},
	"skill":            {locales.ToolSkill, KindOther},
	"web_fetch":        {locales.ToolWebFetch, KindFetch},
	"web_search":       {locales.ToolWebSearch, KindFetch},
	"memory":           {locales.ToolMemory, KindOther},
	"diagnostics":      {locales.ToolDiagnostics, KindRead},
	"lsp":              {locales.ToolLsp, KindRead},
	"preview":          {locales.ToolPreview, KindFetch},
	"browser":          {locales.Browser, KindFetch},
	pageTool:           {locales.ToolPreview, KindFetch},
	"computer":         {locales.ComputerUse, KindOther},
	"update_plan":      {locales.ToolPlan, KindThink},
	"submit_plan":      {locales.ToolPlan, KindThink},
	"update_plan_step": {locales.ToolPlan, KindThink},
	"terminal_start":   {locales.ToolBackground, KindExecute},
	"terminal_read":    {locales.ToolOutput, KindRead},
	"terminal_send":    {locales.ToolInput, KindExecute},
	"terminal_stop":    {locales.ToolStopCommand, KindExecute},
	"tool_search":      {locales.ToolFind, KindSearch},
	"semantic_search":  {locales.ToolSearch, KindSearch},
	"index_codebase":   {locales.ToolIndex, KindRead},
	"codemode":         {locales.ToolScript, KindExecute},
	"schedule_task":    {locales.ToolSchedule, KindOther},
	"list_jobs":        {locales.ToolSchedules, KindRead},
	"mcp_connect":      {locales.ToolConnect, KindOther},
	"ask_user":         {locales.ToolAsk, KindOther},
	"task":             {locales.ToolTask, KindOther},
	"run_tasks":        {locales.ToolTasks, KindOther},
}

// toolVerb names a tool for a row: its verb, or an MCP tool's server and
// name.
func toolVerb(name string) string {
	if t, ok := tools[name]; ok {
		return t.verb()
	}
	if server, tool, ok := mcpTool(name); ok {
		return server + "/" + tool
	}
	return name
}

var testInvocation = regexp.MustCompile(`^((go|cargo|bun|npm|pnpm|yarn|deno) (run )?test|pytest|vitest|jest|node --test)(\s|$)`)

// The title bar shows a verb and at most a filename, never raw tool arguments.
func (s *Store) turnActivity() string {
	last := len(s.c.Turns) - 1
	for _, e := range slices.Backward(s.c.Entries) {
		if e.Turn < last && !e.Typed {
			break
		}
		if e.Done {
			continue
		}
		switch e.Role {
		case client.Thinking:
			return locales.ThinkingNow()
		case client.Assistant:
			return locales.ActivityReply()
		case client.Tool:
			switch e.Text {
			case "read_file", "write_file", "edit_file":
				var args struct{ Path string }
				if json.Unmarshal(e.Args, &args) == nil && args.Path != "" && !strings.ContainsAny(args.Path, "\r\n") {
					if name := filepath.Base(args.Path); name != "." && name != "/" {
						return toolVerb(e.Text) + " " + name
					}
				}
			case "search", "semantic_search":
				return locales.ActivitySearch()
			case "shell", "exec_command", "bash", "run_command", "terminal_start":
				if testInvocation.MatchString(e.Detail) {
					return locales.ActivityTest()
				}
				return locales.ActivityCommand()
			}
			if t, ok := tools[e.Text]; ok {
				return t.verb()
			}
			return locales.ActivityTool()
		}
	}
	return locales.RunningNow()
}

func mcpTool(name string) (server, tool string, ok bool) {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return "", "", false
	}
	return strings.Cut(rest, "__")
}

// transcript builds the items of the open session: a finished turn's steps
// fold into one line, the steps between two things the agent says fold, and
// a step waiting on an approval shows only as the permission request.
type transcript struct {
	card   *client.Entry // the proposed plan, which its card shows
	s      *Store
	c      *client.Client
	detail string // the settings' transcript detail: "", "thinking" or "all"
	asked  map[*client.Entry]bool
	made   map[*client.Entry]madeCall
	rel    func(string) string // relTo the session's folder, once asked for
	out    []Item
}

// madeCall is a finished call's row and what it was made from. Cutting and
// coloring an edit's diff takes milliseconds, and the view is projected many
// times a second while a reply streams.
type madeCall struct {
	locale                         string
	text, detail, output           string
	done, failed, skipped, stopped bool
	steps                          int
	call                           *ToolCall
}

// call is toolCall(e), made again only when e or the language changed. The
// result is shared between projections and must not be modified.
func (t *transcript) call(e *client.Entry) *ToolCall {
	if t.made == nil || !e.Done || len(e.Tasks) > 0 { // a task's state changes in place
		tc := t.toolRow(e)
		tc.Tasks = t.graphNodes(e)
		return tc
	}
	m := madeCall{locale: i18n.Locale(), text: e.Text, detail: e.Detail, output: e.Output,
		done: e.Done, failed: e.Failed, skipped: e.Skipped, stopped: e.Stopped, steps: len(e.Steps)}
	old, ok := t.s.calls[e]
	m.call = old.call
	if !ok || m != old {
		m.call = t.toolRow(e)
	}
	t.made[e] = m
	return m.call
}

// toolRow is toolCall(e) with paths in the session's folder told from there:
// external agents name files in full, and a row is too short for that.
func (t *transcript) toolRow(e *client.Entry) *ToolCall {
	tc := toolCall(e)
	if t.c == nil || t.c.Current == nil || t.c.Current.Cwd == "" {
		return tc
	}
	cwd := t.c.Current.Cwd
	if tc.Target == "" && strings.HasPrefix(e.Text, "terminal_") {
		tc.Target = t.command(e)
	}
	if filepath.IsAbs(tc.Path) && strings.HasPrefix(tc.Path, strings.TrimSuffix(tc.Target, "…")) {
		if t.rel == nil {
			t.rel = relTo(cwd)
		}
		if r := t.rel(tc.Path); r != "." {
			tc.Target = r
		}
	}
	tc.Title = strings.ReplaceAll(tc.Title, cwd+string(filepath.Separator), "")
	return tc
}

// command is the background command that the call e is about.
func (t *transcript) command(e *client.Entry) string {
	var args struct{ ID string }
	if json.Unmarshal(e.Args, &args) != nil || args.ID == "" {
		return ""
	}
	for _, j := range t.c.Jobs[t.c.Current.ID] {
		if j.ID == args.ID {
			return j.Command
		}
	}
	return ""
}

const (
	stallThresholdIdle = 90 * time.Second
	// A command that says nothing is most often a long build or test, and its
	// row counts the seconds.
	stallThresholdTool = 10 * time.Minute
)

// turnStatus classifies the latest turn of the open session into "",
// "running", "stalled", or "missing_end", returning the last observed
// activity timestamp and silence duration when stalled.
func (s *Store) turnStatus() (string, time.Time, time.Duration) {
	c := s.c
	if c.Current == nil || len(c.Turns) == 0 {
		return "", time.Time{}, 0
	}
	lastIdx := len(c.Turns) - 1
	last := c.Turns[lastIdx]
	lastActivity := last.LastActivity
	if lastActivity.IsZero() {
		lastActivity = last.Start
	}
	hasActiveTool := false
	for _, e := range c.Entries {
		if e.Role == client.Tool && !e.Done && (e.Turn == lastIdx || e.Typed) {
			hasActiveTool = true
			if e.Began.After(lastActivity) {
				lastActivity = e.Began
			}
		}
	}
	if c.Busy && !last.Done {
		if len(c.Approvals) > 0 {
			return "running", lastActivity, 0
		}
		threshold := stallThresholdIdle
		if hasActiveTool {
			threshold = stallThresholdTool
		}
		if !lastActivity.IsZero() {
			idle := s.now().Sub(lastActivity)
			if idle >= threshold {
				return "stalled", lastActivity, idle
			}
		}
		return "running", lastActivity, 0
	}
	if !c.Busy && !last.Done && last.MissingEnd {
		return "missing_end", lastActivity, 0
	}
	return "", lastActivity, 0
}

func stopReasonLabel(reason string) string {
	switch reason {
	case "max_tokens":
		return locales.PauseReasonMaxTokens()
	case "refusal":
		return locales.PauseReasonRefusal()
	case "max_turn_requests":
		return locales.PauseReasonStepLimit()
	case "cancelled":
		return locales.PauseReasonCancelled()
	default:
		return reason
	}
}

func (s *Store) items() []Item {
	c := s.c
	t := &transcript{s: s, c: c, out: []Item{}}
	// Only what this pass used is kept, so rows that went away are let go.
	made := make(map[*client.Entry]madeCall, len(s.calls))
	defer func() { s.calls = made }()
	t.made = made
	if c.Settings != nil {
		t.detail = c.Settings.Detail
	}
	t.asked = askedSteps(c)
	if c.Older {
		t.out = append(t.out, Item{ID: "older", Kind: ItemOlder})
	}
	es := c.Entries
	// Trying again shows while it goes on; how it went shows by itself.
	if slices.ContainsFunc(es, func(e *client.Entry) bool { return e.Note == "retry" }) {
		last := es[len(es)-1]
		es = slices.DeleteFunc(slices.Clone(es), func(e *client.Entry) bool { return e.Note == "retry" && (e != last || !c.Busy) })
	}
	t.card = s.proposed()
	for i := 0; i < len(es); {
		e := es[i]
		if tn := e.Turn; e.Role == client.User && tn >= 0 && tn < len(c.Turns) && c.Turns[tn].Done {
			j := i + 1
			for j < len(es) && es[j].Turn == tn && es[j].Role != client.User {
				j++
			}
			t.add(t.entry(e, ""))
			t.finished(es[i+1:j], tn, j < len(es) && es[j].Turn == tn)
			i = j
			continue
		}
		i = t.row(es, i, "")
	}
	if len(c.Turns) > 0 {
		lastTurn := c.Turns[len(c.Turns)-1]
		switch status, _, stalledFor := s.turnStatus(); status {
		case "stalled":
			t.add(Item{
				ID:      fmt.Sprintf("turn-stalled:%d", lastTurn.Seq),
				Kind:    ItemNotice,
				Tone:    ToneWarn,
				TurnSeq: lastTurn.Seq,
				Text:    locales.TurnStalled(span(stalledFor)),
				Detail:  "stalled",
			})
		case "missing_end":
			t.add(Item{
				ID:      fmt.Sprintf("turn-missing-end:%d", lastTurn.Seq),
				Kind:    ItemNotice,
				Tone:    ToneWarn,
				TurnSeq: lastTurn.Seq,
				Text:    locales.TurnMissingEnd(),
				Detail:  "missing_end",
			})
		}
	}
	return lastPreviews(t.out)
}

// askedSteps are the tool calls that wait on an approval.
func askedSteps(c *client.Client) map[*client.Entry]bool {
	if len(c.Approvals) == 0 {
		return nil
	}
	asked := make(map[*client.Entry]bool, len(c.Approvals))
	for _, ap := range c.Approvals {
		for i := len(c.Entries) - 1; i >= 0; i-- {
			e := c.Entries[i]
			if e.Role != client.Tool || e.Done || asked[e] {
				continue
			}
			if ap.CallID != "" && e.CallID == ap.CallID ||
				ap.CallID == "" && e.Text == ap.Tool && (len(e.Args) == 0 || compact(e.Args) == compact(ap.Args)) {
				asked[e] = true
				break
			}
		}
	}
	return asked
}

func (t *transcript) add(it Item) { t.out = append(t.out, it) }

// step tells whether e folds with the steps around it. What the agent says,
// a plan and a command the user ran stand on their own, and so does a call
// that reports on its own steps, until it is done.
func (t *transcript) step(e *client.Entry) bool {
	switch e.Role {
	case client.Thinking:
		return t.detail == ""
	case client.Tool:
		return !e.Typed && planText(e) == "" && (e.Done || len(e.Tasks) == 0 && !isAgent(e))
	}
	return false
}

// row adds the row that starts at es[i], an entry or the fold of a run of
// steps, in the fold parent, and returns the index after it. The run at work
// folds too: its line says what it is doing now.
func (t *transcript) row(es []*client.Entry, i int, parent string) int {
	if es[i] == t.card {
		return i + 1
	}
	if t.asked[es[i]] {
		return i + 1
	}
	if n := agentsAt(es[i:]); n > 0 && (t.detail == "all" || agentsWork(es[i:i+n])) {
		t.add(t.agents(es[i:i+n], parent))
		return i + n
	}
	if t.detail == "all" || !t.step(es[i]) {
		t.add(t.entry(es[i], parent))
		return i + 1
	}
	var steps []*client.Entry
	var id string
	j, waits, running := i, false, false
	for ; j < len(es) && (t.asked[es[j]] || t.step(es[j])); j++ {
		e := es[j]
		if agentsWork(es[j : j+agentsAt(es[j:])]) {
			break
		}
		if t.asked[e] {
			waits = true
			continue
		}
		steps = append(steps, e)
		if e.Role == client.Tool {
			running = running || !e.Done
			if id == "" {
				id = "fold:" + e.CallID
				if e.CallID == "" {
					id += strconv.Itoa(e.Key)
				}
			}
		}
	}
	if len(steps) < 2 || id == "" { // nothing to fold, or only thoughts
		t.each(steps, parent)
		return j
	}
	it := Item{ID: id, Kind: ItemFold, Parent: parent}
	if running || parent == "" && j == len(es) && t.working() && !waits {
		it.Streaming, it.Tool = true, t.now(steps)
	} else {
		it.Text, it.Summary = t.stepSummary(steps)
	}
	t.add(it)
	t.each(steps, id)
	return j
}

// each adds the rows of steps in the fold parent, sub-agents as a list.
func (t *transcript) each(steps []*client.Entry, parent string) {
	for i := 0; i < len(steps); {
		if n := agentsAt(steps[i:]); n > 0 {
			t.add(t.agents(steps[i:i+n], parent))
			i += n
			continue
		}
		t.add(t.entry(steps[i], parent))
		i++
	}
}

// working is whether the last turn still runs.
func (t *transcript) working() bool {
	n := len(t.c.Turns)
	return t.c.Busy && n > 0 && !t.c.Turns[n-1].Done
}

// now is the call that a run of steps is at, without what it produced, nil
// while the model thinks. Between two calls it is the one before.
func (t *transcript) now(steps []*client.Entry) *ToolCall {
	var at *client.Entry
	for _, e := range steps {
		if e.Role == client.Tool && (at == nil || at.Done || !e.Done) {
			at = e
		}
	}
	if last := steps[len(steps)-1]; at.Done && last.Role == client.Thinking && !last.Done {
		return nil
	}
	tc := *t.call(at)
	tc.Content, tc.Tasks, tc.OutputKey = []ToolContent{}, nil, nil
	return &tc
}

// stepSummary is a run of steps as one line, "编辑 2 个文件，运行 1 条命令",
// and the lines it changed, nil for none.
func (t *transcript) stepSummary(steps []*client.Entry) (string, *TurnSummary) {
	count := map[string]int{}
	files := map[string]bool{}
	sum := TurnSummary{}
	for _, e := range steps {
		if e.Role != client.Tool {
			continue
		}
		tc := t.call(e)
		switch {
		case tc.Kind == KindEdit:
			files[e.Detail] = true
			for _, c := range tc.Content {
				if c.Diff != nil {
					sum.Added += c.Diff.Added
					sum.Removed += c.Diff.Removed
				}
			}
		case tools[e.Text].kind == KindThink || strings.HasPrefix(e.Text, "update_plan"):
			// The plan's own card tells it.
		case e.Text == "read_file" || e.Text == "list_dir" || e.Text == "search" || e.Text == "shell":
			count[e.Text]++
		case e.Text == "terminal_start":
			count["shell"]++
		case e.Text == "git_status" || e.Text == "git_diff":
			count["git"]++
		default:
			count["other"]++
		}
	}
	var parts []string
	add := func(n int, say func(int) string) {
		if n > 0 {
			parts = append(parts, say(n))
		}
	}
	if len(files) == 1 {
		for f := range files {
			parts = append(parts, locales.TurnFileEdited(filepath.Base(f)))
		}
	} else {
		add(len(files), locales.TurnFilesEdited)
	}
	add(count["shell"], locales.TurnCommandsRan)
	add(count["read_file"], locales.BrowsedFiles)
	add(count["list_dir"], locales.ListedDirs)
	add(count["search"], locales.SearchedTimes)
	add(count["git"], locales.GitLooks)
	add(count["other"], locales.ToolsUsed)
	if len(parts) == 0 {
		parts = append(parts, locales.ToolPlan())
	}
	for i, p := range parts { // as one sentence, in languages with capitals
		r, n := utf8.DecodeRuneInString(p)
		if i == 0 {
			r = unicode.ToUpper(r)
		} else {
			r = unicode.ToLower(r)
		}
		parts[i] = string(r) + p[n:]
	}
	text := strings.Join(parts, locales.ClauseSeparator())
	if sum.Added+sum.Removed == 0 {
		return text, nil
	}
	return text, &sum
}

// finished adds the rows of a finished turn after its prompt: the steps
// folded, the last thing it said, the notes after it, and what it changed.
// With more, the user wrote again during the turn and body is only the part
// before that: what ends a turn comes with the last part.
func (t *transcript) finished(body []*client.Entry, tn int, more bool) {
	tail := len(body)
	for tail > 0 && body[tail-1].Role == client.Notice {
		tail--
	}
	last := -1
	if tail > 0 && body[tail-1].Role == client.Assistant {
		last = tail - 1
	}
	work := body[:tail]
	if last >= 0 {
		work = body[:last]
	}
	// A plan is for the user to read: it stays out of the fold.
	var plans []*client.Entry
	work = slices.DeleteFunc(slices.Clone(work), func(e *client.Entry) bool {
		if planText(e) == "" {
			return false
		}
		plans = append(plans, e)
		return true
	})
	turn := t.c.Turns[tn]
	if t.detail == "" && slices.ContainsFunc(work, func(e *client.Entry) bool { return e.Role == client.Tool }) {
		id := fmt.Sprintf("work:%d", work[0].Key)
		label := locales.Worked()
		if !turn.Start.IsZero() && !turn.End.IsZero() {
			label += " " + span(turn.End.Sub(turn.Start))
		}
		t.add(Item{ID: id, Kind: ItemFold, Text: label, Detail: workDetail(work), TurnSeq: turn.Seq})
		for i := 0; i < len(work); {
			i = t.row(work, i, id)
		}
	} else {
		for i := 0; i < len(work); {
			i = t.row(work, i, "")
		}
	}
	for _, e := range plans {
		if e != t.card {
			t.add(t.entry(e, ""))
		}
	}
	// A clean turn.end only describes transport termination. Do not
	// mistake a last tool call (or a blank assistant row) for a final answer.
	hasReply := last >= 0 && strings.TrimSpace(body[last].Text) != ""
	hasSubmitPlan := len(plans) > 0 || slices.ContainsFunc(body, func(e *client.Entry) bool {
		return e.Role == client.Tool && e.Text == "submit_plan" && e.Done && !e.Failed && !e.Skipped
	})
	hasTerminalNotice := slices.ContainsFunc(body[tail:], func(e *client.Entry) bool {
		return e.Note == "stop" || e.Note == "limit" || e.Note == "turn_fail" || e.Note == "compact"
	}) || slices.ContainsFunc(body, func(e *client.Entry) bool {
		return e.Role == client.Notice && e.Note == "compact"
	})
	if !more && !hasReply && !hasSubmitPlan && !hasTerminalNotice {
		hasFailedTool := slices.ContainsFunc(body, func(e *client.Entry) bool {
			return e.Role == client.Tool && e.Failed
		})
		var text string
		switch {
		case turn.StopReason != "" && turn.StopReason != "end_turn":
			text = locales.TurnNoFinalReplyReason(stopReasonLabel(turn.StopReason))
		case hasFailedTool:
			text = locales.TurnNoFinalReplyFailed()
		default:
			text = locales.TurnNoFinalReply()
		}
		it := Item{
			ID:      fmt.Sprintf("no-reply:%d", turn.Seq),
			Kind:    ItemNotice,
			Tone:    ToneWarn,
			TurnSeq: turn.Seq,
			Text:    text,
		}
		if tn == len(t.c.Turns)-1 && !t.c.Busy && t.c.Plan == nil && len(t.c.Queued) == 0 {
			it.Detail = "continue"
		}
		t.add(it)
	}
	if hasReply {
		t.add(t.entry(body[last], ""))
		if !more && tn == len(t.c.Turns)-1 && turn.Done && !t.c.Busy {
			acts := Item{ID: fmt.Sprintf("acts:%d", turn.Seq), Kind: ItemTurnActions, TurnSeq: turn.Seq, Text: body[last].Text}
			if !turn.End.IsZero() {
				acts.Detail = turn.End.Local().Format("15:04")
			}
			t.add(acts)
		}
	}
	for _, e := range body[tail:] {
		t.add(t.entry(e, ""))
	}
	if more {
		return
	}
	t.previews(turn, body)
	if sum := t.summary(turn); sum != nil {
		t.add(Item{ID: fmt.Sprintf("sum:%d", turn.Seq), Kind: ItemTurnSummary, TurnSeq: turn.Seq, Summary: sum})
	}
}

// workDetail sums up a turn's steps: "编辑 calc.go，运行 3 条命令".
func workDetail(steps []*client.Entry) string {
	files, runs := map[string]bool{}, 0
	for _, e := range steps {
		switch {
		case e.Role != client.Tool || e.Failed:
		case e.Text == "edit_file" || e.Text == "write_file":
			files[e.Detail] = true
		case e.Text == "shell":
			runs++
		}
	}
	var parts []string
	if len(files) == 1 {
		for f := range files {
			parts = append(parts, locales.TurnFileEdited(filepath.Base(f)))
		}
	} else if len(files) > 0 {
		parts = append(parts, locales.TurnFilesEdited(len(files)))
	}
	if runs > 0 {
		parts = append(parts, locales.TurnCommandsRan(runs))
	}
	return strings.Join(parts, locales.ClauseSeparator())
}

// maxSummaryPaths is how many file names a change line shows.
const maxSummaryPaths = 3

// summary is what a finished turn changed, nil when it changed nothing.
func (t *transcript) summary(turn client.Turn) *TurnSummary {
	if turn.Seq == 0 {
		return nil
	}
	for _, ch := range t.c.Changes.Turns {
		if ch.TurnSeq != turn.Seq || len(ch.Files) == 0 {
			continue
		}
		sum := &TurnSummary{Files: len(ch.Files), Reverted: t.c.Changes.Reverted[ch.TurnSeq]}
		for _, f := range ch.Files {
			sum.Added += f.Added
			sum.Removed += f.Removed
		}
		sum.Text = locales.FilesWithChanges(sum.Files)
		var names []string
		for i, f := range ch.Files {
			if i == maxSummaryPaths {
				names = append(names, "…")
				break
			}
			names = append(names, filepath.Base(f.Path))
		}
		sum.Paths = strings.Join(names, ", ")
		if sum.Reverted {
			sum.Text = locales.UndidFiles(sum.Files)
		}
		if !turn.Start.IsZero() && !turn.End.IsZero() {
			sum.Took = span(turn.End.Sub(turn.Start))
		}
		sum.Cost = t.s.turnCost(turn.Usage)
		return sum
	}
	return nil
}

// Only completed, logged replies get a durable identity. Entry.Key is a row
// number and changes on history paging. A rewind may reuse the event number.
func panelKey(session string, e *client.Entry) string {
	if !e.Done || e.Seq <= 0 || session == "" ||
		(!strings.Contains(e.Text, "```loomkit") && !strings.Contains(e.Text, "```versta-ui")) {
		return ""
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%d\x00", session, e.Seq)
	h.Write([]byte(e.Text))
	return fmt.Sprintf("%x", h.Sum(nil)[:16])
}

// entry is the item of an entry, shown in the fold parent.
func (t *transcript) entry(e *client.Entry, parent string) Item {
	it := Item{ID: "e" + strconv.Itoa(e.Key), Parent: parent}
	switch e.Role {
	case client.User:
		it.Kind, it.Text = ItemUserMessage, e.Text
		for i, a := range e.Images {
			key := attachmentKey(t.s.currentID(), e.Key, i, a)
			if a.IsImage() {
				it.Images++
				preview := ""
				if len(a.Data) > 0 && len(a.Data) <= 512<<10 {
					preview = "data:" + a.MediaType + ";base64," + base64.StdEncoding.EncodeToString(a.Data)
				}
				it.SentImages = append(it.SentImages, Attachment{DownloadKey: key, ID: a.ID, Name: a.Name, Kind: "image", Preview: preview})
			} else {
				name := a.Name
				if name == "" {
					name = "file"
				}
				it.Files = append(it.Files, name)
				it.SentFiles = append(it.SentFiles, Attachment{ID: a.ID, Name: name, Kind: attachmentKind(a), DownloadKey: key})
			}
		}
		if e.Turn >= 0 && e.Turn < len(t.c.Turns) {
			turn := t.c.Turns[e.Turn]
			it.TurnSeq = turn.Seq
			if !turn.Start.IsZero() {
				it.Detail = turn.Start.Local().Format("15:04")
			}
		}
	case client.Assistant:
		it.Kind, it.Text, it.Streaming = ItemAgentMessage, e.Text, !e.Done
		if t.c != nil && t.c.Current != nil {
			it.PanelKey = panelKey(t.c.Current.ID, e)
		}
	case client.Thinking:
		it.Kind, it.Text, it.Streaming = ItemAgentThought, e.Text, !e.Done
		if e.Took > 0 {
			it.Detail = span(e.Took)
		}
	case client.Notice:
		it.Kind, it.Text = ItemNotice, e.Text
		if e.Detail != "" {
			it.Detail = e.Detail
		}
		switch e.Note {
		case "fail", "turn_fail":
			it.Tone = ToneBad
			info := proto.ClassifyError("", e.Text)
			// Non-turn failures (e.g. saving a draft) share the last turn index.
			// Never attach a destructive retry to those notices.
			if info.Action == "retry" {
				if e.Note == "turn_fail" && e.Turn >= 0 && e.Turn < len(t.c.Turns) {
					it.TurnSeq = t.c.Turns[e.Turn].Seq
				}
				if it.TurnSeq <= 0 {
					info.Action = ""
				}
			}
			it.Error = &info
		case "limit":
			it.Tone = ToneWarn
			it.Detail = "continue"
		case "stop", "fallback", "retry":
			it.Tone = ToneWarn
		}
	case client.Tool:
		if plan := planText(e); plan != "" {
			it.Kind, it.Text = ItemAgentMessage, plan
			break
		}
		it.Kind = ItemToolCall
		if e.Turn >= 0 && e.Turn < len(t.c.Turns) {
			it.TurnSeq = t.c.Turns[e.Turn].Seq
		}
		if e.CallID != "" {
			it.ID = "t:" + e.CallID
		}
		it.Tool = t.call(e)
	}
	return it
}

// planText is the plan the model proposed with the call e, as markdown, ""
// for other calls.
func planText(e *client.Entry) string {
	if e.Role != client.Tool || e.Text != "submit_plan" || !e.Done || e.Failed || e.Skipped {
		return ""
	}
	var plan struct {
		Title, Validation string
		Steps             []string
	}
	if json.Unmarshal(e.Args, &plan) != nil || len(plan.Steps) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**%s**\n\n", plan.Title)
	for i, step := range plan.Steps {
		// Lines after the first belong to the step.
		fmt.Fprintf(&b, "%d. %s\n", i+1, strings.ReplaceAll(step, "\n", "\n   "))
	}
	if plan.Validation != "" {
		fmt.Fprintf(&b, "\n%s", locales.PlanChecks(plan.Validation))
	}
	return b.String()
}

// toolTarget is what a call is about, as its row says it.
func toolTarget(e *client.Entry) string {
	if e.Text != pageTool {
		return e.Detail
	}
	if say := map[string]func() string{proto.PageRead: locales.PageRead, proto.PageClick: locales.PageClick, proto.PageType: locales.PageType,
		proto.PagePress: locales.PagePress, proto.PageScreenshot: locales.PageScreenshot}[e.Detail]; say != nil {
		return say()
	}
	return e.Detail
}

// toolCall is a tool call's row and what it produced.
func toolCall(e *client.Entry) *ToolCall {
	tc := &ToolCall{
		ToolCallID: e.CallID,
		Name:       e.Text,
		Kind:       KindOther,
		Title:      toolVerb(e.Text),
		Target:     toolTarget(e),
		Content:    []ToolContent{},
	}
	var args struct{ Command, Path string }
	if json.Unmarshal(e.Args, &args) == nil {
		if e.Text == "shell" {
			tc.Command = args.Command
		} else {
			tc.Path = args.Path
		}
	}
	if t, ok := tools[e.Text]; ok {
		tc.Kind = t.kind
	}
	switch {
	case !e.Done:
		tc.Status = ToolInProgress
		tc.Tail = lastLines(terminalText(e.Tail), 4)
		if !e.Began.IsZero() {
			tc.Since = e.Began.UnixMilli()
		}
	case e.Skipped:
		tc.Status, tc.Result = ToolCancelled, locales.Skipped()
	case e.Stopped:
		tc.Status, tc.Result = ToolCancelled, locales.ToolStopped()
	case e.Failed:
		tc.Status, tc.ResultTone = ToolFailed, ToneBad
	default:
		tc.Status = ToolCompleted
	}
	if !e.Done || e.Skipped || e.Stopped {
		return tc
	}
	if d := editDiff(e); d != nil {
		tc.Content = append(tc.Content, ToolContent{Type: "diff", Diff: d})
		tc.Locations = []Location{{Path: d.Path}}
		tc.Result = fmt.Sprintf("+%d −%d", d.Added, d.Removed)
		return tc
	}
	if e.Output == "" {
		return tc
	}
	display := e.Output
	if isTerminalTool(e.Text) {
		display = terminalText(e.Output)
	}
	out := clip(display, 40)
	if out != display {
		tc.OutputKey = &e.Key
	}
	switch {
	case e.Text == "shell":
		tc.Content = append(tc.Content, ToolContent{Type: "terminal", Text: out})
	default:
		tc.Content = append(tc.Content, ToolContent{Type: "content", Text: out})
	}
	if e.Failed {
		tc.Result = locales.Failed()
	}
	return tc
}

// lastLines are the last n lines of s that say something.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n "), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// clip keeps the first n lines of s, saying how many more there were.
func clip(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return strings.Join(lines[:n], "\n") + "\n" + locales.MoreLines(len(lines)-n)
}

// editArgs are the arguments of edit_file and write_file: one replacement, a
// list of them, or the whole content. Ogma and the other agents spell the
// texts either way.
type editArgs struct {
	Path string
	editSpec
	Content *string
	Edits   []editSpec `json:"edits"`
}

type editSpec struct {
	OldText    *string `json:"old_text"`
	OldTextAlt *string `json:"oldText"`
	NewText    *string `json:"new_text"`
	NewTextAlt *string `json:"newText"`
	ReplaceAll bool    `json:"replace_all"`
	ReplaceAlt bool    `json:"replaceAll"`
	Line       int     `json:"line"` // where OldText starts, when known
}

// editPair is one replacement of an edit, at line, 0 when that is not known.
type editPair struct {
	old, new   string
	line       int
	replaceAll bool
}

func parseEdit(raw json.RawMessage) (editArgs, bool) {
	var args editArgs
	err := json.Unmarshal(raw, &args)
	return args, err == nil && args.Path != ""
}

// pairs are the replacements asked for, without those that name no text.
func (a editArgs) pairs() []editPair {
	specs := a.Edits
	if len(specs) == 0 {
		specs = []editSpec{a.editSpec}
	}
	var out []editPair
	for _, e := range specs {
		from, to := cmp.Or(e.OldText, e.OldTextAlt), cmp.Or(e.NewText, e.NewTextAlt)
		if from != nil && *from != "" && to != nil {
			out = append(out, editPair{*from, *to, e.Line, e.ReplaceAll || e.ReplaceAlt})
		}
	}
	return out
}

// pairsDiff is what the replacements change, one after the other. The lines
// of one whose place is not known have no numbers.
func pairsDiff(path string, pairs []editPair) *FileDiff {
	d := &FileDiff{Path: path, Operation: "modify", Hunks: []Hunk{}}
	for _, p := range pairs {
		sub := textDiff(path, p.old, p.new, max(p.line, 1))
		if p.line < 1 {
			for _, h := range sub.Hunks {
				for i := range h.Lines {
					h.Lines[i].Old, h.Lines[i].New = 0, 0
				}
			}
		}
		d.Hunks = append(d.Hunks, sub.Hunks...)
		d.Added += sub.Added
		d.Removed += sub.Removed
		d.Truncated += sub.Truncated
	}
	return d
}

// editDiff is the change a finished edit_file or write_file made, nil for
// other calls and for edits whose output does not say they went as asked.
func editDiff(e *client.Entry) *FileDiff {
	if e.Failed || (e.Text != "edit_file" && e.Text != "write_file") {
		return nil
	}
	args, ok := parseEdit(e.Args)
	if !ok {
		return nil
	}
	if e.Text == "write_file" {
		if args.Content == nil {
			return nil
		}
		if !writeOutputMatches(e.Output, args.Path, *args.Content) {
			return nil
		}
		d := textDiff(args.Path, "", *args.Content, 1)
		if len(*args.Content) <= maxFileBytes {
			switch strings.ToLower(filepath.Ext(args.Path)) {
			case ".html", ".htm":
				d.NewHTML = args.Content
			case ".svg":
				d.NewImage = svgData(*args.Content)
			}
		}
		d.Operation, d.Note = "add", locales.NewFile()
		return d
	}

	pairs := args.pairs()
	if len(pairs) == 0 {
		return nil
	}
	n, line := editReplacements(e.Output, args.Path)
	if n < 1 {
		return nil
	}
	if len(pairs) == 1 {
		if n > 1 && !pairs[0].replaceAll {
			return nil
		}
		d := textDiff(args.Path, pairs[0].old, pairs[0].new, max(line, 1))
		if n > 1 {
			d.Note = locales.ReplacedTimes(n)
		}
		return d
	}
	combined := pairsDiff(args.Path, pairs)
	if n > len(pairs) {
		combined.Note = locales.ReplacedTimes(n)
	}
	return combined
}

func writeOutputMatches(output, path, content string) bool {
	if output == "" {
		return false
	}
	if rest, ok := strings.CutPrefix(output, "Created "); ok {
		return pathPrefixMatches(rest, path)
	}
	if rest, ok := strings.CutPrefix(output, "Wrote "); ok {
		return pathPrefixMatches(rest, path)
	}
	_ = content
	return false
}

func pathPrefixMatches(rest, path string) bool {
	if strings.HasPrefix(rest, path) {
		after := rest[len(path):]
		return after == "" || after[0] == ' '
	}
	// Ogma reports paths relative to cwd (e.g. "apps/api/package.json") even when
	// tool args used an absolute path ("/Users/.../apps/api/package.json").
	outPath := rest
	if i := strings.IndexByte(rest, ' '); i >= 0 {
		outPath = rest[:i]
	}
	if outPath == "" {
		return false
	}
	cleanOut := strings.TrimPrefix(filepath.ToSlash(outPath), "./")
	cleanPath := filepath.ToSlash(path)
	return cleanPath == cleanOut || strings.HasSuffix(cleanPath, "/"+cleanOut)
}

// editReplacements reads edit_file's output: how many places it changed
// and, for one, the line the change starts at (0 when it does not say).
func editReplacements(output, path string) (n, line int) {
	var rest string
	switch {
	case strings.HasPrefix(output, "Updated "):
		body := strings.TrimPrefix(output, "Updated ")
		if !pathPrefixMatches(body, path) {
			return 0, 0
		}
		if i := strings.Index(body, " ("); i >= 0 {
			rest = body[i+2:]
		} else {
			return 1, 0
		}
	case strings.HasPrefix(output, "Edited "):
		body := strings.TrimPrefix(output, "Edited ")
		if !pathPrefixMatches(body, path) {
			return 0, 0
		}
		if i := strings.Index(body, " ("); i >= 0 {
			rest = body[i+2:]
		} else {
			return 1, 0
		}
	default:
		return 0, 0
	}
	if _, err := fmt.Sscanf(rest, "%d replacement", &n); err != nil || n < 1 {
		return 0, 0
	}
	switch {
	case n != 1 && rest == fmt.Sprintf("%d replacements)", n):
	case n == 1 && rest == "1 replacement)":
	case n == 1:
		if _, err := fmt.Sscanf(rest, "1 replacement at line %d)", &line); err != nil || line < 1 || rest != fmt.Sprintf("1 replacement at line %d)", line) {
			return 0, 0
		}
	default:
		return 0, 0
	}
	return n, line
}

// span says how long something took: "38 秒", "2 分 5 秒".
func span(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	switch {
	case s < 60:
		return locales.DurationSeconds(max(s, 1))
	case s < 3600 && s%60 == 0:
		return locales.DurationMinutes(s / 60)
	case s < 3600:
		return locales.DurationMinutesSeconds(s/60, s%60)
	}
	return locales.DurationHoursMinutes(s/3600, s%3600/60)
}

func compact(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

// changeTotals sums up the files the session's turns changed.
func changeTotals(turns []proto.ChangeTurn) *ChangeSummary {
	files := map[string]bool{}
	sum := &ChangeSummary{}
	for _, t := range turns {
		for _, f := range t.Files {
			files[f.Path] = true
			sum.Added += f.Added
			sum.Removed += f.Removed
		}
	}
	if len(files) == 0 {
		return nil
	}
	sum.Files = len(files)
	return sum
}
