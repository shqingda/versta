package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

// opt is a row of the palette: a session to open or an action to take.
type opt struct {
	icon, label, sub, kbd string
	mono                  bool
	run                   func()
}

// palOpts are the palette's rows for the query, by section.
func (a *App) palOpts() (sessions, actions []opt) {
	c := ui.Current()
	q := strings.ToLower(strings.TrimSpace(a.search.query))
	match := func(s string) bool { return q == "" || strings.Contains(strings.ToLower(s), q) }
	now := a.now()
	for _, s := range a.C.Sessions {
		if len(sessions) == 6 {
			break
		}
		if t := title(s); match(t) {
			id := s.ID
			sessions = append(sessions, opt{icon: "message", label: t, sub: filepath.Base(s.Cwd) + " · " + ago(now, s.Updated), run: func() {
				if cur := a.C.Current; cur == nil || cur.ID != id {
					a.do(a.C.Open(id))
				}
			}})
		}
	}
	add := func(o opt) {
		if match(o.label) {
			actions = append(actions, o)
		}
	}
	add(opt{icon: "message-plus", label: locales.NewSession(), kbd: "⌘N", run: func() { a.do(a.C.NewSession()) }})
	if len(a.visibleSessions) > 0 {
		add(opt{icon: "arrow-right", label: locales.NextWaiting(), kbd: "⌘J", run: a.nextWaiting})
	}
	cur := a.C.Current
	if cur != nil {
		add(opt{icon: "search", label: locales.FindInSession(), kbd: "⌘F", run: func() { a.openFind() }})
		if len(a.C.Entries) > 0 {
			add(opt{icon: "copy", label: locales.ExportMarkdown(), run: func() { c.WriteClipboard(a.sessionMarkdown()) }})
			if !a.C.Busy {
				add(opt{icon: "git-branch", label: locales.ForkSession(), run: func() { a.do(a.C.Fork(cur.ID)) }})
			}
		}
	}
	if cur != nil && a.C.CanAct() {
		next := map[string]string{"ask": "auto", "auto": "full", "full": "ask"}[cur.Mode]
		if next == "" {
			next = "ask"
		}
		add(opt{icon: "shield-half", label: locales.SwitchPermissionMode(), sub: modeName(cur.Mode) + " → " + modeName(next), run: func() {
			a.do(a.C.Update(proto.SessionUpdate{Mode: &next}))
		}})
		add(opt{icon: "sparkles", label: locales.SwitchModel(), sub: cur.Model, run: func() { a.menu.modelMenu = true }})
		add(opt{icon: "brain", label: locales.SwitchEffort(), run: func() { a.menu.modelMenu = true }})
	}
	if a.C.Busy {
		add(opt{icon: "player-stop", label: locales.StopRunning(), kbd: "esc", run: func() { a.do(a.C.Cancel()) }})
	}
	if a.clearWebData != nil {
		add(opt{icon: "trash", label: locales.ClearBrowserData() + "…", sub: locales.Browser(), run: a.askClearWeb})
	}
	set := a.settings()
	for _, d := range []struct {
		id   string
		name func() string
	}{{"", locales.DetailPlain}, {"thinking", locales.DetailThinking}, {"all", locales.DetailAll}} {
		if d.id != set.Detail {
			add(opt{icon: "list-details", label: locales.DetailTo(d.name()), run: func() {
				s := set
				s.Detail = d.id
				a.do(a.C.SaveSettings(s))
			}})
		}
	}
	add(opt{icon: "layout-sidebar-right", label: map[bool]string{true: locales.HideChanges(), false: locales.ShowChanges()}[a.rv.open], kbd: "⌘⌥I", run: func() { a.rv.open = !a.rv.open }})
	if cur != nil {
		add(opt{icon: "message", label: locales.SideAsk(), kbd: "⌘;", run: a.openSideAsk})
		if len(a.C.Entries) > 0 {
			add(opt{icon: "sparkles", label: locales.RegenerateTitle(), run: func() { a.do(a.C.Retitle(cur.ID)) }})
		}
		add(opt{icon: "terminal-2", label: locales.ShowTerminal(), run: a.showTerminal})
		add(opt{icon: "list-check", label: locales.ShowPlan(), run: func() { a.rv.open, a.rv.tab = true, "plan" }})
		add(opt{icon: "world", label: locales.Browser(), run: a.showBrowser})
		if !a.C.Busy && (a.C.Workspace.Branch != "" || cur.Worktree) {
			wt := !cur.Worktree
			lbl := locales.HandoffToWorktree()
			if !wt {
				lbl = locales.HandoffToLocal()
			}
			add(opt{icon: "git-branch", label: lbl, run: func() {
				a.do(a.C.Update(proto.SessionUpdate{Worktree: &wt}))
			}})
		}
		if a.C.Workspace.Dirty {
			add(opt{icon: "git-commit", label: locales.CommitChanges(), run: func() {
				a.rv.open, a.rv.tab = true, ""
				a.commitInput.Focus()
			}})
		}
		for _, o := range a.installedOpeners() {
			add(opt{icon: o.icon, label: locales.OpenWith(o.label), run: func() {
				if err := a.openIn(o.app, cur.Cwd); err != nil {
					a.flash("alert-circle", locales.CouldntOpen(o.label, shortOpenErr(err)))
				}
			}})
		}
		s := *cur
		add(opt{icon: "pencil", label: locales.Rename(), sub: title(s), run: func() { a.rename(s, "bar") }})
		pin := locales.Pin()
		if s.Pinned {
			pin = locales.Unpin()
		}
		add(opt{icon: "pin", label: pin, sub: title(s), run: func() {
			on := !s.Pinned
			a.do(a.C.Flag(proto.SessionFlag{SessionID: s.ID, Pinned: &on}))
		}})
		add(opt{icon: "eye", label: locales.MarkUnread(), sub: title(s), kbd: "⇧⌘U", run: func() { a.markUnread(s.ID) }})
		add(opt{icon: "archive", label: map[bool]string{true: locales.Unarchive(), false: locales.Archive()}[s.Archived], sub: title(s), kbd: "⇧⌘A", run: func() { a.archive(s, !s.Archived) }})
		add(opt{icon: "trash", label: locales.DeleteSession(), sub: title(s), run: func() { a.deleting = s.ID }})
	}
	add(opt{icon: "layout-sidebar-left-collapse", label: map[bool]string{true: locales.ShowSidebar(), false: locales.HideSidebar()}[a.side.noSide], kbd: "⌘\\", run: a.toggleSide})
	themes := []struct{ id, name string }{{"", locales.ThemeAuto()}, {"light", locales.ThemeLight()}, {"dark", locales.ThemeDark()}}
	for _, t := range themes {
		if t.id != set.Theme {
			add(opt{icon: "palette", label: locales.ThemeTo(t.name), run: func() {
				s := set
				s.Theme = t.id
				a.do(a.C.SaveSettings(s))
			}})
		}
	}
	a.settingOpts(set, add)
	add(opt{icon: "settings", label: locales.Settings(), kbd: "⌘,", run: a.openSettings})
	add(opt{icon: "user-circle", label: locales.AddAccount(), run: func() {
		a.openSettings()
		a.settingsPage, a.addingAccount = "accounts", true
	}})
	add(opt{icon: "puzzle", label: locales.SettingsMcp(), run: a.openMCP})
	add(opt{icon: "clock-play", label: locales.Automations(), run: a.openAutomations})
	return sessions, actions
}

