package app

import (
	"fmt"
	"hash/fnv"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
)

const columnWidth = 660

// tools is how a tool call shows: its symbol and verb.
// toolInfo is how a tool shows in the transcript.
type toolInfo struct{ symbol, verb string }

// toolFor looks up a built-in tool by name.
func toolFor(name string) (toolInfo, bool) {
	t, ok := tools[name]
	return toolInfo{t.symbol, func() string {
		if ok {
			return t.verb()
		}
		return ""
	}()}, ok
}

var tools = map[string]struct {
	symbol string
	verb   func() string
}{
	"read_file":   {"file-text", locales.ToolRead},
	"write_file":  {"file-pencil", locales.ToolWrite},
	"edit_file":   {"pencil", locales.ToolEdit},
	"list_dir":    {"folder", locales.ToolList},
	"search":      {"search", locales.ToolSearch},
	"shell":       {"terminal-2", locales.ToolRun},
	"git_status":  {"git-branch", func() string { return "git status" }},
	"git_diff":    {"plus-minus", func() string { return "git diff" }},
	"skill":       {"sparkles", locales.ToolSkill},
	"web_fetch":   {"world", locales.ToolWebFetch},
	"web_search":  {"world", locales.ToolWebSearch},
	"memory":      {"brain", locales.ToolMemory},
	"diagnostics": {"alert-circle", locales.ToolDiagnostics},
	"lsp":         {"file-search", locales.ToolLsp},
	"preview":     {"world", locales.ToolPreview},
	"browser":     {"world", locales.Browser},
	"computer":    {"device-laptop", locales.ComputerUse},
	"update_plan": {"list-check", locales.ToolPlan},
	"ask_user":    {"message", locales.ToolAsk},
	"task":        {"subtask", locales.ToolTask},
	"run_tasks":   {"hierarchy-3", locales.ToolTasks},
}

// modeName names a permission mode.
func modeName(mode string) string {
	switch mode {
	case "ask":
		return locales.ModeAsk()
	case "auto":
		return locales.ModeAuto()
	case "full":
		return locales.ModeFull()
	}
	return mode
}

func (a *App) bar() {
	p := a.p
	ui.Row().Style(style.Height(sheetBar), style.NoShrink(true), style.Padding(0, 12, 0, 14), style.Gap(10), style.Align(style.Center)).
		DragWindow().Children(func() {
		if a.side.noSide {
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			if exp := a.iconButtonSized("side-expand", "layout-sidebar-left-expand", locales.ShowSidebar(), 18); a.clicked(exp) {
				a.toggleSide()
			}
		}
		cur := a.C.Current
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if cur == nil {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(phaseText(a.C.Phase)).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(p.OnSurfaceVariant))
			return
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !a.helloShown() {
			if a.renaming == cur.ID && a.renameIn == "bar" {
				a.renameInput(*cur).Style(style.FontSize(15), style.FontWeight(600), style.MaxWidth(360))
			} else {
				t := ui.ButtonBase().Key("bar-title").Style(style.Direction(style.Horizontal), style.MinWidth(0), style.Shrink(1), style.Padding(4, 10), style.Margin(0, 0, 0, -6), style.Radius(10)).
					Label(locales.Rename()).Tooltip(locales.Rename())
				m3Focus(t, p)
				m3State(t, p, style.Transparent, false)
				t.OnClick(func() {
					defer a.touch()
					a.rename(*cur, "bar")
				})
				t.Children(func() {
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title(*cur)).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
				})
			}
		}
		a.workspaceCapsule(cur)
		ui.Spacer()
		a.reviewToggle()
	})
}

