package ogma

import (
	"context"
	"crypto/rand"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// 外部 Agent 的计划。它们各写各的，没有共同的格式：计划取自规划那一轮的回复，
// 批准后的进度取自 Agent 自己的待办清单。结束一轮不能证明任何步骤已完成。

// agentTodo is a row of the list an agent keeps of its work: ACP and Claude
// Code call its text content, Codex step.
type agentTodo struct {
	Content, Step, Status string
}

var (
	planNumber  = regexp.MustCompile(`^(\d{1,2})[.)、]\s*(.+)`)
	planBullet  = regexp.MustCompile(`^[-*+]\s+(?:\[[ xX]\]\s+)?(.+)`)
	planHeading = regexp.MustCompile(`^#{1,6}\s+(.+)`)
)

// parsePlan reads the title and the steps of a plan in Markdown: its longest
// numbered list or, only where the agent itself says that it is a plan
// (sure), its bullets, or all of it as one step.
func parsePlan(text string, sure bool) (title string, steps []string) {
	var run, bullets []string
	fenced := false
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, " \t\r\n")
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced || line == "" {
			continue
		}
		if m := planHeading.FindStringSubmatch(line); m != nil {
			if title == "" {
				title = plainText(m[1])
			}
			continue
		}
		if m := planNumber.FindStringSubmatch(line); m != nil {
			if m[1] == "1" {
				run = nil
			}
			run = append(run, plainText(m[2]))
			if len(run) > len(steps) {
				steps = run
			}
		} else if m := planBullet.FindStringSubmatch(line); m != nil {
			bullets = append(bullets, plainText(m[1]))
		}
	}
	if !sure && !slices.ContainsFunc(steps, func(step string) bool {
		return !strings.HasSuffix(step, "?") && !strings.HasSuffix(step, "？")
	}) {
		return "", nil // questions to the user
	}
	if len(steps) == 0 && sure {
		if steps = bullets; len(steps) == 0 {
			if first, _, _ := strings.Cut(strings.TrimSpace(text), "\n"); first != "" {
				steps = []string{plainText(strings.TrimLeft(first, "# "))}
			}
		}
	}
	return title, steps
}

func plainText(s string) string {
	return strings.TrimSpace(strings.NewReplacer("**", "", "`", "").Replace(s))
}

// externalPlan is the plan last made in a session of an external agent.
func (s *Server) externalPlan(ctx context.Context, x store.Session) (proto.Plan, error) {
	st, err := s.opts.Store.ReadPlanState(ctx, x.ID)
	if err != nil || st.Plan == nil || !st.Plan.Approved && x.Agent != proto.AgentPlan {
		return proto.Plan{}, err // given up: planning was turned off
	}
	return *st.Plan, nil
}

func (s *Server) saveExternalPlan(ctx context.Context, id string, plan *proto.Plan) {
	if err := s.opts.Store.SavePlanState(ctx, id, store.PlanStateRecord{PlanID: plan.ID, Plan: plan}); err == nil {
		s.host.Stream(id, proto.EventPlanChanged, struct{}{})
	}
}

// workedPlan is the approved plan the running turn t works on, nil for none.
func (t *externalTurn) workedPlan(ctx context.Context) *proto.Plan {
	st, err := t.s.opts.Store.ReadPlanState(ctx, t.x.ID)
	if err != nil || st.Plan == nil || !st.Plan.Approved || st.Plan.Pause != nil || st.Plan.Complete() && st.Plan.TurnSeq > 0 {
		return nil
	}
	if st.Plan.List && !t.listed {
		return nil // of an earlier turn
	}
	return st.Plan
}

// progress takes what the agent says of its own list as how far its plan is.
// A list of another length is how the agent divided the work: it replaces
// the steps. Without a plan, the list is shown for itself.
func (t *externalTurn) progress(todos []agentTodo) {
	if len(todos) == 0 {
		return
	}
	ctx := context.Background()
	plan := t.workedPlan(ctx)
	if plan == nil {
		if t.x.Agent == proto.AgentPlan {
			return
		}
		if old, err := t.s.externalPlan(ctx, t.x); err != nil || old.ID != "" && !old.List && !old.Complete() {
			return // the user may still go on with that one
		}
		plan = &proto.Plan{ID: rand.Text(), List: true, Approved: true}
	}
	t.listed = true
	steps := make([]proto.PlanStep, len(todos))
	for i, todo := range todos {
		steps[i] = proto.PlanStep{Text: or(todo.Content, todo.Step), Status: "pending"}
		if !plan.List && len(todos) == len(plan.Steps) {
			steps[i].Text = plan.Steps[i].Text
		}
		switch strings.ToLower(strings.ReplaceAll(todo.Status, "_", "")) {
		case "inprogress":
			steps[i].Status = "in_progress"
		case "completed":
			steps[i].Status = "completed"
		case "cancelled", "canceled":
			steps[i].Status = "cancelled"
		case "blocked", "skipped", "failed":
			steps[i].Status = strings.ToLower(todo.Status)
		}
	}
	if slices.Equal(steps, plan.Steps) {
		return
	}
	plan.Steps = steps
	t.s.saveExternalPlan(ctx, t.x.ID, plan)
}

