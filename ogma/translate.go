// Package ogma adapts Ogma's ACP v2 agent subprocess to Versta's proto
// protocol so view.Store can drive Ogma in place of the built-in Go kernel.
package ogma

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/proto"
)

// OgmaMetaKey is the ACP _meta namespace Ogma reads for permission extensions
// (reason and rewritten command). Putting them directly under _meta is ignored
// by Ogma and would run the original command on approval.
const OgmaMetaKey = "dev.ogma/extensions"

// normalizeTool maps Ogma's tool names and argument keys to the ones
// view/transcript.go expects.
func normalizeTool(name string, raw json.RawMessage) (string, json.RawMessage) {
	mapped := name
	switch name {
	case "list_files":
		mapped = "list_dir"
	case "subagent":
		mapped = "task"
	}
	if len(raw) == 0 {
		return mapped, json.RawMessage(`{}`)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return mapped, raw
	}
	changed := false
	rename := func(from, to string) {
		if v, ok := m[from]; ok {
			if _, exists := m[to]; !exists {
				m[to] = v
			}
			delete(m, from)
			changed = true
		}
	}
	switch name {
	case "edit_file":
		rename("oldText", "old_text")
		rename("newText", "new_text")
		rename("replaceAll", "replace_all")
	case "list_files":
		rename("glob", "path")
	case "subagent":
		rename("task", "prompt")
	}
	if !changed {
		return mapped, raw
	}
	b, err := json.Marshal(m)
	if err != nil {
		return mapped, raw
	}
	return mapped, b
}

// extractToolContent joins text blocks and extracts the first git_patch diff
// from an ACP tool call's content list.
func extractToolContent(contents []acp.ToolCallContent) (text, diff string) {
	var parts []string
	for _, item := range contents {
		switch v := item.Variant.(type) {
		case *acp.Content:
			if t, ok := v.Content.Text(); ok && t != "" {
				parts = append(parts, t)
			}
		case *acp.Diff:
			if diff == "" && v.Patch != nil && v.Patch.Text != "" {
				diff = v.Patch.Text
			}
		}
	}
	return strings.Join(parts, "\n"), diff
}

// buildPermissionResponse converts a Versta ApprovalAnswer into an ACP v2
// RequestPermissionResponse. Any refusal reason or rewritten command is placed
// under _meta["dev.ogma/extensions"].
func buildPermissionResponse(offered []acp.PermissionOption, ans proto.ApprovalAnswer) *acp.RequestPermissionResponse {
	var optionID acp.PermissionOptionID
	if ans.Allow {
		if ans.Always || ans.Forever {
			optionID = findOption(offered, acp.PermissionOptionKindAllowAlways, acp.PermissionOptionKindAllowOnce)
		} else {
			optionID = findOption(offered, acp.PermissionOptionKindAllowOnce, acp.PermissionOptionKindAllowAlways)
		}
	} else {
		optionID = findOption(offered, acp.PermissionOptionKindRejectOnce, acp.PermissionOptionKindRejectAlways)
	}
	if optionID == "" {
		return acp.CancelledOutcome()
	}
	resp := acp.SelectedOutcome(optionID)
	ext := map[string]any{}
	if !ans.Allow {
		if r := strings.TrimSpace(ans.Text); r != "" {
			ext["reason"] = r
		}
	} else {
		if c := strings.TrimSpace(ans.Command); c != "" {
			ext["command"] = ans.Command
		}
	}
	if len(ext) > 0 {
		resp.Meta = acp.Meta{OgmaMetaKey: ext}
	}
	return resp
}

func findOption(offered []acp.PermissionOption, kinds ...acp.PermissionOptionKind) acp.PermissionOptionID {
	for _, want := range kinds {
		for _, o := range offered {
			if o.Kind == want {
				return o.OptionID
			}
		}
	}
	return ""
}

