package view

import (
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestRewindChoices(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "s"}
	s.c.Turns = []client.Turn{{Seq: 4}, {Seq: 8}}
	s.c.Entries = []*client.Entry{{Role: client.User, Turn: 0, Text: "one"}, {Role: client.User, Turn: 1, Text: "two"}}
	if cmds, err := s.runCommand("rewind", ""); err != nil || len(cmds) > 0 || s.rewind.Seq != 8 {
		t.Fatal(err, s.rewind)
	}
	if err := s.showRewind(4); err != nil || s.rewind.Prompt != "one" {
		t.Fatal(err, s.rewind)
	}
	if s.rewindView(6) != nil {
		t.Fatal("unknown turn")
	}
	s.c.Busy = true
	if s.rewindView(4) != nil {
		t.Fatal("busy")
	}
}
