package ogma

import (
	"context"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/proto"
)

// 运行中插话。插话先排进桌面队列再交给 Ogma，
// Ogma 的“已插入”通知可能早于请求的回应到达，两种先后都要处理。

func (s *Server) sendSteer(ctx context.Context, ag *acp.AgentProcess, ls *liveSession, ogmaID acp.SessionID, qid, text string) error {
	var resp struct {
		SteeringID string `json:"steeringId"`
	}
	err := ag.CallExtension(ctx, "_ogma/session/steer", map[string]any{
		"sessionId": string(ogmaID),
		"text":      text,
	}, &resp)
	if err != nil {
		return err
	}
	// _ogma/session/steered may arrive before the steer response.
	s.mu.Lock()
	settledState, alreadySettled := ls.settledSteers[resp.SteeringID]
	if alreadySettled {
		delete(ls.settledSteers, resp.SteeringID)
		removed, snap := s.popQueuedByIDLocked(ls, qid)
		verstaID := ls.verstaID
		s.mu.Unlock()
		if removed != nil {
			s.finishSteer(ctx, verstaID, *removed, settledState, snap)
		}
		return nil
	}
	for i := range ls.queue {
		if ls.queue[i].ID == qid {
			ls.queue[i].steeringID = resp.SteeringID
			break
		}
	}
	s.mu.Unlock()
	return nil
}

// unsteer has a queued prompt that could not go into the running turn, as
// when it was just ending, wait for the next one.
func (s *Server) unsteer(ls *liveSession, qid string) {
	s.mu.Lock()
	for i := range ls.queue {
		if ls.queue[i].ID == qid {
			ls.queue[i].steer, ls.queue[i].steeringID = false, ""
		}
	}
	snap, running := s.queueSnapshotLocked(ls), ls.running
	s.mu.Unlock()
	s.emitQueue(ls.verstaID, snap)
	if !running {
		s.drainNextQueued(ls, true) // the turn ended meanwhile
	}
}

func (s *Server) finishSteer(ctx context.Context, verstaID string, item queuedPrompt, state string, snap []proto.Queued) {
	if state == "inserted" {
		_ = s.opts.Store.Dequeue(context.Background(), verstaID, item.ID)
		s.emitQueue(verstaID, snap)
		_ = s.host.Record(ctx, verstaID, proto.EventMessage, proto.Text(proto.User, item.Text))
		return
	}
	// A rejected steer is still the user's pending message.
	s.mu.Lock()
	if ls := s.byVersta[verstaID]; ls != nil {
		item.steer, item.steeringID, item.paused = false, "", true
		ls.queue = append(ls.queue, item)
		snap = s.queueSnapshotLocked(ls)
	}
	s.mu.Unlock()
	s.emitQueue(verstaID, snap)
}

// steerCodex puts a queued prompt into the running Codex turn. Codex answers
// once it has taken the input, so the prompt leaves the queue then; refused,
// it waits for the next turn like any other.
func (s *Server) steerCodex(ctx context.Context, link *codexLink, ls *liveSession, item queuedPrompt) error {
	if err := link.steer(ctx, item.Text); err != nil {
		return err
	}
	s.mu.Lock()
	removed, snap := s.popQueuedByIDLocked(ls, item.ID)
	verstaID := ls.verstaID
	s.mu.Unlock()
	if removed != nil {
		s.finishSteer(ctx, verstaID, *removed, "inserted", snap)
	}
	return nil
}
