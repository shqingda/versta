package ogma

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestS2Codex0177ProtocolSchema(t *testing.T) {
	dir := t.TempDir()
	fakeCodex := filepath.Join(dir, "codex")
	logFile := filepath.Join(dir, "rpc.log")
	script := `#!/bin/sh
while IFS= read -r line; do
  echo "$line" >> "` + logFile + `"
  case "$line" in
    *'"method":"initialize"'*)
      echo '{"id":1,"result":{"serverInfo":{"name":"codex","version":"0.177.4"}}}'
      ;;
    *'"method":"thread/list"'*)
      echo '{"id":2,"result":{"data":[{"id":"t1","title":"Main"},{"id":"t2","title":"Child","parentId":"t1"}]}}'
      ;;
    *'"method":"thread/turns/list"'*)
      echo '{"id":2,"result":{"thread":{"id":"t1","title":"Main"},"data":[{"id":"turn-1","items":[{"type":"userMessage","role":"user","text":"hello"},{"type":"agentMessage","role":"assistant","text":"world"}]}]}}'
      ;;
    *'"method":"thread/resume"'*)
      tid=$(printf '%s' "$line" | sed -n 's/.*"threadId":"\([^"]*\)".*/\1/p')
      echo '{"id":2,"result":{"thread":{"id":"'"$tid"'"}}}'
      ;;
    *'"method":"thread/start"'*)
      echo '{"id":2,"result":{"thread":{"id":"thr_eph"}}}'
      ;;
    *'"method":"thread/compact/start"'*)
      echo '{"id":3,"result":{}}'
      tid=$(printf '%s' "$line" | sed -n 's/.*"threadId":"\([^"]*\)".*/\1/p')
      echo '{"method":"thread/compacted","params":{"threadId":"'"$tid"'","turnId":"turn_c"}}'
      ;;
    *'"method":"turn/steer"'*)
      echo '{"id":2,"result":{"ok":true}}'
      ;;
    *'"method":"turn/interrupt"'*)
      echo '{"id":2,"result":{"ok":true}}'
      ;;
    *'"method":"review/start"'*)
      echo '{"id":3,"result":{"reviewThreadId":"x","turn":{"id":"turn_rev","items":[],"status":"inProgress"}}}'
      echo '{"method":"item/completed","params":{"threadId":"x","turnId":"turn_rev","completedAtMs":1,"item":{"type":"exitedReviewMode","id":"r1","review":"All clean"}}}'
      echo '{"method":"turn/completed","params":{"threadId":"x","turn":{"id":"turn_rev","items":[],"status":"completed"}}}'
      ;;
    *'"method":"thread/goal/set"'*)
      echo '{"id":2,"result":{"ok":true}}'
      ;;
  esac
done
`
	if err := os.WriteFile(fakeCodex, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	threads, _, err := CodexListThreads(ctx, fakeCodex, dir, "")
	if err != nil || len(threads) != 2 {
		t.Fatalf("CodexListThreads: len=%d err=%v", len(threads), err)
	}
	children, err := CodexChildThreads(ctx, fakeCodex, dir, "t1")
	if err != nil || len(children) != 1 || children[0].ID != "t2" {
		t.Fatalf("CodexChildThreads: %+v err=%v", children, err)
	}
	detail, err := CodexReadThread(ctx, fakeCodex, dir, "t1")
	if err != nil || len(detail.Messages) != 2 || detail.Messages[1].Text != "world" {
		t.Fatalf("CodexReadThread: %+v err=%v", detail, err)
	}
	if err := CodexCompactThread(ctx, fakeCodex, dir, "t1"); err != nil {
		t.Fatalf("CodexCompactThread: %v", err)
	}
	if err := CodexControlTurn(ctx, fakeCodex, dir, "t1", "turn-9", "steer", "focus on tests"); err != nil {
		t.Fatalf("CodexControlTurn(steer): %v", err)
	}
	if err := CodexControlTurn(ctx, fakeCodex, dir, "t1", "turn-9", "stop", ""); err != nil {
		t.Fatalf("CodexControlTurn(stop): %v", err)
	}
	summary, err := CodexReviewThread(ctx, fakeCodex, dir, "t1", "uncommitted", "")
	if err != nil || summary != "All clean" {
		t.Fatalf("CodexReviewThread: %q err=%v", summary, err)
	}
	if err := CodexSetGoal(ctx, fakeCodex, dir, "t1", "ship S2", 50000); err != nil {
		t.Fatalf("CodexSetGoal: %v", err)
	}

	raw, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	logged := string(raw)
	for _, want := range []string{
		`"method":"thread/turns/list"`,
		`"method":"thread/compact/start"`,
		`"expectedTurnId":"turn-9"`,
		`"turnId":"turn-9"`,
		`"type":"uncommittedChanges"`,
		`"objective":"ship S2"`,
		`"tokenBudget":50000`,
		`"origin":"user"`,
	} {
		if !strings.Contains(logged, want) {
			t.Fatalf("expected %s in Codex RPC log, got:\n%s", want, logged)
		}
	}
	for _, forbidden := range []string{`"thread/children/list"`, `"thread/rollback"`} {
		if strings.Contains(logged, forbidden) {
			t.Fatalf("forbidden deprecated RPC %s called:\n%s", forbidden, logged)
		}
	}
}

func TestS2ExternalCodeRewindRefusesWithoutSnapshot(t *testing.T) {
	isoHome := t.TempDir()
	st, err := store.Open(filepath.Join(isoHome, "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(Options{Store: st, Home: filepath.Join(isoHome, "ogma")})
	defer srv.Close()

	ctx := context.Background()
	x := store.Session{ID: "ext-1", Cwd: isoHome, Engine: "codex", Mode: "ask"}
	if err := st.CreateSession(ctx, x); err != nil {
		t.Fatal(err)
	}
	if err := srv.host.Record(ctx, x.ID, proto.EventTurnStart, proto.TurnStart{Text: "hi"}); err != nil {
		t.Fatal(err)
	}

	for _, action := range []string{"code", "both"} {
		if _, err := srv.rewindExternalSession(ctx, x, proto.Rewind{SessionID: x.ID, Action: action}); err == nil {
			t.Fatalf("expected explicit refusal for external rewind action=%q without snapshot", action)
		}
	}
}

func TestS2DedicatedOfflineAdaptersDefaultOffAndNoOAuthReuse(t *testing.T) {
	adapters := DedicatedOfflineAdapters()
	if len(adapters) < 5 {
		t.Fatalf("expected at least 5 offline adapter specs, got %d", len(adapters))
	}
	for _, a := range adapters {
		if a.Enabled {
			t.Fatalf("adapter %q must default to disabled", a.ID)
		}
		if a.OAuthReuse {
			t.Fatalf("adapter %q must never reuse OAuth", a.ID)
		}
		if a.Verified {
			t.Fatalf("adapter %q must be marked unverified in offline mode", a.ID)
		}
		if err := ValidateOfflineAdapterInvocation(a, false); err == nil {
			t.Fatalf("adapter %q must reject unauthorized invocation", a.ID)
		}
	}
}
