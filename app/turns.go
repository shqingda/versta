package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/llm"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

// work renders a finished turn's folded steps as a FlClash-style tonal expansion card
// with discrete stat pills instead of middle-dot joined metadata.
func (a *App) work(steps []*client.Entry, t int) {
	p := a.p
	key := fmt.Sprintf("work:%d", steps[0].Key)
	open := a.opened[key]
	label := locales.Worked()
	if tu := a.C.Turns[t]; !tu.Start.IsZero() && !tu.End.IsZero() {
		label += " " + span(tu.End.Sub(tu.Start))
	}
	files, runs := map[string]bool{}, 0
	for _, e := range steps {
		switch {
		case e.Role != client.Tool || e.Failed:
		case e.Text == "edit_file" || e.Text == "write_file":
			files[e.Detail] = true
		case e.Text == "shell":
			runs++
		}
	}

	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("work-card:"+key).Style(style.Margin(4, 0, 8, 0), style.Radius(16), style.Background(p.SurfaceContainerLow), style.Overflow(style.Clip)).Children(func() {
		row := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(36), style.Padding(0, 12), style.Gap(8), style.Align(style.Center)).
			Label(label).Expanded(open)
		m3Focus(row, p)
		m3State(row, p, style.Transparent, false)
		// TODO(mygo 1.0): this handler changes open, a.opened[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			defer a.touch()
			open = !open
			a.opened[key] = open
		})
		row.Children(func() {
			disclosureChevron(key, open, 12, p.OnSurfaceVariant)
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.OnSurface), style.SingleLine(true), style.NoShrink(true))
			if len(files) > 0 {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("·  "+locales.TurnFilesEdited(len(files))).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
			}
			if runs > 0 {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text("·  "+locales.TurnCommandsRan(runs)).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
			}
			ui.Spacer()
		})
		if !open {
			return
		}
		a.inWork = true
		defer func() { a.inWork = false }()
		// TODO(mygo 1.0): .BorderColor(p.OutlineVariant.Alpha(.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		ui.Column().Key("work-body:"+key).Style(a.enter(ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0)), style.Padding(4, 12, 10, 12), style.BorderColor(p.OutlineVariant.Alpha(.20)), style.BorderWidth(1, 0, 0, 0)).
			Children(func() {
				for i := 0; i < len(steps); {
					var it item
					var ok bool
					it, ok, i = a.row(steps, i, -1, nil)
					if !ok {
						continue
					}
					ui.Column().Key(it.key()).Children(func() {
						if it.fold != nil {
							a.fold(it.fold)
						} else {
							a.body(it.e)
						}
					})
				}
			})
	})
}

// span says how long something took: "38 秒", "2 分 5 秒".
func span(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	switch {
	case s < 60:
		return locales.DurationSeconds(max(s, 1))
	case s < 3600 && s%60 == 0:
		return locales.DurationMinutes(s / 60)
	case s < 3600:
		return locales.DurationMinutesSeconds(s/60, s%60)
	}
	return locales.DurationHoursMinutes(s/3600, s%3600/60)
}

func tokens(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 1000000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1000)) + "k"
	}
	return trimZero(fmt.Sprintf("%.1f", float64(n)/1000000)) + "M"
}

func trimZero(s string) string {
	if len(s) > 2 && s[len(s)-2:] == ".0" {
		return s[:len(s)-2]
	}
	return s
}

