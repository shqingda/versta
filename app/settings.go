package app

import (
	"fmt"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

// settingsPages are the pages of the settings, in the order of the list,
// with their search keywords and page descriptions.
var settingsPages = []struct {
	id, symbol         string
	label, words, lede func(locales.Messages) string
}{
	{"general", "adjustments-horizontal", locales.Messages.SettingsGeneral, locales.Messages.SettingsGeneralWords, locales.Messages.SettingsGeneralLede},
	{"accounts", "sparkles", locales.Messages.SettingsAccountsAndModels, locales.Messages.SettingsAccountsAndModelsWords, locales.Messages.SettingsAccountsAndModelsLede},
	{"permissions", "shield-half", locales.Messages.SettingsPermissions, locales.Messages.SettingsPermissionsWords, locales.Messages.SettingsPermissionsLede},
	{"appearance", "palette", locales.Messages.Appearance, locales.Messages.SettingsAppearanceWords, locales.Messages.SettingsAppearanceLede},
	{"browser", "world", locales.Messages.SettingsBrowser, locales.Messages.SettingsBrowserWords, locales.Messages.SettingsBrowserLede},
	{"shortcuts", "keyboard", locales.Messages.SettingsShortcuts, locales.Messages.SettingsShortcutsWords, locales.Messages.SettingsShortcutsLede},
	{"mcp", "puzzle", locales.Messages.SettingsMcp, locales.Messages.SettingsMcpWords, locales.Messages.SettingsMcpLede},
}

// computerUseShown says whether General shows computer use's setting:
// only with STRATUM_COMPUTER_USE set, as the kernel offers it
// (computer.Enabled), until it is as good as other agents'.
func computerUseShown() bool { return os.Getenv("STRATUM_COMPUTER_USE") != "" }

// finds says whether a settings page answers a search, in any language
// the app speaks: people search with the words they think in.
func finds(label, words func(locales.Messages) string, q string) bool {
	for _, tag := range []string{"zh-Hans", "en"} {
		m := locales.In(tag)
		if strings.Contains(strings.ToLower(label(m)+" "+words(m)), q) {
			return true
		}
	}
	return false
}

func (a *App) openSettings() {
	a.settingsOpen, a.addingAccount, a.settingsPage = true, false, "general"
	a.quiet(a.C.ReadSettings())
}

// openMCP opens the settings at the MCP servers.
func (a *App) openMCP() {
	a.settingsOpen, a.settingsPage = true, "mcp"
	a.quiet(a.C.ReadMCP())
	a.quiet(a.C.ReadHooks())
	a.quiet(a.C.ReadPlugins())
}

func (a *App) openSettingsPage(id string) {
	if id == "models" {
		id = "accounts"
	}
	switch id {
	case "mcp":
		a.openMCP()
	case a.settingsPage:
	default:
		a.settingsPage, a.addingAccount = id, false
	}
}

// settingsView renders the Material You two-pane Settings destination inside
// the main rounded stage (adjacent to the persistent Navigation Rail).
func (a *App) settingsView() {
	p := a.p
	curPage := a.settingsPage
	if curPage == "models" || curPage == "" {
		curPage = "accounts"
		if a.settingsPage == "" {
			curPage = "general"
		}
	}
	title := ""
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Align(mygostyle.Stretch)).Children(func() {
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		side := ui.Column().Style(mygostyle.Width(220), mygostyle.NoShrink(true), mygostyle.Background(p.SurfaceContainerLow))
		side.Children(func() {
			ui.Row().Style(mygostyle.Height(barHeight), mygostyle.NoShrink(true), mygostyle.Padding(0, 18), mygostyle.Align(mygostyle.Center)).DragWindow().Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.Settings()).Style(mygostyle.FontSize(16), mygostyle.FontWeight(600), mygostyle.LetterSpacing(-.2), mygostyle.TextColor(p.OnSurface))
			})
			// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(mygostyle.Height(34), mygostyle.Margin(0, 12, 10, 12), mygostyle.Padding(0, 12), mygostyle.Gap(8), mygostyle.Radius(17), mygostyle.Background(p.SurfaceContainerHigh), mygostyle.Align(mygostyle.Center)).Children(func() {
				sym("search", 14, p.OnSurfaceVariant)
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.settingsQuery in a *ui.Signal and pass it
				// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				a.textInput(&a.settingsQuery).
					Placeholder(locales.Search()).Key("settings-search").Label(locales.SearchSettings()).
					Style(mygostyle.PlaceholderColor(p.OnSurfaceVariant), mygostyle.FontSize(13), mygostyle.TextColor(p.OnSurface), mygostyle.SingleLine(true), mygostyle.Grow(1), mygostyle.MinWidth(0))
			})
			ui.Column().Style(mygostyle.Grow(1), mygostyle.Padding(0, 10, 8, 10), mygostyle.Gap(2)).Children(func() {
				q := strings.ToLower(strings.TrimSpace(a.settingsQuery))
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, pg := range settingsPages {
					label := pg.label(locales.In(i18n.Locale()))
					if pg.id == curPage {
						title = label
					}
					if q != "" && !finds(pg.label, pg.words, q) || pg.id == "browser" && a.newBrowser == nil {
						continue
					}
					active := pg.id == curPage
					it := ui.ButtonBase().Key("settings-"+pg.id).Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.AlignSelf(mygostyle.Stretch), mygostyle.Justify(mygostyle.Start), mygostyle.Height(38), mygostyle.Padding(0, 12), mygostyle.Gap(10), mygostyle.Radius(19), mygostyle.Align(mygostyle.Center)).Label(label)
					m3Focus(it, p)
					iconColor, textColor, weight := p.OnSurfaceVariant, p.OnSurfaceVariant, 500
					if active {
						m3State(it, p, p.SecondaryContainer, true)
						iconColor, textColor, weight = p.OnSecondaryContainer, p.OnSecondaryContainer, 600
					} else {
						m3State(it, p, mygostyle.Color{}, false)
					}
					it.OnClick(func() {
						defer a.touch()
						a.openSettingsPage(pg.id)
					})
					it.Children(func() {
						ui.Box().Style(mygostyle.Width(18), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() { sym(pg.symbol, 17, iconColor) })
						// TODO(mygo 1.0): .TextColor(textColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(label).Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(mygostyle.Weight(weight)), mygostyle.TextColor(textColor), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"), mygostyle.MinWidth(0))
					})
				}
			})
			a.settingsBuildFoot()
		})
		// TODO(mygo 1.0): .Background(p.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.MinHeight(0), mygostyle.Background(p.Surface), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
			ui.Row().Style(mygostyle.Height(barHeight), mygostyle.NoShrink(true), mygostyle.Padding(0, 20), mygostyle.Align(mygostyle.Center)).DragWindow().Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(mygostyle.FontSize(17), mygostyle.FontWeight(600), mygostyle.LetterSpacing(-.2), mygostyle.TextColor(p.OnSurface), mygostyle.SingleLine(true))
				ui.Spacer()
				done := ui.ButtonBase().Key("settings-close").Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.NoShrink(true), mygostyle.Width(32), mygostyle.Height(32), mygostyle.Radius(16), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).
					Label(locales.CloseSettings()).Tooltip(locales.CloseSettings()).KeyShortcuts(0, ui.KeyEscape)
				m3Focus(done, p)
				m3State(done, p, mygostyle.Color{}, false)
				done.Children(func() { sym("x", 16, p.OnSurfaceVariant) })
				// TODO(mygo 1.0): this handler changes a.settingsOpen, a.navPage, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				done.OnClick(func() {
					defer a.touch()
					a.settingsOpen = false
					a.navPage = "sessions"
				})
			})
			a.scrollView().Style(mygostyle.Grow(1), mygostyle.MinHeight(0)).Children(func() {
				ui.Column().Style(mygostyle.Width(620), mygostyle.MaxWidth(mygostyle.Percent(100)), mygostyle.AlignSelf(mygostyle.Center), mygostyle.Padding(14, 24, 36, 24)).Children(func() {
					switch curPage {
					case "accounts":
						a.accountsAndModelsPage()
					case "permissions":
						a.permissionsPage()
					case "appearance":
						a.appearancePage()
					case "shortcuts":
						a.shortcutsPage()
					case "mcp":
						a.mcpPage()
					case "browser":
						a.browserSettingsPage()
					default:
						a.generalPage()
					}
				})
			})
		})
	})
}