func (a *App) transcript() {
	c := ui.Current()
	p := a.p
	if len(a.C.Entries) == 0 && len(a.C.Approvals) == 0 {
		a.listShown = nil
		if a.C.Current != nil {
			delete(a.lists, a.C.Current.ID)
		}
		a.empty()
		return
	}
	items := a.items()
	if a.C.Older {
		items = append([]item{{older: true}}, items...)
	}
	a.seek(items)
	a.findIn(items)
	hit := a.hit()
	st := a.transcriptList()
	st.Key = func(i int) any {
		if i < len(items) {
			return items[i].key()
		}
		return "running"
	}
	st.FollowEnd = true
	a.md.Theme = mdTheme(p, c.Theme())
	a.md.CodeBlock = a.codeBlock
	n := len(items)
	if a.thinking() {
		n++
	}
	ui.Box().Key("transcript-wrap").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		a.list(st, n, func(i int) {
			row := ui.Row().Style(style.Justify(style.Center), style.Padding(0, 28))
			row.Children(func() {
				col := ui.Column().Style(style.Grow(1), style.MaxWidth(columnWidth))
				if i == hit {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): .Margin is an attribute now: put s.Margin(…) in the element's Style, given a signal or a function of the state
					col.Style(style.Margin(-4, -10, -4, -10)).Style(style.Padding(4, 10, 4, 10)).Style(style.Radius(12)).Style(style.Background(p.PrimaryContainer.Alpha(.45)))
				}
				col.Children(func() {
					if i >= len(items) {
						a.turn(true, func() { a.running() })
						return
					}
					it := items[i]
					switch {
					case it.older:
						a.olderRow()
					case it.ap != nil:
						a.waitTurn(func() { a.ask(*it.ap) })
					case it.fold != nil:
						a.turn(it.live, func() { a.fold(it.fold) })
					case it.work != nil:
						a.turn(false, func() { a.work(it.work, it.done) })
					case it.sum:
						a.turn(false, func() { a.summary(it.done) })
					default:
						a.entry(it.e, it.live)
					}
				})
			})
		}).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(18, 0, 18, 0))
		shown := a.listShown == st
		a.listShown = st
		if len(items) > 0 && shown && !st.AtEnd() {
			a.scrollBottomPill()
		}
	})
}

func (a *App) scrollBottomPill() {
	p := a.p
	ui.Row().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Bottom(14), style.Justify(style.Center), style.ZIndex(15)).PassThrough(true).Children(func() {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		b := ui.ButtonBase().Key("scroll-bottom").Style(a.enter(ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0), style.Y(10), style.Scale(.92)), style.Direction(style.Horizontal), style.Height(34), style.Padding(0, 14), style.Gap(6), style.Radius(17), style.Align(style.Center)).Label(locales.ScrollToBottom()).Tooltip(locales.ScrollToBottom())
		m3Focus(b, p)
		m3State(b, p, p.SurfaceContainerHigh, false)
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		b.Style(style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.RGBA(0, 0, 0, .08)}))
		b.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.C.Busy {
				// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(3.5), style.Background(p.Primary))
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.ScrollToBottom()).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.OnSurface), style.SingleLine(true))
			sym("chevron-down", 14, p.OnSurfaceVariant)
		})
		b.OnClick(func() {
			defer a.touch()
			a.transcriptList().ScrollToEnd()
		})
	})
}

// thinking is a running turn whose last row shows nothing moving: no
// text streaming in, no tool running, no approval waiting.
func (a *App) thinking() bool {
	if !a.C.Busy || len(a.C.Approvals) > 0 {
		return false
	}
	if n := len(a.C.Entries); n > 0 {
		e := a.C.Entries[n-1]
		if !e.Done && (e.Role == client.Assistant || e.Role == client.Tool || e.Role == client.Thinking) {
			return false
		}
	}
	return true
}

// liveFrom is the first entry of the running turn, -1 when none runs.
func (a *App) liveFrom() int {
	if !a.C.Busy {
		return -1
	}
	for i := len(a.C.Entries) - 1; i >= 0; i-- {
		if a.C.Entries[i].Role == client.User {
			return i + 1
		}
	}
	return 0
}

