package app

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
)

// rewind is the /rewind menu: pick a prompt, then what to put back.
// Claude Code offers the same three restores.
type rewind struct {
	open      bool
	step      string // prompts, or actions
	sel       int
	seq       int64
	prompt    string
	bubble    bool // opened from a message, so Esc closes
	scrollSel bool // scroll selected row into view once after ↑/↓
}

type rewindPrompt struct {
	seq  int64
	text string
}

type rewindAct struct {
	action, label string
}

// rewindPrompts are the finished prompts of this session, oldest first.
func (a *App) rewindPrompts() []rewindPrompt {
	var out []rewindPrompt
	seen := map[int]bool{}
	for _, e := range a.C.Entries {
		// A message sent while the turn ran has no checkpoint of its own.
		if !a.rewindable(e) || seen[e.Turn] {
			continue
		}
		seen[e.Turn] = true
		text := e.Text
		if text == "" {
			text = locales.ImagesPlaceholder(len(e.Images))
		}
		out = append(out, rewindPrompt{a.C.Turns[e.Turn].Seq, text})
	}
	return out
}

func (a *App) rewindable(e *client.Entry) bool {
	if a.C.Busy || e == nil || e.Role != client.User || e.Typed {
		return false
	}
	if e.Turn < 0 || e.Turn >= len(a.C.Turns) || !a.C.Turns[e.Turn].Done || a.C.Turns[e.Turn].Seq <= 0 {
		return false
	}
	// The prompt is the first message of the turn. One sent while it ran
	// is not its own checkpoint.
	for _, other := range a.C.Entries {
		if other == e {
			break
		}
		if other.Role == client.User && !other.Typed && other.Turn == e.Turn && (other.Text != "" || len(other.Images) > 0) {
			return false
		}
	}
	return e.Text != "" || len(e.Images) > 0
}

// rewindActions are the restores for the prompt picked. Code restores
// show only when a later turn still has file changes.
func (a *App) rewindActions() []rewindAct {
	code := false
	for _, t := range a.C.Changes.Turns {
		if t.TurnSeq >= a.rewind.seq && len(t.Files) > 0 && !a.C.Changes.Reverted[t.TurnSeq] {
			code = true
			break
		}
	}
	var acts []rewindAct
	if code {
		acts = append(acts, rewindAct{"both", locales.RewindCodeAndChat()})
	}
	acts = append(acts, rewindAct{"conversation", locales.RewindChat()})
	if code {
		acts = append(acts, rewindAct{"code", locales.RewindCode()})
	}
	acts = append(acts, rewindAct{"summarize", locales.RewindSummarize()})
	if prompts := a.rewindPrompts(); len(prompts) > 0 && prompts[0].seq < a.rewind.seq {
		acts = append(acts, rewindAct{"summarize_before", locales.RewindSummarizeBefore()})
	}
	return acts
}

func (a *App) rewindShell(seq int64) bool {
	for _, e := range a.C.Entries {
		if e.Role != client.Tool || e.Text != "shell" {
			continue
		}
		if e.Typed && e.Seq >= seq {
			return true
		}
		if e.Turn >= 0 && e.Turn < len(a.C.Turns) && a.C.Turns[e.Turn].Seq >= seq {
			return true
		}
	}
	return false
}

func (a *App) openRewind() {
	a.rewind = rewind{open: true, step: "prompts"}
	if a.C.Current != nil && a.C.Changes.Stale && a.C.Phase == client.Ready {
		a.quiet(a.C.ListChanges())
	}
}

// rewindButton sits by a user message and opens the restores for it.
func (a *App) rewindButton(e *client.Entry, shown bool) {
	p := a.p
	seq := a.C.Turns[e.Turn].Seq
	b := ui.ButtonBase().Key("rewind-msg:"+strconv.FormatInt(seq, 10)).Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center)).Label(locales.RewindTo()).Tooltip(locales.RewindTo())
	m3Focus(b, p)
	target := float32(0)
	if shown || b.Focused() || a.rewind.open && a.rewind.seq == seq {
		target = 1
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	b.Style(reveal(target == 1))
	m3State(b, p, s.Color{}, false)
	b.Children(func() { sym("history", 14, p.OnSurfaceVariant) })
	b.OnClick(func() {
		defer a.touch()
		text := e.Text
		if text == "" {
			text = locales.ImagesPlaceholder(len(e.Images))
		}
		a.openRewindAt(seq, text)
	})
}

