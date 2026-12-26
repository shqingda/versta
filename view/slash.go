package view

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// The / commands the page carries out itself, by opening part of the UI:
// RunCommand does nothing for them.
var pageCommands = map[string]bool{"changes": true, "search": true, "settings": true, "skills": true, "model": true}

// commandNeeds is what the kernel must be able to do for a / command.
var commandNeeds = map[string]proto.Capability{"compact": proto.CanCompact, "fork": proto.CanFork, "btw": proto.CanSideAsk,
	"undo": proto.CanRevert, "retitle": proto.CanRetitle}

// commands are the composer's / commands, as they apply to the open
// session now.
func (s *Store) commands() []SlashCommand {
	c := s.c
	newSession := SlashCommand{Name: "new", Description: locales.NewSession()}
	if c.Current == nil {
		return []SlashCommand{newSession}
	}
	idle := !c.Busy
	// What the agent does first, as the design orders them; then what
	// opens part of the app.
	out := []SlashCommand{
		{Name: "review", Description: locales.ReviewNote()},
		{Name: "init", Description: locales.InitNote()},
	}
	if idle && len(c.Entries) > 0 {
		out = append(out,
			SlashCommand{Name: "rewind", Description: locales.Rewind()},
			SlashCommand{Name: "compact", Description: locales.CompactNow()},
			SlashCommand{Name: "fork", Description: locales.ForkNote()},
		)
	}
	out = append(out, SlashCommand{Name: "btw", Description: locales.SideAskNote(), Args: "…"})
	if idle {
		if seq, files := s.lastChange(); seq != 0 {
			out = append(out, SlashCommand{Name: "undo", Description: locales.UndoAll() + locales.ClauseSeparator() + locales.ChangedFiles(files)})
		}
	}
	if len(c.Entries) > 0 {
		out = append(out, SlashCommand{Name: "retitle", Description: locales.RegenerateTitleNote()})
	}
	out = append(out,
		newSession,
		SlashCommand{Name: "plan", Description: locales.PlanMode()},
		SlashCommand{Name: "goal", Description: func() string {
			if locales.Language() == "Language" {
				return "Goal mode: keep working until verified complete"
			}
			return "Goal 模式：持续推进直到目标验收完成"
		}(), Args: "[goal]"},
		SlashCommand{Name: "mode", Description: locales.SettingsPermissions(), Args: "ask|auto|full"},
		SlashCommand{Name: "worktree", Description: locales.Worktree()},
		SlashCommand{Name: "export", Description: locales.ExportMarkdown()},
		SlashCommand{Name: "changes", Description: locales.ShowChanges()},
		SlashCommand{Name: "find", Description: locales.FindInSession()},
		SlashCommand{Name: "search", Description: locales.Search()},
		SlashCommand{Name: "settings", Description: locales.Settings()},
		SlashCommand{Name: "skills", Description: locales.SettingsMcp()},
		SlashCommand{Name: "model", Description: locales.DefaultModel()},
	)
	if levels := s.currentEfforts(); len(levels) > 1 {
		var ids []string
		for _, level := range levels {
			ids = append(ids, or(level.ID, "default"))
		}
		out = append(out, SlashCommand{Name: "effort", Description: locales.ReasoningEffort(), Args: strings.Join(ids, "|")})
	}
	if c.Busy {
		out = append(out, SlashCommand{Name: "stop", Description: locales.Stop()})
	}
	out = slices.DeleteFunc(out, func(cmd SlashCommand) bool {
		if c.Current.Engine != "" && cmd.Name == "skills" {
			return true
		}
		need, ok := commandNeeds[cmd.Name]
		return ok && !c.Can(need)
	})
	for i := range out {
		out[i].Page = pageCommands[out[i].Name]
	}
	if c.MCP != nil && c.Current.Engine == "" {
		seen := make(map[string]bool, len(out))
		for _, cmd := range out {
			seen[cmd.Name] = true
		}
		for _, sk := range c.MCP.Skills {
			if sk.Disabled || sk.Name == "" || seen[sk.Name] {
				continue
			}
			seen[sk.Name] = true
			desc := sk.Description
			sc := scope(sk.Project)
			if desc == "" {
				desc = sc
			} else {
				desc = locales.Labeled(sc, desc)
			}
			out = append(out, SlashCommand{Name: sk.Name, Description: desc, Args: "…"})
		}
		for _, custom := range c.MCP.Commands {
			if custom.Name == "" || seen[custom.Name] {
				continue
			}
			seen[custom.Name] = true
			out = append(out, SlashCommand{Name: custom.Name, Description: or(custom.Description, custom.Name), Args: "…"})
		}
		for _, pr := range c.MCP.Prompts {
			key := pr.Server + ":" + pr.Name
			if pr.Name == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, SlashCommand{Name: key, Description: or(pr.Description, pr.Server), Args: "…"})
		}
	}
	return out
}

