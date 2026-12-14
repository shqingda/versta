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
}
