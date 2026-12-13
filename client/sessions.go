package client

import (
	"encoding/json"

	"github.com/shqingda/versta/proto"
)

// 会话列表，以及列表上其他会话的状态标记。

// listSessions reads the session list. With bind it then shows a session:
// the one shown before a reconnect, else the workspace's newest, else a new
// one.
func (c *Client) listSessions(bind, autoCreate bool) proto.Command {
	return c.read(proto.MethodSessionList, nil, func(r json.RawMessage) []proto.Command {
		var list []proto.Session
		if err := json.Unmarshal(r, &list); err == nil {
			c.Sessions = list
			clear(c.Marks)
			for _, s := range list {
				switch {
				case s.State != "":
					c.Marks[s.ID] = s.State
				case s.Mark != "":
					c.Marks[s.ID] = s.Mark
				}
			}
		}
		if !bind {
			return nil
		}
		if c.want != "" {
			return []proto.Command{c.bind(c.want)}
		}
		// Archived ones are opened only when picked.
		next := ""
		for _, s := range c.Sessions {
			if s.Archived {
				continue
			}
			if s.Cwd == c.Cwd && c.Cwd != "" {
				return []proto.Command{c.bind(s.ID)}
			}
			if next == "" {
				next = s.ID
			}
		}
		// With no folder there is nothing to start a session in: the user
		// picks one first.
		if autoCreate && c.Cwd != "" {
			return []proto.Command{c.create()}
		}
		if next != "" {
			return []proto.Command{c.bind(next)}
		}
		c.Phase = Ready
		return nil
	})
}

// mark follows a session that is not shown.
func (c *Client) mark(e proto.Event) {
	if e.SessionID == c.want {
		return // being opened
	}
	switch e.Type {
	case proto.EventTurnStart, proto.EventApprovalResolved:
		c.Marks[e.SessionID] = "run"
	case proto.EventApprovalRequest:
		c.Marks[e.SessionID] = "wait"
	case proto.EventTurnEnd:
		var end proto.TurnEnd
		json.Unmarshal(e.Data, &end)
		c.Marks[e.SessionID] = "unread"
		if end.Error != "" {
			c.Marks[e.SessionID] = "fail"
		}
	}
}

func (c *Client) upsertSession(s proto.Session) {
	for i := range c.Sessions {
		if c.Sessions[i].ID == s.ID {
			c.Sessions[i] = s
			return
		}
	}
	c.Sessions = append([]proto.Session{s}, c.Sessions...)
}

func (c *Client) sessionUpdated(e proto.Event) {
	var s proto.Session
	if json.Unmarshal(e.Data, &s) != nil || s.ID == "" {
		return
	}
	c.upsertSession(s)
	if c.Current != nil && c.Current.ID == s.ID {
		if c.Current.Cwd != s.Cwd {
			c.Workspace.BranchStale = true
		}
		if s.Agent != c.Current.Agent {
			c.planDirty = true
		}
		if s.Model != c.Current.Model || s.Account != c.Current.Account {
			c.ContextStale = true // another model, another limit
		}
		*c.Current = s
	}
	if m := c.Marks[s.ID]; m != "run" && m != "wait" {
		if s.Mark != "" {
			c.Marks[s.ID] = s.Mark
		} else {
			delete(c.Marks, s.ID)
		}
	}
}

// returned keeps the prompts a session's stopped turns gave back.
func (c *Client) returned(e proto.Event) {
	var q proto.Queue
	if json.Unmarshal(e.Data, &q) != nil || len(q.Returned) == 0 {
		return
	}
	if c.Returned == nil {
		c.Returned = map[string][]string{}
	}
	for _, it := range q.Returned {
		if it.Text != "" {
			c.Returned[e.SessionID] = append(c.Returned[e.SessionID], it.Text)
		}
	}
}

func sessionID(s *proto.Session) string {
	if s == nil {
		return ""
	}
	return s.ID
}
