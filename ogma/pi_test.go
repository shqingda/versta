package ogma_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// A child of Pi holds its output open. Stopping a turn takes the child along,
// so the stop does not wait for it to exit.
func TestPiStopTakesTheChildrenAlong(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "pi")
	// The text comes once the child runs; the turn then never ends by itself.
	script := `#!/bin/sh
while IFS= read -r line; do
  case "$line" in
    *'"type":"get_state"'*) echo '{"id":"1","type":"response","success":true,"data":{}}' ;;
    *'"type":"prompt"'*)
      echo '{"id":"2","type":"response","success":true}'
      sleep 20 &
      echo '{"type":"message_update","assistantMessageEvent":{"type":"text_delta","delta":"working"}}'
      wait
      ;;
  esac
done
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	cmd, home := ogmaFixtureEnv(t)
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "versta.db"))
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: "pi", Enabled: true, Path: bin}}}, nil)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: "pi"}, &sess)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "start"}, nil)
	waitUntil(t, 15*time.Second, "the turn to run", func() bool { return h.countEvents(sess.ID, proto.EventTextDelta) > 0 })
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sess.ID}, nil)
	waitUntil(t, 10*time.Second, "the turn to end", func() bool { return h.countEvents(sess.ID, proto.EventTurnEnd) > 0 })
	if end := lastTurnEnd(t, h, sess.ID); !end.Stopped || end.Error != "" {
		t.Errorf("turn ended %+v, want stopped", end)
	}
}
