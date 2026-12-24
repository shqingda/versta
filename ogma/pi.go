package ogma

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// piSettleWait is how long a Pi that does not say agent_settled (before 1.0)
// has to go on after a run, with a retry or a compaction.
const piSettleWait = 2 * time.Second

// piEvent is a line of Pi's RPC mode.
type piEvent struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Success     *bool  `json:"success"`
	Error       string `json:"error"`
	SessionFile string `json:"sessionFile"`
	Data        struct {
		SessionFile   string  `json:"sessionFile"`
		Model         piModel `json:"model"`
		ThinkingLevel string  `json:"thinkingLevel"`
		Disposition   string  `json:"disposition"`
	} `json:"data"`
	ToolCallID string         `json:"toolCallId"`
	ToolName   string         `json:"toolName"`
	Args       map[string]any `json:"args"`
	IsError    bool           `json:"isError"`
	Result     struct {
		Content json.RawMessage `json:"content"`
	} `json:"result"`
	Update struct {
		Type  string `json:"type"`
		Delta string `json:"delta"`
	} `json:"assistantMessageEvent"`
	Message struct {
		Role         string `json:"role"`
		StopReason   string `json:"stopReason"`
		ErrorMessage string `json:"errorMessage"`
	} `json:"-"`
	RawMessage json.RawMessage `json:"message"` // a message, or a dialog's text
	WillRetry  bool            `json:"willRetry"`

	// Of extension_ui_request.
	Method      string   `json:"method"`
	Title       string   `json:"title"`
	Options     []string `json:"options"`
	Placeholder string   `json:"placeholder"`
	Prefill     string   `json:"prefill"`
}

func (ev *piEvent) UnmarshalJSON(b []byte) error {
	type plain piEvent
	if err := json.Unmarshal(b, (*plain)(ev)); err != nil {
		return err
	}
	_ = json.Unmarshal(ev.RawMessage, &ev.Message)
	return nil
}

// piArgs start Pi on x's session, with the model and level the user chose.
// Pi fits a level to the model and says which it took.
func piArgs(user []string, x store.Session) []string {
	args := append(slices.Clone(user), "--mode", "rpc")
	if x.Model != "" {
		args = append(args, "--model", x.Model)
	}
	if x.Effort != "" {
		args = append(args, "--thinking", x.Effort)
	}
	return append(args, uiArgs(user)...)
}

// openPi is the session's Pi, from the turn before or started on its session
// file, "" for a new one.
func (t *externalTurn) openPi() (*agentProc, error) {
	args := piArgs(t.agent.Args, t.x)
	setup := procSetup(t.path, t.x.Cwd, args, t.agent.Env)
	if p := t.s.warmProc(t.x, setup); p != nil {
		return p, nil
	}
	if t.x.RemoteID != "" {
		args = append(args, "--session", t.x.RemoteID)
	}
	p, err := t.startProc(args, setup, func(p *agentProc, line []byte) {
		var ev piEvent
		if json.Unmarshal(line, &ev) == nil && ev.dialog() {
			_ = p.send(map[string]any{"type": "extension_ui_response", "id": ev.ID, "cancelled": true})
		}
	})
	if err != nil {
		return nil, err
	}
	t.s.keepLink(t.x.ID, p)
	return p, nil
}

// pi runs one turn over Pi's own JSON-RPC protocol (`pi --mode rpc`). The
// session file is kept in RemoteID.
func (t *externalTurn) pi(ctx context.Context, text string, images []proto.Image) error {
	if t.x.RemoteID != "" && filepath.IsAbs(t.x.RemoteID) {
		if _, err := os.Stat(t.x.RemoteID); errors.Is(err, os.ErrNotExist) {
			// Pi would start an empty session in its place.
			t.s.dropLink(t.x.ID)
			if text, err = t.startOver(ctx, text); err != nil {
				return err
			}
		}
	}
	p, err := t.openPi()
	if err != nil {
		return err
	}
	release := p.attach(t.s.protocolLog(ctx, "pi"))
	defer release()
	return t.endProc(ctx, p, t.piTurn(ctx, p, text, images))
}

