package view

import (
	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
	"slices"
	"testing"
)

func TestHideProject(t *testing.T) {
	s := NewStore("", nil, nil)
	s.c.Phase = client.Ready
	s.c.Settings = &proto.Settings{}
	s.c.Sessions = []proto.Session{{ID: "a", Cwd: "/a"}, {ID: "b", Cwd: "/a"}}
	s.c.Marks["b"] = "wait"
	if _, err := s.hideProject("/a", true); err != nil {
		t.Fatal(err)
	}
	if rows := s.sessionRows(); len(rows) != 1 || rows[0].ID != "b" || len(s.projectRows()) != 1 {
		t.Fatal(rows)
	}
	if _, err := s.hideProject("/a", false); err != nil || len(s.sessionRows()) != 2 {
		t.Fatal(err)
	}
}

func TestArchivedLast(t *testing.T) {
	s := NewStore("", nil, nil)
	s.c.Sessions = []proto.Session{{ID: "away", Cwd: "/a", Archived: true, Pinned: true}, {ID: "a", Cwd: "/a"}, {ID: "b", Cwd: "/b"}, {ID: "busy", Cwd: "/a", Archived: true}}
	s.c.Marks["busy"] = "run"
	if got := s.visibleSessions(); !slices.Equal(got, []string{"a", "b"}) {
		t.Error("archived sessions shown unasked:", got)
	}
	s.showArchived = true
	if got := s.visibleSessions(); !slices.Equal(got, []string{"busy", "a", "b", "away"}) {
		t.Error(got)
	}
	if rows := s.sessionRows(); rows[0].Group != GroupRunning || rows[3].Group != GroupArchived {
		t.Error(rows)
	}
}

func TestProjects(t *testing.T) {
	s := NewStore("", nil, nil)
	s.c.Sessions = []proto.Session{{ID: "a", Cwd: "/one/calc"}, {ID: "tree", Cwd: "/tmp/x/calc", Worktree: true, Repo: "/one/calc"}, {ID: "site", Cwd: "/one/site"}}
	if rows := s.projectRows(); len(rows) != 2 || rows[0].Name != "calc" || rows[0].Sessions != 2 {
		t.Error("a worktree is of its project:", rows)
	}
	s.filter = "/one/calc"
	if got := s.visibleSessions(); !slices.Equal(got, []string{"a", "tree"}) {
		t.Error(got)
	}
	s.c.Sessions = append(s.c.Sessions, proto.Session{ID: "b", Cwd: "/two/calc"})
	if rows := s.projectRows(); rows[0].Name != "calc — one" || rows[1].Name != "site" || rows[2].Name != "calc — two" {
		t.Error("names that do not tell projects apart:", rows)
	}
	s.c.Sessions[3].Archived = true
	if rows := s.projectRows(); rows[0].Name != "calc" {
		t.Error("told apart from one that is not listed:", rows)
	}
}

func TestSidebarPreference(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Settings = &proto.Settings{}
	for _, step := range []struct{ cmd, other, want string }{{"flush", "float", "flush"}, {"float", "flush", ""}} {
		if _, err := s.runPalette("c:" + step.other); err == nil {
			t.Fatal("redundant command available")
		}
		if cmds, err := s.runPalette("c:" + step.cmd); err != nil || len(cmds) != 1 || s.appView().Sidebar != step.want {
			t.Fatalf("%s: %+v %v", step.cmd, cmds, err)
		}
		bad := "unknown"
		if _, err := s.updateSettings(SettingsPatch{Sidebar: &bad}); err != nil || s.c.Settings.Sidebar != step.want {
			t.Fatal("invalid preference changed sidebar")
		}
	}
}
