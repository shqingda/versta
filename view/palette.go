package view

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// maxPaletteSessions bounds the sessions and messages the palette lists.
const maxPaletteSessions = 8

// PaletteView is ⌘K: sessions, messages and commands for what is typed,
// nil when it is shut.
type PaletteView struct {
	// Mode is "" for everything, "models" or "modes" for the models or
	// permission modes to switch to.
	Mode string `json:"mode,omitempty"`
	// Agent is the one whose providers mode "agent-providers" lists.
	Agent string       `json:"agent,omitempty"`
	Query string       `json:"query"`
	Rows  []PaletteRow `json:"rows"`
}

// PaletteRow is a line of the palette. Section heads the rows that follow
// it when it changes: "会话", "消息", "命令".
type PaletteRow struct {
	// ID is what RunPalette takes: "s:<session>", "c:<command>" or
	// "m:<model>" or "p:<permission mode>".
	ID      string `json:"id"`
	Section string `json:"section"`
	// Icon names the row's icon for the page: "next", "session",
	// "message", or a command's ("new", "panel", "shield", "fork",
	// "sparkles", "archive", "folder", "cpu", "terminal").
	Icon   string `json:"icon"`
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
	// Right is a time or a shortcut.
	Right string `json:"right,omitempty"`
	// More says that it leads to another list.
	More bool `json:"more,omitempty"`
}

// palette is ⌘K's state in the store.
type palette struct {
	files []string
	open  bool
	query string
	list  string // "models" or "modes" when listing those
	agent string // whose providers list "agent-providers" shows
}

// paletteCommand is a command of the palette. A nil run is one the page
// carries out ("folder" asks for a folder).
type paletteCommand struct {
	id, shortcut string
	// icon names the row's icon for the page.
	icon    string
	aliases string
	name    label
	when    func(s *Store) bool
	run     func(s *Store) ([]proto.Command, error)
}

func hasSession(s *Store) bool { return s.c.Current != nil }

// withEntries asks for a session with something in it, and a kernel that
// can do x.
func withEntries(x proto.Capability) func(*Store) bool {
	return func(s *Store) bool { return s.c.Current != nil && len(s.c.Entries) > 0 && s.c.Can(x) }
}

type permissionMode struct {
	id        string
	name, sub label
}

// permissionModes are what "切换权限模式…" lists.
var permissionModes = []permissionMode{
	{"ask", locales.Messages.ModeAsk, locales.Messages.ModeAskSub},
	{"auto", locales.Messages.ModeAuto, locales.Messages.ModeAutoSub},
	{"full", locales.Messages.ModeFull, locales.Messages.ModeFullSub},
}

func sidebarCommand(id, style string, name label) paletteCommand {
	return paletteCommand{id: id, icon: "panel", name: name,
		when: func(s *Store) bool {
			return s.c.Settings != nil && (s.c.Settings.Sidebar == "flush") != (style == "flush")
		},
		run: func(s *Store) ([]proto.Command, error) { return s.updateSettings(SettingsPatch{Sidebar: &style}) },
	}
}

