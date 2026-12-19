package ogma

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeCodexAsync is a Codex 0.177.4 app-server stand-in whose compaction and
// review answer the request and then report completion (or not) through
// notifications, as ogma/testdata/codex-0.177.4 describes.
func fakeCodexAsync(t *testing.T, compact, review string) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	bin, log = filepath.Join(dir, "codex"), filepath.Join(dir, "rpc.log")
	script := `#!/bin/sh
while IFS= read -r line; do
  echo "$line" >> "` + log + `"
  case "$line" in
    *'"method":"initialize"'*) echo '{"id":1,"result":{}}' ;;
    *'"method":"thread/resume"'*) echo '{"id":2,"result":{"thread":{"id":"t1"}}}' ;;
    *'"method":"thread/start"'*) echo '{"id":2,"result":{"thread":{"id":"t-eph"}}}' ;;
    *'"method":"thread/compact/start"'*)
      echo '{"id":3,"result":{}}'
` + compact + `
      ;;
    *'"method":"review/start"'*)
      echo '{"id":3,"result":{"reviewThreadId":"t1","turn":{"id":"tr","items":[],"status":"inProgress"}}}'
` + review + `
      ;;
  esac
done
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

func TestCodexCompactWaitsForCompactedEvent(t *testing.T) {
	// The completion arrives after a delay: returning on the bare ack would
	// kill the app-server mid-compaction.
	bin, log := fakeCodexAsync(t, `      sleep 0.3
      echo '{"method":"thread/compacted","params":{"threadId":"t1","turnId":"tc"}}'`, "")
	start := time.Now()
	if err := CodexCompactThread(context.Background(), bin, t.TempDir(), "t1"); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 250*time.Millisecond {
		t.Fatal("returned before thread/compacted arrived")
	}
	raw, _ := os.ReadFile(log)
	if !strings.Contains(string(raw), `"method":"thread/resume"`) || !strings.Contains(string(raw), `"threadId":"t1"`) {
		t.Fatalf("thread not resumed before compaction:\n%s", raw)
	}
}

func TestCodexCompactAckOnlyIsNotSuccess(t *testing.T) {
	bin, _ := fakeCodexAsync(t, `      exit 0`, "")
	if err := CodexCompactThread(context.Background(), bin, t.TempDir(), "t1"); err == nil {
		t.Fatal("ack followed by exit reported as a finished compaction")
	}
}

func TestCodexCompactFailedTurnIsError(t *testing.T) {
	bin, _ := fakeCodexAsync(t, `      echo '{"method":"turn/completed","params":{"threadId":"t1","turn":{"id":"tc","items":[],"status":"failed","error":{"message":"context too large"}}}}'`, "")
	err := CodexCompactThread(context.Background(), bin, t.TempDir(), "t1")
	if err == nil || !strings.Contains(err.Error(), "context too large") {
		t.Fatalf("err = %v", err)
	}
}

// hangingCodex is an app-server that answers nothing: it starts a child, which
// shares its output, writes the file started and waits for the child.
func hangingCodex(t *testing.T, started string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "codex")
	script := "#!/bin/sh\nsleep 5 &\necho x > \"" + started + "\"\nwait\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin
}

// What the app-server started holds its output open: stopping only the
// app-server itself would leave the call waiting for that child to exit.
func TestCodexCallsStopWithTheirChildren(t *testing.T) {
	for name, call := range map[string]func(t *testing.T, ctx context.Context, started string) error{
		"compact": func(t *testing.T, ctx context.Context, started string) error {
			bin, _ := fakeCodexAsync(t, `      sleep 5 &
      echo x > "`+started+`"
      wait`, "")
			return CodexCompactThread(ctx, bin, t.TempDir(), "t1")
		},
		"list": func(t *testing.T, ctx context.Context, started string) error {
			_, _, err := CodexListThreads(ctx, hangingCodex(t, started), t.TempDir(), "")
			return err
		},
		"models": func(t *testing.T, ctx context.Context, started string) error {
			if m := probeCodexModels(ctx, hangingCodex(t, started)); m != nil {
				t.Errorf("models = %+v, want none", m)
			}
			return ctx.Err() // the probe reports no error of its own
		},
	} {
		t.Run(name, func(t *testing.T) {
			started := filepath.Join(t.TempDir(), "started")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			// Cancel only once the child runs, however slow the machine is.
			cancelled := make(chan time.Time, 1)
			go func() {
				for ctx.Err() == nil {
					if _, err := os.Stat(started); err == nil {
						cancelled <- time.Now()
						cancel()
						return
					}
					time.Sleep(5 * time.Millisecond)
				}
			}()
			err := call(t, ctx, started)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("err = %v, want context.Canceled", err)
			}
			if d := time.Since(<-cancelled); d > 3*time.Second {
				t.Fatalf("returned %v after the cancellation", d)
			}
		})
	}
}

func TestCodexReviewCollectsExitedReviewModeForItsTurn(t *testing.T) {
	bin, log := fakeCodexAsync(t, "", `      echo '{"method":"item/completed","params":{"threadId":"t1","turnId":"other","completedAtMs":1,"item":{"type":"exitedReviewMode","id":"x","review":"wrong turn"}}}'
      echo '{"method":"turn/completed","params":{"threadId":"t1","turn":{"id":"other","items":[],"status":"completed"}}}'
      sleep 0.1
      echo '{"method":"item/completed","params":{"threadId":"t1","turnId":"tr","completedAtMs":1,"item":{"type":"exitedReviewMode","id":"r","review":"P1: nil deref in parser.go:42"}}}'
      echo '{"method":"turn/completed","params":{"threadId":"t1","turn":{"id":"tr","items":[],"status":"completed"}}}'`)
	got, err := CodexReviewThread(context.Background(), bin, t.TempDir(), "t1", "commit", "abc123")
	if err != nil || got != "P1: nil deref in parser.go:42" {
		t.Fatalf("review = %q, %v", got, err)
	}
	raw, _ := os.ReadFile(log)
	for _, want := range []string{`"type":"commit"`, `"sha":"abc123"`, `"delivery":"inline"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("missing %s in:\n%s", want, raw)
		}
	}
}