func (a *App) openRewindAt(seq int64, prompt string) {
	a.openRewind()
	a.rewind.step, a.rewind.seq, a.rewind.prompt, a.rewind.bubble = "actions", seq, prompt, true
}

func (a *App) editAndResend(seq int64, text string) {
	a.draft, a.toEnd = text, true
	a.drafts.kept, a.drafts.last = a.draft, a.draft
	a.drafts.since = time.Now()
	if a.now != nil {
		a.drafts.since = a.now()
	}
	a.rewind = rewind{}
	a.do(a.C.Rewind(seq, "conversation"))
	a.composerInput.Focus()
}

func (a *App) editResendButton(e *client.Entry, shown bool) {
	p := a.p
	seq := a.C.Turns[e.Turn].Seq
	b := ui.ButtonBase().Key("edit-msg:"+strconv.FormatInt(seq, 10)).Style(s.Width(28), s.Height(28), s.Radius(14), s.Align(s.Center), s.Justify(s.Center)).Label(locales.EditAndResend()).Tooltip(locales.EditAndResend())
	m3Focus(b, p)
	target := float32(0)
	if shown || b.Focused() {
		target = 1
	}
	// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	b.Style(reveal(target == 1))
	m3State(b, p, s.Color{}, false)
	b.Children(func() { sym("pencil", 14, p.OnSurfaceVariant) })
	b.OnClick(func() {
		defer a.touch()
		a.editAndResend(seq, e.Text)
	})
}

func (a *App) rewindCount() int {
	if !a.rewind.open {
		return 0
	}
	if a.rewind.step == "actions" {
		return len(a.rewindActions())
	}
	return len(a.rewindPrompts())
}

func (a *App) rewindPick() {
	if a.rewind.step == "actions" {
		acts := a.rewindActions()
		if len(acts) == 0 {
			return
		}
		a.rewindDo(acts[min(a.rewind.sel, len(acts)-1)].action)
		return
	}
	prompts := a.rewindPrompts()
	if len(prompts) == 0 {
		return
	}
	p := prompts[min(a.rewind.sel, len(prompts)-1)]
	a.rewind.step, a.rewind.seq, a.rewind.prompt, a.rewind.sel = "actions", p.seq, p.text, 0
}

func (a *App) rewindDo(action string) {
	if action == "both" || action == "conversation" {
		a.draft, a.toEnd = a.rewind.prompt, true
		a.drafts.kept, a.drafts.last = a.draft, a.draft
		a.drafts.since = time.Now()
		if a.now != nil {
			a.drafts.since = a.now()
		}
	}
	seq := a.rewind.seq
	a.rewind = rewind{}
	a.do(a.C.Rewind(seq, action))
}

// rewindMenu is the list over the composer.
func (a *App) rewindMenu() {
	w := &a.rewind
	if !w.open {
		return
	}
	p := a.p
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	list := ui.Column().Key("rewind-menu").Style(a.enter(animFast, s.Opacity(0), s.Y(6), s.Scale(.985)), s.Margin(0, 8, 8, 8), s.Padding(6), s.Radius(16), s.Background(p.SurfaceContainerHigh))
	elevation2(list, p)
	list.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.Rewind()).Style(s.FontSize(12), s.FontWeight(600), s.LetterSpacing(.18), s.TextColor(p.OnSurfaceVariant), s.Margin(6, 10, 2, 10))
		a.scrollView().Style(s.MaxHeight(320)).Children(func() {
			if w.step == "actions" {
				a.rewindActionRows()
				return
			}
			prompts := a.rewindPrompts()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(prompts) == 0 {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.RewindEmpty()).Style(s.FontSize(13), s.TextColor(p.OnSurfaceVariant), s.Padding(8, 10))
				return
			}
			w.sel = min(w.sel, len(prompts)-1)
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for i, pr := range prompts {
				row := ui.ButtonBase().Key("rewind:"+strings.TrimSpace(pr.text)).Style(s.Direction(s.Horizontal), s.Height(34), s.Padding(0, 10), s.Radius(10), s.Align(s.Center), s.Justify(s.Start)).Label(pr.text)
				m3Focus(row, p)
				fg, sub := p.OnSurface, p.OnSurfaceVariant
				if i == w.sel {
					// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
					row.Style(s.Background(p.SecondaryContainer))
					fg = p.OnSecondaryContainer
					if w.scrollSel {
						// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
						w.scrollSel = false
					}
				} else {
					m3State(row, p, s.Color{}, false)
				}
				row.Children(func() {
					// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(pr.text).Style(s.FontSize(13), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
					if i < 9 {
						// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(strconv.Itoa(i+1)).Style(s.FontSize(11), s.TextColor(sub), s.FontFeatures("tnum"), s.Margin(0, 0, 0, 8), s.NoShrink(true))
					}
				})
				// TODO(mygo 1.0): this handler changes a.rewind.step, a.rewind.seq, a.rewind.prompt, a.rewind.sel, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				row.OnClick(func() {
					defer a.touch()
					a.rewind.step, a.rewind.seq, a.rewind.prompt, a.rewind.sel = "actions", pr.seq, pr.text, 0
				})
			}
		})
	})
}

