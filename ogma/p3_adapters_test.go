package ogma

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
)

func writeMockCodexCLI(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "codex")
	script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "codex 0.177.4"
  exit 0
fi
while IFS= read -r line; do
  case "$line" in
    *'"method":"initialize"'*)
      echo '{"id":1,"result":{"protocolVersion":"1","serverInfo":{"name":"codex","version":"0.177.4"}}}'
      ;;
    *'"method":"thread/list"'*)
      echo '{"id":2,"result":{"data":[{"id":"thr_1","title":"Fix parser","cwd":"/tmp/repo","updatedAt":1700000000000},{"id":"child_1","title":"Subtask A","state":"running","parentId":"thr_1"}],"nextCursor":"cur_2"}}'
      ;;
    *'"method":"thread/turns/list"'*)
      echo '{"id":2,"result":{"thread":{"id":"thr_1","title":"Fix parser","cwd":"/tmp/repo"},"data":[{"id":"turn_1","items":[{"type":"userMessage","role":"user","text":"fix it"},{"type":"agentMessage","role":"assistant","text":"done"}]}]}}'
      ;;
    *'"method":"thread/fork"'*)
      echo '{"id":2,"result":{"thread":{"id":"thr_fork_1"}}}'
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
    *'"method":"turn/steer"'*|*'"method":"turn/interrupt"'*|*'"method":"thread/goal/set"'*)
      echo '{"id":2,"result":{"ok":true}}'
      ;;
    *'"method":"review/start"'*)
      echo '{"id":3,"result":{"reviewThreadId":"x","turn":{"id":"turn_rev","items":[],"status":"inProgress"}}}'
      echo '{"method":"item/completed","params":{"threadId":"x","turnId":"turn_rev","completedAtMs":1,"item":{"type":"exitedReviewMode","id":"r1","review":"Looks clean"}}}'
      echo '{"method":"turn/completed","params":{"threadId":"x","turn":{"id":"turn_rev","items":[],"status":"completed"}}}'
      ;;
    *'"method":"account/rateLimits/read"'*)
      echo '{"id":2,"result":{"rateLimits":{"planType":"plus","primary":{"usedPercent":25,"windowDurationMins":300,"resetsAt":1797266414}}}}'
      ;;
    *'"method":"account/usage"'*)
      echo '{"id":2,"result":{"summary":"75% remaining","remainingPct":75}}'
      ;;
  esac
done
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

func TestCodexNativeRPCAndImportDedup(t *testing.T) {
	ctx := context.Background()
	bin := writeMockCodexCLI(t)
	cwd := t.TempDir()

	threads, cursor, err := CodexListThreads(ctx, bin, cwd, "")
	if err != nil || len(threads) != 2 || threads[0].ID != "thr_1" || cursor != "cur_2" {
		t.Fatalf("CodexListThreads: %+v cursor=%q err=%v", threads, cursor, err)
	}
	detail, err := CodexReadThread(ctx, bin, cwd, "thr_1")
	if err != nil || len(detail.Messages) != 2 || detail.Thread.Engine != "codex" {
		t.Fatalf("CodexReadThread: %+v err=%v", detail, err)
	}
	forkID, err := CodexForkThread(ctx, bin, cwd, "thr_1")
	if err != nil || forkID != "thr_fork_1" {
		t.Fatalf("CodexForkThread: %q err=%v", forkID, err)
	}
	if err := CodexCompactThread(ctx, bin, cwd, "thr_1"); err != nil {
		t.Fatalf("CodexCompactThread: %v", err)
	}
	children, err := CodexChildThreads(ctx, bin, cwd, "thr_1")
	if err != nil || len(children) != 1 || children[0].ID != "child_1" {
		t.Fatalf("CodexChildThreads: %+v err=%v", children, err)
	}
	if err := CodexControlChild(ctx, bin, cwd, "child_1", "steer", "focus on tests"); err != nil {
		t.Fatalf("CodexControlChild steer: %v", err)
	}
	if err := CodexControlChild(ctx, bin, cwd, "child_1", "stop", ""); err != nil {
		t.Fatalf("CodexControlChild stop: %v", err)
	}
	rev, err := CodexReview(ctx, bin, cwd, "uncommitted", "")
	if err != nil || rev != "Looks clean" {
		t.Fatalf("CodexReview: %q err=%v", rev, err)
	}
	if err := CodexSetGoal(ctx, bin, cwd, "thr_1", "ship feature", 50000); err != nil {
		t.Fatalf("CodexSetGoal: %v", err)
	}
	q, err := CodexQuota(ctx, bin, cwd)
	if err != nil || q.RemainingPct != 75 {
		t.Fatalf("CodexQuota: %+v err=%v", q, err)
	}

	// Verify native history import + dedup by (engine, remoteId).
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := &Server{opts: Options{Store: st}, host: &host.Host{Store: st}}
	s1, dup1, err := srv.ImportNativeThread(ctx, detail, cwd)
	if err != nil || dup1 || s1.Engine != "codex" {
		t.Fatalf("first import: %+v dup=%v err=%v", s1, dup1, err)
	}
	stored, err := srv.host.Session(ctx, s1.ID)
	if err != nil || stored.RemoteID != "thr_1" {
		t.Fatalf("stored remote id mismatch: %+v err=%v", stored, err)
	}
	s2, dup2, err := srv.ImportNativeThread(ctx, detail, cwd)
	if err != nil || !dup2 || s2.ID != s1.ID {
		t.Fatalf("second import should dedup: %+v dup=%v err=%v", s2, dup2, err)
	}
}

