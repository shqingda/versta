package ogma

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/llm"
	"github.com/shqingda/versta/proto"
)

type queuedPrompt struct {
	id         string
	text       string
	images     []llm.Image
	steer      bool
	steeringID string
	cmdID      string
}

func (s *Server) queueSnapshotLocked(ls *liveSession) []proto.Queued {
	if len(ls.queue) == 0 {
		return nil
	}
	out := make([]proto.Queued, 0, len(ls.queue))
	for _, q := range ls.queue {
		out = append(out, proto.Queued{
			ID:     q.id,
			Text:   q.text,
			Images: len(q.images),
			Steer:  q.steer,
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
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.PromptResult{}, err
	}

	s.mu.Lock()
	running := ls.running
	if running {
		qid := host.NewID()
		item := queuedPrompt{
			id:     qid,
			text:   p.Text,
			images: p.Images,
			steer:  p.Steer,
			cmdID:  cmdID,
		}
		if p.Steer {
			ls.queue = append(ls.queue, item)
			snap := s.queueSnapshotLocked(ls)
			ogmaID := ls.ogmaID
			s.mu.Unlock()
			s.emitQueue(x.ID, snap, nil)
			if err := s.sendSteer(ctx, ag, ls, ogmaID, qid, p.Text); err != nil {
				s.removeQueuedItem(ls, qid)
				return proto.PromptResult{}, err
			}
			return proto.PromptResult{Queued: true, ID: qid}, nil
		}
		ls.queue = append(ls.queue, item)
		snap := s.queueSnapshotLocked(ls)
		s.mu.Unlock()
		s.emitQueue(x.ID, snap, nil)
		return proto.PromptResult{Queued: true, ID: qid}, nil
	}
	ls.running = true
	ls.seenRun = false
	ls.textBuf.Reset()
	ls.thinkBuf.Reset()
	ls.usage = llm.Usage{}
	s.mu.Unlock()

	if err := s.dispatchPrompt(ctx, ag, ls, x.ID, p.Text, p.Images, cmdID); err != nil {
		s.mu.Lock()
		ls.running = false
		s.mu.Unlock()
		_ = s.host.Record(ctx, x.ID, proto.EventTurnEnd, proto.TurnEnd{Error: err.Error()})
		return proto.PromptResult{}, err
	}
	return proto.PromptResult{}, nil
}

func (s *Server) dispatchPrompt(ctx context.Context, ag *acp.AgentProcess, ls *liveSession, verstaID, text string, images []llm.Image, cmdID string) error {
	_ = s.host.Record(ctx, verstaID, proto.EventTurnStart, proto.TurnStart{Text: text})
	parts := make([]llm.Part, 0, 1+len(images))
	if text != "" {
		parts = append(parts, llm.Part{Text: text})
	}
	s.mu.Lock()
	shells := ls.pendingShell
	ls.pendingShell = nil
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
		parts = append(parts, llm.Part{Image: &img})
		blocks = append(blocks, acp.ImageBlock(base64.StdEncoding.EncodeToString(img.Data), acp.MediaType(img.MediaType)))
	}
	_ = s.host.Record(ctx, verstaID, proto.EventMessage, llm.Message{Role: llm.User, Parts: parts})

	req := &acp.PromptRequest{
		SessionID: ls.ogmaID,
		Prompt:    blocks,
	}
	if cmdID != "" {
		req.IdempotencyKey = acp.Ptr(acp.IdempotencyKey(cmdID))
	}
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		_, err = ag.Prompt(ctx, req)
		if err == nil || !strings.Contains(err.Error(), "Session is running elsewhere") {
			break
		}
		select {
		case <-time.After(200 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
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
		if ls.queue[i].id == qid {
			ls.queue[i].steeringID = resp.SteeringID
			break
		}
	}
	s.mu.Unlock()
	return nil
}

func (s *Server) popQueuedByIDLocked(ls *liveSession, qid string) (*queuedPrompt, []proto.Queued) {
	for i := range ls.queue {
		if ls.queue[i].id == qid {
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

func (s *Server) removeQueuedItem(ls *liveSession, qid string) {
	s.mu.Lock()
	_, snap := s.popQueuedByIDLocked(ls, qid)
	verstaID := ls.verstaID
	s.mu.Unlock()
	s.emitQueue(verstaID, snap, nil)
}

func (s *Server) finishSteer(ctx context.Context, verstaID string, item queuedPrompt, state string, snap []proto.Queued) {
	if state == "inserted" {
		s.emitQueue(verstaID, snap, nil)
		_ = s.host.Record(ctx, verstaID, proto.EventMessage, llm.Text(llm.User, item.text))
		return
	}
	s.emitQueue(verstaID, snap, []proto.Queued{{ID: item.id, Text: item.text, Images: len(item.images), Steer: true}})
}

func (s *Server) editQueue(ctx context.Context, p proto.QueueEdit) error {
	s.mu.Lock()
	ls := s.byVersta[p.SessionID]
	if ls == nil {
		s.mu.Unlock()
		return proto.Errorf("not_found", "no active session %s", p.SessionID)
	}
	switch p.Action {
	case "remove":
		removed, snap := s.popQueuedByIDLocked(ls, p.ID)
		verstaID := ls.verstaID
		s.mu.Unlock()
		if removed == nil {
			return proto.Errorf("not_found", "no queued prompt %s", p.ID)
		}
		s.emitQueue(verstaID, snap, nil)
		return nil
	case "steer":
		var target *queuedPrompt
		for i := range ls.queue {
			if ls.queue[i].id == p.ID {
				ls.queue[i].steer = true
				cp := ls.queue[i]
				target = &cp
				break
			}
		}
		if target == nil {
			s.mu.Unlock()
			return proto.Errorf("not_found", "no queued prompt %s", p.ID)
		}
		snap := s.queueSnapshotLocked(ls)
		ogmaID := ls.ogmaID
		verstaID := ls.verstaID
		s.mu.Unlock()
		s.emitQueue(verstaID, snap, nil)
		ag, err := s.ensureAgent(ctx)
		if err != nil {
			return err
		}
		return s.sendSteer(ctx, ag, ls, ogmaID, target.id, target.text)
	default:
		s.mu.Unlock()
		return proto.Errorf("bad_request", "unknown queue action %q", p.Action)
	}
}

func (s *Server) drainNextQueued(ls *liveSession, endedCleanly bool) {
	s.mu.Lock()
	if !endedCleanly {
		if len(ls.queue) == 0 {
			s.mu.Unlock()
			return
		}
		returned := s.queueSnapshotLocked(ls)
		ls.queue = nil
		verstaID := ls.verstaID
		s.mu.Unlock()
		s.emitQueue(verstaID, nil, returned)
		return
	}
	// Find next non-steer queued prompt.
	idx := -1
	for i := range ls.queue {
		if !ls.queue[i].steer {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		return
	}
	next := ls.queue[idx]
	ls.queue = append(ls.queue[:idx], ls.queue[idx+1:]...)
	snap := s.queueSnapshotLocked(ls)
	ls.running = true
	ls.seenRun = false
	ls.textBuf.Reset()
	ls.thinkBuf.Reset()
	ls.usage = llm.Usage{}
	verstaID := ls.verstaID
	s.mu.Unlock()

	s.emitQueue(verstaID, snap, nil)
	go func() {
		ctx := context.Background()
		ag, err := s.ensureAgent(ctx)
		if err != nil {
			s.mu.Lock()
			ls.running = false
			s.mu.Unlock()
			_ = s.host.Record(ctx, verstaID, proto.EventTurnEnd, proto.TurnEnd{Error: err.Error()})
			return
		}
		if err := s.dispatchPrompt(ctx, ag, ls, verstaID, next.text, next.images, next.cmdID); err != nil {
			s.mu.Lock()
			ls.running = false
			s.mu.Unlock()
			_ = s.host.Record(ctx, verstaID, proto.EventTurnEnd, proto.TurnEnd{Error: err.Error()})
		}
	}()
}

func (s *Server) switchOgmaSession(ctx context.Context, ag *acp.AgentProcess, verstaID string, oldOgma acp.SessionID, newOgma acp.SessionID, cwd, mode string) error {
	if _, err := ag.ResumeSession(ctx, &acp.ResumeSessionRequest{
		SessionID:  newOgma,
		Cwd:        acp.AbsolutePath(cwd),
		MCPServers: []acp.MCPServer{},
	}); err != nil {
		return fmt.Errorf("ogma: session/resume: %w", err)
	}
	if mode != "" && mode != "ask" {
		_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(newOgma, "mode", acp.SessionConfigValueID(mode)))
	}
	if err := s.opts.Store.SetOgmaSession(ctx, verstaID, string(newOgma)); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.byOgma, oldOgma)
	s.mu.Unlock()
	s.registerLive(verstaID, newOgma, cwd, mode)
	return nil
}

func (s *Server) compactSession(ctx context.Context, x store.Session) error {
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return err
	}
	var resp struct {
		SessionID string `json:"sessionId"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/compact", map[string]any{
		"sessionId": string(ls.ogmaID),
	}, &resp); err != nil {
		return err
	}
	if resp.SessionID != "" {
		if err := s.switchOgmaSession(ctx, ag, x.ID, ls.ogmaID, acp.SessionID(resp.SessionID), x.Cwd, x.Mode); err != nil {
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
	var resp struct {
		SessionID string `json:"sessionId"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/fork", map[string]any{
		"sessionId": string(ls.ogmaID),
	}, &resp); err != nil {
		return proto.Session{}, err
	}
	newOgma := acp.SessionID(resp.SessionID)
	if _, err := ag.ResumeSession(ctx, &acp.ResumeSessionRequest{
		SessionID:  newOgma,
		Cwd:        acp.AbsolutePath(x.Cwd),
		MCPServers: []acp.MCPServer{},
	}); err != nil {
		return proto.Session{}, fmt.Errorf("ogma: session/resume forked: %w", err)
	}
	if x.Mode != "" && x.Mode != "ask" {
		_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(newOgma, "mode", acp.SessionConfigValueID(x.Mode)))
	}
	newID := host.NewID()
	child := store.Session{
		ID:          newID,
		Title:       x.Title,
		Cwd:         x.Cwd,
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
	// Copy Versta's display log so the forked session shows prior turns immediately.
	if evs, err := s.opts.Store.Events(ctx, x.ID, 0, 2000); err == nil {
		for _, ev := range evs {
			_, _ = s.opts.Store.Append(ctx, newID, ev.Type, ev.Data)
		}
	}
	s.registerLive(newID, newOgma, x.Cwd, x.Mode)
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
	// Map Versta's TurnSeq to Ogma's beforeSeq using fork_points.
	turns, err := s.opts.Store.Events(ctx, x.ID, 0, 2000, proto.EventTurnStart)
	if err != nil {
		return proto.RewindResult{}, err
	}
	turnIdx := -1
	var turnText string
	for i, ev := range turns {
		if ev.Seq == p.TurnSeq {
			turnIdx = i
			var ts proto.TurnStart
			_ = json.Unmarshal(ev.Data, &ts)
			turnText = ts.Text
			break
		}
	}
	if turnIdx < 0 {
		return proto.RewindResult{}, proto.Errorf("not_found", "no turn %d", p.TurnSeq)
	}
	var fp struct {
		Points []struct {
			Seq  int64  `json:"seq"`
			Text string `json:"text"`
		} `json:"points"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/fork_points", map[string]any{
		"sessionId": string(ls.ogmaID),
	}, &fp); err != nil {
		return proto.RewindResult{}, err
	}
	if len(fp.Points) == 0 {
		return proto.RewindResult{}, proto.Errorf("not_found", "no fork points in Ogma")
	}
	// fork_points are newest-first; reverse index into chronological order.
	beforeSeq := fp.Points[len(fp.Points)-1].Seq
	chronIdx := len(fp.Points) - 1 - turnIdx
	if chronIdx >= 0 && chronIdx < len(fp.Points) {
		beforeSeq = fp.Points[chronIdx].Seq
	} else {
		for _, pt := range fp.Points {
			if pt.Text == turnText {
				beforeSeq = pt.Seq
				break
			}
		}
	}

	var resp struct {
		RolledBack []string `json:"rolledBack"`
		Conflict   *struct {
			Path    string `json:"path"`
			Message string `json:"message"`
		} `json:"conflict"`
		SessionID string `json:"sessionId"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/rewind", map[string]any{
		"sessionId": string(ls.ogmaID),
		"beforeSeq": beforeSeq,
		"action":    p.Action,
	}, &resp); err != nil {
		return proto.RewindResult{}, err
	}
	out := proto.RewindResult{
		TurnSeq: p.TurnSeq,
		Action:  p.Action,
	}
	if resp.Conflict != nil {
		out.Conflicts = []string{resp.Conflict.Path}
	}
	if resp.SessionID != "" {
		if err := s.switchOgmaSession(ctx, ag, x.ID, ls.ogmaID, acp.SessionID(resp.SessionID), x.Cwd, x.Mode); err != nil {
			return proto.RewindResult{}, err
		}
		if p.Action == "conversation" || p.Action == "both" {
			_ = s.opts.Store.Truncate(ctx, x.ID, p.TurnSeq)
			out.Prompt = turnText
		} else if p.Action == "summarize" {
			_ = s.opts.Store.Truncate(ctx, x.ID, p.TurnSeq)
			_ = s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{
				Summary: "Conversation summarized from rewind point",
				Partial: true,
			})
		}
	}
	return out, nil
}

