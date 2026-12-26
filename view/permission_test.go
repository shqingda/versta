package view

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestAnswerOptions(t *testing.T) {
	cases := []struct {
		opt  string
		want proto.ApprovalAnswer
	}{
		{optAllow, proto.ApprovalAnswer{ApprovalID: "a", Allow: true, Command: "go test ./..."}},
		{optSession, proto.ApprovalAnswer{ApprovalID: "a", Allow: true, Always: true, Command: "go test ./..."}},
		{optAlways, proto.ApprovalAnswer{ApprovalID: "a", Allow: true, Always: true, Forever: true, Command: "go test ./..."}},
		{optReject, proto.ApprovalAnswer{ApprovalID: "a", Text: "not now"}},
	}
	for _, c := range cases {
		got, ok := answer("a", c.opt, " go test ./... ", " not now ")
		if !ok || got != c.want {
			t.Errorf("%s: %+v", c.opt, got)
		}
	}
	if _, ok := answer("a", "maybe", "", ""); ok {
		t.Error("an unknown option answered")
	}
}

func TestCommandPermission(t *testing.T) {
	ap := proto.Approval{ID: "a", CallID: "c", Tool: "shell", Kind: "exec", Command: "go test ./...", Rule: &proto.Rule{Tool: "shell", Prefix: "go test"}}
	p := permission(ap, "s", "/w/calc", false)
	if p.Subject.Type != "command" || p.Subject.Command != "go test ./..." || p.Subject.Cwd != "/w/calc" || !p.Editable {
		t.Errorf("%+v", p.Subject)
	}
	var ids []string
	for _, o := range p.Options {
		ids = append(ids, o.OptionID)
	}
	if len(ids) != 4 || ids[0] != optAllow || ids[1] != optSession || ids[2] != optAlways || ids[3] != optReject {
		t.Errorf("%v", ids)
	}
	if p.Options[2].Description == "" {
		t.Error("allow always does not say what it lets run")
	}
	// Without a rule to keep, only this once or not at all.
	ap.Rule = nil
	if p := permission(ap, "s", "/w", false); len(p.Options) != 2 {
		t.Errorf("%+v", p.Options)
	}
}

func TestStepsFold(t *testing.T) {
	args := json.RawMessage(`{}`)
	es := []*client.Entry{
		{Key: 1, Role: client.Tool, Text: "read_file", CallID: "a", Done: true, Args: args},
		{Key: 2, Role: client.Tool, Text: "read_file", CallID: "b", Done: true, Args: args},
		{Key: 3, Role: client.Tool, Text: "search", CallID: "c", Done: true, Args: args},
		{Key: 4, Role: client.Tool, Text: "shell", CallID: "d", Done: true, Args: args},
	}
	tr := &transcript{c: &client.Client{}}
	for i := 0; i < len(es); {
		i = tr.row(es, i, "")
	}
	if len(tr.out) != 5 || tr.out[0].Kind != ItemFold || tr.out[0].ID != "fold:a" {
		t.Fatalf("%+v", tr.out)
	}
	for _, it := range tr.out[1:] {
		if it.Parent != "fold:a" {
			t.Errorf("%s not in the fold", it.ID)
		}
	}
	if tr.out[4].Tool.Kind != KindExecute || tr.out[0].Streaming {
		t.Errorf("%+v", tr.out)
	}
}

