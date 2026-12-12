package client

import (
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestOlderPageRetryAfterError(t *testing.T) {
	c := New("")
	c.Phase = Ready
	c.Current = &proto.Session{ID: "example"}
	c.Older, c.first = true, 70
	first := one(t, mustOlder(t, c), proto.MethodEvents)
	c.Receive(proto.Frame{Type: proto.FrameResponse, ID: first.ID, Error: proto.Errorf("internal", "offline")})
	if c.LoadingOlder {
		t.Fatal("failed request still marked in flight")
	}
	retry := one(t, mustOlder(t, c), proto.MethodEvents)
	if retry.ID == first.ID || string(first.Params) != string(retry.Params) {
		t.Fatal("expected a fresh request for the same page")
	}
}

func mustOlder(t *testing.T, c *Client) []proto.Command {
	t.Helper()
	cmds, err := c.LoadOlder()
	if err != nil {
		t.Fatal(err)
	}
	return cmds
}
