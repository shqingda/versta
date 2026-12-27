package client

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Unit tests answer the client's commands with frames shaped as the
// kernel's; kernel_test.go runs it against a real one.

const sid = "s1"

func resp(id string, result any) proto.Frame {
	b, _ := json.Marshal(result)
	return proto.Frame{Type: proto.FrameResponse, ID: id, Result: b}
}

func errResp(id, code, msg string) proto.Frame {
	return proto.Frame{Type: proto.FrameResponse, ID: id, Error: proto.Errorf(code, "%s", msg)}
}

func ev(seq int64, typ string, data any) proto.Frame {
	b, _ := json.Marshal(data)
	return proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{SessionID: sid, Seq: seq, Type: typ, Data: b}}
}

func msg(role proto.Role, text string) proto.Message {
	return proto.Message{Role: role, Parts: []proto.Part{{Text: text}}}
}

func sess(id, cwd string) proto.Session { return proto.Session{ID: id, Cwd: cwd, Mode: "ask"} }

func one(t *testing.T, cmds []proto.Command, method string) proto.Command {
	t.Helper()
	for _, c := range cmds {
		if c.Method == method {
			return c
		}
	}
	t.Fatalf("no %s among %v", method, methods(cmds))
	return proto.Command{}
}

func methods(cmds []proto.Command) []string {
	var m []string
	for _, c := range cmds {
		m = append(m, c.Method)
	}
	return m
}

func params[T any](t *testing.T, cmd proto.Command) T {
	var v T
	if err := json.Unmarshal(cmd.Params, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// connected returns a client showing session s1, whose log holds log, with
// the events command still outstanding when log is nil.
func connected(t *testing.T, log []proto.Event) (*Client, proto.Command) {
	t.Helper()
	c := newClient("/w", "t")
	init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Instance: "i1"}), proto.MethodInitialize)
	cmds := c.Receive(resp(init.ID, proto.Hello{Version: proto.Version}))
	one(t, cmds, proto.MethodAccounts)
	list := one(t, cmds, proto.MethodSessionList)
	get := one(t, c.Receive(resp(list.ID, []proto.Session{sess("s9", "/elsewhere"), sess(sid, "/w"), sess("s0", "/w")})), proto.MethodSessionGet)
	if p := params[proto.SessionRef](t, get); p.SessionID != sid || c.Phase != Syncing {
		t.Fatalf("bound %+v, phase %s", p, c.Phase)
	}
	running := false
	for _, e := range log {
		switch e.Type {
		case proto.EventTurnStart:
			running = true
		case proto.EventTurnEnd:
			running = false
		}
	}
	events := one(t, c.Receive(resp(get.ID, proto.Snapshot{Session: sess(sid, "/w"), Running: running})), proto.MethodEvents)
	if log == nil {
		return c, events
	}
	if c.Receive(resp(events.ID, proto.EventPage{Events: log})) != nil || c.Phase != Ready {
		t.Fatalf("phase %s after the log", c.Phase)
	}
	return c, events
}

func texts(c *Client) []string {
	var out []string
	for _, e := range c.Entries {
		out = append(out, string(e.Role)+":"+e.Text)
	}
	return out
}

func event(f proto.Frame) proto.Event { return *f.Event }

func TestIdsAreUniqueAcrossLaunches(t *testing.T) {
	a, b := New("/w"), New("/w")
	ca := a.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version})
	cb := b.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version})
	if ca[0].ID == cb[0].ID {
		t.Error(ca[0].ID)
	}
}

// No accounts, accounts not read yet and accounts that could not be read
// are three things.
func TestAccountsRead(t *testing.T) {
	ask := func() (*Client, proto.Command) {
		c := newClient("/w", "t")
		init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version}), proto.MethodInitialize)
		return c, one(t, c.Receive(resp(init.ID, proto.Hello{Version: proto.Version})), proto.MethodAccounts)
	}
	c, cmd := ask()
	if c.Accounts != nil {
		t.Error("accounts before they were read")
	}
	c.Receive(resp(cmd.ID, nil))
	if c.Accounts == nil || len(c.Accounts) != 0 || c.AccountsErr != "" {
		t.Errorf("none: %#v, %q", c.Accounts, c.AccountsErr)
	}
	c, cmd = ask()
	c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Error: &proto.Error{Message: "no engine"}})
	if c.Accounts != nil || c.AccountsErr != "no engine" {
		t.Errorf("failed: %#v, %q", c.Accounts, c.AccountsErr)
	}
	// Sessions are read without the engine: they stay.
	c, _ = connected(t, []proto.Event{})
	c.Receive(proto.Frame{Type: proto.FrameResponse, ID: c.listAccounts().ID, Error: &proto.Error{Message: "no engine"}})
	if c.Phase != Ready || c.AccountsErr == "" {
		t.Errorf("phase %s, %q", c.Phase, c.AccountsErr)
	}
}

func TestProtocolMismatch(t *testing.T) {
	c := newClient("/w", "t")
	if cmds := c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version + 1}); cmds != nil || c.Phase != Disconnected || c.Err == "" {
		t.Errorf("%v %s %q", cmds, c.Phase, c.Err)
	}
}

func TestNoSessionCreatesOne(t *testing.T) {
	c := newClient("/w", "t")
	init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version}), proto.MethodInitialize)
	list := one(t, c.Receive(resp(init.ID, nil)), proto.MethodSessionList)
	create := one(t, c.Receive(resp(list.ID, []proto.Session{sess("s9", "/elsewhere")})), proto.MethodSessionCreate)
	if p := params[proto.SessionCreate](t, create); p.Cwd != "/w" {
		t.Errorf("%+v", p)
	}
	one(t, c.Receive(resp(create.ID, sess(sid, "/w"))), proto.MethodSessionGet)
}