// A turn at work shows one line for each stretch between what the agent says,
// and the last one tells what it is doing.
func TestWorkingStepsFold(t *testing.T) {
	args := json.RawMessage(`{}`)
	tool := func(key int, name, detail string, done bool) *client.Entry {
		return &client.Entry{Key: key, Role: client.Tool, Text: name, Detail: detail, CallID: fmt.Sprint("c", key), Done: done, Args: args}
	}
	thought := func(key int, done bool) *client.Entry {
		return &client.Entry{Key: key, Role: client.Thinking, Text: "hm", Done: done}
	}
	c := &client.Client{Busy: true, Turns: []client.Turn{{Seq: 1}}}
	rows := func(detail string, asked map[*client.Entry]bool, es ...*client.Entry) (top []Item) {
		t.Helper()
		tr := &transcript{c: c, detail: detail, asked: asked}
		for i := 0; i < len(es); {
			i = tr.row(es, i, "")
		}
		for _, it := range tr.out {
			if it.Parent == "" {
				top = append(top, it)
			}
		}
		return top
	}
	say := &client.Entry{Key: 9, Role: client.Assistant, Text: "next", Done: true}

	got := rows("", nil, tool(1, "read_file", "a.go", true), thought(2, true), tool(3, "edit_file", "a.go", true), say,
		thought(10, true), tool(11, "read_file", "b.go", true), tool(12, "shell", "go test", false))
	if len(got) != 3 || got[0].Kind != ItemFold || got[0].Streaming || got[0].Text == "" || got[1].Kind != ItemAgentMessage {
		t.Fatalf("%+v", got)
	}
	if now := got[2]; now.ID != "fold:c11" || !now.Streaming || now.Tool == nil || now.Tool.Target != "go test" || now.Tool.Status != ToolInProgress {
		t.Errorf("%+v", now)
	}
	// Between two calls the line stays; while the model thinks it says so.
	if now := rows("", nil, tool(1, "read_file", "a.go", true), tool(2, "read_file", "b.go", true)); len(now) != 1 || !now[0].Streaming || now[0].Tool.Target != "b.go" {
		t.Errorf("%+v", now)
	}
	if now := rows("", nil, tool(1, "read_file", "a.go", true), thought(2, false)); len(now) != 1 || !now[0].Streaming || now[0].Tool != nil {
		t.Errorf("%+v", now)
	}
	// Waiting on the user is not work.
	ask := tool(3, "shell", "rm x", false)
	if got := rows("", map[*client.Entry]bool{ask: true}, tool(1, "read_file", "a.go", true), tool(2, "read_file", "b.go", true), ask); len(got) != 1 || got[0].Streaming {
		t.Errorf("%+v", got)
	}
	// One step is its own row, and so are subagents at work.
	if got := rows("", nil, tool(1, "shell", "ls", false)); len(got) != 1 || got[0].Kind != ItemToolCall {
		t.Errorf("%+v", got)
	}
	tasks := tool(3, "run_tasks", "", false)
	tasks.Tasks = []*client.GraphTask{{ID: "a"}}
	if got := rows("", nil, tool(1, "read_file", "a.go", true), tool(2, "read_file", "b.go", true), tasks); len(got) != 2 || got[1].Kind != ItemToolCall {
		t.Errorf("%+v", got)
	}
	if got := rows("all", nil, tool(1, "read_file", "a.go", true), tool(2, "read_file", "b.go", true)); len(got) != 2 {
		t.Errorf("%+v", got)
	}
	c.Busy = false
	if got := rows("", nil, tool(1, "edit_file", "a.go", true), tool(2, "mcp__x__y", "", true)); len(got) != 1 || got[0].Streaming || got[0].Text == "" {
		t.Errorf("%+v", got)
	}
}

func TestTextDiff(t *testing.T) {
	d := textDiff("a.go", "a\nb\nc\n", "a\nB\nc\n", 10)
	if d.Added != 1 || d.Removed != 1 || len(d.Hunks) != 1 || d.Hunks[0].Header != "@@ -10,3 +10,3 @@" {
		t.Fatalf("%+v", d)
	}
	l := d.Hunks[0].Lines
	if !reflect.DeepEqual(l[1], DiffLine{Kind: "del", Old: 11, Text: "b"}) || !reflect.DeepEqual(l[2], DiffLine{Kind: "add", New: 11, Text: "B"}) {
		t.Errorf("%+v", l)
	}
}

// An edit of several places shows all of them, told by the file's name.
func TestEditPermission(t *testing.T) {
	edits := proto.Approval{ID: "a", Tool: "edit_file", Kind: "write", Paths: []string{"/w/shop/src/pay/refund.ts"}, Args: json.RawMessage(`{"path":"/w/shop/src/pay/refund.ts","edits":[
		{"oldText":"a\nb","newText":"a\nc\nd","line":12},{"old_text":"x","new_text":"y"}]}`)}
	p := permission(edits, "s", "/w/shop", false)
	if p.Title != "修改 refund.ts" || p.Where != "src/pay" || p.Description != "" || p.Subject.Text != "" {
		t.Errorf("%+v", p)
	}
	d := p.Diff
	if d == nil || len(d.Hunks) != 2 || d.Added != 3 || d.Removed != 2 || d.Path != "src/pay/refund.ts" {
		t.Fatalf("%+v", d)
	}
	if l := d.Hunks[0].Lines[0]; l.Old != 12 {
		t.Errorf("the first starts at %+v", l)
	}
	// Where the second is was not found: no number is better than a wrong one.
	if l := d.Hunks[1].Lines[0]; l.Old != 0 || l.New != 0 {
		t.Errorf("%+v", l)
	}
	one := proto.Approval{Tool: "edit_file", Kind: "write", Args: json.RawMessage(`{"path":"a.go","old_text":"a","new_text":"b"}`)}
	if p := permission(one, "s", "/w", false); p.Title != "修改 a.go" || p.Where != "" || p.Diff == nil || p.Diff.Added != 1 {
		t.Errorf("%+v", p)
	}
	write := proto.Approval{Tool: "write_file", Kind: "write", Reason: "It reaches outside the workspace.", Args: json.RawMessage(`{"path":"/etc/x/hosts","content":"a\nb"}`)}
	if p := permission(write, "s", "/w", false); p.Title != "写入 hosts" || p.Where != "/etc/x" || p.Description == "" || p.Diff == nil || p.Diff.Added != 2 {
		t.Errorf("%+v", p)
	}
	many := proto.Approval{Tool: "edit_file", Kind: "write", Paths: []string{"a.go", "b.go"}, Args: json.RawMessage(`{}`)}
	if p := permission(many, "s", "/w", false); p.Title != "修改文件" || p.Subject.Text != "a.go\nb.go" {
		t.Errorf("%+v", p)
	}
}
