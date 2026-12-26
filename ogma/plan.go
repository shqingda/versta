package ogma

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func (s *Server) readPlan(ctx context.Context, id string) (proto.Plan, error) {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return proto.Plan{}, err
	}
	if x.Engine != "" {
		return s.externalPlan(ctx, x)
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return proto.Plan{}, err
	}
	return s.planSnapshot(ctx, ag, ls)
}

func (s *Server) planSnapshot(ctx context.Context, ag *acp.AgentProcess, ls *liveSession) (proto.Plan, error) {
	var reply struct {
		Active bool
		Plan   *struct {
			ID, Title, Validation string
			Steps                 []string
		}
		Progress, List *struct {
			PlanID string
			Steps  []proto.PlanStep
		}
	}
	s.mu.Lock()
	remote, running := ls.ogmaID, ls.running && !ls.held
	s.mu.Unlock()
	if err := ag.CallExtension(ctx, "_ogma/plan/get", map[string]any{"sessionId": remote}, &reply); err != nil {
		return proto.Plan{}, err
	}
	// A list was made after any plan there is: Ogma drops it for a new one.
	if l := reply.List; l != nil && !reply.Active {
		return proto.Plan{ID: l.PlanID, List: true, Approved: true, Steps: l.Steps}, nil
	}
	if reply.Plan == nil {
		return proto.Plan{}, nil
	}
	v := proto.Plan{ID: reply.Plan.ID, Title: reply.Plan.Title, Validation: reply.Plan.Validation}
	if p := reply.Progress; !reply.Active && p != nil && p.PlanID == v.ID {
		v.Approved, v.Steps = true, p.Steps
	} else {
		for _, text := range reply.Plan.Steps {
			v.Steps = append(v.Steps, proto.PlanStep{Text: text, Status: "pending"})
		}
	}
	if v.Approved && !running && !v.Complete() {
		v.Pause = &proto.PlanPause{Kind: "unknown"}
		if st, err := s.opts.Store.ReadPlanState(ctx, ls.verstaID); err == nil && st.PlanID == v.ID && st.Pause != nil {
			v.Pause = st.Pause
		}
		v.Pause.StepIndex, v.Pause.StepText = inferPauseStep(v.Steps)
	}
	return v, nil
}

func (s *Server) planAction(ctx context.Context, p proto.PlanAction, cmdID string) error {
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return err
	}
	if x.Engine != "" {
		return s.externalPlanAction(ctx, x, p, cmdID)
	}
	ag, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return err
	}
	lock := s.openLock(x.ID)
	lock.Lock()
	defer lock.Unlock()
	s.mu.Lock()
	if ls.running || s.blockerLocked(ls) != "" {
		s.mu.Unlock()
		return errTurnRunning
	}
	ls.running, ls.held = true, true
	remote := ls.ogmaID
	s.mu.Unlock()
	dispatched := false
	defer func() {
		if !dispatched {
			s.mu.Lock()
			ls.running, ls.held = false, false
			s.mu.Unlock()
			s.drainNextQueued(ls, true)
		}
	}()
	plan, err := s.planSnapshot(ctx, ag, ls)
	if err != nil {
		return err
	}
	if plan.ID == "" || plan.ID != p.PlanID {
		return proto.Errorf("conflict", "review the current plan")
	}

	var prompt, label string
	switch p.Action {
	case "approve":
		if plan.Approved || x.Agent != proto.AgentPlan {
			return proto.Errorf("conflict", "not a pending plan")
		}
		var reply struct {
			Prompt        string
			ConfigOptions []acp.SessionConfigOption
		}
		if err := ag.CallExtension(ctx, "_ogma/plan/approve", map[string]any{"sessionId": remote, "planId": p.PlanID}, &reply); err != nil {
			return err
		}
		// Approval already turned off read-only mode. A second config toggle
		// would clear the approved steps in Ogma.
		s.mu.Lock()
		ls.state.ConfigOptions = reply.ConfigOptions
		s.mu.Unlock()
		if x, err = s.opts.Store.PatchSession(ctx, x.ID, store.SessionPatch{Agent: new(string)}); err != nil {
			return err
		}
		if err := s.host.Record(ctx, x.ID, proto.EventSession, s.host.SessionProto(ctx, x)); err != nil {
			return err
		}
		if err := s.opts.Store.SavePlanState(ctx, x.ID, store.PlanStateRecord{PlanID: plan.ID}); err != nil {
			return err
		}
		prompt = reply.Prompt
		label = locales.TaskApprove()

	case "resume":
		if !plan.Approved || plan.Complete() {
			return proto.Errorf("conflict", "not an unfinished plan")
		}
		s.clearPlanPause(ctx, x.ID)
		prompt = buildResumePrompt(plan)
		label = locales.TaskResume()

	default:
		return proto.Errorf("bad_request", "unknown plan action")
	}

	s.mu.Lock()
	ls.held = false
	ls.usage = proto.Usage{}
	ls.turnTokens, ls.haveTokens = proto.Usage{}, false
	ls.markActivity(time.Now())
	s.mu.Unlock()
	dispatched = true
	if err := s.dispatchPrompt(ctx, ag, ls, x.ID, prompt, nil, cmdID, locales.Labeled(label, plan.Title)); err != nil {
		s.failTurn(ls, err)
		return err
	}
	return nil
}

func buildResumePrompt(plan proto.Plan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Continue approved plan %s. Check the current files first. Resume unfinished work without repeating completed steps. Use update_plan_step with the same plan_id before and after each step.\n%s\n", plan.ID, plan.Title)
	for i, step := range plan.Steps {
		fmt.Fprintf(&b, "%d. [%s] %s %s\n", i+1, step.Status, step.Text, step.Note)
	}
	return b.String() + "Validation: " + plan.Validation
}

func inferPauseStep(steps []proto.PlanStep) (int, string) {
	for i, st := range steps {
		if st.Status == "in_progress" {
			return i + 1, st.Text
		}
	}
	for i, st := range steps {
		if st.Status != "completed" {
			return i + 1, st.Text
		}
	}
	return 0, ""
}

func (s *Server) lastTurnStartSeq(ctx context.Context, sessionID string) int64 {
	evs, err := s.opts.Store.Events(ctx, sessionID, 0, 0, proto.EventTurnStart)
	if err != nil || len(evs) == 0 {
		return 0
	}
	return evs[len(evs)-1].Seq
}

// recordPlanPause persists durable interruption metadata when a session has an
// approved tracked plan. Calling this before recording EventTurnEnd guarantees
// clients waking up on turn.end observe the durable pause reason without races.
func (s *Server) recordPlanPause(ctx context.Context, sessionID, kind, reason string, turnSeq int64) {
	if s.opts.Store == nil || sessionID == "" {
		return
	}
	st, err := s.opts.Store.ReadPlanState(ctx, sessionID)
	if err != nil || st.PlanID == "" {
		return
	}
	if kind == "" {
		kind = "unknown"
	}
	st.Pause = &proto.PlanPause{
		Kind:    kind,
		Reason:  strings.TrimSpace(reason),
		TurnSeq: turnSeq,
		At:      time.Now(),
	}
	_ = s.opts.Store.SavePlanState(ctx, sessionID, st)
}

func (s *Server) clearPlanPause(ctx context.Context, sessionID string) {
	if s.opts.Store == nil || sessionID == "" {
		return
	}
	st, err := s.opts.Store.ReadPlanState(ctx, sessionID)
	if err != nil || st.PlanID == "" || st.Pause == nil {
		return
	}
	st.Pause = nil
	_ = s.opts.Store.SavePlanState(ctx, sessionID, st)
}