// turn indents what the agent did 14 points, behind a 2-point rail that
// the running turn lights, with a pulse running down it.
func (a *App) turn(live bool, content func()) {
	a.turnRail(live, false, content)
}

// waitTurn is a turn waiting on the user: its rail is lit and still, as
// what waits does not move while nothing happens, and the window is not
// redrawn for as long as the question stands.
func (a *App) waitTurn(content func()) {
	a.turnRail(true, true, content)
}

func (a *App) turnRail(live, still bool, content func()) {
	p := a.p
	ui.Row().Style(style.Align(style.Stretch)).Children(func() {
		rail := ui.Box().Style(style.Width(2.5), style.Radius(1.25), style.NoShrink(true), style.Overflow(style.Clip))
		if live {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if still || len(a.C.Approvals) > 0 || a.reduceMotion() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				rail.Style(style.Background(p.Primary.Alpha(.5)))
			} else {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				rail.Style(style.Background(p.PrimaryContainer))
				// TODO(mygo 1.0): animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)
				// As in 0.x, each rail runs its own pulse from when it came,
				// and goes on where it was when the window is made again.
				pulse := a.loopSince(fmt.Sprint(a.site()), 2200*time.Millisecond, ui.EaseInOut)
				rail.Children(func() {
					ui.Box().Style(style.Position(style.Absolute), style.Left(0),
						style.Top(func() style.Length { return style.Px(rail.LayoutBounds().H * (pulse()*1.4 - .4)) }),
						style.Width(2.5), style.Height(style.Percent(40)),
						ui.GradientFill(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: p.Primary.Alpha(0), At: 0}, {Color: p.Primary, At: .5}, {Color: p.Primary.Alpha(0), At: 1}}}))
				})
			}
		}
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Padding(0, 0, 0, 14)).Children(content)
	})
}

func (a *App) running() {
	p := a.p
	ui.Row().Style(style.Height(30), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.reduceMotion() {
			// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(p.Primary))
		} else {
			spinner(p, 14)
		}
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.ThinkingNow()).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.OnSurfaceVariant))
	})
}

func (a *App) empty() {
	p := a.p
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(0, 28, 60, 28)).Children(func() {
		switch {
		case a.C.Phase == client.Disconnected:
			subtitle := locales.KernelDisconnectedHint()
			if a.C.Err != "" {
				subtitle = a.C.Err + "\n" + subtitle
			}
			var action func()
			if a.reconnect != nil {
				action = func() {
					a.pushButton("reconnect-kernel", locales.Reconnect()).OnClick(func() {
						defer a.touch()
						a.reconnect()
					})
				}
			}
			emptyState(p, "plug-connected-x", locales.KernelDisconnected(), subtitle, action)
		case a.C.Phase != client.Ready:
			emptyState(p, "clock", phaseText(a.C.Phase)+"…", "", nil)
		case a.C.Current == nil:
			emptyState(p, "message-plus", locales.StartNewSession(), "", func() {
				a.pushButton("empty-new-session", locales.NewSession()).OnClick(func() {
					defer a.touch()
					a.do(a.C.NewSession())
				})
			})
		default:
			a.hello()
		}
	})
}