func TestLogThenLive(t *testing.T) {
	c, _ := connected(t, []proto.Event{
		event(ev(1, proto.EventTurnStart, proto.TurnStart{Text: "hi"})),
		event(ev(2, proto.EventMessage, msg(proto.User, "hi"))),
		event(ev(3, proto.EventMessage, msg(proto.Assistant, "hello"))),
		event(ev(4, proto.EventTurnEnd, proto.TurnEnd{Usage: proto.Usage{Input: 10}})),
	})
	c.Receive(ev(5, proto.EventTurnStart, nil))
	c.Receive(ev(0, proto.EventTextDelta, proto.Delta{Text: "wor"}))
	c.Receive(ev(0, proto.EventTextDelta, proto.Delta{Text: "ld"}))
	if !c.Busy || c.Entries[len(c.Entries)-1].Text != "world" {
		t.Errorf("%v %v", c.Busy, texts(c))
	}
	c.Receive(ev(6, proto.EventMessage, msg(proto.Assistant, "world!")))
	c.Receive(ev(7, proto.EventTurnEnd, proto.TurnEnd{Usage: proto.Usage{Input: 5}}))
	want := []string{"user:hi", "assistant:hello", "assistant:world!"}
	if got := texts(c); len(got) != 3 || got[2] != want[2] || got[0] != want[0] || c.Busy || c.Usage.Input != 15 {
		t.Errorf("%v busy %v usage %+v", got, c.Busy, c.Usage)
	}
	if !c.Entries[2].Done || c.Entries[2].Seq != 6 {
		t.Errorf("%+v", c.Entries[2])
	}
}

func TestUserMentionHidesAttachment(t *testing.T) {
	text := "what port? @session:abc\n\n<session id=\"abc\" title=\"port notes\">\nuser: the port is 4040\n</session>"
	c, _ := connected(t, []proto.Event{event(ev(1, proto.EventMessage, msg(proto.User, text)))})
	if len(c.Entries) != 1 || c.Entries[0].Text != "what port? @session:abc" {
		t.Fatalf("%q", c.Entries[0].Text)
	}
	plain := "leave @file.go alone"
	c.Receive(ev(2, proto.EventMessage, msg(proto.User, plain)))
	if c.Entries[1].Text != plain {
		t.Fatalf("%q", c.Entries[1].Text)
	}
}

func TestEventsDuringSyncAreBuffered(t *testing.T) {
	c, events := connected(t, nil)
	c.Receive(ev(2, proto.EventMessage, msg(proto.User, "hi")))      // also in the log
	c.Receive(ev(0, proto.EventTextDelta, proto.Delta{Text: "x"}))   // belongs to seq 3, in the log
	c.Receive(ev(3, proto.EventMessage, msg(proto.Assistant, "xy"))) // also in the log
	c.Receive(ev(0, proto.EventTextDelta, proto.Delta{Text: "ne"}))  // newer
	other := ev(1, proto.EventMessage, msg(proto.User, "elsewhere"))
	other.Event.SessionID = "s0"
	c.Receive(other)
	c.Receive(resp(events.ID, proto.EventPage{Events: []proto.Event{
		event(ev(1, proto.EventTurnStart, nil)),
		event(ev(2, proto.EventMessage, msg(proto.User, "hi"))),
		event(ev(3, proto.EventMessage, msg(proto.Assistant, "xy"))),
	}}))
	if got := texts(c); len(got) != 3 || got[2] != "assistant:ne" || c.Phase != Ready {
		t.Errorf("%v %s", got, c.Phase)
	}
}

func TestLogIsPaged(t *testing.T) {
	c, events := connected(t, nil)
	more := one(t, c.Receive(resp(events.ID, proto.EventPage{More: true, Events: []proto.Event{event(ev(1, proto.EventMessage, msg(proto.User, "a")))}})), proto.MethodEvents)
	if p := params[proto.EventsQuery](t, more); p.After != 1 || c.Phase != Syncing {
		t.Errorf("%+v %s", p, c.Phase)
	}
	c.Receive(resp(more.ID, proto.EventPage{Events: []proto.Event{event(ev(2, proto.EventMessage, msg(proto.User, "b")))}}))
	if got := texts(c); len(got) != 2 || c.Phase != Ready {
		t.Errorf("%v %s", got, c.Phase)
	}
}

func TestBufferOverflowRereads(t *testing.T) {
	c, events := connected(t, nil)
	for i := range maxBuffered + 1 {
		c.Receive(ev(int64(i+1), proto.EventMessage, msg(proto.User, "x")))
	}
	again := one(t, c.Receive(resp(events.ID, proto.EventPage{Events: []proto.Event{}})), proto.MethodEvents)
	if p := params[proto.EventsQuery](t, again); p.After != 0 {
		t.Errorf("%+v", p)
	}
}

func TestDuplicatesIgnoredGapRereads(t *testing.T) {
	c, _ := connected(t, []proto.Event{event(ev(1, proto.EventMessage, msg(proto.User, "a")))})
	if c.Receive(ev(1, proto.EventMessage, msg(proto.User, "a"))) != nil || len(c.Entries) != 1 {
		t.Error("a duplicate was applied")
	}
	again := one(t, c.Receive(ev(3, proto.EventMessage, msg(proto.User, "c"))), proto.MethodEvents)
	if p := params[proto.EventsQuery](t, again); p.After != 1 || c.Phase != Syncing {
		t.Errorf("%+v %s", p, c.Phase)
	}
	c.Receive(resp(again.ID, proto.EventPage{Events: []proto.Event{
		event(ev(2, proto.EventMessage, msg(proto.User, "b"))),
		event(ev(3, proto.EventMessage, msg(proto.User, "c"))),
	}}))
	if got := texts(c); len(got) != 3 || got[1] != "user:b" || c.Phase != Ready {
		t.Errorf("%v", got)
	}
}

