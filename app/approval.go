package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

var kinds = map[string]func() string{"read": locales.KindRead, "write": locales.KindWrite, "exec": locales.KindExec, "mcp": locales.KindMcp, "net": locales.KindNet, "computer": locales.ComputerUse}

// reasons put the kernel's reasons for asking in the app's words.
var reasons = map[string]func() string{
	"It reaches outside the workspace.":                                           locales.ReasonOutsideWorkspace,
	"It runs without the sandbox: with network and access outside the workspace.": locales.ReasonNoSandbox,
	"Commands cannot be sandboxed here.":                                          locales.ReasonCantSandbox,
	"It runs a command.":                                                          locales.ReasonRunsCommand,
	"It changes files.":                                                           locales.ReasonChangesFiles,
	"It calls a tool of an MCP server, outside the sandbox.":                      locales.ReasonMcp,
	"It touches files that may hold secrets.":                                     locales.ReasonSecrets,
	"It reaches a site on the web.":                                               locales.ReasonNet,
	"It sees your screen and uses your mouse and keyboard.":                       locales.ReasonComputer,
	"It asks to see and use these apps until Stratum quits.":                      locales.ReasonComputerApps,
}

// ask is an approval request: what the tool would do, and the three
// answers.
func (a *App) ask(ap proto.Approval) {
	if ap.Kind == "question" {
		a.question(ap)
		return
	}
	p := a.p
	busy := a.C.Answering[ap.ID]
	a.waiting().Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			slot(p, "wait")
			kind := ap.Tool
			if k, ok := kinds[ap.Kind]; ok {
				kind = k()
			}
			if kind == "" {
				kind = ap.Tool
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(kind).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(p.OnSurface), style.SingleLine(true), style.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.NeedsApproval()).Style(style.FontSize(13.5), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
			ui.Spacer()
		})
		editing := a.editing == ap.ID
		if len(ap.Apps) > 0 {
			a.appsChip(ap)
		} else {
			what := ap.Command
			if ap.Kind == "mcp" {
				what += "\n" + compact(ap.Args)
			}
			if what == "" && len(ap.Paths) > 0 {
				var rel []string
				for _, path := range ap.Paths {
					dir, base := a.splitPath(path)
					rel = append(rel, dir+base)
				}
				what = strings.Join(rel, "\n")
			}
			if what == "" {
				what = compact(ap.Args)
			}
			// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			chip := ui.Column().Style(style.Padding(10, 14), style.Gap(4), style.Radius(14), style.Background(p.SurfaceContainerLow), style.Margin(10, 0, 10, 0))
			if editing {
				// TODO(mygo 1.0): .InsetShadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color, Inset: true}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
				chip.Style(style.Shadow(style.BoxShadow{X: 0, Y: 0, Blur: 0, Spread: 1.5, Color: p.Primary.Alpha(.7), Inset: true}))
			}
			chip.Children(func() {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ap.Command != "" && ap.Kind != "mcp" && a.C.Current != nil {
					cwd := home(a.C.Current.Cwd)
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(filepath.Base(a.C.Current.Cwd)).Style(style.Font("monospace"), style.FontSize(11.5), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true)).TruncateMiddle().Unselectable().Tooltip(cwd)
				}
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					if ap.Command != "" && ap.Kind != "mcp" {
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("$").Style(style.Font("monospace"), style.FontSize(13.5), style.TextColor(p.OnSurfaceVariant), style.NoShrink(true)).Unselectable()
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if editing {
						// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.cmdDraft in a *ui.Signal and pass it
						// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
						a.textInput(&a.cmdDraft).
							OnTextKey(func(k ui.TextKey) bool {
								a.cmdDraft = k.Text()
								if k.Key == ui.KeyEnter && k.Mods == 0 {
									a.runEdited(ap)
									return true
								}
								return false
							}).Ref(&a.cmdInput.el).Label(locales.EditCommand()).Style(style.Font("monospace"), style.FontSize(13.5), style.TextColor(p.OnSurface), style.Grow(1), style.MinWidth(0), style.SingleLine(true))

						return
					}
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(what).Style(style.Font("monospace"), style.FontSize(13.5), style.TextColor(p.OnSurface), style.Grow(1), style.MinWidth(0)).Selectable()
				})
			})
		}
		a.approvalDiff(ap)
		ui.Column().Style(style.Gap(4)).Children(func() {
			why := func(symbol, s string) {
				ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(0)).Children(func() {
					sym(symbol, 13, p.OnSurfaceVariant)
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(s).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.MinWidth(0))
				})
			}
			var parts []string
			if ap.Reason != "" {
				r := ap.Reason
				if say, ok := reasons[ap.Reason]; ok {
					r = say()
				}
				parts = append(parts, r)
			}
			if ap.Rule != nil && !editing {
				parts = append(parts, locales.RuleScope(ruleText(*ap.Rule)))
			}
			if len(parts) > 0 {
				why("shield-lock", strings.Join(parts, locales.ClauseSeparator()))
			}
			if len(ap.Apps) > 0 {
				why("keyboard", locales.EscStops())
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if editing {
			ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(12, 0, 0, 0)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.EditCommandHint()).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.Grow(1), style.MinWidth(0))
				// TODO(mygo 1.0): this handler changes a.editing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				a.button("edit-cancel:"+ap.ID, locales.Cancel(), "esc", false).Disabled(busy).OnClick(func() {
					defer a.touch()
					a.editing = ""
				})
				a.button("edit-run:"+ap.ID, locales.RunIt(), "⏎", true).Disabled(busy || strings.TrimSpace(a.cmdDraft) == "").OnClick(func() {
					defer a.touch()
					a.runEdited(ap)
				})
			})
			return
		}
		ui.Row().Style(style.Gap(8), style.Wrap(true), style.Align(style.Center), style.Margin(12, 0, 0, 0)).Children(func() {
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if ap.Kind == "exec" && ap.Command != "" && a.clicked(a.textButton("edit:"+ap.ID, locales.EditCommand()).Disabled(busy)) {
				a.editing, a.cmdDraft = ap.ID, ap.Command
				a.cmdInput.Focus()
			}
			ui.Spacer()
			denyHint := a.approvalHint(ap.ID, "esc")
			if a.denyWithWords() && a.C.Approvals[0].ID == ap.ID && !busy {
				denyHint = "⏎"
			}
			a.button("deny:"+ap.ID, locales.Deny(), denyHint, false).Disabled(busy).OnClick(func() {
				defer a.touch()
				a.deny(ap.ID)
			})
			if ap.Rule != nil {
				a.tonalButton("always:"+ap.ID, locales.AllowAlways(), a.approvalHint(ap.ID, "⌘⏎")).Disabled(busy).OnClick(func() {
					defer a.touch()
					a.do(a.C.Answer(ap.ID, true, true))
				})
			}
			a.button("allow:"+ap.ID, locales.Allow(), a.approvalHint(ap.ID, "⏎"), true).Disabled(busy).OnClick(func() {
				defer a.touch()
				a.do(a.C.Answer(ap.ID, true, false))
			})
		})
	})
}