type ogmaChange struct {
	ChangeID   string `json:"changeId"`
	Path       string `json:"path"`
	Operation  string `json:"operation"`
	State      string `json:"state"`
	RunID      string `json:"runId"`
	ToolCallID string `json:"toolCallId"`
}

func (s *Server) listOgmaChanges(ctx context.Context, ag *acp.AgentProcess, ogmaID acp.SessionID) ([]ogmaChange, error) {
	var all []ogmaChange
	cursor := ""
	for {
		params := map[string]any{"sessionId": string(ogmaID)}
		if cursor != "" {
			params["cursor"] = cursor
		}
		var resp struct {
			Changes    []ogmaChange `json:"changes"`
			NextCursor string       `json:"nextCursor"`
		}
		if err := ag.CallExtension(ctx, "_ogma/changes/list", params, &resp); err != nil {
			return nil, err
		}
		all = append(all, resp.Changes...)
		if resp.NextCursor == "" {
			break
		}
		cursor = resp.NextCursor
	}
	return all, nil
}

func (s *Server) changesList(ctx context.Context, sessionID string) ([]proto.ChangeTurn, error) {
	x, err := s.host.Session(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return nil, err
	}
	changes, err := s.listOgmaChanges(ctx, ag, ls.ogmaID)
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		return []proto.ChangeTurn{}, nil
	}
	// Group changes by runId (falling back to turn 1).
	order := []string{}
	byRun := map[string][]ogmaChange{}
	for _, c := range changes {
		key := c.RunID
		if key == "" {
			key = "run-1"
		}
		if _, ok := byRun[key]; !ok {
			order = append(order, key)
		}
		byRun[key] = append(byRun[key], c)
	}
	turns, _ := s.opts.Store.Events(ctx, x.ID, 0, 2000, proto.EventTurnStart)
	out := make([]proto.ChangeTurn, 0, len(order))
	for i, key := range order {
		seq := int64(i + 1)
		if i < len(turns) {
			seq = turns[i].Seq
		}
		seen := map[string]bool{}
		var files []proto.ChangeFile
		for _, c := range byRun[key] {
			if seen[c.Path] {
				continue
			}
			seen[c.Path] = true
			files = append(files, proto.ChangeFile{Path: c.Path})
		}
		out = append(out, proto.ChangeTurn{TurnSeq: seq, Files: files})
	}
	return out, nil
}