func TestToolsFromLogAndLive(t *testing.T) {
	call := proto.Call("c1", "read_file", map[string]string{"path": "a.go"})
	c, _ := connected(t, []proto.Event{
		event(ev(1, proto.EventMessage, proto.Message{Role: proto.Assistant, Parts: []proto.Part{{Text: "Reading."}, {ToolCall: &call}}})),
		event(ev(2, proto.EventMessage, proto.Message{Role: proto.User, Parts: []proto.Part{{ToolResult: &proto.ToolResult{CallID: "c1", Content: "1 package a"}}}})),
	})
	if got := texts(c); len(got) != 2 || got[1] != "tool:read_file" || c.Entries[1].Detail != "a.go" || !c.Entries[1].Done || c.Entries[1].Output != "1 package a" {
		t.Fatalf("%v %+v", got, c.Entries[1])
	}
	shell := proto.Call("c2", "shell", map[string]string{"command": "go test"})
	c.Receive(ev(3, proto.EventMessage, proto.Message{Role: proto.Assistant, Parts: []proto.Part{{ToolCall: &shell}}}))
	c.Receive(ev(0, proto.EventToolStart, proto.ToolEvent{Call: shell}))
	if e := c.Entries[2]; e.Done || e.Detail != "go test" || len(c.Entries) != 3 {
		t.Errorf("%v %+v", texts(c), e)
	}
	c.Receive(ev(0, proto.EventToolEnd, proto.ToolEvent{Call: shell, Result: &proto.ToolResult{CallID: "c2", Content: "FAIL", IsError: true}}))
	c.Receive(ev(4, proto.EventMessage, proto.Message{Role: proto.User, Parts: []proto.Part{{ToolResult: &proto.ToolResult{CallID: "c2", Content: "FAIL", IsError: true}}}}))
	if e := c.Entries[2]; !e.Done || !e.Failed || len(c.Entries) != 3 {
		t.Errorf("%v %+v", texts(c), e)
	}
}

func TestApprovals(t *testing.T) {
	c, _ := connected(t, []proto.Event{
		event(ev(1, proto.EventTurnStart, nil)),
		event(ev(2, proto.EventApprovalRequest, proto.Approval{ID: "a1", Tool: "edit_file"})),
		event(ev(3, proto.EventApprovalResolved, proto.ApprovalAnswer{ApprovalID: "a1", Allow: true})),
		event(ev(4, proto.EventApprovalRequest, proto.Approval{ID: "a2", Tool: "shell"})),
	})
	if len(c.Approvals) != 1 || c.Approvals[0].ID != "a2" || !c.Busy {
		t.Fatalf("%+v", c.Approvals)
	}
	cmds, err := c.Answer("a2", true, true)
	if err != nil {
		t.Fatal(err)
	}
	if p := params[proto.ApprovalAnswer](t, cmds[0]); p.SessionID != sid || !p.Allow || !p.Always {
		t.Errorf("%+v", p)
	}
	if _, err := c.Answer("a2", true, false); err == nil {
		t.Error("answered twice")
	}
	c.Receive(errResp(cmds[0].ID, "not_found", "no approval a2 waiting"))
	if c.Answering["a2"] {
		t.Error("still answering after a failure")
	}
	cmds, _ = c.Answer("a2", false, false)
	c.Receive(resp(cmds[0].ID, nil))
	c.Receive(ev(5, proto.EventApprovalResolved, proto.ApprovalAnswer{ApprovalID: "a2"}))
	if len(c.Approvals) != 0 || c.Answering["a2"] {
		t.Errorf("%+v %v", c.Approvals, c.Answering)
	}
}

func TestQueuedPrompt(t *testing.T) {
	c, _ := connected(t, []proto.Event{event(ev(1, proto.EventTurnStart, nil))})
	cmds, err := c.Prompt("also this")
	if err != nil {
		t.Fatal(err)
	}
	if p := params[proto.Prompt](t, cmds[0]); p.Steer {
		t.Error("a prompt steers")
	}
	// The queue streams itself: the kernel says what waits.
	c.Receive(ev(0, proto.EventQueue, proto.Queue{Items: []proto.Queued{{ID: "q1", Text: "also this"}}}))
	c.Receive(resp(cmds[0].ID, proto.PromptResult{Queued: true, ID: "q1"}))
	if len(c.Queued) != 1 || c.Queued[0].ID != "q1" {
		t.Fatal(c.Queued)
	}
	cmds, _ = c.SendNow("q1")
	if p := params[proto.QueueEdit](t, cmds[0]); p.ID != "q1" || p.Action != "steer" || p.SessionID != sid {
		t.Error(p)
	}
	c.Receive(ev(0, proto.EventQueue, proto.Queue{}))
	if len(c.Queued) != 0 {
		t.Error(c.Queued)
	}
	cmds, _ = c.Steer("and this")
	if p := params[proto.Prompt](t, cmds[0]); !p.Steer {
		t.Error("Steer does not steer")
	}
	cmds, _ = c.Cancel()
	if p := params[proto.SessionRef](t, cmds[0]); p.SessionID != sid {
		t.Error(p)
	}
	c.Receive(ev(2, proto.EventTurnEnd, proto.TurnEnd{Stopped: true}))
	if _, err := c.Cancel(); err == nil || c.Entries[len(c.Entries)-1].Role != Notice {
		t.Errorf("%v %v", err, texts(c))
	}
	// What still waited stays in the queue.
	c.Receive(ev(0, proto.EventQueue, proto.Queue{Items: []proto.Queued{{ID: "q2", Text: "and this"}}}))
	if len(c.Queued) != 1 || c.Queued[0].Text != "and this" {
		t.Errorf("queued %+v", c.Queued)
	}
}

