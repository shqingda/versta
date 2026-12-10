package app

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

const (
	barHeight    = 48
	sheetBar     = 48 // matches barHeight so all panes share one M3 Top App Bar baseline
	sidebarWidth = 276
)

// iconButton is a 32-point M3 tonal icon button holding a symbol.
func (a *App) iconButton(key, symbol, tip string) ui.Element {
	return a.iconButtonSized(key, symbol, tip, 18)
}

func (a *App) iconButtonSized(key, symbol, tip string, size float32) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key(key).Style(style.Width(32), style.Height(32), style.Radius(10), style.Align(style.Center), style.Justify(style.Center)).Label(tip).Tooltip(tip)
	m3Focus(b, p)
	m3State(b, p, style.Transparent, false)
	b.Children(func() { sym(symbol, size, p.OnSurfaceVariant) })
	return b
}

func (a *App) sidebar() {
	p := a.p
	// TODO(mygo 1.0): .Width(a.sideWidth()) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	side := ui.Column().Style(style.Width(func() float32 { a.lay.Get(); return a.sideWidth() }), style.NoShrink(true), style.Radius(18), style.Background(p.SurfaceContainerLow), style.Overflow(style.Clip))
	side.Children(func() {
		// M3 Pane Header with FlClash-style in-bar expanding filter search.
		ui.Row().Style(style.Height(barHeight), style.NoShrink(true), style.Padding(0, 10, 0, 16), style.Gap(6), style.Align(style.Center)).DragWindow().Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.sideSearchOpen {
				// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Height(32), style.Radius(16), style.Background(p.SurfaceContainerHigh), style.Padding(0, 6, 0, 12), style.Gap(6), style.Align(style.Center)).Children(func() {
					sym("search", 14, p.OnSurfaceVariant)
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.sideQuery in a *ui.Signal and pass it
					// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
					a.textInput(&a.sideQuery).
						Placeholder(locales.FilterSessions()).
						OnTextKey(func(k ui.TextKey) bool {
							a.sideQuery = k.Text()
							if k.Key == ui.KeyEscape {
								a.sideSearchOpen, a.sideQuery = false, ""
								return true
							}
							return false
						}).Key("side-search-in").Ref(&a.sideSearchInput.el).
						Label(locales.FilterSessions()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13), style.TextColor(p.OnSurface), style.Grow(1), style.MinWidth(0), style.SingleLine(true)).Ref(a.autoFocus())

					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
					if clr := a.iconButtonSized("side-search-close", "x", locales.Close(), 13); a.clicked(clr) {
						a.sideSearchOpen, a.sideQuery = false, ""
					}
				})
			} else {
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.Sessions()).Style(style.FontSize(16), style.FontWeight(600), style.TextColor(p.OnSurface), style.SingleLine(true))
				ui.Spacer()
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
				if sb := a.iconButtonSized("side-search-btn", "search", locales.Search(), 17); a.clicked(sb) {
					a.sideSearchOpen = true
					a.sideSearchInput.Focus()
				}
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			if col := a.iconButtonSized("side", "layout-sidebar-left-collapse", locales.HideSidebar(), 18); a.clicked(col) {
				a.toggleSide()
			}
		})

		// Single-row borderless tonal filter track (fits English & Chinese without ellipsis)
		// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.NoShrink(true), style.Margin(0, 10, 8, 10), style.Padding(3), style.Height(34), style.Radius(17), style.Background(p.SurfaceContainerHigh), style.Align(style.Center), style.Gap(2)).Children(func() {
			for _, f := range []struct{ id, label string }{
				{"", locales.FilterAll()},
				{"run", locales.FilterRunning()},
				{"wait", locales.FilterPending()},
				{"archived", locales.FilterArchived()},
			} {
				active := a.sideFilter == f.id
				tab := ui.ButtonBase().Key("sf:"+f.id).Style(style.Direction(style.Horizontal), style.Grow(1), style.NoShrink(true), style.Height(28), style.Padding(0, 6), style.Radius(14), style.Align(style.Center), style.Justify(style.Center)).Label(f.label).Checked(active)
				m3Focus(tab, p)
				col, weight := p.OnSurfaceVariant, 500
				if active {
					selBg := p.Surface
					if p.Dark {
						selBg = p.SurfaceContainerHighest
					}
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					tab.Style(style.Background(selBg))
					col, weight = p.OnSurface, 600
				} else {
					m3State(tab, p, style.Transparent, false)
				}
				// TODO(mygo 1.0): this handler changes a.sideFilter, a.showArchived, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				tab.OnClick(func() {
					defer a.touch()
					a.sideFilter = f.id
					a.showArchived = f.id == "archived"
				})
				tab.Children(func() {
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(f.label).Style(style.FontSize(12), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.SingleLine(true))
				})
			}
		})

		a.scrollView().Style(style.Grow(1), style.Padding(2, 8, 12, 8)).Children(func() { a.sessions() })
		a.archivedToast()
		a.footer()
	})
	a.deleteDialog()
}

