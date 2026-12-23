package ogma

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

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

// canSteer reports whether an agent takes a prompt into its running turn.
func canSteer(engine string) bool { return engine == "" || engine == "codex" || engine == "grok" }

// steerQueued has a queued prompt join the running turn. An agent refuses it
// until its turn is under way: it is offered again until then. Once the turn
// is over, the prompt waits for the next one like any other.
func (s *Server) steerQueued(ctx context.Context, ag *acp.AgentProcess, ls *liveSession, item queuedPrompt) {
	wait := 100 * time.Millisecond
	for {
		s.mu.Lock()
		i := slices.IndexFunc(ls.queue, func(q queuedPrompt) bool { return q.ID == item.ID })
		if i < 0 || !ls.queue[i].steer {
			s.mu.Unlock()
			return // stopped, or taken back
		}
		// In the order they were sent.
		behind := slices.ContainsFunc(ls.queue[:i], func(q queuedPrompt) bool { return q.steer && q.steeringID == "" })
		running, ogmaID, link, interject := ls.running, ls.ogmaID, ls.codex, ls.interject
		s.mu.Unlock()
		if !running {
			break
		}
		var err error
		switch {
		case behind:
			err = errNotStarted
		case ls.engine == "":
			var text string
			if text, err = s.steerText(ls.verstaID, item); err == nil {
				err = s.sendSteer(ctx, ag, ls, ogmaID, item.ID, text)
			}
		case link != nil:
			err = s.steerTaken(ctx, ls, item, link.steer(ctx, item.Text, item.Images))
		case interject != nil:
			var text string
			if text, err = s.steerText(ls.verstaID, item); err == nil {
				err = s.steerTaken(ctx, ls, item, interject(ctx, text))
			}
		default:
			err = errNotStarted
		}
		if err == nil {
			return
		}
		if ctx.Err() != nil || strings.Contains(strings.ToLower(err.Error()), "method not found") {
			break
		}
		time.Sleep(wait)
		wait = min(2*wait, time.Second)
	}
	s.unsteer(ls, item.ID)
}

var errNotStarted = errors.New("the turn has not started yet")

// steerText is a prompt for an agent that takes only text into a running
// turn: what is attached it reads from disk.
func (s *Server) steerText(session string, item queuedPrompt) (string, error) {
	parts := []string{}
	if item.Text != "" {
		parts = append(parts, item.Text)
	}
	for _, a := range item.Images {
		if a.IsImage() || !isText(a) {
			if err := s.keepFile(session, &a); err != nil {
				return "", err
			}
		}
		if a.IsImage() {
			parts = append(parts, fmt.Sprintf("[Attached image %q at %s: read the file to see it]", a.Name, a.Path))
		} else {
			parts = append(parts, formatFileAttachment(a))
		}
	}
	return strings.Join(parts, "\n\n"), nil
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
		m := proto.Text(proto.User, item.Text)
		if len(item.Images) > 0 {
			m.Parts = slices.DeleteFunc(m.Parts, func(p proto.Part) bool { return p.Text == "" })
			for i := range item.Images {
				m.Parts = append(m.Parts, proto.Part{Image: &item.Images[i]})
			}
		}
		_ = s.host.Record(ctx, verstaID, proto.EventMessage, m)
		return
	}
	// The turn ended without taking it: it is still the user's message, and
	// next in line.
	s.mu.Lock()
	ls := s.byVersta[verstaID]
	idle := false
	if ls != nil {
		item.steer, item.steeringID = false, ""
		ls.queue = slices.Insert(ls.queue, 0, item)
		snap, idle = s.queueSnapshotLocked(ls), !ls.running
	}
	s.mu.Unlock()
	s.emitQueue(verstaID, snap)
	if idle {
		s.drainAvailable()
	}
}

// steerTaken takes a prompt out of the queue once an agent, whose answer is
// refused, has it. Codex and Grok answer when they have taken the input.
func (s *Server) steerTaken(ctx context.Context, ls *liveSession, item queuedPrompt, refused error) error {
	if refused != nil {
		return refused
	}
	s.mu.Lock()
	removed, snap := s.popQueuedByIDLocked(ls, item.ID)
	verstaID, said := ls.verstaID, ls.keepSaid
	s.mu.Unlock()
	if removed != nil {
		if said != nil {
			said() // what the agent said before goes on record before
		}
		s.finishSteer(ctx, verstaID, *removed, "inserted", snap)
	}
	return nil
}