func TestDisconnectThenReceipts(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	sent, _ := c.Prompt("hi")
	c.ListModels("codex") // a read: not unknown
	c.Disconnected(nil)
	if len(c.Unknown) != 1 || c.Unknown[0].ID != sent[0].ID || c.Phase != Disconnected {
		t.Fatalf("%+v", c.Unknown)
	}
	if _, err := c.Prompt("again"); err != ErrNotReady {
		t.Error(err)
	}
	init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Instance: "i2"}), proto.MethodInitialize)
	cmds := c.Receive(resp(init.ID, nil))
	receipt := one(t, cmds, proto.MethodReceipt)
	list := one(t, cmds, proto.MethodSessionList)
	c.Receive(resp(receipt.ID, proto.Receipt{ID: sent[0].ID, Status: "unknown"}))
	if c.Unknown[0].Outcome != "unknown" {
		t.Error(c.Unknown[0])
	}
	// The session shown before comes back, even if not the newest.
	get := one(t, c.Receive(resp(list.ID, []proto.Session{sess("s2", "/w"), sess(sid, "/w")})), proto.MethodSessionGet)
	if p := params[proto.SessionRef](t, get); p.SessionID != sid || c.Instance != "i2" {
		t.Error(p)
	}
}

func TestDeletedSessionShowsAnother(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	cmds, _ := c.Delete(sid)
	list := one(t, c.Receive(resp(cmds[0].ID, nil)), proto.MethodSessionList)
	put := sess("away", "/w")
	put.Archived = true
	get := one(t, c.Receive(resp(list.ID, []proto.Session{put, sess("s0", "/w")})), proto.MethodSessionGet)
	if p := params[proto.SessionRef](t, get); p.SessionID != "s0" {
		t.Error(p, "an archived session opened by itself")
	}
	// Gone before it could be read: the list is read again.
	list = one(t, c.Receive(errResp(get.ID, "not_found", "no session s0")), proto.MethodSessionList)
	cmds = c.Receive(resp(list.ID, []proto.Session{}))
	if len(cmds) != 0 || c.Phase != Ready || c.Current != nil {
		t.Fatalf("empty list after delete should stay at Ready/nil, got cmds=%v phase=%v cur=%v", cmds, c.Phase, c.Current)
	}
}

// Deleting another session, as from the sidebar, leaves the shown one.
func TestDeleteAnotherSession(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	old := sess("old", "/w")
	old.Archived = true
	c.Sessions = append(c.Sessions, old)
	cmds, _ := c.Delete("old")
	if more := c.Receive(resp(cmds[0].ID, nil)); len(more) != 0 {
		t.Error(more)
	}
	if c.Current == nil || c.Current.ID != sid || c.Phase != Ready || slices.ContainsFunc(c.Sessions, func(x proto.Session) bool { return x.ID == "old" }) {
		t.Error(c.Phase, c.Current, c.Sessions)
	}
}

func TestSessionUpdates(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	mode := "loose"
	if _, err := c.Update(proto.SessionUpdate{Mode: &mode}); err == nil {
		t.Error("bad mode accepted")
	}
	mode = "auto"
	cmds, _ := c.Update(proto.SessionUpdate{Mode: &mode})
	if p := params[proto.SessionUpdate](t, cmds[0]); p.SessionID != sid || *p.Mode != "auto" || p.Model != nil {
		t.Errorf("%+v", p)
	}
	s := sess(sid, "/w")
	s.Mode, s.Title = "auto", "Renamed"
	c.Receive(ev(1, proto.EventSession, s))
	other := ev(1, proto.EventSession, proto.Session{ID: "s7", Title: "new elsewhere"})
	other.Event.SessionID = "s7"
	c.Receive(other)
	if c.Current.Mode != "auto" || c.Sessions[0].ID != "s7" {
		t.Errorf("%+v %+v", c.Current, c.Sessions)
	}
	for _, x := range c.Sessions {
		if x.ID == sid && x.Title != "Renamed" {
			t.Errorf("%+v", x)
		}
	}
}

func TestOnlyLatestModelsKept(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	a, _ := c.ListModels("codex")
	b, _ := c.ListModels("xai")
	c.Receive(resp(b[0].ID, []proto.Model{{ID: "grok"}}))
	c.Receive(resp(a[0].ID, []proto.Model{{ID: "gpt"}}))
	if len(c.Models) != 1 || c.Models[0].ID != "grok" {
		t.Error(c.Models)
	}
}

// A model list that fails while a new session syncs leaves the sync alone.
func TestModelsFailureDuringSync(t *testing.T) {
	c := newClient("/w", "t")
	c.Phase = Ready
	c.Current = &proto.Session{ID: "s1"}
	cmds, err := c.ListModels("chatgpt")
	if err != nil {
		t.Fatal(err)
	}
	c.Phase = Syncing
	c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmds[0].ID, Error: proto.Errorf("test", "offline")})
	if c.Phase != Syncing || c.Err != "" {
		t.Fatalf("phase %v, err %q", c.Phase, c.Err)
	}
}