// sessionGroups are the sessions as the sidebar groups them.
type sessionGroups struct {
	pinned, archived []proto.Session
	folders          []string
	byFolder         map[string][]proto.Session
	cwdByFolder      map[string]string
}

func (a *App) groupSessions() *sessionGroups {
	g := &a.sideGroups
	g.pinned = g.pinned[:0]
	g.archived = g.archived[:0]
	g.folders = g.folders[:0]
	if g.byFolder == nil {
		g.byFolder = map[string][]proto.Session{}
		g.cwdByFolder = map[string]string{}
	} else {
		for k, s := range g.byFolder {
			g.byFolder[k] = s[:0]
		}
		clear(g.cwdByFolder)
	}
	q := strings.ToLower(strings.TrimSpace(a.sideQuery))
	for _, s := range a.C.Sessions {
		if q != "" {
			t := strings.ToLower(title(s) + " " + filepath.Base(s.Cwd))
			if !strings.Contains(t, q) {
				continue
			}
		}
		st := a.state(s)
		switch a.sideFilter {
		case "run":
			if s.Archived || st != "run" {
				continue
			}
		case "wait":
			if s.Archived || (st != "wait" && st != "unread" && st != "fail") {
				continue
			}
		case "archived":
			if !s.Archived {
				continue
			}
		}
		switch {
		case s.Archived:
			g.archived = append(g.archived, s)
			continue
		case s.Pinned:
			g.pinned = append(g.pinned, s)
			continue
		}
		f := filepath.Base(s.Cwd)
		if _, ok := g.cwdByFolder[f]; !ok {
			g.folders = append(g.folders, f)
			g.cwdByFolder[f] = s.Cwd
		}
		g.byFolder[f] = append(g.byFolder[f], s)
	}
	return g
}

func (a *App) projectCollapsed(cwd string) bool {
	return cwd != "" && slices.Contains(a.settings().CollapsedProjects, cwd)
}

func (a *App) toggleProjectCollapsed(cwd string) {
	if cwd == "" {
		return
	}
	s := a.settings()
	list := slices.Clone(s.CollapsedProjects)
	if idx := slices.Index(list, cwd); idx >= 0 {
		list = append(list[:idx], list[idx+1:]...)
	} else {
		list = append(list, cwd)
	}
	s.CollapsedProjects = list
	a.do(a.C.SaveSettings(s))
}

// sessionOrder is the sessions in the order the sidebar shows them, for ⌘1–⌘9 and ⌘[ ⌘].
func (a *App) sessionOrder() []string {
	g := a.groupSessions()
	ids := a.visibleSessions[:0]
	add := func(ss []proto.Session) {
		for _, s := range ss {
			ids = append(ids, s.ID)
		}
	}
	add(g.pinned)
	for _, f := range g.folders {
		if !a.projectCollapsed(g.cwdByFolder[f]) {
			add(g.byFolder[f])
		}
	}
	if a.showArchived || a.sideFilter == "archived" {
		add(g.archived)
	}
	return ids
}