func (a *App) entry(e *client.Entry, live bool) {
	c := ui.Current()
	p := a.p
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch e.Role {
	case client.User:
		// Right-aligned user message column (Antigravity-style): attached
		// images above the text bubble, and hover actions (copy / rewind)
		// right-aligned directly below the bubble.
		msg := ui.Column().Style(style.Margin(4, 0, 12, 0), style.Align(style.End), style.Gap(4))
		msg.ContextMenu(a.menuBuild(func(m *ui.Menu) {
			if e.Text != "" {
				m.Item(locales.Copy()).OnClick(func() {
					defer a.touch()
					c.WriteClipboard(e.Text)
					a.flash("check", locales.Copy())
				})
			}
			if a.rewindable(e) {
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if e.Text != "" {
					m.Item(locales.EditAndResend()).OnClick(func() {
						defer a.touch()
						a.editAndResend(a.C.Turns[e.Turn].Seq, e.Text)
					})
				}
				m.Item(locales.RewindTo()).OnClick(func() {
					defer a.touch()
					seq := a.C.Turns[e.Turn].Seq
					text := e.Text
					if text == "" {
						text = locales.ImagesPlaceholder(len(e.Images))
					}
					a.openRewindAt(seq, text)
				})
			}
			m.Separator()
			m.EditItems()
		}))
		msg.Children(func() {
			if len(e.Images) > 0 {
				a.sentImages(e)
			}
			if e.Text != "" {
				bubbleBg := p.SurfaceContainerLow
				if p.Dark {
					bubbleBg = p.SurfaceContainerHigh
				}
				// TODO(mygo 1.0): .Background(bubbleBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(style.MaxWidth(style.Percent(80)), style.Padding(11, 16), style.Background(bubbleBg), style.Radius(18, 6, 18, 18)).Children(func() {
					a.userMessageText(e.Text)
				})
			}
			ts := ""
			if e.Turn >= 0 && e.Turn < len(a.C.Turns) {
				ts = a.msgTime(a.C.Turns[e.Turn].Start)
			}
			if ts != "" || e.Text != "" || a.rewindable(e) {
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				msg.Group()
				actVisible := false // shown by the group's hover, with no making
				ui.Row().Style(style.Gap(2), style.Align(style.Center)).Children(func() {
					if ts != "" {
						tbox := ui.Box().Style(style.Padding(0, 4)).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(ts).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
						})
						target := float32(0)
						if actVisible {
							target = 1
						}
						// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
						tbox.Style(reveal(target == 1))
					}
					if e.Text != "" {
						a.copyButton(e.Text, actVisible)
					}
					if a.rewindable(e) {
						if e.Text != "" {
							a.editResendButton(e, actVisible)
						}
						a.rewindButton(e, actVisible)
					}
				})
			}
		})
	default:
		if e.Typed {
			ui.Column().Style(style.Margin(2, 0, 10, 0)).Children(func() { a.card(e) })
			return
		}
		a.turn(live, func() { a.body(e) })
	}
}

func (a *App) userMessageText(text string) {
	p := a.p
	toks := refTokens(text, nil)
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(toks) == 0 {
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(style.FontSize(14.5), style.TextColor(p.OnSurface), style.LineHeight(1.55)).Selectable()
		return
	}
	blue := p.Primary
	var spans []ui.Span
	pos := 0
	for _, t := range toks {
		if t.start > pos {
			spans = append(spans, ui.Span{Text: text[pos:t.start], Style: style.Of(style.FontSize(14.5), style.TextColor(p.OnSurface))})
		}
		spans = append(spans,
			ui.Span{Text: text[t.start : t.start+1], Style: style.Of(style.FontSize(14.5), style.TextColor(blue.Alpha(.75)))},
			ui.Span{Text: text[t.start+1 : t.end], Style: style.Of(style.FontSize(14.5), style.TextColor(blue), style.FontWeight(600))},
		)
		pos = t.end
	}
	if pos < len(text) {
		spans = append(spans, ui.Span{Text: text[pos:], Style: style.Of(style.FontSize(14.5), style.TextColor(p.OnSurface))})
	}
	ui.Spans(spans).Style(style.LineHeight(1.55)).Selectable()
}

