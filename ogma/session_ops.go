package ogma

import (
	"context"
	"encoding/json"
	"errors"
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
// before until, or all of them when it is 0. With summed, next has what
// went on in the old one, background commands included.
func (s *Server) goOn(ctx context.Context, ag *acp.AgentProcess, ls *liveSession, x store.Session, next acp.SessionID, until int64, summed bool) error {
	s.mu.Lock()
	if summed {
		// What it tells of its commands while it opens counts too.
		s.childParent[next] = childLink{parent: ls, state: state.New(next)}
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.childParent, next)
		s.mu.Unlock()
	}()
	opts, err := s.resume(ctx, ag, next, x.Cwd)
	if err != nil {
		return err
	}
	was := x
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
	delete(s.byOgma, old)
	s.byOgma[next] = ls
	ls.ogmaID, ls.state = next, state.New(next)
	ls.state.ConfigOptions = opts
	if summed {
		for i := range ls.jobs {
			ls.jobs[i].in = next
		}
	} else {
		ls.jobs = nil // the old Ogma session took them along
	}
	ls.stale = failed != nil
	ls.lastUsed = time.Now()
	ls.startedTC, ls.endedTC = map[acp.ToolCallID]bool{}, map[acp.ToolCallID]bool{}
	s.mu.Unlock()
	// What the user chose since x was read went to the old Ogma session.
	if now, err := s.host.Session(ctx, x.ID); err != nil || now.Account != was.Account || now.Model != was.Model ||
		now.Effort != was.Effort || now.Mode != was.Mode || now.Agent != was.Agent {
		s.mu.Lock()
		ls.stale = true
		s.mu.Unlock()
	}
	if old != "" && old != next {
		go s.closeOgma(ag, old)
	}
	return nil
}

func (s *Server) compactSession(ctx context.Context, x store.Session, focus string) (retErr error) {
	if x.Engine != "" {
		return s.compactExternalSession(ctx, x, focus)
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return err
	}
	release, err := s.hold(ls)
	if err != nil {
		return err
	}
	defer release()
	_ = s.host.Record(ctx, x.ID, proto.EventTurnStart, proto.TurnStart{Text: "/compact"})
	defer func() {
		var end proto.TurnEnd
		if retErr != nil {
			end.Error = retErr.Error()
		}
		_ = s.host.Record(context.Background(), x.ID, proto.EventTurnEnd, end)
	}()
	params := map[string]any{"sessionId": string(ls.ogmaID)}
	if focus = strings.TrimSpace(focus); focus != "" {
		params["focus"] = focus
	}
	var resp compactReply
	if err := ag.CallExtension(ctx, "_ogma/session/compact", params, &resp); err != nil {
		return err
	}
	if resp.SessionID != "" {
		if err := s.goOn(ctx, ag, ls, x, resp.SessionID, 0, true); err != nil {
			return err
		}
	}
	summary := strings.TrimSpace(resp.Summary)
	if summary == "" {
		summary = "Conversation compacted"
	}
	return s.host.Record(ctx, x.ID, proto.EventCompaction, proto.Compaction{
		Summary: summary,
		Asked:   true,
	})
}

func (s *Server) forkSession(ctx context.Context, id string) (proto.Session, error) {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return proto.Session{}, err
	}
	if x.Engine != "" {
		return s.forkExternalSession(ctx, x)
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
	if err := s.copyLog(ctx, x.ID, newID); err != nil {
		return proto.Session{}, err
	}
	s.registerLive(child, newOgma, opts, nil).stale = failed != nil
	ps := s.host.SessionProto(ctx, child)
	_ = s.host.Record(ctx, newID, proto.EventSession, ps)
	return ps, nil
}

// copyLog gives a fork the log so far. A turn under way goes on in the
// session it was forked from alone, and is stopped in the fork.
func (s *Server) copyLog(ctx context.Context, from, to string) error {
	if err := s.opts.Store.CopyEvents(ctx, from, to); err != nil {
		return err
	}
	turns, err := s.opts.Store.Events(ctx, to, 0, 0, proto.EventTurnStart, proto.EventTurnEnd)
	if err != nil || len(turns) == 0 || turns[len(turns)-1].Type == proto.EventTurnEnd {
		return err
	}
	return errors.Join(
		s.failOpenCalls(ctx, to, "The session was forked before this call finished."),
		s.host.Record(ctx, to, proto.EventTurnEnd, proto.TurnEnd{Stopped: true}),
	)
}

