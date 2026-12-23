package proto

import "time"

const (
	MethodReadPlan   = "plan.read"
	MethodPlanAction = "plan.action"
	EventPlanChanged = "plan.changed"
)

// PlanAction actions:
//
//	"approve" — approve read-only plan and begin execution
//	"resume"  — continue approved, unaccepted plan execution
//	"rework"  — send blocked/rejected plan back to executor with findings/blockers
//	"verify"  — run configured host/backend verification checks on current snapshot
//	"review"  — trigger independent read-only review (requires ExpectedBinding)
//	"accept"  — explicit user final confirmation (requires ExpectedBinding; NO waivers)
//	"expect_failure" — the user says that the failed command CallID was meant to
//	            fail; it never counts as a pass, the checks still have to
//
// A verify or review under way ends early with MethodCancel.
type PlanAction struct {
	SessionID        string `json:"sessionId"`
	PlanID           string `json:"planId"`
	Action           string `json:"action"`
	ExpectedReviewID string `json:"expectedReviewId,omitempty"`
	ExpectedBinding  string `json:"expectedBinding,omitempty"`
	Note             string `json:"note,omitempty"`
	// Commands, with "approve" and "verify", are the verification commands the
	// user confirmed, one check each; nil keeps those there are.
	Commands []string `json:"commands"`
	CallID   string   `json:"callId,omitempty"`
}

// PlanStage is the canonical lifecycle stage of a plan.
type PlanStage string

const (
	PlanStageReviewPlan        PlanStage = "review_plan"        // waiting for user to approve execution
	PlanStageExecuting         PlanStage = "executing"          // approved and turn running
	PlanStagePaused            PlanStage = "paused"             // approved, unfinished, idle
	PlanStageBlocked           PlanStage = "blocked"            // failed/skipped/unrun/unverified/stale checks or reviewer blocked/rejected
	PlanStagePendingReview     PlanStage = "pending_review"     // all mandatory checks passed; ready for independent review
	PlanStagePendingAcceptance PlanStage = "pending_acceptance" // independent review passed on exact binding; waiting for user confirm
	PlanStageAccepted          PlanStage = "accepted"           // explicit user confirmation persisted for exact binding
)

// PlanBinding cryptographically binds verification, independent review, and
// user acceptance to an exact session, plan revision, worktree content, and evidence state.
type PlanBinding struct {
	SessionID     string `json:"sessionId"`
	PlanID        string `json:"planId"`
	PlanHash      string `json:"planHash"`      // SHA-256(ID, Title, Validation, Steps[].Text)
	WorkspaceHash string `json:"workspaceHash"` // host.WorkspaceFingerprint (HEAD+Index+Status or fs digest)
	EvidenceHash  string `json:"evidenceHash"`  // SHA-256 of canonical steps, corroborated tools, and check outcomes
	Digest        string `json:"digest"`        // SHA-256(SessionID|PlanID|PlanHash|WorkspaceHash|EvidenceHash)
}

// PlanPause records durable interruption metadata when a plan stops before completion.
type PlanPause struct {
	Kind      string    `json:"kind"` // "turn_ended", "cancelled", "step_limit", "max_tokens", "refusal", "error", "interrupted", "unknown"
	Reason    string    `json:"reason,omitempty"`
	StepIndex int       `json:"stepIndex,omitempty"` // 1-based last active/unfinished step, 0 if unknown
	StepText  string    `json:"stepText,omitempty"`
	TurnSeq   int64     `json:"turnSeq,omitempty"`
	At        time.Time `json:"at,omitempty"`
}

// PlanCheckStatus is the strict evaluation state of one mandatory verification item.
type PlanCheckStatus string

const (
	CheckUnrun       PlanCheckStatus = "unrun"
	CheckRunning     PlanCheckStatus = "running"
	CheckPassed      PlanCheckStatus = "passed"
	CheckFailed      PlanCheckStatus = "failed"
	CheckSkipped     PlanCheckStatus = "skipped"
	CheckUnverified  PlanCheckStatus = "unverified"
	CheckUnavailable PlanCheckStatus = "unavailable"
	CheckStale       PlanCheckStatus = "stale"
)

// PlanCheck represents one verification requirement and its latest evaluated state.
type PlanCheck struct {
	ID             string          `json:"id"`
	Title          string          `json:"title"`
	Command        string          `json:"command,omitempty"`
	Required       bool            `json:"required"`
	Phase          string          `json:"phase,omitempty"` // "repro" (expected-fail) or "verification" (final)
	Status         PlanCheckStatus `json:"status"`
	ExitCode       *int            `json:"exitCode,omitempty"`
	SkippedCount   int             `json:"skippedCount,omitempty"`
	EvidenceCallID string          `json:"evidenceCallId,omitempty"`
	OutputState    string          `json:"outputState,omitempty"` // "full", "empty", "truncated", "preview_only", "unavailable"
	Reason         string          `json:"reason,omitempty"`
	Output         string          `json:"output,omitempty"` // the end of what the command printed, secrets masked
	PlanHash       string          `json:"planHash,omitempty"`
	WorkspaceHash  string          `json:"workspaceHash,omitempty"`
	CheckedAt      time.Time       `json:"checkedAt,omitempty"`
}

// PlanFinding is one defect reported by the independent reviewer, ordered by severity.
type PlanFinding struct {
	Severity     string `json:"severity"` // "P0", "P1", "P2", "P3"
	Title        string `json:"title"`
	Location     string `json:"location,omitempty"` // path:line
	Reproduction string `json:"reproduction,omitempty"`
	Impact       string `json:"impact,omitempty"`
}

