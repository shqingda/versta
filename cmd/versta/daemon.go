package main

import (
	"context"
	"debug/macho"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// daemonVersion names this build, so that a window never mistakes an older
// build's daemon for its own. A preview goes by its own ID instead.
func daemonVersion(demo string) string {
	if id := os.Getenv("VERSTA_PREVIEW_APP_ID"); offlineDemo(demo) && id != "" {
		return previewVersion + id
	}
	return buildVersion()
}

const previewVersion = "1/"

// buildVersion is fixed when the process starts using it: an update replaces
// the executable under a daemon that goes on running the old one.
var buildVersion = sync.OnceValue(func() string {
	v := mygo.App.Version()
	exe, err := os.Executable()
	if err != nil {
		return "2-" + v
	}
	return "2-" + v + "-" + executableID(exe)
})

// executableID is the UUID the linker gave a Mach-O file, which follows from
// its content, else its size and time.
func executableID(path string) string {
	if f, err := macho.Open(path); err == nil {
		defer f.Close()
		const lcUUID = 0x1b
		for _, l := range f.Loads {
			if b := l.Raw(); len(b) >= 24 && f.ByteOrder.Uint32(b) == lcUUID {
				return hex.EncodeToString(b[8:24])
			}
		}
	}
	if fi, err := os.Stat(path); err == nil {
		return fmt.Sprintf("%x-%x", fi.Size(), fi.ModTime().UnixNano())
	}
	return ""
}

// runningVersion is the version of the daemon on demo's socket, this build's
// when none answers or a preview is involved, which keeps to its own.
func runningVersion(ctx context.Context, demo string) string {
	mine := daemonVersion(demo)
	_, err := daemon.RequestStatus(ctx, daemonSocketPath(demo), mine)
	var other *daemon.VersionError
	if errors.As(err, &other) && !strings.HasPrefix(mine, previewVersion) && !strings.HasPrefix(other.Daemon, previewVersion) {
		return other.Daemon
	}
	return mine
}

// takeOver stops the daemon another build left running and returns "", or
// returns its version when it is at work: then the window uses it as it is,
// and a later start replaces it.
func takeOver(ctx context.Context, sock, version string) (string, error) {
	st, err := daemon.RequestStatus(ctx, sock, version)
	if err != nil {
		return "", err
	}
	if st.RunningTasks+st.PendingApprovals+st.AliveTerminals > 0 {
		if st.Protocol > 1 && st.Protocol != proto.Version {
			return "", fmt.Errorf("the background of another version is at work: %v", st.ExitBlockers)
		}
		log.Printf("background %s is at work %v; using it until the next start", version, st.ExitBlockers)
		return version, nil
	}
	log.Printf("replacing idle background %s", version)
	return "", daemon.RequestShutdown(ctx, sock, version)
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

func runDaemon(demo string) (failed error) {
	// Keep the long-lived background daemon compact without forced GC.
	debug.SetMemoryLimit(baseMemory)
	dir := dataDir(demo)
	rotLog, err := daemon.OpenRotatingLog(filepath.Join(dir, "runtime.log"), 5<<20, 3)
	if err == nil {
		defer rotLog.Close()
		log.SetOutput(rotLog)
		// Nobody reads its stderr.
		defer func() {
			if failed != nil {
				log.Printf("background: %s", diagnosticError(failed))
			}
		}()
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
	// The window keeps the machine awake for its tasks, and this one those
	// that go on after the app has quit.
	var awake sleepGuard
	defer awake.Set(false)
	syncActivity := func() {
		var running, approvals, automations, jobs int
		if ogmaSrv != nil {
			actCtx, actCancel := context.WithTimeout(context.Background(), 2*time.Second)
			snap := ogmaSrv.ActivitySnapshot(actCtx)
			actCancel()
			running = snap.RunningTasks
			approvals = snap.PendingApprovals
			automations = snap.EnabledAutomations
			jobs = snap.Jobs
			awake.Set(snap.KeepAwake)
			if snap.AgentPID > 0 {
				srv.Processes.Register(snap.AgentPID, "ogma")
			}
		}
		srv.Idle.SetActivity(running, approvals, termHub.BusyCount()+jobs, automations)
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
			fitMemory()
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
	st, err := daemon.RequestStatus(ctx, daemonSocketPath(demo), runningVersion(ctx, demo))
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
	version := runningVersion(ctx, demo)
	if force {
		return daemon.RequestForceShutdown(ctx, daemonSocketPath(demo), version)
	}
	return daemon.RequestShutdown(ctx, daemonSocketPath(demo), version)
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
	var other *daemon.VersionError
	if errors.As(err, &other) {
		ctx, cancel := context.WithTimeout(context.Background(), daemon.DefaultShutdownTimeout+2*time.Second)
		defer cancel()
		version := runningVersion(ctx, demo)
		if version == daemonVersion(demo) {
			return nil, err // a preview's, left alone
		}
		keep, err := takeOver(ctx, sock, version)
		if err != nil {
			return nil, fmt.Errorf("replace the background of another version: %w", err)
		}
		if keep != "" {
			return &daemon.SocketKernel{SocketPath: sock, Version: keep}, nil
		}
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
	// Reaped when it ends: until then it would pass for still running.
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()

	// It answers only after it updated the database, which it copies first: a
	// large one takes a while. One that cannot start ends at once.
	logFile := filepath.Join(dataDir(demo), "runtime.log")
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		pctx, pcancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		_, perr := daemon.RequestStatus(pctx, sock, daemonVersion(demo))
		pcancel()
		if perr == nil {
			return &daemon.SocketKernel{SocketPath: sock, Version: daemonVersion(demo)}, nil
		}
		select {
		case <-exited:
			// Another window may have started the one that is in its way.
			exited, deadline = nil, time.Now().Add(2*time.Second)
		case <-time.After(50 * time.Millisecond):
		}
	}
	return nil, errors.New(locales.BackgroundNotStarted(logFile))
}
