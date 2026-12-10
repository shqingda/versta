package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

func (a *App) closeComposerPopovers(keep string) {
	if keep != "model" {
		a.menu.modelMenu = false
	}
	if keep != "agent" {
		a.menu.agentMenu = false
	}
	if keep != "mode" {
		a.menu.modeMenu = false
	}
	if keep != "folder" {
		a.menu.folderMenu = false
	}
	if keep != "worktree" {
		a.menu.worktreeMenu = false
	}
	if keep != "branch" {
		a.menu.branchMenu = false
	}
}

func (a *App) syncMenus() {
	id := ""
	if a.C.Current != nil {
		id = a.C.Current.ID
	}
	if a.menu.modelsLoadedAccount == "" && len(a.C.Models) > 0 {
		a.menu.modelsLoadedAccount = a.modelAccount()
	}
	if a.C.Phase == client.Disconnected {
		a.menu.modelsPending = ""
	}
	if id != a.menu.session || !a.C.CanAct() {
		a.menu.modelMenu, a.menu.modeMenu, a.menu.detailMenu, a.menu.worktreeMenu, a.menu.branchMenu = false, false, false, false, false
		a.menu.modelsRequested = false
		a.menu.hoverSub = ""
		a.menu.session = id
	}
}

func (a *App) receive(f proto.Frame) {
	before := a.shape()
	streamed := false
	defer func() {
		if streamed {
			a.unseen = true
		} else {
			a.touch()
		}
	}()
	a.send(a.C.Receive(f))
	streamed = (a.streamed(before) || a.streamEnded()) && a.menu.modelsPending == ""
	a.watch()
	if f.Type == proto.FrameResponse && a.menu.modelsPending != "" && f.ID == a.menu.modelsPending {
		a.menu.modelsPending = ""
		if f.Error != nil {
			a.menu.modelsError = f.Error.Message
		} else {
			a.menu.modelsLoadedAccount = a.menu.modelsAccount
		}
	}
	if a.C.Phase == client.Disconnected {
		a.menu.modelsPending = ""
	}
}

func (a *App) menuOptions(open *bool) ui.PopoverMenuButtonOptions {
	return ui.PopoverMenuButtonOptions{Open: a.quietSig(open), Panel: style.Of(style.Background(a.p.SurfaceContainerHigh), style.Radius(16), style.FontSize(13))}
}

func (a *App) modelAccount() string {
	if a.C.Current != nil && a.C.Current.Account != "" {
		return a.C.Current.Account
	}
	if acc := a.account(); acc != nil {
		return acc.ID
	}
	return ""
}

func modelKey(account, id string) string {
	if account == "" {
		return id
	}
	return account + "/" + id
}

func (a *App) toggleFavoriteModel(account, id string) {
	if a.C.Settings == nil {
		return
	}
	k := modelKey(account, id)
	s := *a.C.Settings
	favs := slices.Clone(s.FavoriteModels)
	if idx := slices.Index(favs, k); idx >= 0 {
		favs = slices.Delete(favs, idx, idx+1)
	} else {
		favs = append(favs, k)
	}
	s.FavoriteModels = favs
	a.do(a.C.SaveSettings(s))
}

func (a *App) recordRecentModel(account, id string) {
	if a.C.Settings == nil {
		return
	}
	k := modelKey(account, id)
	s := *a.C.Settings
	rec := slices.DeleteFunc(slices.Clone(s.RecentModels), func(x string) bool { return x == k })
	rec = append([]string{k}, rec...)
	if len(rec) > 5 {
		rec = rec[:5]
	}
	if slices.Equal(s.RecentModels, rec) {
		return
	}
	s.RecentModels = rec
	a.do(a.C.SaveSettings(s))
}

func (a *App) filterModels(models []proto.Model, query string) []proto.Model {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return models
	}
	var out []proto.Model
	for _, m := range models {
		if strings.Contains(strings.ToLower(m.Name), q) || strings.Contains(strings.ToLower(m.ID), q) {
			out = append(out, m)
		}
	}
	return out
}

