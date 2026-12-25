package view

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// What finished while the app gave way to its menu bar item is still told,
// and nothing else is.
func TestWatchTellsWhatRan(t *testing.T) {
	d := &s3Desktop{}
	s := NewStore("", nil, func(Patch) {})
	s.host = d
	s.Watch([]string{"done", "still"})
	s.c.Phase = client.Ready
	s.c.Sessions = []proto.Session{{ID: "done"}, {ID: "still"}, {ID: "old"}}
	s.c.Marks = map[string]string{"done": "unread", "still": "run", "old": "unread"}
	s.watch()
	if len(d.ids) != 0 {
		t.Fatal("told before the settings were read", d.ids)
	}
	s.c.Settings = &proto.Settings{}
	s.watch()
	s.c.Marks["still"] = "wait"
	s.watch()
	s.watch()
	if !slices.Equal(d.ids, []string{"done", "still"}) {
		t.Fatal(d.ids)
	}
	// The window to come shows it unread.
	cmds := <-s.out
	if len(s.out) != 0 || len(cmds) != 1 || cmds[0].Method != proto.MethodSessionFlag || string(cmds[0].Params) != `{"sessionId":"done","mark":"unread"}` {
		t.Fatal(cmds, len(s.out))
	}
}

// Following the sessions opens none: that would mark one read.
func TestWatchingOpensNothing(t *testing.T) {
	for _, watching := range []bool{true, false} {
		c := client.New("")
		c.Watching = watching
		cmds := c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version})
		opened := false
		for i := 0; i < len(cmds); i++ {
			var result any = map[string]any{}
			switch cmds[i].Method {
			case proto.MethodSessionList:
				result = []proto.Session{{ID: "one", Mark: "unread"}}
			case proto.MethodSessionGet:
				opened = true
				continue
			}
			raw, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			cmds = append(cmds, c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmds[i].ID, Result: raw})...)
		}
		if opened == watching {
			t.Fatalf("watching %v: opened %v", watching, opened)
		}
		if watching && (c.Phase != client.Ready || c.Marks["one"] != "unread") {
			t.Fatal(c.Phase, c.Marks)
		}
	}
}

// A notification can start the app, before there is a kernel to ask.
func TestNoticeWaitsForKernel(t *testing.T) {
	s := NewStore("", nil, func(Patch) {})
	s.notice = "x"
	if cmds := s.followNotice(); cmds != nil || s.notice != "x" {
		t.Fatal(cmds, s.notice)
	}
	s.c.Phase = client.Ready
	if cmds := s.followNotice(); len(cmds) != 1 || cmds[0].Method != proto.MethodSessionGet || s.notice != "" {
		t.Fatal(cmds, s.notice)
	}
}

// A kernel that crashed finished nothing: its turns failed.
func TestWatchAfterCrash(t *testing.T) {
	d := &noteDesktop{}
	s := NewStore("", nil, func(Patch) {})
	s.host = d
	s.c.Phase, s.c.Instance, s.c.Settings = client.Ready, "one", &proto.Settings{}
	s.c.Sessions = []proto.Session{{ID: "ran"}, {ID: "asked"}, {ID: "idle"}}
	s.c.Marks = map[string]string{"ran": "run", "asked": "wait"}
	s.watch()
	s.c.Instance = "two"
	clear(s.c.Marks)
	s.watch()
	s.watch()
	fail := locales.NotifyFail()
	if !slices.Equal(d.notes, []string{"ran " + fail, "asked " + fail}) || s.c.Marks["ran"] != "fail" {
		t.Fatal(d.notes, s.c.Marks)
	}
	d.notes = nil
	s.c.Instance = "three"
	s.watch()
	s.watch()
	if !slices.Equal(d.notes, []string{" " + locales.BackgroundRestarted()}) {
		t.Fatal(d.notes)
	}
}

