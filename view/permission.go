package view

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// The options of a permission request.
const (
	optAllow   = "allow"   // this once
	optSession = "session" // for the rest of the session
	optAlways  = "always"  // from now on, in the settings
	optReject  = "reject"
)

// kinds name what an approval asks to do.
var kinds = map[string]func() string{"read": locales.KindRead, "write": locales.KindWrite, "exec": locales.KindExec, "mcp": locales.KindMcp, "net": locales.KindNet, "computer": locales.ComputerUse}

// reasons put the kernel's reasons for asking in the app's words.
var reasons = map[string]func() string{
	"It reaches outside the workspace.":                                           locales.ReasonOutsideWorkspace,
	"It runs without the sandbox: with network and access outside the workspace.": locales.ReasonNoSandbox,
	"Commands cannot be sandboxed here.":                                          locales.ReasonCantSandbox,
	"It runs a command.":                                                          locales.ReasonRunsCommand,
	"It changes files.":                                                           locales.ReasonChangesFiles,
	"It calls a tool of an MCP server, outside the sandbox.":                      locales.ReasonMcp,
	"It touches files that may hold secrets.":                                     locales.ReasonSecrets,
	"It reaches a site on the web.":                                               locales.ReasonNet,
	"It sees your screen and uses your mouse and keyboard.":                       locales.ReasonComputer,
	"It asks to see and use these apps until Versta quits.":                       locales.ReasonComputerApps,
}

// permissions are the open session's approvals as permission requests.
func (s *Store) permissions() []PermissionRequest {
	c := s.c
	out := make([]PermissionRequest, 0, len(c.Approvals))
	if c.Current == nil {
		return out
	}
	for _, ap := range c.Approvals {
		p := permission(ap, c.Current.ID, c.Current.Cwd, c.Answering[ap.ID])
		if c.Current.Engine != "" {
			p.Editable = false
		}
		out = append(out, p)
	}
	return out
}

func permission(ap proto.Approval, sessionID, cwd string, answering bool) PermissionRequest {
	p := PermissionRequest{
		ID:        ap.ID,
		SessionID: sessionID,
		Subject:   Subject{Type: "tool_call", ToolCallID: ap.CallID},
		Answering: answering,
	}
	if ap.Kind == "question" {
		p.Title, p.Question = locales.NeedsAnswer(), ap.Question
		p.Options = make([]PermissionOption, 0, len(ap.Options))
		for i, o := range ap.Options {
			p.Options = append(p.Options, PermissionOption{OptionID: strconv.Itoa(i), Name: o, Kind: AllowOnce})
		}
		return p
	}
	p.Title = locales.NeedsApproval()
	p.Label = ap.Tool
	if k, ok := kinds[ap.Kind]; ok {
		p.Label = k()
	}
	switch {
	case ap.Command != "" && ap.Kind != "mcp":
		p.Subject = Subject{Type: "command", ToolCallID: ap.CallID, Command: ap.Command, Cwd: cwd}
		p.Editable = ap.Kind == "exec"
	case len(ap.Apps) > 0:
		var names []string
		for _, app := range ap.Apps {
			names = append(names, app.Name)
		}
		p.Subject.Text = strings.Join(names, "\n")
	case ap.Kind == "mcp":
		p.Subject.Text = ap.Command + "\n" + compact(ap.Args)
	case len(ap.Paths) > 0:
		p.Subject.Text = strings.Join(ap.Paths, "\n")
	default:
		p.Subject.Text = compact(ap.Args)
	}
	if ap.Reason != "" {
		p.Description = ap.Reason
		if say, ok := reasons[ap.Reason]; ok {
			p.Description = say()
		}
	}
	p.Diff = approvalDiff(ap)
	p.Options = []PermissionOption{{OptionID: optAllow, Name: locales.Allow(), Kind: AllowOnce}}
	if ap.Rule != nil {
		p.Options = append(p.Options,
			PermissionOption{OptionID: optSession, Name: locales.AllowForSession(), Kind: AllowAlways},
			PermissionOption{OptionID: optAlways, Name: locales.AllowAlways(), Kind: AllowAlways, Description: locales.RuleScope(ruleText(*ap.Rule))},
		)
	}
	p.Options = append(p.Options, PermissionOption{OptionID: optReject, Name: locales.Deny(), Kind: RejectOnce})
	return p
}

// approvalDiff is what a file change asked about would change.
func approvalDiff(ap proto.Approval) *FileDiff {
	if ap.Tool != "edit_file" && ap.Tool != "write_file" {
		return nil
	}
	var args struct {
		Path    string
		OldText string `json:"old_text"`
		NewText string `json:"new_text"`
		Content *string
	}
	if json.Unmarshal(ap.Args, &args) != nil {
		return nil
	}
	before, after := args.OldText, args.NewText
	if ap.Tool == "write_file" {
		if args.Content == nil {
			return nil
		}
		before, after = "", *args.Content
	}
	return textDiff(args.Path, before, after, 1)
}

// ruleText says what a rule lets run: "以 go test 开头的命令".
func ruleText(r proto.Rule) string {
	var s string
	if r.Prefix != "" {
		s = locales.RuleCommands(r.Prefix)
	} else {
		s = locales.RuleTool(toolVerb(r.Tool))
	}
	if r.Unrestricted {
		s += locales.RuleOutside()
	}
	return s
}

// answer is the answer to the approval id that the option optionID gives.
// command, when not empty, is the command line as the user changed it;
// text is why the user declined.
func answer(id, optionID, command, text string) (proto.ApprovalAnswer, bool) {
	ans := proto.ApprovalAnswer{ApprovalID: id}
	switch optionID {
	case optAllow:
		ans.Allow, ans.Command = true, strings.TrimSpace(command)
	case optSession:
		ans.Allow, ans.Always, ans.Command = true, true, strings.TrimSpace(command)
	case optAlways:
		ans.Allow, ans.Always, ans.Forever, ans.Command = true, true, true, strings.TrimSpace(command)
	case optReject:
		ans.Text = strings.TrimSpace(text)
	default:
		return ans, false
	}
	return ans, true
}

// waitingFor says what a session waiting on the user waits for, for its
// row in the sidebar: "运行命令", "需要你回答".
func waitingFor(aps []proto.Approval) string {
	if len(aps) == 0 {
		return locales.NeedsApproval()
	}
	ap := aps[0]
	if ap.Kind == "question" {
		return locales.NeedsAnswer()
	}
	if k, ok := kinds[ap.Kind]; ok {
		return k()
	}
	return locales.NeedsApproval()
}
