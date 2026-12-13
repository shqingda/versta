package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	if len(p.Tabs) != 2 || !p.Ready || p.Tabs[1].Name != "sh 2" {
		t.Fatal(p)
	}
	sub := filepath.Join(dir, "project files")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	waitFile := func(name string) string {
		t.Helper()
		for until := time.Now().Add(3 * time.Second); time.Now().Before(until); {
			if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil && len(b) > 0 {
				return string(b)
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("missing shell result", name)
		return ""
	}
	if err := NewService(s).TerminalInput(p.Active, "cd 'project files' && echo private-output >> \"$HOME/count\"\n"); err != nil {
		t.Fatal(err)
	}
	waitFile("count")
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
	if err := s.terminalAction("open", ""); err != nil {
		t.Fatal(err)
	}
	if err := NewService(s).TerminalInput(p.Active, "pwd -P > \"$HOME/result\"\n"); err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(sub)
	if got := strings.TrimSpace(waitFile("result")); got != want {
		t.Fatalf("restored %q, want %q", got, want)
	}
	if got := waitFile("count"); got != "private-output\n" {
		t.Fatal("command replayed", got)
	}
	for _, op := range []string{"close", "confirm"} {
		if err := s.terminalAction(op, p.Active); err != nil {
			t.Fatal(err)
		}
	}
	// The one left is the first, whichever was closed.
	if err := s.terminalAction("new", ""); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"close", "confirm"} {
		if err := s.terminalAction(op, s.terminalPane().Tabs[0].ID); err != nil {
			t.Fatal(err)
		}
	}
	if tabs := s.terminalPane().Tabs; len(tabs) != 1 || tabs[0].Name != "sh 1" {
		t.Fatal(tabs)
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
