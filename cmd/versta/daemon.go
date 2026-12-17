package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"sync"
	"syscall"
	"time"

	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/ogma"
)

func daemonVersion(demo string) string {
	if id := os.Getenv("VERSTA_PREVIEW_APP_ID"); offlineDemo(demo) && id != "" {
		return "1/" + id
	}
	return "1"
}

// Only an explicit real demo may open the original account store. Never
// derive the mode from files that can appear or disappear during login.
func offlineDemo(demo string) bool {
	return demo != "" && os.Getenv("VERSTA_DEMO_MODE") != "real"
}

func dataDir(demo string) string {
	if demo == "" {
		return verstaDir()
	}
	if offlineDemo(demo) {
		return filepath.Join(demo, ".versta-offline")
	}
	return filepath.Join(demo, ".versta-data")
}

func daemonSocketPath(demo string) string {
	return filepath.Join(dataDir(demo), "daemon.sock")
}

// daemonModePref is stored in a tiny JSON file next to versta.db so startup
// can decide between in-process and standalone daemon mode BEFORE opening SQLite.
type daemonModePref struct {
	Enabled     bool `json:"enabled"`
	IdleMinutes int  `json:"idleMinutes,omitempty"`
}

func readDaemonModePref(demo string) daemonModePref {
	b, err := os.ReadFile(filepath.Join(dataDir(demo), "daemon-mode.json"))
	if err != nil {
		return daemonModePref{Enabled: false, IdleMinutes: 5}
	}
	var p daemonModePref
	if json.Unmarshal(b, &p) != nil {
		return daemonModePref{Enabled: false, IdleMinutes: 5}
	}
	return p
}

func runDaemon(demo string) error {
	// Keep the long-lived background daemon compact without forced GC.
	debug.SetMemoryLimit(24 << 20)
	dir := dataDir(demo)
	rotLog, err := daemon.OpenRotatingLog(filepath.Join(dir, "runtime.log"), 5<<20, 3)
	if err == nil {
		defer rotLog.Close()
		log.SetOutput(rotLog)
	}
	kernel, closeKernel, err := startOgma(demo)
	if err != nil {
		return err
	}
	termHub := daemon.NewTerminalHub()
	var closeOnce sync.Once
	var residue []string
	// cleanup ends the terminals, waiting for their processes until ctx,
	// then the kernel; residue keeps what did not end.
	cleanup := func(ctx context.Context) []string {
		closeOnce.Do(func() {
			residue = termHub.CloseAll(ctx)
			closeKernel()
		})
		return residue
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), daemon.DefaultShutdownTimeout)
		defer cancel()
		if left := cleanup(ctx); len(left) > 0 {
			log.Printf("daemon exit left %v", left)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := daemon.NewServer(daemonSocketPath(demo), daemonVersion(demo), kernel, stop)
	srv.Terminals = termHub
	pref := readDaemonModePref(demo)
	switch {
	case pref.IdleMinutes < 0:
		srv.Idle.SetIdleMinutes(0) // immediate exit when idle
	case pref.IdleMinutes > 0:
		srv.Idle.SetIdleMinutes(pref.IdleMinutes)
	}
	// Sync live running tasks, approvals, alive terminals, automations, and
	// managed Ogma subprocess PID into IdleSupervisor & ProcessTracker.
	ogmaSrv, _ := kernel.(*ogma.Server)
	syncActivity := func() {
		var running, approvals, automations int
		if ogmaSrv != nil {
			actCtx, actCancel := context.WithTimeout(context.Background(), 2*time.Second)
			snap := ogmaSrv.ActivitySnapshot(actCtx)
			actCancel()
			running = snap.RunningTasks
			approvals = snap.PendingApprovals
			automations = snap.EnabledAutomations
			if snap.AgentPID > 0 {
				srv.Processes.Register(snap.AgentPID, "ogma")
			}
		}
		srv.Idle.SetActivity(running, approvals, termHub.BusyCount(), automations)
	}

	// Synchronous shutdown handler: cancels kernel, closes terminals, closes
	// SQLite, and releases the runtime lock BEFORE returning OK to --quit-daemon.
	srv.SetShutdownHandler(func(shutCtx context.Context, force bool) []string {
		syncActivity()
		done := make(chan []string, 1)
		go func() { done <- cleanup(shutCtx) }()
		select {
		case left := <-done:
			stop()
			return left
		case <-shutCtx.Done():
			stop()
			return []string{"kernel_cleanup_timeout"}
		}
	})

	if err := srv.Start(ctx); err != nil {
		return err
	}
	defer srv.Close()

	// Monitor live activity & complete idle auto-exit (default 5 min, resets on activity).
	syncActivity()
	idleTick := time.NewTicker(2 * time.Second)
	defer idleTick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-idleTick.C:
			syncActivity()
			if srv.Idle.ShouldExit() {
				log.Printf("daemon idle timeout reached; exiting cleanly")
				return nil
			}
		}
	}
}

func daemonStatus(demo string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	st, err := daemon.RequestStatus(ctx, daemonSocketPath(demo), daemonVersion(demo))
	if err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(st)
}

func quitDaemon(demo string, force bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), daemon.DefaultShutdownTimeout+2*time.Second)
	defer cancel()
	if force {
		return daemon.RequestForceShutdown(ctx, daemonSocketPath(demo), daemonVersion(demo))
	}
	return daemon.RequestShutdown(ctx, daemonSocketPath(demo), daemonVersion(demo))
}

// ensureDaemonRunning verifies a compatible daemon is listening on the Unix
// socket, spawning a detached `versta --daemon` process if needed.
func ensureDaemonRunning(demo string) (*daemon.SocketKernel, error) {
	sock := daemonSocketPath(demo)
	probeCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	_, err := daemon.RequestStatus(probeCtx, sock, daemonVersion(demo))
	cancel()
	if err == nil {
		return &daemon.SocketKernel{SocketPath: sock, Version: daemonVersion(demo)}, nil
	}

	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(exe, "--daemon")
	cmd.Env = os.Environ()
	if demo != "" {
		cmd.Env = append(cmd.Env, "VERSTA_DEMO="+demo)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start background daemon: %w", err)
	}
	_ = cmd.Process.Release()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		pctx, pcancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		_, perr := daemon.RequestStatus(pctx, sock, daemonVersion(demo))
		pcancel()
		if perr == nil {
			return &daemon.SocketKernel{SocketPath: sock, Version: daemonVersion(demo)}, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, errors.New("background daemon did not become ready in time")
}
