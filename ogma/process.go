package ogma

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// 内置 Ogma 子进程：按需启动，空闲时退出，崩溃后隔一段时间重启。

// AgentPID returns the PID of the currently running Ogma subprocess, or 0.
func (s *Server) AgentPID() int {
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	return s.agentPID
}

func (s *Server) ensureAgent(ctx context.Context) (*acp.AgentProcess, error) {
	s.agentMu.Lock()
	if s.closed {
		s.agentMu.Unlock()
		return nil, errors.New("ogma: server closed")
	}
	if s.agent != nil {
		ag := s.agent
		s.agentMu.Unlock()
		return ag, nil
	}
	if s.agentReady != nil {
		ch := s.agentReady
		s.agentMu.Unlock()
		select {
		case <-ch:
			s.agentMu.Lock()
			ag, err := s.agent, s.agentErr
			s.agentMu.Unlock()
			return ag, err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	ch := make(chan struct{})
	s.agentReady = ch
	s.agentMu.Unlock()

	// Prefetch persisted settings in parallel while Ogma boots.
	type settingsRes struct {
		p   proto.Settings
		err error
	}
	settingsCh := make(chan settingsRes, 1)
	go func() {
		p, err := s.host.Settings(ctx)
		settingsCh <- settingsRes{p, err}
	}()

	ag, pid, info, err := s.startAgent(ctx)
	var settingsDone chan struct{}
	if err == nil {
		// Pipeline fallback-clearing settings sync over stdio so callers like
		// accounts/providers do not stall an extra round-trip on startup, while
		// session/prompt paths wait on settingsReady before running a turn.
		settingsDone = make(chan struct{})
		prefetched := <-settingsCh
		go func() {
			defer close(settingsDone)
			if prefetched.err == nil {
				syncCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = s.syncSettingsWith(syncCtx, ag, prefetched.p)
			} else {
				syncCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				_ = s.syncSettings(syncCtx, ag)
			}
		}()
	}

	s.agentMu.Lock()
	if err == nil && s.closed {
		s.agentMu.Unlock()
		_ = ag.Close()
		close(ch)
		return nil, errors.New("ogma: server closed")
	}
	if err == nil {
		s.agent = ag
		s.agentPID = pid
		s.agentInfo = info
		s.agentErr = nil
		s.settingsReady = settingsDone
		s.idleStopping = false
		s.lastActive = time.Now()
	} else {
		s.agentErr = err
		s.agentReady = nil // allow retry on next call
	}
	s.agentMu.Unlock()
	close(ch)
	if err == nil {
		go s.watchCrash(ag)
	}
	return ag, err
}

// waitSettingsSynced waits for the startup fallback-clearing settings sync to
// finish before a prompt runs.
func (s *Server) waitSettingsSynced(ctx context.Context) error {
	s.agentMu.Lock()
	ch := s.settingsReady
	s.agentMu.Unlock()
	if ch == nil {
		return nil
	}
	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Server) startAgent(ctx context.Context) (*acp.AgentProcess, int, *acp.InitializeResponse, error) {
	if len(s.opts.Command) == 0 {
		return nil, 0, nil, errors.New("ogma: Command is empty")
	}
	home := s.opts.Home
	if home == "" {
		uh, err := os.UserHomeDir()
		if err != nil {
			return nil, 0, nil, err
		}
		home = filepath.Join(uh, ".versta", "ogma")
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, 0, nil, err
	}
	// A reused demo directory may predate offline isolation. Never let
	// Ogma use the sign-ins it holds.
	if s.opts.OfflineDemo {
		if _, err := os.Lstat(filepath.Join(home, "credentials.json")); !os.IsNotExist(err) {
			return nil, 0, nil, errors.New("demo sign-ins present or inaccessible: use scripts/demo.sh --fresh")
		}
	}
	cwd := s.opts.Cwd
	if cwd == "" {
		cwd = s.startDir()
	}
	args := append([]string{}, s.opts.Command[1:]...)
	args = append(args, "--acp", "--home", home, "--cwd", cwd)
	args = append(args, s.opts.ExtraArgs...)

	started := time.Now()
	mark := func(stage string) {
		if s.opts.Trace != nil {
			s.opts.Trace(stage, time.Since(started))
			started = time.Now()
		}
	}
	if s.opts.Ready != nil {
		select {
		case <-s.opts.Ready:
		case <-ctx.Done():
			return nil, 0, nil, ctx.Err()
		}
	}
	mark("path_wait")
	cmd := exec.Command(s.opts.Command[0], args...)
	if s.opts.Stderr != nil {
		cmd.Stderr = s.opts.Stderr
	} else {
		cmd.Stderr = io.Discard
	}
	env := s.opts.Env
	if len(env) == 0 {
		env = os.Environ()
	} else {
		env = append([]string{}, env...)
	}
	// Ogma is I/O-bound; disabling JSC's DFG/FTL optimizing JIT tiers saves
	// ~15-20 MiB of compiler RAM while keeping baseline JIT startup fast.
	cmd.Env = append(env, "BUN_JSC_useDFGJIT=0", "BUN_JSC_useFTLJIT=0")

	ag, err := acp.StartAgent(cmd, s)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("ogma: start: %w", err)
	}
	mark("spawn")
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	wait := s.opts.StartTimeout
	if wait <= 0 {
		wait = 30 * time.Second
	}
	initCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	initResp, err := ag.Initialize(initCtx, &acp.InitializeRequest{
		ProtocolVersion: acp.CurrentProtocolVersion,
		Info:            acp.Implementation{Name: "versta", Version: "0.1.0"},
		Capabilities: &acp.ClientCapabilities{
			Elicitation: &acp.ElicitationCapabilities{
				Form: &acp.ElicitationFormCapabilities{},
			},
			// 工具执行前后由 Ogma 来问，见 hooks.go。
			Meta: acp.Meta{OgmaMetaKey: map[string]any{"hooks": true, "intelligentUI": []int{1}}},
		},
	})
	if err != nil {
		if ctx.Err() == nil && initCtx.Err() != nil {
			_ = ag.CloseTimeout(100 * time.Millisecond)
			return nil, 0, nil, errors.New(locales.EngineNoResponse())
		}
		_ = ag.Close()
		return nil, 0, nil, fmt.Errorf("ogma: initialize: %w", err)
	}
	mark("acp_init")
	if initResp.ProtocolVersion != acp.CurrentProtocolVersion {
		_ = ag.Close()
		return nil, 0, nil, fmt.Errorf("ogma: unsupported ACP version %d", initResp.ProtocolVersion)
	}
	return ag, pid, initResp, nil
}

// touchActivity resets the idle timer for P6 on-demand shutdown.
func (s *Server) touchActivity() {
	s.agentMu.Lock()
	s.lastActive = time.Now()
	s.agentMu.Unlock()
}

func (s *Server) idleLoop(ctx context.Context) {
	interval := s.opts.IdleTimeout / 2
	if interval < 50*time.Millisecond {
		interval = 50 * time.Millisecond
	}
	if interval > 30*time.Second {
		interval = 30 * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.maybeStopIdle()
		}
	}
}

