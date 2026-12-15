package ogma

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"

	"github.com/shqingda/versta/proto"
)

// A single stdio conversation per turn. Codex owns the native thread.
func (t *externalTurn) codex(ctx context.Context, text string, images []proto.Image) error {
	cmd := exec.CommandContext(ctx, t.path, "app-server")
	cmd.Dir = t.x.Cwd
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { in.Close(); cmd.Process.Kill(); cmd.Wait() }()
	enc := json.NewEncoder(in)
	type obj = map[string]any
	send := func(id int, method string, p obj) error {
		m := obj{"method": method, "params": p}
		if id != 0 {
			m["id"] = id
		}
		return enc.Encode(m)
	}
	plan := t.x.Agent == proto.AgentPlan
	initParams := obj{"clientInfo": obj{"name": "versta", "version": "1"}}
	if plan {
		// Codex 0.177.4: turn/start's collaborationMode is an experimental
		// field, accepted only from a client that opted into experimentalApi.
		initParams["capabilities"] = obj{"experimentalApi": true}
	}
	if err = send(1, "initialize", initParams); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(nil, proto.MaxLine)
	plog := t.s.protocolLog(ctx, "codex")
	defer plog.Close()
	var thread string
	var emitted bool
	var resuming bool
	buildThreadParams := func() obj {
		approvalPolicy, sandbox := codexPermissionPolicy(t.x.Mode, t.x.Agent == proto.AgentPlan)
		p := obj{"cwd": t.x.Cwd, "approvalPolicy": approvalPolicy, "sandbox": sandbox}
		if t.x.Model != "" {
			p["model"] = t.x.Model
		}
		return p
	}
	for sc.Scan() {
		plog.Line(sc.Bytes())
		var m struct {
			ID     json.RawMessage
			Method string
			Result struct {
				Thread          struct{ ID string }
				Model           string
				ReasoningEffort string
			}
			Error  *struct{ Message string }
			Params json.RawMessage
		}
		if err = json.Unmarshal(sc.Bytes(), &m); err != nil {
			return err
		}
		if m.Error != nil {
			// If a previous turn failed before Codex wrote its rollout file,
			// thread/resume fails with "no rollout found"; clear RemoteID and
			// seamlessly recover with a fresh thread/start carrying prior context.
			if resuming && string(m.ID) == "2" && (strings.Contains(strings.ToLower(m.Error.Message), "no rollout found") || strings.Contains(strings.ToLower(m.Error.Message), "not found")) {
				resuming = false
				t.x.RemoteID = ""
				_ = t.s.opts.Store.SetRemoteID(ctx, t.x.ID, "")
				if prior, cnt := t.s.externalTranscriptBefore(ctx, t.x.ID, 0, 12000); cnt > 0 && !strings.Contains(text, "Historical transcript") {
					text = "Previous conversation context (session resumed after reset):\n" + prior + "\nCurrent request:\n" + text
				}
				if err = send(2, "thread/start", buildThreadParams()); err != nil {
					return err
				}
				continue
			}
			return errors.New(m.Error.Message)
		}
		if m.Method == "" {
			switch string(m.ID) {
			case "1":
				if err = send(0, "initialized", obj{}); err != nil {
					return err
				}
				p := buildThreadParams()
				method := "thread/start"
				if t.x.RemoteID != "" {
					method = "thread/resume"
					p["threadId"] = t.x.RemoteID
					resuming = true
				}
				err = send(2, method, p)
			case "2":
				thread = m.Result.Thread.ID
				if thread == "" || t.x.RemoteID != "" && thread != t.x.RemoteID {
					return errors.New("Codex: unexpected thread")
				}
				if err = t.s.opts.Store.SetRemoteID(ctx, t.x.ID, thread); err != nil {
					return err
				}
				if t.x.Agent == proto.AgentGoal && text != "" {
					_ = send(0, "thread/goal/set", obj{"threadId": thread, "objective": text, "origin": "user"})
				}
				input := []obj{}
				if text != "" {
					input = append(input, obj{"type": "text", "text": text, "text_elements": []string{}})
				}
				for _, img := range images {
					if img.IsImage() {
						input = append(input, obj{"type": "image", "url": "data:" + img.MediaType + ";base64," + base64.StdEncoding.EncodeToString(img.Data)})
					} else {
						input = append(input, obj{"type": "text", "text": formatFileAttachment(img), "text_elements": []string{}})
					}
				}
				turnParams := obj{"threadId": thread, "input": input}
				if t.x.Effort != "" {
					turnParams["effort"] = t.x.Effort
				}
				if plan {
					// Plan mode is per turn: {mode, settings}, where settings
					// names the model (required) the thread already runs on.
					model := t.x.Model
					if model == "" {
						model = m.Result.Model
					}
					if model == "" {
						return errors.New("Codex: plan mode needs a model, and the thread reported none")
					}
					settings := obj{"model": model, "developer_instructions": nil}
					if effort := firstNonEmpty(t.x.Effort, m.Result.ReasoningEffort); effort != "" {
						settings["reasoning_effort"] = effort
					}
					turnParams["collaborationMode"] = obj{"mode": "plan", "settings": settings}
				}
				err = send(3, "turn/start", turnParams)
			case "3":
				t.accepted <- nil
				t.accepted = nil
			}
			if err != nil {
				return err
			}
			continue
		}
		if m.Method == "account/rateLimits/updated" {
			// Codex reports the account's limits as the turn spends them:
			// the quota stays current without a read of its own.
			var u struct {
				RateLimits *codexRateLimits `json:"rateLimits"`
			}
			if json.Unmarshal(m.Params, &u) == nil {
				if q, ok := u.RateLimits.quota(); ok {
					t.s.host.Broadcast(proto.EventQuota, proto.QuotaUpdate{Account: "engine:codex", Quota: q})
				}
			}
			continue
		}
		if m.ID == nil && m.Method != "item/agentMessage/delta" && m.Method != "item/plan/delta" && m.Method != "item/completed" && m.Method != "turn/completed" {
			continue
		}
		var p struct {
			ThreadID, Delta, Reason, Command, GrantRoot string
			Item                                        struct{ Type, Text string }
			Turn                                        struct {
				Status string
				Error  *struct{ Message string }
			}
		}
		if err = json.Unmarshal(m.Params, &p); err != nil {
			return err
		}
		if m.ID != nil {
			response := obj{"id": m.ID}
			switch m.Method {
			case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
				a := proto.Approval{Tool: "Codex", Kind: "exec", Command: p.Command, Reason: p.Reason, Args: m.Params}
				if m.Method == "item/fileChange/requestApproval" {
					a.Kind = "write"
					if p.GrantRoot != "" {
						a.Paths = []string{p.GrantRoot}
					}
				}
				decision := "decline"
				if p.ThreadID == thread && t.approve(ctx, a) {
					decision = "accept"
				}
				response["result"] = obj{"decision": decision}
			default:
				response["error"] = obj{"code": -32601, "message": "Unsupported request"}
			}
			if err = enc.Encode(response); err != nil {
				return err
			}
			continue
		}
		if thread == "" || p.ThreadID != thread {
			continue
		}
		switch m.Method {
		case "item/agentMessage/delta":
			t.delta(p.Delta)
			emitted = true
		case "item/plan/delta":
			t.delta(p.Delta)
			emitted = true
		case "item/completed":
			if p.Item.Type == "plan" {
				if !emitted {
					t.delta(p.Item.Text)
				}
				emitted = false
			}
			if p.Item.Type == "agentMessage" {
				if !emitted {
					t.delta(p.Item.Text)
				}
				emitted = false
			}
		case "turn/completed":
			if p.Turn.Error != nil {
				return errors.New(p.Turn.Error.Message)
			}
			if p.Turn.Status != "completed" {
				return errors.New("Codex: " + p.Turn.Status)
			}
			if t.accepted != nil {
				t.accepted <- nil
				t.accepted = nil
			}
			return nil
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if sc.Err() != nil {
		return sc.Err()
	}
	return errors.New("Codex app-server disconnected")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
