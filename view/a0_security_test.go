package view

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestA0DiscoveryNeverExecutesProtectedOrExternalCLIs(t *testing.T) {
	binDir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "invoked")
	for _, name := range []string{"claude", "agy", "codex", "grok", "pi", "opencode"} {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> \"" + marker + "\"\nexit 0\n"
		p := filepath.Join(binDir, name)
		if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", binDir)
	t.Setenv("HOME", t.TempDir())

	old := findEngine
	t.Cleanup(func() { findEngine = old })
	findEngine = lookEnginePath
	s := NewStore(t.TempDir(), nil, nil)
	// Only claude was turned on by the user; agy is found but untouched.
	s.c.Settings = &proto.Settings{
		External: []proto.ExternalAgent{
			{ID: "claude", Enabled: true},
			{ID: "codex", Enabled: false},
		},
	}
	s.scanEngines()

	if data, err := os.ReadFile(marker); err == nil {
		t.Fatalf("A0 violation: CLI discovery executed binaries:\n%s", string(data))
	}
	on := map[string]bool{}
	for _, row := range s.engineRows {
		on[row.ID] = row.Enabled
		if (row.ID == "claude" || row.ID == "agy") && !row.Protected {
			t.Fatalf("%s must be listed as protected", row.ID)
		}
	}
	if on["agy"] {
		t.Fatal("A0 violation: protected CLI agy enabled without the user turning it on")
	}
	if !on["claude"] {
		t.Fatal("claude, turned on by the user, should stay on")
	}
	// Asking for a protected agent's version never runs it.
	if p := versionablePath(s.engineRows, "claude"); p != "" {
		t.Fatalf("AgentVersion would run a protected CLI: %s", p)
	}
	if p := versionablePath(s.engineRows, "codex"); p == "" {
		t.Fatal("codex's version may be asked for")
	}
	if data, err := os.ReadFile(marker); err == nil {
		t.Fatalf("A0 violation: protected CLI executed for its version:\n%s", string(data))
	}
}

func TestA0FlushNeverAutoPollsQuota(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.out = make(chan []proto.Command, 16)
	s.c.Phase = client.Ready
	s.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Name: "OpenAI"}}
	s.c.Settings = &proto.Settings{Account: "openai"}

	s.flush()
	close(s.out)
	for cmds := range s.out {
		for _, cmd := range cmds {
			if cmd.Method == proto.MethodQuota {
				t.Fatalf("A0 violation: flush() triggered automatic quota polling: %+v", cmd)
			}
		}
	}
}

func TestA0FallbackAlwaysDisabledInSettings(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Accounts = []proto.Account{
		{ID: "openai", Provider: "openai", Name: "OpenAI"},
		{ID: "anthropic", Provider: "anthropic", Name: "Anthropic"},
	}
	s.c.Settings = &proto.Settings{Account: "openai", Fallback: true}

	wantTrue := true
	if _, err := s.updateSettings(SettingsPatch{Fallback: &wantTrue}); err != nil {
		t.Fatalf("updateSettings: %v", err)
	}
	if s.c.Settings.Fallback {
		t.Fatal("A0 violation: Settings.Fallback became true")
	}
	s.prefs.open = true
	sv := s.settingsView()
	if sv == nil {
		t.Fatal("expected settingsView")
	}
	if sv.Fallback || sv.CanFallback {
		t.Fatalf("A0 violation: fallback must be disabled in UI, got Fallback=%v CanFallback=%v", sv.Fallback, sv.CanFallback)
	}
}
