package view

import (
	"context"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/shqingda/versta/proto"
)

type fakeShell struct {
	mu     sync.Mutex
	closed bool
	busy   bool
}

func (f *fakeShell) ReadSized(o int64) (string, int64, bool, int) { return "", o, false, 80 }
func (f *fakeShell) Write(string) error                           { return nil }
func (f *fakeShell) Resize(int, int) error                        { return nil }
func (f *fakeShell) Busy() bool                                   { f.mu.Lock(); defer f.mu.Unlock(); return f.busy }
func (f *fakeShell) Directory(context.Context) string             { return "" }
func (f *fakeShell) Close()                                       { f.mu.Lock(); f.closed = true; f.mu.Unlock() }

// In background mode the tabs' shells belong to the background: closing the
// window leaves them running (a reopened window attaches by the same key),
// and only shells parked for ⌘Z, which no tab will find again, end.
func TestBackgroundShellsOutliveWindow(t *testing.T) {
	dir := t.TempDir()
	var keys []string
	shells := map[string]*fakeShell{}
	s := NewStore(dir, nil, nil)
	s.UseBackgroundShells(func(key, _, _ string) (Shell, error) {
		keys = append(keys, key)
		if shells[key] == nil {
			shells[key] = &fakeShell{}
		}
		return shells[key], nil
	})
	s.InitTerminals(filepath.Join(dir, "tabs.json"))
	s.c.Current = &proto.Session{Cwd: dir}
	for _, op := range []string{"open", "new", "new"} {
		if err := s.terminalAction(op, ""); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(keys, []string{dir + "#1", dir + "#2", dir + "#3"}) {
		t.Fatalf("keys %v", keys)
	}
	// Close tab 3 at its prompt: parked for ⌘Z.
	if err := s.terminalAction("close", "3"); err != nil {
		t.Fatal(err)
	}
	s.CloseTerminals()
	if shells[dir+"#1"].closed || shells[dir+"#2"].closed {
		t.Fatal("closing the window ended a background shell")
	}
	if !shells[dir+"#3"].closed {
		t.Fatal("a parked shell no tab can reach survived the window")
	}

	// The next window gets the same keys back, and asks to keep exactly them.
	s2 := NewStore(dir, nil, nil)
	s2.UseBackgroundShells(func(key, _, _ string) (Shell, error) { return shells[key], nil })
	s2.InitTerminals(filepath.Join(dir, "tabs.json"))
	got := s2.TerminalKeys()
	slices.Sort(got)
	if !slices.Equal(got, []string{dir + "#1", dir + "#2"}) {
		t.Fatalf("keys to retain %v", got)
	}
}