// body is what the agent did or said, without the rail of its turn.
func (a *App) body(e *client.Entry) {
	c := ui.Current()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch e.Role {
	case client.Assistant:
		msg := ui.Column().Style(style.Margin(4, 0, 6, 0))
		msg.Children(func() {
			if e.Done {
				markdown.View(e.Text, &a.md).ContextMenu(a.menuBuild(func(m *ui.Menu) {
					m.Item(locales.CopyReply()).OnClick(func() {
						defer a.touch()
						c.WriteClipboard(plain(e.Text))
					})
					m.Item(locales.CopyMarkdown()).OnClick(func() {
						defer a.touch()
						c.WriteClipboard(e.Text)
					})
					m.Separator()
					m.EditItems()
				}))
				// Action bar below finished assistant reply: last reply keeps quiet actions;
				// older replies and timestamps reveal on hover.
				p := a.p
				ts := a.msgTime(a.turnTimestamp(e.Turn))
				canRetry := a.canRetryTurn(e.Turn)
				isLast := a.isLastAssistant(e)
				act := ui.Row().Style(style.Margin(2, 0, 0, -6), style.Gap(2), style.Align(style.Center))
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				msg.Group()
				actHover := false // shown by the group's hover, with no making
				if !isLast {
					target := float32(0)
					if actHover {
						target = 1
					}
					// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
					// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
					act.Style(reveal(target == 1))
				}
				act.Children(func() {
					a.copyButton(e.Text, true)
					if canRetry {
						a.retryButton(e.Turn)
					}
					if ts != "" {
						tbox := ui.Box().Style(style.Padding(0, 6)).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(ts).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
						})
						target := float32(0)
						if actHover {
							target = 1
						}
						// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
						tbox.Style(reveal(target == 1))
					}
				})
			} else {
				markdown.Stream(a.streamSrc(e), a.streamDone, &a.md)
			}
		})
	case client.Tool:
		a.card(e)
	case client.Notice:
		a.note(e)
	case client.Thinking:
		a.thought(e)
	}
}

// noteIcons are the symbols of the notices, by what they are about.
var noteIcons = map[string]string{"fail": "alert-circle", "fallback": "arrows-exchange", "retry": "refresh",
	"stop": "player-stop", "limit": "player-pause", "compact": "history"}

// note is a notice as one line among the steps: a turn stopped or
// failed, moved to another account, retried, compacted. A compaction
// opens to the summary the model goes on from; a turn out of steps can
// go on.
func (a *App) note(e *client.Entry) {
	p := a.p
	icon, col := noteIcons[e.Note], p.OnSurfaceVariant
	if icon == "" {
		icon = "info-circle"
	}
	if e.Note == "fail" {
		col = p.Error
	}
	key := "note:" + strconv.Itoa(e.Key)
	open := a.opened[key]
	ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(2, 0, 6, 0)).Children(func() {
		row := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.MinHeight(28), style.Padding(0, 6), style.Margin(0, -6), style.Gap(8), style.Radius(8), style.Align(style.Center), style.MinWidth(0)).Label(e.Text).Disabled(e.Output == "")
		if e.Output != "" {
			m3Focus(row, p)
			m3State(row, p, style.Transparent, false)
		}
		// TODO(mygo 1.0): this handler changes a.opened[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			defer a.touch()
			a.transcriptList().HoldPlace()
			a.opened[key] = !open
		})
		row.Children(func() {
			ui.Box().Style(style.Width(16), style.Align(style.Center), style.Justify(style.Center)).Children(func() { sym(icon, 14, col) })
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(e.Text).Style(style.FontSize(13.5), style.TextColor(p.OnSurfaceVariant), style.MinWidth(0))
			if e.Output != "" {
				disclosureChevron(key, open, 10, p.OnSurfaceVariant)
			}
		})
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if e.Note == "limit" && a.last(e) && !a.C.Busy && a.clicked(a.textButton("go-on", locales.ContinueTurn())) {
			a.do(a.C.Prompt(locales.ContinueTurn()))
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if e.Note == "fail" && a.last(e) && !a.C.Busy && a.canRetryTurn(e.Turn) && a.clicked(a.textButton("retry-failed", locales.Retry())) {
			a.retryTurn(e.Turn)
		}
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if open {
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		ui.Text(e.Output).Style(a.enter(ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0)), style.FontSize(13.5), style.LineHeight(1.55), style.TextColor(p.OnSurfaceVariant), style.Padding(10, 12), style.Radius(12), style.Background(p.SurfaceContainerLow), style.Margin(0, 0, 8, 24)).Selectable()
	}
}