func (a *App) appsChip(ap proto.Approval) {
	p := a.p
	var args struct {
		Reason string `json:"reason"`
	}
	json.Unmarshal(ap.Args, &args)
	why := strings.TrimSpace(args.Reason)
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLowest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Padding(4, 14), style.Radius(12), style.Background(p.SurfaceContainerLowest), style.Margin(10, 0, 10, 0)).Children(func() {
		if why != "" {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(why).Style(style.FontSize(13.5), style.TextColor(p.OnSurface), style.Margin(6, 0, 6, 0)).Selectable()
		}
		for i, app := range ap.Apps {
			label, note := tierText(app.Tier)
			row := ui.Row().Key("app:"+app.Name).Style(style.Gap(10), style.Align(style.Center), style.Padding(7, 0))
			if i > 0 || why != "" {
				// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
				row.Style(style.BorderWidth(1, 0, 0, 0)).Style(style.BorderColor(p.OutlineVariant.Alpha(.20)))
			}
			row.Children(func() {
				ui.Column().Style(style.Gap(2), style.Grow(1), style.MinWidth(0)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(app.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"))
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(note).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"))
				})
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.NoShrink(true))
			})
		}
	})
}

// tierText names what computer use may do in an app, and says it.
func tierText(tier string) (label, note string) {
	switch tier {
	case "read":
		return locales.TierRead(), locales.TierReadNote()
	case "click":
		return locales.TierClick(), locales.TierClickNote()
	}
	return locales.TierFull(), locales.TierFullNote()
}

// ruleText says what a rule lets run: "以 go test 开头的命令".
func ruleText(r proto.Rule) string {
	var s string
	if r.Prefix != "" {
		s = locales.RuleCommands(r.Prefix)
	} else {
		verb := r.Tool
		if t, ok := toolFor(r.Tool); ok {
			verb = t.verb
		} else if server, name, ok := mcpTool(r.Tool); ok {
			verb = server + " · " + name
		}
		s = locales.RuleTool(verb)
	}
	if r.Unrestricted {
		s += locales.RuleOutside()
	}
	return s
}

