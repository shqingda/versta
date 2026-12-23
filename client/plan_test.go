package client

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func TestActOnPlanExpectedBindingAndPendingLifecycle(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.Plan = &proto.Plan{
		ID:       "plan-1",
		Title:    "Strict Plan",
		Approved: true,
		Binding:  proto.PlanBinding{Digest: "digest-abc"},
	}

	// Turn-starting action (resume) attaches ExpectedBinding and keeps PlanPending
	// true after RPC ACK until EventTurnStart or EventPlanChanged arrives.
	cmds, err := c.ActOnPlan("plan-1", "resume")
	if err != nil {
		t.Fatal(err)
	}
	act := params[proto.PlanAction](t, cmds[0])
	if act.ExpectedBinding != "digest-abc" || act.Action != "resume" || !c.PlanPending {
		t.Fatalf("unexpected plan action: %+v pending=%v", act, c.PlanPending)
	}
	// Double-click while PlanPending must be rejected.
	if _, err := c.ActOnPlan("plan-1", "resume"); err != ErrNotReady {
		t.Fatalf("duplicate click allowed: %v", err)
	}
	// RPC ACK keeps PlanPending true until EventTurnStart arrives.
	c.Receive(resp(cmds[0].ID, nil))
	if !c.PlanPending {
		t.Fatal("PlanPending cleared before EventTurnStart for turn-starting action")
	}
	c.Receive(ev(1, proto.EventTurnStart, nil))
	if c.PlanPending {
		t.Fatal("PlanPending did not clear on EventTurnStart")
	}

	// Non-turn action (accept) clears PlanPending on RPC ACK and passes ExpectedBinding.
	c.Receive(ev(2, proto.EventTurnEnd, proto.TurnEnd{}))
	cmds, err = c.ActOnPlan("plan-1", "accept")
	if err != nil {
		t.Fatal(err)
	}
	act = params[proto.PlanAction](t, cmds[0])
	if act.ExpectedBinding != "digest-abc" || act.Action != "accept" {
		t.Fatalf("unexpected accept action: %+v", act)
	}
	c.Receive(resp(cmds[0].ID, nil))
	if c.PlanPending {
		t.Fatal("PlanPending did not clear on non-turn action ACK")
	}

	// Rework with note clears PlanPending on error or disconnect.
	cmds, err = c.ActOnPlanWithNote("plan-1", "rework", "fix lint")
	if err != nil {
		t.Fatal(err)
	}
	act = params[proto.PlanAction](t, cmds[0])
	if act.Note != "fix lint" || !c.PlanPending {
		t.Fatalf("unexpected rework action: %+v pending=%v", act, c.PlanPending)
	}
	c.Receive(errResp(cmds[0].ID, "conflict", "stale"))
	if c.PlanPending {
		t.Fatal("PlanPending did not clear on error")
	}

	cmds, err = c.ActOnPlan("plan-1", "approve")
	if err != nil {
		t.Fatal(err)
	}
	if !c.PlanPending {
		t.Fatal("expected PlanPending true")
	}
	c.Disconnected(nil)
	if c.PlanPending {
		t.Fatal("PlanPending did not clear on disconnect")
	}
	_ = cmds
}

func TestTurnLastActivityAndStopReason(t *testing.T) {
	t0 := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	at := func(f proto.Frame, d time.Duration) proto.Frame {
		f.Event.At = t0.Add(d)
		return f
	}
	c, _ := connected(t, []proto.Event{})
	c.Receive(at(ev(1, proto.EventTurnStart, nil), 0))
	if got := c.Turns[0].LastActivity; !got.Equal(t0) {
		t.Fatalf("initial LastActivity = %v, want %v", got, t0)
	}
	c.Receive(at(ev(0, proto.EventTextDelta, proto.Delta{Text: "hi"}), 15*time.Second))
	if got := c.Turns[0].LastActivity; !got.Equal(t0.Add(15 * time.Second)) {
		t.Fatalf("delta LastActivity = %v", got)
	}
	call := proto.Call("c1", "shell", map[string]string{"command": "go test"})
	c.Receive(at(ev(0, proto.EventToolStart, proto.ToolEvent{Call: call}), 45*time.Second))
	if got := c.Turns[0].LastActivity; !got.Equal(t0.Add(45 * time.Second)) {
		t.Fatalf("tool LastActivity = %v", got)
	}
	c.Receive(at(ev(2, proto.EventTurnEnd, proto.TurnEnd{StopReason: "max_tokens"}), 60*time.Second))
	if got := c.Turns[0]; !got.Done || got.StopReason != "max_tokens" || !got.LastActivity.Equal(t0.Add(60*time.Second)) {
		t.Fatalf("TurnEnd state = %+v", got)
	}
}

