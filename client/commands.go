package client

import (
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Flag pins, archives or marks a session.
func (c *Client) Flag(f proto.SessionFlag) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	return []proto.Command{c.mutate(proto.MethodSessionFlag, f, func(r json.RawMessage) []proto.Command {
		c.sessionUpdated(proto.Event{Data: r})
		return nil
	})}, nil
}

// Rename gives a session a title.
func (c *Client) Rename(id, title string) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	return []proto.Command{c.mutate(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: id, Title: &title}, func(r json.RawMessage) []proto.Command {
		c.sessionUpdated(proto.Event{Data: r})
		return nil
	})}, nil
}

// Retitle asks the kernel to summarize the session into a new title.
func (c *Client) Retitle(id string) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	if id == "" && c.Current != nil {
		id = c.Current.ID
	}
	if id == "" {
		return nil, ErrNotReady
	}
	return c.mutation(proto.MethodSessionRetitle, proto.SessionRef{SessionID: id}, func(r json.RawMessage) []proto.Command {
		c.sessionUpdated(proto.Event{Data: r})
		return nil
	})
}

// KeepMark saves the mark of a session whose turn ended with no window to
// show it.
func (c *Client) KeepMark(id, mark string) []proto.Command {
	return []proto.Command{c.read(proto.MethodSessionFlag, proto.SessionFlag{SessionID: id, Mark: &mark}, nil)}
}

// Seen clears the mark of a session whose ended turn the user has now
// seen.
func (c *Client) Seen(id string) []proto.Command {
	marked := c.Marks[id] == "unread" || c.Marks[id] == "fail"
	for i := range c.Sessions {
		if c.Sessions[i].ID == id && c.Sessions[i].Mark != "" {
			c.Sessions[i].Mark, marked = "", true
		}
	}
	if !marked || c.Phase != Ready {
		return nil
	}
	if c.Current != nil && c.Current.ID == id {
		c.Current.Mark = ""
	}
	if m := c.Marks[id]; m == "unread" || m == "fail" {
		delete(c.Marks, id)
	}
	none := ""
	return []proto.Command{c.read(proto.MethodSessionFlag, proto.SessionFlag{SessionID: id, Mark: &none}, nil)} // the user did not ask for it
}

// Prompt sends text and images to the current session. While a turn
// runs, the prompt waits in Queued and starts the next turn.
func (c *Client) Prompt(text string, images ...proto.Image) ([]proto.Command, error) {
	return c.prompt(false, text, images)
}

// ContinuePrompt sends a continuation prompt without attaching or modifying
// staged DraftImages.
func (c *Client) ContinuePrompt(text string) ([]proto.Command, error) {
	return c.prompt(false, text, nil)
}

// Steer sends text and images into the running turn, after its current
// tool calls; with none running it is a prompt.
func (c *Client) Steer(text string, images ...proto.Image) ([]proto.Command, error) {
	return c.prompt(true, text, images)
}

func (c *Client) prompt(steer bool, text string, images []proto.Image) ([]proto.Command, error) {
	if strings.TrimSpace(text) == "" && len(images) == 0 {
		return nil, errors.New(locales.NothingToSend())
	}
	c.Suggestion = ""
	p := proto.Prompt{SessionID: sessionID(c.Current), Text: text, Images: images, Steer: steer}
	cmds, err := c.mutation(proto.MethodPrompt, p, nil) // the queue streams what became of it
	if err == nil {
		c.pending[cmds[0].ID].text = text
		c.pending[cmds[0].ID].sessionID = p.SessionID
	}
	return cmds, err
}