// settings is what new sessions start with, as last read.
func (a *App) settings() proto.Settings {
	if a.C.Settings != nil {
		return *a.C.Settings
	}
	return proto.Settings{}
}

// section is the title above an M3 tonal group card; the first sits tighter.
func section(p *Palette, label string, first bool) {
	top := float32(16)
	if first {
		top = 2
	}
	// TODO(mygo 1.0): .TextColor(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(label).Style(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.LetterSpacing(.15), mygostyle.TextColor(p.Primary), mygostyle.Margin(top, 4, 6, 4))
}

// note is the supporting copy under a group card.
func note(p *Palette, text string) {
	// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(text).Style(mygostyle.FontSize(12), mygostyle.LineHeight(1.45), mygostyle.TextColor(p.OnSurfaceVariant), mygostyle.Margin(8, 6, 0, 6))
}

func group(p *Palette, children func()) {
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(mygostyle.Radius(18), mygostyle.Background(p.SurfaceContainerLow), mygostyle.Overflow(mygostyle.Clip)).Children(children)
}

// rows draws the rows of an M3 tonal group card, with a subtle divider between two.
type rows struct {
	p *Palette
	n int
}

func (r *rows) sep() {
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if r.n > 0 {
		// TODO(mygo 1.0): .Background(r.p.OutlineVariant.Alpha(.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(mygostyle.Height(1), mygostyle.NoShrink(true), mygostyle.Background(r.p.OutlineVariant.Alpha(.20)))
	}
	r.n++
}

// row is a label, with a line under it if sub is set, and its control on the right.
func (r *rows) row(key, label, sub string, control func()) {
	r.sep()
	p := r.p
	ui.Row().Key(key).Style(mygostyle.MinHeight(42), mygostyle.Padding(8, 12, 8, 14), mygostyle.Gap(14), mygostyle.Align(mygostyle.Center)).Children(func() {
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(3)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(500), mygostyle.TextColor(p.OnSurface))
			if sub != "" {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sub).Style(mygostyle.FontSize(12.5), mygostyle.LineHeight(1.45), mygostyle.TextColor(p.OnSurfaceVariant))
			}
		})
		control()
	})
}

// toggle is a row with a switch; set saves the new value.
func (r *rows) toggle(key, label string, on, disabled bool, set func(bool)) {
	r.row(key, label, "", func() {
		theApp.switchFor(on, label, set).Disabled(disabled)
	})
}

