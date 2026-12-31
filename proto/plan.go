package proto

import "time"

const (
	MethodReadPlan   = "plan.read"
	MethodPlanAction = "plan.action"
	EventPlanChanged = "plan.changed"
)

// PlanAction is "approve", which starts a proposed plan, or "resume", which
// goes on with one that stopped before its last step.
type PlanAction struct {
	SessionID string `json:"sessionId"`
	PlanID    string `json:"planId"`
	Action    string `json:"action"`
}

// PlanPause says why a plan stopped before its last step.
type PlanPause struct {
	Kind      string    `json:"kind"` // "turn_ended", "cancelled", "step_limit", "max_tokens", "refusal", "error", "interrupted", "unknown"
	Reason    string    `json:"reason,omitempty"`
	StepIndex int       `json:"stepIndex,omitempty"` // 1-based last active/unfinished step, 0 if unknown
	StepText  string    `json:"stepText,omitempty"`
	TurnSeq   int64     `json:"turnSeq,omitempty"`
	At        time.Time `json:"at,omitempty"`
}

type Plan struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Validation string     `json:"validation"`
	Steps      []PlanStep `json:"steps"`
	Approved   bool       `json:"approved"`
	// List: the agent's own list for a task nobody was asked to approve. It
	// is Approved, has no title and is never paused.
	List  bool       `json:"list,omitempty"`
	Pause *PlanPause `json:"pause,omitempty"`
	// TurnSeq is the turn that last worked on it, 0 where that is not kept.
	TurnSeq int64       `json:"turnSeq,omitempty"`
	Budget  *TaskBudget `json:"budget,omitempty"`
	// A tool record may lack a step, or the kernel may have truncated the
	// history. Neither case can be attributed to a particular step.
	Unassigned         PlanEvidence `json:"unassigned,omitzero"`
	EvidenceIncomplete bool         `json:"evidenceIncomplete,omitempty"`
}

// TaskBudget is the active task's known spend, including its subtasks.
type TaskBudget struct {
	Calls    int     `json:"calls"`
	MaxCalls int     `json:"maxCalls"`
	Cost     float64 `json:"cost"`
	MaxCost  float64 `json:"maxCost"`
}

type PlanStep struct {
	Text     string       `json:"text"`
	Status   string       `json:"status"`
	Note     string       `json:"note,omitempty"`
	Evidence PlanEvidence `json:"evidence,omitzero"`
}

// PlanEvidence holds observations, not test results. In particular a successful
// tool call can be a read, or just the launch of a command.
type PlanEvidence struct {
	Recorded  int `json:"recorded,omitempty"`
	Observed  int `json:"observed,omitempty"`
	Completed int `json:"completed,omitempty"`
	Failed    int `json:"failed,omitempty"`
	Cancelled int `json:"cancelled,omitempty"`
	Unknown   int `json:"unknown,omitempty"`
}

// Complete reports whether execution is over, never whether the work passed.
// Unreported is a finished external turn with no individual step outcomes.
func (p Plan) Complete() bool {
	if !p.Approved || len(p.Steps) == 0 {
		return false
	}
	for _, step := range p.Steps {
		switch step.Status {
		case "completed", "blocked", "skipped", "failed", "cancelled", "unreported":
		default:
			return false
		}
	}
	return true
}
