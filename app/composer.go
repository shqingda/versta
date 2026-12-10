package app

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/llm"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

func effortLabel(effort string) string {
	switch effort {
	case "minimal":
		return locales.EffortMinimal()
	case "low":
		return locales.EffortLow()
	case "medium":
		return locales.EffortMedium()
	case "high":
		return locales.EffortHigh()
	case "xhigh":
		return locales.EffortXhigh()
	}
	return locales.EffortDefault()
}

// composer is a docked Material Design 3 Tonal container below the transcript
// (centered on the empty canvas when a workspace has nothing to show yet).
func (a *App) composer() {
	dock := ui.Row().Key("dock").Style(s.NoShrink(true), s.Justify(s.Center), s.Padding(4, 24, 14, 24))
	a.placeHero(dock)
	dock.Children(func() {
		ui.Column().Style(s.Grow(1), s.MaxWidth(columnWidth)).Children(func() { a.dock() })
	})
	if h := dock.Bounds().H; h > 0 {
		a.side.dockH = h
	}
}

func (a *App) dock() {
	p := a.p
	a.takeBack()
	a.rewindMenu()
	a.mentionMenu()
	a.slashMenu()
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.C.Queued) > 0 {
		// TODO(mygo 1.0): .Background(p.SurfaceContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Margin(0, 18, -1, 18), s.Background(p.SurfaceContainer), s.Overflow(s.Clip), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: easeStandard}, Size: true}), s.Radius(16, 16, 0, 0)).
			Children(func() { a.queue() })
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.err != "" {
		// TODO(mygo 1.0): .Background(p.ErrorContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		ui.Row().Key("composer-err").Style(a.enter(ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, s.Opacity(0), s.Y(4)), s.Gap(6), s.Margin(0, 0, 8, 0), s.Padding(6, 12), s.Radius(10), s.Background(p.ErrorContainer), s.Justify(s.Center), s.Align(s.Center)).
			Children(func() {
				sym("alert-circle", 14, p.OnErrorContainer)
				// TODO(mygo 1.0): .TextColor(p.OnErrorContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(a.err).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.OnErrorContainer), s.MinWidth(0)).Selectable()
				// TODO(mygo 1.0): this handler changes a.err, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				a.iconPill("dismiss-error", "x", locales.Close()).Style(s.Width(24), s.Height(24)).OnClick(func() {
					defer a.touch()
					a.err = ""
				})
			})
	}
	a.box()
}

func (a *App) queue() {
	p := a.p
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i, q := range a.C.Queued {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		row := ui.Row().Key("q:"+q.ID).Style(a.enter(ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}, s.Opacity(0), s.Y(10)), s.Height(36), s.Padding(0, 6, 0, 12), s.Gap(8), s.Align(s.Center))
		if i > 0 {
			// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
			row.Style(s.BorderWidth(1, 0, 0, 0)).Style(s.BorderColor(p.OutlineVariant))
		}
		row.Children(func() {
			if q.Steer {
				sym("arrow-up", 14, p.Primary)
			} else {
				sym("corner-down-right", 14, p.OnSurfaceVariant)
			}
			words := ui.ButtonBase().Key("edit:"+q.ID).Style(s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Height(26), s.Align(s.Center), s.Justify(s.Start)).
				Label(client.QueuedLabel(q)).Disabled(q.Images > 0)
			if q.Images == 0 {
				words.Tooltip(locales.EditQueued())
			}
			words.Children(func() {
				col := p.OnSurfaceVariant
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				hov := col
				if q.Images == 0 {
					hov = p.OnSurface
					words.Group()
				}
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(client.QueuedLabel(q)).Style(s.FontSize(13.5), s.TextColor(col), s.GroupHover(s.TextColor(hov)), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
			})
			words.OnClick(func() {
				defer a.touch()
				cmds, err := a.C.Unqueue(q.ID)
				if a.do(cmds, err); err == nil {
					a.putBack(q.Text)
				}
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if q.Steer {
				// TODO(mygo 1.0): .TextColor(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.SteerSoon()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.Primary), s.SingleLine(true), s.NoShrink(true))
			} else if a.clicked(a.textButton("now:"+q.ID, locales.SendNow())) {
				a.do(a.C.SendNow(q.ID))
			}
			a.iconPill("unq:"+q.ID, "x", locales.Unqueue()).OnClick(func() {
				defer a.touch()
				a.do(a.C.Unqueue(q.ID))
			})
		})
	}
}

func (a *App) box() {
	p := a.p
	dockBg := p.SurfaceContainerLow
	if p.Dark {
		dockBg = p.SurfaceContainerHigh
	}
	// TODO(mygo 1.0): .Background(dockBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Column().Style(s.Radius(22), s.Background(dockBg), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}))
	box.OnFileDrop(func(files []string) {
		a.dragOver = false
		a.attachPaths(files)
		a.touch()
	})
	box.OnFileDragOver(func(over bool) {
		if a.dragOver != over {
			a.dragOver = over
			a.touch()
		}
	})
	dragOver := a.dragOver
	if dragOver {
		box.Style(s.Shadow(s.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1.5, Color: p.Primary.Alpha(.55), Inset: true}))
	}
	box.Children(func() {
		a.attachedRow()
		ui.Column().Style(s.Padding(14, 16, 12, 16)).Children(func() { a.words(dragOver) })
	})
}

func (a *App) attachedRow() {
	p := a.p
	has := len(a.attached) > 0 || len(a.mentionSessions) > 0
	ui.Column().Key("attached").Style(s.Overflow(s.Clip), ui.Animate(&ui.Transition{Animation: animStandard, Size: true})).
		Children(func() {
			if !has {
				return
			}
			// TODO(mygo 1.0): .BorderColor(p.OutlineVariant.Alpha(.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Wrap(true), s.Gap(6), s.Padding(10, 16, 10, 16), s.Align(s.Center), s.BorderColor(p.OutlineVariant.Alpha(.20)), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.Attached()).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true), s.Margin(0, 2, 0, 0))
				a.sessionTokens()
				a.attachmentTokens()
			})
		})
}