func (s *Server) changesDiff(ctx context.Context, q proto.ChangeQuery) (proto.ChangeDiff, error) {
	x, err := s.host.Session(ctx, q.SessionID)
	if err != nil {
		return proto.ChangeDiff{}, err
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.ChangeDiff{}, err
	}
	changes, err := s.listOgmaChanges(ctx, ag, ls.ogmaID)
	if err != nil {
		return proto.ChangeDiff{}, err
	}
	var targetID string
	for i := len(changes) - 1; i >= 0; i-- {
		if changes[i].Path == q.Path {
			targetID = changes[i].ChangeID
			break
		}
	}
	if targetID == "" {
		return proto.ChangeDiff{}, proto.Errorf("not_found", "no change for %s", q.Path)
	}
	var resp struct {
		Diff struct {
			Patch *struct {
				Text string `json:"text"`
			} `json:"patch"`
		} `json:"diff"`
	}
	if err := ag.CallExtension(ctx, "_ogma/changes/diff", map[string]any{
		"sessionId": string(ls.ogmaID),
		"changeId":  targetID,
	}, &resp); err != nil {
		return proto.ChangeDiff{}, err
	}
	after := ""
	if resp.Diff.Patch != nil {
		after = resp.Diff.Patch.Text
	}
	return proto.ChangeDiff{Path: q.Path, After: &after}, nil
}

