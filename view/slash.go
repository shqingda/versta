package view

import (
	"slices"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// The / commands the page carries out itself, by opening part of the UI:
// RunCommand does nothing for them.
var pageCommands = map[string]bool{"changes": true, "find": true, "search": true, "settings": true, "skills": true, "model": true}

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
			SlashCommand{Name: "compact", Description: locales.CompactNow()},
			SlashCommand{Name: "fork", Description: locales.ForkNote()},
		)
	}
	out = append(out, SlashCommand{Name: "btw", Description: locales.SideAskNote(), Args: "…"})
	if idle {
		if seq, files := s.lastChange(); seq != 0 {
			out = append(out, SlashCommand{Name: "undo", Description: locales.UndoAll() + " · " + locales.ChangedFiles(files)})
		}
	}
	if len(c.Entries) > 0 {
		out = append(out, SlashCommand{Name: "retitle", Description: locales.RegenerateTitleNote()})
	}
	out = append(out,
		newSession,
		SlashCommand{Name: "changes", Description: locales.ShowChanges()},
		SlashCommand{Name: "find", Description: locales.FindInSession()},
		SlashCommand{Name: "search", Description: locales.Search()},
		SlashCommand{Name: "settings", Description: locales.Settings()},
		SlashCommand{Name: "skills", Description: locales.SettingsMcp()},
		SlashCommand{Name: "model", Description: locales.DefaultModel()},
	)
	out = slices.DeleteFunc(out, func(cmd SlashCommand) bool {
		need, ok := commandNeeds[cmd.Name]
		return ok && !c.Can(need)
	})
	for i := range out {
		out[i].Page = pageCommands[out[i].Name]
	}
	if c.MCP != nil {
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
				desc = sc + " · " + desc
			}
			out = append(out, SlashCommand{Name: sk.Name, Description: desc, Args: "…"})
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
	case "new":
		return c.NewSession()
	case "init":
		return c.Prompt(locales.InitPrompt())
	case "review":
		return c.Prompt(locales.ReviewPrompt())
	case "undo":
		seq, _ := s.lastChange()
		if seq == 0 {
			return nil, nil
		}
		return c.Revert(seq, "", false)
	case "compact":
		return c.Compact()
	case "fork":
		if c.Current == nil {
			return nil, errNoSession
		}
		return c.Fork(c.Current.ID)
	case "retitle":
		return c.Retitle("")
	case "btw":
		return c.SideAsk(args)
	}
	return nil, nil // a page command
}

// submit sends what the composer holds, as what it means now: an answer
// to the model's question, words declining the step waiting, a /command,
// a !shell command, or a prompt (queued while a turn runs).
func (s *Store) submit(text string) ([]proto.Command, error) {
	c := s.c
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	if len(c.Approvals) > 0 {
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
	return c.Prompt(text)
}

type errorString string

func (e errorString) Error() string { return string(e) }
