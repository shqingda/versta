package view

import (
	"encoding/json"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestWorktreeMenuCommands(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "active"}
	s.out = make(chan []proto.Command, 1)
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)
	v := &Versta{s: s}
	check := func(err error, method string, params any) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		want, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case batch := <-s.out:
			if len(batch) != 1 || batch[0].Method != method || !batch[0].Receipt || string(batch[0].Params) != string(want) {
				t.Fatalf("expected %s %s, got %+v", method, want, batch)
			}
		default:
			t.Fatalf("missing %s", method)
		}
	}
	for _, on := range []bool{true, false} {
		check(v.SetWorktree(on), proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: "active", Worktree: &on})
	}
	for _, a := range []struct{ action, target string }{
		{"preview", ""}, {"merge", ""}, {"abort", ""}, {"session", "file name"}, {"local", "file name"}, {"finish", ""}, {"clean", "versta/old"},
	} {
		check(v.WorktreeAction(a.action, a.target), proto.MethodWorktrees, proto.WorktreeAction{SessionID: "active", Action: a.action, Target: a.target})
	}
}