func (a *App) modelPill(label string) {
	if a.menu.modelsAccount != a.modelAccount() {
		a.menu.modelsRequested = false
	}
	p := a.p
	effort := effortLabel(a.C.Current.Effort)
	b := ui.ButtonBase().Key("pill:model").Style(style.Direction(style.Horizontal), style.Height(30), style.Padding(0, 10), style.Gap(5), style.Radius(10), style.Align(style.Center)).
		Label(label).Disabled(!a.C.CanAct())
	m3Focus(b, p)
	pillBg := style.Transparent
	if a.menu.modelMenu {
		pillBg = p.SurfaceContainerHigh
	}
	m3State(b, p, pillBg, false)
	b.Children(func() {
		fg, sub := p.OnSurfaceVariant, p.OnSurfaceVariant
		if a.menu.modelMenu {
			fg = p.OnSurface
		}
		// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(fg), style.SingleLine(true))
		// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(effort).Style(style.FontSize(13), style.TextColor(sub), style.SingleLine(true))
		sym("chevron-down", 12, sub)
	})
	// TODO(mygo 1.0): this handler changes a.menu.modelMenu, a.menu.modelQuery, a.menu.hoverSub, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		defer a.touch()
		a.overlayOpen() // brings a menu closed by a key into its field
		a.menu.modelMenu = !a.menu.modelMenu
		if a.menu.modelMenu {
			a.menu.modelsRequested = false
			a.closeComposerPopovers("model")
			a.menu.modelQuery = ""
			a.menu.hoverSub = ""
			a.requestModels()
		}
	})
	account := a.modelAccount()
	a.requestModels()
	if !a.menu.modelMenu {
		a.menu.modelsRequested = false
		a.menu.modelQuery = ""
		a.menu.hoverSub = ""
	}
	current := a.C.Current.Model
	set := a.settings()
	favSet := map[string]bool{}
	for _, k := range set.FavoriteModels {
		favSet[k] = true
	}
	recSet := map[string]bool{}
	for _, k := range set.RecentModels {
		recSet[k] = true
	}
	pickModel := func(id string) {
		a.do(a.C.Update(proto.SessionUpdate{Model: &id}))
		a.recordRecentModel(account, id)
		a.menu.modelMenu = false
		a.menu.hoverSub = ""
	}
	var activeModel proto.Model
	for _, m := range a.C.Models {
		if m.ID == current || (current == "" && m.Default) {
			activeModel = m
			break
		}
	}

	// TODO(mygo 1.0): ui.PopoverBase takes a signal in 1.0, not a pointer: keep a.menu.modelMenu in a *ui.Signal and pass it
	ui.PopoverBase(b, a.quietSig(&a.menu.modelMenu), func(panel ui.Element) {
		a.live(func() {
			panel.Style(style.Width(376), style.Background(p.SurfaceContainerHigh), style.Radius(18), style.Padding(8), style.Shadow(style.BoxShadow{}))
			elevation2(panel, p)
			ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.SettingsModels()).Style(style.FontSize(11.5), style.FontWeight(600), style.LetterSpacing(.02), style.TextColor(p.OnSurfaceVariant), style.Padding(4, 10, 2, 10), style.SingleLine(true))
				filtered := a.filterModels(a.C.Models, a.menu.modelQuery)
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(a.C.Models) > 4 || a.menu.modelQuery != "" {
					// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(style.Height(32), style.Padding(0, 10), style.Margin(0, 4, 2, 4), style.Gap(6), style.Radius(16), style.Background(p.SurfaceContainerHighest), style.Align(style.Center)).Children(func() {
						sym("search", 13, p.OnSurfaceVariant)
						// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.menu.modelQuery in a *ui.Signal and pass it
						// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
						a.textInput(&a.menu.modelQuery).
							Placeholder(locales.SearchModels()).
							OnTextKey(func(k ui.TextKey) bool {
								switch {
								case k.Key == ui.KeyEscape && k.Mods == 0:
									a.menu.modelMenu = false
									return true
								case k.Key == ui.KeyEnter && k.Mods == 0 && len(filtered) > 0:
									pickModel(filtered[0].ID)
									return true
								}
								return false
							}).Key("model-search").
							Label(locales.Search()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13), style.TextColor(p.OnSurface), style.Grow(1), style.SingleLine(true)).Ref(a.autoFocus(&a.menu.modelSearch))

					})
				}
				// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				switch {
				case a.menu.modelsPending != "":
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.Loading()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.Padding(8, 10))
				case a.menu.modelsError != "":
					ui.Column().Style(style.Padding(8, 10), style.Gap(2)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.ModelsLoadFailed()).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.Minus))
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(a.menu.modelsError).Style(style.FontSize(11.5), style.TextColor(p.OnSurfaceVariant))
					})
				case len(a.C.Models) == 0:
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.NoModels()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.Padding(8, 10))
				default:
					canPin := len(a.C.Models) > 1
					renderModelRow := func(sec string, m proto.Model) {
						name := m.Name
						if name == "" {
							name = m.ID
						}
						key := modelKey(account, m.ID)
						fav := favSet[key]
						selected := m.ID == current || current == "" && m.Default
						row := ui.Row().Key("m-row:"+sec+":"+m.ID).Style(style.Height(36), style.Padding(0, 8, 0, 12), style.Gap(6), style.Radius(10), style.Align(style.Center))
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						row.Group()
						hov := false // shown by the row's hover, with no making
						fg, sub := p.OnSurface, p.OnSurfaceVariant
						if selected {
							selBg := p.Surface
							if p.Dark {
								selBg = p.SurfaceContainerHighest
							}
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Style(style.Background(selBg))
						} else {
							row.Style(style.Hover(style.Background(p.Hover)))
						}
						row.Children(func() {
							if selected {
								// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(10), style.Width(3), style.Height(16), style.Radius(1.5), style.Background(p.Primary))
							}
							btn := ui.ButtonBase().Key("m-pick:"+sec+":"+m.ID).Style(style.Direction(style.Horizontal), style.Grow(1), style.MinWidth(0), style.Height(36), style.Gap(6), style.Align(style.Center)).Label(name).Checked(selected)
							m3Focus(btn, p)
							btn.Children(func() {
								weight := 450
								if selected {
									weight = 600
								}
								// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(name).Style(style.FontSize(13.5), style.FontWeight(style.Weight(weight)), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
								if ctx := contextSize(m.Context); ctx != "" {
									// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(ctx).Style(style.FontSize(11.5), style.FontFeatures("tnum"), style.TextColor(sub), style.SingleLine(true), style.NoShrink(true))
								}
							})
							btn.OnClick(func() {
								defer a.touch()
								pickModel(m.ID)
							})
							if canPin {
								pinTip := locales.FavoriteModel()
								pinCol := sub
								if fav {
									pinTip = locales.UnfavoriteModel()
									pinCol = p.Primary
								}
								pinBtn := ui.ButtonBase().Key("m-pin:"+sec+":"+m.ID).Style(style.Width(22), style.Height(22), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true), reveal(fav || hov)).Label(pinTip).Tooltip(pinTip)
								m3State(pinBtn, p, style.Color{}, false)
								pinBtn.Children(func() { sym("pin", 12, pinCol) })
								pinBtn.OnClick(func() {
									defer a.touch()
									a.toggleFavoriteModel(account, m.ID)
								})
							}
						})
					}
					renderSection := func(sec, title string, list []proto.Model) {
						if len(list) == 0 {
							return
						}
						if title != "" {
							// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(title).Style(style.FontSize(11), style.FontWeight(600), style.LetterSpacing(.03), style.TextColor(p.OnSurfaceVariant), style.Padding(6, 10, 2, 10), style.SingleLine(true))
						}
						for _, m := range list {
							renderModelRow(sec, m)
						}
					}
					a.scrollView().Style(style.MaxHeight(240)).Children(func() {
						if strings.TrimSpace(a.menu.modelQuery) != "" {
							renderSection("search", "", filtered)
							return
						}
						var favs, recents, rest []proto.Model
						for _, m := range a.C.Models {
							k := modelKey(account, m.ID)
							switch {
							case favSet[k]:
								favs = append(favs, m)
							case recSet[k]:
								recents = append(recents, m)
							default:
								rest = append(rest, m)
							}
						}
						sections := 0
						for _, n := range []int{len(favs), len(recents), len(rest)} {
							if n > 0 {
								sections++
							}
						}
						if sections <= 1 {
							renderSection("fav", "", favs)
							renderSection("rec", "", recents)
							renderSection("all", "", rest)
							return
						}
						renderSection("fav", locales.FavoriteModels(), favs)
						renderSection("rec", locales.RecentModels(), recents)
						renderSection("all", locales.AllModels(), rest)
					})
				}

				// Inline Reasoning Effort segmented bar (no hover-only flyout)
				// TODO(mygo 1.0): .Background(p.OutlineVariant.Alpha(.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(p.OutlineVariant.Alpha(.25)), style.Margin(2, 4))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if a.reasoningUnsupported() {
					ui.Row().Style(style.Padding(4, 10, 4, 10), style.Gap(6), style.Align(style.Center)).Label(locales.ReasoningEffort()).Disabled(true).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant.Alpha(.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.ReasoningEffort()).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant.Alpha(.55)), style.SingleLine(true), style.NoShrink(true))
						ui.Spacer()
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant.Alpha(.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.NoEffortSupport()).Style(style.FontSize(11.5), style.TextColor(p.OnSurfaceVariant.Alpha(.55)), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1))
					})
				} else {
					ui.Column().Style(style.Width(style.Fill), style.Padding(2, 4, 4, 4), style.Gap(6)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.ReasoningEffort()).Style(style.FontSize(11.5), style.FontWeight(600), style.LetterSpacing(.02), style.TextColor(p.OnSurfaceVariant), style.Padding(0, 6), style.SingleLine(true))
						trackBg := p.SurfaceContainerHighest
						if !p.Dark {
							trackBg = p.SurfaceContainer
						}
						effOpts := []string{"", "minimal", "low", "medium", "high", "xhigh"}
						// TODO(mygo 1.0): .Background(trackBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Key("eff-track").Style(style.Width(style.Fill), style.Height(32), style.Padding(3), style.Radius(14), style.Background(trackBg), style.Gap(2)).Children(func() {
							for _, ef := range effOpts {
								on := a.C.Current.Effort == ef
								eb := ui.ButtonBase().Key("eff:"+ef).Style(style.Direction(style.Horizontal), style.Grow(1), style.NoShrink(true), style.Height(26), style.Padding(0, 7), style.Radius(11), style.Align(style.Center), style.Justify(style.Center)).Label(effortLabel(ef)).Checked(on)
								m3Focus(eb, p)
								fg, weight := p.OnSurfaceVariant, 500
								if on {
									selBg := p.Surface
									if p.Dark {
										selBg = p.SurfaceContainerHighest
									}
									// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
									eb.Style(style.Background(selBg))
									fg, weight = p.OnSurface, 600
								} else {
									m3State(eb, p, style.Transparent, false)
								}
								eb.Children(func() {
									// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(effortLabel(ef)).Style(style.FontSize(11.5), style.FontWeight(style.Weight(weight)), style.TextColor(fg), style.SingleLine(true))
								})
								eb.OnClick(func() {
									defer a.touch()
									e := ef
									a.do(a.C.Update(proto.SessionUpdate{Effort: &e}))
								})
							}
						})
					})
				}

				// Inline Quota & Context Usage summary
				acc := a.account()
				hasQuota := acc != nil && acc.Quota != nil && acc.Quota.RemainingPct >= 0
				mInfo, okInfo := a.modelInfo()
				window := 0
				if okInfo && mInfo.Context > 0 {
					window = mInfo.Context
				} else if activeModel.Context > 0 {
					window = activeModel.Context
				}
				hasCtx := a.C.Current != nil && window > 0
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if hasQuota || hasCtx {
					// TODO(mygo 1.0): .Background(p.OutlineVariant.Alpha(.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(p.OutlineVariant.Alpha(.25)), style.Margin(2, 4))
					ui.Column().Style(style.Width(style.Fill), style.Padding(4, 10, 6, 10), style.Gap(8)).Children(func() {
						if hasQuota {
							q := acc.Quota
							pct := max(0, min(100, q.RemainingPct))
							qTitle := locales.UsageQuota()
							if acc.Name != "" {
								qTitle = acc.Name
							}
							ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
									// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(qTitle).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
									pctCol := p.OnSurfaceVariant
									if pct < 15 {
										pctCol = p.Minus
									}
									// TODO(mygo 1.0): .TextColor(pctCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(locales.QuotaRemaining(pct)).Style(style.FontSize(11.5), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(pctCol), style.SingleLine(true), style.NoShrink(true))
								})
								barCol := p.Primary
								if pct < 15 {
									barCol = p.Minus
								}
								// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(style.Fill), style.Height(4), style.Radius(2), style.Background(p.SurfaceContainerHighest), style.Overflow(style.Clip)).Children(func() {
									// TODO(mygo 1.0): .WidthPercent(float32(pct)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(barCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(style.Percent(float32(pct))), style.Height(4), style.Radius(2), style.Background(barCol))
								})
								if reset := formatQuotaReset(a.now(), q); reset != "" {
									// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(reset).Style(style.FontSize(11), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
								}
							})
						}
						if hasCtx {
							used := a.C.LastInput
							pct := min(100, (used*100+window/2)/window)
							ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
								ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
									// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Text(locales.UsageSession()).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
									// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Textf("%d%%", pct).Style(style.FontSize(11.5), style.FontWeight(600), style.FontFeatures("tnum"), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.NoShrink(true))
								})
								barCol := p.Secondary
								if pct >= 85 {
									barCol = p.Minus
								}
								// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Box().Style(style.Width(style.Fill), style.Height(4), style.Radius(2), style.Background(p.SurfaceContainerHighest), style.Overflow(style.Clip)).Children(func() {
									// TODO(mygo 1.0): .WidthPercent(float32(pct)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									// TODO(mygo 1.0): .Background(barCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
									ui.Box().Style(style.Width(style.Percent(float32(pct))), style.Height(4), style.Radius(2), style.Background(barCol))
								})
								subLine := locales.ContextUsed(tokens(used), tokens(window))
								if cost := a.turnCost(a.C.Usage); cost != "" {
									subLine += " · " + cost
								}
								// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(subLine).Style(style.FontSize(11), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"))
							})
						}
					})
				}
			})
		})
	}, ui.Placement{Side: ui.SideTop, Offset: 8})
}

