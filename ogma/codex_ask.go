package ogma

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"

	"github.com/shqingda/versta/proto"
)

// What Codex asks the program around it during a turn. The app-server serves
// this session alone, so a question of one of its sub-agents' threads is the
// session's too.

func (r *codexRun) ask(m codexMsg) {
	reply := obj{"id": m.ID}
	result, known := r.answer(m)
	switch {
	case r.ctx.Err() != nil:
		return
	case known:
		reply["result"] = result
	default:
		reply["error"] = obj{"code": -32601, "message": "Unsupported request"}
	}
	if err := r.l.write(reply); err != nil {
		r.end(err)
	}
}

func (r *codexRun) answer(m codexMsg) (result any, known bool) {
	t := r.t
	switch m.Method {
	case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
		var p struct{ ItemID, Reason, Command, GrantRoot string }
		_ = json.Unmarshal(m.Params, &p)
		a := proto.Approval{CallID: p.ItemID, Tool: "Codex", Kind: "exec", Command: p.Command, Reason: p.Reason, Args: m.Params}
		if m.Method == "item/fileChange/requestApproval" {
			a.Kind = "write"
			if p.GrantRoot != "" {
				a.Paths = []string{p.GrantRoot}
			}
		}
		if t.approve(r.ctx, a) {
			return obj{"decision": "accept"}, true
		}
		return obj{"decision": "decline"}, true
	case "item/permissions/requestApproval":
		return r.answerPermissions(m.Params), true
	case "item/tool/requestUserInput":
		return r.answerQuestions(m.Params), true
	case "mcpServer/elicitation/request":
		return r.answerElicitation(m.Params), true
	}
	return nil, false
}

// answerPermissions grants what a command needs beyond the sandbox, for the
// turn, or nothing.
func (r *codexRun) answerPermissions(params json.RawMessage) any {
	var p struct {
		ItemID, Reason string
		Permissions    struct {
			FileSystem *struct {
				Read, Write []string
				Entries     []struct {
					Access string
					Path   struct{ Path, Pattern string }
				}
			}
			Network *struct{ Enabled *bool }
		}
	}
	_ = json.Unmarshal(params, &p)
	a := proto.Approval{CallID: p.ItemID, Tool: "Codex", Kind: "read", Reason: p.Reason, Args: params}
	if fs := p.Permissions.FileSystem; fs != nil {
		a.Paths = slices.Concat(fs.Read, fs.Write)
		if len(fs.Write) > 0 {
			a.Kind = "write"
		}
		for _, e := range fs.Entries {
			if path := firstNonEmpty(e.Path.Path, e.Path.Pattern); path != "" && e.Access != "deny" {
				a.Paths = append(a.Paths, path)
			}
			if e.Access == "write" {
				a.Kind = "write"
			}
		}
	}
	if n := p.Permissions.Network; n != nil && (n.Enabled == nil || *n.Enabled) {
		a.Kind = "exec"
		a.Reason = strings.TrimSpace(a.Reason + "\n" + "network")
	}
	granted := json.RawMessage(`{}`)
	if r.t.approve(r.ctx, a) {
		var whole struct{ Permissions json.RawMessage }
		if json.Unmarshal(params, &whole) == nil && len(whole.Permissions) > 0 {
			granted = whole.Permissions
		}
	}
	return obj{"permissions": granted, "scope": "turn"}
}

// question asks the user one thing; ok is false when they skipped it.
func (r *codexRun) question(callID, text string, options []string) (string, bool) {
	a := r.t.decide(r.ctx, proto.Approval{CallID: callID, Tool: "ask_user", Args: json.RawMessage(`{}`), Kind: "question", Question: text, Options: options})
	return strings.TrimSpace(a.Text), a.Allow
}

func (r *codexRun) answerQuestions(params json.RawMessage) any {
	var p struct {
		ItemID    string
		Questions []struct {
			ID, Header, Question string
			Options              []struct{ Label string }
		}
	}
	_ = json.Unmarshal(params, &p)
	answers := obj{}
	for _, q := range p.Questions {
		var options []string
		for _, o := range q.Options {
			options = append(options, o.Label)
		}
		text, ok := r.question(p.ItemID, firstNonEmpty(q.Question, q.Header), options)
		if !ok {
			break // the user wants none of them
		}
		answers[q.ID] = obj{"answers": []string{text}}
	}
	return obj{"answers": answers}
}

// answerElicitation answers an MCP server: a form, asked field by field, a
// page to open, or, without fields, a yes or no.
func (r *codexRun) answerElicitation(params json.RawMessage) any {
	var p struct {
		ServerName, Message, Mode, URL string
		RequestedSchema                struct {
			Properties map[string]elicitField
			Required   []string
		}
	}
	decline := obj{"action": "decline", "content": nil}
	if json.Unmarshal(params, &p) != nil {
		return decline
	}
	ask := proto.Approval{Tool: "mcp__" + p.ServerName, Kind: "exec", Reason: p.Message, Args: params}
	switch p.Mode {
	case "url":
		u, err := url.Parse(p.URL)
		if err != nil || u.Scheme != "https" && u.Scheme != "http" || r.t.s.opts.OpenURL == nil {
			return decline
		}
		ask.Command = p.URL
		if !r.t.approve(r.ctx, ask) || r.t.s.opts.OpenURL(p.URL) != nil {
			return decline
		}
		return obj{"action": "accept", "content": nil}
	case "form", "openai/form", "openaiForm":
	default:
		return decline // proves who the user is, which Versta cannot
	}
	fields := p.RequestedSchema.Properties
	if len(fields) == 0 {
		if !r.t.approve(r.ctx, ask) {
			return decline
		}
		return obj{"action": "accept", "content": obj{}}
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	slices.Sort(names)
	content := obj{}
	for i, name := range names {
		f := fields[name]
		text := firstNonEmpty(f.Title, f.Description, name)
		if i == 0 && p.Message != "" {
			text = p.Message + "\n\n" + text
		}
		said, ok := r.question("", text, f.options())
		if !ok {
			return decline
		}
		value, ok := f.value(said)
		if !ok {
			if slices.Contains(p.RequestedSchema.Required, name) {
				return decline
			}
			continue
		}
		content[name] = value
	}
	return obj{"action": "accept", "content": content}
}
