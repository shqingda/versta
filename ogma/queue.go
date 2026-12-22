package ogma

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// 桌面队列。它只排还没交给智能体的提问：同一目录一次只跑一轮，不同工作树互不等待。
// 内核也有自己的队列，管的是已经送达的消息，两层不重复。
//
// 这里的行先写进数据库再进内存，等智能体收下才删除，所以中途退出也不会丢。

type queuedPrompt struct {
	store.PendingPrompt
	order      uint64
	paused     bool
	steer      bool
	steeringID string
}

func (s *Server) pausedQueue(ctx context.Context, id string) ([]queuedPrompt, error) {
	items, err := s.opts.Store.PendingPrompts(ctx, id)
	if err != nil {
		return nil, err
	}
	q := make([]queuedPrompt, len(items))
	for i, item := range items {
		q[i] = queuedPrompt{PendingPrompt: item, paused: true}
	}
	return q, nil
}

// Directory names are canonicalized by queueDir before taking the lock.
func overlaps(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	sep := string(filepath.Separator)
	a, b = strings.TrimSuffix(a, sep)+sep, strings.TrimSuffix(b, sep)+sep
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func (s *Server) blockerLocked(ls *liveSession) string {
	return s.blockerForLocked(ls, true)
}

func (s *Server) blockerForLocked(ls *liveSession, applyLimit bool) string {
	count, first := 0, ""
	for _, other := range s.byVersta {
		if other == ls || !other.running {
			continue
		}
		if overlaps(ls.cwd, other.cwd) || overlaps(ls.cwd, other.handoffDir) {
			return other.verstaID
		}
		if !other.held {
			count++
			if first == "" || other.verstaID < first {
				first = other.verstaID
			}
		}
	}
	if applyLimit && s.maxConcurrent > 0 && count >= s.maxConcurrent {
		return first
	}
	return ""
}

func (s *Server) queueSnapshotLocked(ls *liveSession) []proto.Queued {
	if len(ls.queue) == 0 {
		return nil
	}
	blocker := s.blockerLocked(ls)
	out := make([]proto.Queued, 0, len(ls.queue))
	for _, q := range ls.queue {
		waiting := blocker
		if q.paused {
			waiting = ""
		}
		out = append(out, proto.Queued{
			Paused:     q.paused,
			WaitingFor: waiting,
			ID:         q.ID,
			Text:       q.Text,
			Images:     len(q.Images),
			Steer:      q.steer,
		})
	}
	return out
}

func (s *Server) emitQueue(verstaID string, items []proto.Queued) {
	s.host.Stream(verstaID, proto.EventQueue, proto.Queue{Items: items})
}

// pauseQueueLocked 让排队的消息留在原处，等用户自己发送或删除。
func (ls *liveSession) pauseQueueLocked() {
	for i := range ls.queue {
		ls.queue[i].paused = true
		ls.queue[i].steer = false
		ls.queue[i].steeringID = ""
	}
}

func (s *Server) popQueuedByIDLocked(ls *liveSession, qid string) (*queuedPrompt, []proto.Queued) {
	for i := range ls.queue {
		if ls.queue[i].ID == qid {
			removed := ls.queue[i]
			ls.queue = append(ls.queue[:i], ls.queue[i+1:]...)
			return &removed, s.queueSnapshotLocked(ls)
		}
	}
	return nil, s.queueSnapshotLocked(ls)
}

func (s *Server) popQueuedBySteeringIDLocked(ls *liveSession, steeringID string) (*queuedPrompt, []proto.Queued) {
	for i := range ls.queue {
		if ls.queue[i].steeringID == steeringID {
			removed := ls.queue[i]
			ls.queue = append(ls.queue[:i], ls.queue[i+1:]...)
			return &removed, s.queueSnapshotLocked(ls)
		}
	}
	return nil, s.queueSnapshotLocked(ls)
}

func (s *Server) editQueue(ctx context.Context, p proto.QueueEdit) error {
	if p.Action == "remove" || p.Action == "edit" {
		// Serialize with resume without starting an agent to edit the queue.
		lock := s.openLock(p.SessionID)
		lock.Lock()
		defer lock.Unlock()
		s.mu.Lock()
		ls := s.byVersta[p.SessionID]
		if ls == nil {
			q, err := s.pausedQueue(ctx, p.SessionID)
			if err != nil {
				s.mu.Unlock()
				return err
			}
			ls = &liveSession{verstaID: p.SessionID, queue: q}
		}
		i := slices.IndexFunc(ls.queue, func(q queuedPrompt) bool { return q.ID == p.ID })
		if i < 0 || ls.queue[i].steer {
			s.mu.Unlock()
			return proto.Errorf("not_found", "prompt no longer waiting")
		}
		if p.Action == "edit" {
			item := ls.queue[i].PendingPrompt
			if strings.TrimSpace(p.Text) == "" && len(item.Images) == 0 {
				s.mu.Unlock()
				return proto.Errorf("bad_request", "empty prompt")
			}
			item.Text = p.Text
			if err := s.opts.Store.UpdatePrompt(ctx, p.SessionID, item); err != nil {
				s.mu.Unlock()
				return err
			}
			ls.queue[i].PendingPrompt = item
			snap := s.queueSnapshotLocked(ls)
			s.mu.Unlock()
			s.emitQueue(p.SessionID, snap)
			return nil
		}
		if err := s.opts.Store.Dequeue(ctx, p.SessionID, p.ID); err != nil {
			s.mu.Unlock()
			return err
		}
		_, snap := s.popQueuedByIDLocked(ls, p.ID)
		s.mu.Unlock()
		s.emitQueue(p.SessionID, snap)
		return nil
	}
	if p.Action != "steer" && p.Action != "resume" {
		return proto.Errorf("bad_request", "unknown queue action %q", p.Action)
	}
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return err
	}
	ag, ls, err := s.promptSession(ctx, x)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if p.Action == "resume" {
		for i := range ls.queue {
			if ls.queue[i].paused {
				s.queueOrder++
				ls.queue[i].order = s.queueOrder
				ls.queue[i].paused = false
			}
		}
		snap := s.queueSnapshotLocked(ls)
		s.mu.Unlock()
		s.emitQueue(p.SessionID, snap)
		s.drainAvailable()
		return nil
	}
	i := slices.IndexFunc(ls.queue, func(q queuedPrompt) bool { return q.ID == p.ID })
	if i < 0 {
		s.mu.Unlock()
		return proto.Errorf("not_found", "no queued prompt %s", p.ID)
	}
	target := ls.queue[i]
	if target.steer {
		s.mu.Unlock()
		return proto.Errorf("bad_request", "prompt already sending")
	}
	if !ls.running {
		if s.blockerLocked(ls) != "" {
			s.mu.Unlock()
			return errTurnRunning
		}
		_, snap := s.popQueuedByIDLocked(ls, p.ID)
		s.startQueuedLocked(ls, target, snap)
		return nil
	}
	if len(target.Images) > 0 {
		s.mu.Unlock()
		return proto.Errorf("bad_request", "a prompt with images waits for the next turn")
	}
	link := ls.codex
	if ls.engine != "" && link == nil {
		s.mu.Unlock()
		return proto.Errorf("bad_request", "this agent takes the prompt in its next turn")
	}
	ls.queue[i].steer = true
	snap := s.queueSnapshotLocked(ls)
	s.mu.Unlock()
	s.emitQueue(p.SessionID, snap)
	if link != nil {
		err = s.steerCodex(ctx, link, ls, target)
	} else {
		err = s.sendSteer(ctx, ag, ls, ls.ogmaID, target.ID, target.Text)
	}
	if err != nil {
		s.unsteer(ls, target.ID)
		if target.paused {
			return err
		}
	}
	return nil
}

