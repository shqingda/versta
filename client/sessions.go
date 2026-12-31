package client

import (
	"encoding/json"
	"strings"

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
			c.Jobs = map[string][]proto.Job{}
			for _, s := range list {
				if len(s.Jobs) > 0 {
					c.Jobs[s.ID] = s.Jobs
				}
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
		if c.Watching {
			c.Phase = Ready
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

// said keeps what the agent last said, of any session.
func (c *Client) said(e proto.Event) {
	switch e.Type {
	case proto.EventTurnStart:
		delete(c.Said, e.SessionID)
	case proto.EventMessage:
		var m proto.Message
		if json.Unmarshal(e.Data, &m) != nil || m.Role != proto.Assistant {
			return
		}
		if text := strings.TrimSpace(m.PlainText()); text != "" {
			// Its beginning will do; the background keeps one for each session.
			c.Said[e.SessionID] = strings.Clone(strings.ToValidUTF8(text[:min(len(text), 4096)], ""))
		}
	}
}

// asked keeps what a session waits for, of any session.
func (c *Client) asked(e proto.Event) {
	switch e.Type {
	case proto.EventApprovalRequest:
		var a proto.Approval
		if json.Unmarshal(e.Data, &a) == nil {
			c.Asked[e.SessionID] = a
		}
	case proto.EventApprovalResolved:
		var a proto.ApprovalAnswer
		if json.Unmarshal(e.Data, &a) == nil && c.Asked[e.SessionID].ID == a.ApprovalID {
			delete(c.Asked, e.SessionID)
		}
	case proto.EventTurnStart, proto.EventTurnEnd:
		delete(c.Asked, e.SessionID)
	}
}

// mark follows a session that is not shown.
func (c *Client) mark(e proto.Event) {
	// want is still the session just left while a new one is created; bind,
	// unlike leave, takes the mark away.
	if e.SessionID == c.want && c.Marks[e.SessionID] == "" {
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

// queueKept lists a session from its first prompt on, though that still waits
// for another session.
func (c *Client) queueKept(e proto.Event) {
	var q proto.Queue
	if json.Unmarshal(e.Data, &q) != nil || len(q.Items) == 0 {
		return
	}
	for i := range c.Sessions {
		if s := &c.Sessions[i]; s.ID == e.SessionID && s.Empty {
			s.Empty = false
			if !e.At.IsZero() {
				s.Updated = e.At
			}
		}
	}
	if c.Current != nil && c.Current.ID == e.SessionID {
		c.Current.Empty = false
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
			c.Workspace = Workspace{BranchStale: true}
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

func sessionID(s *proto.Session) string {
	if s == nil {
		return ""
	}
	return s.ID
}
