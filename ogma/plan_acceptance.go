package ogma

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// PlanCheckRunner runs mandatory verification checks authoritatively on the host
// against the current workspace snapshot (never self-reported by the executor).
type PlanCheckRunner interface {
	RunCheck(ctx context.Context, req PlanCheckRequest) (proto.PlanCheck, error)
}

// PlanCheckRequest describes one verification check to run on the host.
type PlanCheckRequest struct {
	SessionID     string
	Cwd           string
	PlanID        string
	PlanHash      string
	WorkspaceHash string
	Check         proto.PlanCheck
}

// PlanReviewer performs an independent, read-only review in a separate context
// with a distinct reviewer identity.
type PlanReviewer interface {
	Review(ctx context.Context, req PlanReviewRequest) (proto.PlanReview, error)
}

// PlanReviewRequest supplies the bound plan, workspace path, and executor
// identity so the backend can enforce independence.
type PlanReviewRequest struct {
	SessionID         string
	Cwd               string
	Plan              proto.Plan
	Binding           proto.PlanBinding
	ExecutorActorID   string
	ExecutorSessionID string
}

type corroboratedCall struct {
	Call      proto.ToolCall
	Result    proto.ToolResult
	HasResult bool
	TurnSeq   int64
	Ended     int // the place of its result among those of the session
}

// corroborateEvidence cross-checks every tool listed in plan evidence against
// the session's durable SQLite event log by non-empty CallID.
func (s *Server) corroborateEvidence(ctx context.Context, sessionID string, plan *proto.Plan) (map[string]corroboratedCall, error) {
	evs, err := s.opts.Store.Events(ctx, sessionID, 0, 0, proto.EventTurnStart, proto.EventMessage)
	if err != nil {
		return nil, err
	}
	byCallID := buildCorroboratedCalls(evs)
	applyCorroboration(plan, byCallID)
	return byCallID, nil
}

func buildCorroboratedCalls(evs []store.Event) map[string]corroboratedCall {
	byCallID := make(map[string]corroboratedCall)
	var curTurnSeq int64
	ended := 0
	for _, ev := range evs {
		if ev.Type == proto.EventTurnStart {
			curTurnSeq = ev.Seq
			continue
		}
		if ev.Type != proto.EventMessage {
			continue
		}
		var msg proto.Message
		if json.Unmarshal(ev.Data, &msg) != nil {
			continue
		}
		for _, p := range msg.Parts {
			if p.ToolCall != nil && p.ToolCall.ID != "" {
				rec := byCallID[p.ToolCall.ID]
				rec.Call = *p.ToolCall
				if rec.TurnSeq == 0 {
					rec.TurnSeq = curTurnSeq
				}
				byCallID[p.ToolCall.ID] = rec
			}
			if p.ToolResult != nil && p.ToolResult.CallID != "" {
				rec := byCallID[p.ToolResult.CallID]
				rec.Result = *p.ToolResult
				rec.HasResult = true
				ended++
				rec.Ended = ended
				if rec.TurnSeq == 0 {
					rec.TurnSeq = curTurnSeq
				}
				byCallID[p.ToolResult.CallID] = rec
			}
		}
	}
	return byCallID
}

func applyCorroboration(plan *proto.Plan, byCallID map[string]corroboratedCall) {
	for i := range plan.Steps {
		corroborateTools(plan.Steps[i].Evidence.Tools, byCallID)
	}
	corroborateTools(plan.Unassigned.Tools, byCallID)
}

func corroborateTools(tools []proto.EvidenceTool, byCallID map[string]corroboratedCall) {
	for i := range tools {
		t := &tools[i]
		t.CommandKind = classifyCommandKind(t.Name)
		if t.CallID == "" {
			t.Attributed = false
			t.CommandOutcome = "unverified"
			t.OutputState = fallbackOutputState(t.Preview)
			continue
		}
		rec, ok := byCallID[t.CallID]
		if !ok || rec.Call.ID != t.CallID || rec.Call.Name != t.Name || (rec.HasResult && rec.Result.Name != "" && rec.Result.Name != t.Name) {
			t.Attributed = false
			t.CommandOutcome = "unverified"
			t.OutputState = fallbackOutputState(t.Preview)
			continue
		}
		t.Attributed = true
		t.Command = host.RedactSecrets(commandOf(rec.Call))
		if rec.HasResult {
			t.ExitCode = copyIntPtr(rec.Result.ExitCode)
			t.ProcessExited = copyBoolPtr(rec.Result.ProcessExited)
			if rec.Result.Content == "" {
				t.OutputState = "empty"
			} else {
				t.OutputState = "full"
			}
		} else {
			t.OutputState = fallbackOutputState(t.Preview)
		}
		t.CommandOutcome = classifyCommandOutcome(*t, rec)
	}
}

// evidenceTools are the tools of a plan: those of no step, then step by step.
func evidenceTools(plan proto.Plan) [][]proto.EvidenceTool {
	out := [][]proto.EvidenceTool{plan.Unassigned.Tools}
	for _, step := range plan.Steps {
		out = append(out, step.Evidence.Tools)
	}
	return out
}

func fallbackOutputState(preview string) string {
	if preview != "" {
		return "preview_only"
	}
	return "unavailable"
}

