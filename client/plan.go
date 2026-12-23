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
	if !c.CanAct() || c.Plan == nil || c.Plan.ID != id || c.PlanPending {
		return nil, ErrNotReady
	}
	if action == "pause" {
		return c.Cancel()
	}
	session := c.Current.ID
	c.PlanPending = true
	c.planPendingTurn = true
	cmd := c.mutate(proto.MethodPlanAction, proto.PlanAction{SessionID: session, PlanID: id, Action: action}, func(json.RawMessage) []proto.Command {
		if c.Current != nil && c.Current.ID == session {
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
