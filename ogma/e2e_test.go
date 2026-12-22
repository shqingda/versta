package ogma_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/internal/demo"
	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
	"github.com/shqingda/versta/view"
)

func ogmaFixtureEnv(t *testing.T) (cmd []string, home string) {
	t.Helper()
	script := os.Getenv("VERSTA_E2E_OGMA")
	if script == "" {
		t.Skip("set VERSTA_E2E_OGMA=/path/to/ogma/dist/ogma.mjs to run Ogma end-to-end tests")
	}
	if _, err := os.Stat(script); err != nil {
		t.Fatalf("VERSTA_E2E_OGMA=%q: %v", script, err)
	}
	if os.Getenv("VERSTA_BUNDLED") == "1" {
		cmd = []string{script}
	} else if bin := os.Getenv("VERSTA_E2E_RUNTIME"); bin != "" {
		cmd = []string{bin, script}
	} else if bun, err := exec.LookPath("bun"); err == nil {
		cmd = []string{bun, "--smol", script}
	} else {
		cmd = []string{"node", "--max-semi-space-size=1", script}
	}

	home = t.TempDir()
	fixtureSrc, err := filepath.Abs("testdata/fixture.mjs")
	if err != nil {
		t.Fatal(err)
	}
	if err := demo.Configure(home, fixtureSrc); err != nil {
		t.Fatal(err)
	}
	return cmd, home
}