// lastChange is the last turn whose changes are not undone, and how many
// files it changed.
func (s *Store) lastChange() (int64, int) {
	turns := s.c.Changes.Turns
	for i := len(turns) - 1; i >= 0; i-- {
		if t := turns[i]; len(t.Files) > 0 && !s.c.Changes.Reverted[t.TurnSeq] {
			return t.TurnSeq, len(t.Files)
		}
	}
	return 0, 0
}

// runCommand carries out the / command name with what followed it.
func (s *Store) runCommand(name, args string) ([]proto.Command, error) {
	c := s.c
	switch name {
	case "rewind":
		return nil, s.showRewind(0)
	case "find":
		s.requestControl("find")
		return s.findMessages(args, false)
	case "new":
		return s.newChat("", nil)
	case "init":
		return c.Prompt(locales.InitPrompt())
	case "review":
		return c.Prompt(reviewPrompt(c.Current))
	case "undo":
		seq, _ := s.lastChange()
		if seq == 0 {
			return nil, nil
		}
		return c.Revert(seq, "", false)
	case "compact":
		return c.Compact(args)
	case "fork":
		if c.Current == nil {
			return nil, errNoSession
		}
		return c.Fork(c.Current.ID)
	case "retitle":
		return c.Retitle("")
	case "btw":
		return c.SideAsk(args)
	case "stop":
		if c.Current == nil {
			return nil, errNoSession
		}
		return c.Cancel()
	case "plan":
		if c.Current == nil {
			return nil, errNoSession
		}
		agent := proto.AgentPlan
		if c.Current.Agent == proto.AgentPlan && strings.TrimSpace(args) == "" {
			agent = ""
		}
		cmds, err := c.Update(proto.SessionUpdate{Agent: &agent})
		if err != nil || strings.TrimSpace(args) == "" {
			return cmds, err
		}
		more, err := c.Prompt(strings.TrimSpace(args))
		return append(cmds, more...), err
	case "goal":
		if c.Current == nil {
			return nil, errNoSession
		}
		agent := proto.AgentGoal
		if c.Current.Agent == proto.AgentGoal && strings.TrimSpace(args) == "" {
			agent = ""
		}
		cmds, err := c.Update(proto.SessionUpdate{Agent: &agent})
		if err != nil || strings.TrimSpace(args) == "" {
			return cmds, err
		}
		more, err := c.Prompt(strings.TrimSpace(args))
		return append(cmds, more...), err
	case "effort":
		if c.Current == nil {
			return nil, errNoSession
		}
		eff := strings.ToLower(strings.TrimSpace(args))
		for _, level := range s.currentEfforts() {
			if strings.EqualFold(eff, or(level.ID, "default")) {
				return c.Update(proto.SessionUpdate{Effort: &level.ID})
			}
		}
		if len(s.currentEfforts()) > 1 {
			s.pal = palette{open: true, list: "effort"}
		}
		return nil, nil
	case "mode":
		if c.Current == nil {
			return nil, errNoSession
		}
		m := strings.ToLower(strings.TrimSpace(args))
		if m != "ask" && m != "auto" && m != "full" {
			m = "auto"
		}
		return c.Update(proto.SessionUpdate{Mode: &m})
	case "worktree":
		if c.Current == nil {
			return nil, errNoSession
		}
		on := true
		return c.Update(proto.SessionUpdate{Worktree: &on})
	case "export":
		s.requestControl("export_md")
		return nil, nil
	}
	if c.MCP != nil {
		for _, k := range c.MCP.Skills {
			if k.Name == name && !k.Disabled {
				return c.Prompt(strings.TrimSpace(locales.FollowSkill(name, filepath.Join(k.Dir, "SKILL.md")) + "\n" + args))
			}
		}
		for _, custom := range c.MCP.Commands {
			if custom.Name == name {
				return c.Prompt(expandCommandArgs(custom.Body, args))
			}
		}
		for _, pr := range c.MCP.Prompts {
			if pr.Server+":"+pr.Name == name {
				body := pr.Description
				if body == "" {
					body = "Use MCP prompt " + name
				}
				return c.Prompt(expandCommandArgs(body, args))
			}
		}
	}
	return nil, nil // a page command
}

