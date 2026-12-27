package view

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// serve runs what a service asks of the store.
func serve(t *testing.T, s *Store) *Versta {
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	go func() {
		for {
			select {
			case fn := <-s.jobs:
				fn()
			case <-done:
				return
			}
		}
	}()
	return NewService(s)
}

func TestOverview(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cwd := t.TempDir()
	file := filepath.Join(cwd, "AGENTS.md")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(cwd, nil, func(Patch) {})
	cur := proto.Session{ID: "s", Cwd: cwd}
	s.c.Current = &cur
	session := &ChangeSummary{Files: 1, Added: 2}

	v := s.overview(cur, session)
	if v.Changes != session || v.Scope != ScopeSession {
		t.Fatalf("outside git: %+v", v)
	}
	if len(v.Instructions) != 1 || v.Instructions[0] != (InstructionRow{Path: file, Name: "AGENTS.md"}) {
		t.Fatalf("instructions %+v", v.Instructions)
	}

	s.c.Workspace.Branch = "main"
	if v = s.overview(cur, session); v.Changes != nil || v.Scope != ScopeUncommitted {
		t.Fatalf("clean folder: %+v", v)
	}
	s.c.Workspace.Files, s.c.Workspace.Added = []proto.ChangeFile{{Path: "a"}, {Path: "b"}}, 7
	if v = s.overview(cur, session); v.Changes == nil || *v.Changes != (ChangeSummary{Files: 2, Added: 7}) {
		t.Fatalf("changes %+v", v.Changes)
	}

	s.c.MCP, s.c.MCPFor = &proto.MCPList{Servers: []proto.MCPServer{{Name: "x", State: "fail", Error: "no"}}}, cwd
	if v = s.overview(cur, nil); len(v.MCP) != 1 || !v.MCP[0].Failed {
		t.Fatalf("servers %+v", v.MCP)
	}
	cur.Engine = "codex" // reads its own servers
	if v = s.overview(cur, nil); v.MCP == nil || len(v.MCP) != 0 {
		t.Fatalf("servers of another agent %+v", v.MCP)
	}
	if err := serve(t, s).OpenInstructions("/etc/hosts"); err == nil {
		t.Fatal("opened a file that is no instruction")
	}
}

func TestSettingsClose(t *testing.T) {
	s := NewStore(t.TempDir(), nil, func(Patch) {})
	s.c.Phase = client.Ready
	v := serve(t, s)
	for _, closing := range []func() error{v.CloseSettings, func() error { return v.ShowPalette(true) }} {
		s.prefs.open = true
		if err := closing(); err != nil || s.prefs.open {
			t.Fatalf("settings stay open: %v", err)
		}
	}
}
