package daemon

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func TestDaemonRejectsWrongVersionAndReportsStatus(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sockDir, err := os.MkdirTemp("/tmp", "versta-s1-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(sockDir)
	sock := filepath.Join(sockDir, "d.sock")

	k := &echoKernel{}
	srv := NewServer(sock, "2.0.0", k, nil)
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	// Wrong app version must be rejected even with matching protocol version.
	rawConn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewEncoder(rawConn).Encode(Handshake{Protocol: proto.Version, Version: "1.9.9", Role: "desktop"})
	var reply HandshakeReply
	_ = json.NewDecoder(rawConn).Decode(&reply)
	_ = rawConn.Close()
	if reply.OK || !strings.Contains(reply.Error, "version mismatch") {
		t.Fatalf("expected version mismatch rejection, got %+v", reply)
	}

	// Status query with matching version succeeds and reports accurate identity.
	srv.Idle.SetActivity(2, 1, 1, 0)
	st, err := RequestStatus(ctx, sock, "2.0.0")
	if err != nil {
		t.Fatalf("RequestStatus: %v", err)
	}
	if st.PID != os.Getpid() || st.InstanceID != srv.InstanceID() || st.Version != "2.0.0" {
		t.Fatalf("unexpected status identity: %+v", st)
	}
	if st.RunningTasks != 2 || st.PendingApprovals != 1 || st.AliveTerminals != 1 || len(st.ExitBlockers) != 3 {
		t.Fatalf("unexpected status blockers: %+v", st)
	}
}

func TestDaemonSynchronousShutdownAndTimeoutResidue(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sockDir, err := os.MkdirTemp("/tmp", "versta-s1-shut-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(sockDir)

	// 1. Clean synchronous shutdown: cleanup completes BEFORE RequestShutdown returns.
	sock1 := filepath.Join(sockDir, "d1.sock")
	var lockReleased atomic.Bool
	srv1 := NewServer(sock1, "1", &echoKernel{}, nil)
	srv1.SetShutdownHandler(func(ctx context.Context, force bool) []string {
		time.Sleep(60 * time.Millisecond)
		lockReleased.Store(true)
		return nil
	})
	if err := srv1.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := RequestShutdown(ctx, sock1, "1"); err != nil {
		t.Fatalf("RequestShutdown: %v", err)
	}
	if !lockReleased.Load() {
		t.Fatal("RequestShutdown returned before lock was released (false success)")
	}
	if _, err := os.Stat(sock1); !os.IsNotExist(err) {
		t.Fatalf("expected socket removed after shutdown, stat err=%v", err)
	}

	// 2. Stuck shutdown handler: times out and reports residue (never false success).
	sock2 := filepath.Join(sockDir, "d2.sock")
	srv2 := NewServer(sock2, "1", &echoKernel{}, nil)
	srv2.SetShutdownTimeout(150 * time.Millisecond)
	srv2.SetShutdownHandler(func(ctx context.Context, force bool) []string {
		<-ctx.Done()
		return []string{"stuck_db_lock"}
	})
	if err := srv2.Start(ctx); err != nil {
		t.Fatal(err)
	}
	err = RequestShutdown(ctx, sock2, "1")
	if err == nil || (!strings.Contains(err.Error(), "stuck_db_lock") && !strings.Contains(err.Error(), "timed out")) {
		t.Fatalf("expected residue error on timeout, got: %v", err)
	}
}

func TestIdleSupervisorFakeClockAndBlockers(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	sup := NewIdleSupervisor(DefaultIdleTimeout, func() time.Time { return now })

	// Initially idle for 0s -> must not exit yet.
	if sup.ShouldExit() {
		t.Fatal("should not exit immediately with 5m default")
	}

	// Running task blocks exit even after 10 minutes.
	sup.SetActivity(1, 0, 0, 0)
	now = now.Add(10 * time.Minute)
	if sup.ShouldExit() || len(sup.ExitBlockers()) != 1 {
		t.Fatalf("running task must block exit: blockers=%v", sup.ExitBlockers())
	}

	// Pending approval, alive terminal, enabled automation each block exit.
	sup.SetActivity(0, 1, 1, 1)
	if sup.ShouldExit() || len(sup.ExitBlockers()) != 3 {
		t.Fatalf("expected 3 blockers, got %v", sup.ExitBlockers())
	}

	// Clear blockers -> idle timer starts at `now`.
	sup.SetActivity(0, 0, 0, 0)
	if sup.ShouldExit() {
		t.Fatal("idle timer should just have started")
	}
	now = now.Add(4 * time.Minute)
	if sup.ShouldExit() {
		t.Fatal("should not exit before 5m")
	}
	// Activity touch resets idle timer.
	sup.Touch()
	now = now.Add(4 * time.Minute)
	if sup.ShouldExit() {
		t.Fatal("touch should have reset idle timer")
	}
	now = now.Add(1 * time.Minute)
	if !sup.ShouldExit() {
		t.Fatal("expected ShouldExit after 5m completely idle")
	}

	// Connected client cancels idle exit.
	sup.ClientConnected()
	if sup.ShouldExit() {
		t.Fatal("connected client must prevent exit")
	}
	// Immediate mode (0 minutes) exits as soon as client disconnects with 0 blockers.
	sup.SetIdleMinutes(0)
	sup.ClientDisconnected()
	if !sup.ShouldExit() {
		t.Fatal("expected immediate exit when idleMinutes=0 and 0 clients/blockers")
	}
}

func TestProcessTrackerReapsStuckChildWithoutTouchingUnrelated(t *testing.T) {
	tracker := NewProcessTracker("inst-test")

	// Managed child that ignores SIGTERM (simulates stuck subprocess).
	managed := exec.Command("/bin/sh", "-c", "trap '' TERM; sleep 30")
	if err := managed.Start(); err != nil {
		t.Fatal(err)
	}
	managedDone := make(chan error, 1)
	go func() { managedDone <- managed.Wait() }()
	tracker.Register(managed.Process.Pid, "stuck-child")

	// Unrelated process NOT registered with this tracker.
	unrelated := exec.Command("/bin/sh", "-c", "sleep 30")
	if err := unrelated.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = unrelated.Process.Kill()
		_ = unrelated.Wait()
	}()

	// Give trap a brief moment to install.
	time.Sleep(50 * time.Millisecond)

	// Force shutdown with short deadline must SIGKILL the verified managed child.
	shutCtx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	rem := tracker.ShutdownAll(shutCtx, true)
	if len(rem) != 0 {
		t.Fatalf("expected managed stuck child reaped, remaining=%v", rem)
	}
	select {
	case <-managedDone:
	case <-time.After(2 * time.Second):
		t.Fatal("managed child was not reaped (zombie)")
	}

	// Unrelated process must still be alive (zero mis-kills!).
	if !processAlive(unrelated.Process.Pid) {
		t.Fatal("unrelated process was killed!")
	}
}
