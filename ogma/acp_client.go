package ogma

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

// ACP 智能体的一轮，v1 和 v2 都认。Grok 和 OpenCode 说 v1。进程在两轮之间保持运行，
// 会话留在里面；进程没了再用 session/resume 恢复。

// acpSession is what a session's agent said of itself and of the session.
type acpSession struct {
	version int
	model   string // asked for with session/set_model
	options []acpOption
	modes   acpModes
	plan    bool   // the last turn was in the agent's plan mode
	home    string // the mode it had before
}

type acpModes struct {
	Current   string `json:"currentModeId"`
	Available []struct {
		ID string `json:"id"`
	} `json:"availableModes"`
}

// acpOption is a setting of the session (configOptions).
type acpOption struct {
	ID       string          `json:"id"`       // v1
	ConfigID string          `json:"configId"` // v2
	Category string          `json:"category"`
	Current  json.RawMessage `json:"currentValue"`
	Options  []acpChoice     `json:"options"`
}

type acpChoice struct {
	Value   string      `json:"value"`
	Name    string      `json:"name"`
	Options []acpChoice `json:"options"` // of a group
}

func (o acpOption) id() string { return or(o.ID, o.ConfigID) }

func (o acpOption) current() (v string) {
	_ = json.Unmarshal(o.Current, &v)
	return v
}

func (o acpOption) choices() (out []acpChoice) {
	for _, c := range o.Options {
		if len(c.Options) == 0 {
			out = append(out, c)
		}
		out = append(out, c.Options...)
	}
	return out
}

func (o acpOption) values() (out []string) {
	for _, c := range o.choices() {
		out = append(out, c.Value)
	}
	return out
}

// option finds a setting by its category, or by the name agents without one
// give it.
func (a *acpSession) option(category string, names ...string) (acpOption, bool) {
	for _, o := range a.options {
		if o.Category == category {
			return o, true
		}
	}
	for _, o := range a.options {
		if slices.Contains(names, o.id()) {
			return o, true
		}
	}
	return acpOption{}, false
}

func (a *acpSession) effort() (acpOption, bool) {
	return a.option("thought_level", "reasoning_effort", "effort", "thinking")
}

type acpFailure struct {
	Message string `json:"message"`
}

type acpMsg struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

const (
	acpSetupWait = 30 * time.Second
	acpIdleWait  = 5 * time.Minute
)

// runACP runs one turn of the agent called label, started with args.
func (t *externalTurn) runACP(ctx context.Context, label string, args []string, text string, images []proto.Image) error {
	return t.runACPTimed(ctx, label, args, text, images, acpSetupWait, acpIdleWait)
}

// acpRun is one turn.
type acpRun struct {
	t       *externalTurn
	p       *agentProc
	a       *acpSession
	label   string
	ctx     context.Context
	timer   *time.Timer
	quiet   time.Duration // how long the agent may be silent
	asking  int           // the user is deciding: under t.mu
	halted  func() bool
	running bool // v2
	idle    bool // v2: the turn is over
	prompts bool // the prompt was sent: what comes is the turn's
	answers chan error
	replies map[string]chan acpMsg // to what others than the turn ask; under t.mu
}

// runACPTimed bounds silence, not the turn: a user deciding has no deadline.
func (t *externalTurn) runACPTimed(ctx context.Context, label string, args []string, text string, images []proto.Image, setup, idle time.Duration) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	r := &acpRun{t: t, label: label, ctx: ctx, quiet: setup}
	r.timer = t.silence(setup, func() { cancel(fmt.Errorf("%s: ACP response timeout: %w", label, context.DeadlineExceeded)) })
	defer r.timer.Stop()

	key := procSetup(t.path, t.x.Cwd, args, t.agent.Env)
	p := t.s.warmProc(t.x, key)
	warm := p != nil
	if !warm {
		var err error
		if p, err = t.startProc(args, key, strayACP); err != nil {
			return err
		}
		p.state = &acpSession{}
		t.s.keepLink(t.x.ID, p)
	}
	r.p, r.a = p, p.state.(*acpSession)
	release := p.attach(t.s.protocolLog(ctx, t.x.Engine))
	defer release()
	return t.endProc(ctx, p, r.turn(warm, text, images, idle))
}

