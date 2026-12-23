package view

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

const (
	maxPlanToolLines = 120
	maxPlanToolBytes = 8 << 10
)

func (v *Versta) ActOnPlan(id, action, binding, reviewID string) error {
	return v.s.act(func() ([]proto.Command, error) {
		p := v.s.c.Plan
		if action == "accept" && (p == nil || binding == "" || p.Binding.Digest != binding || p.Acceptance.Review == nil || reviewID == "" || p.Acceptance.Review.ID != reviewID) {
			return nil, errNoRequest
		}
		if action == "stop" {
			return v.s.c.StopPlanWork(id)
		}
		return v.s.c.ActOnPlan(id, action)
	})
}

// ConfirmPlanCommands approves or verifies a plan with the verification
// commands as the user sees them, one a line.
func (v *Versta) ConfirmPlanCommands(id, action, commands string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if action != "approve" && action != "verify" {
			return nil, errNoRequest
		}
		var list []string
		for line := range strings.Lines(commands) {
			if line = strings.TrimSpace(line); line != "" {
				list = append(list, line)
			}
		}
		return v.s.c.ConfirmPlanCommands(id, action, list)
	})
}

// ExpectPlanFailure says that a command of the plan was meant to fail.
func (v *Versta) ExpectPlanFailure(id, callID string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.ExpectPlanFailure(id, callID) })
}

// JumpToPlanStep uses the same virtualized transcript jump as search.
func (v *Versta) JumpToPlanStep(id string, step int) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		p := s.c.Plan
		if p == nil || p.ID != id || s.c.Current == nil || step < 1 || step > len(p.Steps) {
			return nil, errNoRequest
		}
		s.jump = messageJump{session: s.currentID(), request: s.jump.request + 1, target: planTarget(id, step)}
		return nil, nil
	})
}

// JumpToPlanItem jumps to a top-level plan item belonging to the active plan
// (step output, verification checks, review report, or pause/blocker note).
func (v *Versta) JumpToPlanItem(id, target string) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		p := s.c.Plan
		if p == nil || p.ID != id || s.c.Current == nil || !validPlanTarget(p, target) {
			return nil, errNoRequest
		}
		s.jump = messageJump{session: s.currentID(), request: s.jump.request + 1, target: target}
		return nil, nil
	})
}

func planTarget(id string, step int) string { return fmt.Sprintf("plan:%s:%d", id, step) }
func planChecksTarget(id string) string     { return "plan-checks:" + id }
func planReviewTarget(id string) string     { return "plan-review:" + id }
func planNoteTarget(id string) string       { return "plan-note:" + id }

func validPlanTarget(p *proto.Plan, target string) bool {
	if p == nil || target == "" {
		return false
	}
	switch target {
	case planChecksTarget(p.ID), planReviewTarget(p.ID), planNoteTarget(p.ID), "checks:" + p.ID, planTarget(p.ID, 0):
		return true
	}
	for i := 1; i <= len(p.Steps); i++ {
		if target == planTarget(p.ID, i) {
			return true
		}
	}
	return false
}

func clipPlanOutput(s string) (string, bool) {
	lines := strings.Split(s, "\n")
	truncated := false
	if len(lines) > maxPlanToolLines {
		s = strings.Join(lines[:maxPlanToolLines], "\n")
		truncated = true
	}
	if len(s) > maxPlanToolBytes {
		n := maxPlanToolBytes
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		s = s[:n]
		truncated = true
	}
	if truncated {
		return strings.TrimRight(s, "\n") + "\n" + locales.OutputTruncated(), true
	}
	return s, false
}

func effectivePlanStage(p *proto.Plan, busy bool) proto.PlanStage {
	if p.Acceptance.Stage != "" {
		if p.Approved && busy && p.Acceptance.Stage != proto.PlanStageAccepted {
			return proto.PlanStageExecuting
		}
		return p.Acceptance.Stage
	}
	switch {
	case !p.Approved:
		return proto.PlanStageReviewPlan
	case p.Accepted:
		return proto.PlanStageAccepted
	case busy:
		return proto.PlanStageExecuting
	case !p.Complete():
		return proto.PlanStagePaused
	default:
		// Strict fail-closed: executor self-reported completion alone never accepts.
		return proto.PlanStageBlocked
	}
}

