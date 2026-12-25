package view

import (
	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
	"testing"
)

func TestJumpToSecondMessageInSameSession(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	c := s.c
	c.Phase = client.Ready
	c.Current = &proto.Session{ID: "s:1"}
	c.HitsFor = "test"
	c.Hits = []proto.SearchHit{{SessionID: "s:1", Seq: 3}, {SessionID: "s:1", Seq: 6}}
	c.Entries = []*client.Entry{{Key: 9, Seq: 3, Role: client.User}, {Key: 10, Seq: 6, Role: client.Assistant}}
	s.pal = palette{open: true, query: "test"}
	rows := s.paletteView().Rows
	if len(rows) < 2 || rows[0].ID == rows[1].ID {
		t.Fatal(rows)
	}
	for i := 1; i <= 2; i++ {
		if cmds, err := s.runPalette(rows[1].ID); err != nil || len(cmds) != 0 {
			t.Fatal(cmds, err)
		}
		s.followJump()
		if s.jump.target != "e10" || s.jump.request != i {
			t.Fatal(s.jump)
		}
	}
}

func TestJumpBetweenPrompts(t *testing.T) {
	s := composing(t)
	s.c.Entries = []*client.Entry{
		{Key: 1, Role: client.User, Text: "one"}, {Key: 2, Role: client.Assistant, Text: "a", Done: true},
		{Key: 3, Role: client.User, Text: "two"}, {Key: 4, Role: client.Assistant, Text: "b", Done: true},
		{Key: 5, Role: client.User, Text: "three"},
	}
	for _, x := range []struct {
		at          string
		on, forward bool
		want        string // "" for staying
	}{
		{"e4", true, false, "e3"},
		{"e3", true, false, "e1"},
		{"e3", false, false, "e3"}, // reading its reply
		{"e3", false, true, "e5"},
		{"e2", true, true, "e3"},
		{"e1", true, false, ""},
		{"e5", true, true, ""},
		{"gone", true, true, ""},
	} {
		s.jump = messageJump{}
		if _, err := s.jumpPrompt(x.at, x.on, x.forward); err != nil || s.jump.target != x.want {
			t.Errorf("%+v: %+v %v", x, s.jump, err)
		}
	}
}