func (s *Server) maybeStopIdle() {
	s.agentMu.Lock()
	ag := s.agent
	if ag == nil || s.closed || s.idleStopping || time.Since(s.lastActive) < s.opts.IdleTimeout {
		s.agentMu.Unlock()
		return
	}
	s.agentMu.Unlock()

	// Never stop while a login is active or any session is running / waiting.
	s.loginMu.Lock()
	loggingIn := s.signIn != nil
	s.loginMu.Unlock()
	if loggingIn {
		return
	}
	s.mu.Lock()
	busy := len(s.approvals) > 0
	if !busy {
		for _, ls := range s.byVersta {
			// Stopping Ogma would take its background commands along.
			if ls.running || ls.workingLocked() > 0 {
				busy = true
				break
			}
		}
	}
	if busy {
		s.mu.Unlock()
		return
	}

	s.agentMu.Lock()
	if s.agent != ag || s.closed || time.Since(s.lastActive) < s.opts.IdleTimeout {
		s.agentMu.Unlock()
		s.mu.Unlock()
		return
	}
	s.idleStopping = true
	s.agent = nil
	s.agentPID = 0
	s.agentReady = nil
	s.agentMu.Unlock()

	s.byVersta = map[string]*liveSession{}
	s.byOgma = map[acp.SessionID]*liveSession{}
	s.childParent = map[acp.SessionID]childLink{}
	s.mu.Unlock()

	_ = ag.Close()
}

// watchCrash detects unexpected Ogma subprocess exits, interrupts active turns
// and pending approvals, resets live mappings, and schedules a backoff restart.
func (s *Server) watchCrash(ag *acp.AgentProcess) {
	<-ag.Done()

	s.agentMu.Lock()
	if s.closed || s.idleStopping || s.agent != ag {
		s.agentMu.Unlock()
		return
	}
	s.agent = nil
	s.agentPID = 0
	s.agentReady = nil
	now := time.Now()
	cutoff := now.Add(-5 * time.Minute)
	kept := s.crashes[:0]
	for _, t := range s.crashes {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	s.crashes = kept
	crashCount := len(kept)
	s.agentMu.Unlock()

	s.dropApprovals(func(p *pendingApproval) bool { return p.external == nil }, "Ogma process exited")

	s.mu.Lock()
	type left struct {
		verstaID string
		queue    []proto.Queued
		answer   []proto.Part // 已经显示、还没写进记录的回复
		turn     bool
		jobs     []proto.Job
	}
	var sessions []left
	for _, ls := range s.byVersta {
		if ls.engine != "" {
			continue
		}
		delete(s.byVersta, ls.verstaID)
		ls.pauseQueueLocked()
		var jobs []proto.Job
		if ls.loseJobsLocked(now) {
			jobs = ls.jobsLocked()
		}
		sessions = append(sessions, left{ls.verstaID, s.queueSnapshotLocked(ls), flushAssistantParts(ls), ls.running && !ls.held, jobs})
		ls.queue, ls.running = nil, false
	}
	s.byOgma = map[acp.SessionID]*liveSession{}
	s.childParent = map[acp.SessionID]childLink{}
	s.mu.Unlock()
	ctx := context.Background()
	for _, ls := range sessions {
		if len(ls.jobs) > 0 {
			s.emitJobs(ls.verstaID, ls.jobs)
		}
		if len(ls.queue) > 0 {
			s.emitQueue(ls.verstaID, ls.queue)
		}
		if ls.turn {
			if len(ls.answer) > 0 {
				_ = s.host.Record(ctx, ls.verstaID, proto.EventMessage, proto.Message{Role: proto.Assistant, Parts: ls.answer})
			}
			if err := s.endInterruptedTurn(ctx, ls.verstaID, "Ogma exited unexpectedly"); err != nil && s.opts.Stderr != nil {
				fmt.Fprintf(s.opts.Stderr, "versta: end crashed turn: %v\n", err)
			}
		}
	}

	// Stop auto-restarting after 5 crashes in 5 minutes; manual retry via next
	// prompt still works.
	if crashCount >= 5 {
		return
	}
	backoffs := []time.Duration{
		500 * time.Millisecond,
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
	}
	delay := backoffs[min(crashCount-1, len(backoffs)-1)]
	time.Sleep(delay)
	_, _ = s.ensureAgent(context.Background())
}