// ReadContext asks how full the current session's context is.
func (c *Client) ReadContext() ([]proto.Command, error) {
	if !c.CanAct() || c.Current == nil {
		return nil, ErrNotReady
	}
	p := &pending{}
	cmd := c.send(proto.MethodContextUsage, proto.SessionRef{SessionID: c.Current.ID}, p)
	c.contextReq, c.ContextStale = cmd.ID, false
	p.done = func(r json.RawMessage) []proto.Command {
		var u proto.ContextUsage
		if c.contextReq == cmd.ID && json.Unmarshal(r, &u) == nil {
			c.Context = &u
		}
		return nil
	}
	// The count is an extra: without it the app shows none.
	p.failed = func(*proto.Error) []proto.Command { return nil }
	return []proto.Command{cmd}, nil
}

// ClearSide resets the ephemeral /btw side-question state.
func (c *Client) ClearSide() {
	c.SideSession, c.SideID, c.SideQuestion, c.SideAnswer, c.SideErr, c.SidePending = "", "", "", "", "", false
}

// DismissSide clears the ephemeral /btw state and cancels any in-flight side
// question on the kernel so the model stops generating immediately.
func (c *Client) DismissSide() []proto.Command {
	sid := c.SideSession
	pending := c.SidePending
	c.ClearSide()
	if !pending || sid == "" {
		return nil
	}
	cmds, err := c.mutation(proto.MethodSideCancel, proto.SideCancel{SessionID: sid}, nil)
	if err != nil {
		return nil
	}
	c.pending[cmds[0].ID].mutation = false
	return cmds
}

// SideAsk asks a one-off read-only side question (/btw) against the current
// session without interrupting its main turn or saving to its transcript.
func (c *Client) SideAsk(text string) ([]proto.Command, error) {
	q := strings.TrimSpace(text)
	if q == "" {
		return nil, errors.New(locales.NothingToSend())
	}
	sid := sessionID(c.Current)
	if sid == "" {
		return nil, ErrNotReady
	}
	c.sideSeq++
	qid := "side-" + strconv.Itoa(c.sideSeq)
	c.SideSession = sid
	c.SideID = qid
	c.SideQuestion = q
	c.SideAnswer = ""
	c.SideErr = ""
	c.SidePending = true
	cmds, err := c.mutation(proto.MethodSideAsk, proto.SideAsk{SessionID: sid, Text: q, QuestionID: qid}, func(r json.RawMessage) []proto.Command {
		var res proto.SideAskResult
		if err := json.Unmarshal(r, &res); err != nil {
			if c.SideSession == sid && c.SideID == qid {
				c.SidePending = false
				c.SideErr = err.Error()
			}
			return nil
		}
		if c.SideSession == sid && c.SideID == qid {
			c.SidePending = false
			c.SideAnswer = res.Answer
		}
		return nil
	})
	if err != nil {
		c.SidePending = false
		c.SideErr = err.Error()
		return nil, err
	}
	c.pending[cmds[0].ID].mutation = false // a disconnect ends it, see Disconnected
	c.pending[cmds[0].ID].failed = func(e *proto.Error) []proto.Command {
		if c.SideSession == sid && c.SideID == qid {
			c.SidePending = false
			c.SideErr = e.Message
		}
		return nil
	}
	return cmds, nil
}

// Rewind returns the current session to a prompt. Dropping the
// conversation reloads the log and keeps the prompt as the draft.
func (c *Client) Rewind(turn int64, action string) ([]proto.Command, error) {
	id := sessionID(c.Current)
	return c.mutation(proto.MethodRewind, proto.Rewind{SessionID: id, TurnSeq: turn, Action: action}, func(r json.RawMessage) []proto.Command {
		var out proto.RewindResult
		if json.Unmarshal(r, &out) != nil {
			return nil
		}
		if len(out.Conflicts) > 0 {
			c.notice("rewind", "%s", locales.RewindConflict(strings.Join(out.Conflicts, locales.ListSeparator())))
		}
		if out.Action == "code" || len(out.Conflicts) > 0 {
			return nil
		}
		if out.Action != "summarize" && out.Action != "summarize_before" {
			c.redraft = out.Prompt
		}
		return []proto.Command{c.bind(id)}
	})
}