func classifyCommandKind(name string) string {
	switch name {
	case "shell", "run_command":
		return "exec"
	case "terminal_start", "terminal_read", "terminal_send", "terminal_stop", "terminal_run":
		return "terminal_io"
	case "write_file", "edit_file":
		return "edit"
	case "read_file", "list_dir", "list_files", "search", "git_status", "git_diff":
		return "read"
	default:
		return "other"
	}
}

func classifyCommandOutcome(tool proto.EvidenceTool, rec corroboratedCall) string {
	if !rec.HasResult && (tool.Status == "in_progress" || tool.Status == "running" || tool.Status == "pending") {
		return "running"
	}
	if tool.Status == "failed" || (rec.HasResult && (rec.Result.IsError || (rec.Result.ExitCode != nil && *rec.Result.ExitCode != 0))) {
		return "failed"
	}
	if tool.Status == "skipped" || (rec.HasResult && rec.Result.Skipped) {
		return "skipped"
	}
	switch tool.CommandKind {
	case "terminal_io":
		return "unverified"
	case "exec":
		if rec.HasResult {
			if skipped, _ := detectSkippedTestOutput(rec.Result.Content); skipped {
				return "skipped"
			}
			if rec.Result.ExitCode != nil && *rec.Result.ExitCode == 0 && (tool.OutputState == "full" || tool.OutputState == "empty") {
				return "passed"
			}
		}
		return "unverified"
	default:
		if tool.Status == "completed" && rec.HasResult && !rec.Result.IsError {
			return "passed"
		}
		return "unverified"
	}
}

var (
	reGoSkipLine       = regexp.MustCompile(`(?m)^\s*---\s+SKIP:`)
	reNoTestFiles      = regexp.MustCompile(`(?i)\[no test files\]|no tests to run`)
	reZeroPassed       = regexp.MustCompile(`(?i)\b0\s+passed\b`)
	rePositiveSkipped  = regexp.MustCompile(`(?i)\b([1-9]\d*)\s+(?:tests?\s+)?skipped\b`)
	reSkippedCountEq   = regexp.MustCompile(`(?i)\bskipped\s*[:=]\s*([1-9]\d*)\b`)
	reZeroSkipped      = regexp.MustCompile(`(?i)\b0\s+(?:tests?\s+)?skipped\b|\bskipped\s*[:=]\s*0\b`)
	reAnySkippedWord   = regexp.MustCompile(`(?i)\bskipped\b`)
	reStartLineSkipped = regexp.MustCompile(`(?m)^\s*SKIP(?:PED)?\b`)
)

// detectSkippedTestOutput detects skipped test indicators in command output,
// avoiding false positives on passing summaries like "0 skipped" or "skipped: 0".
func detectSkippedTestOutput(content string) (bool, int) {
	if strings.TrimSpace(content) == "" {
		return false, 0
	}
	count := len(reGoSkipLine.FindAllStringIndex(content, -1))
	if count > 0 {
		return true, count
	}
	if reNoTestFiles.MatchString(content) || reZeroPassed.MatchString(content) {
		return true, 1
	}
	if m := rePositiveSkipped.FindStringSubmatch(content); len(m) == 2 {
		return true, parsePositiveInt(m[1])
	}
	if m := reSkippedCountEq.FindStringSubmatch(content); len(m) == 2 {
		return true, parsePositiveInt(m[1])
	}
	if reStartLineSkipped.MatchString(content) {
		return true, 1
	}
	cleaned := reZeroSkipped.ReplaceAllString(content, "")
	if reAnySkippedWord.MatchString(cleaned) {
		return true, 1
	}
	return false, 0
}

func parsePositiveInt(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			break
		}
		n = n*10 + int(s[i]-'0')
	}
	if n <= 0 {
		return 1
	}
	return n
}

