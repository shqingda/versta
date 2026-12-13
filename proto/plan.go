package proto

const (
	MethodReadPlan   = "plan.read"
	MethodPlanAction = "plan.action"
	EventPlanChanged = "plan.changed"
)

type PlanAction struct {
	SessionID string `json:"sessionId"`
	PlanID    string `json:"planId"`
	Action    string `json:"action"`
}

type Plan struct {
	ID         string     `json:"id"`
	Title      string     `json:"title"`
	Validation string     `json:"validation"`
	Steps      []PlanStep `json:"steps"`
	Approved   bool       `json:"approved"`
	Accepted   bool       `json:"accepted"`
	Unassigned Evidence   `json:"unassigned"`
	Incomplete bool       `json:"incomplete"`
}

type PlanStep struct {
	Text     string   `json:"text"`
	Status   string   `json:"status"`
	Note     string   `json:"note,omitempty"`
	Evidence Evidence `json:"evidence"`
}

type Evidence struct {
	Reliable int `json:"reliable"`
	Observed int `json:"observed"`
	Tools    []struct {
		CallID  string `json:"callId"`
		Name    string `json:"name"`
		Status  string `json:"status"`
		Preview string `json:"preview"`
	} `json:"tools"`
}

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