// modelItems lists an account's models in a menu, asking for them once
// per opening, with current checked.
func (a *App) modelItems(m *ui.Menu, account, current string, choose func(id string)) {
	if !a.menu.modelsRequested {
		a.menu.modelsRequested = true
		a.menu.modelsAccount, a.menu.modelsError = account, ""
		cmds, err := a.C.ListModels(account)
		if err == nil {
			a.menu.modelsPending = cmds[0].ID
		} else {
			a.menu.modelsError = err.Error()
		}
		a.do(cmds, err)
	}
	switch {
	case a.menu.modelsPending != "":
		m.Item(locales.Loading()).Disabled(true)
	case a.menu.modelsError != "":
		m.Item(locales.ModelsLoadFailed()).Subtitle(a.menu.modelsError).Disabled(true)
	case len(a.C.Models) == 0:
		m.Item(locales.NoModels()).Disabled(true)
	default:
		for _, model := range a.C.Models {
			name := model.Name
			if name == "" {
				name = model.ID
			}
			selected := model.ID == current || current == "" && model.Default
			item := m.Item(name).ID(model.ID).Checked(selected).Trailing(contextSize(model.Context))
			item.OnClick(func() {
				defer a.touch()
				choose(model.ID)
			})
		}
	}
}

func contextSize(n int) string {
	switch {
	case n <= 0:
		return ""
	case n >= 1_000_000:
		return fmt.Sprintf("%gM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%gK", float64(n)/1_000)
	default:
		return fmt.Sprint(n)
	}
}