func computePlanHash(plan proto.Plan) string {
	steps := make([]string, len(plan.Steps))
	for i, st := range plan.Steps {
		steps[i] = st.Text
	}
	raw, _ := json.Marshal(struct {
		ID         string   `json:"id"`
		Title      string   `json:"title"`
		Validation string   `json:"validation"`
		Steps      []string `json:"steps"`
	}{
		ID:         plan.ID,
		Title:      plan.Title,
		Validation: plan.Validation,
		Steps:      steps,
	})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type canonicalEvidenceTool struct {
	CallID         string `json:"callId"`
	Name           string `json:"name"`
	Status         string `json:"status"`
	Attributed     bool   `json:"attributed"`
	CommandKind    string `json:"commandKind"`
	CommandOutcome string `json:"commandOutcome"`
	ExitCode       *int   `json:"exitCode,omitempty"`
	ProcessExited  *bool  `json:"processExited,omitempty"`
	OutputState    string `json:"outputState"`
	OutputSHA256   string `json:"outputSha256,omitempty"`
}

type canonicalEvidence struct {
	Reliable int                     `json:"reliable"`
	Observed int                     `json:"observed"`
	Tools    []canonicalEvidenceTool `json:"tools"`
}

type canonicalStep struct {
	Status   string            `json:"status"`
	Note     string            `json:"note,omitempty"`
	Evidence canonicalEvidence `json:"evidence"`
}

type canonicalCheck struct {
	ID             string                `json:"id"`
	Title          string                `json:"title"`
	Command        string                `json:"command,omitempty"`
	Required       bool                  `json:"required"`
	Phase          string                `json:"phase,omitempty"`
	Status         proto.PlanCheckStatus `json:"status"`
	ExitCode       *int                  `json:"exitCode,omitempty"`
	SkippedCount   int                   `json:"skippedCount,omitempty"`
	EvidenceCallID string                `json:"evidenceCallId,omitempty"`
	OutputState    string                `json:"outputState,omitempty"`
	PlanHash       string                `json:"planHash,omitempty"`
	WorkspaceHash  string                `json:"workspaceHash,omitempty"`
}

func toCanonicalEvidence(ev proto.Evidence, corroborated map[string]corroboratedCall) canonicalEvidence {
	out := canonicalEvidence{
		Reliable: ev.Reliable,
		Observed: ev.Observed,
		Tools:    make([]canonicalEvidenceTool, len(ev.Tools)),
	}
	for i, t := range ev.Tools {
		ct := canonicalEvidenceTool{
			CallID:         t.CallID,
			Name:           t.Name,
			Status:         t.Status,
			Attributed:     t.Attributed,
			CommandKind:    t.CommandKind,
			CommandOutcome: t.CommandOutcome,
			ExitCode:       t.ExitCode,
			ProcessExited:  t.ProcessExited,
			OutputState:    t.OutputState,
		}
		if t.CallID != "" {
			if rec, ok := corroborated[t.CallID]; ok && rec.HasResult {
				sum := sha256.Sum256([]byte(rec.Result.Content))
				ct.OutputSHA256 = hex.EncodeToString(sum[:])
			}
		}
		out.Tools[i] = ct
	}
	return out
}

func computeEvidenceHash(plan proto.Plan, corroborated map[string]corroboratedCall, checks []proto.PlanCheck) string {
	steps := make([]canonicalStep, len(plan.Steps))
	for i, st := range plan.Steps {
		steps[i] = canonicalStep{
			Status:   st.Status,
			Note:     st.Note,
			Evidence: toCanonicalEvidence(st.Evidence, corroborated),
		}
	}
	canonChecks := make([]canonicalCheck, len(checks))
	for i, c := range checks {
		canonChecks[i] = canonicalCheck{
			ID:             c.ID,
			Title:          c.Title,
			Command:        c.Command,
			Required:       c.Required,
			Phase:          c.Phase,
			Status:         c.Status,
			ExitCode:       c.ExitCode,
			SkippedCount:   c.SkippedCount,
			EvidenceCallID: c.EvidenceCallID,
			OutputState:    c.OutputState,
			PlanHash:       c.PlanHash,
			WorkspaceHash:  c.WorkspaceHash,
		}
	}
	raw, _ := json.Marshal(struct {
		Steps      []canonicalStep   `json:"steps"`
		Unassigned canonicalEvidence `json:"unassigned"`
		Incomplete bool              `json:"incomplete"`
		Checks     []canonicalCheck  `json:"checks"`
	}{
		Steps:      steps,
		Unassigned: toCanonicalEvidence(plan.Unassigned, corroborated),
		Incomplete: plan.Incomplete,
		Checks:     canonChecks,
	})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func computeBindingDigest(b proto.PlanBinding) string {
	if b.SessionID == "" || b.PlanID == "" || b.PlanHash == "" || b.WorkspaceHash == "" || b.EvidenceHash == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(b.SessionID + "\x00" + b.PlanID + "\x00" + b.PlanHash + "\x00" + b.WorkspaceHash + "\x00" + b.EvidenceHash))
	return hex.EncodeToString(sum[:])
}

func baseChecksForPlan(plan proto.Plan, st store.PlanStateRecord) []proto.PlanCheck {
	if st.PlanID == plan.ID && len(st.Checks) > 0 {
		out := make([]proto.PlanCheck, len(st.Checks))
		copy(out, st.Checks)
		return out
	}
	title := strings.TrimSpace(plan.Validation)
	if title == "" {
		title = "Plan validation"
	}
	return []proto.PlanCheck{{
		ID:       "plan-validation",
		Title:    title,
		Required: true,
		Phase:    "verification",
		Status:   proto.CheckUnrun,
	}}
}

func evaluateChecks(
	plan proto.Plan,
	st store.PlanStateRecord,
	planHash, workspaceHash string,
	corroborated map[string]corroboratedCall,
) ([]proto.PlanCheck, []proto.PlanBlocker, string) {
	synthesized := !(st.PlanID == plan.ID && len(st.Checks) > 0)
	checks := baseChecksForPlan(plan, st)
	var blockers []proto.PlanBlocker

	reproCallIDs := map[string]bool{}
	if st.PlanID == plan.ID {
		for _, h := range st.CheckHistory {
			if h.Phase == "repro" && h.EvidenceCallID != "" {
				reproCallIDs[h.EvidenceCallID] = true
			}
		}
		for _, c := range st.Checks {
			if c.Phase == "repro" && c.EvidenceCallID != "" {
				reproCallIDs[c.EvidenceCallID] = true
			}
		}
	}

	requiredVerificationCount := 0
	passedRequiredVerification := 0
	anyRunning := false
	anyStale := false
	anyUnrun := false
	anyHardBlock := false

	for i := range checks {
		chk := &checks[i]
		if !chk.Required {
			continue
		}
		if chk.Phase == "repro" {
			// Expected-fail reproduction is preserved for history but NEVER satisfies verification.
			anyHardBlock = true
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "check_unrun",
				CheckID: chk.ID,
				Detail:  fmt.Sprintf("check %q is a repro run and cannot satisfy final verification", chk.Title),
			})
			continue
		}
		requiredVerificationCount++
		switch chk.Status {
		case proto.CheckRunning:
			anyRunning = true
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "check_running",
				CheckID: chk.ID,
				Detail:  fmt.Sprintf("check %q is still running", chk.Title),
			})
		case proto.CheckPassed:
			switch {
			case chk.Phase != "verification":
				chk.Status = proto.CheckUnverified
				anyHardBlock = true
				blockers = append(blockers, proto.PlanBlocker{
					Code:    "check_unverified",
					CheckID: chk.ID,
					Detail:  fmt.Sprintf("check %q is not marked as final verification", chk.Title),
				})
			case chk.SkippedCount > 0:
				chk.Status = proto.CheckSkipped
				anyHardBlock = true
				blockers = append(blockers, proto.PlanBlocker{
					Code:    "check_skipped",
					CheckID: chk.ID,
					Detail:  fmt.Sprintf("check %q reported %d skipped test(s)", chk.Title, chk.SkippedCount),
				})
			case chk.ExitCode == nil:
				chk.Status = proto.CheckUnverified
				anyHardBlock = true
				blockers = append(blockers, proto.PlanBlocker{
					Code:    "check_unverified",
					CheckID: chk.ID,
					Detail:  fmt.Sprintf("check %q is missing a verified exit code", chk.Title),
				})
			case *chk.ExitCode != 0:
				chk.Status = proto.CheckFailed
				anyHardBlock = true
				blockers = append(blockers, proto.PlanBlocker{
					Code:    "check_failed",
					CheckID: chk.ID,
					Detail:  fmt.Sprintf("check %q exited with code %d", chk.Title, *chk.ExitCode),
				})
			case chk.OutputState != "full" && chk.OutputState != "empty":
				chk.Status = proto.CheckUnverified
				anyHardBlock = true
				blockers = append(blockers, proto.PlanBlocker{
					Code:    "check_unverified",
					CheckID: chk.ID,
					Detail:  fmt.Sprintf("check %q output is incomplete (%q)", chk.Title, chk.OutputState),
				})
			case planHash == "" || workspaceHash == "" || chk.PlanHash != planHash || chk.WorkspaceHash != workspaceHash:
				chk.Status = proto.CheckStale
				anyStale = true
				blockers = append(blockers, proto.PlanBlocker{
					Code:    "check_stale",
					CheckID: chk.ID,
					Detail:  fmt.Sprintf("check %q is stale for the current plan or workspace", chk.Title),
				})
			default:
				// If bound to a corroborated call, double-check its durable result.
				if chk.EvidenceCallID != "" {
					rec, ok := corroborated[chk.EvidenceCallID]
					if !ok || rec.Call.ID != chk.EvidenceCallID || !rec.HasResult || rec.Result.CallID != chk.EvidenceCallID ||
						(rec.Result.Name != "" && rec.Result.Name != rec.Call.Name) || classifyCommandKind(rec.Call.Name) != "exec" ||
						rec.Result.ExitCode == nil || (rec.Result.ProcessExited != nil && !*rec.Result.ProcessExited) {
						chk.Status = proto.CheckUnavailable
						anyHardBlock = true
						blockers = append(blockers, proto.PlanBlocker{Code: "check_unavailable", CheckID: chk.ID, Detail: "missing or mismatched command evidence"})
						continue
					} else {
						if rec.Result.IsError || (rec.Result.ExitCode != nil && *rec.Result.ExitCode != 0) {
							chk.Status = proto.CheckFailed
							anyHardBlock = true
							blockers = append(blockers, proto.PlanBlocker{
								Code:    "check_failed",
								CheckID: chk.ID,
								Detail:  fmt.Sprintf("corroborated evidence for check %q failed", chk.Title),
							})
							continue
						}
						if rec.Result.Skipped {
							chk.Status = proto.CheckSkipped
							anyHardBlock = true
							blockers = append(blockers, proto.PlanBlocker{
								Code:    "check_skipped",
								CheckID: chk.ID,
								Detail:  fmt.Sprintf("corroborated evidence for check %q was skipped", chk.Title),
							})
							continue
						}
						if skipped, n := detectSkippedTestOutput(rec.Result.Content); skipped {
							chk.Status = proto.CheckSkipped
							chk.SkippedCount = max(chk.SkippedCount, n)
							anyHardBlock = true
							blockers = append(blockers, proto.PlanBlocker{
								Code:    "check_skipped",
								CheckID: chk.ID,
								Detail:  fmt.Sprintf("corroborated output for check %q contains skipped tests", chk.Title),
							})
							continue
						}
					}
				}
				passedRequiredVerification++
			}
		case proto.CheckFailed:
			anyHardBlock = true
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "check_failed",
				CheckID: chk.ID,
				Detail:  firstNonEmpty(chk.Reason, fmt.Sprintf("check %q failed", chk.Title)),
			})
		case proto.CheckSkipped:
			anyHardBlock = true
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "check_skipped",
				CheckID: chk.ID,
				Detail:  firstNonEmpty(chk.Reason, fmt.Sprintf("check %q was skipped", chk.Title)),
			})
		case proto.CheckStale:
			anyStale = true
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "check_stale",
				CheckID: chk.ID,
				Detail:  firstNonEmpty(chk.Reason, fmt.Sprintf("check %q is stale", chk.Title)),
			})
		case proto.CheckUnavailable:
			anyHardBlock = true
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "check_unavailable",
				CheckID: chk.ID,
				Detail:  firstNonEmpty(chk.Reason, fmt.Sprintf("check %q could not run", chk.Title)),
			})
		case proto.CheckUnverified:
			anyHardBlock = true
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "check_unverified",
				CheckID: chk.ID,
				Detail:  firstNonEmpty(chk.Reason, fmt.Sprintf("check %q is unverified", chk.Title)),
			})
		default:
			chk.Status = proto.CheckUnrun
			anyUnrun = true
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "check_unrun",
				CheckID: chk.ID,
				Detail:  firstNonEmpty(chk.Reason, fmt.Sprintf("mandatory check %q has not run", chk.Title)),
			})
		}
	}

	if requiredVerificationCount == 0 {
		anyHardBlock = true
		blockers = append(blockers, proto.PlanBlocker{
			Code:   "no_checks",
			Detail: "plan has no mandatory final verification checks",
		})
	}

	// Global evidence corroboration checks (apply even if structured checks exist).
	if plan.Incomplete {
		anyHardBlock = true
		blockers = append(blockers, proto.PlanBlocker{
			Code:   "evidence_incomplete",
			Detail: "plan execution evidence is incomplete",
		})
	}

	// The last run of a command counts: one that failed or skipped tests no
	// longer does once the very same passed later, or as a check of this
	// version. Another failure has to be fixed, or said to be meant.
	lastPass := map[string]int{}
	for _, tools := range evidenceTools(plan) {
		for _, tool := range tools {
			rec := corroborated[tool.CallID]
			if cmd := shellCommand(rec.Call); tool.Attributed && tool.CommandKind == "exec" && tool.CommandOutcome == "passed" && cmd != "" {
				lastPass[cmd] = max(lastPass[cmd], rec.Ended)
			}
		}
	}
	for _, chk := range checks {
		if chk.Status == proto.CheckPassed && chk.Command != "" {
			lastPass[chk.Command] = math.MaxInt
		}
	}
	superseded := func(tool proto.EvidenceTool) bool {
		rec := corroborated[tool.CallID]
		cmd := shellCommand(rec.Call)
		return tool.Attributed && cmd != "" && rec.HasResult && lastPass[cmd] > rec.Ended
	}

	hasTerminalIO := false
	hasExec := false
	hasMissingExitCodeExec := false
	scanTools := func(stepNum int, tools []proto.EvidenceTool) {
		for _, tool := range tools {
			if !tool.Attributed {
				anyHardBlock = true
				blockers = append(blockers, proto.PlanBlocker{
					Code:   "unattributed_evidence",
					Step:   stepNum,
					Detail: fmt.Sprintf("tool %q has missing or uncorroborated callId", tool.Name),
				})
			}
			switch tool.CommandKind {
			case "terminal_io":
				hasTerminalIO = true
				if tool.CommandOutcome == "failed" && !reproCallIDs[tool.CallID] {
					anyHardBlock = true
					blockers = append(blockers, proto.PlanBlocker{
						Code:    "check_failed",
						Step:    stepNum,
						CallID:  tool.CallID,
						Command: firstNonEmpty(tool.Command, tool.Name),
						Detail:  fmt.Sprintf("terminal tool %q failed", tool.Name),
					})
				}
			case "exec":
				hasExec = true
				switch tool.CommandOutcome {
				case "failed":
					if !reproCallIDs[tool.CallID] && !superseded(tool) {
						anyHardBlock = true
						blockers = append(blockers, proto.PlanBlocker{
							Code:    "check_failed",
							Step:    stepNum,
							CallID:  tool.CallID,
							Command: firstNonEmpty(tool.Command, tool.Name),
							Detail:  firstNonEmpty(tool.Command, tool.Name),
						})
					}
				case "skipped":
					if superseded(tool) {
						break
					}
					anyHardBlock = true
					blockers = append(blockers, proto.PlanBlocker{
						Code:    "check_skipped",
						Step:    stepNum,
						Command: tool.Command,
						Detail:  firstNonEmpty(tool.Command, tool.Name),
					})
				case "unverified":
					if tool.ExitCode == nil {
						hasMissingExitCodeExec = true
					}
				}
			}
		}
	}
	for i, step := range plan.Steps {
		scanTools(i+1, step.Evidence.Tools)
	}
	scanTools(0, plan.Unassigned.Tools)

	hasPassedVerification := requiredVerificationCount > 0 && passedRequiredVerification == requiredVerificationCount
	if !hasPassedVerification {
		if hasTerminalIO && !hasExec {
			anyHardBlock = true
			if synthesized && len(checks) > 0 && checks[0].Status == proto.CheckUnrun {
				checks[0].Status = proto.CheckUnverified
				checks[0].Reason = "terminal_read/terminal_start output alone does not verify command pass"
			}
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "terminal_output_only",
				CheckID: firstCheckID(checks),
				Detail:  "only terminal I/O tools were observed; command exit status is unverified",
			})
		} else if hasMissingExitCodeExec {
			anyHardBlock = true
			if synthesized && len(checks) > 0 && checks[0].Status == proto.CheckUnrun {
				checks[0].Status = proto.CheckUnverified
				checks[0].Reason = "command completed without a backend-verified exit code"
			}
			blockers = append(blockers, proto.PlanBlocker{
				Code:    "missing_exit_code",
				CheckID: firstCheckID(checks),
				Detail:  "command completed without a backend-verified exit code",
			})
		}
	}

	var verificationState string
	switch {
	case len(blockers) == 0 && hasPassedVerification:
		verificationState = "passed"
	case anyRunning && !anyHardBlock && !anyStale:
		verificationState = "running"
	case anyStale && !anyHardBlock && !anyRunning:
		verificationState = "stale"
	case anyUnrun && !anyHardBlock && !anyStale && !anyRunning:
		verificationState = "unrun"
	default:
		verificationState = "blocked"
	}
	return checks, blockers, verificationState
}