// settingOpts are the settings the palette sets, a row for each value but
// the current one, as with its appearance and detail rows, so that none
// needs a trip to Settings.
func (a *App) settingOpts(set proto.Settings, add func(opt)) {
	save := func(edit func(*proto.Settings)) func() {
		return func() {
			s := set
			edit(&s)
			a.do(a.C.SaveSettings(s))
		}
	}
	chosen := a.locale.Chosen()
	for _, l := range languages() {
		if l.tag != chosen {
			add(opt{icon: "world", label: locales.SettingTo(locales.Language(), l.label), run: func() { a.locale.Set(l.tag) }})
		}
	}
	for _, t := range []struct{ id, name string }{{"small", locales.TextSmall()}, {"", locales.TextDefault()}, {"large", locales.TextLarge()}} {
		if t.id != set.TextSize {
			add(opt{icon: "a-large-small", label: locales.SettingTo(locales.TextSize(), t.name), run: save(func(s *proto.Settings) { s.TextSize = t.id })})
		}
	}
	add(opt{icon: "accessibility", label: locales.SettingTo(locales.ReduceMotion(), onOff(!set.ReduceMotion)), run: save(func(s *proto.Settings) {
		s.ReduceMotion = !set.ReduceMotion
	})})
	enter := locales.SendRightAway()
	if set.EnterSteers {
		enter = locales.QueueIt()
	}
	add(opt{icon: "keyboard", label: locales.SettingTo(locales.ReturnKey(), enter), run: save(func(s *proto.Settings) {
		s.EnterSteers = !set.EnterSteers
	})})
	add(opt{icon: "clock", label: locales.SettingTo(locales.PreventSleep(), onOff(!set.PreventSleep)), run: save(func(s *proto.Settings) {
		s.PreventSleep = !set.PreventSleep
	})})
	add(opt{icon: "sparkles", label: locales.SettingTo(locales.PromptSuggestions(), onOff(set.NoSuggestions)), run: save(func(s *proto.Settings) {
		s.NoSuggestions = !set.NoSuggestions
	})})
	for _, n := range []struct{ kind, label string }{
		{"wait", locales.NotifyKind(locales.NotifyWaitSetting())}, {"done", locales.NotifyKind(locales.NotifyDoneSetting())},
		{"fail", locales.NotifyKind(locales.NotifyFailSetting())}, {"badge", locales.DockBadge()},
	} {
		quiet := slices.Contains(set.Quiet, n.kind)
		add(opt{icon: "bell", label: locales.SettingTo(n.label, onOff(quiet)), run: save(func(s *proto.Settings) {
			s.Quiet = slices.DeleteFunc(slices.Clone(set.Quiet), func(k string) bool { return k == n.kind })
			if !quiet {
				s.Quiet = append(s.Quiet, n.kind)
			}
		})})
	}
	for _, w := range []struct{ id, name string }{{"", locales.NotifyInBackground()}, {"always", locales.NotifyAlways()}, {"never", locales.NotifyNever()}} {
		if w.id != set.NotifyWhen {
			add(opt{icon: "bell", label: locales.SettingTo(locales.NotifyWhen(), w.name), run: save(func(s *proto.Settings) { s.NotifyWhen = w.id })})
		}
	}
}