func (a *App) reasoningUnsupported() bool {
	if a.menu.modelsLoadedAccount != a.modelAccount() {
		return false
	}
	for _, model := range a.C.Models {
		if model.ID == a.C.Current.Model || a.C.Current.Model == "" && model.Default {
			return !model.Reasoning
		}
	}
	return false
}

func (a *App) modePill(label string) {
	p := a.p
	full := a.C.Current != nil && a.C.Current.Mode == "full"
	b := ui.ButtonBase().Key("pill:mode").Style(style.Direction(style.Horizontal), style.Height(30), style.Padding(0, 10), style.Gap(5), style.Radius(10), style.Align(style.Center)).Label(label)
	m3Focus(b, p)
	base := style.Transparent
	if a.menu.modeMenu {
		base = p.SurfaceContainerHigh
	}
	m3State(b, p, base, false)
	b.Children(func() {
		col := p.OnSurfaceVariant
		weight := 500
		if full {
			col = p.Error
			weight = 600
		}
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.SingleLine(true))
		sym("chevron-down", 12, col)
	})
	wasOpen := a.menu.modeMenu
	b.Disabled(!a.C.CanAct()).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
		for _, mode := range []struct{ id, description string }{
			{"ask", locales.ModeAskShort()},
			{"auto", locales.ModeAutoShort()},
			{"full", locales.ModeFullShort()},
		} {
			m.Item(modeName(mode.id)).ID(mode.id).Subtitle(mode.description).Checked(a.C.Current.Mode == mode.id).OnClick(func() {
				defer a.touch()
				a.do(a.C.Update(proto.SessionUpdate{Mode: &mode.id}))
			})
		}
	}), a.menuOptions(&a.menu.modeMenu))
	if a.menu.modeMenu && !wasOpen {
		a.closeComposerPopovers("mode")
	}
}

