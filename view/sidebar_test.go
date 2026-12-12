package view

import (
	"github.com/shqingda/versta/client"
	"testing"

	"github.com/shqingda/versta/proto"
)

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