// m3Segmented renders a borderless Material You tonal pill segmented track.
func (a *App) m3Segmented(key, label string, options []string, selected int) (int, bool) {
	p := a.p
	chosen := selected
	changed := false
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key(key).Style(mygostyle.Height(32), mygostyle.Padding(3), mygostyle.Radius(16), mygostyle.Background(p.SurfaceContainerHigh), mygostyle.Gap(2), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Label(label).Children(func() {
		for i, opt := range options {
			on := i == selected
			b := ui.ButtonBase().Key(fmt.Sprintf("%s:%d", key, i)).Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Height(26), mygostyle.Padding(0, 11), mygostyle.Gap(5), mygostyle.Radius(13), mygostyle.Align(mygostyle.Center)).Label(opt).Checked(on)
			m3Focus(b, p)
			fg, weight := p.OnSurfaceVariant, 500
			if on {
				selBg := p.Surface
				if p.Dark {
					selBg = p.SurfaceContainerHighest
				}
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Style(mygostyle.Background(selBg))
				fg, weight = p.OnSurface, 600
			} else {
				m3State(b, p, mygostyle.Color{}, false)
			}
			b.Children(func() {
				if on {
					sym("check", 13, fg)
				}
				// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(opt).Style(mygostyle.FontSize(12.5), mygostyle.FontWeight(mygostyle.Weight(weight)), mygostyle.TextColor(fg), mygostyle.SingleLine(true))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if a.clicked(b) && i != selected {
				chosen = i
				changed = true
			}
		}
	})
	return chosen, changed
}

// languages are the app's languages, each named in itself.
func languages() []struct{ tag, label string } {
	return []struct{ tag, label string }{{"", locales.LanguageSystem()}, {"zh-Hans", "简体中文"}, {"en", "English"}}
}

func (a *App) generalPage() {
	p := a.p
	set := a.settings()
	group(p, func() {
		r := rows{p: p}
		r.row("set-lang", locales.Language(), "", func() {
			chosen := a.locale.Chosen()
			label := languages()[0].label
			for _, l := range languages() {
				if l.tag == chosen {
					label = l.label
				}
			}
			a.picker("set-lang", "", label).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
				for _, l := range languages() {
					m.Item(l.label).ID("set-lang:" + l.tag).Checked(l.tag == chosen).OnClick(func() {
						defer a.touch()
						a.locale.Set(l.tag)
					})
				}
			}), a.menuOptions(nil))
		})
	})

	section(p, locales.WhileWorking(), false)
	group(p, func() {
		r := rows{p: p}
		r.row("set-enter", locales.ReturnKey(), "", func() {
			i := map[bool]int{false: 0, true: 1}[set.EnterSteers]
			if next, ok := a.m3Segmented("set-enter-seg", locales.ReturnKey(), []string{locales.QueueIt(), locales.SendRightAway()}, i); ok {
				s := set
				s.EnterSteers = next == 1
				a.do(a.C.SaveSettings(s))
			}
		})
		r.toggle("set-prevent-sleep", locales.PreventSleep(), set.PreventSleep, false, func(on bool) {
			s := set
			s.PreventSleep = on
			a.do(a.C.SaveSettings(s))
		})
		r.toggle("set-suggestions", locales.PromptSuggestions(), !set.NoSuggestions, false, func(on bool) {
			s := set
			s.NoSuggestions = !on
			a.do(a.C.SaveSettings(s))
		})
	})
	note(p, map[bool]string{false: locales.CmdReturnSteers(), true: locales.CmdReturnQueues()}[set.EnterSteers])

	if computerUseShown() {
		section(p, locales.ComputerUse(), false)
		group(p, func() {
			r := rows{p: p}
			r.toggle("set-computer", locales.ComputerUseToggle(), set.ComputerUse, false, func(on bool) {
				s := set
				s.ComputerUse = on
				a.do(a.C.SaveSettings(s))
			})
		})
		note(p, locales.ComputerUseNote())
	}

	section(p, locales.Notifications(), false)
	group(p, func() {
		r := rows{p: p}
		for _, n := range []struct{ kind, label string }{
			{"wait", locales.NotifyWaitSetting()}, {"done", locales.NotifyDoneSetting()}, {"fail", locales.NotifyFailSetting()}, {"badge", locales.DockBadge()},
		} {
			r.toggle("set-quiet:"+n.kind, n.label, !slices.Contains(set.Quiet, n.kind), false, func(on bool) {
				s := set
				s.Quiet = slices.DeleteFunc(slices.Clone(set.Quiet), func(k string) bool { return k == n.kind })
				if !on {
					s.Quiet = append(s.Quiet, n.kind)
				}
				a.do(a.C.SaveSettings(s))
			})
		}
		r.row("set-notify-when", locales.NotifyWhen(), "", func() {
			whens := []string{"", "always", "never"}
			i := max(slices.Index(whens, set.NotifyWhen), 0)
			if next, ok := a.m3Segmented("set-notify-seg", locales.NotifyWhen(), []string{locales.NotifyInBackground(), locales.NotifyAlways(), locales.NotifyNever()}, i); ok {
				s := set
				s.NotifyWhen = whens[next]
				a.do(a.C.SaveSettings(s))
			}
		})
	})
}

func mineralSeedLabel(id string) string {
	switch id {
	case "basalt":
		return locales.PresetBasalt()
	case "malachite":
		return locales.PresetMalachite()
	case "ochre":
		return locales.PresetOchre()
	case "garnet":
		return locales.PresetGarnet()
	case "feldspar":
		return locales.PresetFeldspar()
	case "obsidian":
		return locales.PresetObsidian()
	}
	return id
}