// TestTurns follows each turn's start, end and usage, and which turn
// each entry is in.
func TestTurns(t *testing.T) {
	at := func(f proto.Frame, s int) proto.Event {
		e := *f.Event
		e.At = time.Date(2026, 11, 12, 15, 0, s, 0, time.UTC)
		return e
	}
	c, _ := connected(t, []proto.Event{
		at(ev(1, proto.EventTurnStart, nil), 0),
		at(ev(2, proto.EventMessage, msg(proto.User, "hi")), 0),
		at(ev(3, proto.EventMessage, msg(proto.Assistant, "hello")), 30),
		at(ev(4, proto.EventTurnEnd, proto.TurnEnd{Usage: proto.Usage{Input: 10, Output: 2}}), 38),
		at(ev(5, proto.EventTurnStart, nil), 40),
		at(ev(6, proto.EventMessage, msg(proto.User, "again")), 40),
	})
	if len(c.Turns) != 2 {
		t.Fatalf("%+v", c.Turns)
	}
	if tu := c.Turns[0]; !tu.Done || tu.Seq != 1 || tu.End.Sub(tu.Start) != 38*time.Second || tu.Usage.Input != 10 {
		t.Errorf("%+v", tu)
	}
	if tu := c.Turns[1]; tu.Done || tu.Seq != 5 {
		t.Errorf("%+v", tu)
	}
	if got := []int{c.Entries[0].Turn, c.Entries[1].Turn, c.Entries[2].Turn}; got[0] != 0 || got[1] != 0 || got[2] != 1 {
		t.Errorf("turns of entries %v", got)
	}
}

// TestThinking streams reasoning into an entry that ends when text comes,
// timed by its events, and reads it back from the log untimed.
func TestThinking(t *testing.T) {
	at := func(f proto.Frame, s int) proto.Frame {
		f.Event.At = time.Date(2026, 11, 12, 15, 0, s, 0, time.UTC)
		return f
	}
	c, _ := connected(t, []proto.Event{event(ev(1, proto.EventTurnStart, nil)), event(ev(2, proto.EventMessage, msg(proto.User, "hi")))})
	c.Receive(at(ev(0, proto.EventThinkingDelta, proto.Delta{Text: "先看"}), 0))
	c.Receive(at(ev(0, proto.EventThinkingDelta, proto.Delta{Text: "代码"}), 6))
	c.Receive(at(ev(0, proto.EventTextDelta, proto.Delta{Text: "好"}), 7))
	th := c.Entries[1]
	if th.Role != Thinking || th.Text != "先看代码" || !th.Done || th.Took != 6*time.Second {
		t.Fatalf("%+v", th)
	}
	c.Receive(ev(0, proto.EventUsage, proto.Usage{Input: 1200}))
	if c.LastInput != 1200 {
		t.Errorf("last input %d", c.LastInput)
	}
	reply := proto.Message{Role: proto.Assistant, Parts: []proto.Part{{Thinking: &proto.Thinking{Text: "先看代码。"}}, {Text: "好的"}}}
	c.Receive(ev(3, proto.EventMessage, reply))
	if len(c.Entries) != 3 || th.Text != "先看代码。" || c.Entries[2].Text != "好的" {
		t.Fatalf("%v", texts(c))
	}

	c2, _ := connected(t, []proto.Event{
		event(ev(1, proto.EventTurnStart, nil)),
		event(ev(2, proto.EventMessage, msg(proto.User, "hi"))),
		event(ev(3, proto.EventMessage, reply)),
	})
	if got := texts(c2); len(got) != 3 || got[1] != "thinking:先看代码。" || c2.Entries[1].Took != 0 {
		t.Fatalf("%v", got)
	}
}

// TestWorkspace reads the branch, keeps only the latest answer, and reads
// it again after a turn.
func TestWorkspace(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	if !c.Workspace.BranchStale {
		t.Fatal("a new session's branch is not stale")
	}
	cmds, err := c.ReadWorkspace()
	if err != nil {
		t.Fatal(err)
	}
	first := one(t, cmds, proto.MethodWorkspace)
	if p := params[proto.WorkspaceQuery](t, first); p.Cwd != "/w" {
		t.Errorf("%+v", p)
	}
	cmds, _ = c.ReadWorkspace()
	second := one(t, cmds, proto.MethodWorkspace)
	c.Receive(resp(first.ID, proto.Workspace{Branch: "old"}))
	c.Receive(resp(second.ID, proto.Workspace{Branch: "fix-add"}))
	if c.Workspace.Branch != "fix-add" || c.Workspace.BranchStale {
		t.Fatalf("%+v", c.Workspace)
	}
	c.Receive(ev(1, proto.EventTurnStart, nil))
	c.Receive(ev(2, proto.EventTurnEnd, proto.TurnEnd{}))
	if !c.Workspace.BranchStale {
		t.Fatal("a turn's end did not make the branch stale")
	}

	cmds, _ = c.Commit("fix")
	ci := one(t, cmds, proto.MethodCommit)
	if p := params[proto.Commit](t, ci); p.Cwd != "/w" || p.Message != "fix" || !c.Workspace.Committing {
		t.Fatalf("%+v %+v", p, c.Workspace)
	}
	c.Receive(resp(ci.ID, proto.Workspace{Branch: "fix-add"}))
	if c.Workspace.Committing || c.Workspace.Dirty {
		t.Fatalf("%+v", c.Workspace)
	}
	cmds, _ = c.Commit("fix")
	ci = one(t, cmds, proto.MethodCommit)
	c.Receive(proto.Frame{Type: proto.FrameResponse, ID: ci.ID, Error: proto.Errorf("internal", "git commit: nothing")})
	if !c.Workspace.BranchStale || c.Entries[len(c.Entries)-1].Text != "提交失败：git commit：nothing" {
		t.Fatalf("%+v", c.Workspace)
	}
}

func TestMarks(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	other := func(typ string, data any) {
		f := ev(0, typ, data)
		f.Event.SessionID = "s9"
		c.Receive(f)
	}
	for _, step := range []struct {
		typ  string
		data any
		want string
	}{
		{proto.EventTurnStart, proto.TurnStart{Text: "x"}, "run"},
		{proto.EventApprovalRequest, proto.Approval{ID: "a"}, "wait"},
		{proto.EventApprovalResolved, proto.ApprovalAnswer{ApprovalID: "a"}, "run"},
		{proto.EventTurnEnd, proto.TurnEnd{Error: "boom"}, "fail"},
		{proto.EventTurnEnd, proto.TurnEnd{}, "unread"},
	} {
		other(step.typ, step.data)
		if got := c.Marks["s9"]; got != step.want {
			t.Fatalf("after %s: mark %q, want %q", step.typ, got, step.want)
		}
	}
	c.Busy = true
	if _, err := c.Open("s9"); err != nil {
		t.Fatal(err)
	}
	if c.Marks["s9"] != "" || c.Marks[sid] != "run" {
		t.Fatalf("marks after opening s9: %v", c.Marks)
	}
}