var paletteCommands = append([]paletteCommand{
	{id: "new", aliases: "chat 新建对话", icon: "new", shortcut: "⌘N", name: locales.Messages.NewSession, run: func(s *Store) ([]proto.Command, error) { return s.newChat("", nil) }},
	{id: "agent", aliases: "switch agent engine 切换代理", icon: "cpu", name: locales.Messages.SwitchAgent,
		when: func(s *Store) bool {
			opts := s.agentOptions()
			return len(opts) > 1 || len(opts) == 1 && len(opts[0].Providers) > 1
		},
		run: func(s *Store) ([]proto.Command, error) {
			s.pal = palette{open: true, list: "agents"}
			return s.loadAgents(), nil
		},
	},
	{id: "model", aliases: "models 模型", icon: "cpu", name: locales.Messages.SwitchModel, when: hasSession, run: func(s *Store) ([]proto.Command, error) {
		s.pal = palette{open: true, list: "models"}
		return nil, nil
	}},
	{id: "provider", aliases: "account providers 账号 切换", icon: "cpu", name: locales.Messages.SwitchAccount,
		when: func(s *Store) bool { return len(s.c.Accounts) > 1 && (s.c.Current == nil || s.c.Current.Engine == "") },
		run: func(s *Store) ([]proto.Command, error) {
			s.pal = palette{open: true, list: "providers"}
			return nil, nil
		},
	},
	{id: "terminal", aliases: "shell zsh console 控制台", icon: "terminal", name: locales.Messages.OpenTerminalPanel, when: hasSession, run: func(s *Store) ([]proto.Command, error) { return s.showTab(TabTerminal) }},
	{id: "inspector", aliases: "panel 面板", icon: "panel", shortcut: "⇧⌘B", name: locales.Messages.ToggleInspector, when: hasSession, run: func(s *Store) ([]proto.Command, error) {
		return s.showInspector(!s.insp.open, s.insp.scope)
	}},
	{id: "mode", aliases: "permissions 授权", icon: "shield", name: locales.Messages.SwitchPermissionModeMenu, when: hasSession, run: func(s *Store) ([]proto.Command, error) {
		s.pal = palette{open: true, list: "modes"}
		return nil, nil
	}},
	{id: "fork", icon: "fork", name: locales.Messages.ForkSession, when: withEntries(proto.CanFork), run: func(s *Store) ([]proto.Command, error) { return s.c.Fork(s.c.Current.ID) }},
	{id: "retitle", icon: "sparkles", name: locales.Messages.RegenerateTitle, when: withEntries(proto.CanRetitle), run: func(s *Store) ([]proto.Command, error) { return s.c.Retitle("") }},
	{id: "archived", icon: "archive", name: locales.Messages.ShowArchived, run: func(s *Store) ([]proto.Command, error) {
		s.showArchived = !s.showArchived
		return nil, nil
	}},
	sidebarCommand("flush", "flush", locales.Messages.MakeSidebarFlush),
	sidebarCommand("float", "", locales.Messages.FloatSidebar),
	{id: "folder", icon: "folder", name: locales.Messages.AddProject},
}, extraCommands()...)

// paletteView lists what matches the query: with none, the next session
// waiting on the user and the latest sessions; then sessions by title and
// project, messages by content, and commands by name.
var commandKeys = map[string]string{
	"findfile": "⌘P", "folder": "⌘O", "model": "⇧⌘M", "files": "⇧⌘E",
	"changes": "⇧⌘D", "effort": "⇧⌘L", "browser": "⌥⌘B",
	"maximize-inspector": "⇧⌘↩", "new-terminal": "⌃⇧`", "terminal": "⌃`",
	"usage": "⌘U", "btw": "⌘;", "archive": "⇧⌘A", "unread": "⇧⌘U", "next": "⌘J", "stop": "⌘.",
}

