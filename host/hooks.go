package host

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/shqingda/versta/kernel/skills"
	"github.com/shqingda/versta/proto"
)

type hookDoc struct {
	Hooks       map[string][]hookMatcher `json:"hooks"`
	PreToolUse  []hookMatcher            `json:"PreToolUse"`
	PostToolUse []hookMatcher            `json:"PostToolUse"`
	Stop        []hookMatcher            `json:"Stop"`
}

type hookMatcher struct {
	Matcher string        `json:"matcher"`
	Command string        `json:"command"`
	Hooks   []hookCommand `json:"hooks"`
}

type hookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

func (h *Host) hookFiles(cwd string) []string {
	var files []string
	if cwd != "" {
		files = append(files,
			filepath.Join(skills.ProjectDir(cwd), "hooks.json"),
			filepath.Join(cwd, ".claude", "settings.json"),
		)
	}
	if global := h.Skills.GlobalRoot(); global != "" {
		files = append(files, filepath.Join(global, "hooks.json"))
	}
	files = append(files, h.pluginHookFiles(cwd)...)
	return files
}

// HookCommands are the commands configured for an event in cwd, with the
// tools they match.
func (h *Host) HookCommands(cwd, event string) []proto.HookEntry {
	var out []proto.HookEntry
	for _, path := range h.hookFiles(cwd) {
		b, err := os.ReadFile(path)
		if err != nil || len(b) == 0 {
			continue
		}
		var doc hookDoc
		if json.Unmarshal(b, &doc) != nil {
			continue
		}
		var groups []hookMatcher
		switch event {
		case "PreToolUse":
			groups = append(groups, doc.PreToolUse...)
		case "PostToolUse":
			groups = append(groups, doc.PostToolUse...)
		case "Stop":
			groups = append(groups, doc.Stop...)
		}
		if doc.Hooks != nil {
			groups = append(groups, doc.Hooks[event]...)
		}
		for _, g := range groups {
			if cmd := strings.TrimSpace(g.Command); cmd != "" {
				out = append(out, proto.HookEntry{Event: event, Matcher: g.Matcher, Command: cmd, Source: path})
			}
			for _, c := range g.Hooks {
				if (c.Type == "" || c.Type == "command") && strings.TrimSpace(c.Command) != "" {
					out = append(out, proto.HookEntry{Event: event, Matcher: g.Matcher, Command: strings.TrimSpace(c.Command), Source: path})
				}
			}
		}
	}
	return out
}

// ListHooks returns all configured hooks across project, global, Claude settings,
// and enabled plugins, indicating which entries are directly editable.
func (h *Host) ListHooks(ctx context.Context, cwd string) (proto.HooksList, error) {
	var out proto.HooksList
	global := h.Skills.GlobalRoot()
	type sourceFile struct {
		path     string
		project  bool
		editable bool
	}
	var sources []sourceFile
	if cwd != "" {
		sources = append(sources,
			sourceFile{filepath.Join(skills.ProjectDir(cwd), "hooks.json"), true, true},
			sourceFile{filepath.Join(cwd, ".claude", "settings.json"), true, false},
		)
	}
	if global != "" {
		sources = append(sources, sourceFile{filepath.Join(global, "hooks.json"), false, true})
	}
	for _, pf := range h.pluginHookFiles(cwd) {
		sources = append(sources, sourceFile{pf, strings.HasPrefix(pf, cwd), false})
	}

	events := []string{"PreToolUse", "PostToolUse", "Stop"}
	for _, src := range sources {
		b, err := os.ReadFile(src.path)
		if err != nil || len(b) == 0 {
			continue
		}
		var doc hookDoc
		if err := json.Unmarshal(b, &doc); err != nil {
			out.Error = src.path + ": " + err.Error()
			continue
		}
		for _, ev := range events {
			var groups []hookMatcher
			switch ev {
			case "PreToolUse":
				groups = append(groups, doc.PreToolUse...)
			case "PostToolUse":
				groups = append(groups, doc.PostToolUse...)
			case "Stop":
				groups = append(groups, doc.Stop...)
			}
			if doc.Hooks != nil {
				groups = append(groups, doc.Hooks[ev]...)
			}
			for _, g := range groups {
				if cmd := strings.TrimSpace(g.Command); cmd != "" {
					out.Hooks = append(out.Hooks, proto.HookEntry{
						Event:    ev,
						Matcher:  g.Matcher,
						Command:  cmd,
						Project:  src.project,
						Source:   src.path,
						Editable: src.editable,
					})
				}
				for _, h := range g.Hooks {
					if (h.Type == "" || h.Type == "command") && strings.TrimSpace(h.Command) != "" {
						out.Hooks = append(out.Hooks, proto.HookEntry{
							Event:    ev,
							Matcher:  g.Matcher,
							Command:  strings.TrimSpace(h.Command),
							Project:  src.project,
							Source:   src.path,
							Editable: src.editable,
						})
					}
				}
			}
		}
	}
	return out, nil
}

// SaveHooks writes the editable hooks for project (.versta/hooks.json) or
// global (~/.versta/hooks.json) scope and returns the updated hook list.
func (h *Host) SaveHooks(ctx context.Context, s proto.HooksSave) (proto.HooksList, error) {
	var target string
	if s.Project {
		if strings.TrimSpace(s.Cwd) == "" {
			return proto.HooksList{}, proto.Errorf("bad_request", "cwd is required for project hooks")
		}
		target = filepath.Join(skills.ProjectDir(s.Cwd), "hooks.json")
	} else {
		global := h.Skills.GlobalRoot()
		if global == "" {
			return proto.HooksList{}, proto.Errorf("internal", "cannot determine global versta dir")
		}
		target = filepath.Join(global, "hooks.json")
	}

	doc := hookDoc{
		Hooks: make(map[string][]hookMatcher),
	}
	for _, h := range s.Hooks {
		cmd := strings.TrimSpace(h.Command)
		if cmd == "" {
			continue
		}
		ev := h.Event
		if ev != "PreToolUse" && ev != "PostToolUse" && ev != "Stop" {
			return proto.HooksList{}, proto.Errorf("bad_request", "unsupported hook event %q", ev)
		}
		doc.Hooks[ev] = append(doc.Hooks[ev], hookMatcher{
			Matcher: strings.TrimSpace(h.Matcher),
			Hooks:   []hookCommand{{Type: "command", Command: cmd}},
		})
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return proto.HooksList{}, err
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return proto.HooksList{}, err
	}
	if err := os.WriteFile(target, append(b, '\n'), 0o644); err != nil {
		return proto.HooksList{}, err
	}
	return h.ListHooks(ctx, s.Cwd)
}
