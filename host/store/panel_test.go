package store

import (
	"context"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestPanelStateFollowsTheReply(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.CreateSession(ctx, Session{ID: "s1", Cwd: "/work"}); err != nil {
		t.Fatal(err)
	}
	event, err := s.Append(ctx, "s1", "reply", "test")
	if err != nil {
		t.Fatal(err)
	}
	p := proto.PanelState{SessionID: "s1", Seq: event.Seq, Key: "00112233445566778899aabbccddeeff"}
	save := func(raw string) {
		t.Helper()
		write := p
		write.State = &raw
		if _, err := s.PanelState(ctx, write); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string) {
		t.Helper()
		if got, err := s.PanelState(ctx, p); err != nil || got != want {
			t.Fatalf("got %q, %v, want %q", got, err, want)
		}
	}
	save(`{"left":4}`)
	check(`{"left":4}`)
	p.Key = "112233445566778899aabbccddeeff00"
	check("")
	save(`{"left":0}`)
	save("")
	check("")
	save(`{"left":2}`)
	if err := s.DeleteSession(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	check("")
}