// A turn goes on when the user starts a new session, and the list says so.
func TestMarksKeptByNewSession(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.Busy = true
	if _, err := c.NewSession(); err != nil {
		t.Fatal(err)
	}
	if c.Marks[sid] != "run" {
		t.Fatalf("mark %q while running, want run", c.Marks[sid])
	}
	f := ev(0, proto.EventTurnEnd, proto.TurnEnd{})
	f.Event.SessionID = sid
	c.Receive(f)
	if c.Marks[sid] != "unread" {
		t.Fatalf("mark %q after the end, want unread", c.Marks[sid])
	}
}

func TestCompaction(t *testing.T) {
	c, _ := connected(t, []proto.Event{event(ev(1, proto.EventTurnStart, nil)), event(ev(2, proto.EventCompaction, proto.Compaction{Summary: "修好了 Add"}))})
	e := c.Entries[0]
	if e.Role != Notice || e.Output != "修好了 Add" || e.CallID == "" {
		t.Fatalf("%+v", e)
	}
}

func TestImagePrompt(t *testing.T) {
	img := proto.Image{MediaType: "image/png", Data: []byte("png")}
	c, _ := connected(t, []proto.Event{event(ev(1, proto.EventTurnStart, nil)),
		event(ev(2, proto.EventMessage, proto.Message{Role: proto.User, Parts: []proto.Part{{Image: &img}}}))})
	if e := c.Entries[0]; e.Role != User || len(e.Images) != 1 || e.Text != "" {
		t.Fatalf("%+v", e)
	}
	cmds, err := c.Prompt("", img)
	if err != nil {
		t.Fatal(err)
	}
	var p proto.Prompt
	json.Unmarshal(one(t, cmds, proto.MethodPrompt).Params, &p)
	if len(p.Images) != 1 {
		t.Fatalf("%+v", p)
	}
}

func TestLoadOlder(t *testing.T) {
	c := newClient("/w", "t")
	init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Instance: "i1"}), proto.MethodInitialize)
	list := one(t, c.Receive(resp(init.ID, proto.Hello{Version: proto.Version})), proto.MethodSessionList)
	get := one(t, c.Receive(resp(list.ID, []proto.Session{sess(sid, "/w")})), proto.MethodSessionGet)
	events := one(t, c.Receive(resp(get.ID, proto.Snapshot{Session: sess(sid, "/w"), Revision: 1000})), proto.MethodEvents)
	if q := params[proto.EventsQuery](t, events); q.After != 1000-tailSize {
		t.Fatalf("%+v", q)
	}
	c.Receive(resp(events.ID, proto.EventPage{Events: []proto.Event{
		event(ev(601, proto.EventMessage, msg(proto.Assistant, "half a turn"))),
		event(ev(602, proto.EventTurnStart, nil)),
		event(ev(603, proto.EventMessage, msg(proto.User, "recent"))),
		event(ev(604, proto.EventTurnEnd, proto.TurnEnd{})),
	}}))
	if got := texts(c); len(got) != 1 || got[0] != "user:recent" || !c.Older {
		t.Fatalf("%v older=%v", got, c.Older)
	}
	cmds, _ := c.LoadOlder()
	older := one(t, cmds, proto.MethodEvents)
	if q := params[proto.EventsQuery](t, older); q.Before != 602 {
		t.Fatalf("%+v", q)
	}
	c.Receive(resp(older.ID, proto.EventPage{More: true, Events: []proto.Event{
		event(ev(500, proto.EventMessage, msg(proto.Assistant, "cut"))),
		event(ev(501, proto.EventTurnStart, nil)),
		event(ev(502, proto.EventMessage, msg(proto.User, "old"))),
		event(ev(503, proto.EventTurnEnd, proto.TurnEnd{})),
	}}))
	if got := texts(c); len(got) != 2 || got[0] != "user:old" || got[1] != "user:recent" || len(c.Turns) != 2 || !c.Older || c.Busy {
		t.Fatalf("%v turns=%d", got, len(c.Turns))
	}
	if c.Entries[1].Turn != 1 {
		t.Fatal("recent turn shifted after paging")
	}
	c.Receive(ev(605, proto.EventTurnStart, nil))
	if len(c.Turns) != 3 || !c.Busy {
		t.Fatal("live events after paging")
	}
}

func TestSearch(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	if c.Search("报") != nil || c.Hits != nil {
		t.Fatal("one character searched")
	}
	q := one(t, c.Search("报错"), proto.MethodSearch)
	c.Search("报错啊")
	c.Receive(resp(q.ID, []proto.SearchHit{{SessionID: "s0", Seq: 3, Snippet: "[报错]"}}))
	if c.Hits != nil {
		t.Fatal("a stale answer kept")
	}
}

func TestTaskSteps(t *testing.T) {
	call := proto.Call("t1", "task", map[string]any{"description": "找 Add", "prompt": "where"})
	c, _ := connected(t, []proto.Event{event(ev(1, proto.EventTurnStart, nil)),
		event(ev(2, proto.EventMessage, proto.Message{Role: proto.Assistant, Parts: []proto.Part{{ToolCall: &call}}}))})
	c.Receive(ev(0, proto.EventTaskStep, proto.TaskStep{CallID: "t1", Call: proto.Call("s1", "read_file", map[string]any{"path": "add.go"})}))
	e := c.Entries[len(c.Entries)-1]
	if e.Detail != "找 Add" || len(e.Steps) != 1 || e.Steps[0] != "read_file\tadd.go" {
		t.Fatalf("%+v", e)
	}
}

