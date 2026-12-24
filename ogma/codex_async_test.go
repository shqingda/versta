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

// fakeCodexAsync is a Codex 0.177.4 app-server stand-in whose compaction
// answers the request and then reports completion (or not) through
// notifications, as ogma/testdata/codex-0.177.4 describes.
func fakeCodexAsync(t *testing.T, compact string) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	bin, log = filepath.Join(dir, "codex"), filepath.Join(dir, "rpc.log")
	script := `#!/bin/sh
while IFS= read -r line; do
  printf '%s\n' "$line" >> "` + log + `"
  case "$line" in
    *'"method":"initialize"'*) echo '{"id":1,"result":{}}' ;;
    *'"method":"thread/resume"'*) echo '{"id":2,"result":{"thread":{"id":"t1"}}}' ;;
    *'"method":"thread/compact/start"'*)
      echo '{"id":3,"result":{}}'
` + compact + `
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
      echo '{"method":"thread/compacted","params":{"threadId":"t1","turnId":"tc"}}'`)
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
	bin, _ := fakeCodexAsync(t, `      exit 0`)
	if err := CodexCompactThread(context.Background(), bin, t.TempDir(), "t1"); err == nil {
		t.Fatal("ack followed by exit reported as a finished compaction")
	}
}

func TestCodexCompactFailedTurnIsError(t *testing.T) {
	bin, _ := fakeCodexAsync(t, `      echo '{"method":"turn/completed","params":{"threadId":"t1","turn":{"id":"tc","items":[],"status":"failed","error":{"message":"context too large"}}}}'`)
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
      wait`)
			return CodexCompactThread(ctx, bin, t.TempDir(), "t1")
		},
		"quota": func(t *testing.T, ctx context.Context, started string) error {
			_, err := codexAccountQuota(ctx, hangingCodex(t, started), t.TempDir())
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

func TestCodexServerRequestIsDeclined(t *testing.T) {
	bin, log := fakeCodexAsync(t, `      echo '{"id":"srv-1","method":"item/commandExecution/requestApproval","params":{}}'
      read -r reply; echo "$reply" >> "`+"$0"+`.reply"
      echo '{"method":"thread/compacted","params":{"threadId":"t1","turnId":"tc"}}'`)
	_ = log
	if err := CodexCompactThread(context.Background(), bin, t.TempDir(), "t1"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(bin + ".reply")
	if err != nil || !strings.Contains(string(raw), `"id":"srv-1"`) || !strings.Contains(string(raw), `"error"`) {
		t.Fatalf("server request not declined: %s %v", raw, err)
	}
}
