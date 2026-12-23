package client

import (
	"github.com/shqingda/versta/proto"
	"testing"
)

func TestDraftInterrupted(t *testing.T) {
	c := New("")
	c.Phase = Ready
	cmds, _ := c.SetDraft("a", "unsaved")
	c.Disconnected(nil)
	c.Receive(resp(cmds[0].ID, nil))
	if c.draftVersions["a"] == proto.DraftRevision([]byte("unsaved")) {
		t.Fatal("unconfirmed revision retained")
	}
}
