package ogma

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shqingda/versta/proto"
)

// claudePermissionArgs maps the session's mode to Claude Code's own. What a
// mode does not allow by itself Claude Code asks about; see claudeAsk.
func claudePermissionArgs(mode, agent string) []string {
	if agent == proto.AgentPlan {
		return []string{"--permission-mode", "plan"}
	}
	switch mode {
	case "full":
		return []string{"--permission-mode", "bypassPermissions"}
	case "auto":
		return []string{"--permission-mode", "acceptEdits"}
	default:
		return []string{"--permission-mode", "default"}
	}
}

// claudeArgs are the official CLI's documented headless flags: one prompt read
// as stream-json from stdin, events written as stream-json. The user's own
// arguments (Settings › Agents) come first.
func claudeArgs(user []string, x claudeTurnInfo) []string {
	args := append([]string{}, user...)
	args = append(args, "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose")
	args = append(args, claudePermissionArgs(x.mode, x.agent)...)
	if !slices.Contains(user, "--permission-prompt-tool") {
		args = append(args, "--permission-prompt-tool", "stdio")
	}
	if m := strings.TrimSpace(x.model); m != "" {
		args = append(args, "--model", m)
	}
	args = append(args, uiArgs(user)...)
	args = append(args, x.tools...)
	if x.resume != "" {
		args = append(args, "--resume", x.resume)
	}
	return args
}

// claudeTools gives Claude Code the page tool, beside the user's servers.
func (t *externalTurn) claudeTools() []string {
	if slices.ContainsFunc(t.agent.Args, func(a string) bool { return strings.HasPrefix(a, "--mcp-config") }) {
		return nil
	}
	servers := obj{}
	for _, e := range t.s.withPageTool(nil, t.x.ID, t.x.Cwd) {
		servers[e.Name] = obj{"type": "http", "url": e.URL, "headers": e.Headers}
	}
	if len(servers) == 0 {
		return nil
	}
	config, _ := json.Marshal(obj{"mcpServers": servers})
	return []string{"--mcp-config=" + string(config)}
}

type claudeTurnInfo struct {
	mode, agent, model, resume string
	tools                      []string // arguments that give it Versta's tools
}

// claudeInput is the one user message of the turn, with images as base64.
func claudeInput(text string, images []proto.Image) ([]byte, error) {
	type obj = map[string]any
	content := []obj{}
	if text != "" {
		content = append(content, obj{"type": "text", "text": text})
	}
	for _, im := range images {
		if im.IsImage() {
			content = append(content, obj{"type": "image", "source": obj{"type": "base64", "media_type": im.MediaType, "data": base64.StdEncoding.EncodeToString(im.Data)}})
		} else {
			content = append(content, obj{"type": "text", "text": formatFileAttachment(im)})
		}
	}
	line, err := json.Marshal(obj{"type": "user", "message": obj{"role": "user", "content": content}})
	return append(line, '\n'), err
}

// claude runs one turn of the official Claude Code CLI in headless mode. Versta
// starts the unmodified `claude` binary as a child process with the user's own
// sign-in; it never reads, copies or relays Claude credentials. The process
// stays for the next turn, with the commands and MCP servers it started.
func (t *externalTurn) claude(ctx context.Context, text string, images []proto.Image) error {
	resumed := t.x.RemoteID != ""
	err := t.claudeRun(ctx, text, images)
	if resumed && t.accepted != nil && ctx.Err() == nil && lostSession(err) {
		if text, err = t.startOver(ctx, text); err == nil {
			err = t.claudeRun(ctx, text, images)
		}
	}
	return err
}

func (t *externalTurn) claudeRun(ctx context.Context, text string, images []proto.Image) error {
	if t.x.Agent == proto.AgentGoal {
		text = "[Goal mode: keep working step by step until all requirements are verified and complete.]\n\n" + text
	}
	input, err := claudeInput(text, images)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	info := claudeTurnInfo{mode: t.x.Mode, agent: t.x.Agent, model: t.x.Model, tools: t.claudeTools()}
	setup := procSetup(t.path, t.x.Cwd, claudeArgs(t.agent.Args, info), t.agent.Env)
	p := t.s.warmProc(t.x, setup)
	if p == nil {
		info.resume = t.x.RemoteID
		if p, err = t.startProc(claudeArgs(t.agent.Args, info), setup, t.s.strayClaude(t.x.ID, t.path, t.agent)); err != nil {
			return err
		}
		t.s.keepLink(t.x.ID, p)
		_ = p.send(map[string]any{"type": "control_request", "request_id": "versta-1", "request": map[string]any{"subtype": "initialize", "hooks": nil}})
	}
	release := p.attach(t.s.protocolLog(ctx, t.x.Engine))
	defer release()
	// Its input stays open: that is where the answers to its questions, and
	// the next prompts, go. It may exit before it has read all, and then says
	// why itself.
	_ = p.send(json.RawMessage(input))
	return t.endProc(ctx, p, t.claudeTurn(ctx, cancel, p))
}