func TestTaskGraph(t *testing.T) {
	call := proto.Call("g", "run_tasks", map[string]any{"tasks": []map[string]any{
		{"id": "find", "description": "找调用方", "prompt": "p"},
		{"id": "fix", "description": "改调用方", "prompt": "p", "after": []string{"find"}},
	}})
	c, _ := connected(t, []proto.Event{event(ev(1, proto.EventTurnStart, nil)),
		event(ev(2, proto.EventMessage, proto.Message{Role: proto.Assistant, Parts: []proto.Part{{ToolCall: &call}}}))})
	c.Receive(ev(0, proto.EventTaskState, proto.TaskState{CallID: "g", Task: "find", State: "run"}))
	c.Receive(ev(0, proto.EventTaskStep, proto.TaskStep{CallID: "g", Task: "find", Call: proto.Call("s", "search", map[string]any{"pattern": "Add("})}))
	e := c.Entries[len(c.Entries)-1]
	if len(e.Tasks) != 2 || e.Tasks[0].State != "run" || e.Tasks[0].Steps[0] != "search\tAdd(" || e.Tasks[1].After[0] != "find" || e.Tasks[1].State != "" {
		t.Fatalf("%+v %+v", e.Tasks[0], e.Tasks[1])
	}
}

func TestShellCommand(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	cmds, err := c.Shell("go test ./...")
	if err != nil {
		t.Fatal(err)
	}
	if p := params[proto.ShellRun](t, cmds[0]); p.Command != "go test ./..." || p.SessionID != sid {
		t.Error(p)
	}
	c.Receive(ev(0, proto.EventShellStart, proto.ShellRun{SessionID: sid, Command: "go test ./..."}))
	if !c.Busy || len(c.Entries) != 1 || !c.Entries[0].Typed || c.Entries[0].Done {
		t.Fatalf("busy %v %+v", c.Busy, c.Entries)
	}
	c.Receive(ev(1, proto.EventShell, proto.Shell{Command: "go test ./...", Output: "ok"}))
	if e := c.Entries[0]; c.Busy || len(c.Entries) != 1 || !e.Done || e.Output != "ok" || e.Turn != -1 {
		t.Fatalf("busy %v %+v", c.Busy, c.Entries)
	}
}

func TestUnwrap(t *testing.T) {
	for in, want := range map[string]string{
		`bash -lc 'go test ./...'`:          "go test ./...",
		`/bin/zsh -c "echo \"hi\""`:         `echo \"hi\"`,
		`cd /Users/me/calc && go vet ./...`: "go vet ./...",
		`sh -c 'cd "a b" && ls'`:            "ls",
		`ls -la`:                            "ls -la",
	} {
		if got := unwrap(in); got != want {
			t.Errorf("unwrap(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPreDecodeFrameAndLoadOlderPreservesEntries(t *testing.T) {
	c := newClient("/w", "t")
	init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Instance: "i1"}), proto.MethodInitialize)
	list := one(t, c.Receive(resp(init.ID, proto.Hello{Version: proto.Version})), proto.MethodSessionList)
	get := one(t, c.Receive(resp(list.ID, []proto.Session{sess(sid, "/w")})), proto.MethodSessionGet)
	events := one(t, c.Receive(resp(get.ID, proto.Snapshot{Session: sess(sid, "/w"), Revision: 1000})), proto.MethodEvents)

	f1 := resp(events.ID, proto.EventPage{Events: []proto.Event{
		event(ev(602, proto.EventTurnStart, nil)),
		event(ev(603, proto.EventMessage, msg(proto.User, "recent"))),
		event(ev(604, proto.EventTurnEnd, proto.TurnEnd{})),
	}})
	PreDecodeFrame(&f1)
	if _, ok := f1.Decoded.(*proto.EventPage); !ok {
		t.Fatalf("PreDecodeFrame did not decode EventPage: %T", f1.Decoded)
	}
	c.Receive(f1)
	if len(c.Entries) != 1 {
		t.Fatalf("entries = %d", len(c.Entries))
	}
	origPtr := c.Entries[0]
	origKey := origPtr.Key

	cmds, _ := c.LoadOlder()
	older := one(t, cmds, proto.MethodEvents)
	f2 := resp(older.ID, proto.EventPage{More: false, Events: []proto.Event{
		event(ev(501, proto.EventTurnStart, nil)),
		event(ev(502, proto.EventMessage, msg(proto.User, "old"))),
		event(ev(503, proto.EventTurnEnd, proto.TurnEnd{})),
	}})
	PreDecodeFrame(&f2)
	c.Receive(f2)
	if len(c.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(c.Entries))
	}
	if c.Entries[1] != origPtr || c.Entries[1].Key != origKey {
		t.Fatalf("LoadOlder replaced existing entry pointer or key: %p != %p", c.Entries[1], origPtr)
	}
}

