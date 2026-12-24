package ogma_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// fakeCodex writes a stand-in for `codex app-server` that logs every line it
// gets. A turn says "working" and keeps running until it is stopped; how it
// answers turn/interrupt is up to onInterrupt (shell, $id is the request id).
func fakeCodex(t *testing.T, onInterrupt string) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "rpc.log")
	bin = filepath.Join(dir, "codex")
	script := `#!/bin/sh
while IFS= read -r line; do
  printf '%s\n' "$line" >> "` + log + `"
  id=$(printf '%s' "$line" | sed -n 's/^{"id":\([0-9]*\),.*/\1/p')
  case "$line" in
    *'"method":"initialize"'*) echo '{"id":1,"result":{}}' ;;
    *'"method":"thread/start"'*|*'"method":"thread/resume"'*) echo '{"id":2,"result":{"thread":{"id":"th"},"model":"m"}}' ;;
    *'"method":"turn/start"'*)
      echo '{"id":3,"result":{"turn":{"id":"t1","items":[],"status":"inProgress"}}}'
      echo '{"method":"turn/started","params":{"threadId":"th","turn":{"id":"t1","items":[],"status":"inProgress"}}}'
      echo '{"method":"item/agentMessage/delta","params":{"threadId":"th","delta":"working"}}'
      ;;
    *'"method":"turn/steer"'*)
      echo '{"id":'$id',"result":{"turnId":"t1"}}'
      echo '{"method":"item/agentMessage/delta","params":{"threadId":"th","delta":" steered"}}'
      ;;
    *'"method":"turn/interrupt"'*) ` + onInterrupt + ` ;;
    *'"method":"review/start"'*)
      echo '{"id":3,"result":{"reviewThreadId":"th","turn":{"id":"r1","items":[],"status":"inProgress"}}}'
      echo '{"method":"item/agentMessage/delta","params":{"threadId":"th","delta":"thinking aloud"}}'
      echo '{"method":"item/completed","params":{"threadId":"th","turnId":"r1","item":{"type":"exitedReviewMode","id":"x","review":"One issue: main.go:3 ignores an error."}}}'
      echo '{"method":"turn/completed","params":{"threadId":"th","turn":{"id":"r1","items":[],"status":"completed"}}}'
      exit 0
      ;;
  esac
done
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

func codexSession(t *testing.T, bin string) (*rpcHarness, string) {
	t.Helper()
	work := t.TempDir()
	cmd, home := ogmaFixtureEnv(t)
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "versta.db"))
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: "codex", Enabled: true, Path: bin}}}, nil)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: "codex"}, &sess)
	return h, sess.ID
}

func lastTurnEnd(t *testing.T, h *rpcHarness, sid string) proto.TurnEnd {
	t.Helper()
	e, ok := h.lastEvent(sid, proto.EventTurnEnd)
	if !ok {
		t.Fatal("no turn end")
	}
	var end proto.TurnEnd
	_ = json.Unmarshal(e.Data, &end)
	return end
}

// A prompt sent while a Codex turn runs goes into that turn (turn/steer,
// naming it), and the stop button has Codex interrupt the turn
// (turn/interrupt) instead of killing its process: the turn ends stopped.
func TestCodexSteerAndInterruptTheRunningTurn(t *testing.T) {
	bin, log := fakeCodex(t, `echo '{"id":'$id',"result":{}}'
      echo '{"method":"turn/completed","params":{"threadId":"th","turn":{"id":"t1","items":[],"status":"interrupted"}}}'`)
	h, sid := codexSession(t, bin)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "start"}, nil)
	waitUntil(t, 15*time.Second, "the turn to run", func() bool {
		return strings.Contains(mustRead(t, log), `"turn/start"`) && h.countEvents(sid, proto.EventTextDelta) > 0
	})

	var res proto.PromptResult
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "also check tests", Steer: true}, &res)
	waitUntil(t, 10*time.Second, "the steer", func() bool { return strings.Contains(mustRead(t, log), `"turn/steer"`) })
	steer := lineWith(mustRead(t, log), `"turn/steer"`)
	for _, want := range []string{`"expectedTurnId":"t1"`, `"threadId":"th"`, `"text":"also check tests"`} {
		if !strings.Contains(steer, want) {
			t.Errorf("turn/steer lacks %s: %s", want, steer)
		}
	}
	waitUntil(t, 5*time.Second, "the steered prompt to leave the queue", func() bool {
		var snap proto.Snapshot
		h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &snap)
		return len(snap.Queued) == 0
	})

	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	waitUntil(t, 5*time.Second, "the turn to end", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > 0 })
	if end := lastTurnEnd(t, h, sid); !end.Stopped || end.Error != "" {
		t.Errorf("turn ended %+v, want stopped", end)
	}
	interrupt := lineWith(mustRead(t, log), `"turn/interrupt"`)
	if !strings.Contains(interrupt, `"turnId":"t1"`) || !strings.Contains(interrupt, `"threadId":"th"`) {
		t.Errorf("turn/interrupt: %q", interrupt)
	}
	// The steered text is the user's, in the session's record.
	msgs, _ := h.st.Events(t.Context(), sid, 0, 0, proto.EventMessage)
	if !strings.Contains(string(mustJSON(t, msgs)), "also check tests") {
		t.Error("the steered prompt is not on record")
	}
}

// When Codex does not answer turn/interrupt, the stop still takes effect:
// the turn's process is killed and the turn ends stopped, not hanging.
func TestCodexInterruptFallsBackToKill(t *testing.T) {
	defer ogma.SetCodexStopTimes(300*time.Millisecond, 300*time.Millisecond)()
	bin, log := fakeCodex(t, `:`)
	h, sid := codexSession(t, bin)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "start"}, nil)
	waitUntil(t, 15*time.Second, "the turn to run", func() bool { return h.countEvents(sid, proto.EventTextDelta) > 0 })
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	waitUntil(t, 5*time.Second, "the turn to end", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > 0 })
	if end := lastTurnEnd(t, h, sid); !end.Stopped {
		t.Errorf("turn ended %+v, want stopped", end)
	}
	if !strings.Contains(mustRead(t, log), `"turn/interrupt"`) {
		t.Error("Codex was not asked to interrupt first")
	}
}

// A child of the app-server holds its output open. Killing a turn that does
// not end by itself takes the child along, so the stop does not wait for it.
func TestCodexKillTakesTheChildrenAlong(t *testing.T) {
	defer ogma.SetCodexStopTimes(5*time.Second, 300*time.Millisecond)()
	// Codex accepts the interrupt once the child runs, then never ends the turn.
	bin, _ := fakeCodex(t, `sleep 20 &
      echo '{"id":'$id',"result":{}}'
      wait`)
	h, sid := codexSession(t, bin)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "start"}, nil)
	waitUntil(t, 15*time.Second, "the turn to run", func() bool { return h.countEvents(sid, proto.EventTextDelta) > 0 })
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	waitUntil(t, 10*time.Second, "the turn to end", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > 0 })
	if end := lastTurnEnd(t, h, sid); !end.Stopped {
		t.Errorf("turn ended %+v, want stopped", end)
	}
}

// /review in a Codex session runs Codex's own review of the uncommitted
// changes, inline on the session's thread, and shows the review it returns.
func TestCodexReviewUsesReviewStart(t *testing.T) {
	bin, log := fakeCodex(t, `:`)
	h, sid := codexSession(t, bin)
	answer := h.answer(sid, "/review")
	raw := mustRead(t, log)
	if strings.Contains(raw, `"turn/start"`) {
		t.Fatalf("review sent as a prompt:\n%s", raw)
	}
	start := lineWith(raw, `"review/start"`)
	for _, want := range []string{`"threadId":"th"`, `"delivery":"inline"`, `"target":{"type":"uncommittedChanges"}`} {
		if !strings.Contains(start, want) {
			t.Errorf("review/start lacks %s: %s", want, start)
		}
	}
	if answer != "One issue: main.go:3 ignores an error." {
		t.Errorf("answer %q", answer)
	}
}

func lineWith(text, s string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, s) {
			return l
		}
	}
	return ""
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