// last reports whether e is the session's last entry.
func (a *App) last(e *client.Entry) bool {
	n := len(a.C.Entries)
	return n > 0 && a.C.Entries[n-1] == e
}

// isLastAssistant reports whether e is the last assistant reply in the session.
func (a *App) isLastAssistant(e *client.Entry) bool {
	for i := len(a.C.Entries) - 1; i >= 0; i-- {
		if a.C.Entries[i].Role == client.Assistant {
			return a.C.Entries[i] == e
		}
	}
	return false
}

// step is a tool call: one line, its output under it once opened.
func (a *App) step(e *client.Entry) {
	p := a.p
	t, ok := toolFor(e.Text)
	if !ok {
		t.symbol, t.verb = "tool", e.Text
		if server, name, ok := mcpTool(e.Text); ok {
			t.symbol, t.verb = "plug", server+" · "+name
		}
	}
	open := a.opened[e.CallID]
	canOpen := e.Output != "" && !e.Skipped
	row := ui.ButtonBase().Key("step:"+e.CallID).Style(style.Direction(style.Horizontal), style.Height(28), style.Padding(0, 8), style.Margin(0, -8), style.Gap(8), style.Radius(8), style.Align(style.Center)).Label(t.verb + " " + e.Detail)
	if canOpen {
		m3Focus(row, p)
		m3State(row, p, style.Transparent, false)
	}
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	if a.clicked(row) && canOpen {
		a.transcriptList().HoldPlace()
		a.opened[e.CallID] = !open
	}
	row.Children(func() {
		ui.Box().Style(style.Width(16), style.Align(style.Center), style.Justify(style.Center)).Children(func() { sym(t.symbol, 14, p.OnSurfaceVariant) })
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(t.verb).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.NoShrink(true))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if e.Detail != "" {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			d := ui.Text(e.Detail).Style(style.FontSize(13), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
			if e.Text != "task" && e.Text != "run_tasks" {
				// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
				d.Style(style.Font("monospace"))
			}
		}
		ui.Spacer()
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case !e.Done:
			// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(3), style.Height(12), style.Radius(1.5), style.Background(p.Primary))
		case e.Skipped:
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.Skipped()).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.NoShrink(true))
		case e.Failed:
			sym("alert-circle", 13, p.Error)
		case e.Output != "":
			row.Group()
			disclosureChevron("step:"+e.CallID, open, 10, p.OnSurfaceVariant, reveal(open))
		}
	})
	if !e.Done && len(e.Steps) > 0 {
		a.taskSteps(e.Steps)
	}
	if !e.Done && len(e.Tasks) > 0 {
		a.taskGraph(e.Tasks)
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if open {
		out := e.Output
		if lines := strings.Split(out, "\n"); len(lines) > 40 {
			out = strings.Join(lines[:40], "\n") + "\n" + locales.MoreLines(len(lines)-40)
		}
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		o := ui.Text(out).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.Padding(10, 12), style.Radius(12), style.Background(p.SurfaceContainerLow), style.Margin(2, 0, 8, 24)).Selectable().PreserveSpaces()
		if e.Text != "task" && e.Text != "run_tasks" {
			// TODO(mygo 1.0): .Font is an attribute now: put s.Font(…) in the element's Style, given a signal or a function of the state
			o.Style(style.Font("monospace"))
		}
	}
}

func (a *App) olderRow() {
	if !a.C.LoadingOlder {
		a.do(a.C.LoadOlder())
	}
	// TODO(mygo 1.0): .TextColor(a.p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(locales.LoadingEarlier()).Style(style.FontSize(13), style.TextColor(a.p.OnSurfaceVariant), style.Align(style.Center), style.Justify(style.Center), style.Padding(4, 0, 16, 0))
}