// PlanReview is a backend-verified attestation produced by an independent read-only reviewer.
type PlanReview struct {
	ID                 string        `json:"id"`
	Status             string        `json:"status"` // "approved", "changes_requested", "blocked", "stale"
	Summary            string        `json:"summary,omitempty"`
	ExecutorActorID    string        `json:"executorActorId"`
	ExecutorSessionID  string        `json:"executorSessionId"`
	ReviewerActorID    string        `json:"reviewerActorId"`
	ReviewerSessionID  string        `json:"reviewerSessionId"`
	ReadOnly           bool          `json:"readOnly"`
	IndependentContext bool          `json:"independentContext"`
	VerifiedByBackend  bool          `json:"verifiedByBackend"`
	Binding            PlanBinding   `json:"binding"`
	Findings           []PlanFinding `json:"findings,omitempty"`
	Unverified         []string      `json:"unverified,omitempty"`
	BlockerCode        string        `json:"blockerCode,omitempty"`
	BlockerReason      string        `json:"blockerReason,omitempty"`
	ReviewedAt         time.Time     `json:"reviewedAt,omitempty"`
}

// PlanBlocker explains one concrete reason preventing review or acceptance.
type PlanBlocker struct {
	Code    string `json:"code"`
	CheckID string `json:"checkId,omitempty"`
	Step    int    `json:"step,omitempty"`
	CallID  string `json:"callId,omitempty"`  // the command that failed
	Command string `json:"command,omitempty"` // and what it ran
	Detail  string `json:"detail"`
}

// PlanAcceptanceRecord is the persisted explicit user confirmation (also exposed read-only).
type PlanAcceptanceRecord struct {
	SchemaVersion int         `json:"schemaVersion"` // 2 for strict version-bound records
	Binding       PlanBinding `json:"binding"`
	ReviewID      string      `json:"reviewId"`
	ConfirmedBy   string      `json:"confirmedBy"` // "user"
	ConfirmedAt   time.Time   `json:"confirmedAt"`
}

// PlanAcceptance summarizes the strict fail-closed acceptance state machine.
type PlanAcceptance struct {
	Stage             PlanStage             `json:"stage"`
	ExecutionState    string                `json:"executionState"`    // "pending", "executing", "paused", "executed"
	VerificationState string                `json:"verificationState"` // "unrun", "running", "passed", "blocked", "stale"
	ReviewState       string                `json:"reviewState"`       // "none", "running", "approved", "changes_requested", "blocked", "stale"
	UserState         string                `json:"userState"`         // "pending", "accepted", "stale"
	Checks            []PlanCheck           `json:"checks,omitempty"`
	Review            *PlanReview           `json:"review,omitempty"`
	Record            *PlanAcceptanceRecord `json:"record,omitempty"`
	Blockers          []PlanBlocker         `json:"blockers,omitempty"`
	Running           string                `json:"running,omitempty"` // "verify" or "review" while one is under way
	CanVerify         bool                  `json:"canVerify,omitempty"`
	CanReview         bool                  `json:"canReview,omitempty"`
	CanAccept         bool                  `json:"canAccept,omitempty"`
	CanResume         bool                  `json:"canResume,omitempty"`
	CanRework         bool                  `json:"canRework,omitempty"`
	LegacyAcceptedID  string                `json:"legacyAcceptedId,omitempty"` // historical-only from 0.3.2; NEVER grants Accepted
}

type Plan struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Validation string     `json:"validation"`
	Steps      []PlanStep `json:"steps"`
	Approved   bool       `json:"approved"`
	Accepted   bool       `json:"accepted"` // TRUE iff strict acceptance == PlanStageAccepted
	// Suggested are commands found in Validation, for the user to confirm.
	Suggested  []string       `json:"suggested,omitempty"`
	Unassigned Evidence       `json:"unassigned"`
	Incomplete bool           `json:"incomplete"`
	Binding    PlanBinding    `json:"binding"`
	Pause      *PlanPause     `json:"pause,omitempty"`
	Acceptance PlanAcceptance `json:"acceptance"`
}

type PlanStep struct {
	Text     string   `json:"text"`
	Status   string   `json:"status"`
	Note     string   `json:"note,omitempty"`
	Evidence Evidence `json:"evidence"`
}

// EvidenceTool describes one tool invocation attached to a plan step, enriched
// with backend corroboration and command status classification.
type EvidenceTool struct {
	CallID         string `json:"callId"`
	Name           string `json:"name"`
	Status         string `json:"status"`
	Preview        string `json:"preview"`
	Attributed     bool   `json:"attributed,omitempty"`     // true iff non-empty CallID corroborated in durable Versta events
	CommandKind    string `json:"commandKind,omitempty"`    // "exec", "terminal_io", "edit", "read", "other"
	CommandOutcome string `json:"commandOutcome,omitempty"` // "passed", "failed", "skipped", "unverified", "running"
	ExitCode       *int   `json:"exitCode,omitempty"`
	ProcessExited  *bool  `json:"processExited,omitempty"`
	OutputState    string `json:"outputState,omitempty"` // "full", "empty", "truncated", "preview_only", "unavailable"
	Command        string `json:"command,omitempty"`     // what a command tool ran, secrets masked
}

type Evidence struct {
	Reliable int            `json:"reliable"`
	Observed int            `json:"observed"`
	Tools    []EvidenceTool `json:"tools"`
}

// Complete reports strictly whether the executor marked all plan steps completed.
// It does NOT mean verification checks passed or the plan was accepted.
func (p Plan) Complete() bool {
	if !p.Approved || len(p.Steps) == 0 {
		return false
	}
	for _, step := range p.Steps {
		if step.Status != "completed" {
			return false
		}
	}
	return true
}