// token renders an M3 InputChip for an attached file or referenced session.
func (a *App) token(key, icon string, thumb ui.ImageSource, label string) ui.Element {
	p := a.p
	var rm ui.Element
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key(key).Style(s.Height(26), s.Padding(0, 2, 0, 8), s.Gap(5), s.Radius(10), s.Background(p.SurfaceContainerHighest), s.Align(s.Center), s.MaxWidth(240)).Children(func() {
		switch {
		case thumb != nil:
			ui.Box().Style(s.Width(18), s.Height(18), s.Radius(4), s.Overflow(s.Clip), s.NoShrink(true)).Children(func() {
				ui.Image(func() ui.ImageSource { return thumb }).Fit(ui.Cover).Style(s.Width(18), s.Height(18))
			})
		case icon != "":
			sym(icon, 13, p.OnSurfaceVariant)
		}
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.OnSurface), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		rm = ui.ButtonBase().Key(key+":x").Style(s.Width(22), s.Height(22), s.Radius(6), s.Align(s.Center), s.Justify(s.Center)).KeepFocus().Label(locales.AttachRemove(label))
		m3Focus(rm, p)
		m3State(rm, p, s.Transparent, false)
		rm.Children(func() { sym("x", 11, p.OnSurfaceVariant) })
	})
	return rm
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
func (a *App) words(dragOver bool) {
	p := a.p
	if dragOver {
		ui.Row().Style(s.Gap(6), s.Padding(2, 4, 8, 4), s.Align(s.Center)).Children(func() {
			sym("plus", 15, p.Primary)
			// TODO(mygo 1.0): .TextColor(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.DropToAttach()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.Primary))
		})
	}
	if a.recall != "" {
		a.draft, a.recall, a.toEnd = a.recall, "", true
	}
	sug := a.activeSuggestion()
	ui.Row().Style(s.Align(s.Start), s.Gap(8)).Children(func() {
		// TODO(mygo 1.0): ui.TextAreaBase takes a signal in 1.0, not a pointer: keep a.draft in a *ui.Signal and pass it
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		area := ui.TextAreaBase(a.strSig(&a.draft))
		// The area is made again with the window: it takes the caret
		// where the last one had it, unless the app moves it.
		if prev := a.composerArea; prev != nil {
			if st, en := prev.TextSelection(); st >= 0 {
				area.SetTextSelection(st, en)
			}
		}
		a.composerArea = area
		a.keepFocus(area.Element, &a.draft)
		if a.toEnd {
			n := len([]rune(a.draft))
			area.SetTextSelection(n, n)
			a.toEnd = false
		}
		if pl := a.mention.place; pl > 0 {
			area.SetTextSelection(pl-1, pl-1)
			a.mention.place = 0
		}
		if _, caret := area.TextSelection(); caret != a.mention.caret {
			a.mention.caret = caret
		}
		area.Lines(1, 10).Placeholder(a.composerPlaceholder()).OnTextKey(a.composerKey).OnPaste(func(string) bool { return a.paste() }).
			OnChange(a.touchText).
			TextRanges(a.draftMarks())
		el := area.Style(s.Grow(1), s.MinWidth(0), s.Padding(2, 2, 10, 2), s.PlaceholderColor(p.OnSurfaceVariant), s.TextColor(p.OnSurface), s.FontSize(14), s.LineHeight(1.5)).
			Ref(a.autoFocus(&a.composerInput))
		a.hero.words = a.lastBounds("words", el)
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if sug != "" {
			// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			sb := ui.ButtonBase().Key("accept-sug").Style(s.Height(24), s.Padding(0, 8), s.Margin(2, 0, 0, 0), s.Radius(8), s.Background(p.SurfaceContainerHigh), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).
				Label(locales.AcceptSuggestion()).Tooltip(locales.AcceptSuggestion())
			m3Focus(sb, p)
			m3State(sb, p, p.SurfaceContainerHigh, false)
			sb.Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("⇥ Tab").Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true))
			})
			// TODO(mygo 1.0): this handler changes a.draft, a.toEnd, a.C.Suggestion, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			sb.OnClick(func() {
				defer a.touch()
				a.draft, a.toEnd, a.C.Suggestion = sug, true, ""
				a.composerInput.Focus()
			})
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, ok := a.command(); ok {
		ui.Row().Style(s.Height(26), s.Gap(6), s.Align(s.Center), s.Padding(0, 2), s.NoShrink(true)).Children(func() {
			sym("terminal-2", 14, p.Primary)
			// TODO(mygo 1.0): .TextColor(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RunsInTerminal()).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.Primary), s.SingleLine(true))
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.noImages() {
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.NoImageSupport()).Style(s.FontSize(12.5), s.TextColor(p.OnSurfaceVariant), s.Margin(0, 0, 4, 2))
	}
	cur := a.C.Current
	ui.Row().Style(s.Height(36), s.Gap(6), s.Padding(4, 0, 0, 0), s.Align(s.Center)).Children(func() {
		a.iconPill("attach", "plus", locales.AttachAdd()).OnClick(func() {
			defer a.touch()
			a.choose()
		})
		if cur != nil {
			a.agentPill()
			a.modelPill(cur.Model)
		}
		ui.Spacer()
		if cur != nil {
			a.modePill(modeName(cur.Mode))
			a.contextRing()
		}
		a.goButton()
	})
}

func (a *App) activeSuggestion() string {
	if a.settings().NoSuggestions || a.C.Current == nil || a.C.Busy || len(a.C.Approvals) > 0 {
		return ""
	}
	if strings.TrimSpace(a.draft) != "" || len(a.attached) > 0 || len(a.mentionSessions) > 0 {
		return ""
	}
	return strings.TrimSpace(a.C.Suggestion)
}

func (a *App) composerPlaceholder() string {
	switch {
	case a.questionFirst():
		return locales.ComposerAnswerPlaceholder()
	case len(a.C.Approvals) > 0:
		return locales.ComposerDenyPlaceholder()
	case a.C.Busy:
		return locales.ComposerQueuePlaceholder()
	case a.activeSuggestion() != "":
		return a.activeSuggestion()
	default:
		return locales.ComposerPlaceholder()
	}
}

func (a *App) ready() bool {
	return strings.TrimSpace(a.draft) != "" || len(a.attached) > 0 || len(a.mentionSessions) > 0
}

func (a *App) submit() {
	trimmed := strings.TrimSpace(a.draft)
	if trimmed == "/btw" || strings.HasPrefix(trimmed, "/btw ") {
		q := strings.TrimSpace(strings.TrimPrefix(trimmed, "/btw"))
		a.draft = ""
		if q == "" {
			a.openSideAsk()
		} else {
			a.sendSideAsk(q)
		}
		return
	}
	if cmd, ok := a.command(); ok {
		if a.C.Busy {
			a.err = locales.ShellWhileBusy()
			return
		}
		cmds, err := a.C.Shell(cmd)
		if a.do(cmds, err); err == nil {
			a.draft = ""
		}
		return
	}
	a.send1(a.C.Prompt)
}

func (a *App) command() (string, bool) {
	cmd, ok := strings.CutPrefix(strings.TrimSpace(a.draft), "!")
	return strings.TrimSpace(cmd), ok && len(a.attached) == 0
}

func (a *App) steer() { a.send1(a.C.Steer) }

func (a *App) send1(send func(string, ...llm.Image) ([]proto.Command, error)) {
	if !a.ready() {
		return
	}
	text, images := a.prompt()
	cmds, err := send(text, images...)
	a.do(cmds, err)
	if err == nil {
		a.draft, a.attached, a.mentionSessions = "", nil, nil
	}
}

func (a *App) takeBack() {
	cur := a.C.Current
	if cur == nil || len(a.C.Returned[cur.ID]) == 0 {
		return
	}
	back := strings.Join(a.C.Returned[cur.ID], "\n\n")
	delete(a.C.Returned, cur.ID)
	a.putBack(back)
}

func (a *App) putBack(text string) {
	if strings.TrimSpace(a.draft) != "" {
		text += "\n\n" + a.draft
	}
	a.draft, a.toEnd = text, true
}

func (a *App) iconPill(key, symbol, tip string) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key("pill:"+key).Style(s.Width(32), s.Height(32), s.Radius(10), s.Align(s.Center), s.Justify(s.Center)).Label(tip).Tooltip(tip).KeepFocus()
	m3Focus(b, p)
	m3State(b, p, s.Transparent, false)
	b.Children(func() { sym(symbol, 18, p.OnSurfaceVariant) })
	return b
}