// Retry rewinds the current session to turn (restoring code too when action
// is "both") and immediately re-sends that turn's prompt.
func (c *Client) Retry(turn int64, action string) ([]proto.Command, error) {
	return c.RetryEdited(turn, action, "")
}

func (c *Client) RetryEdited(turn int64, action, edited string) ([]proto.Command, error) {
	id := sessionID(c.Current)
	return c.mutation(proto.MethodRewind, proto.Rewind{SessionID: id, TurnSeq: turn, Action: action}, func(r json.RawMessage) []proto.Command {
		var out proto.RewindResult
		if json.Unmarshal(r, &out) != nil {
			return nil
		}
		if len(out.Conflicts) > 0 {
			c.notice("rewind", "%s", locales.RewindConflict(strings.Join(out.Conflicts, locales.ListSeparator())))
			return nil
		}
		cmds := []proto.Command{c.bind(id)}
		if edited != "" {
			out.Prompt = edited
		}
		if prompt := out.Prompt; strings.TrimSpace(prompt) != "" {
			c.afterSync = func() []proto.Command {
				next, _ := c.Prompt(prompt)
				return next
			}
		}
		return cmds
	})
}

// Compact has the kernel summarize the session's history now.
func (c *Client) Compact(focus ...string) ([]proto.Command, error) {
	text := "/compact"
	if len(focus) > 0 && strings.TrimSpace(focus[0]) != "" {
		text = "/compact " + strings.TrimSpace(focus[0])
	}
	p := proto.Prompt{SessionID: sessionID(c.Current), Text: text, Compact: true}
	return c.mutation(proto.MethodPrompt, p, nil)
}

// Shell runs a command line of the user's in the current session.
func (c *Client) Shell(command string) ([]proto.Command, error) {
	if strings.TrimSpace(command) == "" {
		return nil, errors.New(locales.NothingToSend())
	}
	sid := sessionID(c.Current)
	cmds, err := c.mutation(proto.MethodShell, proto.ShellRun{SessionID: sid, Command: command}, nil)
	if err == nil {
		c.pending[cmds[0].ID].text = command
		c.pending[cmds[0].ID].sessionID = sid
	}
	return cmds, err
}

// SetDraft keeps what the user is writing to a session.
// It needs no session open: it is sent as the user leaves one.
func (c *Client) SetDraft(sessionID, text string) ([]proto.Command, error) {
	return c.SaveDraft(sessionID, text, c.DraftBase(sessionID), "", nil)
}

// DraftBase is the last confirmed revision, not a queued write.
func (c *Client) DraftBase(id string) string {
	if v := c.draftVersions[id]; v != "" {
		return v
	}
	return proto.DraftRevision(nil)
}

// SaveDraft compares against the revision the editor actually saw, even after reconnect.
func (c *Client) SaveDraft(id, text, base, writeID string, notify func(error)) ([]proto.Command, error) {
	if c.Phase != Syncing && c.Phase != Ready {
		return nil, ErrNotReady
	}
	if base == "" {
		base = proto.DraftRevision(nil)
	}
	finish := func(err error) {
		if notify != nil {
			notify(err)
		} else if err != nil {
			c.notice("fail", "%s", err.Error())
		}
	}
	p := &pending{
		sessionID:   id,
		interrupted: func(err error) { finish(err) },
	}
	p.done = func(json.RawMessage) []proto.Command {
		if c.draftVersions == nil {
			c.draftVersions = map[string]string{}
		}
		if c.DraftBase(id) == base {
			c.draftVersions[id] = proto.DraftBase([]byte(text), writeID)
			if c.Current != nil && c.Current.ID == id {
				c.Draft = text
			}
		}
		finish(nil)
		return nil
	}
	p.failed = func(e *proto.Error) []proto.Command { finish(e); return nil }
	return []proto.Command{c.send(proto.MethodDraftSet, proto.DraftSet{SessionID: id, Text: text, Expected: base, WriteID: writeID}, p)}, nil
}