// ValidateReviewAttestation enforces backend-verified independence, read-only
// execution, exact version/workspace/evidence binding, and approval status.
func ValidateReviewAttestation(rev *proto.PlanReview, binding proto.PlanBinding, execActorID, execSessionID string) []proto.PlanBlocker {
	if rev == nil {
		return []proto.PlanBlocker{{
			Code:   "review_missing",
			Detail: "independent review has not been completed",
		}}
	}
	var blockers []proto.PlanBlocker
	if rev.BlockerCode == "reviewer_unavailable" || rev.Status == "blocked" {
		code := firstNonEmpty(rev.BlockerCode, "reviewer_unavailable")
		detail := firstNonEmpty(rev.BlockerReason, "independent reviewer is blocked or unavailable")
		blockers = append(blockers, proto.PlanBlocker{Code: code, Detail: detail})
	}
	if !rev.VerifiedByBackend {
		blockers = append(blockers, proto.PlanBlocker{
			Code:   "review_unverified",
			Detail: "review attestation was not verified by backend",
		})
	}
	if rev.Status != "blocked" {
		validID := func(id string) bool { return id != "" && strings.TrimSpace(id) == id }
		if !validID(rev.ID) || !validID(execActorID) || rev.ExecutorActorID != execActorID || !validID(rev.ReviewerActorID) || rev.ReviewerActorID == execActorID {
			blockers = append(blockers, proto.PlanBlocker{
				Code:   "self_review_rejected",
				Detail: "reviewer actor identity must be non-empty and distinct from executor",
			})
		}
		if !validID(execSessionID) || rev.ExecutorSessionID != execSessionID || !validID(rev.ReviewerSessionID) || rev.ReviewerSessionID == execSessionID {
			blockers = append(blockers, proto.PlanBlocker{
				Code:   "same_context_rejected",
				Detail: "reviewer session must be non-empty and distinct from executor session",
			})
		}
		if !rev.ReadOnly || !rev.IndependentContext {
			blockers = append(blockers, proto.PlanBlocker{
				Code:   "review_not_readonly",
				Detail: "independent review must run in a read-only independent context",
			})
		}
	}
	if binding.Digest == "" || rev.Binding != binding {
		blockers = append(blockers, proto.PlanBlocker{
			Code:   "review_stale",
			Detail: "independent review does not match current plan, workspace, or evidence binding",
		})
	}
	if rev.Status == "changes_requested" || hasBlockingFinding(rev.Findings) || len(rev.Unverified) > 0 {
		detail := firstNonEmpty(rev.Summary, "independent reviewer requested changes or reported unverified items")
		blockers = append(blockers, proto.PlanBlocker{
			Code:   "review_changes_requested",
			Detail: detail,
		})
	} else if rev.Status != "approved" && rev.Status != "blocked" {
		blockers = append(blockers, proto.PlanBlocker{
			Code:   "review_not_approved",
			Detail: fmt.Sprintf("independent review status is %q", rev.Status),
		})
	}
	return blockers
}

