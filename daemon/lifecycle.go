package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"
	"syscall"
	"time"
)

// DefaultIdleTimeout is the default daemon auto-exit timeout when completely idle.
const DefaultIdleTimeout = 5 * time.Minute

// StatusSnapshot reports live daemon state for --daemon-status and menu bar UI.
type StatusSnapshot struct {
	PID                int      `json:"pid"`
	InstanceID         string   `json:"instanceId"`
	Version            string   `json:"version"`
	Protocol           int      `json:"protocol,omitempty"` // absent before 0.1.3, when it was 1
	StartedAt          int64    `json:"startedAt"`
	ActiveClients      int      `json:"activeClients"`
	RunningTasks       int      `json:"runningTasks"`
	PendingApprovals   int      `json:"pendingApprovals"`
	AliveTerminals     int      `json:"aliveTerminals"`
	EnabledAutomations int      `json:"enabledAutomations"`
	ExitBlockers       []string `json:"exitBlockers,omitempty"`
	IdleTimeoutSec     int      `json:"idleTimeoutSec"`
	IdleSince          int64    `json:"idleSince,omitempty"`
	ManagedPIDs        []int    `json:"managedPids,omitempty"`
}

// IdleSupervisor tracks active clients, exit blockers, and idle auto-exit timing.
// It supports an injectable Now clock for deterministic tests.
type IdleSupervisor struct {
	mu                 sync.Mutex
	now                func() time.Time
	idleTimeout        time.Duration
	activeClients      int
	runningTasks       int
	pendingApprovals   int
	aliveTerminals     int
	enabledAutomations int
	idleSince          time.Time
}

func NewIdleSupervisor(timeout time.Duration, now func() time.Time) *IdleSupervisor {
	if now == nil {
		now = time.Now
	}
	if timeout < 0 {
		timeout = DefaultIdleTimeout
	}
	return &IdleSupervisor{
		now:         now,
		idleTimeout: timeout,
		idleSince:   now(),
	}
}

// SetIdleMinutes configures the idle exit timeout: 0 means immediate,
// otherwise clamped to [1, 1440] minutes.
func (s *IdleSupervisor) SetIdleMinutes(minutes int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if minutes <= 0 {
		s.idleTimeout = 0
	} else {
		if minutes > 1440 {
			minutes = 1440
		}
		s.idleTimeout = time.Duration(minutes) * time.Minute
	}
	s.recomputeIdleLocked()
}

func (s *IdleSupervisor) ClientConnected() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activeClients++
	s.idleSince = time.Time{}
}

func (s *IdleSupervisor) ClientDisconnected() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeClients > 0 {
		s.activeClients--
	}
	s.recomputeIdleLocked()
}

func (s *IdleSupervisor) SetActivity(runningTasks, pendingApprovals, aliveTerminals, enabledAutomations int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runningTasks = max(0, runningTasks)
	s.pendingApprovals = max(0, pendingApprovals)
	s.aliveTerminals = max(0, aliveTerminals)
	s.enabledAutomations = max(0, enabledAutomations)
	s.recomputeIdleLocked()
}

// Touch resets the idle timer when any activity resumes.
func (s *IdleSupervisor) Touch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeClients == 0 && len(s.exitBlockersLocked()) == 0 {
		s.idleSince = s.now()
	} else {
		s.idleSince = time.Time{}
	}
}

func (s *IdleSupervisor) ExitBlockers() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.exitBlockersLocked()
}

func (s *IdleSupervisor) exitBlockersLocked() []string {
	var out []string
	if s.runningTasks > 0 {
		out = append(out, fmt.Sprintf("running_tasks:%d", s.runningTasks))
	}
	if s.pendingApprovals > 0 {
		out = append(out, fmt.Sprintf("pending_approvals:%d", s.pendingApprovals))
	}
	if s.aliveTerminals > 0 {
		out = append(out, fmt.Sprintf("alive_terminals:%d", s.aliveTerminals))
	}
	if s.enabledAutomations > 0 {
		out = append(out, fmt.Sprintf("enabled_automations:%d", s.enabledAutomations))
	}
	return out
}

func (s *IdleSupervisor) recomputeIdleLocked() {
	if s.activeClients > 0 || len(s.exitBlockersLocked()) > 0 {
		s.idleSince = time.Time{}
		return
	}
	if s.idleSince.IsZero() {
		s.idleSince = s.now()
	}
}

// ShouldExit reports whether the daemon has zero clients, zero blockers,
// and has remained completely idle for at least idleTimeout.
func (s *IdleSupervisor) ShouldExit() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeClients > 0 || len(s.exitBlockersLocked()) > 0 {
		return false
	}
	if s.idleSince.IsZero() {
		return false
	}
	return s.now().Sub(s.idleSince) >= s.idleTimeout
}

func (s *IdleSupervisor) FillStatus(st *StatusSnapshot) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st.ActiveClients = s.activeClients
	st.RunningTasks = s.runningTasks
	st.PendingApprovals = s.pendingApprovals
	st.AliveTerminals = s.aliveTerminals
	st.EnabledAutomations = s.enabledAutomations
	st.ExitBlockers = s.exitBlockersLocked()
	st.IdleTimeoutSec = int(s.idleTimeout.Seconds())
	if !s.idleSince.IsZero() {
		st.IdleSince = s.idleSince.Unix()
	}
}

// ManagedProcess records a child process spawned by this daemon instance.
type ManagedProcess struct {
	PID        int
	InstanceID string
	Label      string
	StartedAt  time.Time
}

// ProcessTracker tracks and reaps ONLY child processes registered by this
// daemon instance, preventing both zombie leftovers and accidental kills of
// unrelated host processes.
type ProcessTracker struct {
	mu         sync.Mutex
	instanceID string
	procs      map[int]ManagedProcess
}

func NewProcessTracker(instanceID string) *ProcessTracker {
	return &ProcessTracker{
		instanceID: instanceID,
		procs:      make(map[int]ManagedProcess),
	}
}

func (p *ProcessTracker) Register(pid int, label string) {
	if pid <= 0 || pid == os.Getpid() {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.procs[pid] = ManagedProcess{
		PID:        pid,
		InstanceID: p.instanceID,
		Label:      label,
		StartedAt:  time.Now(),
	}
}

func (p *ProcessTracker) Unregister(pid int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.procs, pid)
}

func (p *ProcessTracker) AlivePIDs() []int {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []int
	for pid := range p.procs {
		if processAlive(pid) {
			out = append(out, pid)
		} else {
			delete(p.procs, pid)
		}
	}
	slices.Sort(out)
	return out
}

// ShutdownAll sends SIGTERM to all verified instance-owned child processes,
// waits up to ctx deadline, and if force=true sends SIGKILL to any still-alive
// owned processes. Returns any remaining PIDs that failed to exit.
func (p *ProcessTracker) ShutdownAll(ctx context.Context, force bool) []int {
	pids := p.AlivePIDs()
	if len(pids) == 0 {
		return nil
	}
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGTERM)
	}
	grace := time.NewTimer(2 * time.Second)
	defer grace.Stop()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()

	for {
		rem := p.AlivePIDs()
		if len(rem) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			if force {
				for _, pid := range rem {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
				time.Sleep(50 * time.Millisecond)
				return p.AlivePIDs()
			}
			return rem
		case <-grace.C:
			if force {
				for _, pid := range rem {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
				time.Sleep(50 * time.Millisecond)
				return p.AlivePIDs()
			}
		case <-ticker.C:
		}
	}
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