// sessions lists the sessions: pinned first, then grouped by workspace, then archived.
func (a *App) sessions() {
	a.visibleSessions = a.visibleSessions[:0]
	if len(a.C.Sessions) == 0 {
		emptyState(a.p, "message-plus", locales.EmptySessionsTitle(), locales.EmptySessionsHint(), nil)
		return
	}
	g := a.groupSessions()
	pinned, archived, folders, byFolder, cwdByFolder := g.pinned, g.archived, g.folders, g.byFolder, g.cwdByFolder
	if len(pinned) == 0 && len(folders) == 0 && len(archived) == 0 {
		emptyState(a.p, "search", locales.PaletteNoMatches(), "", nil)
		return
	}
	if len(pinned) > 0 {
		a.group("pin", locales.Pinned(), len(pinned))
		for _, s := range pinned {
			a.sessionRow(s)
		}
	}
	for _, f := range folders {
		cwd := cwdByFolder[f]
		a.projectGroup(f, cwd, byFolder[f])
		if !a.projectCollapsed(cwd) {
			for _, s := range byFolder[f] {
				a.sessionRow(s)
			}
		}
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(archived) > 0 && (a.sideFilter == "" || a.sideFilter == "archived") {
		p := a.p
		open := a.showArchived || a.sideFilter == "archived"
		b := ui.ButtonBase().Key("archived").Style(style.Direction(style.Horizontal), style.Height(30), style.Margin(12, 0, 4, 0), style.Padding(0, 10), style.Gap(8), style.Radius(10), style.Align(style.Center)).
			Label(locales.Archived()).Expanded(open)
		m3Focus(b, p)
		m3State(b, p, style.Transparent, false)
		// TODO(mygo 1.0): this handler changes a.showArchived, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		b.OnClick(func() {
			defer a.touch()
			a.showArchived = !a.showArchived
		})
		b.Children(func() {
			sym("archive", 14, p.OnSurfaceVariant)
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.Archived()).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
			disclosureChevron("archived", open, 12, p.OnSurfaceVariant)
			ui.Spacer()
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(fmt.Sprint(len(archived))).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.OnSurfaceVariant), style.FontFeatures("tnum"))
		})
		if open {
			for _, s := range archived {
				a.sessionRow(s)
			}
		}
	}
}

func (a *App) group(symbol, label string, n int) {
	p := a.p
	ui.Row().Style(style.Height(26), style.Margin(10, 0, 4, 0), style.Padding(0, 10), style.Gap(7), style.Align(style.Center)).Children(func() {
		if symbol != "" {
			sym(symbol, 13, p.OnSurfaceVariant)
		}
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
		if n > 0 {
			ui.Spacer()
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(fmt.Sprint(n)).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.OnSurfaceVariant), style.FontFeatures("tnum"))
		}
	})
}

