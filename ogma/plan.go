package ogma

import (
	"context"
	"fmt"
	"strings"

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
		Progress *struct {
			PlanID             string
			Steps              []proto.PlanStep
			Unassigned         proto.Evidence
			EvidenceIncomplete bool
		}
	}
	s.mu.Lock()
	remote := ls.ogmaID
	s.mu.Unlock()
	if err := ag.CallExtension(ctx, "_ogma/plan/get", map[string]any{"sessionId": remote}, &reply); err != nil {
		return proto.Plan{}, err
	}
	if reply.Plan == nil {
		return proto.Plan{}, nil
	}
	v := proto.Plan{ID: reply.Plan.ID, Title: reply.Plan.Title, Validation: reply.Plan.Validation}
	if p := reply.Progress; !reply.Active && p != nil && p.PlanID == v.ID {
		v.Approved = true
		v.Steps, v.Unassigned, v.Incomplete = p.Steps, p.Unassigned, p.EvidenceIncomplete
		accepted, err := s.opts.Store.Setting(ctx, store.AcceptedPlanKey(ls.verstaID))
		if err != nil {
			return proto.Plan{}, err
		}
		v.Accepted = string(accepted) == v.ID && v.Complete()
	} else {
		for _, text := range reply.Plan.Steps {
			v.Steps = append(v.Steps, proto.PlanStep{Text: text, Status: "pending"})
		}
	}
	return v, nil
}

func (s *Server) planAction(ctx context.Context, p proto.PlanAction, cmdID string) error {
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return err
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
	if plan.ID == "" || plan.ID != p.PlanID || plan.Accepted {
		return proto.Errorf("conflict", "review the current plan")
	}
	var prompt string
	switch p.Action {
	case "approve":
		if plan.Approved || x.Agent != proto.AgentPlan {
			return proto.Errorf("conflict", "not a pending plan")
		}
		var reply struct {
			Prompt        string
			ConfigOptions []acp.SessionConfigOption
		}
		if err := ag.CallExtension(ctx, "_ogma/plan/approve", map[string]any{"sessionId": ls.ogmaID, "planId": p.PlanID}, &reply); err != nil {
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
		prompt = reply.Prompt
	case "resume":
		if !plan.Approved {
			return proto.Errorf("conflict", "plan requires approval")
		}
		var b strings.Builder
		fmt.Fprintf(&b, "Continue approved plan %s. Check the current files first. Resume unfinished work without repeating completed actions. Use update_plan_step with the same plan_id before and after each step. Verify the result and explain any blockers.\n%s\n", plan.ID, plan.Title)
		for i, step := range plan.Steps {
			fmt.Fprintf(&b, "%d. [%s] %s %s\n", i+1, step.Status, step.Text, step.Note)
		}
		prompt = b.String() + "Validation: " + plan.Validation
	case "accept":
		if !plan.Complete() {
			return proto.Errorf("conflict", "unfinished plan")
		}
		return s.opts.Store.SetSetting(ctx, store.AcceptedPlanKey(x.ID), []byte(plan.ID))
	default:
		return proto.Errorf("bad_request", "unknown plan action")
	}
	s.mu.Lock()
	ls.held = false
	ls.usage = proto.Usage{}
	ls.turnTokens, ls.haveTokens = proto.Usage{}, false
	s.mu.Unlock()
	dispatched = true
	label := locales.TaskApprove()
	if p.Action == "resume" {
		label = locales.TaskResume()
	}
	if err := s.dispatchPrompt(ctx, ag, ls, x.ID, prompt, nil, cmdID, label+" · "+plan.Title); err != nil {
		s.failTurn(ls, err)
		return err
	}
	return nil
}
