package view

import (
	"slices"
	"strconv"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// visibleSessions follows the sidebar, including the grouping of recent
// and running sessions by project, then conversations and archived sessions.
func (s *Store) visibleSessions() []string {
	var ids, projects, general, archived []string
	recent := map[string][]string{}
	for _, r := range s.sessionRows() {
		if r.Group == GroupArchived {
			archived = append(archived, r.ID)
			continue
		}
		if r.Group == GroupWaiting {
			ids = append(ids, r.ID)
			continue
		}
		if r.Project == "" {
			general = append(general, r.ID)
			continue
		}
		if _, ok := recent[r.Cwd]; !ok {
			projects = append(projects, r.Cwd)
		}
		recent[r.Cwd] = append(recent[r.Cwd], r.ID)
	}
	for _, p := range projects {
		ids = append(ids, recent[p]...)
	}
	ids = append(ids, general...)
	return append(ids, archived...)
}

func (s *Store) shortcut(key string) ([]proto.Command, error) {
	c := s.c
	if key == "close" {
		switch {
		case s.pal.open:
			s.pal = palette{}
		case s.find.session != "":
			s.closeFind()
		case s.page == PageAutomations:
			s.page = PageSession
		case s.insp.open && s.insp.tab == TabFiles && s.insp.picked != "":
			s.closeFile(s.insp.picked)
		case s.insp.open && s.insp.tab == TabTerminal:
			if p := s.terminalPane(); p != nil && p.Active != "" {
				_ = s.terminalAction("close", p.Active)
				return nil, nil
			}
			s.insp.open, s.insp.maximized = false, false
		case s.insp.open && s.insp.tab == TabBrowser && c.Settings != nil && len(c.Settings.BrowserTabs) > 0:
			return s.browse("close", s.browserPane().Tab, "")
		case s.insp.open:
			s.insp.open, s.insp.maximized = false, false
		default:
			s.requestControl("close-window")
		}
		return nil, nil
	}
	if key == "larger" || key == "smaller" || key == "reset" {
		if c.Settings == nil {
			return nil, nil
		}
		sizes := []string{"small", "", "large"}
		i := slices.Index(sizes, c.Settings.TextSize)
		switch key {
		case "larger":
			i++
		case "smaller":
			i--
		default:
			i = 1
		}
		size := sizes[min(2, max(0, i))]
		return s.updateSettings(SettingsPatch{TextSize: &size})
	}
	if !c.CanAct() {
		return nil, nil
	}
	if n, err := strconv.Atoi(key); err == nil || key == "previous" || key == "following" {
		ids := s.visibleSessions()
		if len(ids) == 0 {
			return nil, nil
		}
		if key == "previous" || key == "following" {
			i := slices.Index(ids, s.currentID())
			if key == "previous" {
				i--
			} else {
				i++
			}
			n = (i+len(ids))%len(ids) + 1
		}
		if n >= 1 && n <= len(ids) {
			s.page = PageSession
			return c.Open(ids[n-1])
		}
		return nil, nil
	}
	switch key {
	case "find", "find-next", "find-previous":
		s.page = PageSession
		if key == "find" || s.find.session != s.currentID() {
			s.find.session = s.currentID()
			s.requestControl("find")
		} else if key == "find-next" {
			s.stepFind(1)
		} else {
			s.stepFind(-1)
		}
	case "focus":
		s.page = PageSession
		s.requestControl("focus")
	case "btw":
		s.page = PageSession
		s.requestControl("btw")
	case "usage":
		return s.readQuota(true), nil
	case "new-terminal":
		s.page = PageSession
		s.insp.open, s.insp.tab = true, TabTerminal
		_ = s.terminalAction("new", "")
	case "permissions":
		// 循环顺序和命令面板里列出的一致。未知模式的序号是 -1，加一后从头开始。
		i := slices.IndexFunc(permissionModes, func(m permissionMode) bool { return m.id == c.Current.Mode })
		next := permissionModes[(i+1)%len(permissionModes)].id
		return c.Update(proto.SessionUpdate{Mode: &next})
	case "terminal":
		s.page = PageSession
		if s.insp.open && s.insp.tab == TabTerminal {
			return s.showInspector(false, s.insp.scope)
		}
		return s.showTab(TabTerminal)
	case "new-tab":
		s.page = PageSession
		if s.insp.open && s.insp.tab == TabTerminal {
			_ = s.terminalAction("new", "")
			return nil, nil
		}
		shown, err := s.showTab(TabBrowser)
		if err != nil {
			return shown, err
		}
		cmds, err := s.browse("new", 0, "")
		return append(shown, cmds...), err
	case "undo-tab":
		if !s.insp.open {
			return nil, nil
		}
		switch s.insp.tab {
		case TabFiles:
			if n := len(s.insp.closedFiles); n > 0 {
				p := s.insp.closedFiles[n-1]
				s.insp.closedFiles = s.insp.closedFiles[:n-1]
				_ = s.pickFile(p)
			}
		case TabBrowser:
			if n := len(s.insp.closedURLs); n > 0 {
				u := s.insp.closedURLs[n-1]
				s.insp.closedURLs = s.insp.closedURLs[:n-1]
				return s.browse("new", 0, u)
			}
		case TabTerminal:
			_ = s.reopenClosedTerminal()
		}
	case "files", "changes", "browser":
		s.page = PageSession
		if s.insp.open && or(s.insp.tab, TabChanges) == key {
			return s.showInspector(false, s.insp.scope)
		}
		return s.showTab(key)
	case "findfile", "model", "effort":
		s.page = PageSession
		return s.runPalette("c:" + key)
	case "archive", "unread", "next", "stop":
		for _, cmd := range paletteCommands {
			if cmd.id == key && cmd.when(s) {
				return cmd.run(s)
			}
		}
	}
	return nil, nil
}

func (v *Versta) Shortcut(key string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.shortcut(key) })
}

func (v *Versta) LastReply() string {
	var text string
	v.s.call(func() {
		for _, e := range v.s.c.Entries {
			if e.Role == client.Assistant && e.Done && e.Text != "" {
				text = e.Text
			}
		}
	})
	return text
}

func (v *Versta) CloseWindow() {
	if h, ok := v.s.host.(interface{ CloseWindow() }); ok {
		h.CloseWindow()
	}
}
