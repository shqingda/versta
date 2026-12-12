package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestTerminalTabs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("ENV", "")
	t.Setenv("HISTFILE", "/dev/null")
	path := filepath.Join(dir, "tabs.json")
	start := func() *Store {
		s := NewStore(dir, nil, nil)
		s.InitTerminals(path)
		s.c.Current = &proto.Session{Cwd: dir}
		t.Cleanup(s.CloseTerminals)
		return s
	}
	s := start()
	for _, op := range []string{"open", "open", "new"} {
		if err := s.terminalAction(op, ""); err != nil {
			t.Fatal(err)
		}
	}
	p := s.terminalPane()
	if len(p.Tabs) != 2 || !p.Ready {
		t.Fatal(p)
	}
	if err := NewService(s).TerminalInput(p.Active, "echo private-output\n"); err != nil {
		t.Fatal(err)
	}
	if s.terminalAction("confirm", p.Active) == nil {
		t.Fatal("closed without confirmation")
	}
	if err := s.terminalAction("close", p.Active); err != nil {
		t.Fatal(err)
	}
	if s.terminalPane().Confirm != p.Active {
		t.Fatal("missing confirmation")
	}
	if err := s.terminalAction("cancel", ""); err != nil {
		t.Fatal(err)
	}
	s.CloseTerminals()
	s = start()
	restored := s.terminalPane()
	if restored.Ready || restored.Active != p.Active || len(restored.Tabs) != 2 {
		t.Fatal(restored)
	}
	for _, op := range []string{"open", "close", "confirm"} {
		if err := s.terminalAction(op, p.Active); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.terminalPane().Tabs) != 1 {
		t.Fatal("wrong tab count")
	}
	if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), "private-output") {
		t.Fatal("unexpected layout", err)
	}
}