// strayClaude takes what Claude Code says between turns. It goes on by itself
// once a command or sub-agent it left running reports back: that is a turn too.
func (s *Server) strayClaude(id, path string, agent proto.ExternalAgent) func(*agentProc, []byte) {
	return func(p *agentProc, line []byte) {
		var ev claudeEvent
		if json.Unmarshal(line, &ev) != nil {
			return
		}
		switch {
		case ev.Type == "control_request":
			_ = p.send(map[string]any{"type": "control_response", "response": claudeAnswer{failed: "no turn is running"}.to(ev.RequestID)})
			return
		case ev.Type == "assistant", ev.Type == "system" && ev.Subtype == "init":
		default:
			return
		}
		t, ctx, stop, ok := s.ownTurn(id, p)
		if !ok {
			return
		}
		t.path, t.agent = path, agent
		release := p.attach(s.protocolLog(ctx, "claude"), line)
		go func() {
			defer stop()
			ctx, cancel := context.WithCancelCause(ctx)
			defer cancel(nil)
			err := t.endProc(ctx, p, t.claudeTurn(ctx, cancel, p))
			release()
			s.endExternal(t.ls, t, errors.Is(err, context.Canceled), err)
		}()
	}
}

// claudeTurn follows the turn to its result.
func (t *externalTurn) claudeTurn(ctx context.Context, cancel context.CancelCauseFunc, p *agentProc) error {
	const setup, idle = 60 * time.Second, 10 * time.Minute
	timer := t.silence(setup, func() { cancel(fmt.Errorf("Claude Code: no output: %w", context.DeadlineExceeded)) })
	defer timer.Stop()
	halted := t.halting(func() error {
		return p.send(map[string]any{"type": "control_request", "request_id": fmt.Sprintf("versta-stop-%d", p.id()), "request": map[string]any{"subtype": "interrupt"}})
	})
	for {
		line, err := p.next(ctx)
		if errors.Is(err, io.EOF) {
			if msg := strings.TrimSpace(p.stderr.String()); msg != "" {
				return fmt.Errorf("Claude Code: %s", msg)
			}
			return errors.New("Claude Code exited before finishing the turn")
		}
		if err != nil {
			return err
		}
		var ev claudeEvent
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		timer.Reset(idle)
		if ev.SessionID != "" && ev.SessionID != t.x.RemoteID && ev.Type != "result" {
			if err := t.s.opts.Store.SetRemoteID(ctx, t.x.ID, ev.SessionID); err == nil {
				t.x.RemoteID = ev.SessionID
			}
		}
		p.session = t.x.RemoteID
		switch ev.Type {
		case "system":
			if ev.Subtype == "init" {
				t.acceptPrompt()
			}
		case "assistant":
			t.acceptPrompt()
			for _, c := range ev.blocks() {
				name, args := knownTool(c.Name, c.Input)
				switch {
				case ev.Parent != "": // a sub-agent's: only what it does shows
					if c.Type == "tool_use" {
						t.s.host.Stream(t.x.ID, proto.EventTaskStep, proto.TaskStep{CallID: ev.Parent, Call: proto.Call(c.ID, name, args)})
					}
				case c.Type == "text":
					t.newMessage() // each text comes whole
					t.delta(c.Text)
				case c.Type == "thinking":
					t.think(c.Thinking)
				case c.Type == "tool_use":
					t.step(c.ID, name, args)
					if c.Name == "TodoWrite" {
						var in struct{ Todos []agentTodo }
						if raw, err := json.Marshal(c.Input); err == nil && json.Unmarshal(raw, &in) == nil {
							t.progress(in.Todos)
						}
					}
				}
			}
		case "user":
			for _, c := range ev.blocks() {
				if c.Type == "tool_result" && ev.Parent == "" {
					t.stepEnd(c.ToolUseID, blockText(c.Content), c.IsError)
				}
			}
		case "control_request":
			t.acceptPrompt()
			timer.Stop()
			answer := t.claudeAsk(ctx, ev.Request)
			timer.Reset(idle)
			if err := p.send(map[string]any{"type": "control_response", "response": answer.to(ev.RequestID)}); err != nil {
				return err
			}
		case "result":
			return t.claudeResult(ev, halted())
		}
	}
}

func (t *externalTurn) claudeResult(ev claudeEvent, halted bool) error {
	failure := strings.TrimSpace(strings.Join(ev.Errors, "\n"))
	if ev.IsError && t.x.RemoteID != "" && lostSession(errors.New(failure)) {
		return fmt.Errorf("Claude Code: %s", failure) // nothing was sent
	}
	t.acceptPrompt()
	if halted {
		return errInterrupted
	}
	if ev.IsError {
		msg := or(strings.TrimSpace(ev.Result), failure)
		return agentError{fmt.Errorf("Claude Code: %s", or(msg, ev.Subtype))}
	}
	return nil
}

