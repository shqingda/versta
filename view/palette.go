package view

import (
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
	Mode  string       `json:"mode,omitempty"`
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
}

// palette is ⌘K's state in the store.
type palette struct {
	files []string
	open  bool
	query string
	list  string // "models" or "modes" when listing those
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

func ogmaSession(s *Store) bool { return hasSession(s) && s.c.Current.Engine == "" }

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
	{id: "new", aliases: "chat 新建对话", icon: "new", shortcut: "⌘N", name: locales.Messages.NewSession, run: func(s *Store) ([]proto.Command, error) { return s.newChat("", "") }},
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
		for _, e := range efforts {
			if e.name.matches(q, e.id) {
				v.Rows = append(v.Rows, PaletteRow{ID: "effort:" + e.id, Title: e.name.text(), Icon: "cpu", Section: locales.ReasoningEffort()})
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
			for _, m := range cv.Models {
				if !strings.Contains(strings.ToLower(m.Name+" "+m.ID), q) {
					continue
				}
				r := PaletteRow{ID: "m:" + m.ID, Section: locales.PaletteModels(), Icon: "cpu", Title: m.Name}
				if m.ID == cv.ModelID {
					r.Right = "✓"
				}
				v.Rows = append(v.Rows, r)
			}
		}
		return v
	}
	now := s.now()
	match := func(texts ...string) bool {
		if q == "" {
			return true
		}
		for _, t := range texts {
			if strings.Contains(strings.ToLower(t), q) {
				return true
			}
		}
		return false
	}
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
	for _, x := range c.Sessions {
		titles[x.ID] = sessionTitle(x)
		if x.Empty || n >= maxPaletteSessions || x.Archived && !s.showArchived || q == "" && isCurrent(x.ID) || !match(sessionTitle(x), names[projectDir(x)]) {
			continue
		}
		detail, icon := names[projectDir(x)], "session"
		if x.Archived {
			detail, icon = locales.Archived()+" · "+detail, "archive"
		}
		v.Rows = append(v.Rows, PaletteRow{ID: "s:" + x.ID, Section: locales.PaletteSessions(), Icon: icon, Title: sessionTitle(x), Detail: detail, Right: ago(now, x.Updated)})
		n++
	}
	if q != "" && c.HitsFor == strings.TrimSpace(s.pal.query) {
		for i, h := range c.Hits {
			if i >= maxPaletteSessions {
				break
			}
			v.Rows = append(v.Rows, PaletteRow{ID: "hit:" + strconv.FormatInt(h.Seq, 10) + ":" + h.SessionID, Section: locales.PaletteMessages(), Icon: "message", Title: strings.TrimSpace(h.Snippet), Detail: titles[h.SessionID], Right: ago(now, h.At)})
		}
	}
	for _, cmd := range paletteCommands {
		if !cmd.name.matches(q, cmd.id+" "+cmd.aliases) || cmd.when != nil && !cmd.when(s) {
			continue
		}
		if k := commandKeys[cmd.id]; k != "" {
			cmd.shortcut = k
		}
		v.Rows = append(v.Rows, PaletteRow{ID: "c:" + cmd.id, Section: locales.PaletteCommands(), Icon: cmd.icon, Title: cmd.name.text(), Right: cmd.shortcut})
	}
	return v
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
		for _, e := range efforts {
			if e.id == effort && hasSession(s) {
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