func pauseReasonText(pause *proto.PlanPause, fallbackStop string) string {
	var reason string
	if pause != nil {
		switch pause.Kind {
		case "turn_ended":
			reason = locales.TaskTurnEnded()
		case "cancelled":
			reason = locales.PauseReasonCancelled()
		case "step_limit":
			reason = locales.PauseReasonStepLimit()
		case "max_tokens":
			reason = locales.PauseReasonMaxTokens()
		case "refusal":
			reason = locales.PauseReasonRefusal()
		case "error":
			if strings.TrimSpace(pause.Reason) != "" {
				reason = locales.PauseReasonError(strings.TrimSpace(pause.Reason))
			} else {
				reason = locales.PauseReasonUnknown()
			}
		case "interrupted":
			if strings.TrimSpace(pause.Reason) != "" {
				reason = locales.PauseReasonInterrupted(strings.TrimSpace(pause.Reason))
			} else {
				reason = locales.PauseReasonUnknown()
			}
		case "unknown":
			if strings.TrimSpace(fallbackStop) != "" {
				reason = strings.TrimSpace(fallbackStop)
			} else {
				reason = locales.PauseReasonUnknown()
			}
		default:
			if strings.TrimSpace(pause.Reason) != "" {
				reason = strings.TrimSpace(pause.Reason)
			} else if strings.TrimSpace(fallbackStop) != "" {
				reason = strings.TrimSpace(fallbackStop)
			} else {
				reason = locales.PauseReasonUnknown()
			}
		}
		if pause.StepIndex > 0 {
			return locales.PausedAtStep(pause.StepIndex, reason)
		}
		return reason
	}
	if strings.TrimSpace(fallbackStop) != "" {
		return strings.TrimSpace(fallbackStop)
	}
	return locales.TaskTurnEnded()
}

func checkStatusLabel(chk proto.PlanCheck) string {
	switch chk.Status {
	case proto.CheckUnrun:
		return locales.CheckUnrun()
	case proto.CheckRunning:
		return locales.CheckRunning()
	case proto.CheckPassed:
		if chk.ExitCode != nil {
			return locales.CheckPassedExit(*chk.ExitCode)
		}
		return locales.CheckPassed()
	case proto.CheckFailed:
		if chk.ExitCode != nil {
			return fmt.Sprintf("%s (%d)", locales.CheckFailed(), *chk.ExitCode)
		}
		return locales.CheckFailed()
	case proto.CheckSkipped:
		if chk.SkippedCount > 0 {
			return locales.CheckSkippedTests()
		}
		return locales.CheckSkipped()
	case proto.CheckUnverified:
		return locales.CheckUnverified()
	case proto.CheckUnavailable:
		return locales.CheckUnavailable()
	case proto.CheckStale:
		return locales.CheckStale()
	default:
		return locales.TaskUnknown()
	}
}

func reviewStateLabel(state string) string {
	switch state {
	case "running":
		return locales.ReviewStatusRunning()
	case "approved":
		return locales.ReviewStatusApproved()
	case "changes_requested":
		return locales.ReviewStatusChangesRequested()
	case "blocked":
		return locales.ReviewStatusBlocked()
	case "stale":
		return locales.ReviewStatusStale()
	default:
		return locales.ReviewStatusNone()
	}
}

