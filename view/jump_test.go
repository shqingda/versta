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