// strayACP answers what an agent asks between turns, so that it does not wait.
func strayACP(p *agentProc, line []byte) {
	var m acpMsg
	if json.Unmarshal(line, &m) == nil && m.Method != "" && len(m.ID) > 0 {
		if m.Method == "session/request_permission" {
			_ = p.send(obj{"jsonrpc": "2.0", "id": m.ID, "result": obj{"outcome": obj{"outcome": "cancelled"}}})
			return
		}
		_ = p.send(obj{"jsonrpc": "2.0", "id": m.ID, "error": obj{"code": -32601, "message": "no turn is running"}})
	}
}

func (r *acpRun) turn(warm bool, text string, images []proto.Image, idle time.Duration) error {
	t, a := r.t, r.a
	if !warm {
		var err error
		if text, err = r.open(text); err != nil {
			return err
		}
	}
	if err := r.choose(); err != nil {
		return err
	}
	native := r.planMode()
	switch t.x.Agent {
	case proto.AgentPlan:
		if !native {
			text = "[Read-only plan mode: do not edit files or run mutating commands; propose a clear plan only.]\n\n" + text
		}
	case proto.AgentGoal:
		if r.label == grokLabel {
			text = FormatGrokGoal(text, 0)
		} else {
			text = "[Goal mode: keep working step by step until all requirements are verified and complete.]\n\n" + text
		}
	}
	note := uiNote(text, t.uiDue)
	blocks := []obj{}
	if text != "" {
		blocks = append(blocks, obj{"type": "text", "text": text})
	}
	for _, im := range images {
		if im.IsImage() {
			blocks = append(blocks, obj{"type": "image", "data": base64.StdEncoding.EncodeToString(im.Data), "mimeType": im.MediaType})
		} else {
			blocks = append(blocks, obj{"type": "text", "text": formatFileAttachment(im)})
		}
	}
	if note != "" {
		blocks = append(blocks, obj{"type": "text", "text": note})
	}

	r.prompts, r.quiet = true, idle
	r.heard()
	r.halted = t.halting(func() error {
		return r.p.send(obj{"jsonrpc": "2.0", "method": "session/cancel", "params": obj{"sessionId": r.p.session}})
	})
	if r.label == grokLabel {
		defer r.takeInterjections()()
	}
	raw, err := r.call("session/prompt", obj{"sessionId": r.p.session, "prompt": blocks})
	if err != nil {
		if r.halted() && r.ctx.Err() == nil {
			return errInterrupted
		}
		return err
	}
	t.acceptPrompt()
	// v1 answers once the turn is over, v2 once it took the prompt.
	for a.version == 2 && !r.idle {
		if _, err := r.message(); err != nil {
			return err
		}
	}
	var end struct{ StopReason string }
	_ = json.Unmarshal(raw, &end)
	if r.halted() || end.StopReason == "cancelled" {
		return errInterrupted
	}
	if end.StopReason == "refusal" {
		return agentError{fmt.Errorf("%s: the model refused to go on", r.label)}
	}
	return nil
}

