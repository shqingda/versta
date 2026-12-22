package ogma

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/shqingda/versta/proto"
)

// runACPCompat speaks both ACP v1 (protocolVersion: 1, used by Grok Build CLI
// and OpenCode CLI) and ACP v2 (protocolVersion: 2) over stdio JSON-RPC.
func (t *externalTurn) runACPCompat(ctx context.Context, label string, args []string, text string, images []proto.Image) error {
	return t.runACPTimed(ctx, label, args, text, images, 30*time.Second, 5*time.Minute)
}

// Bound silence, not total turn duration. A user deciding an approval has no
// deadline. Cancel the process group and unblock pipes even if a helper
// inherited stdout and the agent itself has already exited.
func (t *externalTurn) runACPTimed(ctx context.Context, label string, args []string, text string, images []proto.Image, setup, idle time.Duration) (resultErr error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	timeout := setup
	timer := time.AfterFunc(timeout, func() { cancel(fmt.Errorf("%s: ACP response timeout: %w", label, context.DeadlineExceeded)) })
	defer func() {
		timer.Stop()
		if cause := context.Cause(ctx); cause != nil {
			resultErr = cause
		}
	}()
	cmd := exec.CommandContext(ctx, t.path, args...)
	cmd.Dir = t.x.Cwd
	cmd.Env = agentEnv(t.agent.Env)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = out.Close()
		_ = in.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	plog := t.s.protocolLog(ctx, t.x.Engine)
	defer plog.Close()
	defer func() {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	enc := json.NewEncoder(in)
	type obj = map[string]any
	nextID := 0
	sendReq := func(method string, params any) (int, error) {
		nextID++
		id := nextID
		return id, enc.Encode(obj{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	}
	sendResp := func(id json.RawMessage, result any) error {
		return enc.Encode(obj{"jsonrpc": "2.0", "id": id, "result": result})
	}

	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64*1024), proto.MaxLine)

	type rpcMsg struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}

	var prompting bool
	var sid string
	var v2Running bool
	var v2Done bool
	handleServerMsg := func(m rpcMsg) error {
		switch m.Method {
		case "session/update":
			var p struct {
				SessionID string          `json:"sessionId"`
				Update    json.RawMessage `json:"update"`
			}
			if json.Unmarshal(m.Params, &p) != nil {
				return nil
			}
			if sid != "" && p.SessionID != "" && p.SessionID != sid {
				return nil
			}
			var u struct {
				SessionUpdate string `json:"sessionUpdate"`
				Content       struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
				State *struct {
					State string `json:"state"`
					Error *struct {
						Message string `json:"message"`
					} `json:"error"`
					StopReason *string `json:"stopReason"`
				} `json:"state"`
			}
			if json.Unmarshal(p.Update, &u) != nil {
				return nil
			}
			// Ignore history replay on resume.
			if !prompting {
				return nil
			}
			if u.SessionUpdate != "" {
				timer.Reset(timeout)
			}
			switch u.SessionUpdate {
			case "agent_message_chunk":
				t.acceptPrompt()
				if u.Content.Text != "" {
					t.delta(u.Content.Text)
				}
			case "tool_call", "tool_call_update":
				t.gap = true
			case "state_update":
				if u.State != nil {
					switch u.State.State {
					case "running":
						t.acceptPrompt()
						v2Running = true
					case "idle":
						if v2Running || u.State.StopReason != nil || u.State.Error != nil {
							v2Done = true
							if u.State.Error != nil && u.State.Error.Message != "" {
								return errors.New(u.State.Error.Message)
							}
						}
					}
				}
			}
		case "session/request_permission":
			var p struct {
				ToolCall struct {
					Title string `json:"title"`
					Kind  string `json:"kind"`
				} `json:"toolCall"`
				Options []struct {
					OptionID string `json:"optionId"`
					Kind     string `json:"kind"`
				} `json:"options"`
			}
			if json.Unmarshal(m.Params, &p) != nil || !prompting {
				return sendResp(m.ID, obj{"outcome": obj{"outcome": "cancelled"}})
			}
			t.acceptPrompt()
			allow := t.x.Mode == "full"
			if !allow {
				a := proto.Approval{
					Tool:    or(p.ToolCall.Kind, "tool"),
					Command: p.ToolCall.Title,
				}
				timer.Stop()
				allow = t.approve(ctx, a)
				timer.Reset(timeout)
			}
			pick := func(kinds ...string) string {
				for _, want := range kinds {
					for _, opt := range p.Options {
						if opt.Kind == want {
							return opt.OptionID
						}
					}
				}
				return ""
			}
			var optID string
			if allow {
				optID = pick("allow_once", "allow_always")
			} else {
				optID = pick("reject_once", "reject_always")
			}
			if optID != "" {
				return sendResp(m.ID, obj{"outcome": obj{"outcome": "selected", "optionId": optID}})
			}
			return sendResp(m.ID, obj{"outcome": obj{"outcome": "cancelled"}})
		}
		return nil
	}

	waitResp := func(wantID int) (json.RawMessage, error) {
		want := fmt.Sprintf("%d", wantID)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			plog.Line([]byte(line))
			var m rpcMsg
			if err := json.Unmarshal([]byte(line), &m); err != nil {
				continue
			}
			if m.Method != "" {
				if err := handleServerMsg(m); err != nil {
					return nil, err
				}
				continue
			}
			if strings.TrimSpace(string(m.ID)) == want {
				timer.Reset(timeout)
				if m.Error != nil {
					return nil, &externalRPCError{m.Error.Code, m.Error.Message}
				}
				return m.Result, nil
			}
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%s: connection closed unexpectedly", label)
	}

	initID, err := sendReq("initialize", obj{
		"protocolVersion":    2,
		"clientInfo":         obj{"name": "versta", "version": "1"},
		"clientCapabilities": obj{},
	})
	if err != nil {
		return err
	}
	initRaw, err := waitResp(initID)
	if err != nil {
		return err
	}
	var initRes struct {
		ProtocolVersion int `json:"protocolVersion"`
	}
	if err := json.Unmarshal(initRaw, &initRes); err != nil || (initRes.ProtocolVersion != 1 && initRes.ProtocolVersion != 2) {
		return fmt.Errorf("%s: unsupported ACP protocol version %d", label, initRes.ProtocolVersion)
	}
	protoVer := initRes.ProtocolVersion

	if t.x.RemoteID != "" {
		reqID, err := sendReq("session/resume", obj{"sessionId": t.x.RemoteID, "cwd": t.x.Cwd, "mcpServers": []any{}})
		if err != nil {
			return err
		}
		if _, err = waitResp(reqID); lostSession(err) {
			if text, err = t.startOver(ctx, text); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		sid = t.x.RemoteID
	}
	if sid == "" {
		reqID, err := sendReq("session/new", obj{"cwd": t.x.Cwd, "mcpServers": []any{}})
		if err != nil {
			return err
		}
		raw, err := waitResp(reqID)
		if err != nil {
			return err
		}
		var sess struct {
			SessionID string `json:"sessionId"`
		}
		if err := json.Unmarshal(raw, &sess); err != nil || sess.SessionID == "" {
			return fmt.Errorf("%s: session/new returned empty sessionId", label)
		}
		sid = sess.SessionID
		if err := t.s.opts.Store.SetRemoteID(ctx, t.x.ID, sid); err != nil {
			return err
		}
	}

	// Do not silently run a different model after explicit selection fails.
	if m := strings.TrimSpace(t.x.Model); m != "" {
		method, params := "session/set_model", obj{"sessionId": sid, "modelId": m}
		if protoVer == 2 {
			method, params = "session/set_config_option", obj{"sessionId": sid, "configId": "model", "value": m}
		}
		reqID, err := sendReq(method, params)
		if err != nil {
			return err
		}
		if _, err = waitResp(reqID); err != nil {
			return err
		}
	}
	// Best-effort mode selection (Plan mode) when supported natively by ACP v1/v2.
	if t.x.Agent == proto.AgentPlan && label != "Grok Build" {
		if protoVer == 1 {
			if reqID, err := sendReq("session/set_mode", obj{"sessionId": sid, "modeId": "plan"}); err == nil {
				_, _ = waitResp(reqID)
			}
		}
	}

	promptText := text
	switch t.x.Agent {
	case proto.AgentPlan:
		promptText = "[Read-only plan mode: do not edit files or run mutating commands; propose a clear plan only.]\n\n" + promptText
	case proto.AgentGoal:
		if label == "Grok Build" {
			promptText = FormatGrokGoal(promptText, 0)
		} else {
			promptText = "[Goal mode: keep working step by step until all requirements are verified and complete.]\n\n" + promptText
		}
	}

	blocks := []obj{}
	if promptText != "" {
		blocks = append(blocks, obj{"type": "text", "text": promptText})
	}
	for _, im := range images {
		if im.IsImage() {
			blocks = append(blocks, obj{"type": "image", "data": base64.StdEncoding.EncodeToString(im.Data), "mimeType": im.MediaType})
		} else {
			blocks = append(blocks, obj{"type": "text", "text": formatFileAttachment(im)})
		}
	}

	prompting = true
	timeout = idle
	timer.Reset(timeout)
	promptID, err := sendReq("session/prompt", obj{"sessionId": sid, "prompt": blocks})
	if err != nil {
		return err
	}

	if _, err := waitResp(promptID); err != nil {
		return err
	}
	t.acceptPrompt()
	// In ACP v1, session/prompt returns when the turn finishes.
	if protoVer == 1 || v2Done {
		return nil
	}
	// In ACP v2, session/prompt returns on acceptance; wait for idle state_update.
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		plog.Line([]byte(line))
		var m rpcMsg
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		if m.Method != "" {
			if err := handleServerMsg(m); err != nil {
				return err
			}
			if v2Done {
				return nil
			}
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return fmt.Errorf("%s: connection closed before idle", label)
}