// onOff names a switch's state, as a row of Settings shows it.
func onOff(on bool) string {
	if on {
		return locales.SettingOn()
	}
	return locales.SettingOff()
}

// palFiles are the workspace's files the query names; chosen, one opens
// in the editor.
func (a *App) palFiles() []opt {
	q := strings.TrimSpace(a.search.query)
	cur := a.C.Current
	if q == "" || cur == nil {
		return nil
	}
	if a.C.FilesFor != q {
		a.quiet(a.C.FindFiles(q), nil)
		return nil
	}
	var out []opt
	for _, f := range a.C.Files[:min(5, len(a.C.Files))] {
		path := filepath.Join(cur.Cwd, f)
		out = append(out, opt{icon: "file-code", label: f, sub: filepath.Base(cur.Cwd), mono: true, run: func() {
			edLabel, edApp := a.preferredEditor()
			if err := a.openIn(edApp, path); err != nil {
				if edLabel == "" {
					edLabel = filepath.Base(path)
				}
				a.flash("alert-circle", locales.CouldntOpen(edLabel, shortOpenErr(err)))
			}
		}})
	}
	return out
}

// palHits are the messages the kernel found for the query.
func (a *App) palHits() []opt {
	q := strings.TrimSpace(a.search.query)
	if a.C.HitsFor != q {
		return nil
	}
	titles := map[string]string{}
	for _, s := range a.C.Sessions {
		titles[s.ID] = title(s)
	}
	var out []opt
	for _, h := range a.C.Hits {
		name, ok := titles[h.SessionID]
		if !ok {
			continue // deleted since
		}
		h := h
		text := strings.NewReplacer("[", "", "]", "").Replace(strings.Join(strings.Fields(h.Snippet), " "))
		out = append(out, opt{icon: "message", label: text, sub: name, run: func() {
			a.search.jump, a.search.jumpIn = h.Seq, h.SessionID
			if cur := a.C.Current; cur == nil || cur.ID != h.SessionID {
				a.do(a.C.Open(h.SessionID))
			}
		}})
	}
	return out
}

// openPalette shows the palette, its query empty.
func (a *App) openPalette() {
	a.pal.open, a.search.query, a.pal.sel, a.pal.filter = true, "", 0, ""
	a.search.searchInput.Focus()
}