func (s *Server) drainNextQueued(ls *liveSession, endedCleanly bool) {
	s.mu.Lock()
	if s.byVersta[ls.verstaID] != ls {
		s.mu.Unlock()
		return
	}
	var snap []proto.Queued
	if !endedCleanly && len(ls.queue) > 0 {
		ls.pauseQueueLocked()
		snap = s.queueSnapshotLocked(ls)
	}
	s.mu.Unlock()
	if snap != nil {
		s.emitQueue(ls.verstaID, snap)
	}
	s.drainAvailable()
}

// A released slot may unblock several unrelated directories. Always pick
// the oldest eligible prompt and recheck reservations after each start.
func (s *Server) drainAvailable() {
	for {
		s.mu.Lock()
		var owner *liveSession
		idx := -1
		for _, other := range s.byVersta {
			if other.running || len(other.queue) == 0 || s.blockerLocked(other) != "" {
				continue
			}
			for i, q := range other.queue {
				if q.steer || q.paused {
					continue
				}
				if owner == nil || q.order < owner.queue[idx].order {
					owner, idx = other, i
				}
				break
			}
		}
		if owner == nil {
			s.mu.Unlock()
			return
		}
		next := owner.queue[idx]
		owner.queue = slices.Delete(owner.queue, idx, idx+1)
		s.startQueuedLocked(owner, next, s.queueSnapshotLocked(owner))
	}
}