func TestSnapshotReconcilesOrphanOpenTurnAndRunningTrimmedTurn(t *testing.T) {
	t0 := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	evAt := func(seq int64, typ string, data any, d time.Duration) proto.Event {
		b, _ := json.Marshal(data)
		return proto.Event{SessionID: sid, Seq: seq, Type: typ, Data: b, At: t0.Add(d)}
	}

	// Case 1: Log has an unclosed turn.start while Snapshot.Running == false.
	c := newClient("/w", "t")
	init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version}), proto.MethodInitialize)
	list := one(t, c.Receive(resp(init.ID, proto.Hello{Version: proto.Version})), proto.MethodSessionList)
	get := one(t, c.Receive(resp(list.ID, []proto.Session{sess(sid, "/w")})), proto.MethodSessionGet)
	evCmd := one(t, c.Receive(resp(get.ID, proto.Snapshot{
		Session:  sess(sid, "/w"),
		Revision: 2,
		Running:  false,
	})), proto.MethodEvents)
	c.Receive(resp(evCmd.ID, proto.EventPage{Events: []proto.Event{
		evAt(1, proto.EventTurnStart, nil, 0),
		evAt(2, proto.EventMessage, msg(proto.User, "hello"), 1*time.Second),
	}}))
	if c.Busy {
		t.Fatal("orphan open turn left client Busy=true")
	}
	if len(c.Turns) != 1 || c.Turns[0].Done || !c.Turns[0].MissingEnd {
		t.Fatalf("expected MissingEnd=true on orphan open turn, got %+v", c.Turns)
	}

	// Case 2: Snapshot.Running == true when turn.start was trimmed out of loaded tail.
	c2 := newClient("/w", "t")
	init2 := one(t, c2.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version}), proto.MethodInitialize)
	list2 := one(t, c2.Receive(resp(init2.ID, proto.Hello{Version: proto.Version})), proto.MethodSessionList)
	get2 := one(t, c2.Receive(resp(list2.ID, []proto.Session{sess(sid, "/w")})), proto.MethodSessionGet)
	evCmd2 := one(t, c2.Receive(resp(get2.ID, proto.Snapshot{
		Session:        sess(sid, "/w"),
		Revision:       10,
		Running:        true,
		LastActivityAt: t0.Add(30 * time.Second),
	})), proto.MethodEvents)
	c2.Receive(resp(evCmd2.ID, proto.EventPage{Events: []proto.Event{}}))
	if !c2.Busy || len(c2.Turns) != 1 || c2.Turns[0].Done || !c2.Turns[0].LastActivity.Equal(t0.Add(30*time.Second)) {
		t.Fatalf("expected synthetic running turn with LastActivity, got busy=%v turns=%+v", c2.Busy, c2.Turns)
	}

	// Case 3: Gap-triggered catchUp during a live turn after an idle initial bind
	// must NOT mistakenly mark the live turn MissingEnd.
	c3, _ := connected(t, []proto.Event{})
	c3.Receive(ev(1, proto.EventTurnStart, nil))
	if !c3.Busy {
		t.Fatal("expected live turn to be Busy")
	}
	// Simulate gap (seq 3 arrives when cursor is 1).
	catchUpCmd := one(t, c3.Receive(ev(3, proto.EventMessage, msg(proto.Assistant, "working"))), proto.MethodEvents)
	c3.Receive(resp(catchUpCmd.ID, proto.EventPage{Events: []proto.Event{
		evAt(2, proto.EventMessage, msg(proto.User, "go"), 2*time.Second),
		evAt(3, proto.EventMessage, msg(proto.Assistant, "working"), 3*time.Second),
	}}))
	if !c3.Busy || c3.Turns[0].MissingEnd {
		t.Fatalf("gap catchUp corrupted live running turn: busy=%v turn=%+v", c3.Busy, c3.Turns[0])
	}
}

func TestPlanCommandsAndStop(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.Plan = &proto.Plan{ID: "p1", Approved: true, Binding: proto.PlanBinding{Digest: "d"}}
	if _, err := c.StopPlanWork("p1"); err == nil {
		t.Fatal("stopped nothing")
	}
	cmds, err := c.ConfirmPlanCommands("p1", "verify", nil)
	if err != nil {
		t.Fatal(err)
	}
	// None confirmed is not the same as leaving them as they are.
	if act := params[proto.PlanAction](t, cmds[0]); act.Commands == nil || len(act.Commands) != 0 || act.ExpectedBinding != "d" {
		t.Fatalf("%+v", act)
	}
	if _, err := c.ExpectPlanFailure("p1", "c1"); err != ErrNotReady {
		t.Fatal("acted twice at once")
	}
	c.Plan.Acceptance.Running = "verify"
	if cmds, err := c.StopPlanWork("p1"); err != nil || cmds[0].Method != proto.MethodCancel {
		t.Fatalf("%+v, %v", cmds, err)
	}
}
