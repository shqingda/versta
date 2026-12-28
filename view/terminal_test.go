package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/host/terminal"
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
	if err := NewService(s).TerminalInput(p.Active, "sleep 30\n"); err != nil {
		t.Fatal(err)
	}
	sh, _ := s.terms.live.Load(p.Active)
	for until := time.Now().Add(3 * time.Second); !sh.(*terminal.Shell).Busy() && time.Now().Before(until); {
		time.Sleep(10 * time.Millisecond)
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
	// With nothing running there is nothing to ask.
	idle := func(id string) {
		t.Helper()
		sh, ok := s.terms.live.Load(id)
		for until := time.Now().Add(3 * time.Second); ok && sh.(*terminal.Shell).Busy() && time.Now().Before(until); {
			time.Sleep(10 * time.Millisecond)
		}
		if err := s.terminalAction("close", id); err != nil || s.terminalPane().Confirm != "" {
			t.Fatal(err, "asked before closing an idle shell")
		}
	}
	idle(p.Active)
	// The one left is the first, whichever was closed.
	if err := s.terminalAction("new", ""); err != nil {
		t.Fatal(err)
	}
	idle(s.terminalPane().Tabs[0].ID)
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
	s.terms.layouts = map[string]*TerminalPane{"a": {Active: "one"}}
	style := proto.TerminalStyle{Theme: "contrast", Font: "PingFang SC", Cursor: "bar", Blink: true, Size: 16, LineHeight: 135, Scrollback: 20000, OptionMeta: true}
	if cmds, err := s.updateSettings(SettingsPatch{Terminal: &style}); err != nil || len(cmds) != 1 {
		t.Fatal(err, cmds)
	}
	if got := s.terminalPane(); got.Style != style || got.Active != "one" {
		t.Fatal(got)
	}
	style.Size = 999
	style.Font = `x", y`
	style.Theme = "unknown"
	if got := terminalStyle(&proto.Settings{Terminal: style}); got.Size != 24 || got.Font != "Menlo" || got.Theme != "versta" {
		t.Fatal(got)
	}
}

// endedShell tells when it is closed.
type endedShell struct {
	fakeShell
	ended *int
}

func (f *endedShell) Close() { *f.ended++ }

// A terminal is the session's it was opened in, not its folder's.
func TestTerminalOfSession(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tabs.json")
	old := `{"` + dir + `":{"tabs":[{"id":"4"}],"active":"4"},"/gone":{"tabs":[{"id":"5"}],"active":"5"}}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	var keys []string
	ended := 0
	open := func() *Store {
		s := NewStore(dir, nil, nil)
		s.UseBackgroundShells(func(key, _, _ string) (Shell, error) {
			keys = append(keys, key)
			return &endedShell{ended: &ended}, nil
		})
		s.InitTerminals(path)
		s.c.Phase = client.Ready
		s.c.Sessions = []proto.Session{
			{ID: "new", Cwd: dir, Empty: true, Updated: time.Unix(3, 0)},
			{ID: "last", Cwd: dir, Updated: time.Unix(2, 0)},
			{ID: "first", Cwd: dir, Updated: time.Unix(1, 0)},
		}
		s.c.Current = &s.c.Sessions[0]
		s.sweepTerminals()
		return s
	}
	tabs := func(s *Store, i int) int {
		s.c.Current = &s.c.Sessions[i]
		return len(s.terminalPane().Tabs)
	}
	// What a folder had goes to the session last at work there, once.
	s := open()
	if a, b, c := tabs(s, 0), tabs(s, 1), tabs(s, 2); a != 0 || b != 1 || c != 0 {
		t.Fatal(a, b, c)
	}
	s = open()
	if a, b, c := tabs(s, 0), tabs(s, 1), tabs(s, 2); a != 0 || b != 1 || c != 0 {
		t.Fatal("after a restart", a, b, c)
	}
	// Its shell is found by the key it began with.
	s.c.Current = &s.c.Sessions[1]
	if err := s.terminalAction("open", ""); err != nil {
		t.Fatal(err)
	}
	s.c.Current = &s.c.Sessions[0]
	if err := s.terminalAction("new", ""); err != nil {
		t.Fatal(err)
	}
	if strings.Join(keys, " ") != dir+"#4 new#5" {
		t.Fatal(keys)
	}
	// Another folder or agent for a new session keeps them.
	s.sessionGone("new", true)
	s.c.Sessions = append([]proto.Session{{ID: "newer", Cwd: "/b"}}, s.c.Sessions[1:]...)
	s.c.Current = &s.c.Sessions[0]
	s.sweepTerminals()
	if tabs(s, 0) != 1 || ended != 0 {
		t.Fatal("lost with the session replaced")
	}
	// They end with a session deleted, not before.
	s.sessionGone("last", false)
	s.sweepTerminals()
	if ended != 0 {
		t.Fatal("ended before the session was deleted")
	}
	s.c.Sessions = append(s.c.Sessions[:1:1], s.c.Sessions[2:]...)
	s.sweepTerminals()
	if ended != 1 || len(s.terms.layouts) != 1 || len(s.TerminalKeys()) != 1 {
		t.Fatal(ended, s.terms.layouts, s.TerminalKeys())
	}
}
