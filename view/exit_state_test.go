package view

import (
	"slices"
	"testing"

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