type claudeEvent struct {
	Type      string   `json:"type"`
	Subtype   string   `json:"subtype"`
	SessionID string   `json:"session_id"`
	IsError   bool     `json:"is_error"`
	Result    string   `json:"result"`
	Errors    []string `json:"errors"`
	Message   struct {
		Content json.RawMessage `json:"content"` // blocks, or a string
	} `json:"message"`
	Parent    string        `json:"parent_tool_use_id"`
	RequestID string        `json:"request_id"`
	Request   claudeRequest `json:"request"`
}

type claudeBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     map[string]any  `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

func (ev *claudeEvent) blocks() []claudeBlock {
	var out []claudeBlock
	_ = json.Unmarshal(ev.Message.Content, &out)
	return out
}

// claudeRequest is Claude Code asking the program around it, as its Agent SDK
// is asked: can_use_tool when a call needs the user's word.
type claudeRequest struct {
	Subtype   string         `json:"subtype"`
	ToolName  string         `json:"tool_name"`
	ToolUseID string         `json:"tool_use_id"`
	Input     map[string]any `json:"input"`
	Reason    string         `json:"decision_reason"`
}

type claudeAnswer struct {
	result map[string]any
	failed string
}

func (a claudeAnswer) to(id string) map[string]any {
	if a.failed != "" {
		return map[string]any{"subtype": "error", "request_id": id, "error": a.failed}
	}
	return map[string]any{"subtype": "success", "request_id": id, "response": a.result}
}

func (t *externalTurn) claudeAsk(ctx context.Context, r claudeRequest) claudeAnswer {
	if r.Subtype != "can_use_tool" {
		return claudeAnswer{failed: "unsupported request " + r.Subtype}
	}
	if r.Input == nil {
		r.Input = map[string]any{}
	}
	allow := func(input map[string]any) claudeAnswer {
		return claudeAnswer{result: map[string]any{"behavior": "allow", "updatedInput": input}}
	}
	deny := func(why string) claudeAnswer {
		return claudeAnswer{result: map[string]any{"behavior": "deny", "message": why}}
	}
	switch {
	case r.ToolName == "AskUserQuestion":
		answers, ok := t.claudeQuestions(ctx, r)
		if !ok {
			return deny("The user skipped the question.")
		}
		input := maps.Clone(r.Input)
		input["answers"] = answers
		return allow(input)
	case t.x.Agent == proto.AgentPlan && r.ToolName == "ExitPlanMode":
		t.plan, _ = r.Input["plan"].(string)
		return deny("The user reads the plan first. Give it as your answer and stop here.")
	case t.x.Agent == proto.AgentPlan:
		return deny("Only reading is allowed while planning.")
	case t.x.Mode == "full":
		return allow(r.Input)
	}
	name, args := knownTool(r.ToolName, r.Input)
	a := stepApproval(r.ToolUseID, name, args, "")
	a.Reason = r.Reason
	ans := t.decide(ctx, a)
	if !ans.Allow {
		return deny(or(strings.TrimSpace(ans.Text), "The user declined."))
	}
	return allow(r.Input)
}

// claudeQuestions asks the user each of the questions; the answers go by the
// question's own words.
func (t *externalTurn) claudeQuestions(ctx context.Context, r claudeRequest) (map[string]string, bool) {
	var in struct {
		Questions []struct {
			Question string
			Options  []struct{ Label string }
		}
	}
	raw, _ := json.Marshal(r.Input)
	if json.Unmarshal(raw, &in) != nil || len(in.Questions) == 0 {
		return nil, false
	}
	answers := map[string]string{}
	for _, q := range in.Questions {
		a := proto.Approval{CallID: r.ToolUseID, Tool: "ask_user", Args: json.RawMessage(`{}`), Kind: "question", Question: q.Question}
		for _, o := range q.Options {
			a.Options = append(a.Options, o.Label)
		}
		ans := t.decide(ctx, a)
		if !ans.Allow {
			return nil, false
		}
		answers[q.Question] = strings.TrimSpace(ans.Text)
	}
	return answers, true
}

// limitedWriter keeps the first n bytes, enough to report why a CLI failed;
// safe to read while the process is still writing.
type limitedWriter struct {
	mu sync.Mutex
	b  strings.Builder
	n  int
}

func (w *limitedWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if left := w.n - w.b.Len(); left > 0 {
		if len(p) > left {
			w.b.Write(p[:left])
		} else {
			w.b.Write(p)
		}
	}
	return len(p), nil
}