func (s *Store) paletteView() *PaletteView {
	if !s.pal.open {
		return nil
	}
	c := s.c
	q := strings.ToLower(strings.TrimSpace(s.pal.query))
	v := &PaletteView{Query: s.pal.query, Rows: []PaletteRow{}}
	if s.pal.list == "effort" {
		v.Mode = "effort"
		for _, e := range s.currentEfforts() {
			if matchesEffort(e, q) {
				v.Rows = append(v.Rows, PaletteRow{ID: "effort:" + e.ID, Title: e.Name, Icon: "cpu", Section: locales.ReasoningEffort()})
			}
		}
		return v
	}
	if s.pal.list == "findfile" {
		v.Mode = "findfile"
		for _, path := range s.pal.files {
			v.Rows = append(v.Rows, PaletteRow{ID: "file:" + path, Title: path, Section: locales.Files(), Icon: "file"})
		}
		return v
	}
	if s.pal.list == "modes" {
		v.Mode = "modes"
		for _, m := range permissionModes {
			if !m.name.matches(q, m.id) && !m.sub.matches(q, "") {
				continue
			}
			r := PaletteRow{ID: "p:" + m.id, Section: locales.SwitchPermissionMode(), Icon: "shield", Title: m.name.text(), Detail: m.sub.text()}
			if c.Current != nil && c.Current.Mode == m.id {
				r.Right = "✓"
			}
			v.Rows = append(v.Rows, r)
		}
		return v
	}
	if s.pal.list == "agents" || s.pal.list == "agent-providers" {
		s.paletteAgents(v, q)
		return v
	}
	if s.pal.list == "providers" {
		v.Mode = "providers"
		activeID := s.account()
		if c.Current != nil && c.Current.Account != "" {
			activeID = c.Current.Account
		}
		for _, a := range c.Accounts {
			name := or(a.Name, a.ID)
			if !strings.Contains(strings.ToLower(name+" "+a.ID+" "+a.Provider), q) {
				continue
			}
			r := PaletteRow{ID: "a:" + a.ID, Section: locales.SwitchAccount(), Icon: "cpu", Title: name}
			if a.ID == activeID {
				r.Right = "✓"
			}
			v.Rows = append(v.Rows, r)
		}
		return v
	}
	if s.pal.list == "models" {
		v.Mode = "models"
		if c.Current != nil {
			var cv CurrentView
			s.pickers(&cv, *c.Current)
			var found []ranked
			for _, m := range cv.Models {
				r := PaletteRow{ID: "m:" + m.ID, Section: locales.PaletteModels(), Icon: "cpu", Title: m.Name}
				if m.ID == cv.ModelID {
					r.Right = "✓"
				}
				found = append(found, ranked{r, rankNames(q, []string{m.Name}, m.ID)})
			}
			v.Rows = append(v.Rows, bestRows(found, math.MaxInt)...)
		}
		return v
	}
	now := s.now()
	isCurrent := func(id string) bool { return c.Current != nil && c.Current.ID == id }
	n := 0
	if q == "" {
		for _, x := range c.Sessions {
			if s.mark(x) == "wait" && !isCurrent(x.ID) {
				v.Rows = append(v.Rows, PaletteRow{ID: "s:" + x.ID, Section: locales.PaletteSessions(), Icon: "next", Title: locales.NextWaiting(), Detail: sessionTitle(x), Right: "↩"})
				n++
				break
			}
		}
	}
	titles := make(map[string]string, len(c.Sessions))
	names := s.projectNames()
	var found []ranked
	for _, x := range c.Sessions {
		titles[x.ID] = sessionTitle(x)
		if x.Empty || x.Archived && !s.showArchived || q == "" && isCurrent(x.ID) {
			continue
		}
		detail, icon := names[projectDir(x)], "session"
		if x.Archived {
			detail, icon = locales.Archived()+locales.ClauseSeparator()+detail, "archive"
		}
		found = append(found, ranked{
			PaletteRow{ID: "s:" + x.ID, Section: locales.PaletteSessions(), Icon: icon, Title: sessionTitle(x), Detail: detail, Right: ago(now, x.Updated)},
			rankNames(q, []string{sessionTitle(x)}, names[projectDir(x)]),
		})
	}
	v.Rows = append(v.Rows, bestRows(found, maxPaletteSessions-n)...)
	if q != "" && c.HitsFor == strings.TrimSpace(s.pal.query) {
		for i, h := range c.Hits {
			if i >= maxPaletteSessions {
				break
			}
			v.Rows = append(v.Rows, PaletteRow{ID: "hit:" + strconv.FormatInt(h.Seq, 10) + ":" + h.SessionID, Section: locales.PaletteMessages(), Icon: "message", Title: strings.TrimSpace(h.Snippet), Detail: titles[h.SessionID], Right: ago(now, h.At)})
		}
	}
	var commands []ranked
	for _, cmd := range paletteCommands {
		if cmd.when != nil && !cmd.when(s) {
			continue
		}
		if k := commandKeys[cmd.id]; k != "" {
			cmd.shortcut = k
		}
		commands = append(commands, ranked{
			PaletteRow{ID: "c:" + cmd.id, Section: locales.PaletteCommands(), Icon: cmd.icon, Title: cmd.name.text(), Right: cmd.shortcut},
			cmd.name.rank(q, cmd.id+" "+cmd.aliases),
		})
	}
	v.Rows = append(v.Rows, bestRows(commands, math.MaxInt)...)
	return v
}