func (c *Client) SetDraftImages(images []proto.Image) ([]proto.Command, error) {
	if images == nil {
		images = []proto.Image{}
	}
	var previous []byte
	if len(c.DraftImages) > 0 {
		previous, _ = json.Marshal(c.DraftImages)
	}
	sid := sessionID(c.Current)
	cmds, err := c.mutation(proto.MethodDraftSet, proto.DraftSet{SessionID: sid, Images: &images, Expected: proto.DraftRevision(previous)}, nil)
	if err == nil {
		target := c.Current
		c.pending[cmds[0].ID].sessionID = sid
		c.pending[cmds[0].ID].done = func(json.RawMessage) []proto.Command {
			if c.Current == target {
				c.DraftImages = images
			}
			return nil
		}
	}
	return cmds, err
}

// Unqueue takes back a waiting prompt; SendNow makes it join the running
// turn.
func (c *Client) Unqueue(id string) ([]proto.Command, error) { return c.editQueue(id, "remove") }
func (c *Client) SendNow(id string) ([]proto.Command, error) { return c.editQueue(id, "steer") }

func (c *Client) ChangeQueued(id, text string) ([]proto.Command, error) {
	return c.mutation(proto.MethodQueueEdit, proto.QueueEdit{SessionID: sessionID(c.Current), ID: id, Text: text, Action: "edit"}, nil)
}

func (c *Client) ResumeQueue() ([]proto.Command, error) { return c.editQueue("", "resume") }

func (c *Client) editQueue(id, action string) ([]proto.Command, error) {
	return c.mutation(proto.MethodQueueEdit, proto.QueueEdit{SessionID: sessionID(c.Current), ID: id, Action: action}, nil)
}

// Cancel stops the current turn.
func (c *Client) Cancel() ([]proto.Command, error) {
	if !c.Busy {
		return nil, errors.New(locales.NothingRunning())
	}
	return c.mutation(proto.MethodCancel, proto.SessionRef{SessionID: sessionID(c.Current)}, nil)
}

// CancelRunning targets a tray task without changing the open conversation.
// A task may have finished or moved to approval while the menu was open.
func (c *Client) CancelRunning(id string) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	if c.Current != nil && c.Current.ID == id {
		if !c.Busy || len(c.Approvals) != 0 {
			return nil, nil
		}
	} else if c.Marks[id] != "run" {
		return nil, nil
	}
	return []proto.Command{c.mutate(proto.MethodCancel, proto.SessionRef{SessionID: id}, nil)}, nil
}

// Answer allows or denies an approval request; always allows the tool for
// the rest of the session.
func (c *Client) Answer(id string, allow, always bool) ([]proto.Command, error) {
	return c.answer(proto.ApprovalAnswer{ApprovalID: id, Allow: allow, Always: always})
}

// Respond answers an approval in full: declined with words, kept as a
// rule, or with the command changed.
func (c *Client) Respond(ans proto.ApprovalAnswer) ([]proto.Command, error) { return c.answer(ans) }

// RespondIn answers what a session waits for, whether it is shown or not. It
// sends nothing once that was answered.
func (c *Client) RespondIn(sessionID, id string, allow bool) ([]proto.Command, error) {
	if c.Asked[sessionID].ID != id || id == "" {
		return nil, nil
	}
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	ans := proto.ApprovalAnswer{SessionID: sessionID, ApprovalID: id, Allow: allow}
	if c.Current != nil && c.Current.ID == sessionID {
		return c.answer(ans)
	}
	return []proto.Command{c.mutate(proto.MethodApprovalRespond, ans, nil)}, nil
}

// Reply answers the model's question; an empty text skips it.
func (c *Client) Reply(id, text string) ([]proto.Command, error) {
	text = strings.TrimSpace(text)
	return c.answer(proto.ApprovalAnswer{ApprovalID: id, Allow: text != "", Text: text})
}

