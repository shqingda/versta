package ogma_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// script is a prompt that has the offline model reply from a list.
func script(replies ...any) string {
	b, _ := json.Marshal(replies)
	return "script " + string(b)
}

type args map[string]any

func call(tool string, a args) []any { return []any{tool, a} }

func plan(status ...string) []any {
	steps := make([]args, len(status))
	for i, s := range status {
		steps[i] = args{"step": "step " + string(rune('1'+i)), "status": s}
	}
	return call("update_plan", args{"steps": steps})
}

// results are what the session's calls gave, in order.
func (h *rpcHarness) results(sid string) (out []proto.ToolResult) {
	h.t.Helper()
	log, err := h.st.Events(h.t.Context(), sid, 0, 0, proto.EventMessage)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, e := range log {
		var m proto.Message
		_ = json.Unmarshal(e.Data, &m)
		for _, p := range m.Parts {
			if p.ToolResult != nil {
				out = append(out, *p.ToolResult)
			}
		}
	}
	return out
}

func (h *rpcHarness) full(work string) string {
	h.t.Helper()
	var x proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Mode: "full"}, &x)
	return x.ID
}

// ended wants the last turn to have gone well, and gives what it said last.
func (h *rpcHarness) ended(sid string) string {
	h.t.Helper()
	ev, _ := h.lastEvent(sid, proto.EventTurnEnd)
	var end proto.TurnEnd
	_ = json.Unmarshal(ev.Data, &end)
	if end.Error != "" || end.Limit || end.Stopped {
		h.t.Fatalf("the turn ended with %+v", end)
	}
	ev, _ = h.lastEvent(sid, proto.EventMessage)
	var m proto.Message
	_ = json.Unmarshal(ev.Data, &m)
	said := ""
	for _, p := range m.Parts {
		said += p.Text
	}
	return said
}

// A command that outlives its time goes on, is told of as one in the
// background, and its end is waited for.
func TestLongCommandGoesOn(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.full(work)
	h.turn(sid, script(
		call("shell", args{"command": "echo one; sleep 1.2; echo two; exit 3", "timeoutMs": 600}),
		call("terminal_read", args{"id": "$id", "waitMs": 10000}),
		"done"))
	if said := h.ended(sid); said != "done" {
		t.Errorf("said %q", said)
	}
	got := h.results(sid)
	if len(got) != 2 || got[0].IsError || !strings.Contains(got[0].Content, "Still running after 0.6 s") ||
		got[1].Content != "[Exited with code 3]\ntwo\n" {
		t.Errorf("%+v", got)
	}
	ev, _ := h.lastEvent(sid, proto.EventToolOutput)
	var live proto.ToolOutput
	if json.Unmarshal(ev.Data, &live); live.Text != "one\n" {
		t.Errorf("shown while it ran: %+v", live)
	}
	waitUntil(t, 5*time.Second, "its end to be told", func() bool {
		jobs := h.jobs(sid)
		return len(jobs) == 1 && jobs[0].ExitCode != nil && *jobs[0].ExitCode == 3
	})
}

// What a sub-agent did before it failed is not lost, and it goes on.
func TestCutOffSubagentGoesOn(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.full(work)
	part := script(call("write_file", args{"path": "half.txt", "content": "half"}), map[string]string{"fail": "gave out"},
		call("write_file", args{"path": "rest.txt", "content": "rest"}), "finished")
	h.turn(sid, script(
		call("subagent", args{"task": part}),
		call("subagent", args{"task": "finish", "session": "$id"}),
		"done"))
	got := h.results(sid)
	if h.ended(sid) != "done" || len(got) != 2 || !strings.Contains(got[0].Content, "Files it changed: half.txt") || got[1].Content != "finished" {
		t.Fatalf("%+v", got)
	}
	// Its steps show under the call that had it do them.
	under := map[string]string{}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.events {
		var st proto.TaskStep
		if e.Type == proto.EventTaskStep && json.Unmarshal(e.Data, &st) == nil {
			var a struct{ Path string }
			_ = json.Unmarshal(st.Call.Args, &a)
			under[a.Path] = st.CallID
		}
	}
	if under["half.txt"] != "s1-0" || under["rest.txt"] != "s2-0" {
		t.Errorf("%v", under)
	}
}

// A model that stops with steps of its list left is reminded once, unseen by
// the user, whose view of the list is kept.
func TestStopsWithStepsLeft(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.full(work)
	h.turn(sid, script(
		plan("completed", "in_progress", "pending"),
		"Going on with step 2.",
		plan("completed", "completed", "completed"),
		"All done."))
	if said := h.ended(sid); said != "All done." {
		t.Errorf("said %q", said)
	}
	var p proto.Plan
	h.call(proto.MethodReadPlan, proto.SessionRef{SessionID: sid}, &p)
	if !p.List || !p.Complete() || len(p.Steps) != 3 || p.Steps[1].Text != "step 2" {
		t.Errorf("%+v", p)
	}
	log, _ := h.st.Events(t.Context(), sid, 0, 0, proto.EventMessage)
	for _, e := range log {
		if strings.Contains(string(e.Data), "reminder") {
			t.Errorf("the user is told: %s", e.Data)
		}
	}
}

