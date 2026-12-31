package ogma

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// What an external agent does in a turn, besides what it answers: its thoughts
// and its tool calls. Each agent names its tools in its own way; here they get
// the names and arguments of Ogma's, so that the page shows them alike.

// externalStep is a tool call of the turn. It is recorded once it ended: its
// arguments may still grow until then.
type externalStep struct {
	call proto.ToolCall
	done bool
}

// maxStepOutput bounds what is kept of one call's output.
const maxStepOutput = 64 << 10

// think adds to the agent's thoughts.
func (t *externalTurn) think(text string) {
	if text == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.thought.WriteString(text)
	t.s.host.Stream(t.x.ID, proto.EventThinkingDelta, proto.Delta{Text: text})
}

// delta adds text to the answer. An agent writes several messages in a turn,
// between its tool calls: setting gap keeps them apart.
func (t *externalTurn) delta(text string) {
	if text == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.gap && t.answer.Len() > 0 {
		t.answer.WriteString("\n\n")
		if t.said.Len() > 0 {
			text = "\n\n" + text
		}
	}
	t.gap = false
	t.answer.WriteString(strings.TrimPrefix(text, "\n\n"))
	t.said.WriteString(text)
	t.s.host.Stream(t.x.ID, proto.EventTextDelta, proto.Delta{Text: text})
}

func (t *externalTurn) newMessage() {
	t.mu.Lock()
	t.gap = true
	t.mu.Unlock()
}

// saveLocked records what the agent thought and said since it last did.
func (t *externalTurn) saveLocked() {
	var parts []proto.Part
	if s := strings.TrimSpace(t.thought.String()); s != "" {
		parts = append(parts, proto.Part{Thinking: &proto.Thinking{Text: s}})
	}
	if t.said.Len() > 0 {
		parts = append(parts, proto.Part{Text: t.said.String()})
	}
	t.thought.Reset()
	t.said.Reset()
	if len(parts) > 0 {
		_ = t.s.host.Record(context.Background(), t.x.ID, proto.EventMessage, proto.Message{Role: proto.Assistant, Parts: parts})
	}
}

// step shows a tool call as it starts, or with what became known of it since.
func (t *externalTurn) step(id, name string, args map[string]any) {
	if id == "" || name == "" {
		return
	}
	call := proto.Call(id, name, args)
	t.mu.Lock()
	defer t.mu.Unlock()
	st := t.steps[id]
	if st == nil {
		t.saveLocked()
		if t.steps == nil {
			t.steps = map[string]*externalStep{}
		}
		st = &externalStep{}
		t.steps[id] = st
		t.order = append(t.order, id)
	} else if st.done || st.call.Name == call.Name && string(st.call.Args) == string(call.Args) {
		return
	}
	st.call = call
	t.gap = true
	t.s.host.Stream(t.x.ID, proto.EventToolStart, proto.ToolEvent{Call: call})
}

func (t *externalTurn) stepEnd(id, output string, failed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stepEndLocked(id, output, failed)
}

func (t *externalTurn) stepEndLocked(id, output string, failed bool) {
	st := t.steps[id]
	if st == nil || st.done {
		return
	}
	st.done = true
	if !failed {
		if s := editOutput(st.call); s != "" {
			output = s
		}
	}
	if len(output) > maxStepOutput {
		output = strings.ToValidUTF8(output[:maxStepOutput], "") + "\n…"
	}
	res := &proto.ToolResult{CallID: id, Name: st.call.Name, Content: output, IsError: failed}
	t.s.host.Stream(t.x.ID, proto.EventToolEnd, proto.ToolEvent{Call: st.call, Result: res})
	bg := context.Background()
	_ = t.s.host.Record(bg, t.x.ID, proto.EventMessage, proto.Message{Role: proto.Assistant, Parts: []proto.Part{{ToolCall: &st.call}}})
	_ = t.s.host.Record(bg, t.x.ID, proto.EventMessage, proto.Message{Role: proto.User, Parts: []proto.Part{{ToolResult: res}}})
}

// finish records what the turn still had to: its last words, and the calls
// it left open.
func (t *externalTurn) finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.saveLocked()
	for _, id := range t.order {
		t.stepEndLocked(id, "The turn ended before this call finished.", true)
	}
}

// leaveCommands ends the calls of commands that go on after the turn, such as
// a dev server: the agent has them still, so they did not fail.
func (t *externalTurn) leaveCommands() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, id := range t.order {
		if st := t.steps[id]; st.call.Name == "shell" && !st.done {
			t.saveLocked()
			t.stepEndLocked(id, "Still running in the background.", false)
		}
	}
}