// A finished turn is told by what the agent said last.
func TestNotificationShowsReply(t *testing.T) {
	d := &noteDesktop{}
	s := NewStore("", nil, func(Patch) {})
	s.host = d
	s.c.Phase, s.c.Settings = client.Ready, &proto.Settings{}
	s.c.Sessions = []proto.Session{{ID: "x"}}
	event := func(typ string, data any) {
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		s.c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{SessionID: "x", Type: typ, Data: raw}})
		s.watch()
	}
	s.watch()
	event(proto.EventTurnStart, struct{}{})
	event(proto.EventMessage, proto.Text(proto.Assistant, "Looking."))
	event(proto.EventMessage, proto.Text(proto.Assistant, "## Fixed\n\nThe **bug** was in [a.go](a.go:3).\n\n```go\nx := 1\n```\n- Tests pass\n"))
	event(proto.EventTurnEnd, proto.TurnEnd{})
	event(proto.EventTurnStart, struct{}{})
	event(proto.EventTurnEnd, proto.TurnEnd{}) // said nothing
	if want := []string{"x Fixed The bug was in a.go. Tests pass", "x " + locales.NotifyDone()}; !slices.Equal(d.notes, want) {
		t.Fatalf("%q", d.notes)
	}
}

// A notification has buttons only when it shows all there is to decide on,
// and they answer the approval it told of, no other.
func TestNotificationAsksWithButtons(t *testing.T) {
	d := &noteDesktop{}
	s := NewStore("", nil, func(Patch) {})
	s.host = d
	s.c.Phase, s.c.Settings = client.Ready, &proto.Settings{}
	s.c.Sessions = []proto.Session{{ID: "x"}}
	event := func(typ string, data any) {
		raw, _ := json.Marshal(data)
		s.c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{SessionID: "x", Type: typ, Data: raw}})
		s.watch()
	}
	event(proto.EventTurnStart, struct{}{})
	event(proto.EventApprovalRequest, proto.Approval{ID: "a1", Kind: "exec", Command: "go test ./..."})
	if want := []string{"x ask a1 go test ./..."}; !slices.Equal(d.notes, want) {
		t.Fatalf("%q", d.notes)
	}
	if cmds, err := s.c.RespondIn("x", "old", true); err != nil || cmds != nil {
		t.Fatal("answered another approval", cmds, err)
	}
	cmds, err := s.c.RespondIn("x", "a1", false)
	if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodApprovalRespond || !strings.Contains(string(cmds[0].Params), `"approvalId":"a1","allow":false`) {
		t.Fatal(cmds, err)
	}
	event(proto.EventApprovalResolved, proto.ApprovalAnswer{ApprovalID: "a1"})
	if cmds, _ := s.c.RespondIn("x", "a1", true); cmds != nil {
		t.Fatal("answered twice")
	}
	for _, a := range []proto.Approval{
		{ID: "q", Kind: "question", Question: "Which?"},
		{ID: "w", Kind: "write", Tool: "edit_file", Paths: []string{"/a.go"}},
		{ID: "l", Kind: "exec", Command: strings.Repeat("x", maxNoticeAsk+1)},
		{ID: "n", Kind: "exec", Command: "ls\nrm -rf ~"},
		{ID: "b", Kind: "exec", Command: "ls \u202e fr"},
		{ID: "u", Kind: "exec", Command: "ls", Args: json.RawMessage(`{"unrestricted":true}`)},
		{ID: "e", Kind: "exec"},
	} {
		if text := noticeAsk(a); text != "" {
			t.Errorf("%s: %q", a.ID, text)
		}
	}
}

type noteDesktop struct {
	s3Desktop
	notes []string
}

func (d *noteDesktop) NotifyAsk(id, _, body, approval string) {
	d.notes = append(d.notes, id+" ask "+approval+" "+body)
}

func (d *noteDesktop) Notify(id, _, body string) { d.notes = append(d.notes, id+" "+body) }