// summary closes a finished turn with an M3 tonal file-changes action bar.
func (a *App) summary(t int) {
	p := a.p
	tu := a.C.Turns[t]
	var ch *proto.ChangeTurn
	for i, x := range a.C.Changes.Turns {
		if x.TurnSeq == tu.Seq && tu.Seq != 0 {
			ch = &a.C.Changes.Turns[i]
		}
	}
	if ch != nil && len(ch.Files) > 0 {
		add, del := a.totals([]proto.ChangeTurn{*ch})
		reverted := a.C.Changes.Reverted[ch.TurnSeq]
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.MinHeight(44), style.Padding(6, 8, 6, 14), style.Gap(8), style.Radius(16), style.Background(p.SurfaceContainerLow), style.Margin(8, 0, 6, 0), style.Align(style.Center)).Children(func() {
			sym("files", 16, p.Primary)
			what := locales.ChangedFiles(len(ch.Files))
			if reverted {
				what = locales.UndidFiles(len(ch.Files))
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(what).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if add > 0 {
				// TODO(mygo 1.0): .TextColor(p.Plus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("+%d", add).Style(style.Font("monospace"), style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.Plus))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if del > 0 {
				// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("−%d", del).Style(style.Font("monospace"), style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.Minus))
			}
			ui.Spacer()
			label, icon := locales.UndoAll(), "arrow-back-up"
			if reverted {
				label, icon = locales.Redo(), "arrow-forward-up"
			}
			undo := ui.ButtonBase().Key(fmt.Sprintf("undo:%d", ch.TurnSeq)).Style(style.Direction(style.Horizontal), style.Height(30), style.Padding(0, 10), style.Gap(6), style.Radius(8), style.Align(style.Center)).Label(label).Disabled(a.C.Busy)
			m3Focus(undo, p)
			m3State(undo, p, style.Transparent, false)
			if a.C.Busy {
				undo.Tooltip(locales.CantRestoreWhileRunning())
			}
			undo.Children(func() {
				sym(icon, 14, p.OnSurfaceVariant)
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
			})
			undo.OnClick(func() {
				defer a.touch()
				a.do(a.C.Revert(ch.TurnSeq, "", reverted))
			})
			revBtn := ui.ButtonBase().Key(fmt.Sprintf("review:%d", ch.TurnSeq)).Style(style.Direction(style.Horizontal), style.Height(30), style.Padding(0, 12), style.Gap(6), style.Radius(8), style.Align(style.Center)).Label(locales.ViewChanges())
			m3Focus(revBtn, p)
			m3State(revBtn, p, p.SurfaceContainerHigh, false)
			revBtn.Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.ViewChanges()).Style(style.FontSize(12.5), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true))
			})
			// TODO(mygo 1.0): this handler changes a.rv.open, a.rv.tab, a.rv.uncommitted, a.rv.branch, a.rv.turn, a.rv.sel, a.rv.jump, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			revBtn.OnClick(func() {
				defer a.touch()
				a.rv.open, a.rv.tab, a.rv.uncommitted, a.rv.branch, a.rv.turn = true, "", false, false, ch.TurnSeq
				key := client.DiffKey(ch.TurnSeq, ch.Files[0].Path)
				a.rv.sel, a.rv.jump = key, key
			})
		})
	}
}

func (a *App) modelInfo() (proto.Model, bool) {
	cur := a.C.Current
	if cur == nil || cur.Model == "" {
		return proto.Model{}, false
	}
	for _, m := range a.C.Models {
		if m.ID == cur.Model {
			return m, true
		}
	}
	provider, _, _ := strings.Cut(cur.Account, "/")
	if m, ok := llm.FindModel(provider, cur.Model); ok {
		return proto.Model{
			ID: m.ID, Name: m.Name, Context: m.Context, Reasoning: m.Reasoning, Images: m.Images,
			Input: m.Price.Input, Output: m.Price.Output, CacheRead: m.Price.CacheRead, CacheWrite: m.Price.CacheWrite,
		}, true
	}
	return proto.Model{}, false
}

func (a *App) turnCost(u llm.Usage) string {
	m, ok := a.modelInfo()
	if !ok {
		return ""
	}
	return formatCost(costOf(m, u))
}

func costOf(m proto.Model, u llm.Usage) float64 {
	fresh := max(0, u.Input-u.CacheRead-u.CacheWrite)
	return (float64(fresh)*m.Input + float64(u.Output)*m.Output +
		float64(u.CacheRead)*m.CacheRead + float64(u.CacheWrite)*m.CacheWrite) / 1e6
}

func formatCost(d float64) string {
	if d <= 0 {
		return ""
	}
	if d < 0.01 {
		return "<$0.01"
	}
	return fmt.Sprintf("$%.2f", d)
}

func (a *App) editLine(e *client.Entry, path, oldText, newText string) bool {
	p := a.p
	if a.stats == nil {
		a.stats = map[string][2]int{}
	}
	st, ok := a.stats[e.CallID]
	if !ok {
		lines, _ := lineDiff(oldText, newText)
		for _, l := range lines {
			switch l.sign {
			case "+":
				st[0]++
			case "−":
				st[1]++
			}
		}
		a.stats[e.CallID] = st
	}
	t, _ := toolFor(e.Text)
	key := "card:" + e.CallID
	open := a.opened[key]
	row := ui.ButtonBase().Key("line:"+e.CallID).Style(style.Direction(style.Horizontal), style.Height(28), style.Padding(0, 6), style.Margin(0, -6), style.Gap(8), style.Radius(8), style.Align(style.Center)).Label(t.verb + " " + path).Expanded(open)
	m3Focus(row, p)
	m3State(row, p, style.Transparent, false)
	// TODO(mygo 1.0): this handler changes open, a.opened[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		defer a.touch()
		open = !open
		a.opened[key] = open
	})
	row.Children(func() {
		ui.Box().Style(style.Width(16), style.Align(style.Center), style.Justify(style.Center)).Children(func() { sym(t.symbol, 15, p.OnSurfaceVariant) })
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(t.verb).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(path).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
		// TODO(mygo 1.0): .TextColor(p.Plus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(nonzero(st[0])) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("+%d", st[0]).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.Plus), style.NoShrink(true), style.Opacity(nonzero(st[0])))
		// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(nonzero(st[1])) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("−%d", st[1]).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.Minus), style.NoShrink(true), style.Opacity(nonzero(st[1])))
		ui.Spacer()
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		row.Group()
		ui.Box().Style(reveal(open)).Children(func() {
			sym(map[bool]string{true: "chevron-down", false: "chevron-right"}[open], 10, p.OnSurfaceVariant)
		})
	})
	return open
}