func phaseText(phase client.Phase) string {
	switch phase {
	case client.Starting:
		return locales.PhaseStarting()
	case client.Handshaking:
		return locales.PhaseConnecting()
	case client.Syncing:
		return locales.PhaseSyncing()
	case client.Ready:
		return locales.PhaseReady()
	case client.Disconnected:
		return locales.PhaseDisconnected()
	default:
		return locales.PhaseUnknown()
	}
}

// folderPill moves a session not yet begun to another folder: one the
// sidebar knows, or one chosen with the open panel.
func (a *App) folderPill(cur *proto.Session) {
	p := a.p
	curDir := cur.Cwd
	if cur.Repo != "" {
		curDir = cur.Repo
	}
	name := filepath.Base(curDir)
	b := ui.ButtonBase().Key("pill:folder").Style(style.Direction(style.Horizontal), style.Height(28), style.Padding(0, 10), style.Gap(6), style.Radius(8), style.Align(style.Center)).
		Label(name).Disabled(!a.C.CanAct())
	m3Focus(b, p)
	m3State(b, p, style.Color{}, false)
	b.Children(func() {
		projectSwatch(p, name)
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(name).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
	})
	b.PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
		seen := map[string]bool{}
		for _, s := range a.C.Sessions {
			dirPath := s.Cwd
			if s.Repo != "" {
				dirPath = s.Repo
			}
			if seen[dirPath] {
				continue
			}
			seen[dirPath] = true
			m.Item(filepath.Base(dirPath)).ID("folder:" + dirPath).Checked(dirPath == curDir).OnClick(func() {
				defer a.touch()
				a.moveTo(dirPath)
			})
		}
		if a.pickDir != nil && a.update != nil {
			m.Separator()
			m.Item(locales.ChooseFolder()).ID("folder:choose").OnClick(func() {
				defer a.touch()
				go func() {
					if dir := a.pickDir(); dir != "" {
						a.post(func() { a.moveTo(dir) })
					}
				}()
			})
		}
	}), a.menuOptions(&a.menu.folderMenu))
}

