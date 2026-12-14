package ogma_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestExternalSessionUpdateAndModelDiscovery(t *testing.T) {
	dir := t.TempDir()
	// Fake grok binary that responds to `models`.
	grokBin := filepath.Join(dir, "grok")
	grokScript := `#!/bin/sh
if [ "$1" = "usage" ]; then
  cat <<'EOF'
Plan: Premium
Weekly limit: 1%
Next reset: December 19, 14:11
EOF
  exit 0
fi
if [ "$1" = "models" ]; then
  cat <<'EOF'
You are logged in with cursor.com.

Default model: grok-4.7

Available models:
  - default
  * grok-4.7 (default)
  - grok-4.6
  - composer-2.5
EOF
  exit 0
fi
exit 1
`
	if err := os.WriteFile(grokBin, []byte(grokScript), 0o755); err != nil {
		t.Fatal(err)
	}

	// Fake codex binary that responds to `app-server` initialize + model/list.
	codexBin := filepath.Join(dir, "codex")
	codexScript := `#!/bin/sh
while IFS= read -r line; do
  case "$line" in
    *'"method":"initialize"'*)
      echo '{"id":1,"result":{"userAgent":"test"}}'
      ;;
    *'"method":"model/list"'*)
      echo '{"id":2,"result":{"data":[{"id":"gpt-6.3-astra","displayName":"GPT-6.3-Astra","isDefault":true,"hidden":false,"inputModalities":["text","image"],"supportedReasoningEfforts":[{"reasoningEffort":"low"},{"reasoningEffort":"high"}]},{"id":"hidden-1","displayName":"Hidden","hidden":true}]}}'
      exit 0
      ;;
    *'"method":"account/rateLimits/read"'*)
      echo '{"id":2,"result":{"rateLimits":{"planType":"plus","primary":{"usedPercent":2,"windowDurationMins":300,"resetsAt":1797266414},"secondary":{"usedPercent":66,"windowDurationMins":10080,"resetsAt":1797688847}}}}'
      exit 0
      ;;
    *'"method":"thread/resume"'*)
      echo '{"id":2,"error":{"message":"no rollout found for thread id stale-thread"}}'
      ;;
    *'"method":"thread/start"'*)
      echo '{"id":2,"result":{"thread":{"id":"fresh-thread"}}}'
      ;;
    *'"method":"turn/start"'*)
      echo '{"id":3,"result":{"turn":{"id":"t1"}}}'
      echo '{"method":"item/agentMessage/delta","params":{"threadId":"fresh-thread","delta":"recovered ok"}}'
      echo '{"method":"turn/completed","params":{"threadId":"fresh-thread","turn":{"status":"completed"}}}'
      exit 0
      ;;
  esac
done
`
	if err := os.WriteFile(codexBin, []byte(codexScript), 0o755); err != nil {
		t.Fatal(err)
	}

	work := t.TempDir()
	cmd, home := ogmaFixtureEnv(t)
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "versta.db"))
	h.call(proto.MethodSetSettings, proto.Settings{
		External: []proto.ExternalAgent{
			{ID: "grok", Enabled: true, Path: grokBin},
			{ID: "codex", Enabled: true, Path: codexBin},
		},
	}, nil)

	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: "grok"}, &sess)
	if sess.Engine != "grok" {
		t.Fatalf("expected grok engine, got %+v", sess)
	}

	// Verify session.update allows Model/Effort/Mode/Agent on external sessions without error.
	mod, eff, mode, agent := "grok-4.7", "high", "auto", proto.AgentGoal
	var updated proto.Session
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{
		SessionID: sess.ID,
		Model:     &mod,
		Effort:    &eff,
		Mode:      &mode,
		Agent:     &agent,
	}, &updated)
	if updated.Model != "grok-4.7" || updated.Effort != "high" || updated.Mode != "auto" || updated.Agent != proto.AgentGoal {
		t.Fatalf("external session update did not persist: %+v", updated)
	}

	// Verify MethodModels with engine:grok & engine:codex returns live discovered models.
	var grokModels []proto.Model
	h.call(proto.MethodModels, proto.ModelsQuery{Account: "engine:grok"}, &grokModels)
	if len(grokModels) != 3 || grokModels[0].ID != "grok-4.7" || !grokModels[0].Default || grokModels[2].ID != "composer-2.5" {
		t.Fatalf("MethodModels(engine:grok) returned %+v", grokModels)
	}

	var codexModels []proto.Model
	h.call(proto.MethodModels, proto.ModelsQuery{Account: "engine:codex"}, &codexModels)
	if len(codexModels) != 1 || codexModels[0].ID != "gpt-6.3-astra" || codexModels[0].Name != "GPT-6.3-Astra" || !codexModels[0].Reasoning || !codexModels[0].Images {
		t.Fatalf("MethodModels(engine:codex) returned %+v", codexModels)
	}

	// Verify live quota for external grok and codex engines.
	var gq proto.AccountQuota
	h.call(proto.MethodQuota, proto.AccountRef{Account: "engine:grok"}, &gq)
	if gq.Status != "" || gq.Plan != "Premium" || gq.RemainingPct != 99 || gq.Window != "7d" || gq.Detail != "Next reset: December 19, 14:11" {
		t.Fatalf("unexpected grok quota: %+v", gq)
	}
	var cq proto.AccountQuota
	h.call(proto.MethodQuota, proto.AccountRef{Account: "engine:codex"}, &cq)
	if cq.Status != "" || cq.Plan != "Plus" || cq.RemainingPct != 98 || cq.Window != "5h" || cq.Detail != "7d: 34%" {
		t.Fatalf("unexpected codex quota: %+v", cq)
	}

	// Verify external session supports context usage, fork, compact, and rewind without "requires Ogma".
	var cu proto.ContextUsage
	h.call(proto.MethodContextUsage, proto.SessionRef{SessionID: sess.ID}, &cu)
	if cu.Window <= 0 {
		t.Fatalf("expected non-zero external context window, got %+v", cu)
	}
	var forked proto.Session
	h.call(proto.MethodSessionFork, proto.SessionRef{SessionID: sess.ID}, &forked)
	if forked.Engine != "grok" || forked.ParentID != sess.ID {
		t.Fatalf("unexpected forked external session: %+v", forked)
	}

	// Verify Codex recovers when thread/resume returns "no rollout found" on a
	// second turn, and rewind with TurnSeq=0 rewinds the latest turn cleanly.
	var codexSess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: "codex"}, &codexSess)
	h.turn(codexSess.ID, "first turn")
	// Untitled external session should be auto-titled after the first completed turn.
	var list []proto.Session
	h.call(proto.MethodSessionList, nil, &list)
	var titled string
	for _, item := range list {
		if item.ID == codexSess.ID {
			titled = item.Title
		}
	}
	if titled != "first turn" {
		t.Fatalf("expected external session auto-title %q, got %q", "first turn", titled)
	}
	// Second turn attempts thread/resume -> mock returns "no rollout found" -> auto-recovers via thread/start.
	h.turn(codexSess.ID, "second turn after stale rollout")
	var rw proto.RewindResult
	h.call(proto.MethodRewind, proto.Rewind{SessionID: codexSess.ID, TurnSeq: 0, Action: "conversation"}, &rw)
	if rw.Prompt != "second turn after stale rollout" || rw.TurnSeq <= 0 {
		t.Fatalf("unexpected rewind result for TurnSeq=0: %+v", rw)
	}
}
