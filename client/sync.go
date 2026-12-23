package client

import (
	"encoding/json"
	"slices"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// 打开会话：先清空，再读会话和它的记录，最后补上期间到达的事件。

func (c *Client) create() proto.Command {
	if c.Settings == nil {
		return c.createSession(proto.SessionCreate{Cwd: c.Cwd, Engine: "default"}, false)
	}
	req := proto.SessionCreate{Cwd: c.Cwd, Engine: c.Settings.DefaultEngine}
	if req.Engine != "" {
		req.Model = c.Settings.EngineModel
	}
	return c.createSession(req, false)
}

// ReplaceFreshEngine changes the agent of an unsent conversation. The
// settings write may still be in flight, so pass Ogma's choices explicitly.
func (c *Client) ReplaceFreshEngine(engine, model string) ([]proto.Command, error) {
	if c.Phase != Ready || c.Current == nil || c.Busy || len(c.Entries) != 0 || len(c.Queued) != 0 {
		return nil, ErrNotReady
	}
	req := proto.SessionCreate{Cwd: c.Current.Cwd, Engine: engine, Model: model}
	if engine == "" && c.Settings != nil {
		req.Account, req.Model, req.Effort = c.Settings.Account, c.Settings.Model, c.Settings.Effort
	}
	c.Cwd = req.Cwd
	return []proto.Command{c.createSession(req, true)}, nil
}

func (c *Client) createSession(req proto.SessionCreate, carryDraft bool) proto.Command {
	previous := sessionID(c.Current)
	var draft string
	var images []proto.Image
	if carryDraft {
		draft, images = c.Draft, c.DraftImages
	}
	c.leave()
	c.Phase = Syncing
	c.ClearSide()
	c.resetTranscript()
	p := &pending{mutation: true}
	if req.Engine != "" || carryDraft {
		p.failed = func(e *proto.Error) []proto.Command {
			c.Phase = Ready
			c.notice("fail", "%s", e.Message)
			if previous != "" {
				return []proto.Command{c.bind(previous)}
			}
			return nil
		}
	}
	p.done = func(r json.RawMessage) []proto.Command {
		var s proto.Session
		if err := json.Unmarshal(r, &s); err != nil || s.ID == "" {
			c.fail(locales.CreateSessionEmpty())
			return nil
		}
		c.upsertSession(s)
		// Draft writes run in wire order before the snapshot read. Only copy
		// after successful creation so a failed switch keeps the original.
		var cmds []proto.Command
		if draft != "" {
			cmds = append(cmds, c.mutate(proto.MethodDraftSet, proto.DraftSet{SessionID: s.ID, Text: draft, Expected: proto.DraftRevision(nil)}, nil))
		}
		if len(images) > 0 {
			cmds = append(cmds, c.mutate(proto.MethodDraftSet, proto.DraftSet{SessionID: s.ID, Images: &images, Expected: proto.DraftRevision(nil)}, nil))
		}
		return append(cmds, c.bind(s.ID))
	}
	return c.send(proto.MethodSessionCreate, req, p)
}

// leave has the list go on showing how the open session stands once another
// takes its place. It must come before resetTranscript, which forgets that.
func (c *Client) leave() {
	switch {
	case c.Current == nil:
	case len(c.Approvals) > 0:
		c.Marks[c.Current.ID] = "wait"
	case c.Busy:
		c.Marks[c.Current.ID] = "run"
	}
}

// bind shows a session: it reads the session, then its whole log.
func (c *Client) bind(id string) proto.Command {
	if c.Current != nil && c.Current.ID != id {
		c.leave()
	}
	delete(c.Marks, id)
	c.Phase = Syncing
	if c.SideSession != id {
		c.ClearSide()
	}
	c.resetTranscript()
	c.want = id
	p := &pending{}
	p.done = func(r json.RawMessage) []proto.Command {
		if c.want != id {
			return nil // another session was asked for meanwhile
		}
		var s proto.Snapshot
		if err := json.Unmarshal(r, &s); err != nil || s.Session.ID == "" {
			c.fail(locales.ReadSessionEmpty())
			return nil
		}
		c.Current = &s.Session
		c.upsertSession(s.Session)
		c.Queued = s.Queued
		c.Draft, c.DraftImages = s.Draft, s.DraftImages
		c.snapshotSync = true
		c.snapshotRunning = s.Running
		c.snapshotActivity = s.LastActivityAt
		c.snapshotRevision = s.Revision
		if c.draftVersions == nil {
			c.draftVersions = make(map[string]string)
		}
		c.draftVersions[id] = s.DraftBase
		if s.DraftBase == "" {
			c.draftVersions[id] = proto.DraftRevision([]byte(s.Draft))
		}
		if c.redraft != "" {
			c.Draft, c.redraft = c.redraft, ""
			c.Redrafts++
		}
		if s.Revision > tailSize {
			c.cursor, c.trim = s.Revision-tailSize, true
		}
		return []proto.Command{c.catchUp()}
	}
	p.failed = func(e *proto.Error) []proto.Command {
		if e.Code != "not_found" {
			c.fail(e.Message)
			return nil
		}
		// Deleted meanwhile: show another rather than nothing.
		c.want = ""
		c.Sessions = slices.DeleteFunc(c.Sessions, func(s proto.Session) bool { return s.ID == id })
		return []proto.Command{c.listSessions(true, false)}
	}
	return c.send(proto.MethodSessionGet, proto.SessionRef{SessionID: id}, p)
}

// resetTranscript 清空跟着当前会话走的一切，再由 bind 重新读回来。
func (c *Client) resetTranscript() {
	c.sessionState = sessionState{ContextStale: true, Answering: map[string]bool{}}
	c.planState = planState{planDirty: true}
	c.resetChanges()
	c.Workspace = Workspace{BranchStale: true}
}

// catchUp reads the current session's log after the cursor, page by page,
// then applies what arrived meanwhile.
func (c *Client) catchUp() proto.Command {
	c.Phase = Syncing
	session := c.Current.ID
	q := proto.EventsQuery{SessionID: session, After: c.cursor, Limit: pageSize}
	return c.read(proto.MethodEvents, q, func(r json.RawMessage) []proto.Command {
		if c.Current == nil || c.Current.ID != session {
			return nil
		}
		var page proto.EventPage
		if dp, ok := c.decoded.(*proto.EventPage); ok && dp != nil {
			page = *dp
		} else if err := json.Unmarshal(r, &page); err != nil {
			c.fail(locales.ReadEventsFailed(err.Error()))
			return nil
		}
		events := page.Events
		if c.trim && len(events) > 0 {
			c.trim, c.Older = false, true
			c.cursor = events[0].Seq - 1
			events = events[firstTurn(events):]
			c.first = events[0].Seq
		}
		for _, e := range events {
			c.event(e)
		}
		if page.More {
			return []proto.Command{c.catchUp()}
		}
		if c.snapshotSync {
			c.snapshotSync = false
			if !c.snapshotRunning {
				if n := len(c.Turns); n > 0 && !c.Turns[n-1].Done {
					if c.snapshotRevision == 0 || c.Turns[n-1].Seq <= c.snapshotRevision {
						c.Busy = false
						c.Turns[n-1].MissingEnd = true
						c.endStream()
					}
				}
			} else {
				c.Busy = true
				if n := len(c.Turns); n == 0 || c.Turns[n-1].Done {
					c.Turns = append(c.Turns, Turn{
						Start:        c.snapshotActivity,
						LastActivity: c.snapshotActivity,
					})
				} else if c.snapshotActivity.After(c.Turns[n-1].LastActivity) {
					c.Turns[n-1].LastActivity = c.snapshotActivity
				}
			}
		}
		buffered, overflow := c.buffer, c.overflow
		c.buffer, c.overflow = nil, false
		c.Phase = Ready
		if overflow {
			return []proto.Command{c.catchUp()}
		}
		// Streaming events before a durable one the log already gave
		// belong to it: skip them.
		start := 0
		for i, e := range buffered {
			if e.Seq != 0 && e.Seq <= c.cursor {
				start = i + 1
			}
		}
		var cmds []proto.Command
		for _, e := range buffered[start:] {
			cmds = append(cmds, c.apply(e)...)
			if c.Phase != Ready {
				break // a gap asked for the log again
			}
		}
		if c.Phase == Ready && c.afterSync != nil {
			fn := c.afterSync
			c.afterSync = nil
			cmds = append(cmds, fn()...)
		}
		return cmds
	})
}
