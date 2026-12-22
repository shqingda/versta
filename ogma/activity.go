package ogma

import (
	"context"
)

// ActivitySnapshot captures live daemon activity and exit blockers from ogma.Server.
type ActivitySnapshot struct {
	RunningTasks       int
	PendingApprovals   int
	EnabledAutomations int
	AgentPID           int
	ApprovalSessionID  string
}

// ActivitySnapshot reports live running turns, pending approvals, enabled
// automations, and the current Ogma subprocess PID for daemon lifecycle management.
func (s *Server) ActivitySnapshot(ctx context.Context) ActivitySnapshot {
	var snap ActivitySnapshot

	s.mu.Lock()
	for _, ls := range s.byVersta {
		if ls.running {
			snap.RunningTasks++
		}
	}
	for _, p := range s.approvals {
		snap.PendingApprovals++
		if snap.ApprovalSessionID == "" && p.sessionID != "" {
			snap.ApprovalSessionID = p.sessionID
		}
	}
	s.mu.Unlock()

	snap.AgentPID = s.AgentPID()

	if s.host != nil {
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
