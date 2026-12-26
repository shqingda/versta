package ogma

import (
	"context"
)

// ActivitySnapshot captures live daemon activity and exit blockers from ogma.Server.
type ActivitySnapshot struct {
	RunningTasks     int
	PendingApprovals int
	// EnabledAutomations also counts the sessions that go on by themselves.
	EnabledAutomations int
	// Jobs are the commands agents left running in the background.
	Jobs              int
	AgentPID          int
	ApprovalSessionID string
	// KeepAwake is whether the user wants the machine awake for a task at
	// work now, not for one that waits for an answer.
	KeepAwake bool
}

// ActivitySnapshot reports live running turns, pending approvals, enabled
// automations, and the current Ogma subprocess PID for daemon lifecycle management.
func (s *Server) ActivitySnapshot(ctx context.Context) ActivitySnapshot {
	var snap ActivitySnapshot

	s.mu.Lock()
	waiting := map[string]bool{}
	for _, p := range s.approvals {
		waiting[p.sessionID] = true
		snap.PendingApprovals++
		if snap.ApprovalSessionID == "" && p.sessionID != "" {
			snap.ApprovalSessionID = p.sessionID
		}
	}
	working := false
	for id, ls := range s.byVersta {
		snap.Jobs += ls.workingLocked()
		if ls.running {
			snap.RunningTasks++
			working = working || !waiting[id]
		}
	}
	s.mu.Unlock()

	snap.AgentPID = s.AgentPID()

	if s.host != nil {
		if working {
			set, err := s.host.Settings(ctx)
			snap.KeepAwake = err == nil && set.PreventSleep
		}
		snap.EnabledAutomations += s.host.PendingResumes(ctx)
		if autos, err := s.host.ListAutomations(ctx); err == nil {
			for _, a := range autos.Items {
				if a.Enabled {
					snap.EnabledAutomations++
				}
			}
		}
	}
	return snap
}
