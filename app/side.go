package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/shqingda/stratum/locales"
)

func (a *App) openSideAsk() {
	if a.C.Current == nil {
		return
	}
	a.rv.maximized = false
	a.btwOpen = true
	a.btwFocus = true
}

func (a *App) sendSideAsk(q string) {
	q = strings.TrimSpace(q)
	if q == "" || a.C.Current == nil {
		return
	}
	a.rv.maximized = false
	a.btwOpen = true
	a.do(a.C.SideAsk(q))
}

func (a *App) sideAskCard() {
	c := ui.Current()
	if !a.btwOpen {
		return
	}
	p := a.p
	top := float32(sheetBar + 4)
	if a.find.on {
		top += 46
	}
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	card := ui.Column().Key("side-ask").Style(a.enter(animFast, s.Opacity(0), s.Y(-6), s.Scale(.98)), s.Position(s.Absolute), s.Top(top), s.Right(20), s.Width(400), s.MaxWidth(s.Percent(92)), s.ZIndex(18), s.Radius(18), s.Background(p.SurfaceContainerHigh), s.Overflow(s.Clip)).Label(locales.SideAsk())
	elevation2(card, p)
	card.Children(func() {
		ui.Row().Style(s.Height(42), s.Padding(0, 12, 0, 16), s.Gap(8), s.Align(s.Center)).Children(func() {
			sym("message", 15, p.OnSurfaceVariant)
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.SideAsk()).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.OnSurface), s.SingleLine(true))
			ui.Spacer()
			// TODO(mygo 1.0): this handler changes a.btwOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			a.iconButtonSized("side-close", "x", locales.Close(), 14).KeyShortcuts(ui.Cmd, ui.KeyW).OnClick(func() {
				defer a.touch()
				a.btwOpen = false
			})
		})

		ui.Row().Style(s.Padding(10, 14), s.Gap(8), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.btwDraft in a *ui.Signal and pass it
			// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			_ = a.textInput(&a.btwDraft).OnSubmit(a.submitter("btw")).
				Placeholder(locales.SideAskPlaceholder()).
				OnTextKey(func(k ui.TextKey) bool {
					if (k.Key == ui.KeyEscape && k.Mods == 0) || (k.Key == ui.KeyW && k.Mods == ui.Cmd) {
						a.btwOpen = false
						return true
					}
					return false
				}).Key("side-input").Ref(&a.btwInput.el).
				Label(locales.SideAsk()).Style(s.PlaceholderColor(p.OnSurfaceVariant), s.FontSize(13.5), s.TextColor(p.OnSurface), s.Grow(1), s.MinWidth(0), s.SingleLine(true))

			if a.btwFocus {
				a.btwFocus = false
				a.btwInput.Focus()
			}
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			if a.submitted("btw") && strings.TrimSpace(a.btwDraft) != "" {
				q := a.btwDraft
				a.btwDraft = ""
				a.sendSideAsk(q)
			}
			sendBtn := ui.ButtonBase().Key("side-send").Style(s.Width(32), s.Height(32), s.Radius(16), s.Align(s.Center), s.Justify(s.Center)).Label(locales.Send())
			ready := strings.TrimSpace(a.btwDraft) != "" && a.C.Current != nil && a.C.CanAct()
			m3Focus(sendBtn, p)
			if ready {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				sendBtn.Style(s.Background(p.Primary)).Children(func() { sym("arrow-up", 15, p.OnPrimary) })
				// TODO(mygo 1.0): this handler changes a.btwDraft, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				sendBtn.OnClick(func() {
					defer a.touch()
					q := a.btwDraft
					a.btwDraft = ""
					a.sendSideAsk(q)
				})
			} else {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				sendBtn.Style(s.Background(p.SurfaceContainerHighest)).Children(func() { sym("arrow-up", 15, p.OnSurfaceVariant.Alpha(.38)) })
			}
		})

		curID := ""
		if a.C.Current != nil {
			curID = a.C.Current.ID
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.C.SideQuestion != "" && a.C.SideSession == curID {
			// TODO(mygo 1.0): .Background(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.OutlineVariant))
			a.scrollView().Style(s.MaxHeight(280), s.Padding(12, 16, 14, 16)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(a.C.SideQuestion).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.OnSurfaceVariant), s.Margin(0, 0, 8, 0))
				switch {
				case a.C.SidePending:
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						spinner(p, 14)
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.Reading()).Style(s.FontSize(13), s.TextColor(p.OnSurfaceVariant))
					})
				case a.C.SideErr != "":
					// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(a.C.SideErr).Style(s.FontSize(13), s.TextColor(p.Minus)).Selectable()
				case a.C.SideAnswer != "":
					a.md.Theme = mdTheme(p, c.Theme())
					a.md.CodeBlock = a.codeBlock
					markdown.View(a.C.SideAnswer, &a.md)
					ui.Row().Style(s.Margin(10, 0, 0, 0), s.Justify(s.End)).Children(func() {
						a.textButton("side-copy", locales.Copy()).OnClick(func() {
							defer a.touch()
							c.WriteClipboard(a.C.SideAnswer)
							a.flash("check", locales.Copy())
						})
					})
				}
			})
		}
	})
}
