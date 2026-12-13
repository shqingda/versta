package ogma

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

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

// An agent may write at any point in a turn. Independent worktrees
// have different directories and need not wait for each other.
func (s *Server) blockerLocked(ls *liveSession) string {
	for _, other := range s.byVersta {
		if other != ls && other.running && (other.cwd == ls.cwd || other.handoffDir != "" && other.handoffDir == ls.cwd) {
			return other.verstaID
		}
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
			WaitingFor: waiting,
			ID:         q.ID,
			Text:       q.Text,
			Images:     len(q.Images),
			Steer:      q.steer,
		})
	}
	return out
}

func (s *Server) emitQueue(verstaID string, items, returned []proto.Queued) {
	s.host.Stream(verstaID, proto.EventQueue, proto.Queue{
		Items:    items,
		Returned: returned,
	})
}

func (s *Server) prompt(ctx context.Context, p proto.Prompt, cmdID string) (proto.PromptResult, error) {
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return proto.PromptResult{}, err
	}
	if p.Compact {
		return proto.PromptResult{}, s.compactSession(ctx, x)
	}
	ag, ls, err := s.promptSession(ctx, x)
	if err != nil {
		return proto.PromptResult{}, err
	}

	s.mu.Lock()
	if ls.running || s.blockerLocked(ls) != "" {
		s.queueOrder++
		qid := host.NewID()
		item := queuedPrompt{
			PendingPrompt: store.PendingPrompt{ID: qid, Text: p.Text, Images: p.Images, CommandID: cmdID},
			order:         s.queueOrder,
			steer:         ls.engine == "" && ls.running && !ls.held && p.Steer && len(p.Images) == 0,
		}
		if err := s.opts.Store.Enqueue(ctx, x.ID, item.PendingPrompt); err != nil {
			s.mu.Unlock()
			return proto.PromptResult{}, err
		}
		ls.queue = append(ls.queue, item)
		snap := s.queueSnapshotLocked(ls)
		ogmaID := ls.ogmaID
		s.mu.Unlock()
		s.emitQueue(x.ID, snap, nil)
		if item.steer {
			if err := s.sendSteer(ctx, ag, ls, ogmaID, qid, p.Text); err != nil {
				s.unsteer(ls, qid)
			}
		}
		return proto.PromptResult{Queued: true, ID: qid}, nil
	}
	ls.running = true
	ls.seenRun = false
	ls.textBuf.Reset()
	ls.thinkBuf.Reset()
	ls.usage = proto.Usage{}
	s.mu.Unlock()

	if err := s.dispatchPrompt(ctx, ag, ls, x.ID, p.Text, p.Images, cmdID, ""); err != nil {
		s.failTurn(ls, err)
		return proto.PromptResult{}, err
	}
	return proto.PromptResult{}, nil
}

// failTurn ends a turn whose prompt never got to Ogma; what waited goes
// back to the user. A turn already ended, by a crash say, stays as it is.
func (s *Server) failTurn(ls *liveSession, err error) {
	s.mu.Lock()
	was := ls.running
	ls.running = false
	s.mu.Unlock()
	if was {
		_ = s.host.Record(context.Background(), ls.verstaID, proto.EventTurnEnd, proto.TurnEnd{Error: err.Error()})
	}
	s.drainNextQueued(ls, false)
}