func (c *Client) answer(ans proto.ApprovalAnswer) ([]proto.Command, error) {
	id := ans.ApprovalID
	if c.Answering[id] {
		return nil, errors.New(locales.AlreadyAnswered())
	}
	ans.SessionID = sessionID(c.Current)
	cmds, err := c.mutation(proto.MethodApprovalRespond, ans, nil)
	if err == nil {
		c.Answering[id] = true
		c.pending[cmds[0].ID].failed = func(e *proto.Error) []proto.Command {
			delete(c.Answering, id)
			c.notice("fail", "%s", locales.ApprovalFailed(e.Message))
			return nil
		}
	}
	return cmds, err
}

// NewSession creates a session in the workspace and shows it.
func (c *Client) NewSession() ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	return []proto.Command{c.create()}, nil
}

// NewWith creates a session with the agent, account and model of req in the
// workspace and shows it.
func (c *Client) NewWith(req proto.SessionCreate) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	req.Cwd = c.Cwd
	return []proto.Command{c.createSession(req, false)}, nil
}

// NewSessionIn makes dir the workspace, creates a session there and
// shows it.
func (c *Client) NewSessionIn(dir string) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	c.Cwd = dir
	return []proto.Command{c.create()}, nil
}

// Open shows another session.
func (c *Client) Open(id string) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	if c.Current != nil && c.Current.ID == id {
		return nil, nil
	}
	return []proto.Command{c.bind(id)}, nil
}

// Fork branches off a copy of a session and opens it.
func (c *Client) Fork(id string) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	if id == "" && c.Current != nil {
		id = c.Current.ID
	}
	if id == "" {
		return nil, ErrNotReady
	}
	return []proto.Command{c.mutate(proto.MethodSessionFork, proto.SessionRef{SessionID: id}, func(r json.RawMessage) []proto.Command {
		var s proto.Session
		if json.Unmarshal(r, &s) != nil || s.ID == "" {
			return nil
		}
		c.upsertSession(s)
		return []proto.Command{c.bind(s.ID)}
	})}, nil
}

// Delete deletes a session; if it is shown, another is.
func (c *Client) Delete(id string) ([]proto.Command, error) {
	return c.mutation(proto.MethodSessionDelete, proto.SessionRef{SessionID: id}, func(json.RawMessage) []proto.Command {
		c.Sessions = slices.DeleteFunc(c.Sessions, func(s proto.Session) bool { return s.ID == id })
		if c.want != "" && c.want != id {
			return nil // another session is on its way
		}
		if c.Current != nil && c.Current.ID == id {
			c.want = ""
			c.Phase = Syncing
			c.resetTranscript()
			return []proto.Command{c.listSessions(true, false)}
		}
		return nil
	})
}

// Update changes the current session: title, account, model, effort or
// approval mode. The kernel's session.updated event brings the result.
func (c *Client) Update(u proto.SessionUpdate) ([]proto.Command, error) {
	if u.Mode != nil && !slices.Contains([]string{"ask", "auto", "full"}, *u.Mode) {
		return nil, errors.New(locales.UnknownMode(strconv.Quote(*u.Mode)))
	}
	if u.Worktree != nil {
		c.Worktrees = nil
	}
	u.SessionID = sessionID(c.Current)
	return c.mutation(proto.MethodSessionUpdate, u, func(r json.RawMessage) []proto.Command {
		c.sessionUpdated(proto.Event{Data: r})
		return nil
	})
}