// endExternalPlan keeps the plan that the turn made, or how the turn left the
// one it worked on. Keep unfinished reported steps resumable. For agents
// without a progress channel, end the turn with no invented step results.
func (s *Server) endExternalPlan(ctx context.Context, t *externalTurn, end proto.TurnEnd) {
	if t.x.Agent == proto.AgentPlan {
		if end.Stopped || end.Error != "" {
			return
		}
		title, steps := parsePlan(or(t.plan, t.answer.String()), t.plan != "")
		if len(steps) == 0 {
			return
		}
		plan := &proto.Plan{ID: rand.Text(), Title: or(title, locales.Plan())}
		for _, text := range steps {
			plan.Steps = append(plan.Steps, proto.PlanStep{Text: text, Status: "pending"})
		}
		s.saveExternalPlan(ctx, t.x.ID, plan)
		return
	}
	plan := t.workedPlan(ctx)
	if plan == nil {
		return
	}
	plan.TurnSeq = s.lastTurnStartSeq(ctx, t.x.ID)
	switch {
	case plan.List: // as the agent left it
	case end.Stopped:
		plan.Pause = &proto.PlanPause{Kind: "cancelled"}
	case end.Error != "":
		plan.Pause = &proto.PlanPause{Kind: "error", Reason: end.Error}
	case end.Limit || end.StopReason == "max_turn_requests":
		plan.Pause = &proto.PlanPause{Kind: "step_limit"}
	case end.StopReason == "max_tokens" || end.StopReason == "refusal":
		plan.Pause = &proto.PlanPause{Kind: end.StopReason}
	case plan.Complete():
	case t.listed:
		plan.Pause = &proto.PlanPause{Kind: "turn_ended"}
	default:
		for i := range plan.Steps {
			if st := &plan.Steps[i]; st.Status == "pending" || st.Status == "in_progress" {
				st.Status = "unreported"
			}
		}
	}
	if plan.Pause != nil {
		plan.Pause.At = time.Now()
		plan.Pause.StepIndex, plan.Pause.StepText = inferPauseStep(plan.Steps)
	}
	s.saveExternalPlan(ctx, t.x.ID, plan)
}

// externalPlanAction approves a plan, which ends planning and has the agent
// carry it out, or goes on with one that stopped.
func (s *Server) externalPlanAction(ctx context.Context, x store.Session, p proto.PlanAction, cmdID string) error {
	plan, err := s.externalPlan(ctx, x)
	if err != nil {
		return err
	}
	if plan.ID == "" || plan.ID != p.PlanID {
		return proto.Errorf("conflict", "review the current plan")
	}
	_, ls, err := s.promptSession(ctx, x)
	if err != nil {
		return err
	}
	var intro, label string
	switch {
	case p.Action == "approve" && !plan.Approved:
		intro, label = "The user approved this plan. Planning is over: carry it out now, all of it.", locales.TaskApprove()
	case p.Action == "resume" && plan.Approved && !plan.List && !plan.Complete():
		intro, label = "Go on with this approved plan. Check the current files first and do not repeat finished steps.", locales.TaskResume()
	default:
		return proto.Errorf("conflict", "review the current plan")
	}
	s.mu.Lock()
	if ls.running || s.blockerLocked(ls) != "" {
		s.mu.Unlock()
		return errTurnRunning
	}
	ls.beginTurnLocked()
	s.mu.Unlock()
	before := plan
	plan.Approved, plan.Pause, plan.TurnSeq = true, nil, 0
	err = func() error {
		if p.Action == "approve" {
			if x, err = s.opts.Store.PatchSession(ctx, x.ID, store.SessionPatch{Agent: new(string)}); err != nil {
				return err
			}
			if err := s.host.Record(ctx, x.ID, proto.EventSession, s.host.SessionProto(ctx, x)); err != nil {
				return err
			}
		}
		s.saveExternalPlan(ctx, x.ID, &plan)
		var b strings.Builder
		fmt.Fprintf(&b, "%s Keep your own to-do list in line with its steps if you have one.\n\n%s\n", intro, plan.Title)
		for i, step := range plan.Steps {
			fmt.Fprintf(&b, "%d. [%s] %s\n", i+1, step.Status, step.Text)
		}
		return s.dispatchPrompt(ctx, nil, ls, x.ID, b.String(), nil, cmdID, locales.Labeled(label, plan.Title))
	}()
	if err != nil {
		// Not begun: it is as it was.
		if p.Action == "approve" {
			agent := proto.AgentPlan
			if x, perr := s.opts.Store.PatchSession(ctx, x.ID, store.SessionPatch{Agent: &agent}); perr == nil {
				_ = s.host.Record(ctx, x.ID, proto.EventSession, s.host.SessionProto(ctx, x))
			}
		}
		s.saveExternalPlan(ctx, x.ID, &before)
		s.failTurn(ls, err)
	}
	return err
}