func (a *App) themeLivePreview(set proto.Settings) {
	p := a.p
	style := NormalizeColorStyle(set.ColorStyle)
	seedHex := set.SeedColor
	if col, ok := ParseSeedHex(seedHex); ok {
		seedHex = FormatHex(col)
	} else {
		seedHex = DefaultSeedHex
	}
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("theme-live-preview").Style(mygostyle.Radius(18), mygostyle.Background(p.SurfaceContainerLow), mygostyle.Padding(12), mygostyle.Gap(8)).Children(func() {
		ui.Row().Style(mygostyle.Align(mygostyle.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.ThemePreview()).Style(mygostyle.FontSize(12.5), mygostyle.FontWeight(600), mygostyle.TextColor(p.OnSurfaceVariant))
			ui.Spacer()
			// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(mygostyle.Height(22), mygostyle.Padding(0, 8), mygostyle.Gap(5), mygostyle.Radius(11), mygostyle.Background(p.SurfaceContainerHigh), mygostyle.Align(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(8), mygostyle.Height(8), mygostyle.Radius(4), mygostyle.Background(p.Primary))
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("%s · %s", strings.ToUpper(string(style)), seedHex).Style(mygostyle.Font("monospace"), mygostyle.FontSize(10.5), mygostyle.FontWeight(600), mygostyle.TextColor(p.OnSurfaceVariant))
			})
		})
		// TODO(mygo 1.0): .Background(p.SurfaceContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(mygostyle.Height(72), mygostyle.Radius(12), mygostyle.Background(p.SurfaceContainer), mygostyle.Overflow(mygostyle.Clip), mygostyle.Align(mygostyle.Stretch)).Children(func() {
			// Miniature Navigation Rail
			// TODO(mygo 1.0): .Background(p.SurfaceContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Width(28), mygostyle.Padding(8, 0), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.Background(p.SurfaceContainer)).Children(func() {
				// TODO(mygo 1.0): .Background(p.PrimaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(14), mygostyle.Height(14), mygostyle.Radius(5), mygostyle.Background(p.PrimaryContainer))
				// TODO(mygo 1.0): .Background(p.SecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(18), mygostyle.Height(10), mygostyle.Radius(5), mygostyle.Background(p.SecondaryContainer))
				// TODO(mygo 1.0): .Background(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(10), mygostyle.Height(10), mygostyle.Radius(5), mygostyle.Background(p.OutlineVariant))
			})
			// Miniature Session Sidebar
			// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Width(92), mygostyle.Padding(8, 6), mygostyle.Gap(5), mygostyle.Background(p.SurfaceContainerLow)).Children(func() {
				// TODO(mygo 1.0): .Background(p.SecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(14), mygostyle.Radius(7), mygostyle.Background(p.SecondaryContainer))
				// TODO(mygo 1.0): .Background(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(mygostyle.Percent(78)), mygostyle.Height(8), mygostyle.Radius(4), mygostyle.Background(p.OutlineVariant))
				// TODO(mygo 1.0): .Background(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(mygostyle.Percent(64)), mygostyle.Height(8), mygostyle.Radius(4), mygostyle.Background(p.OutlineVariant))
			})
			// Miniature Conversation Stage
			// TODO(mygo 1.0): .Background(p.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(mygostyle.Grow(1), mygostyle.Padding(10, 12), mygostyle.Gap(8), mygostyle.Background(p.Surface)).Children(func() {
				ui.Row().Style(mygostyle.Justify(mygostyle.End)).Children(func() {
					// TODO(mygo 1.0): .Background(p.SecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(mygostyle.Width(96), mygostyle.Height(18), mygostyle.Background(p.SecondaryContainer), mygostyle.Radius(9, 3, 9, 9))
				})
				// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(8), mygostyle.Gap(5), mygostyle.Radius(10), mygostyle.Background(p.SurfaceContainerLow)).Children(func() {
					// TODO(mygo 1.0): .Background(p.OnSurface.Alpha(.75)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(mygostyle.Width(mygostyle.Percent(82)), mygostyle.Height(7), mygostyle.Radius(3.5), mygostyle.Background(p.OnSurface.Alpha(.75)))
					// TODO(mygo 1.0): .Background(p.OnSurfaceVariant.Alpha(.5)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(mygostyle.Width(mygostyle.Percent(56)), mygostyle.Height(7), mygostyle.Radius(3.5), mygostyle.Background(p.OnSurfaceVariant.Alpha(.5)))
				})
				ui.Row().Style(mygostyle.Justify(mygostyle.End)).Children(func() {
					// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(mygostyle.Width(42), mygostyle.Height(18), mygostyle.Radius(9), mygostyle.Background(p.Primary), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Children(func() {
						// TODO(mygo 1.0): .Background(p.OnPrimary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(16), mygostyle.Height(4), mygostyle.Radius(2), mygostyle.Background(p.OnPrimary))
					})
				})
			})
		})
	})
}