// A reply cut off at the output limit is gone on with, and a step that was
// only announced is taken. If every reply is cut off, the turn has failed.
func TestCutOffReplyGoesOn(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.full(work)
	h.turn(sid, script(
		map[string]string{"cut": ""}, map[string]string{"cut": "The first half,"}, "and the second. Now let me write the file.",
		call("write_file", args{"path": "a.txt", "content": "a"}), "Written."))
	if said := h.ended(sid); said != "Written." || len(h.results(sid)) != 1 {
		t.Errorf("said %q", said)
	}
	log, _ := h.st.Events(t.Context(), sid, 0, 0, proto.EventMessage)
	for _, e := range log {
		if strings.Contains(string(e.Data), "reminder") {
			t.Errorf("the user is told: %s", e.Data)
		}
	}

	sid = h.full(work)
	more := make([]any, 8)
	for i := range more {
		more[i] = map[string]string{"cut": "more"}
	}
	h.turn(sid, script(more...))
	ev, _ := h.lastEvent(sid, proto.EventTurnEnd)
	if !strings.Contains(string(ev.Data), "kept reaching its output limit") {
		t.Errorf("%s", ev.Data)
	}
}

// One long task: a plan of eight steps with a long command, sub-agents, one
// of which fails, edits to allow, a compaction and Ogma killed on the way.
// Apart from allowing and going on after the kill, nobody has to step in.
func TestLongWork(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := workWith(t, "a.txt", "b.txt")
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "x.db"))
	x := h.session(work)
	at := func(done int) []any {
		s := make([]string, 8)
		for i := range s {
			switch {
			case i < done:
				s[i] = "completed"
			case i == done:
				s[i] = "in_progress"
			default:
				s[i] = "pending"
			}
		}
		return plan(s...)
	}
	h.turn(x.ID, script(
		at(0), call("write_file", args{"path": "one.txt", "content": "alpha\nbeta\ngamma\n"}),
		at(1), call("edit_file", args{"path": "one.txt", "edits": []args{{"oldText": "alpha", "newText": "1"}, {"oldText": "gamma", "newText": "3"}}}),
		at(2), call("shell", args{"command": "seq 1 4000; sleep 4; echo built", "timeoutMs": 2500}),
		call("terminal_read", args{"id": "$id", "waitMs": 10000}),
		at(3), []any{call("subagent", args{"task": "read a.txt"}), call("subagent", args{"task": script(map[string]string{"fail": "gave out"}, "found b")})},
		call("subagent", args{"task": "again", "session": "$id"}),
		at(4), "I will look at the rest.",
		call("shell", args{"command": "seq 1 9000"}),
		call("shell", args{"command": "seq 9001 18000"}),
		call("shell", args{"command": "seq 18001 27000"}),
		at(5), "Half way.",
		call("shell", args{"command": "sleep 30"})))
	if said := h.ended(x.ID); !strings.HasSuffix(said, "Half way.") {
		t.Fatalf("said %q", said)
	}
	holds(t, filepath.Join(work, "one.txt"), "1\nbeta\n3\n")
	var all []string
	for _, r := range h.results(x.ID) {
		all = append(all, r.Content)
	}
	for _, want := range []string{"[Exited with code 0]\nbuilt\n", "found b"} {
		if !slices.Contains(all, want) {
			t.Errorf("no result is %q", want)
		}
	}
	if !strings.Contains(strings.Join(all, "\n"), "gave out") {
		t.Error("the main task is not told why a sub-agent failed")
	}
	list := func() proto.Plan {
		var p proto.Plan
		h.call(proto.MethodReadPlan, proto.SessionRef{SessionID: x.ID}, &p)
		return p
	}
	if p := list(); !p.List || len(p.Steps) != 8 || p.Steps[4].Status != "completed" || p.Steps[5].Status != "in_progress" {
		t.Fatalf("%+v", p)
	}

	// Summed up, and killed in the middle of the next turn.
	ends := h.countEvents(x.ID, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: x.ID, Compact: true}, nil)
	waitUntil(t, 20*time.Second, "the compaction", func() bool { return h.countEvents(x.ID, proto.EventCompaction) > 0 })
	waitUntil(t, 10*time.Second, "it to be over", func() bool { return h.countEvents(x.ID, proto.EventTurnEnd) > ends })
	ends++
	calls := h.countEvents(x.ID, proto.EventToolStart)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: x.ID, Text: "go on"}, nil)
	waitUntil(t, 10*time.Second, "the turn to run", func() bool { return h.countEvents(x.ID, proto.EventToolStart) > calls })
	if err := syscall.Kill(h.srv.AgentPID(), syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 10*time.Second, "the turn to end", func() bool { return h.countEvents(x.ID, proto.EventTurnEnd) > ends })
	if p := list(); !p.List || len(p.Steps) != 8 || p.Steps[5].Status != "in_progress" {
		t.Fatalf("after the kill: %+v", p)
	}
	h.turn(x.ID, script(at(6), at(7), call("read_file", args{"path": "one.txt"}), at(8), "All eight are done."))
	if p := list(); h.ended(x.ID) != "All eight are done." || !p.Complete() {
		t.Errorf("%+v", p)
	}
	if _, open := h.toolCalls(x.ID); len(open) != 0 {
		t.Errorf("%d calls without a result", len(open))
	}
}
