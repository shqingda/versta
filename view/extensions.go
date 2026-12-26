package view

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// AgentRow is an agent: one that leads a session, or a subagent that takes
// tasks and @name in a message.
type AgentRow struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// Kind is "主代理", "子代理" or both; Scope where it comes from.
	Kind  string `json:"kind"`
	Scope string `json:"scope"`
	Model string `json:"model,omitempty"`
	// Source is the file that defines it, "" for a built-in one.
	Source string `json:"source,omitempty"`
}

// HookRow is a command run on an agent's event. ID names it for SaveHook
// and RemoveHook; only Editable ones have one.
type HookRow struct {
	ID       string `json:"id,omitempty"`
	Event    string `json:"event"`
	Matcher  string `json:"matcher,omitempty"`
	Command  string `json:"command"`
	Scope    string `json:"scope"`
	Project  bool   `json:"project,omitempty"`
	Editable bool   `json:"editable,omitempty"`
	// Untrusted is a project's hook that runs once the user allows it.
	Untrusted bool `json:"untrusted,omitempty"`
}

// PluginRow is an installed plugin; Detail is what it bundles.
type PluginRow struct {
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
	Detail      string `json:"detail,omitempty"`
	Scope       string `json:"scope"`
	Enabled     bool   `json:"enabled"`
}

// HookEvents are the events a hook can run on.
var hookEvents = []string{"PreToolUse", "PostToolUse", "Stop"}

// extensions fills the agents, hooks and plugins of v.
func (s *Store) extensions(v *SettingsView) {
	c := s.c
	v.Agents, v.Hooks, v.Plugins = []AgentRow{}, []HookRow{}, []PluginRow{}
	for _, e := range hookEvents {
		v.HookEvents = append(v.HookEvents, Option{e, e})
	}
	if c.MCP != nil {
		for _, a := range c.MCP.Agents {
			if a.Hidden {
				continue
			}
			r := AgentRow{Name: a.Name, Description: a.Description, Model: a.Model, Source: a.Source}
			switch a.Mode {
			case "primary":
				r.Kind = locales.AgentPrimary()
			case "subagent":
				r.Kind = locales.AgentSub()
			default:
				r.Kind = locales.AgentPrimary() + locales.ListSeparator() + locales.AgentSub()
			}
			r.Scope = agentScope(a, s.cwd())
			v.Agents = append(v.Agents, r)
		}
	}
	if c.Hooks != nil {
		v.HooksError = c.Hooks.Error
		n := map[bool]int{}
		for _, h := range c.Hooks.Hooks {
			r := HookRow{Event: h.Event, Matcher: h.Matcher, Command: h.Command, Scope: scope(h.Project), Project: h.Project, Editable: h.Editable, Untrusted: h.Untrusted}
			if h.Editable {
				r.ID = hookID(h.Project, n[h.Project])
				n[h.Project]++
			} else if h.Source != "" {
				r.Scope = filepath.Base(h.Source)
			}
			v.Hooks = append(v.Hooks, r)
		}
	}
	if c.Plugins != nil {
		v.PluginsError = c.Plugins.Error
		for _, p := range c.Plugins.Plugins {
			var parts []string
			if p.Skills > 0 {
				parts = append(parts, locales.PluginSkills(p.Skills))
			}
			if p.Hooks > 0 {
				parts = append(parts, locales.PluginHooks(p.Hooks))
			}
			if len(p.MCPServers) > 0 {
				parts = append(parts, "MCP: "+strings.Join(p.MCPServers, ", "))
			}
			v.Plugins = append(v.Plugins, PluginRow{Name: p.Name, Version: p.Version, Description: p.Description,
				Detail: strings.Join(parts, locales.ClauseSeparator()), Scope: scope(p.Project), Enabled: p.Enabled})
		}
	}
}

// cwd is the folder the settings' project scope is of, as the client
// reads extensions for.
func (s *Store) cwd() string {
	if s.c.MCPFor != "" {
		return s.c.MCPFor
	}
	if c := s.c.Current; c != nil {
		return c.Cwd
	}
	return s.c.Cwd
}

// agentScope says where an agent comes from: built in, a plugin, the
// project or the user.
func agentScope(a proto.AgentInfo, roots ...string) string {
	switch {
	case a.BuiltIn || a.Source == "":
		return locales.ScopeBuiltIn()
	case strings.Contains(a.Source, "/plugins/"):
		return locales.ScopePlugin()
	}
	for _, r := range roots {
		if r != "" && strings.HasPrefix(a.Source, r+string(filepath.Separator)) {
			return locales.ScopeProject()
		}
	}
	return locales.ScopeGlobal()
}

func hookID(project bool, i int) string {
	if project {
		return "p" + strconv.Itoa(i)
	}
	return "g" + strconv.Itoa(i)
}

// editableHooks are the hooks of one scope the user wrote, in their order.
func (s *Store) editableHooks(project bool) []proto.HookEntry {
	var out []proto.HookEntry
	if s.c.Hooks != nil {
		for _, h := range s.c.Hooks.Hooks {
			if h.Editable && h.Project == project {
				out = append(out, h)
			}
		}
	}
	return out
}

// saveHook adds a hook (id "") or changes the one id names; command ""
// removes it.
func (s *Store) saveHook(id, event, matcher, command string, project bool) ([]proto.Command, error) {
	command = strings.TrimSpace(command)
	h := proto.HookEntry{Event: event, Matcher: strings.TrimSpace(matcher), Command: command, Project: project, Editable: true}
	if id == "" {
		if command == "" || !validHookEvent(event) {
			return nil, errors.New("a hook needs an event and a command")
		}
		return s.c.SaveHooks(project, append(s.editableHooks(project), h))
	}
	if len(id) < 2 {
		return nil, errNoRequest
	}
	project = id[0] == 'p'
	i, err := strconv.Atoi(id[1:])
	hooks := s.editableHooks(project)
	if err != nil || i < 0 || i >= len(hooks) {
		return nil, errNoRequest
	}
	if command == "" {
		hooks = append(hooks[:i], hooks[i+1:]...)
	} else {
		if !validHookEvent(event) {
			return nil, errors.New("unknown hook event " + event)
		}
		h.Project = project
		hooks[i] = h
	}
	return s.c.SaveHooks(project, hooks)
}

func validHookEvent(e string) bool {
	for _, x := range hookEvents {
		if x == e {
			return true
		}
	}
	return false
}

// addMCP adds a server from what the user wrote: an http(s) address, or a
// command and its arguments split at spaces.
func (s *Store) addMCP(name, target string, project bool) ([]proto.Command, error) {
	name, target = strings.TrimSpace(name), strings.TrimSpace(target)
	if name == "" || target == "" {
		return nil, errors.New("a server needs a name and a command or address")
	}
	q := proto.MCPSave{Name: name, Project: project}
	if strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "http://") {
		q.URL = target
	} else {
		f := strings.Fields(target)
		q.Command, q.Args = f[0], f[1:]
	}
	return s.c.SaveMCP(q)
}
