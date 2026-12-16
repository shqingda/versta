package client

import (
	"testing"

	"github.com/shqingda/versta/proto"
)

// The composer offers to send into a running turn only where the kernel
// does it: Ogma, and Codex through turn/steer. Other agents queue.
func TestSteerOnlyWhereTheAgentTakesIt(t *testing.T) {
	c := &Client{}
	for engine, want := range map[string]bool{"": true, "codex": true, "grok": false, "pi": false, "opencode": false, "claude": false, "acp:x": false} {
		c.Current = &proto.Session{Engine: engine}
		if got := c.Can(proto.CanSteer); got != want {
			t.Errorf("%q: Can(steer) = %v, want %v", engine, got, want)
		}
	}
}