func blockerSummary(b proto.PlanBlocker) string {
	detail := strings.TrimSpace(locales.Error(b.Detail))
	withDetail := func(label string) string {
		if detail == "" {
			return label
		}
		return label + ": " + detail
	}
	switch b.Code {
	case "steps_incomplete":
		return locales.BlockerStepsIncomplete()
	case "evidence_incomplete":
		return locales.BlockerEvidenceIncomplete()
	case "workspace_fingerprint_failed":
		return locales.BlockerWorkspaceFingerprint()
	case "terminal_output_only":
		return locales.TerminalOnlyWarning()
	case "missing_exit_code":
		return locales.MissingExitCode()
	case "unattributed_evidence":
		return locales.AttributionUnverified()
	case "reviewer_unavailable":
		return locales.ReviewerUnavailable()
	case "review_missing":
		return locales.ReviewStatusNone()
	case "review_failed":
		return withDetail(locales.ReviewStatusBlocked())
	case "self_review_rejected":
		return locales.SelfReviewRejected()
	case "same_context_rejected":
		return locales.SameContextRejected()
	case "review_not_readonly":
		return locales.ReviewNotReadOnly()
	case "review_changes_requested":
		return locales.ReviewChangesRequested()
	case "review_stale":
		return locales.ReviewStale()
	case "user_confirmation_required":
		return locales.BlockerUserConfirmation()
	case "check_failed":
		return withDetail(locales.CheckFailed())
	case "check_skipped":
		return withDetail(locales.CheckSkipped())
	case "check_unrun":
		return withDetail(locales.CheckUnrun())
	case "check_running":
		return withDetail(locales.CheckRunning())
	case "check_unverified":
		return withDetail(locales.CheckUnverified())
	case "check_unavailable":
		return withDetail(locales.CheckUnavailable())
	case "check_stale":
		return withDetail(locales.CheckStale())
	default:
		if detail != "" {
			return detail
		}
		return b.Code
	}
}

func evidenceToolStatus(tool proto.EvidenceTool, fallback map[string]string) string {
	if tool.CallID == "" {
		return locales.AttributionUnverified()
	}
	switch tool.Name {
	case "terminal_read":
		if tool.Status == "failed" || tool.CommandOutcome == "failed" {
			return locales.CheckFailed()
		}
		if tool.ProcessExited == nil || !*tool.ProcessExited {
			return locales.TerminalReadOnly()
		}
	case "terminal_start":
		if tool.Status == "failed" || tool.CommandOutcome == "failed" {
			return locales.CheckFailed()
		}
		if tool.ProcessExited == nil || !*tool.ProcessExited {
			return locales.TerminalStartedOnly()
		}
	case "terminal_send":
		if tool.Status == "failed" || tool.CommandOutcome == "failed" {
			return locales.CheckFailed()
		}
		return locales.TerminalSentInput()
	case "terminal_stop":
		if tool.Status == "failed" || tool.CommandOutcome == "failed" {
			return locales.CheckFailed()
		}
		return locales.TerminalStopped()
	}
	switch tool.CommandOutcome {
	case "passed":
		if tool.ExitCode != nil {
			return locales.CheckPassedExit(*tool.ExitCode)
		}
		return locales.CheckPassed()
	case "failed":
		if tool.ExitCode != nil {
			return fmt.Sprintf("%s (%d)", locales.CheckFailed(), *tool.ExitCode)
		}
		return locales.CheckFailed()
	case "skipped":
		if tool.Status == "completed" {
			return locales.CheckSkippedTests()
		}
		return locales.CheckSkipped()
	case "unverified":
		if tool.CommandKind != "" && !tool.Attributed {
			return locales.AttributionUnverified()
		}
		if tool.CommandKind == "exec" || tool.Name == "shell" || tool.Name == "run_command" {
			return locales.CheckFinishedUnverified()
		}
		return locales.CheckUnverified()
	case "running":
		return locales.CheckRunning()
	}
	if s := fallback[tool.Status]; s != "" {
		return s
	}
	return locales.TaskUnknown()
}

func formatPlanChecksDetail(acc proto.PlanAcceptance) string {
	var lines []string
	for _, chk := range acc.Checks {
		var parts []string
		parts = append(parts, checkStatusLabel(chk))
		title := chk.Title
		if title == "" {
			title = chk.ID
		}
		parts = append(parts, title)
		if chk.Phase == "repro" {
			parts = append(parts, "[repro]")
		}
		if chk.SkippedCount > 0 {
			parts = append(parts, fmt.Sprintf("skipped=%d", chk.SkippedCount))
		}
		if strings.TrimSpace(chk.Reason) != "" {
			parts = append(parts, strings.TrimSpace(locales.Error(chk.Reason)))
		}
		lines = append(lines, strings.Join(parts, " · "))
		if chk.Output != "" {
			out, _ := clipPlanOutput(terminalText(chk.Output))
			lines = append(lines, out)
		}
	}
	for _, b := range acc.Blockers {
		if !slices.ContainsFunc(acc.Checks, func(c proto.PlanCheck) bool { return b.CheckID != "" && c.ID == b.CheckID }) {
			lines = append(lines, "• "+blockerSummary(b))
		}
	}
	return strings.Join(lines, "\n")
}