func (a *App) appearancePage() {
	p := a.p
	set := a.settings()
	activeHex := DefaultSeedHex
	if col, ok := ParseSeedHex(set.SeedColor); ok {
		activeHex = FormatHex(col)
	}
	if a.seedDraft == "" {
		a.seedDraft = activeHex
	}
	a.themeLivePreview(set)

	section(p, locales.Appearance(), false)
	group(p, func() {
		r := &rows{p: p}
		r.row("set-theme", locales.Appearance(), "", func() {
			modes := []string{"", "light", "dark"}
			i := max(slices.Index(modes, set.Theme), 0)
			if next, ok := a.m3Segmented("set-theme-seg", locales.Appearance(), []string{locales.ThemeAuto(), locales.ThemeLight(), locales.ThemeDark()}, i); ok {
				s := set
				s.Theme = modes[next]
				a.do(a.C.SaveSettings(s))
			}
		})
		r.row("set-pure-black", locales.PureBlack(), locales.PureBlackNote(), func() {
			a.switchFor(set.PureBlack, locales.PureBlack(), func(v bool) {
				s := set
				s.PureBlack = v
				a.do(a.C.SaveSettings(s))
			})
		})
		r.row("set-color-style", locales.ColorStyle(), "", func() {
			styles := []ColorStyle{ColorStyleSoft, ColorStyleVivid, ColorStyleTinted, ColorStyleMonochrome}
			curStyle := NormalizeColorStyle(set.ColorStyle)
			i := max(slices.Index(styles, curStyle), 0)
			labels := []string{locales.ColorStyleSoft(), locales.ColorStyleVivid(), locales.ColorStyleTinted(), locales.ColorStyleMonochrome()}
			if next, ok := a.m3Segmented("set-style-seg", locales.ColorStyle(), labels, i); ok {
				s := set
				s.ColorStyle = string(styles[next])
				a.do(a.C.SaveSettings(s))
			}
		})
		r.row("set-seed-color", locales.SeedColor(), "", func() {
			ui.Row().Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center), mygostyle.Wrap(true)).Children(func() {
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for _, ms := range MineralSeeds {
					swatchCol, _ := ParseSeedHex(ms.Hex)
					on := strings.EqualFold(activeHex, ms.Hex)
					label := mineralSeedLabel(ms.ID)
					// TODO(mygo 1.0): .Background(swatchCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					sw := ui.ButtonBase().Key("seed:"+ms.ID).Style(mygostyle.Width(32), mygostyle.Height(32), mygostyle.Radius(16), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(swatchCol)).Label(label).Tooltip(label + " " + ms.Hex).Checked(on)
					m3Focus(sw, p)
					if on {
						// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
						sw.Style(mygostyle.BorderWidth(2), mygostyle.BorderColor(p.OnSurface))
						sw.Children(func() {
							fg := mygostyle.RGB(255, 255, 255)
							darkInk := mygostyle.RGB(0, 0, 0)
							if ContrastRatio(darkInk, swatchCol) > ContrastRatio(fg, swatchCol) {
								fg = darkInk
							}
							sym("check", 15, fg)
						})
					}
					// TODO(mygo 1.0): this handler changes a.seedDraft, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					sw.OnClick(func() {
						defer a.touch()
						s := set
						s.SeedColor = ms.Hex
						a.seedDraft = ms.Hex
						a.do(a.C.SaveSettings(s))
					})
				}
			})
		})
		r.row("set-seed-hex", locales.CustomHexColor(), "", func() {
			ui.Row().Style(mygostyle.Gap(8), mygostyle.Align(mygostyle.Center)).Children(func() {
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.seedDraft in a *ui.Signal and pass it
				// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				_ = a.textInput(&a.seedDraft).OnSubmit(a.submitter("seed")).
					Placeholder(DefaultSeedHex).Key("seed-hex-input").Label(locales.CustomHexColor()).
					Style(mygostyle.PlaceholderColor(p.OnSurfaceVariant), mygostyle.Font("monospace"), mygostyle.FontSize(12.5), mygostyle.TextColor(p.OnSurface), mygostyle.SingleLine(true), mygostyle.Width(104), mygostyle.Height(32), mygostyle.Padding(0, 10), mygostyle.Radius(10), mygostyle.Background(p.SurfaceContainerHighest))
				parsed, valid := ParseSeedHex(a.seedDraft)
				apply := a.button("seed-hex-apply", locales.Save(), "", valid && !strings.EqualFold(FormatHex(parsed), activeHex))
				apply.Disabled(!valid)
				// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
				if (a.submitted("seed") || a.clicked(apply)) && valid {
					norm := FormatHex(parsed)
					a.seedDraft = norm
					s := set
					s.SeedColor = norm
					a.do(a.C.SaveSettings(s))
				}
			})
		})
		r.row("set-size", locales.TextSize(), "", func() {
			sizes := []string{"small", "", "large"}
			i := max(slices.Index(sizes, set.TextSize), 0)
			if next, ok := a.m3Segmented("set-size-seg", locales.TextSize(), []string{locales.TextSmall(), locales.TextDefault(), locales.TextLarge()}, i); ok {
				s := set
				s.TextSize = sizes[next]
				a.do(a.C.SaveSettings(s))
			}
		})
		r.toggle("set-reduce-motion", locales.ReduceMotion(), set.ReduceMotion, false, func(on bool) {
			s := set
			s.ReduceMotion = on
			a.do(a.C.SaveSettings(s))
		})
	})
	note(p, locales.ReduceMotionNoteM3())
	section(p, locales.Conversation(), false)
	group(p, func() {
		r := &rows{p: p}
		r.row("set-detail", locales.FinishedTurns(), "", func() {
			details := []string{"", "thinking", "all"}
			i := max(slices.Index(details, set.Detail), 0)
			if next, ok := a.m3Segmented("set-detail-seg", locales.FinishedTurns(), []string{locales.DetailPlain(), locales.DetailThinking(), locales.DetailAll()}, i); ok {
				s := set
				s.Detail = details[next]
				a.do(a.C.SaveSettings(s))
			}
		})
	})
	note(p, locales.DetailNote())
}

// settingsBuildFoot shows the build version and update check in the sheet footer.
func (a *App) settingsBuildFoot() {
	p := a.p
	version, commit, built := a.version, "", ""
	if bi, ok := debug.ReadBuildInfo(); ok {
		if v := bi.Main.Version; version == "" && v != "" && v != "(devel)" {
			version = v
		}
		for _, kv := range bi.Settings {
			switch kv.Key {
			case "vcs.revision":
				commit = kv.Value[:min(7, len(kv.Value))]
			case "vcs.time":
				built, _, _ = strings.Cut(kv.Value, "T")
			case "vcs.modified":
				if kv.Value == "true" && commit != "" {
					commit += "+"
				}
			}
		}
	}
	if version == "" {
		version = "devel"
	}
	tip := strings.TrimSpace(commit + " " + built)
	// TODO(mygo 1.0): .BorderColor(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(mygostyle.Height(42), mygostyle.NoShrink(true), mygostyle.Padding(0, 14), mygostyle.Gap(6), mygostyle.Align(mygostyle.Center), mygostyle.BorderColor(p.OutlineVariant), mygostyle.BorderWidth(1, 0, 0, 0)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		v := ui.Text("Stratum "+version).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(p.OnSurfaceVariant), mygostyle.SingleLine(true))
		if tip != "" {
			v.Tooltip(tip)
		}
		ui.Spacer()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.checkUpdates != nil {
			b := ui.ButtonBase().Key("check-updates").Style(mygostyle.MinHeight(26), mygostyle.Padding(4, 10), mygostyle.Radius(13), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Label(locales.CheckForUpdates())
			m3Focus(b, p)
			m3State(b, p, mygostyle.Color{}, false)
			b.Children(func() {
				// TODO(mygo 1.0): .TextColor(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.CheckForUpdates()).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(500), mygostyle.TextColor(p.Primary), mygostyle.SingleLine(true))
			})
			b.OnClick(func() {
				defer a.touch()
				a.checkUpdates()
			})
		}
	})
}

func (a *App) accountsAndModelsPage() {
	section(a.p, locales.SettingsAccounts(), true)
	a.accountsPage()
	ui.Box().Style(mygostyle.Height(10), mygostyle.NoShrink(true))
	a.modelsPage()
}

func (a *App) accountsPage() {
	p := a.p
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(a.C.Accounts) > 0 {
		group(p, func() {
			r := rows{p: p}
			for _, acc := range a.C.Accounts {
				r.sep()
				a.accountRow(acc)
			}
		})
		ui.Box().Style(mygostyle.Height(12), mygostyle.NoShrink(true))
	}
	a.loginList()
}

