package client

import (
	"encoding/json"

	"github.com/shqingda/versta/proto"
)

// ReadPlan refreshes on bind and on Ogma plan notifications. A late reply
// belongs to the original session and must not overwrite a newer plan.
func (c *Client) ReadPlan() []proto.Command {
	if !c.CanAct() || c.Current.Engine != "" || !c.planDirty || c.PlanPending || len(c.Entries) == 0 && c.Current.Agent != proto.AgentPlan {
		return nil
	}
	c.planDirty = false
	p := &pending{}
	cmd := c.send(proto.MethodReadPlan, proto.SessionRef{SessionID: c.Current.ID}, p)
	c.planReq = cmd.ID
	p.done = func(raw json.RawMessage) []proto.Command {
		if c.planReq != cmd.ID {
			return nil
		}
		var v proto.Plan
		if json.Unmarshal(raw, &v) == nil && v.ID != "" {
			c.Plan = &v
		} else {
			c.Plan = nil
		}
		return nil
	}
	p.failed = func(e *proto.Error) []proto.Command {
		if c.planReq == cmd.ID && (c.Plan != nil || c.Current != nil && c.Current.Agent == proto.AgentPlan) {
			c.notice("fail", "%s", e.Message)
		}
		return nil
	}
	return []proto.Command{cmd}
}

func (c *Client) ActOnPlan(id, action string) ([]proto.Command, error) {
	return c.ActOnPlanWithNote(id, action, "")
}

func (c *Client) ActOnPlanWithNote(id, action, note string) ([]proto.Command, error) {
	return c.planAction(id, proto.PlanAction{Action: action, Note: note})
}

// ConfirmPlanCommands approves or verifies a plan with the verification
// commands the user saw and confirmed.
func (c *Client) ConfirmPlanCommands(id, action string, commands []string) ([]proto.Command, error) {
	if commands == nil {
		commands = []string{}
	}
	return c.planAction(id, proto.PlanAction{Action: action, Commands: commands})
}

// ExpectPlanFailure says that a failed command was meant to fail.
func (c *Client) ExpectPlanFailure(id, callID string) ([]proto.Command, error) {
	return c.planAction(id, proto.PlanAction{Action: "expect_failure", CallID: callID})
}

// StopPlanWork ends the verification or review of the plan.
func (c *Client) StopPlanWork(id string) ([]proto.Command, error) {
	if !c.CanAct() || c.Plan == nil || c.Plan.ID != id || c.Plan.Acceptance.Running == "" {
		return nil, ErrNotReady
	}
	return c.mutation(proto.MethodCancel, proto.SessionRef{SessionID: sessionID(c.Current)}, nil)
}

func (c *Client) planAction(id string, act proto.PlanAction) ([]proto.Command, error) {
	action := act.Action
	if !c.CanAct() || c.Plan == nil || c.Plan.ID != id || c.PlanPending {
		return nil, ErrNotReady
	}
	if action == "pause" {
		return c.Cancel()
	}
	session := c.Current.ID
	startsTurn := action == "approve" || action == "resume" || action == "rework"
	c.PlanPending = true
	c.planPendingTurn = startsTurn
	act.SessionID, act.PlanID, act.ExpectedBinding = session, id, c.Plan.Binding.Digest
	if action == "accept" && c.Plan.Acceptance.Review != nil {
		act.ExpectedReviewID = c.Plan.Acceptance.Review.ID
	}
	cmd := c.mutate(proto.MethodPlanAction, act, func(json.RawMessage) []proto.Command {
		if c.Current != nil && c.Current.ID == session {
			if !startsTurn {
				c.PlanPending = false
				c.planPendingTurn = false
			}
			c.planDirty = true
		}
		return nil
	})
	c.pending[cmd.ID].sessionID = session
	c.pending[cmd.ID].failed = func(e *proto.Error) []proto.Command {
		if c.Current != nil && c.Current.ID == session {
			c.PlanPending = false
			c.planPendingTurn = false
			c.planDirty = true
		}
		c.notice("fail", "%s", e.Message)
		return nil
	}
	c.pending[cmd.ID].interrupted = func(error) {
		if c.Current != nil && c.Current.ID == session {
			c.PlanPending = false
			c.planPendingTurn = false
		}
	}
	return []proto.Command{cmd}, nil
}