// runEdited runs the command as the user changed it.
func (a *App) runEdited(ap proto.Approval) {
	cmd := strings.TrimSpace(a.cmdDraft)
	if cmd == "" || a.C.Answering[ap.ID] {
		return
	}
	cmds, err := a.C.Respond(proto.ApprovalAnswer{ApprovalID: ap.ID, Allow: true, Command: cmd})
	if a.do(cmds, err); err == nil {
		a.editing, a.cmdDraft = "", ""
	}
}

// denyWithWords reports whether declining the approval waiting takes
// what is written in the composer with it.
func (a *App) denyWithWords() bool {
	return len(a.C.Approvals) > 0 && !a.questionFirst() && strings.TrimSpace(a.draft) != "" && len(a.attached) == 0
}

// deny declines an approval, with the composer's words if any.
func (a *App) deny(id string) {
	ans := proto.ApprovalAnswer{ApprovalID: id}
	words := a.denyWithWords() && len(a.C.Approvals) > 0 && a.C.Approvals[0].ID == id
	if words {
		ans.Text = strings.TrimSpace(a.draft)
	}
	cmds, err := a.C.Respond(ans)
	if a.do(cmds, err); err == nil && words {
		a.draft = ""
	}
}

// waiting renders a flat borderless SurfaceContainerLow card for pending approvals/questions.
func (a *App) waiting() ui.Element {
	p := a.p
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	return ui.Column().Style(a.enter(ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0)), style.Margin(6, 0, 18, 0), style.Padding(16, 18, 16, 20), style.Radius(18), style.Background(p.SurfaceContainerLow))
}

func (a *App) question(ap proto.Approval) {
	p := a.p
	busy := a.C.Answering[ap.ID]
	a.waiting().Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			slot(p, "wait")
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.Question()).Style(style.FontSize(14), style.FontWeight(600), style.TextColor(p.OnSurface))
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.NeedsAnswer()).Style(style.FontSize(13.5), style.TextColor(p.OnSurfaceVariant))
			ui.Spacer()
		})
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(ap.Question).Style(style.FontSize(14.5), style.LineHeight(1.55), style.TextColor(p.OnSurface), style.Margin(10, 0, 0, 0)).Selectable()
		if len(ap.Options) > 0 {
			ui.Row().Style(style.Gap(8), style.Wrap(true), style.Margin(10, 0, 0, 0)).Children(func() {
				for i, o := range ap.Options {
					a.tonalButton(fmt.Sprintf("option:%s:%d", ap.ID, i), o, "").Disabled(busy).OnClick(func() {
						defer a.touch()
						a.do(a.C.Reply(ap.ID, o))
					})
				}
			})
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Margin(12, 0, 0, 0)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.AnswerBelow()).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.Grow(1), style.MinWidth(0))
			a.button("skip:"+ap.ID, locales.Skip(), a.approvalHint(ap.ID, "esc"), false).Disabled(busy).OnClick(func() {
				defer a.touch()
				a.do(a.C.Reply(ap.ID, ""))
			})
		})
	})
}

// button renders an M3 Filled (primary) or Outlined (secondary) pill button.
func (a *App) button(key, label, kbd string, primary bool) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(32), style.Padding(0, 14), style.Gap(6), style.Radius(16), style.Align(style.Center)).Label(label).KeepFocus()
	m3Focus(b, p)
	fg, hint := p.OnSurface, p.OnSurfaceVariant
	if primary {
		bg := p.Primary
		// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hov, prs := bg.MixOklab(p.OnPrimary, .08), bg.MixOklab(p.OnPrimary, .12)
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Background(bg), style.Hover(style.Background(hov)), style.Pressed(style.Background(prs)))
		fg, hint = p.OnPrimary, p.OnPrimary.Alpha(.75)
	} else {
		m3State(b, p, p.SurfaceContainerHighest, false)
	}
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(fg), style.SingleLine(true))
		if kbd != "" {
			// TODO(mygo 1.0): .TextColor(hint) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(kbd).Style(style.FontSize(11), style.TextColor(hint), style.SingleLine(true))
		}
	})
	return b
}