func formatPlanReviewDetail(rev *proto.PlanReview, reviewState string) string {
	if rev == nil {
		return ""
	}
	var lines []string
	if strings.TrimSpace(rev.Summary) != "" {
		lines = append(lines, strings.TrimSpace(rev.Summary))
	}
	if rev.BlockerCode != "" {
		lines = append(lines, blockerSummary(proto.PlanBlocker{Code: rev.BlockerCode, Detail: rev.BlockerReason}))
	} else if reviewState == "stale" {
		lines = append(lines, locales.ReviewStale())
	}
	for _, f := range rev.Findings {
		var head strings.Builder
		if f.Severity != "" {
			fmt.Fprintf(&head, "[%s] ", f.Severity)
		}
		head.WriteString(f.Title)
		if f.Location != "" {
			fmt.Fprintf(&head, " (%s)", f.Location)
		}
		if f.Reproduction != "" {
			fmt.Fprintf(&head, " — %s", f.Reproduction)
		}
		if f.Impact != "" {
			fmt.Fprintf(&head, " · %s", f.Impact)
		}
		lines = append(lines, head.String())
	}
	for _, u := range rev.Unverified {
		if strings.TrimSpace(u) != "" {
			lines = append(lines, "• "+locales.CheckUnverified()+": "+strings.TrimSpace(u))
		}
	}
	return strings.Join(lines, "\n")
}