func (a *App) projectGroup(label, cwd string, sessions []proto.Session) {
	p := a.p
	collapsed := a.projectCollapsed(cwd)
	row := ui.Row().Key("proj:"+cwd).Style(style.Height(32), style.Margin(10, 0, 2, 0), style.Padding(0, 4, 0, 8), style.Gap(6), style.Radius(10), style.Align(style.Center))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	row.Style(style.Hover(style.Background(p.Hover)))
	fillMenu := func(m *ui.Menu) {
		m.Item(locales.NewSession()).OnClick(func() {
			defer a.touch()
			a.do(a.C.NewSessionIn(cwd))
		})
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if cwd != "" {
			m.Item(locales.RevealInFinder()).OnClick(func() {
				defer a.touch()
				_ = exec.Command("open", "-R", cwd).Start()
			})
		}
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if cwd != "" && a.C.Current != nil {
			m.Item(locales.OpenInTerminal()).OnClick(func() {
				defer a.touch()
				a.openTerminalIn(cwd)
			})
		}
		m.Separator()
		// TODO(mygo 1.0): this handler changes a.removing, a.removingName, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		m.Item(locales.RemoveProject() + "…").Danger().OnClick(func() {
			defer a.touch()
			a.removing, a.removingName = a.removing[:0], label
			for _, s := range sessions {
				a.removing = append(a.removing, s.ID)
			}
		})
	}
	row.ContextMenu(a.menuBuild(fillMenu))
	row.Children(func() {
		toggle := ui.ButtonBase().Key("proj-toggle:"+cwd).Style(style.Direction(style.Horizontal), style.Grow(1), style.MinWidth(0), style.Height(32), style.Gap(7), style.Align(style.Center)).
			KeepFocus().Label(label).Expanded(!collapsed)
		m3Focus(toggle, p)
		toggle.Children(func() {
			disclosureChevron("proj:"+cwd, !collapsed, 12, p.OnSurfaceVariant)
			sym("folder", 15, p.OnSurfaceVariant)
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		})
		toggle.OnClick(func() {
			defer a.touch()
			a.toggleProjectCollapsed(cwd)
		})
		if a.projOpen == nil {
			a.projOpen = map[string]*bool{}
		}
		openP := a.projOpen[cwd]
		if openP == nil {
			openP = new(bool)
			a.projOpen[cwd] = openP
		}
		menuOpen := *openP
		// Show row actions on hover, open menu, or keyboard focus within the row (modern-web-guidance: natural-interactions).
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		row.Group()
		{
			more := ui.ButtonBase().Key("proj-more:"+cwd).Style(style.Width(26), style.Height(26), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), reveal(menuOpen)).KeepFocus().Label(label)
			m3Focus(more, p)
			m3State(more, p, style.Transparent, menuOpen)
			more.Children(func() { sym("dots", 14, p.OnSurfaceVariant) })
			more.PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
				a.menu.projectMenu = cwd // it shows
				fillMenu(m)
			}), a.menuOptions(openP))
			if menuOpen {
				a.menu.projectMenu = cwd
			} else if a.menu.projectMenu == cwd {
				a.menu.projectMenu = ""
			}

			add := ui.ButtonBase().Key("proj-new:"+cwd).Style(style.Width(26), style.Height(26), style.Radius(8), style.Align(style.Center), style.Justify(style.Center), reveal(menuOpen)).KeepFocus().Label(locales.NewSession()).Tooltip(locales.NewSession())
			m3Focus(add, p)
			m3State(add, p, style.Transparent, false)
			add.Children(func() { sym("plus", 14, p.OnSurfaceVariant) })
			add.OnClick(func() {
				defer a.touch()
				a.do(a.C.NewSessionIn(cwd))
			})
		}
	})
}

// state returns the session status mark: "wait", "run", "unread", "fail", or "".
func (a *App) state(s proto.Session) string {
	cur := a.C.Current
	if cur == nil || cur.ID != s.ID {
		return a.C.Marks[s.ID]
	}
	switch {
	case len(a.C.Approvals) > 0:
		return "wait"
	case a.C.Busy:
		return "run"
	}
	return ""
}

func (a *App) sessionRow(s proto.Session) {
	c := ui.Current()
	a.visibleSessions = append(a.visibleSessions, s.ID)
	p := a.p
	on := a.C.Current != nil && a.C.Current.ID == s.ID
	st := a.state(s)
	n := len(a.visibleSessions) // ⌘1..⌘9 number
	row := ui.ButtonBase().Key("s:"+s.ID).Style(style.Direction(style.Horizontal), style.Height(36), style.Padding(0, 10), style.Gap(9), style.Radius(12), style.Align(style.Center)).Label(title(s))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if !s.Updated.IsZero() {
		row.Tooltip(ago(a.now(), s.Updated))
	}
	m3Focus(row, p)
	rowBg := style.Transparent
	if on {
		rowBg = p.SurfaceContainerHigh
	}
	m3State(row, p, rowBg, false)
	row.OnClick(func() {
		defer a.touch()
		a.do(a.C.Open(s.ID))
	})
	row.ContextMenu(a.menuBuild(func(m *ui.Menu) { a.sessionMenu(m, s) }))
	if a.renaming == s.ID && a.renameIn == "side" {
		row.Children(func() {
			slot(p, st)
			a.renameInput(s).Style(style.FontSize(14))
		})
		return
	}
	row.Children(func() {
		slot(p, st)
		fg, weight := p.OnSurfaceVariant, 450
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if on {
			fg, weight = p.OnSurface, 600
		}
		row.Group()
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(title(s)).Style(style.FontSize(14), style.FontWeight(style.Weight(weight)), style.TextColor(fg), style.GroupHover(style.TextColor(p.OnSurface)), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if c.Modifiers()&(ui.Cmd|ui.Shift|ui.Alt|ui.Ctrl) == ui.Cmd && n <= 9 {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("⌘%d", n).Style(style.FontSize(11.5), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.OnSurfaceVariant), style.Background(p.SurfaceContainerHigh), style.Padding(2, 6), style.Radius(6), style.SingleLine(true))
		}
	})
}