// silence calls fail once the agent said nothing for wait, unless a call it
// made is still running: a build may take its time without a word.
func (t *externalTurn) silence(wait time.Duration, fail func()) *time.Timer {
	var mu sync.Mutex
	mu.Lock()
	defer mu.Unlock()
	var timer *time.Timer
	timer = time.AfterFunc(wait, func() {
		mu.Lock()
		defer mu.Unlock()
		if t.working() {
			timer.Reset(time.Minute)
			return
		}
		fail()
	})
	return timer
}

func (t *externalTurn) working() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, st := range t.steps {
		if !st.done {
			return true
		}
	}
	return false
}

// editOutput is what Ogma's own tool says after such a change, "" for other
// calls: the page shows an edit as a diff only when it knows that it was made
// as asked. An external agent says so by not failing.
func editOutput(call proto.ToolCall) string {
	var a struct {
		Path    string
		Content *string
		NewText *string `json:"new_text"`
		Edits   []struct{ Line int }
	}
	if json.Unmarshal(call.Args, &a) != nil || a.Path == "" {
		return ""
	}
	switch {
	case call.Name == "write_file" && a.Content != nil:
		return "Wrote " + a.Path
	case call.Name == "edit_file" && len(a.Edits) == 1 && a.Edits[0].Line > 0:
		return fmt.Sprintf("Edited %s (1 replacement at line %d)", a.Path, a.Edits[0].Line)
	case call.Name == "edit_file" && len(a.Edits) > 1:
		return fmt.Sprintf("Edited %s (%d replacements)", a.Path, len(a.Edits))
	case call.Name == "edit_file" && (a.NewText != nil || len(a.Edits) == 1):
		return "Edited " + a.Path
	}
	return ""
}

// decide asks the user about a call and waits for the answer; the zero answer
// when the turn ends first.
func (t *externalTurn) decide(ctx context.Context, a proto.Approval) proto.ApprovalAnswer {
	a.ID = host.NewID()
	s := t.s
	ch := make(chan proto.ApprovalAnswer, 1)
	s.mu.Lock()
	s.approvals[a.ID] = &pendingApproval{request: ctx, sessionID: t.x.ID, approval: a, external: ch}
	s.mu.Unlock()
	_ = s.host.Record(ctx, t.x.ID, proto.EventApprovalRequest, a)
	select {
	case ans := <-ch:
		return ans
	case <-ctx.Done():
		s.dropApprovals(func(p *pendingApproval) bool { return p.approval.ID == a.ID }, "cancelled")
		return proto.ApprovalAnswer{}
	}
}

func (t *externalTurn) approve(ctx context.Context, a proto.Approval) bool {
	return t.decide(ctx, a).Allow
}

// toolNames maps what agents call their tools, in lower case and without
// underscores, to Ogma's.
var toolNames = map[string]string{
	"bash": "shell", "shell": "shell", "exec": "shell", "execute": "shell", "execcommand": "shell", "runcommand": "shell", "runterminalcmd": "shell", "runterminalcommand": "shell", "runshellcommand": "shell",
	"read": "read_file", "readfile": "read_file", "view": "read_file", "cat": "read_file",
	"write": "write_file", "writefile": "write_file", "createfile": "write_file",
	"edit": "edit_file", "editfile": "edit_file", "multiedit": "edit_file", "strreplace": "edit_file", "searchreplace": "edit_file", "replace": "edit_file", "notebookedit": "edit_file",
	"ls": "list_dir", "list": "list_dir", "listdir": "list_dir", "listfiles": "list_dir", "listdirectory": "list_dir",
	"grep": "search", "glob": "search", "find": "search", "search": "search", "grepsearch": "search", "globsearch": "search", "codebasesearch": "search",
	"webfetch": "web_fetch", "fetch": "web_fetch", "websearch": "web_search",
	"task": "task", "agent": "task", "subagent": "task", "skill": "skill",
	"todowrite": "update_plan", "updateplan": "update_plan",
}

// toolArgs are the names agents give the arguments Ogma's tools take.
var toolArgs = map[string][]string{
	"path":        {"path", "file_path", "filePath", "target_file", "absolute_path", "notebook_path", "abs_path", "dir_path"},
	"command":     {"command", "cmd"},
	"content":     {"content", "file_text", "contents"},
	"old_text":    {"old_text", "old_string", "oldText", "oldString", "old_str"},
	"new_text":    {"new_text", "new_string", "newText", "newString", "new_str", "new_source"},
	"replace_all": {"replace_all", "replaceAll"},
	"pattern":     {"pattern", "query", "glob"},
	"query":       {"query"},
	"url":         {"url"},
	"description": {"description"},
	"prompt":      {"prompt", "task"},
}