// Keep the dock index compact. Output lives in top-level conversation rows,
// outside the finished turn's collapsed tool group.
func (s *Store) projectPlan(view *View) {
	c := s.c
	p := c.Plan
	if p == nil || c.Current == nil || c.Current.Engine != "" {
		return
	}
	v := &TaskView{ID: p.ID, Title: p.Title, Pending: c.PlanPending, Binding: p.Binding.Digest}
	if p.Acceptance.Review != nil {
		v.ReviewID = p.Acceptance.Review.ID
	}
	if len(c.Approvals) == 0 {
		view.Composer.Task = v
	}
	var note string
	var output []Item
	anchors := make(map[string]int)
	for i, it := range view.Items {
		if it.Kind == ItemToolCall {
			anchors[it.ID] = i + 1
		}
	}
	at := 0
	done := 0
	verifiedCommands, failedCommands, terminalOnly := false, false, false
	statuses := map[string]string{
		"pending":     locales.TaskPending(),
		"in_progress": locales.Running(),
		"completed":   locales.Done(),
		"blocked":     locales.TaskBlocked(),
		"skipped":     locales.Skipped(),
		"failed":      locales.Failed(),
		"cancelled":   locales.Stopped(),
		"unknown":     locales.TaskUnknown(),
	}

	type entryResult struct {
		output string
		done   bool
	}
	details := map[string]string{}
	results := map[string]entryResult{}
	for _, e := range c.Entries {
		// Strictly exclude empty CallID and user-typed !shell entries.
		if e.Role == client.Tool && !e.Typed && e.CallID != "" {
			details[e.CallID] = e.Detail
			results[e.CallID] = entryResult{output: e.Output, done: e.Done}
		}
	}

	add := func(n int, step proto.PlanStep) {
		var evidence []string
		row := TaskRow{Text: step.Text, State: step.Status, Status: statuses[step.Status]}
		ev := step.Evidence
		if ev.Reliable+ev.Observed > 0 {
			evidence = append(evidence, locales.TaskChanges(ev.Reliable, ev.Observed))
		}
		for _, tool := range ev.Tools {
			if tool.CallID != "" {
				at = max(at, anchors["t:"+tool.CallID])
			}
			if tool.Name == "update_plan_step" {
				continue
			}
			status := evidenceToolStatus(tool, statuses)
			switch tool.Name {
			case "shell", "run_command":
				if tool.CommandOutcome == "passed" {
					verifiedCommands = true
				}
				if tool.Status == "failed" || tool.CommandOutcome == "failed" {
					failedCommands = true
				}
			case "terminal_read", "terminal_start", "terminal_send", "terminal_stop":
				// Never count terminal PTY helpers as passing verification commands.
				terminalOnly = true
				if tool.Status == "failed" || tool.CommandOutcome == "failed" {
					failedCommands = true
				}
			}
			termTool := isTerminalTool(tool.Name)
			detail := ""
			if tool.CallID != "" {
				detail = details[tool.CallID]
			}
			line := strings.TrimSpace(tool.Name + " " + detail)
			if termTool {
				line = terminalText(line)
			}
			var text string
			var res entryResult
			var found bool
			if tool.CallID != "" {
				res, found = results[tool.CallID]
			}
			switch {
			case found && !res.done:
				text = "(" + locales.Running() + ")"
			case found && res.done:
				if res.output == "" {
					text = locales.OutputEmpty()
				} else {
					out := res.output
					if termTool {
						out = terminalText(out)
					}
					text, _ = clipPlanOutput(out)
				}
			default:
				switch {
				case tool.OutputState == "empty":
					text = locales.OutputEmpty()
				case tool.Preview != "":
					prev := tool.Preview
					if termTool {
						prev = terminalText(prev)
					}
					prev, _ = clipPlanOutput(prev)
					if tool.OutputState == "preview_only" || termTool {
						text = locales.OutputPreviewOnly() + " " + prev
					} else {
						text = prev
					}
				case tool.OutputState == "unavailable" || termTool:
					text = locales.OutputUnavailable()
				}
			}
			evidence = append(evidence, strings.TrimSpace(fmt.Sprintf("%s · %s  %s", status, line, text)))
		}
		if step.Status == "in_progress" && !c.Busy {
			row.Status = locales.TaskPaused()
		}
		if step.Note != "" {
			evidence = append([]string{step.Note}, evidence...)
		}
		if n > 0 && step.Status != "pending" && p.Approved && len(evidence) == 0 {
			evidence = append(evidence, locales.TaskNoEvidence())
		}
		if len(evidence) > 0 {
			row.Target = planTarget(p.ID, n)
			title := step.Text
			if n > 0 {
				title = fmt.Sprintf("%d. %s", n, title)
			}
			output = append(output, Item{ID: row.Target, Kind: ItemPlanOutput, Text: title, Detail: strings.Join(evidence, "\n")})
		}
		if n > 0 {
			v.Rows = append(v.Rows, row)
		}
	}

	for i, step := range p.Steps {
		if step.Status == "completed" {
			done++
		}
		add(i+1, step)
	}
	if u := p.Unassigned; u.Reliable+u.Observed > 0 || len(u.Tools) > 0 {
		add(0, proto.PlanStep{Text: locales.TaskOther(), Evidence: u})
	}

	stage := effectivePlanStage(p, c.Busy)
	progress := locales.PlanProgress(len(p.Steps), done)
	v.Stage = string(stage)
	v.Status = progress

	if p.Approved && len(p.Acceptance.Checks) > 0 {
		for _, chk := range p.Acceptance.Checks {
			v.Checks = append(v.Checks, TaskCheckRow{
				ID:     chk.ID,
				Title:  chk.Title,
				Status: checkStatusLabel(chk),
				State:  string(chk.Status),
				Reason: locales.Error(chk.Reason),
				Target: planChecksTarget(p.ID),
			})
		}
	}
	for _, chk := range p.Acceptance.Checks {
		if chk.Command != "" {
			v.Commands = append(v.Commands, chk.Command)
		}
	}
	v.Confirmed = p.Approved && len(v.Commands) > 0
	if len(v.Commands) == 0 {
		v.Commands = p.Suggested
	}
	idle := p.Acceptance.Running == "" && !c.Busy
	switch stage {
	case proto.PlanStageReviewPlan, proto.PlanStageBlocked, proto.PlanStagePendingReview, proto.PlanStagePendingAcceptance:
		v.EditCommands = idle
	}
	for _, b := range p.Acceptance.Blockers {
		listed := slices.ContainsFunc(v.Failures, func(f TaskFailureRow) bool { return f.Command == b.Command })
		if idle && !listed && stage == proto.PlanStageBlocked && b.Code == "check_failed" && b.CallID != "" {
			v.Failures = append(v.Failures, TaskFailureRow{CallID: b.CallID, Command: b.Command})
		}
	}
	if p.Approved && (p.Acceptance.Review != nil || (p.Acceptance.ReviewState != "" && p.Acceptance.ReviewState != "none")) {
		revSummary := ""
		if p.Acceptance.Review != nil {
			revSummary = strings.TrimSpace(p.Acceptance.Review.Summary)
			if revSummary == "" && p.Acceptance.Review.BlockerCode != "" {
				revSummary = blockerSummary(proto.PlanBlocker{
					Code:   p.Acceptance.Review.BlockerCode,
					Detail: p.Acceptance.Review.BlockerReason,
				})
			}
		}
		if revSummary == "" && p.Acceptance.ReviewState == "stale" {
			revSummary = locales.ReviewStale()
		}
		v.Review = &TaskReviewView{
			Status:  reviewStateLabel(p.Acceptance.ReviewState),
			State:   p.Acceptance.ReviewState,
			Summary: revSummary,
			Target:  planReviewTarget(p.ID),
		}
	}

	switch stage {
	case proto.PlanStageReviewPlan:
		v.Status = locales.TaskReview()
		if !c.Busy {
			v.Action, v.Label = "approve", locales.TaskApprove()
		}
	case proto.PlanStageExecuting:
		v.Status = locales.TaskExecuting() + " · " + progress
		v.Action, v.Label = "pause", locales.TaskPause()
	case proto.PlanStagePaused:
		v.Status = locales.TaskPaused() + " · " + progress
		v.Tone = ToneWarn
		v.Paused = true
		v.Summary = pauseReasonText(p.Pause, c.PlanStop)
		v.Action, v.Label = "resume", locales.TaskResume()
		note = v.Summary
	case proto.PlanStageBlocked:
		v.Status = locales.TaskBlocked() + " · " + progress
		v.Tone = ToneBad
		if len(p.Acceptance.Blockers) > 0 {
			b := p.Acceptance.Blockers[0]
			v.Summary = blockerSummary(b)
			for _, chk := range p.Acceptance.Checks {
				if b.CheckID != "" && chk.ID == b.CheckID {
					v.Summary = checkStatusLabel(chk) + ": " + firstLine(chk.Title)
				}
			}
		} else if failedCommands {
			v.Summary = locales.TaskFailedChecks()
		} else if terminalOnly && !verifiedCommands {
			v.Summary = locales.TerminalOnlyWarning()
		} else if p.Incomplete {
			v.Summary = locales.TaskIncomplete()
		} else {
			v.Summary = locales.TaskNoChecks()
		}
		// Strict acceptance: NEVER offer accept/waive/skip buttons when blocked.
		v.Action, v.Label = "rework", locales.TaskRework()
		if p.Acceptance.CanReview {
			v.Action, v.Label = "review", locales.TaskReviewNow()
			v.SecondaryAction, v.SecondaryLabel = "rework", locales.TaskRework()
		} else if p.Acceptance.CanVerify {
			v.SecondaryAction, v.SecondaryLabel = "verify", locales.TaskVerify()
		} else if p.Acceptance.CanResume {
			v.SecondaryAction, v.SecondaryLabel = "resume", locales.TaskResume()
		}
	case proto.PlanStagePendingReview:
		v.Status = locales.TaskPendingReview() + " · " + progress
		v.Tone = ToneWarn
		if p.Acceptance.ReviewState == "stale" {
			v.Summary = locales.ReviewStale()
		} else {
			v.Summary = locales.ReviewStatusNone()
		}
		if p.Acceptance.CanReview || len(p.Acceptance.Blockers) == 0 {
			v.Action, v.Label = "review", locales.TaskReviewNow()
		}
		if p.Acceptance.CanRework {
			v.SecondaryAction, v.SecondaryLabel = "rework", locales.TaskRework()
		}
	case proto.PlanStagePendingAcceptance:
		v.Status = locales.TaskPendingAcceptance() + " · " + progress
		v.Tone = ToneOK
		v.Summary = locales.ReviewPassedSummary()
		v.Action, v.Label = "accept", locales.TaskAccept()
		v.SecondaryAction, v.SecondaryLabel = "rework", locales.TaskSendBackRework()
	case proto.PlanStageAccepted:
		v.Status = locales.TaskAccepted() + " · " + progress
		v.Tone = ToneOK
		v.Accepted = true
	}

	if work := p.Acceptance.Running; work != "" && !c.Busy {
		v.Status, v.Tone, v.Summary = locales.TaskVerifying(), "", ""
		if work == "review" {
			v.Status = locales.ReviewStatusRunning()
		}
		v.Action, v.Label = "stop", locales.Stop()
		v.SecondaryAction, v.SecondaryLabel = "", ""
	}

	if p.Approved && !c.Busy && stage == proto.PlanStagePaused {
		if failedCommands {
			note = strings.TrimSpace(note + " " + locales.TaskFailedChecks())
		} else if terminalOnly && !verifiedCommands {
			note = strings.TrimSpace(note + " " + locales.TerminalOnlyWarning())
		} else if !verifiedCommands && p.Acceptance.VerificationState != "passed" {
			note = strings.TrimSpace(note + " " + locales.TaskNoChecks())
		}
	}
	if p.Incomplete && stage != proto.PlanStageAccepted {
		note = strings.TrimSpace(note + " " + locales.TaskIncomplete())
	}

	// Emit top-level verification checks & blockers summary in the main transcript.
	emittedChecks := false
	if p.Approved && (len(p.Acceptance.Checks) > 0 || len(p.Acceptance.Blockers) > 0) {
		detail := formatPlanChecksDetail(p.Acceptance)
		if detail != "" {
			tone := ToneWarn
			switch p.Acceptance.VerificationState {
			case "passed":
				tone = ToneOK
			case "blocked":
				tone = ToneBad
			}
			output = append(output, Item{
				ID:     planChecksTarget(p.ID),
				Kind:   ItemPlanOutput,
				Text:   locales.PlanVerificationTitle(),
				Detail: detail,
				Tone:   tone,
			})
			emittedChecks = true
		}
	}

	// Emit top-level independent review report in the main transcript.
	if p.Approved && p.Acceptance.Review != nil {
		detail := formatPlanReviewDetail(p.Acceptance.Review, p.Acceptance.ReviewState)
		if detail != "" {
			tone := ToneWarn
			switch p.Acceptance.ReviewState {
			case "approved":
				tone = ToneOK
			case "changes_requested", "blocked":
				tone = ToneBad
			}
			output = append(output, Item{
				ID:     planReviewTarget(p.ID),
				Kind:   ItemPlanOutput,
				Text:   locales.PlanReviewTitle() + " · " + reviewStateLabel(p.Acceptance.ReviewState),
				Detail: detail,
				Tone:   tone,
			})
		}
	}

	// The submitted plan normally includes the validation instructions. A
	// restored session may no longer have the proposal in its loaded page.
	if p.Validation != "" && !emittedChecks {
		checks := locales.PlanChecks(p.Validation)
		if !slices.ContainsFunc(view.Items, func(it Item) bool { return it.Kind == ItemAgentMessage && strings.HasSuffix(it.Text, checks) }) {
			output = append(output, Item{ID: "checks:" + p.ID, Kind: ItemPlanOutput, Text: checks})
		}
	}

	if at == 0 {
		at = len(view.Items)
	}
	view.Items = slices.Insert(view.Items, at, output...)
	if note != "" {
		title := p.Title
		tone := ToneWarn
		if v.Paused {
			title = locales.TaskPaused() + " · " + title
		} else if stage == proto.PlanStageBlocked {
			tone = ToneBad
		}
		view.Items = append(view.Items, Item{ID: planNoteTarget(p.ID), Kind: ItemPlanOutput, Text: title, Detail: note, Tone: tone})
	}
}