func (a *App) thought(e *client.Entry) {
	p := a.p
	if !e.Done {
		a.running()
		return
	}
	label := locales.Thinking()
	if e.Took > 0 {
		label = locales.ThoughtFor(span(e.Took))
	}
	key := fmt.Sprintf("thought:%d", e.Key)
	open, set := a.opened[key]
	if !set {
		open = a.settings().Detail != ""
	}
	row := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(28), style.Padding(0, 6), style.Margin(0, -6), style.Gap(7), style.Radius(8), style.Align(style.Center)).Label(label).Expanded(open)
	if a.inWork {
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Height(26)).Style(style.Gap(8))
	}
	m3Focus(row, p)
	m3State(row, p, style.Transparent, false)
	// TODO(mygo 1.0): this handler changes open, a.opened[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		defer a.touch()
		open = !open
		a.opened[key] = open
	})
	row.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.inWork {
			ui.Box().Style(style.Width(16), style.Align(style.Center), style.Justify(style.Center)).Children(func() { sym("bulb", 15, p.OnSurfaceVariant) })
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
		} else {
			disclosureChevron(key, open, 12, p.OnSurfaceVariant)
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
		}
		ui.Spacer()
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if open {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		ui.Column().Key("thought-body:" + key).
			Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strings.TrimSpace(e.Text)).Style(a.enter(ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0)), style.FontSize(13.5), style.LineHeight(1.55), style.TextColor(p.OnSurfaceVariant), style.Padding(4, 0, 8, 22)).Selectable()
			})
	}
}

var rings = map[ringKey]*ui.SVG{}

type ringKey struct {
	pct        int
	track, arc uint32
}

func ring(p *Palette, pct int, alert bool) *ui.SVG {
	pct = max(0, min(100, pct))
	arc := p.Primary
	if alert {
		arc = p.Error
	}
	key := ringKey{pct, argbFromColor(p.OutlineVariant), argbFromColor(arc)}
	if svg, ok := rings[key]; ok {
		return svg
	}
	hex := func(col style.Color) string {
		return fmt.Sprintf("rgba(%d,%d,%d,%.3f)", col.R, col.G, col.B, float64(col.A)/255)
	}
	const circ = 2 * 3.14159265 * 6
	doc := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">`+
		`<circle cx="8" cy="8" r="6" stroke="%s" stroke-width="1.8"/>`+
		`<circle cx="8" cy="8" r="6" stroke="%s" stroke-width="1.8" stroke-linecap="round" stroke-dasharray="%.2f %.2f" transform="rotate(-90 8 8)"/></svg>`,
		hex(p.OutlineVariant), hex(arc), circ*float64(pct)/100, circ)
	svg := ui.MustParseSVG([]byte(doc))
	if len(rings) > 128 {
		clear(rings)
	}
	rings[key] = svg
	return svg
}

func (a *App) contextRing() {
	p := a.p
	if a.C.Current == nil || a.C.LastInput == 0 {
		return
	}
	m, ok := a.modelInfo()
	if !ok || m.Context == 0 {
		return
	}
	window := m.Context
	pct := min(100, (a.C.LastInput*100+window/2)/window)
	svg := ring(p, pct, pct >= 85)
	tip := fmt.Sprintf("%d%% — %s", pct, locales.ContextUsed(tokens(a.C.LastInput), tokens(window)))
	if total := a.turnCost(a.C.Usage); total != "" {
		tip += " (" + total + ")"
	}
	ui.Row().Style(style.Height(30), style.Gap(5), style.Padding(0, 6), style.Align(style.Center)).Tooltip(tip).Children(func() {
		ui.Image(svg).Style(style.Width(15), style.Height(15))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if pct >= 50 {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d%%", pct).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.FontFeatures("tnum"))
		}
	})
}