// seek scrolls to the message a search chose, loading older pages until
// it is there.
func (a *App) seek(items []item) {
	cur := a.C.Current
	if a.search.jump == 0 || cur == nil || cur.ID != a.search.jumpIn || a.C.Phase != client.Ready {
		return
	}
	has := func(es []*client.Entry) bool {
		return slices.ContainsFunc(es, func(e *client.Entry) bool { return e.Seq == a.search.jump })
	}
	for i, it := range items {
		if it.e != nil && it.e.Seq == a.search.jump || has(it.work) || has(it.fold) {
			a.transcriptList().ScrollTo(i, style.Center)
			a.search.jump = 0
			return
		}
	}
	if a.C.Older {
		if !a.C.LoadingOlder {
			a.do(a.C.LoadOlder())
		}
		return
	}
	a.search.jump = 0
}

// taskSteps are the last few steps of a running sub-agent, under its task.
func (a *App) taskSteps(steps []string) {
	p := a.p
	// TODO(mygo 1.0): .BorderColor(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Margin(0, 0, 4, 24), style.Padding(0, 0, 0, 10), style.BorderColor(p.OutlineVariant), style.BorderWidth(0, 0, 0, 1)).Children(func() {
		if n := len(steps) - 3; n > 0 {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.EarlierSteps(n)).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.Height(20))
			steps = steps[n:]
		}
		for i, s := range steps {
			name, detail, _ := strings.Cut(s, "\t")
			verb := name
			if t, ok := toolFor(name); ok {
				verb = t.verb
			}
			ui.Row().Key(i).Style(style.Height(20), style.Gap(6), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(verb).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.NoShrink(true))
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(detail).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
			})
		}
	})
}

func (a *App) taskGraph(tasks []*client.GraphTask) {
	p := a.p
	// TODO(mygo 1.0): .BorderColor(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Margin(0, 0, 4, 24), style.Padding(0, 0, 0, 10), style.BorderColor(p.OutlineVariant), style.BorderWidth(0, 0, 0, 1)).Children(func() {
		for i, t := range tasks {
			ui.Column().Key(i).Children(func() {
				ui.Row().Style(style.Height(22), style.Gap(7), style.Align(style.Center)).Children(func() {
					ui.Box().Style(style.Width(12), style.Height(14), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						switch t.State {
						case "run":
							// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(3), style.Height(12), style.Radius(1.5), style.Background(p.Primary))
						case "done":
							sym("check", 12, p.Plus)
						case "fail":
							sym("alert-circle", 12, p.Error)
						default:
							// TODO(mygo 1.0): .Border(p.Outline) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(6), style.Height(6), style.Radius(3), style.BorderWidth(1), style.BorderColor(p.Outline))
						}
					})
					color := p.OnSurface
					if t.State == "" || t.State == "skip" {
						color = p.OnSurfaceVariant
					}
					// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.Description).Style(style.FontSize(13), style.TextColor(color), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
					switch {
					case t.State == "skip":
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.Skipped()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.NoShrink(true))
					case t.State == "" && len(t.After) > 0:
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.WaitingFor(strings.Join(t.After, locales.ListSeparator()))).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.NoShrink(true))
					}
				})
				if t.State == "run" && len(t.Steps) > 0 {
					name, detail, _ := strings.Cut(t.Steps[len(t.Steps)-1], "\t")
					if v, ok := toolFor(name); ok {
						name = v.verb
					}
					ui.Row().Style(style.Height(18), style.Gap(6), style.Padding(0, 0, 0, 19), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(name).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.NoShrink(true))
						// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(detail).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
					})
				}
			})
		}
	})
}

func mcpTool(name string) (server, tool string, ok bool) {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return "", "", false
	}
	return strings.Cut(rest, "__")
}