var argsOf = map[string][]string{
	"shell": {"command"}, "read_file": {"path"}, "write_file": {"path", "content"}, "list_dir": {"path"}, "search": {"pattern", "path"},
	"edit_file": {"path", "old_text", "new_text", "replace_all"}, "web_fetch": {"url"}, "web_search": {"query"}, "task": {"description", "prompt"},
}

// knownTool gives a call of an external agent the name and the arguments that
// Ogma's tool of the kind has; one it does not know stays as it is.
func knownTool(name string, in map[string]any) (string, map[string]any) {
	known, ok := toolNames[strings.ToLower(strings.ReplaceAll(name, "_", ""))]
	if !ok {
		return name, in
	}
	return known, pickArgs(known, in)
}

func pickArgs(tool string, in map[string]any) map[string]any {
	want, ok := argsOf[tool]
	if !ok {
		return in
	}
	out := map[string]any{}
	for _, arg := range want {
		if tool == "search" && arg == "path" && out["pattern"] != nil {
			continue // what is searched for tells more than where
		}
		for _, alias := range toolArgs[arg] {
			if v, ok := in[alias]; ok && v != nil {
				if words, ok := v.([]any); ok { // a command as its words
					var s []string
					for _, w := range words {
						s = append(s, fmt.Sprint(w))
					}
					v = strings.Join(s, " ")
				}
				out[arg] = v
				break
			}
		}
	}
	if list, ok := in["edits"].([]any); ok && tool == "edit_file" {
		var edits []any
		for _, e := range list {
			if e, ok := e.(map[string]any); ok {
				edits = append(edits, pickArgs("edit_file", e))
			}
		}
		out["edits"] = edits
	}
	return out
}