// startQueuedLocked takes ownership of the lock. The row stays on disk
// until Ogma accepts the prompt, so an interrupted handoff is recoverable.
func (s *Server) startQueuedLocked(ls *liveSession, next queuedPrompt, snap []proto.Queued) {
	ls.beginTurnLocked()
	verstaID := ls.verstaID
	waiting := map[string][]proto.Queued{}
	for id, other := range s.byVersta {
		if other != ls && len(other.queue) > 0 {
			waiting[id] = s.queueSnapshotLocked(other)
		}
	}
	s.mu.Unlock()
	for id, q := range waiting {
		s.emitQueue(id, q)
	}
	s.emitQueue(verstaID, snap)
	go func() {
		ctx := context.Background()
		var ag *acp.AgentProcess
		var err error
		if x, gone := s.host.Session(ctx, verstaID); gone == nil {
			err = folderThere(x.Cwd)
		}
		if err == nil && ls.engine == "" {
			ag, err = s.ensureAgent(ctx)
		}
		if err == nil {
			err = s.dispatchPrompt(ctx, ag, ls, verstaID, next.Text, next.Images, next.CommandID, "")
		}
		if err == nil {
			_ = s.opts.Store.Dequeue(ctx, verstaID, next.ID)
			return
		}
		s.mu.Lock()
		next.paused = true
		if now := s.byVersta[verstaID]; now == ls {
			ls.queue = append([]queuedPrompt{next}, ls.queue...)
		} else if now == nil {
			// Ogma exited: the session is no longer live, but what waits for it
			// still shows, as it is on disk.
			gone := &liveSession{verstaID: verstaID}
			gone.queue, _ = s.pausedQueue(ctx, verstaID)
			snap := s.queueSnapshotLocked(gone)
			s.mu.Unlock()
			s.emitQueue(verstaID, snap)
			s.failTurn(ls, err)
			return
		} else if !slices.ContainsFunc(now.queue, func(q queuedPrompt) bool { return q.ID == next.ID }) {
			now.queue = append([]queuedPrompt{next}, now.queue...)
			snap := s.queueSnapshotLocked(now)
			s.mu.Unlock()
			s.emitQueue(verstaID, snap)
			s.failTurn(ls, err)
			return
		}
		s.mu.Unlock()
		s.failTurn(ls, err)
	}()
}

// hold keeps prompts waiting while the session's conversation is replaced,
// which no turn may run during; release lets the next one go.
func (s *Server) hold(ls *liveSession) (release func(), err error) {
	return s.holdMove(ls, "")
}

func (s *Server) holdMove(ls *liveSession, target string) (release func(), err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ls.running || s.blockerForLocked(ls, false) != "" {
		return nil, errTurnRunning
	}
	if target != "" && s.blockerForLocked(&liveSession{cwd: target}, false) != "" {
		return nil, errTurnRunning
	}
	ls.running, ls.held, ls.handoffDir = true, true, target
	return func() {
		s.mu.Lock()
		ls.running, ls.held, ls.handoffDir = false, false, ""
		s.mu.Unlock()
		s.drainAvailable()
	}, nil
}
