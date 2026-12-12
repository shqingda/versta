package view

import (
	"encoding/json"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestFindInSession(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Current = &proto.Session{ID: "one"}
	s.c.Phase = client.Ready
	cmds, err := s.runCommand("find", "中")
	if err != nil || len(cmds) != 1 || s.pal.open {
		t.Fatal(err, cmds)
	}
	var q proto.SearchQuery
	if json.Unmarshal(cmds[0].Params, &q) != nil || q.SessionID != "one" || q.Query != "中" {
		t.Fatal(q)
	}
	s.find.hits = []proto.SearchHit{{Seq: 3}, {Seq: 9}}
	s.find.Count = 2
	for _, step := range []struct {
		delta int
		seq   int64
	}{{1, 3}, {-1, 9}, {1, 3}} {
		s.stepFind(step.delta)
		if s.jump.seq != step.seq {
			t.Fatal(s.jump)
		}
	}
	s.closeFind()
	if s.jump.target != "" || s.find.session != "" {
		t.Fatal("find still open")
	}
}