func waitUntil(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestOgmaMinimalLoopAndRestart(t *testing.T) {
	cmd, ogmaHome := ogmaFixtureEnv(t)
	work := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "versta.db")

	startStore := func(t *testing.T) (*view.Store, *view.Versta, func()) {
		t.Helper()
		st, err := store.Open(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		var stderr lockedBuffer
		srv := ogma.New(ogma.Options{
			UserDir:   t.TempDir(),
			Store:     st,
			Command:   cmd,
			Home:      ogmaHome,
			Cwd:       work,
			ExtraArgs: []string{"--provider", "fixture", "--model", "m"},
			Stderr:    &stderr,
		})
		ctx, cancel := context.WithCancel(context.Background())
		vs := view.NewStore(work, nil, nil)
		go vs.Serve(ctx, srv)
		svc := view.NewService(vs)
		cleanup := func() {
			cancel()
			_ = srv.Close()
			_ = st.Close()
			if t.Failed() && stderr.String() != "" {
				t.Logf("ogma stderr:\n%s", stderr.String())
			}
		}
		waitUntil(t, 15*time.Second, "view connected", func() bool {
			return vs.Snapshot().App.Connection == view.ConnReady
		})
		return vs, svc, cleanup
	}

	// --- First run: echo, write_file approval, rewritten shell command, ask_user, cancel ---
	vs, svc, stop1 := startStore(t)

	waitUntil(t, 15*time.Second, "initial session created", func() bool {
		return vs.Snapshot().Current != nil && vs.Snapshot().Current.ID != ""
	})
	sid := vs.Snapshot().Current.ID

	// 1. Simple echo turn with streaming + thinking.
	if err := svc.Prompt(sid, "hello ogma"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 15*time.Second, "echo reply finished", func() bool {
		snap := vs.Snapshot()
		if snap.Current == nil || snap.Current.State != view.StateIdle {
			return false
		}
		for _, it := range snap.Items {
			if strings.Contains(it.Text, "echo: hello ogma") {
				return true
			}
		}
		return false
	})

	// 2. Tool call (write_file) requiring permission approval.
	if err := svc.Prompt(sid, "write note.txt hello from ogma"); err != nil {
		t.Fatal(err)
	}
	var permID string
	waitUntil(t, 15*time.Second, "write_file approval requested", func() bool {
		snap := vs.Snapshot()
		if len(snap.Permissions) > 0 {
			permID = snap.Permissions[0].ID
			return true
		}
		return false
	})
	if err := svc.RespondPermission(permID, "allow", "", ""); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 15*time.Second, "write_file turn finished", func() bool {
		snap := vs.Snapshot()
		return snap.Current != nil && snap.Current.State == view.StateIdle && len(snap.Permissions) == 0
	})
	got, err := os.ReadFile(filepath.Join(work, "note.txt"))
	if err != nil {
		t.Fatalf("expected note.txt to be written: %v", err)
	}
	if strings.TrimSpace(string(got)) != "hello from ogma" {
		t.Fatalf("note.txt = %q, want %q", string(got), "hello from ogma")
	}

	// 3. Rewritten shell command: verify changed command runs, NOT original.
	if err := svc.Prompt(sid, "run touch original.txt"); err != nil {
		t.Fatal(err)
	}
	permID = ""
	waitUntil(t, 15*time.Second, "shell approval requested", func() bool {
		snap := vs.Snapshot()
		if len(snap.Permissions) > 0 {
			permID = snap.Permissions[0].ID
			return true
		}
		return false
	})
	if err := svc.RespondPermission(permID, "allow", "touch rewritten.txt", ""); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 15*time.Second, "rewritten shell turn finished", func() bool {
		snap := vs.Snapshot()
		return snap.Current != nil && snap.Current.State == view.StateIdle && len(snap.Permissions) == 0
	})
	if _, err := os.Stat(filepath.Join(work, "original.txt")); !os.IsNotExist(err) {
		t.Fatalf("original.txt must NOT exist when command was rewritten")
	}
	if _, err := os.Stat(filepath.Join(work, "rewritten.txt")); err != nil {
		t.Fatalf("rewritten.txt should exist: %v", err)
	}

	// 4. ask_user (elicitation/create) answered through AnswerQuestion.
	if err := svc.Prompt(sid, "ask"); err != nil {
		t.Fatal(err)
	}
	var qID string
	waitUntil(t, 15*time.Second, "ask_user question requested", func() bool {
		snap := vs.Snapshot()
		if len(snap.Permissions) > 0 && snap.Permissions[0].Question != "" {
			qID = snap.Permissions[0].ID
			return true
		}
		return false
	})
	if err := svc.AnswerQuestion(qID, "1", ""); err != nil {
		t.Fatal(err)
	}
	first := qID
	waitUntil(t, 15*time.Second, "second question", func() bool {
		snap := vs.Snapshot()
		if len(snap.Permissions) > 0 && snap.Permissions[0].Question != "" && snap.Permissions[0].ID != first {
			qID = snap.Permissions[0].ID
			return true
		}
		return false
	})
	if err := svc.AnswerQuestion(qID, "", "Alice"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 15*time.Second, "ask_user turn finished", func() bool {
		snap := vs.Snapshot()
		return snap.Current != nil && snap.Current.State == view.StateIdle && len(snap.Permissions) == 0
	})

	// 5. Cancel stops a slow turn.
	if err := svc.Prompt(sid, "slow"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 15*time.Second, "slow turn started streaming", func() bool {
		snap := vs.Snapshot()
		if snap.Current == nil || snap.Current.State != view.StateRunning {
			return false
		}
		for _, it := range snap.Items {
			if strings.Contains(it.Text, "working") {
				return true
			}
		}
		return false
	})
	if err := svc.Cancel(sid); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 15*time.Second, "slow turn cancelled", func() bool {
		snap := vs.Snapshot()
		return snap.Current != nil && snap.Current.State == view.StateIdle
	})

	stop1()

	// --- Second run (restart): history is preserved and follow-up prompt resumes ---
	vs2, svc2, stop2 := startStore(t)
	defer stop2()

	waitUntil(t, 15*time.Second, "history visible after restart", func() bool {
		snap := vs2.Snapshot()
		if snap.Current == nil || snap.Current.ID != sid {
			return false
		}
		for _, it := range snap.Items {
			if strings.Contains(it.Text, "echo: hello ogma") {
				return true
			}
		}
		return false
	})

	// Follow-up prompt triggers session/resume in the new Ogma process.
	if err := svc2.Prompt(sid, "after restart"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 15*time.Second, "resumed turn finished", func() bool {
		snap := vs2.Snapshot()
		if snap.Current == nil || snap.Current.State != view.StateIdle {
			return false
		}
		for _, it := range snap.Items {
			if strings.Contains(it.Text, "echo: after restart") {
				return true
			}
		}
		return false
	})
}

func TestOfflineDemoFixtureTurn(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "demo.db"), func(o *ogma.Options) {
		o.OfflineDemo = true
		o.Env = []string{"HOME=" + o.UserDir, "PATH=" + os.Getenv("PATH"), "TMPDIR=" + os.TempDir(), "LANG=en_US.UTF-8", "OGMA_OFFLINE=1"}
	})
	id := h.session(work).ID
	h.turn(id, "demo-offline")
	if ev, ok := h.lastEvent(id, proto.EventMessage); !ok || !strings.Contains(string(ev.Data), "echo: demo-offline") {
		t.Fatalf("missing fixture reply: %s", ev.Data)
	}
}