func hasBlockingFinding(findings []proto.PlanFinding) bool {
	for _, f := range findings {
		switch strings.ToUpper(strings.TrimSpace(f.Severity)) {
		case "P0", "P1", "BLOCKING":
			return true
		}
	}
	return false
}

func sortPlanFindings(findings []proto.PlanFinding) {
	rank := func(sev string) int {
		switch strings.ToUpper(strings.TrimSpace(sev)) {
		case "P0", "BLOCKING":
			return 0
		case "P1":
			return 1
		case "P2":
			return 2
		case "P3":
			return 3
		default:
			return 4
		}
	}
	slices.SortStableFunc(findings, func(a, b proto.PlanFinding) int {
		ra, rb := rank(a.Severity), rank(b.Severity)
		if ra != rb {
			return ra - rb
		}
		return strings.Compare(a.Title, b.Title)
	})
}

type acceptanceEvalInput struct {
	SessionID          string
	Plan               proto.Plan
	Running            bool
	WorkspaceHash      string
	WorkspaceErr       error
	Corroborated       map[string]corroboratedCall
	State              store.PlanStateRecord
	StateErr           error
	AcceptanceEnv      store.PlanAcceptanceEnvelope
	AcceptanceErr      error
	ExecutorActorID    string
	ExecutorSessionID  string
	CheckRunnerPresent bool
	ReviewerPresent    bool
}

