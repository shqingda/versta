package ogma_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// Codex 0.177.4 takes plan mode per turn: turn/start.collaborationMode =
// {mode:"plan", settings:{model,...}}, an experimental field that needs
// initialize.capabilities.experimentalApi. thread/start has no such field.
func TestCodexPlanModeUsesTurnCollaborationMode(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "rpc.log")
	codexBin := filepath.Join(dir, "codex")
	script := `#!/bin/sh
while IFS= read -r line; do
  printf '%s\n' "$line" >> "` + log + `"
  case "$line" in
    *'"method":"initialize"'*) echo '{"id":1,"result":{}}' ;;
    *'"method":"thread/start"'*) echo '{"id":2,"result":{"thread":{"id":"plan-thread"},"model":"gpt-6.3-astra","reasoningEffort":"medium"}}' ;;
    *'"method":"turn/start"'*)
      echo '{"id":3,"result":{"turn":{"id":"t1"}}}'
      echo '{"method":"item/plan/delta","params":{"threadId":"plan-thread","delta":"1. read code"}}'
      echo '{"method":"item/completed","params":{"threadId":"plan-thread","item":{"type":"plan","text":"1. read code"}}}'
      echo '{"method":"turn/completed","params":{"threadId":"plan-thread","turn":{"status":"completed"}}}'
      exit 0
      ;;
  esac
done
`
	if err := os.WriteFile(codexBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	cmd, home := ogmaFixtureEnv(t)
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "versta.db"))
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: "codex", Enabled: true, Path: codexBin}}}, nil)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: "codex"}, &sess)
	agent := proto.AgentPlan
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sess.ID, Agent: &agent}, nil)
	answer := h.answer(sess.ID, "plan the refactor")

	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	var initLine, startLine, turnLine string
	for _, l := range strings.Split(string(raw), "\n") {
		switch {
		case strings.Contains(l, `"method":"initialize"`):
			initLine = l
		case strings.Contains(l, `"method":"thread/start"`):
			startLine = l
		case strings.Contains(l, `"method":"turn/start"`):
			turnLine = l
		}
	}
	if !strings.Contains(initLine, `"experimentalApi":true`) {
		t.Fatalf("plan turn did not opt into experimentalApi: %s", initLine)
	}
	if strings.Contains(startLine, "collaborationMode") {
		t.Fatalf("collaborationMode sent on thread/start, which has no such field: %s", startLine)
	}
	for _, want := range []string{`"collaborationMode":{`, `"mode":"plan"`, `"model":"gpt-6.3-astra"`, `"reasoning_effort":"medium"`} {
		if !strings.Contains(turnLine, want) {
			t.Fatalf("turn/start missing %s: %s", want, turnLine)
		}
	}
	if !strings.Contains(answer, "1. read code") || strings.Count(answer, "1. read code") != 1 {
		t.Fatalf("plan text not shown exactly once: %q", answer)
	}
}

// /compact on a Codex session with a native thread compacts that thread in
// Codex (thread/resume, then thread/compact/start until thread/compacted)
// and keeps it, instead of dropping it for a cut transcript.
func TestCodexCompactUsesNativeThread(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "rpc.log")
	codexBin := filepath.Join(dir, "codex")
	script := `#!/bin/sh
while IFS= read -r line; do
  printf '%s\n' "$line" >> "` + log + `"
  id=$(printf '%s\n' "$line" | sed 's/^{"id":\([0-9]*\),.*/\1/')
  case "$line" in
    *'"method":"initialize"'*) echo '{"id":'$id',"result":{}}' ;;
    *'"method":"thread/start"'*) echo '{"id":'$id',"result":{"thread":{"id":"native-1"},"model":"m"}}' ;;
    *'"method":"thread/resume"'*) echo '{"id":'$id',"result":{"thread":{"id":"native-1"},"model":"m"}}' ;;
    *'"method":"turn/start"'*)
      echo '{"id":'$id',"result":{"turn":{"id":"t1"}}}'
      echo '{"method":"account/rateLimits/updated","params":{"rateLimits":{"planType":"plus","primary":{"usedPercent":37,"windowDurationMins":300,"resetsAt":1900000000},"secondary":{"usedPercent":12,"windowDurationMins":10080,"resetsAt":null}}}}'
      echo '{"method":"item/agentMessage/delta","params":{"threadId":"native-1","delta":"ok"}}'
      echo '{"method":"turn/completed","params":{"threadId":"native-1","turn":{"status":"completed"}}}'
      ;;
    *'"method":"thread/compact/start"'*)
      echo '{"id":'$id',"result":{}}'
      sleep 0.2
      echo '{"method":"thread/compacted","params":{"threadId":"native-1","turnId":"c1"}}'
      ;;
    *'"id":'*) echo '{"id":'$id',"error":{"message":"no such method"}}' ;;
  esac
done
`
	if err := os.WriteFile(codexBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	cmd, home := ogmaFixtureEnv(t)
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "versta.db"))
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: "codex", Enabled: true, Path: codexBin}}}, nil)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: "codex"}, &sess)
	h.answer(sess.ID, "hello")
	// The limits Codex reported during the turn reach clients, unasked.
	e, ok := h.lastEvent("", proto.EventQuota)
	var u proto.QuotaUpdate
	if !ok || json.Unmarshal(e.Data, &u) != nil || u.Account != "engine:codex" ||
		u.Quota.RemainingPct != 63 || u.Quota.Window != "5h" || u.Quota.Detail != "7d: 88%" || u.Quota.Plan == "" {
		t.Fatalf("pushed quota: %v %+v", ok, u)
	}
	if strings.Contains(mustRead(t, log), "account/rateLimits/read") {
		t.Fatal("the quota was read rather than taken from the turn")
	}
	compactions := h.countEvents(sess.ID, proto.EventCompaction)
	// TurnEnd precedes automatic title generation. Compact is rejected
	// as busy until the external turn has finished that cleanup.
	waitUntil(t, 5*time.Second, "Codex ready for compaction", func() bool {
		_, failure := h.try(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "/compact", Compact: true}, nil)
		if failure != nil && failure.Code != "busy" {
			t.Fatalf("compact failed: %v", failure)
		}
		return failure == nil
	})
	if h.countEvents(sess.ID, proto.EventCompaction) != compactions+1 {
		t.Fatal("no compaction recorded")
	}
	raw, _ := os.ReadFile(log)
	if !strings.Contains(string(raw), `"method":"thread/compact/start"`) || !strings.Contains(string(raw), `"threadId":"native-1"`) {
		t.Fatalf("native compaction not used:\n%s", raw)
	}
	x, err := h.st.GetSession(t.Context(), sess.ID)
	if err != nil || x.RemoteID != "native-1" {
		t.Fatalf("native thread dropped after compaction: %+v %v", x.RemoteID, err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