// takeInterjections lets messages into the running turn, through Grok's own
// method for it, until the function returned is called.
func (r *acpRun) takeInterjections() (stop func()) {
	over := make(chan struct{})
	set := func(f func(context.Context, string) error) {
		r.t.s.mu.Lock()
		r.t.ls.interject = f
		r.t.s.mu.Unlock()
	}
	set(func(ctx context.Context, text string) error {
		id := fmt.Sprintf("interject-%d", r.p.id())
		key, ch := strconv.Quote(id), make(chan acpMsg, 1)
		r.t.mu.Lock()
		if r.replies == nil {
			r.replies = map[string]chan acpMsg{}
		}
		r.replies[key] = ch
		r.t.mu.Unlock()
		if err := r.p.send(obj{"jsonrpc": "2.0", "id": id, "method": "_x.ai/interject", "params": obj{"sessionId": r.p.session, "text": text, "interjectionId": id}}); err != nil {
			return err
		}
		select {
		case m := <-ch:
			if m.Error != nil {
				return errors.New(m.Error.Message)
			}
			return nil
		case <-over:
			select {
			case m := <-ch:
				if m.Error == nil {
					return nil
				}
			default:
			}
			return errNotStarted
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	return func() { set(nil); close(over) }
}

type acpAuth struct {
	ID string `json:"id"`
}

type acpHello struct {
	AuthMethods       []acpAuth `json:"authMethods"`
	ProtocolVersion   int       `json:"protocolVersion"`
	AgentCapabilities struct {
		LoadSession bool `json:"loadSession"`
		MCP         struct {
			HTTP bool `json:"http"`
		} `json:"mcpCapabilities"`
		SessionCapabilities struct {
			Resume json.RawMessage `json:"resume"`
			Delete json.RawMessage `json:"delete"`
		} `json:"sessionCapabilities"`
	} `json:"agentCapabilities"` // v1
	Capabilities struct {
		Session struct {
			MCP struct {
				HTTP json.RawMessage `json:"http"`
			} `json:"mcp"`
		} `json:"session"`
	} `json:"capabilities"` // v2
	Meta struct {
		ModelState grokModelState `json:"modelState"`
	} `json:"_meta"`
}

// greet introduces Versta to the agent.
func (r *acpRun) greet() (hello acpHello, err error) {
	me := obj{"name": "versta", "version": "1"}
	raw, err := r.call("initialize", obj{
		"protocolVersion": 2,
		"clientInfo":      me, "clientCapabilities": obj{}, // v1
		"info": me, "capabilities": obj{}, // v2
	})
	if err != nil {
		return hello, err
	}
	if err := json.Unmarshal(raw, &hello); err != nil || hello.ProtocolVersion != 1 && hello.ProtocolVersion != 2 {
		return hello, fmt.Errorf("%s: unsupported ACP protocol version %d", r.label, hello.ProtocolVersion)
	}
	r.a.version = hello.ProtocolVersion
	return hello, nil
}

// open has the agent open the session.
func (r *acpRun) open(text string) (string, error) {
	t, a := r.t, r.a
	hello, err := r.greet()
	if err != nil {
		return "", err
	}
	var raw json.RawMessage
	servers := []any{}
	if tool := t.s.withPageTool(nil, t.x.ID, t.x.Cwd); len(tool) > 0 && (hello.AgentCapabilities.MCP.HTTP || len(hello.Capabilities.Session.MCP.HTTP) > 0) {
		var headers []obj
		for name, value := range tool[0].Headers {
			headers = append(headers, obj{"name": name, "value": value})
		}
		servers = append(servers, obj{"type": "http", "name": tool[0].Name, "url": tool[0].URL, "headers": headers})
	}
	where := func(id string) obj {
		p := obj{"cwd": t.x.Cwd, "mcpServers": servers}
		if id != "" {
			p["sessionId"] = id
		}
		return p
	}
	if id := t.x.RemoteID; id != "" {
		method := "session/resume"
		if caps := hello.AgentCapabilities; a.version == 1 && caps.LoadSession && len(caps.SessionCapabilities.Resume) == 0 {
			method = "session/load" // tells the history again, which is not shown
		}
		raw, err = r.call(method, where(id))
		if lostSession(err) {
			if text, err = t.startOver(r.ctx, text); err != nil {
				return "", err
			}
		} else if err != nil {
			return "", err
		} else {
			r.p.session = id
		}
	}
	if r.p.session == "" {
		if raw, err = r.call("session/new", where("")); err != nil {
			return "", err
		}
		var made struct {
			SessionID string `json:"sessionId"`
		}
		if err := json.Unmarshal(raw, &made); err != nil || made.SessionID == "" {
			return "", fmt.Errorf("%s: session/new returned empty sessionId", r.label)
		}
		r.p.session = made.SessionID
		if err := t.s.opts.Store.SetRemoteID(r.ctx, t.x.ID, made.SessionID); err != nil {
			return "", err
		}
	}
	a.take(raw)
	return text, nil
}

// take keeps the settings and modes that a reply or an update lists.
func (a *acpSession) take(raw json.RawMessage) {
	var r struct {
		ConfigOptions []acpOption `json:"configOptions"`
		Modes         acpModes    `json:"modes"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return
	}
	if len(r.ConfigOptions) > 0 {
		a.options = r.ConfigOptions
	}
	if r.Modes.Current != "" {
		a.modes = r.Modes
	}
}

func (r *acpRun) set(o acpOption, value string) error {
	p := obj{"sessionId": r.p.session, "configId": o.id(), "value": value}
	if r.a.version == 2 {
		p["type"] = "id"
	}
	raw, err := r.call("session/set_config_option", p)
	if err == nil {
		r.a.take(raw)
	}
	return err
}

// choose has the session run with the model and effort the user picked. What
// the agent then says it runs with is what the page shows. A model the agent
// refuses fails the turn: another must not answer in its place.
func (r *acpRun) choose() error {
	x := &r.t.x
	model, known := r.a.option("model", "model")
	switch want := strings.TrimSpace(x.Model); {
	case want == "":
	case known && want != model.current():
		if err := r.set(model, want); err != nil {
			return err
		}
	case !known && want != r.a.model:
		method, params := "session/set_model", obj{"sessionId": r.p.session, "modelId": want}
		if r.a.version == 2 {
			method, params = "session/set_config_option", obj{"sessionId": r.p.session, "configId": "model", "type": "id", "value": want}
		}
		if _, err := r.call(method, params); err != nil {
			return err
		}
		r.a.model = want
	}
	effort, has := r.a.effort()
	if want := x.Effort; has && want != "" && want != effort.current() && slices.Contains(effort.values(), want) {
		if err := r.set(effort, want); err != nil {
			return err
		}
	}
	model, _ = r.a.option("model", "model")
	if !known || !slices.Contains(model.values(), model.current()) {
		return nil
	}
	// Other models have other levels: ask again.
	effort, _ = r.a.effort()
	r.t.keepChoice(model.current(), effort.current())
	return nil
}

// planMode moves the session in or out of the agent's own plan mode; false
// when it has none, or needs none.
func (r *acpRun) planMode() bool {
	want := r.t.x.Agent == proto.AgentPlan && r.label != grokLabel
	mode, known := r.a.option("mode", "mode")
	now, all := mode.current(), mode.values()
	if !known {
		now = r.a.modes.Current
		for _, m := range r.a.modes.Available {
			all = append(all, m.ID)
		}
	}
	if !slices.Contains(all, "plan") || want == (now == "plan") {
		if !want && now != "" {
			r.a.home = now
		}
		return want && now == "plan"
	}
	to := "plan"
	if want {
		r.a.home = now
	} else if to = r.a.home; to == "" {
		// Resumed in plan mode: the first other one is what it starts with.
		to = all[slices.IndexFunc(all, func(m string) bool { return m != "plan" || len(all) == 1 })]
	}
	var err error
	if known {
		err = r.set(mode, to)
	} else if _, err = r.call("session/set_mode", obj{"sessionId": r.p.session, "modeId": to}); err == nil {
		r.a.modes.Current = to
	}
	return want && err == nil
}

// heard restarts the wait for the agent's next word.
func (r *acpRun) heard() {
	r.t.mu.Lock()
	defer r.t.mu.Unlock()
	if r.asking == 0 {
		r.timer.Reset(r.quiet)
	}
}

// call sends a request and handles what comes until its answer.
func (r *acpRun) call(method string, params any) (json.RawMessage, error) {
	id := r.p.id()
	if err := r.p.send(obj{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return nil, err
	}
	want := fmt.Sprint(id)
	for {
		m, err := r.message()
		if err != nil {
			return nil, err
		}
		if m.Method != "" || strings.TrimSpace(string(m.ID)) != want {
			continue
		}
		r.heard()
		if m.Error != nil {
			return nil, &externalRPCError{m.Error.Code, m.Error.Message}
		}
		return m.Result, nil
	}
}

// message reads the agent's next one and deals with it, unless it is an answer.
func (r *acpRun) message() (m acpMsg, err error) {
	for {
		line, err := r.p.next(r.ctx)
		if errors.Is(err, io.EOF) {
			return m, fmt.Errorf("%s: connection closed unexpectedly", r.label)
		}
		if err != nil {
			return m, err
		}
		m = acpMsg{}
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		switch {
		case m.Method == "":
			r.t.mu.Lock()
			ch := r.replies[string(m.ID)]
			delete(r.replies, string(m.ID))
			r.t.mu.Unlock()
			if ch != nil {
				ch <- m
			}
			return m, nil
		case len(m.ID) > 0:
			r.ask(m)
			return m, nil
		case m.Method == "session/update":
			return m, r.update(m.Params)
		}
		return m, nil
	}
}

func (r *acpRun) update(params json.RawMessage) error {
	t := r.t
	var p struct {
		SessionID string          `json:"sessionId"`
		Update    json.RawMessage `json:"update"`
		Meta      struct {
			TotalTokens int `json:"totalTokens"` // Grok
		} `json:"_meta"`
	}
	if json.Unmarshal(params, &p) != nil || p.SessionID != "" && r.p.session != "" && p.SessionID != r.p.session {
		return nil
	}
	var u struct {
		SessionUpdate string          `json:"sessionUpdate"`
		Content       json.RawMessage `json:"content"`
		State         json.RawMessage `json:"state"`
		StopReason    *string         `json:"stopReason"`
		Error         *acpFailure     `json:"error"`
		Entries       []agentTodo     `json:"entries"`
		ModeID        string          `json:"currentModeId"`
		Used          int             `json:"used"`
		Size          int             `json:"size"`
	}
	if json.Unmarshal(p.Update, &u) != nil {
		return nil
	}
	switch u.SessionUpdate {
	case "config_option_update":
		r.a.take(p.Update)
	case "current_mode_update":
		if u.ModeID != "" {
			r.a.modes.Current = u.ModeID
		}
	}
	if !r.prompts {
		return nil // the history, told again
	}
	if u.SessionUpdate != "" {
		r.heard()
	}
	if u.SessionUpdate == "usage_update" {
		t.holds(u.Used, u.Size)
	} else {
		t.holds(p.Meta.TotalTokens, 0)
	}
	switch u.SessionUpdate {
	case "agent_message_chunk":
		t.acceptPrompt()
		t.delta(blockText(u.Content))
	case "agent_thought_chunk":
		t.acceptPrompt()
		t.think(blockText(u.Content))
	case "plan":
		t.acceptPrompt()
		t.progress(u.Entries)
	case "tool_call", "tool_call_update":
		t.acceptPrompt()
		t.acpUpdate(p.Update)
	case "state_update":
		state, stop, failed := "", u.StopReason, u.Error
		if json.Unmarshal(u.State, &state) != nil { // some put it all in there
			var in struct {
				State      string
				StopReason *string
				Error      *acpFailure
			}
			_ = json.Unmarshal(u.State, &in)
			state, stop, failed = in.State, in.StopReason, in.Error
		}
		switch {
		case state == "running":
			t.acceptPrompt()
			r.running = true
		case state == "idle" && (r.running || stop != nil || failed != nil):
			r.idle = true
			if failed != nil && failed.Message != "" {
				return agentError{errors.New(failed.Message)}
			}
		}
	}
	return nil
}

// ask answers a request of the agent. The user may take their time; the
// turn's other messages go on.
func (r *acpRun) ask(m acpMsg) {
	reply := func(key string, v any) {
		_ = r.p.send(obj{"jsonrpc": "2.0", "id": m.ID, key: v})
	}
	if m.Method != "session/request_permission" {
		// Versta offered none of it. Unanswered, the agent would wait forever.
		reply("error", obj{"code": -32601, "message": "Method not found: " + m.Method})
		return
	}
	var p struct {
		Title, Description string
		ToolCall           json.RawMessage `json:"toolCall"` // v1
		Subject            struct {        // v2
			ToolCall json.RawMessage `json:"toolCall"`
			Command  string          `json:"command"`
		} `json:"subject"`
		Options []struct {
			OptionID string `json:"optionId"`
			Kind     string `json:"kind"`
		} `json:"options"`
	}
	if json.Unmarshal(m.Params, &p) != nil || !r.prompts {
		reply("result", obj{"outcome": obj{"outcome": "cancelled"}})
		return
	}
	t := r.t
	t.acceptPrompt()
	call := p.ToolCall
	if len(call) == 0 {
		call = p.Subject.ToolCall
	}
	a := t.acpApproval(call)
	if len(call) == 0 {
		a.Kind, a.Command = "exec", or(p.Subject.Command, p.Title)
	}
	a.Reason = or(a.Reason, p.Description)
	go func() {
		allow := t.x.Mode == "full"
		if !allow {
			t.mu.Lock()
			r.asking++
			r.timer.Stop()
			t.mu.Unlock()
			allow = t.approve(r.ctx, a)
			t.mu.Lock()
			r.asking--
			t.mu.Unlock()
			r.heard()
		}
		kinds := []string{"reject_once", "reject_always"}
		if allow {
			kinds = []string{"allow_once", "allow_always"}
		}
		for _, want := range kinds {
			for _, o := range p.Options {
				if o.Kind == want {
					reply("result", obj{"outcome": obj{"outcome": "selected", "optionId": o.OptionID}})
					return
				}
			}
		}
		reply("result", obj{"outcome": obj{"outcome": "cancelled"}})
	}()
}