func TestPiReadOnlyHistoryAndEngineConfigPreview(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "pi-session.jsonl")
	jsonl := `{"type":"meta","title":"Pi Chat","cwd":"/tmp/pi"}
{"type":"message","role":"user","text":"hello pi","timestamp":1000}
{"type":"compaction","summary":"earlier context","timestamp":1500}
{"type":"message","role":"assistant","text":"hi there","timestamp":2000}
`
	if err := os.WriteFile(good, []byte(jsonl), 0o600); err != nil {
		t.Fatal(err)
	}
	detail, err := ReadPiHistory(good, dir)
	if err != nil || detail.Thread.Title != "Pi Chat" || len(detail.Messages) != 3 {
		t.Fatalf("ReadPiHistory: %+v err=%v", detail, err)
	}
	// Path traversal outside allowedDir must fail.
	outside := filepath.Join(t.TempDir(), "other.jsonl")
	_ = os.WriteFile(outside, []byte(jsonl), 0o600)
	if _, err := ReadPiHistory(outside, dir); err == nil {
		t.Fatal("expected ReadPiHistory to reject file outside allowedDir")
	}
	// Corrupt JSONL must fail.
	bad := filepath.Join(dir, "bad.jsonl")
	_ = os.WriteFile(bad, []byte("{not-json\n"), 0o600)
	if _, err := ReadPiHistory(bad, dir); err == nil {
		t.Fatal("expected ReadPiHistory to reject corrupt JSONL")
	}

	// Grok goal helper & permission flags.
	if got := FormatGrokGoal("finish refactor", 40000); !strings.Contains(got, "/goal") || !strings.Contains(got, "40000") {
		t.Fatalf("FormatGrokGoal: %q", got)
	}
	if args := grokPermissionArgs("full"); len(args) != 1 || args[0] != "--always-approve" {
		t.Fatalf("grokPermissionArgs(full): %v", args)
	}

	// Engine config write preview refuses stale hash.
	cfg := filepath.Join(dir, "config.toml")
	_ = os.WriteFile(cfg, []byte("model = \"a\"\n"), 0o600)
	prev, err := host.PreviewEngineConfigWrite("grok", cfg, "model = \"b\"\n")
	if err != nil || prev.ExpectedHash == "" {
		t.Fatalf("PreviewEngineConfigWrite: %+v err=%v", prev, err)
	}
	_ = os.WriteFile(cfg, []byte("model = \"changed\"\n"), 0o600)
	if err := host.ApplyEngineConfigWrite(cfg, prev.ExpectedHash, prev.After); err == nil {
		t.Fatal("expected ApplyEngineConfigWrite to refuse stale hash")
	}
	prev2, _ := host.PreviewEngineConfigWrite("grok", cfg, "model = \"b\"\n")
	if err := host.ApplyEngineConfigWrite(cfg, prev2.ExpectedHash, prev2.After); err != nil {
		t.Fatalf("ApplyEngineConfigWrite fresh hash failed: %v", err)
	}
}
