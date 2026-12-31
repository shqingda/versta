package client

import (
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestRevisionCheckValidity(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	const head, command = "abcd", "make test"
	w := &c.Workspace
	w.Head = head
	c.Plan = &proto.Plan{ID: "p", Approved: true, Steps: []proto.PlanStep{{Status: "completed"}}}
	test := func() proto.Command {
		t.Helper()
		cmds, err := c.TestRevision(head, command)
		if err != nil {
			t.Fatal(err)
		}
		return one(t, cmds, proto.MethodTestCommit)
	}
	read := func() proto.Command {
		t.Helper()
		cmds, err := c.ReadWorkspace()
		if err != nil {
			t.Fatal(err)
		}
		return one(t, cmds, proto.MethodWorkspace)
	}
	pass := proto.TestResult{Head: head, Command: command, Passed: true}
	cmd := test()
	q := params[proto.CommitTest](t, cmd)
	if q.SessionID != sid || q.PlanID != c.Plan.ID || q.Head != head || q.Command != command {
		t.Fatal(q)
	}
	c.Receive(resp(cmd.ID, pass))
	if r, stale := c.RevisionCheck(); !stale || r == nil || !r.Passed || c.CanPublishChecked(head) {
		t.Fatalf("pending git refresh: %+v stale=%v", r, stale)
	}
	check := q.Check(true)
	clean := proto.Workspace{Head: head, LastCheck: &check}
	c.Receive(resp(read().ID, clean))
	if !c.CanPublishChecked(head) {
		t.Fatal("confirmed pass unavailable")
	}
	c.Receive(errResp(read().ID, "timeout", "git timed out"))
	if r, stale := c.RevisionCheck(); !stale || r == nil || c.CanPublishChecked(head) {
		t.Fatalf("git failure treated as clean: %+v stale=%v", r, stale)
	}
	c.Receive(resp(read().ID, clean))
	for _, reply := range []any{nil, map[string]any{"head": head, "command": command},
		proto.TestResult{Head: head, Command: command, Passed: true, Unconfirmed: true, Output: "install failed"},
		proto.TestResult{Head: "other", Command: command, Passed: true},
		proto.TestResult{Head: head, Command: "other", Passed: true},
	} {
		cmd := test()
		earlier := read()
		c.Receive(resp(cmd.ID, reply))
		c.Receive(resp(earlier.ID, clean))
		if w.LastCheck != nil || w.Test == nil || w.Test.Passed || !w.Test.Unconfirmed || c.CanPublishChecked(head) {
			t.Fatalf("accepted %+v as evidence: %+v", reply, w.Test)
		}
	}
	old := test()
	c.Workspace = Workspace{Workspace: proto.Workspace{Head: head}}
	test()
	c.Receive(resp(old.ID, pass))
	if !w.Testing || w.Test != nil || w.LastCheck != nil {
		t.Fatal("late result bound to reopened session")
	}
	c.Disconnected(nil)
	if w.Testing || w.Test == nil || !w.Test.Unconfirmed || w.LastCheck != nil {
		t.Fatal("interrupted test did not end as unconfirmed")
	}
}