func (t *externalTurn) piTurn(ctx context.Context, p *agentProc, text string, images []proto.Image) error {
	halted := t.halting(func() error { return p.send(map[string]any{"type": "abort"}) })
	// The session file, and what model and level Pi runs with.
	if err := p.send(map[string]any{"id": "1", "type": "get_state"}); err != nil {
		return err
	}
	prompt := map[string]any{"id": "2", "type": "prompt", "streamingBehavior": "followUp"}
	var pictures []map[string]any
	for _, img := range images {
		if img.IsImage() {
			pictures = append(pictures, map[string]any{"type": "image", "data": base64.StdEncoding.EncodeToString(img.Data), "mimeType": img.MediaType})
		} else {
			text += "\n\n" + formatFileAttachment(img)
		}
	}
	if len(pictures) > 0 {
		prompt["images"] = pictures
	}
	switch t.x.Agent {
	case proto.AgentPlan:
		text = "[Read-only plan mode: do not edit files or execute mutating tools; propose a plan only.]\n\n" + text
	case proto.AgentGoal:
		text = "[Goal mode: keep working step by step until all requirements are verified and complete.]\n\n" + text
	}
	prompt["message"] = text

	run, settled := context.WithCancelCause(ctx)
	defer settled(nil)
	var wait *time.Timer
	var failed error // how the latest model call ended
	end := func() error {
		if halted() {
			return errInterrupted
		}
		if failed != nil {
			return agentError{failed}
		}
		return nil
	}
	for {
		line, err := p.next(run)
		switch {
		case errors.Is(err, errPiSettled):
			return end()
		case errors.Is(err, io.EOF):
			if msg := strings.TrimSpace(p.stderr.String()); msg != "" {
				return fmt.Errorf("Pi: %s", msg)
			}
			return errors.New("Pi exited before finishing the turn")
		case err != nil:
			return err
		}
		var ev piEvent
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		if wait != nil && ev.Type != "response" {
			wait.Stop() // it goes on
			wait = nil
		}
		if ev.dialog() {
			go t.piAsk(ctx, p, ev)
			continue
		}
		if ev.Type == "response" || ev.ID == "1" || ev.ID == "2" {
			if ev.ID != "1" && ev.ID != "2" {
				continue
			}
			if ev.Error != "" || ev.Success != nil && !*ev.Success {
				return errors.New("Pi: " + or(ev.Error, "rejected prompt"))
			}
			if ev.ID == "1" {
				if err := t.piState(ctx, p, ev); err != nil {
					return err
				}
				if err := p.send(prompt); err != nil {
					return err
				}
				continue
			}
			t.acceptPrompt()
			if ev.Data.Disposition == "handled" {
				return nil // a command of an extension: no run follows
			}
			continue
		}
		switch ev.Type {
		case "message_start":
			t.newMessage()
		case "message_update":
			switch ev.Update.Type {
			case "text_delta":
				t.delta(ev.Update.Delta)
			case "thinking_delta":
				t.think(ev.Update.Delta)
			}
		case "tool_execution_start":
			name, args := knownTool(ev.ToolName, ev.Args)
			t.step(ev.ToolCallID, name, args)
		case "tool_execution_end":
			t.stepEnd(ev.ToolCallID, blockText(ev.Result.Content), ev.IsError)
		case "message_end":
			if ev.Message.Role == "assistant" {
				failed = nil
				if ev.Message.StopReason == "error" {
					failed = errors.New("Pi: " + or(ev.Message.ErrorMessage, "the model call failed"))
				}
			}
		case "agent_end":
			// A run may be followed by a compaction, a retry after it, or
			// what an extension has it do: agent_settled says there is no more.
			if !ev.WillRetry {
				wait = time.AfterFunc(piSettleWait, func() { settled(errPiSettled) })
			}
		case "agent_settled":
			return end()
		}
	}
}