func (a *App) accountRow(acc proto.Account) {
	p := a.p
	name := acc.Name
	if name == "" {
		name = acc.ID
	}
	sub := acc.Email
	if sub == "" {
		sub = locales.ApiKey()
		if acc.Subscription {
			sub = locales.Subscription()
		}
	}
	ui.Row().Key("account-row:"+acc.ID).Style(mygostyle.MinHeight(50), mygostyle.Padding(8, 10, 8, 14), mygostyle.Gap(10), mygostyle.Align(mygostyle.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(mygostyle.Width(32), mygostyle.Height(32), mygostyle.Radius(10), mygostyle.Background(p.SurfaceContainerHigh), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.NoShrink(true)).Children(func() {
			sym(providerSymbol(acc.Provider), 16, p.OnSurface)
		})
		ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(name).Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(500), mygostyle.TextColor(p.OnSurface), mygostyle.SingleLine(true))
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(mygostyle.FontSize(12), mygostyle.TextColor(p.OnSurfaceVariant), mygostyle.SingleLine(true), mygostyle.Ellipsis("…"))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if qText, qCol := formatQuota(a.now(), p, acc.Quota); qText != "" {
			// TODO(mygo 1.0): .TextColor(qCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(qText).Style(mygostyle.FontSize(11.5), mygostyle.FontWeight(500), mygostyle.TextColor(qCol), mygostyle.Background(p.SurfaceContainerHigh), mygostyle.Padding(3, 9), mygostyle.Radius(8), mygostyle.SingleLine(true))
		}
		outBtn := ui.ButtonBase().Key("logout:"+acc.ID).Style(mygostyle.Height(30), mygostyle.Padding(0, 12), mygostyle.Radius(15), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).
			Label(locales.SignOut() + " " + name)
		m3Focus(outBtn, p)
		m3State(outBtn, p, mygostyle.Transparent, false)
		outBtn.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.Error) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.SignOut()).Style(mygostyle.FontSize(12.5), mygostyle.FontWeight(500), mygostyle.TextColor(p.Error), mygostyle.SingleLine(true))
		})
		outBtn.OnClick(func() {
			defer a.touch()
			a.do(a.C.Logout(acc.ID))
		})
	})
}

func formatQuotaReset(now time.Time, q *proto.AccountQuota) string {
	if q == nil || q.ResetAt.IsZero() || !q.ResetAt.After(now) {
		return ""
	}
	d := q.ResetAt.Sub(now)
	var dur string
	switch {
	case d >= 24*time.Hour:
		dur = q.ResetAt.Local().Format("01-02")
	case d >= time.Hour:
		dur = locales.AgoHours(int(d / time.Hour))
	default:
		dur = locales.AgoMinutes(max(1, int(d/time.Minute)))
	}
	return locales.QuotaResetsIn(dur)
}

func formatQuota(now time.Time, p *Palette, q *proto.AccountQuota) (string, mygostyle.Color) {
	if q == nil || q.RemainingPct < 0 {
		return "", p.OnSurfaceVariant
	}
	col := p.Plus
	if q.RemainingPct < 15 {
		col = p.Minus
	} else if q.RemainingPct < 35 {
		col = p.Primary
	}
	text := locales.QuotaRemaining(q.RemainingPct)
	if reset := formatQuotaReset(now, q); reset != "" {
		text += " · " + reset
	}
	return text, col
}

func (a *App) modelsPage() {
	p := a.p
	set := a.settings()
	section(p, locales.NewSessions(), true)
	group(p, func() {
		r := rows{p: p}
		r.row("set-model-row", locales.DefaultModel(), locales.DefaultModelNote(), func() { a.defaultModel(set) })
		r.row("set-effort-row", locales.ReasoningEffort(), "", func() {
			a.picker("set-effort", "", effortLabel(set.Effort)).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
				for _, effort := range []string{"", "minimal", "low", "medium", "high", "xhigh"} {
					m.Item(effortLabel(effort)).ID("set-effort:" + effort).Checked(set.Effort == effort).OnClick(func() {
						defer a.touch()
						s := set
						s.Effort = effort
						a.do(a.C.SaveSettings(s))
					})
				}
			}), a.menuOptions(nil))
		})
	})

	section(p, locales.BackgroundTasks(), false)
	group(p, func() {
		r := rows{p: p}
		r.row("role:sub", locales.Subtasks(), locales.SubtasksNote(), func() {
			a.roleModel("sub", set.Sub, &a.subMenu, func(ref *proto.ModelRef) { s := set; s.Sub = ref; a.do(a.C.SaveSettings(s)) })
		})
		r.row("role:light", locales.TitlesAndSummaries(), locales.LightNote(), func() {
			a.roleModel("light", set.Light, &a.lightMenu, func(ref *proto.ModelRef) { s := set; s.Light = ref; a.do(a.C.SaveSettings(s)) })
		})
	})

	section(p, locales.WhenQuotaRunsOut(), false)
	var names []string
	for _, acc := range a.C.Accounts {
		if acc.ID != set.Account {
			names = append(names, a.accountName(acc.ID))
		}
	}
	group(p, func() {
		r := rows{p: p}
		r.toggle("set-fallback", locales.SwitchAccount(), set.Fallback && len(names) > 0, len(names) == 0, func(on bool) {
			s := set
			s.Fallback = on
			a.do(a.C.SaveSettings(s))
		})
	})
	switch len(names) {
	case 0:
		note(p, locales.FallbackNeedsAccount())
	case 1:
		note(p, locales.FallbackTo(names[0]))
	default:
		note(p, locales.FallbackOrder(strings.Join(names, locales.ListSeparator())))
	}
}

// defaultModel picks the account and model new sessions start with.
func (a *App) defaultModel(set proto.Settings) {
	account, name, model := set.Account, "", set.Model
	for _, acc := range a.C.Accounts {
		if account == "" && name == "" || acc.ID == account {
			account, name = acc.ID, acc.Name
			if model == "" {
				model = acc.Model
			}
		}
	}
	if a.menu.modelsAccount != account && a.setModelMenu {
		a.menu.modelsRequested = false
	}
	a.picker("set-model", name, model).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
		for _, acc := range a.C.Accounts {
			m.Item(acc.Name).ID("set-account:" + acc.ID).Checked(acc.ID == account).OnClick(func() {
				defer a.touch()
				s := set
				s.Account, s.Model = acc.ID, ""
				a.do(a.C.SaveSettings(s))
			})
		}
		m.Separator()
		a.modelItems(m, account, set.Model, func(id string) {
			s := set
			s.Account, s.Model = account, id
			a.do(a.C.SaveSettings(s))
		})
	}), a.menuOptions(&a.setModelMenu))
	if !a.setModelMenu && !a.subMenu && !a.lightMenu {
		a.menu.modelsRequested = false
	}
}