// paletteAgents lists the agents, or the providers of one. What is typed
// finds the providers of them all: "kimi" gives Pi's and OpenCode's.
func (s *Store) paletteAgents(v *PaletteView, q string) {
	engine, provider := "-", ""
	if cur := s.c.Current; cur != nil {
		var cv CurrentView
		s.pickers(&cv, *cur)
		engine, provider = cur.Engine, cv.Provider
	}
	within := s.pal.list == "agent-providers"
	v.Mode = s.pal.list
	providers := func(a AgentOption, prefix string) {
		for _, p := range a.Providers {
			if !strings.Contains(strings.ToLower(prefix+p.Name+" "+p.ID), q) {
				continue
			}
			r := PaletteRow{ID: "agent:" + a.ID + "|" + p.ID, Section: locales.SwitchAgent(), Icon: "cpu", Title: p.Name}
			if !within {
				r.Title, r.Detail = a.Name, p.Name
			}
			if a.ID == engine && p.ID == provider {
				r.Right = "✓"
			}
			v.Rows = append(v.Rows, r)
		}
	}
	for _, a := range s.agentOptions() {
		if within {
			if a.ID == s.pal.agent {
				v.Agent = a.Name
				providers(a, "")
			}
			continue
		}
		if strings.Contains(strings.ToLower(a.Name+" "+a.ID), q) {
			r := PaletteRow{ID: "agent:" + a.ID, Section: locales.SwitchAgent(), Icon: "cpu", Title: a.Name}
			switch {
			case a.SignIn:
				r.Right = locales.SignInAgent()
				if a.ID == "" {
					r.Right = locales.AddAccount()
				}
			case len(a.Providers) > 0:
				r.ID, r.More = "agent-providers:"+a.ID, true
				if a.ID == engine {
					for _, p := range a.Providers {
						if p.ID == provider {
							r.Right = p.Name
						}
					}
				}
			case a.ID == engine:
				r.Right = "✓"
			}
			v.Rows = append(v.Rows, r)
		}
		if q != "" {
			providers(a, a.Name+" ")
		}
	}
}

// runPalette carries out the palette's row id and shuts it.
func (s *Store) runPalette(id string) ([]proto.Command, error) {
	s.pal = palette{}
	if path, ok := strings.CutPrefix(id, "file:"); ok {
		if err := s.pickFile(path); err != nil {
			return nil, err
		}
		s.page = PageSession
		return s.showTab(TabFiles)
	}
	if effort, ok := strings.CutPrefix(id, "effort:"); ok {
		for _, e := range s.currentEfforts() {
			if e.ID == effort && hasSession(s) {
				return s.c.Update(proto.SessionUpdate{Effort: &effort})
			}
		}
		return nil, errNoRequest
	}
	if mode, ok := strings.CutPrefix(id, "p:"); ok {
		if s.c.Current == nil {
			return nil, client.ErrNotReady
		}
		return s.c.Update(proto.SessionUpdate{Mode: &mode})
	}
	if engine, ok := strings.CutPrefix(id, "agent-providers:"); ok {
		s.pal = palette{open: true, list: "agent-providers", agent: engine}
		return nil, nil
	}
	if pick, ok := strings.CutPrefix(id, "agent:"); ok {
		engine, provider, _ := strings.Cut(pick, "|")
		if !slices.ContainsFunc(s.engineOptions(), func(o Option) bool { return o.ID == engine }) {
			return nil, errNoRequest
		}
		return s.switchAgent(engine, provider)
	}
	if accID, ok := strings.CutPrefix(id, "a:"); ok {
		return s.switchAccount(accID)
	}
	if model, ok := strings.CutPrefix(id, "m:"); ok {
		if s.c.Current == nil {
			return nil, client.ErrNotReady
		}
		return s.c.Update(proto.SessionUpdate{Model: &model})
	}
	if hit, ok := strings.CutPrefix(id, "hit:"); ok {
		raw, sid, _ := strings.Cut(hit, ":")
		seq, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return nil, errNoRequest
		}
		return s.jumpTo(sid, seq)
	}
	if sid, ok := strings.CutPrefix(id, "s:"); ok {
		s.page = PageSession
		return s.c.Open(sid)
	}
	name, _ := strings.CutPrefix(id, "c:")
	for _, cmd := range paletteCommands {
		if cmd.id != name || cmd.run == nil {
			continue
		}
		if cmd.when != nil && !cmd.when(s) {
			return nil, client.ErrNotReady
		}
		return cmd.run(s)
	}
	return nil, nil
}