func (a *App) rewindActionRows() {
	p := a.p
	w := &a.rewind
	acts := a.rewindActions()
	if len(acts) == 0 {
		return
	}
	w.sel = min(w.sel, len(acts)-1)
	// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(w.prompt).Style(s.FontSize(12.5), s.TextColor(p.OnSurfaceVariant), s.Margin(2, 10, 4, 10), s.SingleLine(true), s.Ellipsis("…"))
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i, act := range acts {
		row := ui.ButtonBase().Key("rewind-act:"+act.action).Style(s.Direction(s.Horizontal), s.Height(34), s.Padding(0, 10), s.Radius(10), s.Align(s.Center), s.Justify(s.Start)).Label(act.label)
		m3Focus(row, p)
		fg, sub := p.OnSurface, p.OnSurfaceVariant
		if i == w.sel {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			row.Style(s.Background(p.SecondaryContainer))
			fg = p.OnSecondaryContainer
			if w.scrollSel {
				// TODO(mygo 1.0): .ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing
				row.ScrollIntoView(ui.ScrollIntoViewOptions{})
				w.scrollSel = false
			}
		} else {
			m3State(row, p, s.Color{}, false)
		}
		row.Children(func() {
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(act.label).Style(s.FontSize(13), s.TextColor(fg), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
			if i < 9 {
				// TODO(mygo 1.0): .TextColor(sub) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strconv.Itoa(i+1)).Style(s.FontSize(11), s.TextColor(sub), s.FontFeatures("tnum"), s.Margin(0, 0, 0, 8), s.NoShrink(true))
			}
		})
		row.OnClick(func() {
			defer a.touch()
			a.rewindDo(act.action)
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.rewindShell(w.seq) && len(acts) > 1 {
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RewindShell()).Style(s.FontSize(12), s.TextColor(p.OnSurfaceVariant), s.Margin(4, 10, 4, 10))
	}
}

// rewindKey moves in the menu. Other keys are held until it closes.
func (a *App) rewindKey(k ui.TextKey) bool {
	if !a.rewind.open || k.Mods != 0 {
		return false
	}
	n := a.rewindCount()
	switch k.Key {
	case ui.KeyUp:
		if n > 0 {
			a.rewind.sel = (a.rewind.sel + n - 1) % n
			a.rewind.scrollSel = true
		}
	case ui.KeyDown:
		if n > 0 {
			a.rewind.sel = (a.rewind.sel + 1) % n
			a.rewind.scrollSel = true
		}
	case ui.KeyEnter:
		a.rewindPick()
	case ui.KeyEscape:
		if a.rewind.step == "actions" && !a.rewind.bubble {
			a.rewind.step, a.rewind.sel = "prompts", 0
		} else {
			a.rewind = rewind{}
		}
	default:
		if k.Key >= ui.Key1 && k.Key <= ui.Key9 {
			if idx := int(k.Key - ui.Key1); idx < n {
				a.rewind.sel = idx
				a.rewindPick()
			}
		}
	}
	return true
}