// roleModel picks the account and model of background work, or none for
// the default model.
func (a *App) roleModel(key string, ref *proto.ModelRef, open *bool, save func(*proto.ModelRef)) {
	name, model := "", locales.SameAsDefault()
	if ref != nil {
		name, model = a.accountName(ref.Account), ref.Model
		if ref.Effort != "" {
			model += " · " + effortLabel(ref.Effort)
		}
	}
	a.picker("role-model:"+key, name, model).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
		m.Item(locales.SameAsDefault()).ID("role-same:" + key).Checked(ref == nil).OnClick(func() {
			defer a.touch()
			save(nil)
		})
		m.Separator()
		for _, acc := range a.C.Accounts {
			m.Item(acc.Name).ID("role-account:" + key + ":" + acc.ID).Checked(ref != nil && ref.Account == acc.ID).OnClick(func() {
				defer a.touch()
				save(&proto.ModelRef{Account: acc.ID, Model: acc.Model})
			})
		}
		if ref != nil {
			m.Separator()
			if a.menu.modelsAccount != ref.Account {
				a.menu.modelsRequested = false
			}
			a.modelItems(m, ref.Account, ref.Model, func(id string) {
				r := *ref
				r.Model = id
				save(&r)
			})
			m.Separator()
			for _, effort := range []string{"", "minimal", "low", "medium", "high", "xhigh"} {
				m.Item(effortLabel(effort)).ID("role-effort:" + key + ":" + effort).Checked(ref.Effort == effort).OnClick(func() {
					defer a.touch()
					r := *ref
					r.Effort = effort
					save(&r)
				})
			}
		}
	}), a.menuOptions(open))
}

func (a *App) accountName(id string) string {
	for _, acc := range a.C.Accounts {
		if acc.ID == id && acc.Name != "" {
			return acc.Name
		}
	}
	return id
}

func modeRows() []struct{ id, icon, label, sub string } {
	return []struct{ id, icon, label, sub string }{
		{"ask", "eye", locales.ModeAsk(), locales.ModeAskSub()},
		{"auto", "shield-half", locales.ModeAuto(), locales.ModeAutoSub()},
		{"full", "shield-off", locales.ModeFullAccess(), locales.ModeFullSub()},
	}
}

func (a *App) permissionsPage() {
	p := a.p
	set := a.settings()
	mode := set.Mode
	if mode == "" {
		mode = "ask"
	}
	section(p, locales.NewSessions(), true)
	// Three cards side by side, as the mockup has them; the chosen one
	// has a darker edge.
	ui.RadioGroup(func() {
		ui.Row().Style(mygostyle.Gap(10), mygostyle.Align(mygostyle.Stretch)).Children(func() {
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, m := range modeRows() {
				// TODO(mygo 1.0): ui.RadioBase takes a signal in 1.0, not a pointer: keep chosen in a *ui.Signal and pass it
				modeS := siteSig(a, mode)
				it := ui.RadioBase(modeS, m.id).OnChange(func() {
					if v := modeS.Peek(); v != mode {
						s := set
						s.Mode = v
						a.do(a.C.SaveSettings(s))
					}
					a.touch()
				}).Key("set-mode:"+m.id).Style(mygostyle.Direction(mygostyle.Vertical), mygostyle.Grow(1), mygostyle.Basis(0), mygostyle.MinWidth(0), mygostyle.Padding(14), mygostyle.Gap(6), mygostyle.Radius(16), mygostyle.Align(mygostyle.Start), mygostyle.Justify(mygostyle.Start)).
					Label(m.label)
				m3Focus(it, p)
				fg, subCol := p.OnSurface, p.OnSurfaceVariant
				if m.id == mode {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					it.Style(mygostyle.Background(p.SecondaryContainer))
					fg, subCol = p.OnSecondaryContainer, p.OnSecondaryContainer
				} else {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					it.Style(mygostyle.Background(p.SurfaceContainerLow))
				}
				it.Children(func() {
					ui.Row().Style(mygostyle.Gap(6), mygostyle.Align(mygostyle.Center)).Children(func() {
						sym(m.icon, 16, fg)
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(m.label).Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(600), mygostyle.TextColor(fg))
					})
					// TODO(mygo 1.0): .TextColor(subCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(m.sub).Style(mygostyle.FontSize(12), mygostyle.LineHeight(1.45), mygostyle.TextColor(subCol))
				})
			}
		})
	}).Label(locales.NewSessionPermissions())
	section(p, locales.AlwaysAllowed(), false)
	group(p, func() {
		r := rows{p: p}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(set.Rules) == 0 {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.NoRules()).Style(mygostyle.FontSize(12.5), mygostyle.TextColor(p.OnSurfaceVariant), mygostyle.Padding(12, 16))
		}
		for i, rule := range set.Rules {
			what := ruleText(rule)
			r.row(fmt.Sprintf("rule:%d:%s:%s", i, rule.Tool, rule.Prefix), what, "", func() {
				a.iconButton(fmt.Sprintf("rule-x:%d", i), "x", locales.RemoveRule(what)).OnClick(func() {
					defer a.touch()
					s := set
					s.Rules = slices.Delete(slices.Clone(set.Rules), i, i+1)
					a.do(a.C.SaveSettings(s))
				})
			})
		}
	})
}

