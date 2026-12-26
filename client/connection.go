package client

import (
	"bytes"
	"cmp"
	"encoding/json"
	"slices"
	"strconv"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// 连接：发命令、收帧、配对回应，以及断线后靠回执查明结果。

// Unknown is a mutation whose outcome a disconnect left unknown.
type Unknown struct {
	ID, SessionID, Method string
	// Text is what the user wrote, which a lost prompt leaves nowhere else.
	Text string
	// Noted was written down before the command left this process, so a
	// later start can look it up. The body was not kept.
	Noted bool
	// Outcome is empty until a receipt was read: then the receipt's status,
	// or "accepted" when it cannot be read. "uncertain" means no receipt.
	Outcome, Error string
}

type pending struct {
	interrupted func(error)
	method      string
	sessionID   string
	mutation    bool
	text        string // the user's own, see Unknown
	done        func(json.RawMessage) []proto.Command
	failed      func(*proto.Error) []proto.Command
}

// PendingSession is the session a command still waiting was aimed at.
func (c *Client) PendingSession(id string) string {
	if p := c.pending[id]; p != nil {
		return p.sessionID
	}
	return ""
}

func (c *Client) send(method string, params any, p *pending) proto.Command {
	c.nextCmd++
	id := c.launch + "-" + strconv.Itoa(c.nextCmd)
	p.method = method
	c.pending[id] = p
	cmd := proto.Command{ID: id, Method: method, Receipt: p.mutation}
	if params != nil {
		cmd.Params, _ = json.Marshal(params)
	}
	return cmd
}

// OnResult connects the bridge to an actual kernel reply. All callbacks
// run on the client loop, before a waiting editor is released.
func (c *Client) OnResult(id string, finish func(error)) {
	if finish == nil {
		return
	}
	p := c.pending[id]
	if p == nil {
		finish(ErrNotReady)
		return
	}
	done, failed, interrupted := p.done, p.failed, p.interrupted
	called := false
	once := func(err error) {
		if called {
			return
		}
		called = true
		finish(err)
	}
	p.done = func(raw json.RawMessage) []proto.Command {
		var cmds []proto.Command
		if done != nil {
			cmds = done(raw)
		}
		once(nil)
		return cmds
	}
	p.failed = func(e *proto.Error) []proto.Command {
		var cmds []proto.Command
		if failed != nil {
			cmds = failed(e)
		} else {
			c.failed(p.method, e)
		}
		once(e)
		return cmds
	}
	p.interrupted = func(err error) {
		if interrupted != nil {
			interrupted(err)
		}
		if err == nil {
			err = ErrNotReady
		}
		once(err)
	}
}

// LastResolvedSend returns the most recent unresolved reconnect receipt
// outcome for sessionID (or any session when sessionID is empty).
func (c *Client) LastResolvedSend(sessionID string) *ResolvedSend {
	for i := len(c.ResolvedSends) - 1; i >= 0; i-- {
		if sessionID == "" || c.ResolvedSends[i].SessionID == sessionID {
			r := c.ResolvedSends[i]
			return &r
		}
	}
	return nil
}

// DismissResolvedSend removes the resolved send with id once the UI has
// reconciled its local state.
func (c *Client) DismissResolvedSend(id string) {
	if id == "" {
		return
	}
	c.ResolvedSends = slices.DeleteFunc(c.ResolvedSends, func(r ResolvedSend) bool {
		return r.ID == id
	})
}

func (c *Client) recordResolvedSend(u Unknown) {
	switch u.Method {
	case proto.MethodPrompt, proto.MethodShell, proto.MethodDraftSet:
	default:
		return
	}
	c.ResolvedSends = slices.DeleteFunc(c.ResolvedSends, func(r ResolvedSend) bool {
		return r.ID == u.ID
	})
	c.ResolvedSends = append(c.ResolvedSends, ResolvedSend{
		ID:        u.ID,
		SessionID: u.SessionID,
		Method:    u.Method,
		Status:    u.Outcome,
		Text:      u.Text,
		Error:     u.Error,
	})
	if len(c.ResolvedSends) > 32 {
		c.ResolvedSends = c.ResolvedSends[len(c.ResolvedSends)-32:]
	}
}

func (c *Client) read(method string, params any, done func(json.RawMessage) []proto.Command) proto.Command {
	return c.send(method, params, &pending{done: done})
}

func (c *Client) mutate(method string, params any, done func(json.RawMessage) []proto.Command) proto.Command {
	return c.send(method, params, &pending{mutation: true, done: done})
}

func (c *Client) mutation(method string, params any, done func(json.RawMessage) []proto.Command) ([]proto.Command, error) {
	if !c.CanAct() {
		return nil, ErrNotReady
	}
	return []proto.Command{c.mutate(method, params, done)}, nil
}

// AnswerPage tells the kernel what came of a PageAsk.
func (c *Client) AnswerPage(a proto.PageAnswer) []proto.Command {
	return []proto.Command{c.send(proto.MethodPageAnswer, a, &pending{})}
}

// Receive applies one frame in wire order and returns the commands to send next.
func (c *Client) Receive(f proto.Frame) []proto.Command {
	var ack string
	if p := c.pending[f.ID]; f.Type == proto.FrameResponse && p != nil && p.mutation {
		c.told = append(c.told, f.ID)
	}
	if f.Type == proto.FrameResponse && c.ackReceipts {
		if p := c.pending[f.ID]; p != nil && p.mutation && (f.Error == nil || (f.Error.Code != "duplicate" && f.Error.Code != "id_conflict")) {
			ack = f.ID
		}
	}
	cmds := c.receive(f)
	if ack != "" {
		cmds = append(cmds, c.ack(ack))
	}
	return append(cmds, c.tellOutcomes()...)
}

func (c *Client) receive(f proto.Frame) []proto.Command {
	switch f.Type {
	case proto.FrameReady:
		return c.ready(f)
	case proto.FrameResponse:
		return c.response(f)
	case proto.FrameEvent:
		if f.Event == nil {
			return nil
		}
		switch f.Event.Type {
		case proto.EventLogin:
			c.loginProgress(*f.Event)
			return nil
		case proto.EventAccounts:
			// A broadcast has no login generation, so fetch a fresh snapshot.
			if c.Phase == Ready || c.Phase == Syncing {
				return []proto.Command{c.listAccounts()}
			}
			return nil
		case proto.EventQuota:
			var u proto.QuotaUpdate
			if json.Unmarshal(f.Event.Data, &u) == nil {
				return c.quotaPushed(u)
			}
			return nil
		case proto.EventAutomation:
			var it proto.Automation
			if json.Unmarshal(f.Event.Data, &it) == nil && it.ID != "" {
				if it.LastSessionID != "" {
					if c.TaskSessions == nil {
						c.TaskSessions = map[string]bool{}
					}
					c.TaskSessions[it.LastSessionID] = true
				}
				if it.LastStatus != "running" {
					c.AutomationAlerts = append(c.AutomationAlerts, it)
				}
				if c.Automations != nil {
					for i := range c.Automations.Items {
						if c.Automations.Items[i].ID == it.ID {
							c.Automations.Items[i] = it
							break
						}
					}
				}
				if c.HistoryQuery.ID == it.ID && c.HistoryQuery.Before == 0 {
					cmds, _ := c.ReadAutomationHistory(c.HistoryQuery)
					return cmds
				}
			}
			return nil
		case proto.EventPageAsk:
			var ask proto.PageAsk
			if json.Unmarshal(f.Event.Data, &ask) == nil {
				c.PageAsks = append(c.PageAsks, ask)
			}
			return nil
		case proto.EventJobs:
			var jobs []proto.Job
			if json.Unmarshal(f.Event.Data, &jobs) == nil {
				c.Jobs[f.Event.SessionID] = jobs
			}
			return nil
		case proto.EventMCP:
			if c.MCP != nil && c.Phase == Ready {
				return []proto.Command{c.readMCP(c.MCPFor)}
			}
			return nil
		}
		c.said(*f.Event)
		c.asked(*f.Event)
		if f.Event.Type == proto.EventTurnStart {
			for i := range c.Sessions {
				if c.Sessions[i].ID == f.Event.SessionID {
					c.Sessions[i].Empty = false
					c.Sessions[i].Updated = f.Event.At
					break
				}
			}
			if c.Current != nil && c.Current.ID == f.Event.SessionID {
				c.Current.Empty = false
			}
		}
		if f.Event.Type == proto.EventQueue {
			c.queueKept(*f.Event)
		}
		if f.Event.Type == proto.EventSession {
			c.sessionUpdated(*f.Event) // any session's: the list shows them all
		}
		if c.Current == nil || f.Event.SessionID != c.Current.ID {
			c.mark(*f.Event)
			return nil
		}
		switch c.Phase {
		case Syncing:
			if len(c.buffer) >= maxBuffered {
				c.buffer, c.overflow = nil, true
			} else if !c.overflow {
				c.buffer = append(c.buffer, *f.Event)
			}
		case Ready:
			return c.apply(*f.Event)
		}
	}
	return nil
}

func (c *Client) ack(id string) proto.Command {
	return c.read(proto.MethodReceiptAck, proto.ReceiptRef{ID: id}, nil)
}

func (c *Client) ready(f proto.Frame) []proto.Command {
	if f.Version != proto.Version {
		c.fail(locales.ProtocolMismatch(f.Version, proto.Version))
		return nil
	}
	c.Phase, c.Err, c.Instance = Handshaking, "", f.Instance
	c.Missing = slices.DeleteFunc(proto.AllCapabilities(), func(x proto.Capability) bool { return slices.Contains(f.Capabilities, x) })
	return []proto.Command{c.read(proto.MethodInitialize, nil, func(raw json.RawMessage) []proto.Command {
		var hello proto.Hello
		_ = json.Unmarshal(raw, &hello)
		c.ackReceipts = hello.ReceiptAck
		for _, r := range hello.Unseen {
			if !slices.ContainsFunc(c.Unknown, func(u Unknown) bool { return u.ID == r.ID }) {
				c.Unknown = append(c.Unknown, Unknown{ID: r.ID, Method: r.Method})
			}
		}
		cmds := []proto.Command{c.listAccounts(), c.listProviders(), c.read(proto.MethodSettings, nil, c.keepSettings()), c.listSessions(true, true)}
		return append(cmds, c.checkUnknown()...)
	})}
}

// checkUnknown asks for the receipt of each command a disconnect left unknown.
func (c *Client) checkUnknown() []proto.Command {
	var cmds []proto.Command
	for _, u := range c.Unknown {
		if u.Outcome != "" {
			continue
		}
		learn := func(status, err string) {
			for i := range c.Unknown {
				if c.Unknown[i].ID == u.ID {
					c.Unknown[i].Outcome, c.Unknown[i].Error = status, err
				}
			}
		}
		p := &pending{}
		p.done = func(r json.RawMessage) []proto.Command {
			var rc proto.Receipt
			if json.Unmarshal(r, &rc) != nil || rc.Status == "" {
				rc.Status = "accepted"
			}
			// A number we wrote down, with no receipt, was not proved either
			// way. Do not treat that as "never received", and do not resend.
			if rc.Status == "unknown" && u.Noted {
				rc.Status = "uncertain"
			}
			learn(rc.Status, rc.Error)
			if c.ackReceipts && (rc.Status == "completed" || rc.Status == "failed") {
				return []proto.Command{c.ack(u.ID)}
			}
			return nil
		}
		p.failed = func(*proto.Error) []proto.Command { learn("accepted", ""); return nil }
		cmds = append(cmds, c.send(proto.MethodReceipt, proto.ReceiptRef{ID: u.ID}, p))
	}
	return cmds
}

// NoteSent remembers a command this process wrote down before sending it.
// A later start looks it up. Nothing is sent again.
func (c *Client) NoteSent(id, method, sessionID string) {
	if id == "" || slices.ContainsFunc(c.Unknown, func(u Unknown) bool { return u.ID == id }) {
		return
	}
	c.Unknown = append(c.Unknown, Unknown{ID: id, Method: method, SessionID: sessionID, Noted: true})
}

// TakeTold returns the ids of commands that need no looking up any more, for
// they were answered or what came of them was told, and clears that list.
func (c *Client) TakeTold() []string {
	out := c.told
	c.told = nil
	return out
}

// tellOutcomes 把查明的结果写进对话，每条只说一次。重连时对话会清空重读，
// 所以要等 Ready，否则刚写上就没了。记下的编号写成会话里的一条通知，不重发。
func (c *Client) tellOutcomes() []proto.Command {
	if c.Phase != Ready || len(c.Unknown) == 0 {
		return nil
	}
	var extra []proto.Command
	c.Unknown = slices.DeleteFunc(c.Unknown, func(u Unknown) bool {
		if u.Outcome == "" {
			return false
		}
		c.recordResolvedSend(u)
		what := actionName(u.Method)
		if u.Text != "" {
			what = locales.ActionWithText(what, u.Text)
		}
		var note, text string
		switch u.Outcome {
		case "completed":
			// 发出的消息已经在对话或队列里，不用再说。
			if u.Method != proto.MethodPrompt {
				text = locales.LostCompleted(what)
			}
		case "failed":
			note, text = "fail", locales.LostFailed(what, u.Error)
		case "unknown":
			note, text = "fail", locales.LostNotReceived(what)
		default:
			note, text = "retry", locales.LostUncertain(what)
		}
		if text != "" && u.Noted && u.SessionID != "" {
			id := u.ID
			cmd := c.read(proto.MethodOutcomeRecord, proto.OutcomeNote{
				ID: id, SessionID: u.SessionID, Status: u.Outcome, Text: text,
			}, func(json.RawMessage) []proto.Command {
				c.told = append(c.told, id)
				return nil
			})
			// A missing session cannot hold the notice. Say it once and drop
			// the id, so the next start does not ask again.
			c.pending[cmd.ID].failed = func(*proto.Error) []proto.Command {
				c.told = append(c.told, id)
				c.notice(note, "%s", text)
				return nil
			}
			extra = append(extra, cmd)
			return true
		}
		if text != "" {
			c.notice(note, "%s", text)
		}
		c.told = append(c.told, u.ID)
		return true
	})
	return extra
}

// actionName 是操作给用户看的名字。
func actionName(method string) string {
	switch method {
	case proto.MethodPrompt, proto.MethodQueueEdit:
		return locales.ActionSend()
	case proto.MethodDraftSet:
		return locales.ActionDraft()
	case proto.MethodCancel:
		return locales.Stop()
	case proto.MethodApprovalRespond:
		return locales.ActionAnswer()
	case proto.MethodShell:
		return locales.KindExec()
	case proto.MethodSessionCreate:
		return locales.ActionNewSession()
	case proto.MethodSessionDelete:
		return locales.ActionDeleteSession()
	case proto.MethodSessionFork:
		return locales.ActionForkSession()
	case proto.MethodSessionUpdate, proto.MethodSessionFlag, proto.MethodSessionRetitle:
		return locales.ActionChangeSession()
	case proto.MethodRewind:
		return locales.Rewind()
	case proto.MethodChangesRevert, proto.MethodChangesRedo, proto.MethodChangesRevertHunk, proto.MethodChangesRedoHunk:
		return locales.ActionRestoreFiles()
	case proto.MethodCommit:
		return locales.Commit()
	case proto.MethodPush:
		return locales.Push()
	case proto.MethodMergePR:
		return "Merge PR"
	case proto.MethodCreatePR:
		return locales.CreatePR()
	case proto.MethodDiscard:
		return locales.ActionDiscard()
	case proto.MethodCheckout:
		return locales.ActionCheckout()
	case proto.MethodWorktrees:
		return locales.Worktree()
	case proto.MethodPlanAction:
		return locales.Plan()
	case proto.MethodBackup, proto.MethodRestore:
		return locales.ActionBackup()
	case proto.MethodAutomationUpsert, proto.MethodAutomationDelete, proto.MethodAutomationRun:
		return locales.ActionAutomation()
	case proto.MethodSetSettings, proto.MethodLogout,
		proto.MethodMCPTrust, proto.MethodMCPSave, proto.MethodMCPRemove, proto.MethodMCPRetry, proto.MethodMCPLogin,
		proto.MethodSkillSave, proto.MethodSkillToggle, proto.MethodSkillRemove,
		proto.MethodHooksSave, proto.MethodHooksTrust,
		proto.MethodPluginInstall, proto.MethodPluginToggle, proto.MethodPluginRemove:
		return locales.ActionSettings()
	}
	return method
}

// PreDecodeFrame decodes heavy response payloads (such as EventPage) on a
// background goroutine so Receive does not unmarshal them on the UI thread.
func PreDecodeFrame(f *proto.Frame) {
	if f == nil || f.Type != proto.FrameResponse || f.Error != nil || len(f.Result) == 0 {
		return
	}
	res := bytes.TrimSpace(f.Result)
	if !bytes.HasPrefix(res, []byte(`{"events":`)) {
		return
	}
	var page proto.EventPage
	if json.Unmarshal(res, &page) == nil {
		f.Decoded = &page
	}
}

func (c *Client) response(f proto.Frame) []proto.Command {
	p, ok := c.pending[f.ID]
	if !ok {
		return nil
	}
	delete(c.pending, f.ID)
	if f.Error != nil {
		f.Error = &proto.Error{Code: f.Error.Code, Message: locales.Error(f.Error.Message)}
		if p.failed != nil {
			return p.failed(f.Error)
		}
		c.failed(p.method, f.Error)
		return nil
	}
	if p.done != nil {
		c.decoded = f.Decoded
		defer func() { c.decoded = nil }()
		return p.done(f.Result)
	}
	return nil
}

// failed is a request failing: it ends a connection being made, and is only
// told of after.
func (c *Client) failed(method string, e *proto.Error) {
	if c.Phase == Handshaking || c.Phase == Syncing {
		c.fail(e.Message)
		return
	}
	c.notice("fail", "%s", locales.RequestFailed(e.Message))
}

func (c *Client) fail(msg string) {
	c.Phase, c.Err = Disconnected, msg
}

// Disconnected records that the kernel went away. Unanswered mutations
// become unknown; nothing is resent.
func (c *Client) Disconnected(err error) {
	c.endStream()
	clear(c.quotaReq)
	clear(c.EngineQuotas)
	for i, a := range c.Accounts {
		if a.Email == "" || a.Provider == "xai" {
			c.Accounts[i].Quota = nil
		}
	}
	c.olderRequest = ""
	c.searching, c.LoadingOlder = "", false // their answers are lost
	for id, p := range c.pending {
		var interruptErr error = ErrNotReady
		if p.mutation {
			interruptErr = proto.Errorf("uncertain", "%s (%s)", locales.SendUnconfirmed(), id)
			c.Unknown = append(c.Unknown, Unknown{
				ID:        id,
				SessionID: p.sessionID,
				Method:    p.method,
				Text:      p.text,
			})
		}
		if p.interrupted != nil {
			p.interrupted(interruptErr)
		}
	}
	clear(c.pending)
	slices.SortFunc(c.Unknown, func(a, b Unknown) int { return cmp.Or(cmp.Compare(len(a.ID), len(b.ID)), cmp.Compare(a.ID, b.ID)) })
	clear(c.Answering)
	c.Busy, c.SignIn = false, nil
	c.PlanPending, c.planPendingTurn = false, false
	if c.SidePending { // 旁问不留记录，回答丢了就是丢了
		c.SidePending, c.SideErr = false, locales.DisconnectedNote()
	}
	c.buffer, c.overflow = nil, false
	c.Phase = Disconnected
	if err != nil {
		c.Err = err.Error()
	} else {
		c.Err = locales.KernelExited()
	}
}

// ErrNotReady is returned when the connection cannot take commands now.
var ErrNotReady error = notReady{}

type notReady struct{}

func (notReady) Error() string { return locales.NotConnected() }
