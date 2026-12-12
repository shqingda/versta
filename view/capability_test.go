package view

import (
	"slices"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// The entries of what a kernel cannot do are left out, and nothing else.
func TestMissingCapabilities(t *testing.T) {
	names := func(can []proto.Capability) (slash, palette []string) {
		s := NewStore(t.TempDir(), nil, nil)
		s.c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Capabilities: can})
		s.c.Current = &proto.Session{ID: "s"}
		s.c.Entries = []*client.Entry{{Role: client.User, Text: "hi"}}
		s.c.Changes.Turns = []proto.ChangeTurn{{TurnSeq: 1, Files: []proto.ChangeFile{{Path: "/a"}}}}
		for _, cmd := range s.commands() {
			slash = append(slash, cmd.Name)
		}
		for _, cmd := range paletteCommands {
			if cmd.when == nil || cmd.when(s) {
				palette = append(palette, cmd.id)
			}
		}
		return slash, palette
	}
	slash, palette := names(proto.AllCapabilities())
	gone := func(all, left []string) (out []string) {
		for _, n := range all {
			if !slices.Contains(left, n) {
				out = append(out, n)
			}
		}
		return out
	}
	noSlash, noPalette := names(nil)
	if got := gone(slash, noSlash); !slices.Equal(got, []string{"compact", "fork", "btw", "undo", "retitle"}) {
		t.Errorf("hidden / commands: %q", got)
	}
	if got := gone(palette, noPalette); !slices.Equal(got, []string{"fork", "retitle"}) {
		t.Errorf("hidden palette commands: %q", got)
	}
}

// The Go kernel can do everything, so the page hides nothing of it.
func TestGoKernelLacksNothing(t *testing.T) {
	h := start(t, t.TempDir(), nil)
	v := h.until("ready", func(v View) bool { return v.App.Connection == ConnReady })
	if len(v.App.Missing) != 0 {
		t.Fatalf("missing %q", v.App.Missing)
	}
}