// tonalButton renders an M3 Filled Tonal button (SecondaryContainer).
func (a *App) tonalButton(key, label, kbd string) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(32), style.Padding(0, 14), style.Gap(6), style.Radius(16), style.Align(style.Center)).Label(label).KeepFocus()
	m3Focus(b, p)
	bg := p.SecondaryContainer
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hov, prs := bg.MixOklab(p.OnSecondaryContainer, .08), bg.MixOklab(p.OnSecondaryContainer, .12)
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Style(style.Background(bg), style.Hover(style.Background(hov)), style.Pressed(style.Background(prs))).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.OnSecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.OnSecondaryContainer), style.SingleLine(true))
		if kbd != "" {
			// TODO(mygo 1.0): .TextColor(p.OnSecondaryContainer.Alpha(.7)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(kbd).Style(style.FontSize(11), style.TextColor(p.OnSecondaryContainer.Alpha(.7)), style.SingleLine(true))
		}
	})
	return b
}

// dangerButton renders an M3 Error-filled destructive confirmation button.
func (a *App) dangerButton(key, label, kbd string) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(32), style.Padding(0, 14), style.Gap(6), style.Radius(16), style.Align(style.Center)).Label(label).KeepFocus()
	m3Focus(b, p)
	bg := p.Error
	// TODO(mygo 1.0): Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	hov, prs := bg.MixOklab(p.OnError, .08), bg.MixOklab(p.OnError, .12)
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	b.Style(style.Background(bg), style.Hover(style.Background(hov)), style.Pressed(style.Background(prs))).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.OnError) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.OnError), style.SingleLine(true))
		if kbd != "" {
			// TODO(mygo 1.0): .TextColor(p.OnError.Alpha(.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(kbd).Style(style.FontSize(11), style.TextColor(p.OnError.Alpha(.75)), style.SingleLine(true))
		}
	})
	return b
}

func compact(raw json.RawMessage) string {
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return string(raw)
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

// home shortens a path in the home directory to start with ~.
func home(path string) string {
	if h, err := os.UserHomeDir(); err == nil && (path == h || strings.HasPrefix(path, h+"/")) {
		return "~" + path[len(h):]
	}
	return path
}

// approvalLines is the diff a file change asked about would make, worked
// out once for each approval.
func approvalLines(ap proto.Approval) []diffLine {
	var args struct {
		OldText string `json:"old_text"`
		NewText string `json:"new_text"`
		Content *string
	}
	if json.Unmarshal(ap.Args, &args) != nil {
		return nil
	}
	oldText, newText := args.OldText, args.NewText
	if ap.Tool == "write_file" {
		if args.Content == nil {
			return nil
		}
		oldText, newText = "", *args.Content
	}
	lines, _ := lineDiff(oldText, newText)
	return lines
}

// approvalDiff shows what a file change asked about would change, before
// it runs: the first lines of the edit, or of the new file.
func (a *App) approvalDiff(ap proto.Approval) {
	if ap.Tool != "edit_file" && ap.Tool != "write_file" {
		return
	}
	lines, ok := a.apDiffs[ap.ID]
	if !ok {
		lines = approvalLines(ap)
		if a.apDiffs == nil || len(a.apDiffs) > 16 {
			a.apDiffs = map[string][]diffLine{}
		}
		a.apDiffs[ap.ID] = lines
	}
	if len(lines) == 0 {
		return
	}
	p := a.p
	const most = 10
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLowest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Radius(12), style.Overflow(style.Clip), style.Background(p.SurfaceContainerLowest), style.Margin(0, 0, 10, 0)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, line := range lines[:min(most, len(lines))] {
			bg, signColor := style.Transparent, p.OnSurfaceVariant
			switch line.sign {
			case "+":
				bg, signColor = p.PlusContainer.Alpha(.24), p.Plus
			case "−":
				bg, signColor = p.MinusContainer.Alpha(.24), p.Minus
			}
			ui.Row().Style(style.Height(20), style.Background(bg)).Children(func() {
				// TODO(mygo 1.0): .TextColor(signColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line.sign).Style(style.Width(22), style.NoShrink(true), style.Font("monospace"), style.FontSize(13), style.FixedLineHeight(20), style.TextColor(signColor), style.TextAlign(style.Center))
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strings.TrimSuffix(line.text, "\n")).Style(style.Grow(1), style.MinWidth(0), style.Padding(0, 6, 0, 0), style.Font("monospace"), style.FontSize(13), style.FixedLineHeight(20), style.TextColor(p.OnSurface), style.SingleLine(true)).PreserveSpaces().Selectable()
			})
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(lines) > most {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.MoreLines(len(lines)-most)).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.Padding(4, 10))
		}
	})
}
