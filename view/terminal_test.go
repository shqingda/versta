package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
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

func TestTerminalStyle(t *testing.T) {
	d := terminalStyle(nil)
	if d.Size != 13 || d.Theme != "versta" || d.Cursor != "block" || d.Font != "Menlo" {
		t.Fatal(d)
	}
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Current = &proto.Session{ID: "a", Cwd: "/test"}
	s.c.Settings = &proto.Settings{}
	s.c.Phase = client.Ready
	s.terms.layouts = map[string]*TerminalPane{"/test": {Active: "one"}}
	style := proto.TerminalStyle{Theme: "contrast", Font: "Monaco", Cursor: "bar", Blink: true, Size: 16}
	if cmds, err := s.updateSettings(SettingsPatch{Terminal: &style}); err != nil || len(cmds) != 1 {
		t.Fatal(err, cmds)
	}
	if got := s.terminalPane(); got.Style != style || got.Active != "one" {
		t.Fatal(got)
	}
	style.Size = 999
	style.Font = "unknown"
	if got := terminalStyle(&proto.Settings{Terminal: style}); got.Size != 24 || got.Font != "Menlo" {
		t.Fatal(got)
	}
}