// palette is ⌘K: M3 SearchView with category FilterChips and keyboard navigation.
func (a *App) palette() {
	if !a.pal.open {
		// Closed by the dialog itself (Escape, a click outside).
		a.search.query, a.pal.filter = "", ""
		return
	}
	p := a.p
	a.send(a.C.Search(strings.TrimSpace(a.search.query)))
	sessions, actions := a.palOpts()
	files, hits := a.palFiles(), a.palHits()
	switch a.pal.filter {
	case "sessions":
		actions, files, hits = nil, nil, nil
	case "actions":
		sessions, files, hits = nil, nil, nil
	case "files":
		sessions, actions, hits = nil, nil, nil
	case "messages":
		sessions, actions, files = nil, nil, nil
	}
	all := append(append(append(append([]opt(nil), sessions...), actions...), files...), hits...)
	a.pal.sel = max(0, min(a.pal.sel, len(all)-1))
	choose := func(i int) {
		a.pal.open, a.search.query, a.pal.filter = false, "", ""
		all[i].run()
	}
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep a.pal.open in a *ui.Signal and pass it
	ui.DialogBase(a.boolSig(&a.pal.open), func(backdrop, panel ui.Element) {
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Justify is an attribute now: put s.Justify(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		backdrop.Style(style.Background(p.Scrim)).Style(style.Justify(style.Start)).Style(style.Padding(72, 16, 16, 16))
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): .Clip is an attribute now: put s.Overflow(s.Clip) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		panel.Style(a.enter(animFast, style.Opacity(0), style.Y(-8), style.Scale(.98)), style.Width(580)).Style(style.MaxWidth(style.Percent(100))).Style(style.Radius(24)).Style(style.Background(p.SurfaceContainerHigh)).
			Style(style.Overflow(style.Clip)).Label(locales.CommandPalette())
		elevation3(panel, p)
		panel.Children(func() {
			// TODO(mygo 1.0): .BorderColor(p.OutlineVariant.Alpha(.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Height(56), style.Padding(0, 20), style.Gap(12), style.Align(style.Center), style.BorderColor(p.OutlineVariant.Alpha(.20)), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				sym("search", 18, p.OnSurfaceVariant)
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.search.query in a *ui.Signal and pass it
				// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
				a.textInput(&a.search.query).Placeholder(locales.PalettePlaceholder()).
					OnTextKey(func(k ui.TextKey) bool {
						a.search.query = k.Text()
						switch {
						case k.Key == ui.KeyDown && k.Mods == 0:
							if len(all) > 0 {
								a.pal.sel = (a.pal.sel + 1) % len(all)
								a.pal.scroll = true
							}
						case k.Key == ui.KeyUp && k.Mods == 0:
							if len(all) > 0 {
								a.pal.sel = (a.pal.sel + len(all) - 1) % len(all)
								a.pal.scroll = true
							}
						case k.Key == ui.KeyEnter && (k.Mods == 0 || k.Mods == ui.Cmd):
							if len(all) > 0 {
								choose(a.pal.sel)
							}
						case k.Key == ui.KeyW && k.Mods == ui.Cmd:
							a.pal.open, a.search.query, a.pal.filter = false, "", ""
						default:
							if k.Key != ui.KeyEnter {
								a.pal.sel = 0
							}
							return false
						}
						return true
					}).Label(locales.Search()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(16), style.TextColor(p.OnSurface), style.Grow(1), style.SingleLine(true)).Ref(a.autoFocus(&a.search.searchInput))

			})
			// TODO(mygo 1.0): .BorderColor(p.OutlineVariant.Alpha(.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Height(42), style.Padding(0, 16), style.Gap(6), style.Align(style.Center), style.BorderColor(p.OutlineVariant.Alpha(.20)), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				chips := []struct{ id, label string }{
					{"", locales.FilterAll()},
					{"sessions", locales.Sessions()},
					{"actions", locales.Actions()},
					{"files", locales.Files()},
					{"messages", locales.PaletteMessages()},
				}
				for _, ch := range chips {
					on := a.pal.filter == ch.id
					cb := ui.ButtonBase().Key("pal-filter:"+ch.id).Style(style.Direction(style.Horizontal), style.Height(28), style.Padding(0, 10), style.Gap(4), style.Radius(10), style.Align(style.Center)).
						Label(ch.label).Checked(on).KeepFocus()
					m3Focus(cb, p)
					fg, weight := p.OnSurfaceVariant, 500
					if on {
						m3State(cb, p, p.SecondaryContainer, true)
						fg, weight = p.OnSecondaryContainer, 600
					} else {
						m3State(cb, p, p.SurfaceContainerHighest, false)
					}
					cb.Children(func() {
						if on {
							sym("check", 12, fg)
						}
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(ch.label).Style(style.FontSize(12), style.FontWeight(style.Weight(weight)), style.TextColor(fg), style.SingleLine(true))
					})
					// TODO(mygo 1.0): this handler changes a.pal.filter, a.pal.sel, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					cb.OnClick(func() {
						defer a.touch()
						a.pal.filter = ch.id
						a.pal.sel = 0
					})
				}
			})
			a.scrollView().Style(style.MaxHeight(380)).Children(func() {
				i := 0
				section := func(name string, opts []opt) {
					if len(opts) == 0 {
						return
					}
					ui.Column().Style(style.Padding(8, 10, 4, 10)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(name).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(p.OnSurfaceVariant), style.Margin(4, 10, 4, 10))
						for _, o := range opts {
							a.palRow(o, i, choose)
							i++
						}
					})
				}
				section(locales.Sessions(), sessions)
				section(locales.Actions(), actions)
				section(locales.Files(), files)
				section(locales.PaletteMessages(), hits)
				if len(all) == 0 {
					emptyState(p, "search", locales.PaletteNoMatches(), "", nil)
				}
				ui.Box().Style(style.Height(8))
			})
		})
	})
	if !a.pal.open {
		a.search.query, a.pal.filter = "", ""
	}
}