// expandCommandArgs substitutes $ARGUMENTS and positional $1..$9 in a custom
// command body, or appends args when no placeholders appear.
func expandCommandArgs(body, args string) string {
	body = strings.TrimSpace(body)
	args = strings.TrimSpace(args)
	if args == "" {
		return body
	}
	expanded := body
	used := false
	if strings.Contains(expanded, "$ARGUMENTS") {
		expanded = strings.ReplaceAll(expanded, "$ARGUMENTS", args)
		used = true
	}
	fields := strings.Fields(args)
	for i := len(fields); i >= 1; i-- {
		ph := "$" + string(rune('0'+i))
		if i <= 9 && strings.Contains(expanded, ph) {
			expanded = strings.ReplaceAll(expanded, ph, fields[i-1])
			used = true
		}
	}
	if !used {
		return strings.TrimSpace(expanded + "\n\n" + args)
	}
	return strings.TrimSpace(expanded)
}

// enterSteers is Return, while a turn runs, sending into the turn.
func (s *Store) enterSteers() bool {
	return s.c.Settings != nil && s.c.Settings.EnterSteers && s.c.Can(proto.CanSteer)
}

// submit sends what the composer holds, as what it means now: an answer
// to the model's question, words declining the step waiting, a /command,
// a !shell command, or a prompt (while a turn runs queued, or sent into it,
// as the user set). Only a prompt takes the attached images along.
//
// Words answer the request waiting only when the user meant them to: answers
// is its ID then. Words begun before it came up are an ordinary message.
func (s *Store) submit(text, answers string) ([]proto.Command, error) {
	c := s.c
	text = strings.TrimSpace(text)
	if text == "" && len(c.DraftImages) == 0 {
		return nil, nil
	}
	if text != "" && len(c.Approvals) > 0 && c.Approvals[0].ID == answers {
		ap := c.Approvals[0]
		if ap.Kind == "question" {
			return c.Reply(ap.ID, text)
		}
		return c.Respond(proto.ApprovalAnswer{ApprovalID: ap.ID, Text: text})
	}
	if rest, ok := strings.CutPrefix(text, "/"); ok {
		name, args, _ := strings.Cut(rest, " ")
		for _, cmd := range s.commands() {
			if cmd.Name == name {
				return s.runCommand(name, strings.TrimSpace(args))
			}
		}
	}
	if cmd, ok := strings.CutPrefix(text, "!"); ok && c.Can(proto.CanShell) {
		if c.Busy {
			return nil, errorString(locales.ShellWhileBusy())
		}
		return c.Shell(strings.TrimSpace(cmd))
	}
	if c.Phase != client.Ready {
		return nil, client.ErrNotReady
	}
	return s.sendPrompt(text, s.enterSteers())
}

// sendPrompt sends a prompt with what is attached: into the running turn, or for
// a turn of its own.
func (s *Store) sendPrompt(text string, steer bool) ([]proto.Command, error) {
	images := s.c.DraftImages
	prompt := s.c.Prompt
	if steer && s.c.Busy {
		prompt = s.c.Steer
	}
	cmds, err := prompt(text, images...)
	if err == nil && len(images) > 0 {
		target := s.c.Current
		s.c.OnResult(cmds[0].ID, func(e error) {
			if e == nil && s.c.Current == target {
				s.c.DraftImages = nil
			}
		})
	}
	return cmds, err
}

type errorString string

func (e errorString) Error() string { return string(e) }

// reviewPrompt is what reviews the uncommitted changes: Codex runs its own
// review for "/review" (review/start); every other agent is asked in words.
func reviewPrompt(x *proto.Session) string {
	if x != nil && x.Engine == "codex" {
		return "/review"
	}
	return locales.ReviewPrompt()
}
