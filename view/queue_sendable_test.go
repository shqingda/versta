package view

import (
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// Send Now shows only where the kernel would take the prompt: in an idle
// session, or into a running turn of Ogma or Codex, as text.
func TestQueuedSendable(t *testing.T) {
	text, image := proto.Queued{ID: "a", Text: "x"}, proto.Queued{ID: "b", Text: "x", Images: 1}
	for _, tc := range []struct {
		engine string
		busy   bool
		q      proto.Queued
		want   bool
	}{
		{"grok", false, text, true},
		{"grok", true, text, false},
		{"pi", true, text, false},
		{"codex", true, text, true},
		{"codex", true, image, false},
		{"", true, text, true},
		{"", true, image, false},
		{"", false, image, true},
		{"", false, proto.Queued{ID: "c", WaitingFor: "other"}, false},
		{"", true, proto.Queued{ID: "d", Steer: true}, false},
	} {
		c := &client.Client{Busy: tc.busy, Current: &proto.Session{Engine: tc.engine}}
		if got := sendable(c, tc.q); got != tc.want {
			t.Errorf("%q busy=%v %+v: %v, want %v", tc.engine, tc.busy, tc.q, got, tc.want)
		}
	}
}