func (a *App) copyButton(text string, shown bool) {
	c := ui.Current()
	p := a.p
	h := fnv.New64a()
	h.Write([]byte(text))
	key := h.Sum64()
	done := c.Now().Sub(copied[key]) < 2*time.Second
	b := ui.ButtonBase().Key(key).Style(style.Width(28), style.Height(28), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).Label(locales.Copy()).Tooltip(locales.Copy())
	m3Focus(b, p)
	target := float32(0)
	if shown || done || b.Focused() {
		target = 1
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	b.Style(reveal(target == 1))
	m3State(b, p, style.Transparent, false)
	b.Children(func() {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		ui.Box().Style(a.enterAs(done, ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0), style.Scale(.7)), style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).
			Key(done).Children(func() {
			if done {
				sym("check", 14, p.Plus)
			} else {
				sym("copy", 14, p.OnSurfaceVariant)
			}
		})
	})
	// TODO(mygo 1.0): this handler changes copied[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		defer a.touch()
		c.WriteClipboard(text)
		copied[key] = c.Now()
		// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
		c.After(2*time.Second, a.touch)
	})
}

func (a *App) turnTimestamp(turn int) time.Time {
	if turn < 0 || turn >= len(a.C.Turns) {
		return time.Time{}
	}
	tu := a.C.Turns[turn]
	if !tu.End.IsZero() {
		return tu.End
	}
	return tu.Start
}

// msgTime formats a message timestamp: relative time within 24 hours
// ("just now", "12m ago", "3h ago") and a short date beyond 1 day
// ("Nov 10" / "11月10日").
func (a *App) msgTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	now := time.Now()
	if a.now != nil {
		now = a.now()
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return locales.JustNow()
	case d < time.Hour:
		return locales.MsgAgoMinutes(int(d.Minutes()))
	case d < 24*time.Hour:
		return locales.MsgAgoHours(int(d.Hours()))
	case now.Year() == t.Year():
		if strings.HasPrefix(i18n.Locale(), "zh") {
			return fmt.Sprintf("%d月%d日", t.Month(), t.Day())
		}
		return i18n.Months("en", i18n.Abbreviated, true)[t.Month()-1] + " " + strconv.Itoa(t.Day())
	default:
		if strings.HasPrefix(i18n.Locale(), "zh") {
			return t.Format("2006年1月2日")
		}
		return i18n.Months("en", i18n.Abbreviated, true)[t.Month()-1] + fmt.Sprintf(" %d, %d", t.Day(), t.Year())
	}
}

func (a *App) canRetryTurn(turn int) bool {
	if turn < 0 || turn >= len(a.C.Turns) || !a.C.Turns[turn].Done || a.C.Turns[turn].Seq <= 0 {
		return false
	}
	for _, e := range a.C.Entries {
		if e.Turn == turn && e.Role == client.User && !e.Typed && strings.TrimSpace(e.Text) != "" {
			return true
		}
	}
	return false
}

func (a *App) retryTurn(turn int) {
	if a.C.Busy || !a.canRetryTurn(turn) {
		return
	}
	seq := a.C.Turns[turn].Seq
	action := "conversation"
	for _, t := range a.C.Changes.Turns {
		if t.TurnSeq >= seq && len(t.Files) > 0 && !a.C.Changes.Reverted[t.TurnSeq] {
			action = "both"
			break
		}
	}
	a.do(a.C.Retry(seq, action))
}

func (a *App) retryButton(turn int) {
	p := a.p
	b := ui.ButtonBase().Key(fmt.Sprintf("retry:%d", turn)).Style(style.Width(28), style.Height(28), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).
		Label(locales.Retry()).Tooltip(locales.Retry()).Disabled(a.C.Busy)
	m3Focus(b, p)
	m3State(b, p, style.Transparent, false)
	b.Children(func() { sym("refresh", 14, p.OnSurfaceVariant) })
	b.OnClick(func() {
		defer a.touch()
		a.retryTurn(turn)
	})
}