var errPiSettled = errors.New("settled")

// piState takes what Pi says of the session it opened. What it runs with is
// what the page shows, also when the user chose nothing, or something the
// model does not offer.
func (t *externalTurn) piState(ctx context.Context, p *agentProc, ev piEvent) error {
	if file := or(ev.Data.SessionFile, ev.SessionFile); file != "" {
		p.session = file
		if file != t.x.RemoteID {
			if err := t.s.opts.Store.SetRemoteID(ctx, t.x.ID, file); err != nil {
				return err
			}
			t.x.RemoteID = file
		}
	}
	m := ev.Data.Model
	if m.ID == "" || m.Provider == "" {
		return nil
	}
	level := ""
	if len(m.levels()) > 1 {
		level = ev.Data.ThinkingLevel
	}
	t.keepChoice(m.Provider+"/"+m.ID, level)
	p.setup = procSetup(t.path, t.x.Cwd, piArgs(t.agent.Args, t.x), t.agent.Env)
	return nil
}

// dialog tells whether an extension waits for the user's answer.
func (ev *piEvent) dialog() bool {
	return ev.Type == "extension_ui_request" && slices.Contains([]string{"select", "confirm", "input", "editor"}, ev.Method)
}

func (t *externalTurn) piAsk(ctx context.Context, p *agentProc, ev piEvent) {
	reply := map[string]any{"type": "extension_ui_response", "id": ev.ID}
	var message string
	_ = json.Unmarshal(ev.RawMessage, &message)
	a := proto.Approval{CallID: ev.ID, Tool: "ask_user", Args: json.RawMessage(`{}`), Kind: "question", Question: ev.Title, Options: ev.Options}
	if ev.Method == "confirm" {
		a = proto.Approval{CallID: ev.ID, Tool: "Pi", Args: json.RawMessage(`{}`), Kind: "exec", Command: ev.Title, Reason: message}
	} else if more := or(ev.Prefill, ev.Placeholder); more != "" {
		a.Question += "\n\n" + more
	}
	ans := t.decide(ctx, a)
	switch {
	case ev.Method == "confirm":
		reply["confirmed"] = ans.Allow
	case ans.Allow:
		reply["value"] = strings.TrimSpace(ans.Text)
	default:
		reply["cancelled"] = true
	}
	_ = p.send(reply)
}

// piCall asks a Pi opened on the session file for one thing outside a turn.
func (s *Server) piCall(ctx context.Context, x store.Session, extra []string, command map[string]any, out any) error {
	agent, path, err := s.externalAgent(ctx, "pi")
	if err != nil {
		return err
	}
	// One process at a time writes a session file.
	s.dropLink(x.ID)
	t := &externalTurn{s: s, x: x, path: path, agent: agent}
	p, err := t.startProc(append(piArgs(agent.Args, x), extra...), "", nil)
	if err != nil {
		return err
	}
	defer p.shut()
	defer p.attach(nil)()
	command["id"] = "1"
	if err := p.send(command); err != nil {
		return err
	}
	for {
		line, err := p.next(ctx)
		if err != nil {
			_ = p.kill()
			return err
		}
		var r struct {
			ID, Error string
			Success   bool
			Data      json.RawMessage
		}
		if json.Unmarshal(line, &r) != nil || r.ID != "1" {
			continue
		}
		if !r.Success {
			return errors.New("Pi: " + or(r.Error, "failed"))
		}
		return json.Unmarshal(r.Data, out)
	}
}

// compactPi has Pi compact its own session, which goes on.
func (s *Server) compactPi(ctx context.Context, x store.Session, focus string) (summary string, err error) {
	command := map[string]any{"type": "compact"}
	if focus != "" {
		command["customInstructions"] = focus
	}
	var r struct{ Summary string }
	err = s.piCall(ctx, x, []string{"--session", x.RemoteID}, command, &r)
	return r.Summary, err
}
