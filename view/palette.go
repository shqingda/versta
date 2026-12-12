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
	open  bool
	query string
	list  string // "models" or "modes" when listing those
}

// paletteCommand is a command of the palette. A nil run is one the page
// carries out ("folder" asks for a folder).
type paletteCommand struct {
	id, shortcut string
	// icon names the row's icon for the page.
	icon string
	name func() string
	when func(s *Store) bool
	run  func(s *Store) ([]proto.Command, error)
}

func hasSession(s *Store) bool { return s.c.Current != nil }

// withEntries asks for a session with something in it, and a kernel that
// can do x.
func withEntries(x proto.Capability) func(*Store) bool {
	return func(s *Store) bool { return s.c.Current != nil && len(s.c.Entries) > 0 && s.c.Can(x) }
}

// permissionModes are what "切换权限模式…" lists.
var permissionModes = []struct {
	id        string
	name, sub func() string
}{
	{"ask", locales.ModeAsk, locales.ModeAskSub},
	{"auto", locales.ModeAuto, locales.ModeAutoSub},
	{"full", locales.ModeFull, locales.ModeFullSub},
}

func sidebarCommand(id, style string, name func() string) paletteCommand {
	return paletteCommand{id: id, icon: "panel", name: name,
		when: func(s *Store) bool {
			return s.c.Settings != nil && (s.c.Settings.Sidebar == "flush") != (style == "flush")
		},
		run: func(s *Store) ([]proto.Command, error) { return s.updateSettings(SettingsPatch{Sidebar: &style}) },
	}
}

var paletteCommands = []paletteCommand{
	{id: "new", icon: "new", shortcut: "⌘N", name: locales.NewSession, run: func(s *Store) ([]proto.Command, error) { return s.c.NewSession() }},
	{id: "model", icon: "cpu", name: locales.SwitchModel, when: hasSession, run: func(s *Store) ([]proto.Command, error) {
		s.pal = palette{open: true, list: "models"}
		return nil, nil
	}},
	{id: "terminal", icon: "terminal", name: locales.OpenTerminalPanel, when: hasSession, run: func(s *Store) ([]proto.Command, error) { return s.showTab(TabTerminal) }},
	{id: "inspector", icon: "panel", shortcut: "⌥⌘I", name: locales.ToggleInspector, when: hasSession, run: func(s *Store) ([]proto.Command, error) {
		return s.showInspector(!s.insp.open, s.insp.scope)
	}},
	{id: "mode", icon: "shield", name: locales.SwitchPermissionModeMenu, when: hasSession, run: func(s *Store) ([]proto.Command, error) {
		s.pal = palette{open: true, list: "modes"}
		return nil, nil
	}},
	{id: "fork", icon: "fork", name: locales.ForkSession, when: withEntries(proto.CanFork), run: func(s *Store) ([]proto.Command, error) { return s.c.Fork(s.c.Current.ID) }},
	{id: "retitle", icon: "sparkles", name: locales.RegenerateTitle, when: withEntries(proto.CanRetitle), run: func(s *Store) ([]proto.Command, error) { return s.c.Retitle("") }},
	{id: "archived", icon: "archive", name: locales.ShowArchived, run: func(s *Store) ([]proto.Command, error) {
		s.showArchived = !s.showArchived
		return nil, nil
	}},
	sidebarCommand("flush", "flush", locales.MakeSidebarFlush),
	sidebarCommand("float", "", locales.FloatSidebar),
	{id: "folder", icon: "folder", name: locales.AddProject},
}

// paletteView lists what matches the query: with none, the next session
// waiting on the user and the latest sessions; then sessions by title and
// project, messages by content, and commands by name.
func (s *Store) paletteView() *PaletteView {
	if !s.pal.open {
		return nil
	}
	c := s.c
	q := strings.ToLower(strings.TrimSpace(s.pal.query))
	v := &PaletteView{Query: s.pal.query, Rows: []PaletteRow{}}
	if s.pal.list == "modes" {
		v.Mode = "modes"
		for _, m := range permissionModes {
			if !strings.Contains(strings.ToLower(m.name()+" "+m.id), q) {
				continue
			}
			r := PaletteRow{ID: "p:" + m.id, Section: locales.SwitchPermissionMode(), Icon: "shield", Title: m.name(), Detail: m.sub()}
			if c.Current != nil && c.Current.Mode == m.id {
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
	for _, x := range c.Sessions {
		titles[x.ID] = sessionTitle(x)
		if n >= maxPaletteSessions || x.Archived && !s.showArchived || q == "" && isCurrent(x.ID) || !match(sessionTitle(x), projectName(x.Cwd)) {
			continue
		}
		v.Rows = append(v.Rows, PaletteRow{ID: "s:" + x.ID, Section: locales.PaletteSessions(), Icon: "session", Title: sessionTitle(x), Detail: projectName(x.Cwd), Right: ago(now, x.Updated)})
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
		if cmd.when != nil && !cmd.when(s) || !match(cmd.name()) {
			continue
		}
		v.Rows = append(v.Rows, PaletteRow{ID: "c:" + cmd.id, Section: locales.PaletteCommands(), Icon: cmd.icon, Title: cmd.name(), Right: cmd.shortcut})
	}
	return v
}

// runPalette carries out the palette's row id and shuts it.
func (s *Store) runPalette(id string) ([]proto.Command, error) {
	s.pal = palette{}
	if mode, ok := strings.CutPrefix(id, "p:"); ok {
		if s.c.Current == nil {
			return nil, client.ErrNotReady
		}
		return s.c.Update(proto.SessionUpdate{Mode: &mode})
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
