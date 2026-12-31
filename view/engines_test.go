package view

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// The agents on this computer are not the tests' business: none is installed
// unless a test says so.
func TestMain(m *testing.M) {
	findEngine = func(string, string) (string, error) { return "", exec.ErrNotFound }
	os.Exit(m.Run())
}

// agentsFound makes only these agents' executables found.
func agentsFound(t *testing.T, bins ...string) {
	t.Helper()
	old := findEngine
	t.Cleanup(func() { findEngine = old })
	findEngine = func(id, custom string) (string, error) {
		if b := filepath.Base(or(custom, id)); slices.Contains(bins, b) {
			return "/bin/" + b, nil
		}
		return "", exec.ErrNotFound
	}
}

func TestOfflineDemoDoesNotEnableInstalledAgents(t *testing.T) {
	agentsFound(t, "codex", "pi", "claude")
	t.Setenv("OGMA_OFFLINE", "1")
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Settings = &proto.Settings{}
	if opts := s.engineOptions(); len(opts) != 1 || opts[0].ID != "" {
		t.Fatalf("offline demo selected an external agent: %v", opts)
	}
}

func TestEngineSwitchFollowsInstall(t *testing.T) {
	agentsFound(t, "codex", "pi", "claude")
	// Test normal defaults against the fake lookup even in the offline benchmark.
	t.Setenv("OGMA_OFFLINE", "")
	t.Setenv("VERSTA_DEMO", "")
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Settings = &proto.Settings{External: []proto.ExternalAgent{{ID: "pi"}, {ID: "grok", Enabled: true}}}
	s.out = make(chan []proto.Command, 9)
	go func() {
		for f := range s.jobs {
			f()
		}
	}()
	v := &Versta{s: s}
	on := func(id string) bool {
		rows := s.engines()
		return rows[slices.IndexFunc(rows, func(r EngineRow) bool { return r.ID == id })].Enabled
	}
	for id, want := range map[string]bool{
		"codex":    true,  // installed, never touched
		"pi":       false, // turned off by hand
		"grok":     false, // turned on once, gone now
		"opencode": false, // not installed
		"claude":   false, // protected: the user turns it on
	} {
		if on(id) != want {
			t.Errorf("%s: on %v", id, on(id))
		}
	}
	if opts := s.engineOptions(); len(opts) != 2 || opts[1].ID != "codex" {
		t.Errorf("to pick from: %v", opts)
	}
	if v.EnableEngine("opencode", true) == nil {
		t.Error("turned on an agent that is not installed")
	}
	// A path or arguments of its own do not turn an agent off.
	if err := s.updateExternal("codex", func(a *proto.ExternalAgent) { a.Args = []string{"-x"} }); err != nil || !on("codex") {
		t.Errorf("codex after a change: %v %v", on("codex"), err)
	}
	if err := v.EnableEngine("codex", false); err != nil || on("codex") {
		t.Errorf("codex turned off: %v %v", on("codex"), err)
	}
	// Installed again, it is as the user left it.
	agentsFound(t, "codex", "grok")
	s.scanEngines()
	if !on("grok") || on("codex") {
		t.Errorf("after an install: grok %v codex %v", on("grok"), on("codex"))
	}
}
