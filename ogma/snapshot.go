package ogma

import (
	"context"
	"time"

	"github.com/shqingda/versta/proto"
)

// 会话当前的样子：列表、打开时的快照，以及是否在运行。

func (s *Server) isRunning(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ls := s.byVersta[sessionID]
	return ls != nil && ls.running
}

// inTurn tells whether a turn runs, not counting what else holds the
// session; see hold.
func (s *Server) inTurn(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ls := s.byVersta[sessionID]
	return ls != nil && ls.running && !ls.held
}

func (s *Server) sessionState(sessionID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.approvals {
		if p.sessionID == sessionID {
			return "wait"
		}
	}
	if ls := s.byVersta[sessionID]; ls != nil && ls.running {
		return "run"
	}
	return ""
}

func (s *Server) listSessions(ctx context.Context) ([]proto.Session, error) {
	xs, err := s.opts.Store.Sessions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]proto.Session, 0, len(xs))
	for _, x := range xs {
		ps := s.host.SessionProto(ctx, x)
		ps.State, ps.Jobs = s.sessionState(x.ID), s.jobsOf(x.ID)
		out = append(out, ps)
	}
	return out, nil
}

func (s *Server) getSession(ctx context.Context, id string) (proto.Snapshot, error) {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return proto.Snapshot{}, err
	}
	rev, err := s.opts.Store.Revision(ctx, id)
	if err != nil {
		return proto.Snapshot{}, err
	}
	s.mu.Lock()
	running := false
	var lastActivity time.Time
	var queued []proto.Queued
	if ls := s.byVersta[id]; ls != nil {
		running = ls.running
		lastActivity = ls.lastActivity()
		queued = s.queueSnapshotLocked(ls)
	} else {
		q, err := s.pausedQueue(ctx, id)
		if err != nil {
			s.mu.Unlock()
			return proto.Snapshot{}, err
		}
		queued = s.queueSnapshotLocked(&liveSession{queue: q})
	}
	var pending []proto.Approval
	for _, p := range s.approvals {
		if p.sessionID == id {
			pending = append(pending, p.approval)
		}
	}
	s.mu.Unlock()
	images, err := s.host.DraftImages(ctx, id)
	if err != nil {
		return proto.Snapshot{}, err
	}
	draft, base, err := s.opts.Store.DraftSnapshot(ctx, id)
	if err != nil {
		return proto.Snapshot{}, err
	}
	return proto.Snapshot{
		DraftBase:      base,
		DraftImages:    images,
		Session:        s.host.SessionProto(ctx, x),
		Revision:       rev,
		Running:        running,
		LastActivityAt: lastActivity,
		Queued:         queued,
		Approvals:      pending,
		Draft:          draft,
	}, nil
}