// ListModels reads an account's models; only the latest request's answer
// is kept.
func (c *Client) ListModels(account string) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	var cmd proto.Command
	cmd = c.read(proto.MethodModels, proto.ModelsQuery{Account: account}, func(r json.RawMessage) []proto.Command {
		var models []proto.Model
		_ = json.Unmarshal(r, &models)
		if c.ModelLists == nil {
			c.ModelLists = map[string][]proto.Model{}
		}
		c.ModelLists[account] = models
		if c.SignedOut[account] {
			c.InvalidateAgentQuota(account)
		}
		delete(c.SignedOut, account)
		if c.modelsReq == cmd.ID {
			c.Models, c.ModelsFor, c.ModelsFailed = models, account, ""
		}
		return nil
	})
	// The model list is never part of connecting: its failure, stale or
	// not, must not end a handshake or sync that started after it.
	c.pending[cmd.ID].failed = func(e *proto.Error) []proto.Command {
		if e.Code == proto.CodeSignedOut {
			if c.SignedOut == nil {
				c.SignedOut = map[string]bool{}
			}
			c.InvalidateAgentQuota(account)
			c.SignedOut[account] = true
		}
		if c.modelsReq == cmd.ID {
			c.Models, c.ModelsFailed = nil, account // the app shows the error in its menu
		}
		return nil
	}
	c.modelsReq = cmd.ID
	return []proto.Command{cmd}, nil
}

// QueuedLabel is how a queued prompt shows: its text, or what it holds.
func QueuedLabel(q proto.Queued) string { return queuedLabel(q.Text, q.Images) }

// queuedLabel is how a queued prompt shows: its text, or what it holds
// when it has none.
func queuedLabel(text string, images int) string {
	if text == "" && images > 0 {
		return locales.ImagesPlaceholder(images)
	}
	return text
}

func (c *Client) BackupFile(p proto.BackupFile) []proto.Command {
	if p.SessionID != "" {
		return []proto.Command{c.mutate(proto.MethodBackup, p, nil)}
	}
	return []proto.Command{c.mutate(proto.MethodRestore, p, func(raw json.RawMessage) []proto.Command {
		var x proto.Session
		if json.Unmarshal(raw, &x) != nil || x.ID == "" {
			return nil
		}
		c.upsertSession(x)
		return []proto.Command{c.bind(x.ID)}
	})}
}

func (c *Client) WorktreeAction(action, target string) ([]proto.Command, error) {
	if action == "close" {
		c.Worktrees = nil
		return nil, nil
	}
	a := proto.WorktreeAction{SessionID: sessionID(c.Current), Action: action, Target: target}
	return c.mutation(proto.MethodWorktrees, a, func(raw json.RawMessage) []proto.Command {
		var w proto.WorktreeReview
		if json.Unmarshal(raw, &w) == nil && w.SessionID == sessionID(c.Current) {
			c.Worktrees = &w
		}
		return nil
	})
}

// ReadModelOptions is independent of the catalog request. A settings
// window can inspect a different account while the composer stays open.
func (c *Client) ReadModelOptions(q proto.ModelsQuery, done func(m proto.Model, ok bool)) proto.Command {
	cmd := c.read(proto.MethodModels, q, func(r json.RawMessage) []proto.Command {
		var models []proto.Model
		if json.Unmarshal(r, &models) == nil && len(models) == 1 && models[0].ID == q.Model {
			done(models[0], true)
		} else {
			done(proto.Model{ID: q.Model}, true) // it has none to choose from
		}
		return nil
	})
	c.pending[cmd.ID].failed = func(*proto.Error) []proto.Command { done(proto.Model{}, false); return nil }
	return cmd
}

// PanelState is local UI data. It must never enter outgoing command recovery.
func (c *Client) PanelState(p proto.PanelState, done func(string, error)) proto.Command {
	var value string
	var decodeErr error
	cmd := c.send(proto.MethodPanelState, p, &pending{
		done: func(raw json.RawMessage) []proto.Command {
			decodeErr = json.Unmarshal(raw, &value)
			return nil
		},
		// Surface cache failures in the tool itself, not as a failed turn.
		failed: func(*proto.Error) []proto.Command { return nil },
	})
	c.OnResult(cmd.ID, func(err error) { done(value, errors.Join(err, decodeErr)) })
	return cmd
}