// worktreePill toggles whether a session not yet begun runs in an isolated git worktree.
func (a *App) worktreePill(cur *proto.Session) {
	icon, label := "device-laptop", locales.Local()
	if cur.Worktree {
		icon, label = "git-branch", locales.Worktree()
	}
	a.pill("worktree", icon, label, true).Disabled(!a.C.CanAct()).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
		for _, opt := range []struct {
			on          bool
			label, desc string
		}{
			{false, locales.Local(), locales.LocalSub()},
			{true, locales.Worktree(), locales.WorktreeSub()},
		} {
			wt := opt.on
			m.Item(opt.label).ID(fmt.Sprintf("worktree:%v", wt)).Subtitle(opt.desc).Checked(cur.Worktree == wt).OnClick(func() {
				defer a.touch()
				if cur.Worktree != wt {
					a.do(a.C.Update(proto.SessionUpdate{Worktree: &wt}))
				}
			})
		}
	}), a.menuOptions(&a.menu.worktreeMenu))
}

// branchPill switches the git branch of a new session before it starts.
func (a *App) branchPill(cur *proto.Session) {
	if a.C.Workspace.Branch == "" || cur.Worktree {
		return
	}
	a.pill("branch", "git-branch", a.C.Workspace.Branch, true).Disabled(!a.C.CanAct() || len(a.C.Workspace.Branches) == 0).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
		for _, br := range a.C.Workspace.Branches {
			branch := br
			m.Item(branch).ID("branch:" + branch).Checked(branch == a.C.Workspace.Branch).OnClick(func() {
				defer a.touch()
				if branch != a.C.Workspace.Branch {
					a.do(a.C.Checkout(branch))
				}
			})
		}
	}), a.menuOptions(&a.menu.branchMenu))
}

