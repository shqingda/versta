package ogma_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// A new session takes the name Ogma gives it, not the one Ogma has for those
// without, which it tells when the page tool is handed over.
func TestOgmaNamesASession(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Mode: "full"}, &sess)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "hello there"}, nil)
	waitUntil(t, 20*time.Second, "the generated title", func() bool {
		var snap proto.Snapshot
		h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sess.ID}, &snap)
		if snap.Session.Title == "New session" {
			t.Fatal("named by the placeholder")
		}
		return snap.Session.Title == "Fixture title"
	})
}

// Ogma finds the page tool, and what the window says reaches the model.
func TestOgmaPageTool(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Title: "page", Mode: "full"}, &sess)
	const text = `page [{"action":"open","target":"a.html"}]`
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: text}, nil)
	var ask proto.PageAsk
	waitUntil(t, 20*time.Second, "the agent to use its page", func() bool {
		e, ok := h.lastEvent(sess.ID, proto.EventPageAsk)
		return ok && json.Unmarshal(e.Data, &ask) == nil
	})
	if ask.SessionID != sess.ID || ask.Cwd != work || ask.Action != "open" || ask.Target != "a.html" {
		t.Errorf("asked %+v", ask)
	}
	h.call(proto.MethodPageAnswer, proto.PageAnswer{ID: ask.ID, Text: "Shop"}, nil)
	if got := h.reply(sess.ID, text, 0); got != "Shop" {
		t.Error(got)
	}
}