func (a *App) radioDot(on bool) {
	p := a.p
	dot := ui.Box().Style(mygostyle.Width(18), mygostyle.Height(18), mygostyle.Radius(9), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
	if !on {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		dot.Style(mygostyle.BorderWidth(1.5), mygostyle.BorderColor(p.Outline))
		return
	}
	// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
	dot.Style(mygostyle.Background(p.Primary)).Children(func() {
		// TODO(mygo 1.0): .Background(p.OnPrimary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(mygostyle.Width(6), mygostyle.Height(6), mygostyle.Radius(3), mygostyle.Background(p.OnPrimary))
	})
}

// shortcuts are the app's keys, as keys.go binds them.
func shortcuts(steers bool) []struct {
	group string
	keys  []struct{ label, key string }
} {
	type key = struct{ label, key string }
	now, queue := "⌘↩", "↩"
	if steers {
		now, queue = queue, now
	}
	return []struct {
		group string
		keys  []struct{ label, key string }
	}{
		{locales.Sessions(), []key{
			{locales.NewSession(), "⌘N"},
			{locales.CommandPalette(), "⌘K / ⇧⌘P"},
			{locales.FocusComposer(), "⌘L"},
			{locales.SwitchModel(), "⌘/"},
			{locales.SwitchPermissionMode(), "⇧Tab"},
			{locales.FindInSession(), "⌘F"},
			{locales.FindNext(), "⌘G / ⇧⌘G"},
			{locales.CopyLastReply(), "⌥⌘C"},
			{locales.Rewind(), "esc esc"},
			{locales.RecallLastPrompt(), "↑"},
			{locales.SwitchSessionPrevNext(), "⌘[ / ⌘]"},
			{locales.SessionsOneToNine(), "⌘1 – ⌘9"},
			{locales.NextWaiting(), "⌘J"},
			{locales.Archive() + " / " + locales.Unarchive(), "⇧⌘A"},
			{locales.ToggleSidebar(), "⌘B / ⌘\\"},
			{locales.ToggleInspector(), "⌘⌥I"},
			{locales.Settings(), "⌘,"},
			{locales.CloseSheetOrWindow(), "⌘W"},
			{locales.ZoomIn() + " / " + locales.ZoomOut(), "⌘+ / ⌘−"},
			{locales.ActualSize(), "⌘0"},
		}},
		{locales.Approvals(), []key{
			{locales.Allow(), "↩"}, {locales.AllowForSession(), "⌘↩"}, {locales.AllowAlways(), "⌥⌘↩"}, {locales.Deny(), "esc"},
		}},
		{locales.WhileWorking(), []key{
			{locales.Stop(), "esc / ⌘."}, {locales.SendRightAway(), now}, {locales.QueueIt(), queue},
		}},
	}
}

func (a *App) shortcutsPage() {
	p := a.p
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(mygostyle.Height(38), mygostyle.Margin(4, 0, 8, 0), mygostyle.Padding(0, 14), mygostyle.Gap(8), mygostyle.Radius(19), mygostyle.Background(p.SurfaceContainerHigh), mygostyle.Align(mygostyle.Center)).Children(func() {
		sym("search", 15, p.OnSurfaceVariant)
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.keysQuery in a *ui.Signal and pass it
		// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		a.textInput(&a.keysQuery).
			Placeholder(locales.Search()).Key("keys-search").Label(locales.SearchShortcuts()).
			Style(mygostyle.PlaceholderColor(p.OnSurfaceVariant), mygostyle.FontSize(13.5), mygostyle.TextColor(p.OnSurface), mygostyle.SingleLine(true), mygostyle.Grow(1), mygostyle.MinWidth(0))
	})
	q := strings.ToLower(strings.TrimSpace(a.keysQuery))
	found := false
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for _, g := range shortcuts(a.settings().EnterSteers) {
		var keys []struct{ label, key string }
		for _, k := range g.keys {
			if q == "" || strings.Contains(strings.ToLower(k.label+" "+k.key), q) {
				keys = append(keys, k)
			}
		}
		if len(keys) == 0 {
			continue
		}
		found = true
		section(p, g.group, false)
		group(p, func() {
			r := rows{p: p}
			for _, k := range keys {
				r.row("key:"+k.label, k.label, "", func() {
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(k.key).Style(mygostyle.Font("monospace"), mygostyle.FontSize(12), mygostyle.FontWeight(500), mygostyle.TextColor(p.OnSurfaceVariant), mygostyle.Background(p.SurfaceContainerHigh), mygostyle.Padding(3, 8), mygostyle.Radius(8), mygostyle.SingleLine(true))
				})
			}
		})
	}
	if !found {
		note(p, locales.NoShortcutMatches())
	}
}

// picker is a value that opens a menu: a muted prefix, the value and a selector mark.
func (a *App) picker(key, prefix, value string) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key(key).Style(mygostyle.Direction(mygostyle.Horizontal), mygostyle.Height(32), mygostyle.Padding(0, 10, 0, 12), mygostyle.Gap(6), mygostyle.Radius(10), mygostyle.Align(mygostyle.Center), mygostyle.NoShrink(true)).Label(strings.TrimSpace(prefix + " " + value))
	m3Focus(b, p)
	m3State(b, p, p.SurfaceContainerHigh, false)
	b.Children(func() {
		if prefix != "" {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(prefix).Style(mygostyle.FontSize(12.5), mygostyle.TextColor(p.OnSurfaceVariant), mygostyle.SingleLine(true))
		}
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(value).Style(mygostyle.FontSize(13), mygostyle.FontWeight(500), mygostyle.TextColor(p.OnSurface), mygostyle.SingleLine(true))
		sym("selector", 12, p.OnSurfaceVariant)
	})
	return b
}

// pushButton is an M3 tonal action pill button used in Settings.
func (a *App) pushButton(key, label string) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key(key).Style(mygostyle.Height(32), mygostyle.Padding(0, 14), mygostyle.Radius(16), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).Label(label)
	m3Focus(b, p)
	m3State(b, p, p.SecondaryContainer, false)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.OnSecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.FontWeight(500), mygostyle.TextColor(p.OnSecondaryContainer), mygostyle.SingleLine(true))
	})
	return b
}

func providerSymbol(provider string) string {
	switch provider {
	case "codex", "openai":
		return "brand-openai"
	case "xai":
		return "brand-x"
	case "openrouter", "fireworks", "vercel-ai-gateway", "opencode", "opencode-go":
		return "route"
	case "copilot":
		return "brand-github"
	case "kimi-coding", "kimi-coding-global":
		return "sparkles"
	}
	return "key"
}