// slot draws a calm status dot or icon for the session row.
func slot(p *Palette, st string) {
	ui.Box().Style(style.Width(16), style.Height(16), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		switch st {
		case "wait":
			// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(p.Primary)).Label(locales.BadgeApproval())
		case "unread":
			// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(p.Primary))
		case "run":
			spinner(p, 14)
		case "fail":
			sym("alert-circle", 14, p.Error)
		}
	})
}

// spinner renders an M3 primary circular progress arc.
func spinner(p *Palette, size float32) ui.Element {
	// TODO(mygo 1.0): .Border(p.PrimaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ring := ui.Box().Style(style.Width(size), style.Height(size), style.Radius(size/2), style.BorderWidth(1.8), style.BorderColor(p.PrimaryContainer))
	// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
	spin := loopPhase(900*time.Millisecond, ui.Linear)
	ring.Children(func() {
		ui.Box().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Radius(size/2), style.BorderWidth(1.8),
			ui.BorderGradient(ui.ConicGradient{Stops: []ui.GradientStop{{Color: p.Primary, At: 0}, {Color: p.Primary, At: .3}, {Color: style.Transparent, At: .32}, {Color: style.Transparent, At: 1}}}),
			style.Rotate(func() float32 { return spin() * 360 }))
	})
	return ring
}

func (a *App) footer() {
	p := a.p
	ui.Row().Style(style.NoShrink(true), style.Height(42), style.Padding(0, 14, 4, 14), style.Gap(8), style.Align(style.Center)).Children(func() {
		brandMark(16, p.Primary)
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("Stratum").Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"))
	})
}

func accountName(acc proto.Account) string {
	if acc.Name != "" {
		return acc.Name
	}
	return acc.ID
}

func (a *App) account() *proto.Account {
	for i, acc := range a.C.Accounts {
		if a.C.Current != nil && acc.ID == a.C.Current.Account {
			return &a.C.Accounts[i]
		}
	}
	if len(a.C.Accounts) > 0 {
		return &a.C.Accounts[0]
	}
	return nil
}

func title(s proto.Session) string {
	if s.Title != "" {
		return s.Title
	}
	return locales.NewSession()
}

func initials(name string) string {
	var out []rune
	for _, w := range strings.Fields(name) {
		out = append(out, []rune(strings.ToUpper(w))[0])
		if len(out) == 2 {
			break
		}
	}
	if len(out) == 0 {
		return "?"
	}
	return string(out)
}

func ago(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	y1, m1, d1 := now.Date()
	y2, m2, d2 := t.Date()
	sameDay := y1 == y2 && m1 == m2 && d1 == d2
	switch {
	case d < time.Minute:
		return locales.JustNow()
	case d < time.Hour:
		return locales.AgoMinutes(int(d.Minutes()))
	case sameDay:
		return locales.AgoHours(int(d.Hours()))
	case now.AddDate(0, 0, -1).Day() == d2 && d < 48*time.Hour:
		return locales.Yesterday()
	case d < 6*24*time.Hour:
		return i18n.Weekdays(i18n.Locale(), i18n.Abbreviated, true)[t.Weekday()]
	case y1 == y2:
		return i18n.Months(i18n.Locale(), i18n.Abbreviated, true)[m2-1]
	}
	return locales.YearOnly(y2)
}