// evaluateAcceptance runs the strict fail-closed acceptance state machine.
// Zero waivers exist: Accepted is set to true ONLY when Stage == PlanStageAccepted.
func evaluateAcceptance(in acceptanceEvalInput) (proto.PlanBinding, *proto.PlanPause, proto.PlanAcceptance) {
	plan := in.Plan
	planHash := computePlanHash(plan)

	var wsHash string
	if in.WorkspaceErr == nil {
		wsHash = in.WorkspaceHash
	}

	checks, checkBlockers, verificationState := evaluateChecks(plan, in.State, planHash, wsHash, in.Corroborated)

	binding := proto.PlanBinding{
		SessionID:     in.SessionID,
		PlanID:        plan.ID,
		PlanHash:      planHash,
		WorkspaceHash: wsHash,
		EvidenceHash:  computeEvidenceHash(plan, in.Corroborated, checks),
	}
	binding.Digest = computeBindingDigest(binding)

	acc := proto.PlanAcceptance{
		Checks:           checks,
		LegacyAcceptedID: in.AcceptanceEnv.LegacyAcceptedID,
		UserState:        "pending",
		ReviewState:      "none",
	}

	if in.AcceptanceEnv.Current != nil {
		acc.UserState = "stale"
	}

	// Determine latest review record for this plan if any.
	var latestReview *proto.PlanReview
	if in.State.PlanID == plan.ID && len(in.State.Reviews) > 0 {
		r := in.State.Reviews[len(in.State.Reviews)-1]
		latestReview = &r
	}

	// Non-approved plan: still in review_plan stage.
	if !plan.Approved {
		acc.Stage = proto.PlanStageReviewPlan
		acc.ExecutionState = "pending"
		acc.VerificationState = "unrun"
		acc.ReviewState = "none"
		return binding, nil, acc
	}

	// Currently executing a turn.
	if in.Running {
		acc.Stage = proto.PlanStageExecuting
		acc.ExecutionState = "executing"
		acc.VerificationState = verificationState
		if latestReview != nil {
			acc.Review = latestReview
			if binding.Digest == "" || latestReview.Binding != binding {
				acc.ReviewState = "stale"
			} else {
				acc.ReviewState = latestReview.Status
			}
		}
		return binding, nil, acc
	}

	// Approved, idle, and executor has not marked all steps complete -> paused.
	if !plan.Complete() {
		idx, text := inferPauseStep(plan.Steps)
		var pause *proto.PlanPause
		if in.State.PlanID == plan.ID && in.State.Pause != nil {
			p := *in.State.Pause
			if p.Kind == "" {
				p.Kind = "unknown"
			}
			if p.StepIndex == 0 && idx > 0 {
				p.StepIndex = idx
				p.StepText = text
			}
			pause = &p
		} else {
			pause = &proto.PlanPause{
				Kind:      "unknown",
				StepIndex: idx,
				StepText:  text,
			}
		}
		acc.Stage = proto.PlanStagePaused
		acc.ExecutionState = "paused"
		acc.VerificationState = verificationState
		acc.CanResume = true
		acc.Blockers = append(acc.Blockers, proto.PlanBlocker{
			Code:   "steps_incomplete",
			Step:   pause.StepIndex,
			Detail: "plan execution stopped before all steps completed",
		})
		if in.WorkspaceErr != nil {
			acc.Blockers = append(acc.Blockers, proto.PlanBlocker{
				Code:   "workspace_fingerprint_failed",
				Detail: in.WorkspaceErr.Error(),
			})
		}
		acc.Blockers = append(acc.Blockers, checkBlockers...)
		return binding, pause, acc
	}

	// Approved, idle, and all steps reported completed by executor.
	acc.ExecutionState = "executed"

	// Fail closed on corrupt persisted state or workspace fingerprint error.
	var hardBlockers []proto.PlanBlocker
	if in.StateErr != nil {
		hardBlockers = append(hardBlockers, proto.PlanBlocker{
			Code:   "plan_state_corrupt",
			Detail: in.StateErr.Error(),
		})
	}
	if in.AcceptanceErr != nil {
		hardBlockers = append(hardBlockers, proto.PlanBlocker{
			Code:   "acceptance_record_corrupt",
			Detail: in.AcceptanceErr.Error(),
		})
	}
	if in.WorkspaceErr != nil || binding.Digest == "" {
		detail := "failed to compute workspace fingerprint"
		if in.WorkspaceErr != nil {
			detail = in.WorkspaceErr.Error()
		}
		hardBlockers = append(hardBlockers, proto.PlanBlocker{
			Code:   "workspace_fingerprint_failed",
			Detail: detail,
		})
	}

	// Populate review summary visibility even if verification is blocked/stale.
	execActorID := firstNonEmpty(in.ExecutorActorID, in.State.ExecutorActorID)
	execSessionID := firstNonEmpty(in.ExecutorSessionID, in.State.ExecutorSessionID)
	if latestReview != nil {
		revCopy := *latestReview
		if binding.Digest == "" || revCopy.Binding != binding {
			revCopy.Status = "stale"
			acc.ReviewState = "stale"
		} else {
			acc.ReviewState = revCopy.Status
		}
		acc.Review = &revCopy
	}

	if len(hardBlockers) > 0 || verificationState != "passed" {
		acc.Stage = proto.PlanStageBlocked
		if len(hardBlockers) > 0 && verificationState == "passed" {
			acc.VerificationState = "blocked"
		} else {
			acc.VerificationState = verificationState
		}
		acc.Blockers = append(hardBlockers, checkBlockers...)
		acc.CanVerify = in.CheckRunnerPresent && in.WorkspaceErr == nil && in.StateErr == nil
		acc.CanResume = true
		acc.CanRework = true
		return binding, nil, acc
	}

	// Verification passed on exact current binding! Now evaluate independent review.
	acc.VerificationState = "passed"

	if latestReview == nil {
		if !in.ReviewerPresent {
			acc.ReviewState = "blocked"
			acc.Stage = proto.PlanStageBlocked
			acc.CanRework = true
			acc.CanResume = true
			acc.Blockers = []proto.PlanBlocker{{
				Code:   "reviewer_unavailable",
				Detail: "independent reviewer is unavailable; independence cannot be verified",
			}}
			return binding, nil, acc
		}
		acc.ReviewState = "none"
		acc.Stage = proto.PlanStagePendingReview
		acc.CanReview = true
		acc.CanRework = true
		acc.Blockers = []proto.PlanBlocker{{
			Code:   "review_missing",
			Detail: "independent read-only review is required before acceptance",
		}}
		return binding, nil, acc
	}

	// Latest review exists: validate attestation strictly.
	revCopy := *latestReview
	isStaleReview := binding.Digest == "" || revCopy.Binding != binding
	if isStaleReview {
		revCopy.Status = "stale"
		acc.Review = &revCopy
		acc.ReviewState = "stale"
		if !in.ReviewerPresent {
			acc.Stage = proto.PlanStageBlocked
			acc.CanRework = true
			acc.CanResume = true
			acc.Blockers = []proto.PlanBlocker{
				{Code: "review_stale", Detail: "prior independent review does not match current binding"},
				{Code: "reviewer_unavailable", Detail: "independent reviewer is unavailable; independence cannot be verified"},
			}
			return binding, nil, acc
		}
		acc.Stage = proto.PlanStagePendingReview
		acc.CanReview = true
		acc.CanRework = true
		acc.Blockers = []proto.PlanBlocker{{
			Code:   "review_stale",
			Detail: "prior independent review is stale; run a fresh independent review",
		}}
		return binding, nil, acc
	}

	reviewBlockers := ValidateReviewAttestation(&revCopy, binding, execActorID, execSessionID)
	acc.Review = &revCopy
	if len(reviewBlockers) > 0 {
		if revCopy.Status == "changes_requested" || hasBlockerCode(reviewBlockers, "review_changes_requested") {
			acc.ReviewState = "changes_requested"
		} else {
			acc.ReviewState = "blocked"
		}
		acc.Stage = proto.PlanStageBlocked
		acc.CanRework = true
		acc.CanResume = true
		// Allow re-trying review if reviewer is configured and failure was a rejected/blocked review.
		acc.CanReview = in.ReviewerPresent && acc.ReviewState != "changes_requested"
		acc.Blockers = reviewBlockers
		return binding, nil, acc
	}

	// Independent review is valid, distinct, read-only, approved, and bound to exact binding!
	acc.ReviewState = "approved"

	// Check strict v2 explicit user acceptance record.
	if rec := in.AcceptanceEnv.Current; rec != nil &&
		rec.SchemaVersion >= store.PlanAcceptanceSchemaVersion &&
		rec.Binding == binding &&
		rec.ReviewID == revCopy.ID &&
		rec.ConfirmedBy == "user" {
		recCopy := *rec
		acc.UserState = "accepted"
		acc.Stage = proto.PlanStageAccepted
		acc.Record = &recCopy
		return binding, nil, acc
	}

	// Waiting for explicit user final confirmation.
	if in.AcceptanceEnv.Current != nil {
		acc.UserState = "stale"
	} else {
		acc.UserState = "pending"
	}
	acc.Stage = proto.PlanStagePendingAcceptance
	acc.CanAccept = true
	acc.CanRework = true
	acc.Blockers = []proto.PlanBlocker{{
		Code:   "user_confirmation_required",
		Detail: "explicit user confirmation is required to mark plan accepted",
	}}
	return binding, nil, acc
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

func firstCheckID(checks []proto.PlanCheck) string {
	if len(checks) > 0 {
		return checks[0].ID
	}
	return ""
}

func hasBlockerCode(blockers []proto.PlanBlocker, code string) bool {
	for _, b := range blockers {
		if b.Code == code {
			return true
		}
	}
	return false
}

func formatBlockers(blockers []proto.PlanBlocker) string {
	if len(blockers) == 0 {
		return "unknown blocker"
	}
	parts := make([]string, 0, len(blockers))
	for _, b := range blockers {
		if b.Detail != "" {
			parts = append(parts, b.Code+": "+b.Detail)
		} else {
			parts = append(parts, b.Code)
		}
	}
	return strings.Join(parts, "; ")
}

func copyIntPtr(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func copyBoolPtr(p *bool) *bool {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
