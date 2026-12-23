package ogma

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host"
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
	s.mu.Lock()
	running := ls.running && !ls.held
	s.mu.Unlock()
	return s.planSnapshotForSession(ctx, x, ag, ls, running)
}

func (s *Server) planSnapshot(ctx context.Context, ag *acp.AgentProcess, ls *liveSession) (proto.Plan, error) {
	x, err := s.host.Session(ctx, ls.verstaID)
	if err != nil {
		return proto.Plan{}, err
	}
	s.mu.Lock()
	running := ls.running && !ls.held
	s.mu.Unlock()
	return s.planSnapshotForSession(ctx, x, ag, ls, running)
}

func (s *Server) planSnapshotForSession(ctx context.Context, x store.Session, ag *acp.AgentProcess, ls *liveSession, running bool) (proto.Plan, error) {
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
	v.Suggested = suggestCommands(v.Validation)
	if p := reply.Progress; !reply.Active && p != nil && p.PlanID == v.ID {
		v.Approved = true
		v.Steps, v.Unassigned, v.Incomplete = p.Steps, p.Unassigned, p.EvidenceIncomplete
	} else {
		for _, text := range reply.Plan.Steps {
			v.Steps = append(v.Steps, proto.PlanStep{Text: text, Status: "pending"})
		}
	}

	corroborated, err := s.corroborateEvidence(ctx, x.ID, &v)
	if err != nil {
		return proto.Plan{}, err
	}
	st, stateErr := s.opts.Store.ReadPlanState(ctx, x.ID)
	accEnv, accErr := s.opts.Store.ReadPlanAcceptance(ctx, x.ID)
	wsHash, wsErr := host.WorkspaceFingerprint(ctx, x.Cwd)

	execSessionID := string(remote)
	execActorID := ""
	if execSessionID != "" {
		execActorID = "ogma:" + execSessionID
	}

	binding, pause, acceptance := evaluateAcceptance(acceptanceEvalInput{
		SessionID:          x.ID,
		Plan:               v,
		Running:            running,
		WorkspaceHash:      wsHash,
		WorkspaceErr:       wsErr,
		Corroborated:       corroborated,
		State:              st,
		StateErr:           stateErr,
		AcceptanceEnv:      accEnv,
		AcceptanceErr:      accErr,
		ExecutorActorID:    execActorID,
		ExecutorSessionID:  execSessionID,
		CheckRunnerPresent: s.opts.PlanCheckRunner != nil,
		ReviewerPresent:    s.opts.PlanReviewer != nil,
	})

	v.Binding = binding
	v.Pause = pause
	v.Acceptance = acceptance
	// Strictly true ONLY when independent verification, independent read-only
	// review, and explicit user confirmation all passed on the exact binding.
	v.Accepted = acceptance.Stage == proto.PlanStageAccepted
	s.mu.Lock()
	if a := &v.Acceptance; ls.planWork != "" {
		a.Running = ls.planWork
		a.CanVerify, a.CanReview, a.CanAccept, a.CanResume, a.CanRework = false, false, false, false, false
		if ls.planRows != nil {
			a.Checks = slices.Clone(ls.planRows)
		}
	}
	s.mu.Unlock()

	// Persist inferred pause step or clear stale pause once all steps complete.
	if stateErr == nil && st.PlanID == v.ID && !running {
		if v.Approved && !v.Complete() && st.Pause != nil && st.Pause.StepIndex == 0 && pause != nil && pause.StepIndex > 0 {
			st.Pause.StepIndex = pause.StepIndex
			st.Pause.StepText = pause.StepText
			_ = s.opts.Store.SavePlanState(ctx, x.ID, st)
		} else if v.Approved && v.Complete() && st.Pause != nil {
			st.Pause = nil
			_ = s.opts.Store.SavePlanState(ctx, x.ID, st)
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
	if _, err := planChecks(p.Commands); err != nil {
		return err
	}
	lock := s.openLock(x.ID)
	lock.Lock()
	unlock := sync.OnceFunc(lock.Unlock)
	defer unlock()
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
			worked := ls.planWork != ""
			ls.planWork, ls.planStop, ls.planRows = "", nil, nil
			s.mu.Unlock()
			if worked {
				s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
			}
			s.drainNextQueued(ls, true)
		}
	}()
	plan, err := s.planSnapshotForSession(ctx, x, ag, ls, false)
	if err != nil {
		return err
	}
	if plan.ID == "" || plan.ID != p.PlanID {
		return proto.Errorf("conflict", "review the current plan")
	}
	if plan.Accepted {
		return proto.Errorf("conflict", "plan is already accepted for this version")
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
		st, _ := s.opts.Store.ReadPlanState(ctx, x.ID)
		if st.PlanID != plan.ID {
			st = store.PlanStateRecord{PlanID: plan.ID}
		}
		if st.PlanHash != plan.Binding.PlanHash {
			st.Checks = nil
		}
		st.PlanHash = plan.Binding.PlanHash
		st.ExecutorSessionID = string(remote)
		if remote != "" {
			st.ExecutorActorID = "ogma:" + string(remote)
		}
		st.Pause = nil
		if err := confirmChecks(&st, p.Commands); err != nil {
			return err
		}
		if err := s.opts.Store.SavePlanState(ctx, x.ID, st); err != nil {
			return err
		}
		prompt = reply.Prompt
		label = locales.TaskApprove()

	case "resume":
		if !plan.Approved {
			return proto.Errorf("conflict", "plan requires approval")
		}
		s.clearPlanPause(ctx, x.ID)
		prompt = buildResumePrompt(plan)
		label = locales.TaskResume()

	case "rework":
		if !plan.Approved {
			return proto.Errorf("conflict", "plan requires approval")
		}
		s.clearPlanPause(ctx, x.ID)
		prompt = buildReworkPrompt(plan, p.Note)
		label = locales.TaskRework()

	case "verify":
		if !plan.Approved {
			return proto.Errorf("conflict", "plan requires approval")
		}
		if err := s.confirmPlanCommands(ctx, x, plan, p.Commands); err != nil {
			return err
		}
		unlock()
		return s.workOnPlan(ctx, ls, p.Action, func(ctx context.Context) error {
			return s.runPlanVerification(ctx, x, remote, plan)
		})

	case "review":
		if !plan.Approved {
			return proto.Errorf("conflict", "plan requires approval")
		}
		unlock()
		return s.workOnPlan(ctx, ls, p.Action, func(ctx context.Context) error {
			return s.runPlanReview(ctx, x, remote, plan, p.ExpectedBinding)
		})

	case "expect_failure":
		if err := s.expectFailure(ctx, x, plan, p.CallID); err != nil {
			return err
		}
		s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
		return nil

	case "accept":
		if !plan.Approved {
			return proto.Errorf("conflict", "plan requires approval")
		}
		return s.confirmPlanAcceptance(ctx, x, plan, p.ExpectedBinding, p.ExpectedReviewID)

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
	if err := s.dispatchPrompt(ctx, ag, ls, x.ID, prompt, nil, cmdID, label+" · "+plan.Title); err != nil {
		s.failTurn(ls, err)
		return err
	}
	return nil
}

// workOnPlan runs a verification or a review, which take long: other commands
// for the session go on meanwhile, cancel ends it, and a client that goes
// away does not. planAction clears what it sets, with the hold.
func (s *Server) workOnPlan(ctx context.Context, ls *liveSession, kind string, run func(context.Context) error) error {
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	s.planWork.Add(1)
	defer s.planWork.Done()
	s.mu.Lock()
	ls.planWork, ls.planStop = kind, cancel
	s.mu.Unlock()
	s.host.Stream(ls.verstaID, proto.EventPlanChanged, struct{}{})
	err := run(ctx)
	if ctx.Err() != nil {
		return nil // stopped by the user
	}
	return err
}

// showChecks has the plan show how far its verification has come.
func (s *Server) showChecks(sessionID string, checks []proto.PlanCheck) {
	s.mu.Lock()
	ls := s.byVersta[sessionID]
	working := ls != nil && ls.planWork != ""
	if working {
		ls.planRows = slices.Clone(checks)
	}
	s.mu.Unlock()
	if working {
		s.host.Stream(sessionID, proto.EventPlanChanged, struct{}{})
	}
}

func (s *Server) confirmPlanCommands(ctx context.Context, x store.Session, plan proto.Plan, commands []string) error {
	if commands == nil {
		return nil
	}
	st, err := s.opts.Store.ReadPlanState(ctx, x.ID)
	if err != nil {
		return proto.Errorf("conflict", "plan state unreadable: %v", err)
	}
	if st.PlanID != plan.ID {
		st = store.PlanStateRecord{PlanID: plan.ID}
	}
	if err := confirmChecks(&st, commands); err != nil {
		return err
	}
	st.PlanHash = plan.Binding.PlanHash
	return s.opts.Store.SavePlanState(ctx, x.ID, st)
}

func (s *Server) runPlanVerification(ctx context.Context, x store.Session, remote acp.SessionID, plan proto.Plan) error {
	wsHash, err := host.WorkspaceFingerprint(ctx, x.Cwd)
	if err != nil {
		return proto.Errorf("conflict", "workspace fingerprint failed: %v", err)
	}
	st, err := s.opts.Store.ReadPlanState(ctx, x.ID)
	if err != nil {
		return proto.Errorf("conflict", "plan state unreadable: %v", err)
	}
	if st.PlanID != plan.ID {
		st = store.PlanStateRecord{PlanID: plan.ID}
	}
	planHash := computePlanHash(plan)
	if st.PlanHash != planHash {
		st.Checks = nil
	}
	st.PlanHash = planHash
	if st.ExecutorSessionID == "" && remote != "" {
		st.ExecutorSessionID = string(remote)
		st.ExecutorActorID = "ogma:" + string(remote)
	}

	checks := baseChecksForPlan(plan, st)
	if s.opts.PlanCheckRunner == nil {
		now := time.Now()
		for i := range checks {
			if !checks[i].Required || checks[i].Phase == "repro" {
				continue
			}
			checks[i].Status = proto.CheckUnavailable
			checks[i].Reason = "verification check runner unavailable"
			checks[i].PlanHash = planHash
			checks[i].WorkspaceHash = wsHash
			checks[i].CheckedAt = now
			st.CheckHistory = append(st.CheckHistory, checks[i])
		}
		st.Checks = checks
		if err := s.opts.Store.SavePlanState(ctx, x.ID, st); err != nil {
			return err
		}
		s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
		return proto.Errorf("conflict", "verification check runner unavailable")
	}

	save := context.WithoutCancel(ctx) // what ran before a stop is kept
	for i := range checks {
		if c := &checks[i]; c.Required && c.Phase != "repro" {
			c.Status, c.ExitCode, c.SkippedCount, c.Reason, c.Output, c.OutputState = proto.CheckUnrun, nil, 0, "", "", ""
		}
	}
	for i := range checks {
		chk := checks[i]
		if !chk.Required || chk.Phase == "repro" {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		checks[i].Status = proto.CheckRunning
		s.showChecks(x.ID, checks)
		res, runErr := s.opts.PlanCheckRunner.RunCheck(ctx, PlanCheckRequest{
			SessionID:     x.ID,
			Cwd:           x.Cwd,
			PlanID:        plan.ID,
			PlanHash:      planHash,
			WorkspaceHash: wsHash,
			Check:         chk,
		})
		if ctx.Err() != nil {
			checks[i] = chk
			break
		}
		res.ID = chk.ID
		res.Title = firstNonEmpty(res.Title, chk.Title)
		res.Command = firstNonEmpty(res.Command, chk.Command)
		res.Required = chk.Required
		if res.Phase == "" {
			res.Phase = "verification"
		}
		res.PlanHash = planHash
		res.WorkspaceHash = wsHash
		if res.CheckedAt.IsZero() {
			res.CheckedAt = time.Now()
		}
		if runErr != nil {
			if res.ExitCode != nil && *res.ExitCode != 0 {
				res.Status = proto.CheckFailed
			} else {
				res.Status = proto.CheckUnavailable
			}
			res.Reason = firstNonEmpty(res.Reason, runErr.Error())
		}
		// Enforce strict fail-closed status normalization on check results.
		if res.SkippedCount > 0 {
			res.Status = proto.CheckSkipped
		} else if res.Status == proto.CheckPassed {
			switch {
			case res.Phase != "verification":
				res.Status = proto.CheckUnverified
			case res.ExitCode == nil:
				res.Status = proto.CheckUnverified
			case *res.ExitCode != 0:
				res.Status = proto.CheckFailed
			case res.OutputState != "full" && res.OutputState != "empty":
				res.Status = proto.CheckUnverified
			}
		}
		checks[i] = res
		st.CheckHistory = append(st.CheckHistory, res)
	}

	st.Checks = checks
	if err := s.opts.Store.SavePlanState(save, x.ID, st); err != nil {
		return err
	}
	s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
	return nil
}

func (s *Server) runPlanReview(ctx context.Context, x store.Session, remote acp.SessionID, plan proto.Plan, expectedBinding string) error {
	if !plan.Complete() {
		return proto.Errorf("conflict", "plan steps are not complete")
	}
	if expectedBinding == "" || plan.Binding.Digest == "" || expectedBinding != plan.Binding.Digest {
		return proto.Errorf("conflict", "plan, workspace, or evidence changed since viewed; refresh and retry")
	}
	if plan.Acceptance.VerificationState != "passed" {
		return proto.Errorf("conflict", "mandatory verification checks must pass before review: %s", formatBlockers(plan.Acceptance.Blockers))
	}

	st, err := s.opts.Store.ReadPlanState(ctx, x.ID)
	if err != nil {
		return proto.Errorf("conflict", "plan state unreadable: %v", err)
	}
	if st.PlanID != plan.ID {
		st = store.PlanStateRecord{PlanID: plan.ID, PlanHash: plan.Binding.PlanHash}
	}
	execSessionID := firstNonEmpty(st.ExecutorSessionID, string(remote))
	execActorID := firstNonEmpty(st.ExecutorActorID)
	if execActorID == "" && execSessionID != "" {
		execActorID = "ogma:" + execSessionID
	}
	st.ExecutorSessionID = execSessionID
	st.ExecutorActorID = execActorID

	if s.opts.PlanReviewer == nil {
		rev := proto.PlanReview{
			ID:                host.NewID(),
			Status:            "blocked",
			ExecutorActorID:   execActorID,
			ExecutorSessionID: execSessionID,
			VerifiedByBackend: true,
			Binding:           plan.Binding,
			BlockerCode:       "reviewer_unavailable",
			BlockerReason:     "independent reviewer unavailable; independence cannot be verified",
			ReviewedAt:        time.Now(),
		}
		st.Reviews = append(st.Reviews, rev)
		_ = s.opts.Store.SavePlanState(ctx, x.ID, st)
		s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
		return proto.Errorf("conflict", "independent reviewer unavailable; independence cannot be verified")
	}

	rev, rerr := s.opts.PlanReviewer.Review(ctx, PlanReviewRequest{
		SessionID:         x.ID,
		Cwd:               x.Cwd,
		Plan:              plan,
		Binding:           plan.Binding,
		ExecutorActorID:   execActorID,
		ExecutorSessionID: execSessionID,
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if rerr != nil {
		blocked := proto.PlanReview{
			ID:                host.NewID(),
			Status:            "blocked",
			ExecutorActorID:   execActorID,
			ExecutorSessionID: execSessionID,
			VerifiedByBackend: true,
			Binding:           plan.Binding,
			BlockerCode:       "review_failed",
			BlockerReason:     rerr.Error(),
			ReviewedAt:        time.Now(),
		}
		st.Reviews = append(st.Reviews, blocked)
		_ = s.opts.Store.SavePlanState(ctx, x.ID, st)
		s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
		return proto.Errorf("conflict", "independent review failed: %v", rerr)
	}

	if rev.ID == "" || slices.ContainsFunc(st.Reviews, func(old proto.PlanReview) bool { return old.ID == rev.ID }) {
		rev.ID = host.NewID()
	}
	if rev.ReviewedAt.IsZero() {
		rev.ReviewedAt = time.Now()
	}
	rev.VerifiedByBackend = true
	sortPlanFindings(rev.Findings)

	// Verify the reviewer did not modify the workspace (read-only guarantee).
	if afterHash, herr := host.WorkspaceFingerprint(ctx, x.Cwd); herr != nil || afterHash != plan.Binding.WorkspaceHash {
		rev.Status = "blocked"
		rev.ReadOnly = false
		rev.BlockerCode = "review_not_readonly"
		rev.BlockerReason = "workspace changed during independent review"
	}

	blockers := ValidateReviewAttestation(&rev, plan.Binding, execActorID, execSessionID)
	// A legitimate independent read-only review requesting changes succeeds as a
	// review run and transitions the plan to blocked with severity-ordered findings.
	if rev.Status == "changes_requested" && onlyChangeRequestBlockers(blockers) {
		st.Reviews = append(st.Reviews, rev)
		if err := s.opts.Store.SavePlanState(ctx, x.ID, st); err != nil {
			return err
		}
		s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
		return nil
	}
	if len(blockers) > 0 {
		// If reviewer returned status="approved" with blocking findings/unverified items,
		// downgrade to changes_requested when attestation itself is valid.
		if onlyChangeRequestBlockers(blockers) {
			rev.Status = "changes_requested"
			st.Reviews = append(st.Reviews, rev)
			if err := s.opts.Store.SavePlanState(ctx, x.ID, st); err != nil {
				return err
			}
			s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
			return nil
		}
		rev.Status = "blocked"
		rev.BlockerCode = blockers[0].Code
		rev.BlockerReason = blockers[0].Detail
		st.Reviews = append(st.Reviews, rev)
		_ = s.opts.Store.SavePlanState(ctx, x.ID, st)
		s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
		return proto.Errorf("conflict", "independent review rejected (%s): %s", blockers[0].Code, blockers[0].Detail)
	}

	st.Reviews = append(st.Reviews, rev)
	if err := s.opts.Store.SavePlanState(ctx, x.ID, st); err != nil {
		return err
	}
	s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
	return nil
}

func onlyChangeRequestBlockers(blockers []proto.PlanBlocker) bool {
	if len(blockers) == 0 {
		return false
	}
	for _, b := range blockers {
		if b.Code != "review_changes_requested" {
			return false
		}
	}
	return true
}

func (s *Server) confirmPlanAcceptance(ctx context.Context, x store.Session, plan proto.Plan, expectedBinding, expectedReviewID string) error {
	if expectedReviewID == "" || plan.Acceptance.Review == nil || plan.Acceptance.Review.ID != expectedReviewID {
		return proto.Errorf("conflict", "review changed since viewed")
	}
	if expectedBinding == "" || plan.Binding.Digest == "" || expectedBinding != plan.Binding.Digest {
		return proto.Errorf("conflict", "plan, workspace, or evidence changed since viewed; refresh and re-verify")
	}
	if plan.Acceptance.Stage != proto.PlanStagePendingAcceptance || !plan.Acceptance.CanAccept || plan.Acceptance.Review == nil {
		return proto.Errorf("conflict", "cannot accept plan in stage %s: %s", plan.Acceptance.Stage, formatBlockers(plan.Acceptance.Blockers))
	}
	rec := proto.PlanAcceptanceRecord{
		SchemaVersion: store.PlanAcceptanceSchemaVersion,
		Binding:       plan.Binding,
		ReviewID:      plan.Acceptance.Review.ID,
		ConfirmedBy:   "user",
		ConfirmedAt:   time.Now(),
	}
	if err := s.opts.Store.SavePlanAcceptance(ctx, x.ID, rec); err != nil {
		return err
	}
	s.host.Stream(x.ID, proto.EventPlanChanged, struct{}{})
	return nil
}

func buildResumePrompt(plan proto.Plan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Continue approved plan %s. Check the current files first. Do NOT repeat completed steps that already have corroborated evidence. Resume unfinished or unverified work, use update_plan_step with the same plan_id before and after each step, verify the result, and explain any blockers.\n%s\n", plan.ID, plan.Title)
	for i, step := range plan.Steps {
		corroborated := 0
		for _, t := range step.Evidence.Tools {
			if t.Attributed {
				corroborated++
			}
		}
		if step.Status == "completed" && corroborated > 0 {
			fmt.Fprintf(&b, "%d. [%s, corroborated=%d — do not repeat] %s %s\n", i+1, step.Status, corroborated, step.Text, step.Note)
		} else {
			fmt.Fprintf(&b, "%d. [%s] %s %s\n", i+1, step.Status, step.Text, step.Note)
		}
	}
	if len(plan.Acceptance.Blockers) > 0 {
		b.WriteString("Active blockers:\n")
		for _, bl := range plan.Acceptance.Blockers {
			fmt.Fprintf(&b, "- [%s] %s\n", bl.Code, bl.Detail)
		}
	}
	if plan.Acceptance.Review != nil && len(plan.Acceptance.Review.Findings) > 0 {
		b.WriteString("Latest independent review findings:\n")
		for _, f := range plan.Acceptance.Review.Findings {
			fmt.Fprintf(&b, "- [%s] %s (%s): %s\n", f.Severity, f.Title, f.Location, f.Impact)
		}
	}
	return b.String() + "Validation: " + plan.Validation
}

func buildReworkPrompt(plan proto.Plan, note string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Rework approved plan %s (%s). Address all verification blockers and independent review findings below, update plan step status with update_plan_step using plan_id %s, and leave workspace ready for fresh verification and independent review.\n", plan.ID, plan.Title, plan.ID)
	if strings.TrimSpace(note) != "" {
		fmt.Fprintf(&b, "User note: %s\n", strings.TrimSpace(note))
	}
	if rev := plan.Acceptance.Review; rev != nil {
		if len(rev.Findings) > 0 {
			b.WriteString("Independent review findings (by severity):\n")
			for _, f := range rev.Findings {
				fmt.Fprintf(&b, "- [%s] %s", f.Severity, f.Title)
				if f.Location != "" {
					fmt.Fprintf(&b, " at %s", f.Location)
				}
				if f.Reproduction != "" {
					fmt.Fprintf(&b, " | repro: %s", f.Reproduction)
				}
				if f.Impact != "" {
					fmt.Fprintf(&b, " | impact: %s", f.Impact)
				}
				b.WriteByte('\n')
			}
		}
		if len(rev.Unverified) > 0 {
			b.WriteString("Unverified items from review:\n")
			for _, u := range rev.Unverified {
				fmt.Fprintf(&b, "- %s\n", u)
			}
		}
	}
	hasFailedChecks := false
	for _, chk := range plan.Acceptance.Checks {
		if chk.Required && chk.Status != proto.CheckPassed {
			if !hasFailedChecks {
				b.WriteString("Blocking verification checks:\n")
				hasFailedChecks = true
			}
			fmt.Fprintf(&b, "- %s (%s): status=%s", chk.ID, chk.Title, chk.Status)
			if chk.Reason != "" {
				fmt.Fprintf(&b, " (%s)", chk.Reason)
			}
			b.WriteByte('\n')
		}
	}
	if len(plan.Acceptance.Blockers) > 0 {
		b.WriteString("Blockers:\n")
		for _, bl := range plan.Acceptance.Blockers {
			fmt.Fprintf(&b, "- [%s] %s\n", bl.Code, bl.Detail)
		}
	}
	return b.String() + "Validation: " + plan.Validation
}