func (s *Server) changesApply(ctx context.Context, q proto.ChangeQuery, redo bool) (proto.ChangeResult, error) {
	x, err := s.host.Session(ctx, q.SessionID)
	if err != nil {
		return proto.ChangeResult{}, err
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.ChangeResult{}, err
	}
	changes, err := s.listOgmaChanges(ctx, ag, ls.ogmaID)
	if err != nil {
		return proto.ChangeResult{}, err
	}
	var targets []ogmaChange
	for _, c := range changes {
		if q.Path != "" && c.Path != q.Path {
			continue
		}
		targets = append(targets, c)
	}
	method := "_ogma/changes/rollback"
	eventType := proto.EventChangesReverted
	if redo {
		method = "_ogma/changes/redo"
		eventType = proto.EventChangesRedone
	}
	res := proto.ChangeResult{TurnSeq: q.TurnSeq, Path: q.Path}
	seen := map[string]bool{}
	if !redo {
		// Rollback in reverse order (newest first).
		for i := len(targets) - 1; i >= 0; i-- {
			c := targets[i]
			if err := ag.CallExtension(ctx, method, map[string]any{
				"sessionId": string(ls.ogmaID),
				"changeId":  c.ChangeID,
			}, nil); err != nil {
				res.Conflicts = append(res.Conflicts, c.Path)
				continue
			}
			if !seen[c.Path] {
				seen[c.Path] = true
				res.Paths = append(res.Paths, c.Path)
			}
		}
	} else {
		for _, c := range targets {
			if err := ag.CallExtension(ctx, method, map[string]any{
				"sessionId": string(ls.ogmaID),
				"changeId":  c.ChangeID,
			}, nil); err != nil {
				res.Conflicts = append(res.Conflicts, c.Path)
				continue
			}
			if !seen[c.Path] {
				seen[c.Path] = true
				res.Paths = append(res.Paths, c.Path)
			}
		}
	}
	_ = s.host.Record(ctx, x.ID, eventType, res)
	return res, nil
}