func (s *Server) retitleSession(ctx context.Context, id string) (proto.Session, error) {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return proto.Session{}, err
	}
	if x.Engine != "" {
		return s.retitleExternalSession(ctx, x)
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
	if x, err = s.retitle(ctx, x, resp.Title); err != nil {
		return proto.Session{}, err
	}
	ps := s.host.SessionProto(ctx, x)
	_ = s.host.Record(ctx, x.ID, proto.EventSession, ps)
	return ps, nil
}

// retitle gives x a generated title, unless the user renamed it meanwhile,
// and returns it as it is then.
func (s *Server) retitle(ctx context.Context, x store.Session, title string) (store.Session, error) {
	if title == "" || title == x.Title {
		return x, nil
	}
	if _, err := s.opts.Store.ReplaceTitle(ctx, x.ID, x.Title, title); err != nil {
		return x, err
	}
	return s.host.Session(ctx, x.ID)
}

func (s *Server) cancelSideAsk(sessionID string) {
	s.mu.Lock()
	cancel := s.sideCancel[sessionID]
	delete(s.sideCancel, sessionID)
	s.mu.Unlock()
	if cancel != nil {
		(*cancel)()
	}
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
	runCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	if prev := s.sideCancel[p.SessionID]; prev != nil {
		(*prev)()
	}
	s.sideCancel[p.SessionID] = &cancel
	s.mu.Unlock()
	defer func() {
		cancel()
		s.mu.Lock()
		if s.sideCancel[p.SessionID] == &cancel { // not a later question's
			delete(s.sideCancel, p.SessionID)
		}
		s.mu.Unlock()
	}()
	qid := p.QuestionID
	if qid == "" {
		qid = host.NewID()
	}
	var resp struct {
		Answer string `json:"answer"`
	}
	if err := ag.CallExtension(runCtx, "_ogma/session/side_question", map[string]any{
		"sessionId":  string(ls.ogmaID),
		"question":   p.Text,
		"questionId": qid,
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
		return s.externalContextUsage(ctx, x), nil
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.ContextUsage{}, err
	}
	var resp contextReply
	if err := ag.CallExtension(ctx, "_ogma/context/usage", map[string]any{"sessionId": string(ls.ogmaID)}, &resp); err != nil {
		return proto.ContextUsage{}, err
	}
	return resp.usage(), nil
}

// contextReply is what _ogma/context/usage answers.
type contextReply struct {
	Usage struct {
		ContextWindow                                    int
		Used, System, Tools, Messages, Images, CompactAt int
	} `json:"usage"`
}

func (r contextReply) usage() proto.ContextUsage {
	u := r.Usage
	return proto.ContextUsage{Window: u.ContextWindow, Used: u.Used, System: u.System, Tools: u.Tools,
		Messages: u.Messages, Images: u.Images, CompactAt: u.CompactAt}
}

// compactReply is what _ogma/session/compact answers.
type compactReply struct {
	SessionID acp.SessionID `json:"sessionId"`
	Summary   string        `json:"summary"`
}

// retryNote is what _ogma/session/retry tells.
type retryNote struct {
	SessionID string `json:"sessionId"`
	Attempt   int    `json:"attempt"`
	DelayMS   int64  `json:"delayMs"`
	Error     string `json:"error"`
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
	if x.Engine != "" {
		return s.rewindExternalSession(ctx, x, p)
	}
	ogmaAction := p.Action
	if ogmaAction == "summarize_before" {
		ogmaAction = "summarize"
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
	if len(starts) == 0 {
		return proto.RewindResult{}, proto.Errorf("not_found", "no turns to rewind")
	}
	i := -1
	if p.TurnSeq == 0 {
		i = len(starts) - 1
		p.TurnSeq = starts[i].Seq
	} else {
		i = slices.IndexFunc(starts, func(e store.Event) bool { return e.Seq == p.TurnSeq })
	}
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
		"action":    ogmaAction,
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
	if ogmaAction == "summarize" {
		until = 0 // the turns are summed up, not undone
	}
	if err := s.goOn(ctx, ag, ls, x, resp.SessionID, until, ogmaAction == "summarize"); err != nil {
		return proto.RewindResult{}, err
	}
	if err := s.opts.Store.Truncate(ctx, x.ID, p.TurnSeq); err != nil {
		return proto.RewindResult{}, err
	}
	if ogmaAction == "summarize" {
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
