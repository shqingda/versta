package view

import (
	"context"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// The loop draws soon after a change, also while it waits to end an offer
// to undo, and does nothing at rest: looking at its state is no change.
func TestLoopRestsUntilSomethingChanges(t *testing.T) {
	drawn := make(chan struct{}, 100)
	s := NewStore("/tmp", nil, func(Patch) { drawn <- struct{}{} })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.loop(ctx)
	settle := func() {
		for {
			select {
			case <-drawn:
			case <-time.After(300 * time.Millisecond):
				return
			}
		}
	}
	change := func(title string) {
		s.call(func() { s.c.Sessions = []proto.Session{{ID: "a", Title: title, Cwd: "/tmp"}} })
	}
	change("one")
	settle()
	for range 5 {
		if _, ok := s.ExitStateWithin(time.Second); !ok {
			t.Fatal("no answer")
		}
	}
	dirty := make(chan bool, 1)
	s.jobs <- func() { dirty <- s.dirty; s.looked = true }
	if <-dirty {
		t.Error("looking counts as a change")
	}
	s.call(func() { s.undoArchive, s.undoUntil = "a", time.Now().Add(time.Hour) })
	settle()
	start := time.Now()
	change("two")
	select {
	case <-drawn:
		if took := time.Since(start); took > 150*time.Millisecond {
			t.Errorf("drawn after %v", took)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not drawn")
	}
	s.call(func() { s.undoUntil = time.Now() })
	time.Sleep(2 * undoCheck)
	left := make(chan string, 1)
	s.jobs <- func() { left <- s.undoArchive }
	if <-left != "" {
		t.Error("the offer to undo did not end")
	}
}