// approvalFromPermission translates an ACP session/request_permission into
// Versta's proto.Approval.
func approvalFromPermission(id string, req *acp.RequestPermissionRequest, tc *state.ToolCall) proto.Approval {
	a := proto.Approval{
		ID:     id,
		Reason: req.Title,
		Kind:   "exec",
	}
	if req.Description != nil && *req.Description != "" {
		a.Reason = *req.Description
	}
	if tc != nil {
		a.CallID = string(tc.ID)
		name := ""
		if tc.Name != nil {
			name = *tc.Name
		}
		a.Tool, a.Args = normalizeTool(name, tc.RawInput)
		a.Kind = kindForTool(tc.Kind, a.Tool)
		for _, loc := range tc.Locations {
			if loc.Path != "" {
				a.Paths = append(a.Paths, string(loc.Path))
			}
		}
	}
	if req.Subject != nil {
		switch s := req.Subject.Variant.(type) {
		case *acp.ToolCallPermissionSubject:
			if a.CallID == "" {
				a.CallID = string(s.ToolCall.ToolCallID)
			}
			if name, ok := s.ToolCall.Name.Get(); ok && name != "" {
				raw, _ := s.ToolCall.RawInput.Get()
				a.Tool, a.Args = normalizeTool(name, raw)
			}
			if k, ok := s.ToolCall.Kind.Get(); ok {
				a.Kind = kindForTool(k, a.Tool)
			}
		case *acp.CommandPermissionSubject:
			a.Kind = "exec"
			if a.Tool == "" {
				a.Tool = "shell"
			}
			if s.Command != "" {
				a.Command = s.Command
			}
		}
	}
	if a.Command == "" && len(a.Args) > 0 {
		var args struct {
			Command string `json:"command"`
			Path    string `json:"path"`
		}
		if json.Unmarshal(a.Args, &args) == nil {
			if args.Command != "" {
				a.Command = args.Command
			}
			if args.Path != "" && len(a.Paths) == 0 {
				a.Paths = []string{args.Path}
			}
		}
	}
	if a.Tool == "" {
		a.Tool = req.Title
	}
	if len(a.Args) == 0 {
		a.Args = json.RawMessage(`{}`)
	}
	return a
}

func kindForTool(kind acp.ToolKind, name string) string {
	switch kind {
	case acp.ToolKindRead, acp.ToolKindSearch, acp.ToolKindFetch:
		return "read"
	case acp.ToolKindEdit, acp.ToolKindDelete, acp.ToolKindMove:
		return "write"
	case acp.ToolKindExecute:
		return "exec"
	}
	switch name {
	case "read_file", "list_dir", "search", "web_fetch", "web_search":
		return "read"
	case "write_file", "edit_file":
		return "write"
	default:
		return "exec"
	}
}

// approvalFromElicitation converts an ACP form elicitation (Ogma's ask_user)
// into a Versta "question" approval, returning the ordered schema field keys.
func approvalFromElicitation(id string, form *acp.ElicitationFormMode) (proto.Approval, []string) {
	keys := make([]string, 0, len(form.RequestedSchema.Properties))
	for k := range form.RequestedSchema.Properties {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var questions []string
	var options []string
	for _, k := range keys {
		prop := form.RequestedSchema.Properties[k]
		label := k
		if sp, ok := prop.Variant.(*acp.StringPropertySchema); ok {
			if sp.Title != nil && *sp.Title != "" {
				label = *sp.Title
			} else if sp.Description != nil && *sp.Description != "" {
				label = *sp.Description
			}
			if len(options) == 0 && len(sp.Enum) > 0 {
				options = append(options, sp.Enum...)
			}
		}
		questions = append(questions, label)
	}
	q := form.Message
	if len(questions) > 0 && q == "" {
		q = strings.Join(questions, "\n")
	} else if len(questions) == 1 && questions[0] != "" {
		q = questions[0]
	} else if len(questions) > 1 {
		q = strings.Join(questions, "\n")
	}
	callID := ""
	if form.ToolCallID != nil {
		callID = string(*form.ToolCallID)
	}
	return proto.Approval{
		ID:       id,
		CallID:   callID,
		Tool:     "ask_user",
		Args:     json.RawMessage(`{}`),
		Kind:     "question",
		Question: q,
		Options:  options,
		Reason:   form.Message,
	}, keys
}

// buildElicitationResponse converts a Versta ApprovalAnswer into an ACP
// CreateElicitationResponse for the given field keys.
func buildElicitationResponse(keys []string, ans proto.ApprovalAnswer) *acp.CreateElicitationResponse {
	if !ans.Allow {
		return &acp.CreateElicitationResponse{Action: acp.ElicitationActionDecline}
	}
	content := map[string]acp.ElicitationContentValue{}
	text := strings.TrimSpace(ans.Text)
	if len(keys) == 1 {
		content[keys[0]] = text
	} else if len(keys) > 1 {
		// Allow JSON object or line-by-line answers; fall back to filling each key.
		var obj map[string]any
		if strings.HasPrefix(text, "{") && json.Unmarshal([]byte(text), &obj) == nil {
			for _, k := range keys {
				if v, ok := obj[k]; ok {
					content[k] = v
				} else {
					content[k] = ""
				}
			}
		} else {
			lines := strings.Split(text, "\n")
			for i, k := range keys {
				if i < len(lines) {
					content[k] = strings.TrimSpace(lines[i])
				} else {
					content[k] = text
				}
			}
		}
	}
	return &acp.CreateElicitationResponse{
		Action:  acp.ElicitationActionAccept,
		Content: content,
	}
}
