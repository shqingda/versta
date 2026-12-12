package view

import (
	"slices"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestKeyboardNavigation(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Sessions = []proto.Session{{ID: "a", Cwd: "/a"}, {ID: "b", Cwd: "/b"}, {ID: "c", Cwd: "/a"}, {ID: "d", Cwd: "/d", State: "wait"}}
	s.c.Current = &s.c.Sessions[0]
	s.c.Marks["d"] = "wait"
	if got := s.visibleSessions(); !slices.Equal(got, []string{"d", "a", "c", "b"}) {
		t.Fatal(got)
	}
	s.pal.open = true
	s.insp.open = true
	s.shortcut("close")
	if s.pal.open || !s.insp.open {
		t.Fatal("closed wrong layer")
	}
	s.shortcut("close")
	if s.insp.open {
		t.Fatal("panel still open")
	}
	if cmds, err := s.shortcut("following"); err != nil || len(cmds) != 1 {
		t.Fatal(cmds, err)
	}
}

func TestShortcutPickers(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "a", Cwd: "/a"}
	for key, mode := range map[string]string{"findfile": "findfile", "model": "models", "effort": "effort"} {
		if _, err := s.shortcut(key); err != nil || !s.pal.open || s.pal.list != mode {
			t.Fatalf("%s: %+v %v", key, s.pal, err)
		}
	}
}