func (s *Server) dispatchPrompt(ctx context.Context, ag *acp.AgentProcess, ls *liveSession, verstaID, text string, images []proto.Image, cmdID, label string) error {
	if label == "" {
		label = text
	}
	_ = s.host.Record(ctx, verstaID, proto.EventTurnStart, proto.TurnStart{Text: label})
	parts := make([]proto.Part, 0, 1+len(images))
	if text != "" {
		parts = append(parts, proto.Part{Text: label})
	}
	s.mu.Lock()
	shells := s.shells[verstaID]
	delete(s.shells, verstaID)
	s.mu.Unlock()

	promptText := text
	if len(shells) > 0 {
		var sb strings.Builder
		for _, sh := range shells {
			sb.WriteString("[User ran: !")
			sb.WriteString(sh.Command)
			sb.WriteString("]\n")
			sb.WriteString(sh.Output)
			if !strings.HasSuffix(sh.Output, "\n") {
				sb.WriteByte('\n')
			}
			sb.WriteByte('\n')
		}
		sb.WriteString(text)
		promptText = sb.String()
	}

	blocks := make([]acp.ContentBlock, 0, 1+len(images))
	if promptText != "" {
		blocks = append(blocks, acp.TextBlock(promptText))
	}
	for i := range images {
		img := images[i]
		parts = append(parts, proto.Part{Image: &img})
		blocks = append(blocks, acp.ImageBlock(base64.StdEncoding.EncodeToString(img.Data), acp.MediaType(img.MediaType)))
	}
	_ = s.host.Record(ctx, verstaID, proto.EventMessage, proto.Message{Role: proto.User, Parts: parts})

	if ls.engine != "" {
		return s.beginExternal(ctx, ls, promptText, images)
	}
	err := s.settle(ctx, ag, ls)
	req := &acp.PromptRequest{
		SessionID: ls.ogmaID,
		Prompt:    blocks,
	}
	if cmdID != "" {
		req.IdempotencyKey = acp.Ptr(acp.IdempotencyKey(cmdID))
	}
	for attempt := 0; err == nil; attempt++ {
		_, err = ag.Prompt(ctx, req)
		if err == nil || attempt == 2 || !strings.Contains(err.Error(), "Session is running elsewhere") {
			break
		}
		select {
		case <-time.After(200 * time.Millisecond):
			err = nil
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	if err != nil && len(shells) > 0 {
		// The output of the user's commands goes with the next prompt instead.
		s.mu.Lock()
		s.shells[verstaID] = append(shells, s.shells[verstaID]...)
		s.mu.Unlock()
	}
	return err
}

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
	s.emitQueue(ls.verstaID, snap, nil)
	if !running {
		s.drainNextQueued(ls, true) // the turn ended meanwhile
	}
}

func (s *Server) finishSteer(ctx context.Context, verstaID string, item queuedPrompt, state string, snap []proto.Queued) {
	if state == "inserted" {
		_ = s.opts.Store.Dequeue(context.Background(), verstaID, item.ID)
		s.emitQueue(verstaID, snap, nil)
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
	s.emitQueue(verstaID, snap, nil)
}

func (s *Server) editQueue(ctx context.Context, p proto.QueueEdit) error {
	if p.Action == "remove" {
		// Serialize with resume, without starting an agent just to delete a row.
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
		if err := s.opts.Store.Dequeue(ctx, p.SessionID, p.ID); err != nil {
			s.mu.Unlock()
			return err
		}
		removed, snap := s.popQueuedByIDLocked(ls, p.ID)
		s.mu.Unlock()
		if removed == nil {
			return proto.Errorf("not_found", "no queued prompt %s", p.ID)
		}
		s.emitQueue(p.SessionID, snap, nil)
		return nil
	}
	if p.Action != "steer" {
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
	if ls.engine != "" || len(target.Images) > 0 {
		s.mu.Unlock()
		return proto.Errorf("bad_request", "a prompt with images waits for the next turn")
	}
	ls.queue[i].steer = true
	snap := s.queueSnapshotLocked(ls)
	s.mu.Unlock()
	s.emitQueue(p.SessionID, snap, nil)
	if err := s.sendSteer(ctx, ag, ls, ls.ogmaID, target.ID, target.Text); err != nil {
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
	if !endedCleanly && len(ls.queue) > 0 {
		for i := range ls.queue {
			ls.queue[i].paused = true
			ls.queue[i].steer = false
			ls.queue[i].steeringID = ""
		}
		snap := s.queueSnapshotLocked(ls)
		s.mu.Unlock()
		s.emitQueue(ls.verstaID, snap, nil)
		s.mu.Lock()
	}
	if ls.running || s.blockerLocked(ls) != "" {
		s.mu.Unlock()
		return
	}
	var owner *liveSession
	idx := -1
	for _, other := range s.byVersta {
		if other.cwd != ls.cwd {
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

// startQueuedLocked takes ownership of the lock. The row stays on disk
// until Ogma accepts the prompt, so an interrupted handoff is recoverable.
func (s *Server) startQueuedLocked(ls *liveSession, next queuedPrompt, snap []proto.Queued) {
	ls.running = true
	ls.seenRun = false
	ls.textBuf.Reset()
	ls.thinkBuf.Reset()
	ls.usage = proto.Usage{}
	verstaID := ls.verstaID
	waiting := map[string][]proto.Queued{}
	for id, other := range s.byVersta {
		if other != ls && other.cwd == ls.cwd && len(other.queue) > 0 {
			waiting[id] = s.queueSnapshotLocked(other)
		}
	}
	s.mu.Unlock()
	for id, q := range waiting {
		s.emitQueue(id, q, nil)
	}
	s.emitQueue(verstaID, snap, nil)
	go func() {
		ctx := context.Background()
		var ag *acp.AgentProcess
		var err error
		if ls.engine == "" {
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
		ls.queue = append([]queuedPrompt{next}, ls.queue...)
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
	if ls.running || s.blockerLocked(ls) != "" {
		return nil, errTurnRunning
	}
	if target != "" && s.blockerLocked(&liveSession{cwd: target}) != "" {
		return nil, errTurnRunning
	}
	source := ls.cwd
	ls.running, ls.held, ls.handoffDir = true, true, target
	return func() {
		s.mu.Lock()
		ls.running, ls.held, ls.handoffDir = false, false, ""
		var waiting *liveSession
		for _, other := range s.byVersta {
			if other.cwd != ls.cwd && (other.cwd == source || target != "" && other.cwd == target) && len(other.queue) > 0 {
				waiting = other
				break
			}
		}
		s.mu.Unlock()
		s.drainNextQueued(ls, true)
		if waiting != nil {
			s.drainNextQueued(waiting, true)
		}
	}, nil
}

// pastSession is an Ogma session a Versta session went on from: Ogma
// compacts and rewinds into a new one, and the old one keeps the edits its
// turns made. Until is when the turns that were dropped began, in Unix
// milliseconds, 0 when none was.
type pastSession struct {
	ID    acp.SessionID `json:"id"`
	Until int64         `json:"until,omitempty"`
}

func pastKey(verstaID string) string { return "ogma-past:" + verstaID }

// past lists the Ogma sessions before the session's present one.
func (s *Server) past(ctx context.Context, verstaID string) []pastSession {
	var out []pastSession
	if b, err := s.opts.Store.Setting(ctx, pastKey(verstaID)); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

// goOn has the session go on in the Ogma session next, with the turns
// before until, or all of them when it is 0.
func (s *Server) goOn(ctx context.Context, ag *acp.AgentProcess, ls *liveSession, x store.Session, next acp.SessionID, until int64) error {
	opts, err := s.resume(ctx, ag, next, x.Cwd)
	if err != nil {
		return err
	}
	opts, failed := s.configure(ctx, ag, next, opts, &x)
	s.mu.Lock()
	old := ls.ogmaID
	s.mu.Unlock()
	past := s.past(ctx, x.ID)
	for i := range past {
		if until != 0 && (past[i].Until == 0 || past[i].Until > until) {
			past[i].Until = until
		}
	}
	b, _ := json.Marshal(append(past, pastSession{old, until}))
	if err := s.opts.Store.SetSetting(ctx, pastKey(x.ID), b); err != nil {
		return err
	}
	if err := s.opts.Store.SetOgmaSession(ctx, x.ID, string(next)); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.byOgma, old)
	s.byOgma[next] = ls
	ls.ogmaID, ls.state = next, state.New(next)
	ls.state.ConfigOptions = opts
	ls.stale = failed != nil
	ls.startedTC, ls.endedTC = map[acp.ToolCallID]bool{}, map[acp.ToolCallID]bool{}
	return nil
}

func (s *Server) compactSession(ctx context.Context, x store.Session) error {
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return err
	}
	release, err := s.hold(ls)
	if err != nil {
		return err
	}
	defer release()
	var resp struct {
		SessionID acp.SessionID `json:"sessionId"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/compact", map[string]any{
		"sessionId": string(ls.ogmaID),
	}, &resp); err != nil {
		return err
	}
	if resp.SessionID != "" {
		if err := s.goOn(ctx, ag, ls, x, resp.SessionID, 0); err != nil {
			return err
		}
	}
	return s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{
		Summary: "Conversation compacted",
		Asked:   true,
	})
}

func (s *Server) forkSession(ctx context.Context, id string) (proto.Session, error) {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return proto.Session{}, err
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.Session{}, err
	}
	// A worktree stays the session's own; its fork works in the repository.
	cwd := x.Cwd
	if repo, ok := s.host.WorktreeRepo(ctx, x.ID); ok {
		cwd = repo
	}
	newOgma, err := s.branch(ctx, ag, ls.ogmaID, cwd)
	if err != nil {
		return proto.Session{}, err
	}
	opts, err := s.resume(ctx, ag, newOgma, cwd)
	if err != nil {
		return proto.Session{}, err
	}
	opts, failed := s.configure(ctx, ag, newOgma, opts, &x)
	newID := host.NewID()
	child := store.Session{
		ID:          newID,
		Title:       x.Title,
		Cwd:         cwd,
		Account:     x.Account,
		Model:       x.Model,
		Effort:      x.Effort,
		Mode:        x.Mode,
		Agent:       x.Agent,
		ParentID:    x.ID,
		OgmaSession: string(newOgma),
	}
	if err := s.opts.Store.CreateSession(ctx, child); err != nil {
		return proto.Session{}, err
	}
	// Versta's log too, so the fork shows the turns so far.
	if err := s.opts.Store.CopyEvents(ctx, x.ID, newID); err != nil {
		return proto.Session{}, err
	}
	s.registerLive(child, newOgma, opts, nil).stale = failed != nil
	ps := s.host.SessionProto(ctx, child)
	_ = s.host.Record(ctx, newID, proto.EventSession, ps)
	return ps, nil
}

func (s *Server) retitleSession(ctx context.Context, id string) (proto.Session, error) {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return proto.Session{}, err
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.Session{}, err
	}
	var resp struct {
		Title string `json:"title"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/retitle", map[string]any{
		"sessionId": string(ls.ogmaID),
	}, &resp); err != nil {
		return proto.Session{}, err
	}
	if resp.Title != "" && resp.Title != x.Title {
		x.Title = resp.Title
		if err := s.opts.Store.UpdateSession(ctx, x); err != nil {
			return proto.Session{}, err
		}
	}
	ps := s.host.SessionProto(ctx, x)
	_ = s.host.Record(ctx, x.ID, proto.EventSession, ps)
	return ps, nil
}

func (s *Server) sideAsk(ctx context.Context, p proto.SideAsk) (proto.SideAskResult, error) {
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return proto.SideAskResult{}, err
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.SideAskResult{}, err
	}
	var resp struct {
		Answer string `json:"answer"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/side_question", map[string]any{
		"sessionId": string(ls.ogmaID),
		"question":  p.Text,
	}, &resp); err != nil {
		return proto.SideAskResult{}, err
	}
	return proto.SideAskResult{Answer: resp.Answer}, nil
}

func (s *Server) contextUsage(ctx context.Context, id string) (proto.ContextUsage, error) {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return proto.ContextUsage{}, err
	}
	if x.Engine != "" {
		return proto.ContextUsage{}, nil
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.ContextUsage{}, err
	}
	var resp struct {
		Usage struct {
			ContextWindow                                    int
			Used, System, Tools, Messages, Images, CompactAt int
		} `json:"usage"`
	}
	if err := ag.CallExtension(ctx, "_ogma/context/usage", map[string]any{"sessionId": string(ls.ogmaID)}, &resp); err != nil {
		return proto.ContextUsage{}, err
	}
	u := resp.Usage
	return proto.ContextUsage{Window: u.ContextWindow, Used: u.Used, System: u.System, Tools: u.Tools,
		Messages: u.Messages, Images: u.Images, CompactAt: u.CompactAt}, nil
}

func (s *Server) fetchSuggestion(verstaID string, ogmaID acp.SessionID) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return
	}
	var resp struct {
		Suggestion *string `json:"suggestion"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/suggest", map[string]any{
		"sessionId": string(ogmaID),
	}, &resp); err != nil {
		return
	}
	if resp.Suggestion != nil && strings.TrimSpace(*resp.Suggestion) != "" {
		s.host.Stream(verstaID, proto.EventSuggestion, proto.Suggestion{Text: *resp.Suggestion})
	}
}

func (s *Server) rewindSession(ctx context.Context, p proto.Rewind) (proto.RewindResult, error) {
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return proto.RewindResult{}, err
	}
	if p.Action == "summarize_before" {
		return proto.RewindResult{}, proto.Errorf("bad_request", "summarize_before is not supported with Ogma")
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.RewindResult{}, err
	}
	release, err := s.hold(ls)
	if err != nil {
		return proto.RewindResult{}, err
	}
	defer release()
	starts, err := s.opts.Store.Events(ctx, x.ID, 0, 0, proto.EventTurnStart)
	if err != nil {
		return proto.RewindResult{}, err
	}
	i := slices.IndexFunc(starts, func(e store.Event) bool { return e.Seq == p.TurnSeq })
	if i < 0 {
		return proto.RewindResult{}, proto.Errorf("not_found", "no turn %d", p.TurnSeq)
	}
	began := starts[i].At.UnixMilli()
	var start proto.TurnStart
	_ = json.Unmarshal(starts[i].Data, &start)

	var fp struct {
		Points []forkPoint `json:"points"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/fork_points", map[string]any{
		"sessionId": string(ls.ogmaID),
	}, &fp); err != nil {
		return proto.RewindResult{}, err
	}
	beforeSeq := promptOf(fp.Points, starts, i)
	if beforeSeq == 0 {
		return proto.RewindResult{}, proto.Errorf("not_found", "the conversation no longer has this prompt: it was compacted since, or never reached the model")
	}

	var resp struct {
		RolledBack []string `json:"rolledBack"`
		Conflict   *struct {
			Path string `json:"path"`
		} `json:"conflict"`
		SessionID acp.SessionID `json:"sessionId"`
	}
	// The edits' files are known by the log before the session goes on.
	log := &changeSet{ag: ag, ogmaID: ls.ogmaID}
	if err := ag.CallExtension(ctx, "_ogma/session/rewind", map[string]any{
		"sessionId": string(ls.ogmaID),
		"beforeSeq": beforeSeq,
		"action":    p.Action,
	}, &resp); err != nil {
		return proto.RewindResult{}, err
	}
	out := proto.RewindResult{TurnSeq: p.TurnSeq, Action: p.Action}
	if len(resp.RolledBack) > 0 {
		if all, err := log.list(ctx); err == nil {
			out.Paths = changePaths(all, resp.RolledBack)
		}
	}
	if resp.Conflict != nil {
		// The conversation stays as it is, in Ogma too.
		out.Conflicts = []string{resp.Conflict.Path}
		return out, nil
	}
	if resp.SessionID == "" {
		return out, nil
	}
	until := began
	if p.Action == "summarize" {
		until = 0 // the turns are summed up, not undone
	}
	if err := s.goOn(ctx, ag, ls, x, resp.SessionID, until); err != nil {
		return proto.RewindResult{}, err
	}
	if err := s.opts.Store.Truncate(ctx, x.ID, p.TurnSeq); err != nil {
		return proto.RewindResult{}, err
	}
	if p.Action == "summarize" {
		_ = s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{
			Summary: "Conversation summarized from rewind point",
			Partial: true,
		})
	} else {
		out.Prompt = start.Text
	}
	return out, nil
}

// forkPoint is a message of the user's that Ogma can go back to.
type forkPoint struct {
	Seq       int64   `json:"seq"`
	Timestamp float64 `json:"timestamp"` // Unix milliseconds
}

// promptOf finds the prompt of the turn starts[i] among points: the first
// message between the start of that turn and of the next. Turns may have
// none, or several, with what was steered in, so positions say nothing.
// It is 0 when Ogma has none.
func promptOf(points []forkPoint, starts []store.Event, i int) int64 {
	from, to := float64(starts[i].At.UnixMilli()), math.Inf(1)
	if i+1 < len(starts) {
		to = float64(starts[i+1].At.UnixMilli())
	}
	var found forkPoint
	for _, p := range points {
		if p.Timestamp >= from && p.Timestamp < to && (found.Seq == 0 || p.Seq < found.Seq) {
			found = p
		}
	}
	return found.Seq
}
