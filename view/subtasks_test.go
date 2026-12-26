package view

import (
	"slices"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func TestSubtasksShowAsOneList(t *testing.T) {
	s := composing(t)
	now := time.Now()
	s.c.Busy, s.c.Turns = true, []client.Turn{{Seq: 1, Start: now}}
	agent := func(id string) *client.Entry {
		return &client.Entry{Role: client.Tool, Text: "task", CallID: id, Detail: "do " + id, Began: now}
	}
	read := &client.Entry{Role: client.Tool, Text: "read_file", CallID: "r", Detail: "a.go", Done: true}
	a, b, c := agent("a"), agent("b"), agent("c")
	a.Steps = []string{"read_file\t" + s.c.Cwd + "/x.go"}
	b.Done, b.Failed, b.Output, b.Ended = true, true, "The sub-agent did not finish: gave out\nIt made 2 calls.", now.Add(73*time.Second)
	s.c.Entries = []*client.Entry{{Role: client.User, Text: "go"}, read, a, b, c}
	items := s.items()
	if len(items) != 3 || items[2].ID != "t:a" {
		t.Fatalf("%+v", items)
	}
	list := items[2].Tool.Tasks
	if len(list) != 3 || list[0].State != "run" || list[0].Since == 0 || list[0].Steps[0] != locales.ToolRead()+" x.go" ||
		list[1].State != "fail" || list[1].Line != "gave out" || list[1].Took != "1:13" {
		t.Fatalf("%+v", list)
	}
	// Over, they fold with the steps around them, still as one list.
	for _, e := range []*client.Entry{a, c} {
		e.Done, e.Output = true, "ok"
	}
	items = s.items()
	if len(items) != 4 || items[1].Kind != ItemFold || items[3].Parent != items[1].ID || len(items[3].Tool.Tasks) != 3 {
		t.Fatalf("%+v", items)
	}
}

func TestGraphSaysWhatATaskWaitsFor(t *testing.T) {
	s := composing(t)
	s.c.Busy, s.c.Turns = true, []client.Turn{{Seq: 1}}
	e := &client.Entry{Role: client.Tool, Text: "run_tasks", CallID: "g", Tasks: []*client.GraphTask{
		{ID: "a", Description: "Read", State: "done"}, {ID: "b", Description: "Change", State: "run"},
		{ID: "c", Description: "Test", After: []string{"a", "b"}}, {ID: "d", Description: "Tell", After: []string{"a"}},
		{ID: "e", Description: "Ship", State: "skip", Reason: "b"},
	}}
	s.c.Entries = []*client.Entry{{Role: client.User, Text: "go"}, e}
	got := s.items()[1].Tool.Tasks
	if got[2].Line != locales.TaskWaits("Change") || got[3].Line != locales.TaskQueued() || got[4].Line != locales.TaskNotRunAfter("Change") {
		t.Fatalf("%+v", got)
	}
}

// A session that comes to need the user stays where it was.
func TestWaitingSessionKeepsItsPlace(t *testing.T) {
	s := composing(t)
	now := time.Now()
	s.c.Current = nil
	for i, id := range []string{"a", "b", "c"} {
		s.c.Sessions = append(s.c.Sessions, proto.Session{ID: id, Cwd: "/w", Updated: now.Add(-time.Duration(i) * time.Hour)})
	}
	s.c.Marks = map[string]string{"a": "run", "b": "run"}
	before := s.visibleSessions()
	s.c.Marks["b"] = "wait"
	rows, after := s.sessionRows(), s.visibleSessions()
	if rows[1].State != StateRequiresAction || rows[1].Group != GroupRunning || rows[1].Waiting == "" {
		t.Fatalf("%+v", rows[1])
	}
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("%v, then %v", before, after)
		}
	}
	if n := s.project().App.Waiting; n != 1 {
		t.Fatalf("%d waiting", n)
	}
}

func TestBackgroundCommandsInView(t *testing.T) {
	s := composing(t)
	at := time.Now().Add(-time.Hour)
	code := func(n int) *int { return &n }
	s.c.Jobs["s"] = []proto.Job{
		{ID: "1", Command: "old", Started: at, Ended: at.Add(time.Second), ExitCode: code(0)},
		{ID: "2", Command: "test", Started: at, Ended: at.Add(193 * time.Second), ExitCode: code(2)},
		{ID: "3", Command: "serve", Started: at},
		{ID: "4", Command: "watch", Started: at, Ended: at.Add(time.Second)},
		{ID: "5", Command: "lint", Started: at, Ended: at.Add(time.Second), ExitCode: code(0)},
	}
	got := s.project().Current.Jobs
	if len(got) != 4 || got[0].ID != "3" || got[0].Since == 0 || got[1].ID != "5" || got[2].State != "skip" ||
		got[3].State != "fail" || got[3].Took != "3:13" || got[3].Note != locales.ExitCode(2) {
		t.Fatalf("%+v", got)
	}
}

// Trying again shows only while it goes on; a proposed plan shows once.
func TestTranscriptLeavesOutWhatShowsElsewhere(t *testing.T) {
	s := composing(t)
	s.c.Busy, s.c.Turns = true, []client.Turn{{Seq: 1}}
	s.c.Entries = []*client.Entry{{Role: client.User, Text: "go"}, {Role: client.Notice, Note: "retry", Text: "again"}}
	if n := len(s.items()); n != 2 {
		t.Fatalf("%d rows while it tries again", n)
	}
	plan := &client.Entry{Role: client.Tool, Text: "submit_plan", CallID: "p", Done: true, Args: js(map[string]any{"title": "T", "steps": []string{"one"}})}
	s.c.Entries = append(s.c.Entries, plan)
	s.c.Plan = &proto.Plan{ID: "p", Title: "T", Steps: []proto.PlanStep{{Text: "one", Status: "pending"}}}
	if items := s.items(); len(items) != 1 || !s.taskView().Open {
		t.Fatalf("%+v", items)
	}
	// Nor does a turn that ends with it lack a reply.
	s.c.Busy, s.c.Turns = false, []client.Turn{{Seq: 1, Done: true, StopReason: "end_turn"}}
	if items := s.items(); slices.ContainsFunc(items, func(it Item) bool { return it.Kind == ItemNotice }) {
		t.Fatalf("%+v", items)
	}
	s.c.Busy, s.c.Turns = true, []client.Turn{{Seq: 1}}
	s.c.Plan.Approved = true
	if items := s.items(); len(items) != 2 || items[1].Kind != ItemAgentMessage {
		t.Fatalf("%+v", items)
	}
}

func TestTailOfRunningCommand(t *testing.T) {
	s := composing(t)
	s.c.Turns, s.c.Busy = []client.Turn{{Seq: 1}}, true
	e := &client.Entry{Role: client.Tool, Text: "shell", CallID: "c", Tail: "1\n2\n3\n\x1b[31m4\x1b[0m\n5\n"}
	s.c.Entries = []*client.Entry{{Role: client.User, Text: "go"}, e}
	if got := s.items()[1].Tool.Tail; got != "2\n3\n4\n5" {
		t.Fatalf("%q", got)
	}
}