func (a *App) pill(key, symbol, label string, chevron bool) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key("pill:"+key).Style(s.Direction(s.Horizontal), s.Height(30), s.Padding(0, 10), s.Gap(5), s.Radius(10), s.Align(s.Center)).Label(label)
	m3Focus(b, p)
	m3State(b, p, s.Transparent, false)
	b.Children(func() {
		if symbol != "" {
			sym(symbol, 15, p.OnSurfaceVariant)
		}
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(13.5), s.FontWeight(500), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true))
		if chevron {
			sym("chevron-down", 12, p.OnSurfaceVariant)
		}
	})
	return b
}

// goButton renders a 36dp M3 Filled IconButton for sending or stopping a turn.
func (a *App) goButton() {
	p := a.p
	b := ui.ButtonBase().Key("go").Style(s.Width(36), s.Height(36), s.Radius(18), s.Align(s.Center), s.Justify(s.Center), s.Margin(0, 0, 0, 4), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Colors: true})).KeepFocus()
	m3Focus(b, p)
	glyph := func(stop bool, fg s.Color) {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		ui.Box().Style(a.enterAs(stop, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}, s.Opacity(0), s.Scale(.6)), s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).
			Key(stop).Children(func() {
			if stop {
				ui.Box().Style(s.Width(12), s.Height(12), s.Radius(3), s.Background(fg))
			} else {
				sym("arrow-up", 19, fg)
			}
		})
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case a.C.Busy && !a.ready():
		bg := p.ErrorContainer
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hov, prs := bg.MixOklab(p.OnErrorContainer, .08), bg.MixOklab(p.OnErrorContainer, .12)
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Label(locales.Stop()).Tooltip(locales.StopEsc()).Style(s.Background(bg), s.Hover(s.Background(hov)), s.Pressed(s.Background(prs))).Children(func() {
			glyph(true, p.OnErrorContainer)
			if len(a.C.Approvals) == 0 {
				ui.Box().Style(s.Position(s.Absolute), s.Left(-2), s.Top(-2), s.Width(40), s.Height(40)).Children(func() { spinner(p, 40) })
			}
		})
		b.OnClick(func() {
			defer a.touch()
			a.do(a.C.Cancel())
		})
	case !a.ready() || !a.C.CanAct():
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Label(locales.Send()).Style(s.Background(p.SurfaceContainerHighest)).Children(func() {
			glyph(false, p.OnSurfaceVariant.Alpha(.55))
		})
	default:
		bg := p.Primary
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hov, prs := bg.MixOklab(p.OnPrimary, .08), bg.MixOklab(p.OnPrimary, .14)
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Label(locales.Send()).Style(s.Background(bg), s.Hover(s.Background(hov)), s.Pressed(s.Background(prs))).Children(func() { glyph(false, p.OnPrimary) })
		b.OnClick(func() {
			defer a.touch()
			a.submit()
		})
	}
}

func (a *App) textButton(key, label string) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key(key).Style(s.Direction(s.Horizontal), s.Height(26), s.Padding(0, 10), s.Radius(8), s.Align(s.Center), s.NoShrink(true)).Label(label)
	m3Focus(b, p)
	m3State(b, p, s.Transparent, false)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.Primary), s.SingleLine(true))
	})
	return b
}