// patchArgs are edit_file's arguments for a unified diff: each hunk an edit.
func patchArgs(path, diff string) map[string]any {
	type edit struct {
		Old  string `json:"old_text"`
		New  string `json:"new_text"`
		Line int    `json:"line"`
	}
	var edits []edit
	var before, after strings.Builder
	line := 0
	flush := func() {
		if before.Len() > 0 || after.Len() > 0 {
			edits = append(edits, edit{before.String(), after.String(), line})
		}
		before.Reset()
		after.Reset()
	}
	in := false
	for _, l := range strings.Split(strings.TrimSuffix(diff, "\n"), "\n") {
		switch {
		case strings.HasPrefix(l, "@@"):
			flush()
			in, line = true, 1
			if _, rest, ok := strings.Cut(l, "-"); ok {
				num := rest[:len(rest)-len(strings.TrimLeft(rest, "0123456789"))]
				if n, err := strconv.Atoi(num); err == nil && n > 0 {
					line = n
				}
			}
		case !in || strings.HasPrefix(l, `\`):
		case strings.HasPrefix(l, "diff --git "):
			in = false
		case strings.HasPrefix(l, "-"):
			before.WriteString(l[1:] + "\n")
		case strings.HasPrefix(l, "+"):
			after.WriteString(l[1:] + "\n")
		default:
			l = strings.TrimPrefix(l, " ")
			before.WriteString(l + "\n")
			after.WriteString(l + "\n")
		}
	}
	flush()
	args := map[string]any{"path": path}
	if len(edits) > 0 {
		args["edits"] = edits
	}
	return args
}

// acpStep is a tool call as ACP tells of it, in v1 and v2 alike. An update
// only has what changed, so what came before is kept.
type acpStep struct {
	ID        string          `json:"toolCallId"`
	Name      string          `json:"name"`
	Title     string          `json:"title"`
	Kind      string          `json:"kind"`
	Status    string          `json:"status"`
	RawInput  json.RawMessage `json:"rawInput"`
	RawOutput json.RawMessage `json:"rawOutput"`
	Locations []struct {
		Path string `json:"path"`
	} `json:"locations"`
	Content []struct {
		Type    string          `json:"type"`
		Content json.RawMessage `json:"content"`
		Path    string          `json:"path"`
		OldText *string         `json:"oldText"`
		NewText *string         `json:"newText"`
		Patch   *struct {
			Text string `json:"text"`
			Diff string `json:"diff"`
		} `json:"patch"`
	} `json:"content"`
}

// acpUpdate takes a tool_call or tool_call_update of the turn.
func (t *externalTurn) acpUpdate(raw json.RawMessage) {
	var head struct {
		ID string `json:"toolCallId"`
	}
	if json.Unmarshal(raw, &head) != nil || head.ID == "" {
		return
	}
	st := t.acpSteps[head.ID]
	if st == nil {
		if t.acpSteps == nil {
			t.acpSteps = map[string]*acpStep{}
		}
		st = &acpStep{}
		t.acpSteps[head.ID] = st
	}
	next := *st
	if json.Unmarshal(raw, &next) != nil { // null leaves a field as it was
		return
	}
	*st = next
	name, args := st.tool()
	t.step(st.ID, name, args)
	switch st.Status {
	case "completed":
		t.stepEnd(st.ID, st.output(), false)
	case "failed", "cancelled":
		t.stepEnd(st.ID, st.output(), true)
	}
}

func (st *acpStep) tool() (string, map[string]any) {
	in := map[string]any{}
	_ = json.Unmarshal(st.RawInput, &in)
	title := strings.Trim(strings.TrimSpace(st.Title), "`")
	name := st.Name
	switch st.Kind {
	case "execute":
		name = "shell"
	case "read":
		name = "read_file"
	case "edit", "delete", "move":
		name = "edit_file"
	case "search":
		name = "search"
	case "fetch":
		name = "web_search"
		if in["url"] != nil {
			name = "web_fetch"
		}
	}
	if name == "" {
		name = title
	}
	known, args := knownTool(name, in)
	if args == nil {
		args = map[string]any{}
	}
	if known == "edit_file" && args["content"] == nil && in["content"] != nil && args["old_text"] == nil {
		known, args = "write_file", pickArgs("write_file", in)
	}
	if args["path"] == nil && len(st.Locations) > 0 && (known == "read_file" || known == "edit_file" || known == "write_file") {
		args["path"] = st.Locations[0].Path
	}
	for _, c := range st.Content {
		if c.Type != "diff" {
			continue
		}
		path, _ := args["path"].(string)
		path = or(c.Path, path)
		switch {
		case c.Patch != nil:
			known, args = "edit_file", patchArgs(path, or(c.Patch.Text, c.Patch.Diff))
		case c.NewText != nil && (c.OldText == nil || *c.OldText == ""):
			known, args = "write_file", map[string]any{"path": path, "content": *c.NewText}
		case c.NewText != nil:
			known, args = "edit_file", map[string]any{"path": path, "old_text": *c.OldText, "new_text": *c.NewText}
		}
		break
	}
	main := false
	for _, k := range []string{"path", "command", "pattern", "query", "url", "description", "prompt"} {
		main = main || args[k] != nil
	}
	if !main && title != "" && title != known {
		if known == "shell" {
			args["command"] = title
		} else {
			args["title"] = title
		}
	}
	return known, args
}

func (st *acpStep) output() string {
	var out []string
	for _, c := range st.Content {
		if s := blockText(c.Content); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		if s := blockText(st.RawOutput); s != "" {
			return s
		}
		if len(st.RawOutput) > 0 && string(st.RawOutput) != "null" {
			var o struct{ Output, Stdout, Content string }
			if json.Unmarshal(st.RawOutput, &o) == nil {
				return or(or(o.Output, o.Stdout), o.Content)
			}
		}
	}
	return strings.Join(out, "\n")
}

// blockText is the text of a content block, of a list of them, or a string.
func blockText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	type block struct{ Type, Text string }
	var one block
	if json.Unmarshal(raw, &one) == nil {
		return one.Text
	}
	var list []block
	_ = json.Unmarshal(raw, &list)
	var out []string
	for _, b := range list {
		if b.Text != "" {
			out = append(out, b.Text)
		}
	}
	return strings.Join(out, "\n")
}

// acpApproval asks about the call that an ACP agent wants to make.
func (t *externalTurn) acpApproval(raw json.RawMessage) proto.Approval {
	var st acpStep
	_ = json.Unmarshal(raw, &st)
	if known := t.acpSteps[st.ID]; known != nil {
		st = *known
		_ = json.Unmarshal(raw, &st)
	}
	name, args := st.tool()
	return stepApproval(st.ID, name, args, st.Title)
}

// stepApproval asks about a call; title says what it does when its arguments
// do not.
func stepApproval(id, name string, args map[string]any, title string) proto.Approval {
	call := proto.Call(id, or(name, "tool"), args)
	a := proto.Approval{CallID: id, Tool: call.Name, Args: call.Args, Kind: kindForTool("", name)}
	if s, ok := args["command"].(string); ok && name == "shell" {
		a.Command = s
	}
	if s, ok := args["path"].(string); ok && s != "" {
		a.Paths = []string{s}
	}
	if strings.HasPrefix(name, "mcp__") {
		a.Kind, a.Command = "mcp", name
	}
	if a.Command == "" && len(a.Paths) == 0 && title != "" && title != name {
		a.Command = title
	}
	return a
}
