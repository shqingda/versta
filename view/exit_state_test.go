package view

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// proto.Session.State is "run" or "wait"; an earlier version compared it with
// "running" and "requires_approval" and so never saw a waiting session.
func TestExitStateReadsSessionStates(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	if e := s.exitState(); e.Blocked() {
		t.Fatalf("idle store blocks quit: %+v", e)
	}
	s.c.Sessions = []proto.Session{{ID: "a", State: "run"}, {ID: "b", State: "wait"}, {ID: "c"}, {ID: "d", State: "run"}, {ID: "e", State: "wait"}}
	for _, x := range s.c.Sessions {
		s.c.Marks[x.ID] = x.State
	}
	s.c.Automations = &proto.AutomationList{Items: []proto.Automation{{Enabled: true}, {Enabled: false}}}
	e := s.exitState()
	if e.Running != 2 || !slices.Equal(e.RunningIDs, []string{"a", "d"}) || e.Waiting != 2 || e.WaitingID != "b" || e.Automations != 1 || !e.Blocked() {
		t.Fatalf("%+v", e)
	}
}

func TestExitStateBusyWithoutListedSession(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Busy = true
	if e := s.exitState(); e.Running != 1 || !e.Blocked() {
		t.Fatalf("%+v", e)
	}
}

// Before the view loop runs (or while it is stuck), asking what quitting
// would interrupt returns in bounded time, as unknown, which counts as
// blocked; it never hangs the main thread that asked.
func TestExitStateDoesNotWaitForAStoppedLoop(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	start := time.Now()
	if _, ok := s.ExitStateWithin(50 * time.Millisecond); ok {
		t.Fatal("answered without a loop")
	}
	e := s.ExitState()
	if !e.Unknown || !e.Blocked() {
		t.Fatalf("%+v", e)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("waited %v", d)
	}
}

func TestTrayUsesLiveStatesAndTargetsBackgroundSession(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	c := s.c
	c.Phase = client.Ready
	c.Sessions = []proto.Session{{ID: "open"}, {ID: "background"}, {ID: "done", State: "run"}}
	c.Current = &c.Sessions[0]
	c.Busy = true
	c.Approvals = []proto.Approval{{ID: "ask"}}
	c.Marks["background"] = "run"
	c.Marks["done"] = "unread"
	e := s.exitState()
	if e.WaitingID != "open" || e.Waiting != 1 || e.Running != 1 || !slices.Equal(e.RunningIDs, []string{"background"}) {
		t.Fatalf("%+v", e)
	}
	cmds, err := c.CancelRunning("background")
	var ref proto.SessionRef
	if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodCancel || json.Unmarshal(cmds[0].Params, &ref) != nil || ref.SessionID != "background" || c.Current.ID != "open" {
		t.Fatalf("%+v %v", cmds, err)
	}
	c.Marks["background"] = "wait"
	for _, id := range []string{"open", "background", "done"} {
		if cmds, err := c.CancelRunning(id); err != nil || len(cmds) != 0 {
			t.Fatalf("stale stop %s: %+v %v", id, cmds, err)
		}
	}
	if e := s.exitState(); e.Running != 0 || e.Waiting != 2 {
		t.Fatalf("%+v", e)
	}
}