func TestCodexReviewWithoutThreadStartsEphemeralReadOnly(t *testing.T) {
	bin, log := fakeCodexAsync(t, "", `      echo '{"method":"item/completed","params":{"threadId":"t-eph","turnId":"tr","completedAtMs":1,"item":{"type":"exitedReviewMode","id":"r","review":"ok"}}}'
      echo '{"method":"turn/completed","params":{"threadId":"t-eph","turn":{"id":"tr","items":[],"status":"completed"}}}'`)
	if got, err := CodexReview(context.Background(), bin, t.TempDir(), "uncommitted", ""); err != nil || got != "ok" {
		t.Fatalf("review = %q, %v", got, err)
	}
	raw, _ := os.ReadFile(log)
	for _, want := range []string{`"ephemeral":true`, `"sandbox":"read-only"`, `"threadId":"t-eph"`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("missing %s in:\n%s", want, raw)
		}
	}
}

func TestCodexReviewInterruptedOrEmptyIsError(t *testing.T) {
	bin, _ := fakeCodexAsync(t, "", `      echo '{"method":"turn/completed","params":{"threadId":"t1","turn":{"id":"tr","items":[],"status":"interrupted"}}}'`)
	if _, err := CodexReviewThread(context.Background(), bin, t.TempDir(), "t1", "", ""); err == nil {
		t.Fatal("interrupted review reported success")
	}
	bin, _ = fakeCodexAsync(t, "", `      echo '{"method":"turn/completed","params":{"threadId":"t1","turn":{"id":"tr","items":[],"status":"completed"}}}'`)
	if _, err := CodexReviewThread(context.Background(), bin, t.TempDir(), "t1", "", ""); err == nil {
		t.Fatal("review without exitedReviewMode reported success")
	}
	if _, err := CodexReviewThread(context.Background(), bin, t.TempDir(), "t1", "commit", ""); err == nil {
		t.Fatal("commit review without sha accepted")
	}
}

func TestCodexServerRequestIsDeclined(t *testing.T) {
	bin, log := fakeCodexAsync(t, `      echo '{"id":"srv-1","method":"item/commandExecution/requestApproval","params":{}}'
      read -r reply; echo "$reply" >> "`+"$0"+`.reply"
      echo '{"method":"thread/compacted","params":{"threadId":"t1","turnId":"tc"}}'`, "")
	_ = log
	if err := CodexCompactThread(context.Background(), bin, t.TempDir(), "t1"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(bin + ".reply")
	if err != nil || !strings.Contains(string(raw), `"id":"srv-1"`) || !strings.Contains(string(raw), `"error"`) {
		t.Fatalf("server request not declined: %s %v", raw, err)
	}
}