// moveTo starts the session over in dir: a new one there, and the empty
// one here goes.
func (a *App) moveTo(dir string) {
	cur := a.C.Current
	if cur == nil || dir == cur.Cwd {
		return
	}
	// Both are asked while the client is ready; the new one goes first.
	var drop []proto.Command
	var dropErr error
	if len(a.C.Entries) == 0 {
		drop, dropErr = a.C.Delete(cur.ID)
	}
	cmds, err := a.C.NewSessionIn(dir)
	if a.do(cmds, err); err == nil && drop != nil {
		a.do(drop, dropErr)
	}
}

// pickFolder is the system's open panel, for one folder.
func pickFolder() string {
	paths, _ := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.ChooseFolder(), Directory: true, CreateDirectories: true})
	if len(paths) == 0 {
		return ""
	}
	return paths[0]
}

// requestModels asks for the account's models once while the model menu
// shows.
func (a *App) requestModels() {
	if !a.menu.modelMenu || a.menu.modelsRequested {
		return
	}
	account := a.modelAccount()
	a.menu.modelsRequested = true
	a.menu.modelsAccount, a.menu.modelsError = account, ""
	cmds, err := a.C.ListModels(account)
	if err == nil {
		a.menu.modelsPending = cmds[0].ID
	} else {
		a.menu.modelsError = err.Error()
	}
	a.do(cmds, err)
}
