package ogma_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// The process that holds the sessions (the background, or the window when
// there is none) is killed with SIGKILL: no Close, no deferred cleanup. It
// had one turn waiting for approval of a write, a prompt queued behind it,
// and another turn running an approved command. Opened again on the same
// data, nothing it had not finished is done again: the turns end as
// interrupted, their calls as failed, the queue waits paused, the write is
// never made, the command never runs a second time, and nothing of the dead
// process is left running.
func TestHostCrashDoesNotReplayWrites(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work, db := t.TempDir(), filepath.Join(t.TempDir(), "versta.db")
	// Sessions in one folder take turns; the second works elsewhere.
	other := t.TempDir()
	ready := filepath.Join(t.TempDir(), "ready")
	// Unique enough for pgrep to find only this test's command.
	nap := fmt.Sprintf("sleep %d.%03d", 60+os.Getpid()%30, time.Now().Nanosecond()/1e6)

	child := exec.Command(os.Args[0], "-test.run=^TestHostCrashChild$", "-test.v")
	child.Env = append(os.Environ(),
		"VERSTA_CRASH_CHILD=1", "VERSTA_CRASH_WORK="+work, "VERSTA_CRASH_OTHER="+other, "VERSTA_CRASH_DB="+db,
		"VERSTA_CRASH_HOME="+home, "VERSTA_CRASH_READY="+ready, "VERSTA_CRASH_NAP="+nap,
	)
	var out lockedBuffer
	child.Stdout, child.Stderr = &out, &out
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = child.Process.Kill()
		_ = exec.Command("pkill", "-f", nap).Run()
	})
	exited := make(chan struct{})
	go func() { _ = child.Wait(); close(exited) }()

	var state struct {
		Waiting, Running string
		AgentPID         int
	}
	deadline := time.Now().Add(60 * time.Second)
	for {
		if b, err := os.ReadFile(ready); err == nil && json.Unmarshal(b, &state) == nil {
			break
		}
		select {
		case <-exited:
			t.Fatalf("the child ended before it was ready:\n%s", out.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("the child never got ready:\n%s", out.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := child.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	<-exited

	// The dead process's Ogma and the command it ran must go too.
	waitUntil(t, 15*time.Second, "the old Ogma to exit", func() bool {
		return syscall.Kill(state.AgentPID, 0) != nil
	})
	waitUntil(t, 15*time.Second, "the old command to stop", func() bool {
		return exec.Command("pgrep", "-f", nap).Run() != nil
	})

	h := harnessAt(t, work, cmd, home, db)
	time.Sleep(2 * time.Second) // Time for anything replayed to show.

	for _, sid := range []string{state.Waiting, state.Running} {
		var snap proto.Snapshot
		h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &snap)
		if snap.Running {
			t.Errorf("%s still runs after the restart", sid)
		}
		starts, _ := h.st.Events(t.Context(), sid, 0, 0, proto.EventTurnStart)
		ends, _ := h.st.Events(t.Context(), sid, 0, 0, proto.EventTurnEnd)
		if len(starts) != 1 || len(ends) != 1 {
			t.Errorf("%s has %d turn starts and %d ends, want 1 and 1", sid, len(starts), len(ends))
		} else {
			var end proto.TurnEnd
			_ = json.Unmarshal(ends[0].Data, &end)
			if end.Error == "" {
				t.Errorf("%s ended without saying it was cut short", sid)
			}
		}
		calls, open := h.toolCalls(sid)
		if calls != 1 || len(open) != 0 {
			t.Errorf("%s has %d calls, %v without a result", sid, calls, open)
		}
		if got := failedResults(t, h, sid); got != 1 {
			t.Errorf("%s has %d failed results, want the one cut short", sid, got)
		}
	}

	var waiting proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: state.Waiting}, &waiting)
	if len(waiting.Queued) != 1 || !waiting.Queued[0].Paused || waiting.Queued[0].Text != "write queued.txt later" {
		t.Errorf("the queue came back as %+v", waiting.Queued)
	}
	if len(waiting.Approvals) != 0 {
		t.Errorf("approvals of the dead turn are still asked: %+v", waiting.Approvals)
	}
	for _, name := range []string{"a.txt", "queued.txt"} {
		if _, err := os.Stat(filepath.Join(work, name)); !os.IsNotExist(err) {
			t.Errorf("%s was written after all (%v)", name, err)
		}
	}
	if b, err := os.ReadFile(filepath.Join(other, "count.txt")); err != nil || strings.Count(string(b), "ran") != 1 {
		t.Errorf("the command ran %q (%v), want once", b, err)
	}
}

func failedResults(t *testing.T, h *rpcHarness, sid string) int {
	t.Helper()
	log, err := h.st.Events(t.Context(), sid, 0, 0, proto.EventMessage)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range log {
		var m proto.Message
		_ = json.Unmarshal(e.Data, &m)
		for _, p := range m.Parts {
			if p.ToolResult != nil && p.ToolResult.IsError {
				n++
			}
		}
	}
	return n
}

// TestHostCrashChild is the process TestHostCrashDoesNotReplayWrites kills.
func TestHostCrashChild(t *testing.T) {
	if os.Getenv("VERSTA_CRASH_CHILD") != "1" {
		t.Skip("run by TestHostCrashDoesNotReplayWrites")
	}
	cmd, _ := ogmaFixtureEnv(t)
	work := os.Getenv("VERSTA_CRASH_WORK")
	h := harnessAt(t, work, cmd, os.Getenv("VERSTA_CRASH_HOME"), os.Getenv("VERSTA_CRASH_DB"))

	waiting := h.session(work).ID
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: waiting, Text: "write a.txt v1"}, nil)
	waitUntil(t, 20*time.Second, "the write to be asked", func() bool {
		return h.countEvents(waiting, proto.EventApprovalRequest) > 0
	})
	var q proto.PromptResult
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: waiting, Text: "write queued.txt later"}, &q)
	if !q.Queued {
		t.Fatalf("not queued: %+v", q)
	}

	t.Cleanup(func() {
		if t.Failed() {
			h.mu.Lock()
			for _, e := range h.events {
				t.Logf("%s %s %.300s", e.SessionID, e.Type, e.Data)
			}
			h.mu.Unlock()
		}
	})
	other := os.Getenv("VERSTA_CRASH_OTHER")
	running := h.session(other).ID
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: running, Text: "run echo ran >> count.txt; " + os.Getenv("VERSTA_CRASH_NAP")}, nil)
	allowed := false
	waitUntil(t, 20*time.Second, "the command to run", func() bool {
		if !allowed && h.countEvents(running, proto.EventApprovalRequest) > 0 {
			allowed = true
			h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: running, ApprovalID: h.asked(running).ID, Allow: true}, nil)
		}
		b, _ := os.ReadFile(filepath.Join(other, "count.txt"))
		return strings.Contains(string(b), "ran")
	})
	if _, open := h.toolCalls(waiting); len(open) != 1 {
		t.Fatalf("the waiting write is not on record: %v", open)
	}

	b, _ := json.Marshal(map[string]any{"waiting": waiting, "running": running, "agentPID": h.srv.AgentPID()})
	tmp := os.Getenv("VERSTA_CRASH_READY") + "." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, os.Getenv("VERSTA_CRASH_READY")); err != nil {
		t.Fatal(err)
	}
	select {} // Until killed.
}