// palRow is one row, the query's match in it bold.
func (a *App) palRow(o opt, i int, choose func(int)) {
	p := a.p
	b := ui.ButtonBase().Key(fmt.Sprintf("pal:%d", i)).Style(style.Direction(style.Horizontal), style.Height(38), style.Padding(0, 12), style.Gap(10), style.Radius(12), style.Align(style.Center)).Label(o.label)
	m3Focus(b, p)
	fg, sub := p.OnSurface, p.OnSurfaceVariant
	if i == a.pal.sel {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(p.SecondaryContainer))
		fg = p.OnSecondaryContainer
		if a.pal.scroll {
			// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
			b.ScrollIntoView(ui.ScrollIntoViewOptions{})
			a.pal.scroll = false
		}
	} else {
		m3State(b, p, style.Color{}, false)
	}
	b.OnClick(func() {
		defer a.touch()
		choose(i)
	})
	b.Children(func() {
		ui.Box().Style(style.Width(18), style.Align(style.Center), style.Justify(style.Center)).Children(func() { sym(o.icon, 16, sub) })
		ui.Row().Style(style.Shrink(1), style.MinWidth(0)).Children(func() {
			pre, hit, post := split(o.label, a.search.query)
			text := func(s string, weight int) {
				if s != "" {
					// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					t := ui.Text(s).Style(style.FontSize(14), style.FontWeight(style.Weight(weight)), style.TextColor(fg), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).PreserveSpaces()
					if o.mono {
						// TODO(mygo 1.0): .FontSize is an attribute now: put s.FontSize(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
						t.Style(style.Font("monospace")).Style(style.FontSize(13))
					}
				}
			}
			text(pre, 400)
			text(hit, 600)
			text(post, 400)
		})
		if o.sub != "" {
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(o.sub).Style(style.FontSize(13), style.TextColor(sub), style.SingleLine(true), style.Ellipsis("…"), style.NoShrink(true), style.MaxWidth(160))
		}
		ui.Spacer()
		kbd := o.kbd
		if i == a.pal.sel {
			kbd = "⏎"
		}
		if kbd != "" {
			// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(kbd).Style(style.FontSize(12), style.TextColor(sub), style.NoShrink(true))
		}
	})
}

// split cuts s around the first match of q, ignoring case.
func split(s, q string) (pre, hit, post string) {
	q = strings.TrimSpace(q)
	if q == "" {
		return s, "", ""
	}
	i := strings.Index(strings.ToLower(s), strings.ToLower(q))
	if i < 0 || len(strings.ToLower(s)) != len(s) {
		return s, "", ""
	}
	return s[:i], s[i : i+len(q)], s[i+len(q):]
}