// 断线前没等到回应的操作，重连后要在对话里说明结果，每条只说一次。
func TestOutcomesAreTold(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.Receive(ev(1, proto.EventTurnStart, nil)) // Cancel needs a turn
	asked := map[string]proto.Receipt{}
	var order []string
	do := func(cmds []proto.Command, err error) func(status, reason string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		id := cmds[0].ID
		if !cmds[0].Receipt {
			t.Errorf("%s asks for no receipt", cmds[0].Method)
		}
		order = append(order, id)
		return func(status, reason string) { asked[id] = proto.Receipt{ID: id, Status: status, Error: reason} }
	}
	do(c.Prompt("already shown"))("completed", "")
	do(c.Prompt("fix the bug"))("unknown", "")
	do(c.Push())("accepted", "")
	do(c.Commit("wip"))("failed", "nothing to commit")
	do(c.SaveHooks(false, nil))("completed", "")
	do(c.Cancel())("unreadable", "")
	if _, err := c.SetDraft(sid, "half a line"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SideAsk("why?"); err != nil {
		t.Fatal(err)
	}

	c.Disconnected(nil)
	if len(c.Unknown) != len(order) {
		t.Fatalf("drafts and side questions are not among them: %+v", c.Unknown)
	}
	for i, id := range order {
		if c.Unknown[i].ID != id {
			t.Errorf("%d is %+v", i, c.Unknown[i])
		}
	}
	if c.SidePending || c.SideErr == "" {
		t.Error("the side question still waits")
	}

	init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version}), proto.MethodInitialize)
	cmds := c.Receive(resp(init.ID, nil))
	for _, cmd := range cmds {
		if cmd.Method != proto.MethodReceipt {
			continue
		}
		r := asked[params[proto.ReceiptRef](t, cmd).ID]
		if r.Status == "unreadable" {
			c.Receive(errResp(cmd.ID, "internal", "disk"))
		} else {
			c.Receive(resp(cmd.ID, r))
		}
	}
	if c.Phase == Disconnected {
		t.Fatal("an unreadable receipt ended the connection")
	}
	list := one(t, cmds, proto.MethodSessionList)
	get := one(t, c.Receive(resp(list.ID, []proto.Session{sess(sid, "/w")})), proto.MethodSessionGet)
	log := one(t, c.Receive(resp(get.ID, proto.Snapshot{Session: sess(sid, "/w")})), proto.MethodEvents)
	c.Receive(resp(log.ID, proto.EventPage{}))

	want := []string{
		locales.LostNotReceived(locales.ActionWithText(locales.ActionSend(), "fix the bug")),
		locales.LostUncertain(locales.Push()),
		locales.LostFailed(locales.Commit(), "nothing to commit"),
		locales.LostCompleted(locales.ActionSettings()),
		locales.LostUncertain(locales.Stop()),
	}
	told := func() (out []string) {
		for _, e := range c.Entries {
			if e.Role == Notice {
				out = append(out, e.Text)
			}
		}
		return out
	}
	if got := told(); !slices.Equal(got, want) {
		t.Errorf("told %q\nwant %q", got, want)
	}
	c.Receive(ev(1, proto.EventTurnStart, nil))
	if got := told(); len(got) != len(want) || len(c.Unknown) != 0 {
		t.Errorf("told again: %q %+v", got, c.Unknown)
	}
}

func TestTurnFailureHasDistinctOrigin(t *testing.T) {
	c := &Client{}
	c.event(proto.Event{Type: proto.EventTurnStart, Seq: 17})
	c.event(proto.Event{Type: proto.EventTurnEnd, Seq: 18, Data: json.RawMessage(`{"error":"test failure"}`)})
	c.notice("fail", "draft write failed")
	if len(c.Entries) != 2 || c.Entries[0].Note != "turn_fail" || c.Entries[1].Note != "fail" || c.Entries[0].Turn != c.Entries[1].Turn {
		t.Fatal(c.Entries)
	}
}

// A call cut off by the end of its turn does not go on running in the
// transcript; a result that still comes is taken.
func TestTurnEndStopsOpenCalls(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.Receive(ev(1, proto.EventTurnStart, nil))
	c.Receive(ev(2, proto.EventMessage, proto.Message{Role: "assistant", Parts: []proto.Part{{ToolCall: &proto.ToolCall{ID: "a", Name: "shell"}}}}))
	call := c.Entries[len(c.Entries)-1]
	if call.Role != Tool || call.Done {
		t.Fatalf("%+v", call)
	}
	c.Receive(ev(3, proto.EventTurnEnd, proto.TurnEnd{Stopped: true}))
	if !call.Done || !call.Stopped {
		t.Fatalf("%+v", call)
	}
	c.Receive(ev(4, proto.EventMessage, proto.Message{Role: "user", Parts: []proto.Part{{ToolResult: &proto.ToolResult{CallID: "a", Content: "ok"}}}}))
	if call.Stopped || call.Output != "ok" {
		t.Fatalf("%+v", call)
	}
}

// A new session whose first prompt waits for another one is in the list, or
// leaving it would lose sight of the prompt.
func TestQueuedPromptListsItsSession(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.Sessions = []proto.Session{{ID: "other", Empty: true}, {ID: sid, Empty: true}}
	c.Current.Empty = true
	waits := ev(0, proto.EventQueue, proto.Queue{Items: []proto.Queued{{ID: "q", Text: "hi", WaitingFor: "other"}}})
	c.Receive(waits)
	if c.Sessions[1].Empty || c.Current.Empty || !c.Sessions[0].Empty {
		t.Fatalf("%+v", c.Sessions)
	}
}

// A turn that spent what it may has done its work so far: going on is
// offered, not doing it all again.
func TestSpentTurnGoesOn(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.Receive(ev(1, proto.EventTurnStart, nil))
	c.Receive(ev(2, proto.EventAgentCompacted, nil))
	if e := c.Entries[len(c.Entries)-1]; e.Role != Notice || e.Text != locales.Compacted() || !c.ContextStale {
		t.Errorf("the agent's own compaction: %+v", e)
	}
	for i, stop := range []string{"Session cost budget reached", "Stopped: the model kept making the same tool call", "Stopped: the model kept thinking the same thing", "Stopped: the model kept reaching its output limit"} {
		c.Receive(ev(int64(3+i), proto.EventTurnEnd, proto.TurnEnd{Error: stop}))
		if e := c.Entries[len(c.Entries)-1]; e.Note != "limit" || e.Text != locales.Error(stop) {
			t.Errorf("%+v", e)
		}
	}
}
