package client

import (
	"encoding/json"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestNotedReceiptIsRecordedNotResent(t *testing.T) {
	c, _ := connected(t, []proto.Event{})
	c.NoteSent("missing", proto.MethodPrompt, sid)
	c.NoteSent("done", proto.MethodCommit, sid)
	c.Disconnected(nil)

	init := one(t, c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Instance: "i2"}), proto.MethodInitialize)
	cmds := c.Receive(resp(init.ID, proto.Hello{Version: proto.Version, ReceiptAck: true}))
	receipts := map[string]string{}
	for _, cmd := range cmds {
		if cmd.Method == proto.MethodPrompt || cmd.Method == proto.MethodCommit {
			t.Fatalf("resent %s", cmd.Method)
		}
		if cmd.Method != proto.MethodReceipt {
			continue
		}
		var ref proto.ReceiptRef
		if err := json.Unmarshal(cmd.Params, &ref); err != nil {
			t.Fatal(err)
		}
		receipts[ref.ID] = cmd.ID
	}
	if len(receipts) != 2 {
		t.Fatalf("asked %v", receipts)
	}
	for id, status := range map[string]string{"missing": "unknown", "done": "completed"} {
		next := c.Receive(resp(receipts[id], proto.Receipt{ID: id, Status: status}))
		for _, cmd := range next {
			if cmd.Method == proto.MethodPrompt || cmd.Method == proto.MethodCommit {
				t.Fatalf("resent %s", cmd.Method)
			}
		}
	}

	list := one(t, cmds, proto.MethodSessionList)
	get := one(t, c.Receive(resp(list.ID, []proto.Session{sess(sid, "/w")})), proto.MethodSessionGet)
	events := one(t, c.Receive(resp(get.ID, proto.Snapshot{Session: sess(sid, "/w")})), proto.MethodEvents)
	got := c.Receive(resp(events.ID, proto.EventPage{}))
	seen := map[string]string{}
	for _, cmd := range got {
		if cmd.Method == proto.MethodPrompt || cmd.Method == proto.MethodCommit {
			t.Fatalf("resent %s", cmd.Method)
		}
		if cmd.Method != proto.MethodOutcomeRecord {
			continue
		}
		var note proto.OutcomeNote
		if err := json.Unmarshal(cmd.Params, &note); err != nil {
			t.Fatal(err)
		}
		seen[note.ID] = note.Status
		if note.SessionID != sid || note.Text == "" {
			t.Fatalf("note %+v", note)
		}
	}
	if seen["missing"] != "uncertain" || seen["done"] != "completed" {
		t.Fatalf("recorded %v", seen)
	}
	for _, e := range c.Entries {
		if e.Role == Notice {
			t.Fatalf("live notice before the session log: %+v", e)
		}
	}
}
