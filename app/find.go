package app

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
)

// TODO(mygo 1.0): Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// find is ⌘F: the rows of the session that hold some words, one at a
// time.
type find struct {
	on         bool
	query      string
	input      Handle
	hits       []int // rows of the transcript, in order
	at         int   // the hit shown
	move       bool  // scroll to it next frame
	of         string
	idxSession string
	idx        map[int]findLower
}

type findLower struct {
	textLen, detailLen, outLen int
	text, detail, output       string
}

func (a *App) openFind() {
	a.find.on, a.find.move = true, true
	a.find.input.Focus()
}

func (a *App) closeFind() {
	a.find = find{}
}

// hit is the transcript row the find shows, -1 with none.
func (a *App) hit() int {
	f := &a.find
	if !f.on || len(f.hits) == 0 {
		return -1
	}
	return f.hits[f.at]
}

// findIn finds the query in the rows, and opens the folded work a hit is
// in so that it shows.
func (a *App) findIn(items []item) {
	f := &a.find
	q := strings.ToLower(strings.TrimSpace(f.query))
	key := a.sessionID() + "\x00" + q
	f.hits = f.hits[:0]
	if !f.on || q == "" {
		return
	}
	sid := a.sessionID()
	if f.idx == nil || f.idxSession != sid {
		f.idx = map[int]findLower{}
		f.idxSession = sid
	}
	lower := func(e *client.Entry) findLower {
		fl, ok := f.idx[e.Key]
		if ok && fl.textLen == len(e.Text) && fl.detailLen == len(e.Detail) && fl.outLen == len(e.Output) {
			return fl
		}
		fl = findLower{
			textLen:   len(e.Text),
			detailLen: len(e.Detail),
			outLen:    len(e.Output),
			text:      strings.ToLower(e.Text),
		}
		if e.Role == client.Tool {
			fl.detail = strings.ToLower(e.Detail)
			fl.output = strings.ToLower(e.Output)
		}
		f.idx[e.Key] = fl
		return fl
	}
	has := func(e *client.Entry) bool {
		if e == nil {
			return false
		}
		fl := lower(e)
		return strings.Contains(fl.text, q) ||
			e.Role == client.Tool && (strings.Contains(fl.detail, q) || strings.Contains(fl.output, q))
	}
	any := func(es []*client.Entry) bool {
		for _, e := range es {
			if has(e) {
				return true
			}
		}
		return false
	}
	for i, it := range items {
		if has(it.e) || any(it.work) || any(it.fold) {
			f.hits = append(f.hits, i)
		}
	}
	if key != f.of {
		f.of, f.at, f.move = key, 0, true
	}
	f.at = min(f.at, max(0, len(f.hits)-1))
	if i := a.hit(); i >= 0 && f.move {
		f.move = false
		switch it := items[i]; {
		case it.work != nil:
			a.opened[fmt.Sprintf("work:%d", it.work[0].Key)] = true
		case it.fold != nil:
			a.opened["fold:"+it.fold[0].CallID] = true
		}
		a.transcriptList().ScrollTo(i, style.Center)
	}
}

func (a *App) sessionID() string {
	if a.C.Current == nil {
		return ""
	}
	return a.C.Current.ID
}

// step moves to the next hit, or back.
func (a *App) findStep(by int) {
	f := &a.find
	if n := len(f.hits); n > 0 {
		f.at, f.move = (f.at+by+n)%n, true
	}
}

// findBar floats at the top right of the transcript.
func (a *App) findBar() {
	f := &a.find
	if !f.on {
		return
	}
	p := a.p
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	bar := ui.Row().Key("find-bar").Style(a.enter(animFast, style.Opacity(0), style.Y(-6), style.Scale(.98)), style.Position(style.Absolute), style.Top(sheetBar+6), style.Right(20), style.Width(320), style.Height(40), style.Padding(0, 6, 0, 14), style.Gap(6), style.Radius(20), style.Background(p.SurfaceContainerHigh), style.Align(style.Center))
	elevation2(bar, p)
	bar.Children(func() {
		sym("search", 15, p.OnSurfaceVariant)
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep f.query in a *ui.Signal and pass it
		// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		a.textInput(&f.query).Placeholder(locales.FindInSession()).
			OnTextKey(func(k ui.TextKey) bool {
				f.query = k.Text()
				switch {
				case k.Key == ui.KeyEnter && k.Mods == 0, k.Key == ui.KeyDown && k.Mods == 0:
					a.findStep(1)
				case k.Key == ui.KeyEnter && k.Mods == ui.Shift, k.Key == ui.KeyUp && k.Mods == 0:
					a.findStep(-1)
				default:
					return false
				}
				return true
			}).Label(locales.FindInSession()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13.5), style.TextColor(p.OnSurface), style.Grow(1), style.MinWidth(0), style.SingleLine(true)).Ref(a.autoFocus())

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(f.query) != "" {
			n := fmt.Sprintf("%d/%d", min(f.at+1, len(f.hits)), len(f.hits))
			col := p.OnSurfaceVariant
			if len(f.hits) == 0 {
				col = p.Minus
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(n).Style(style.FontSize(12.5), style.TextColor(col), style.SingleLine(true), style.NoShrink(true))
		}
		a.iconPill("find-up", "chevron-up", locales.FindPrevious()).Disabled(len(f.hits) == 0).OnClick(func() {
			defer a.touch()
			a.findStep(-1)
		})
		a.iconPill("find-down", "chevron-down", locales.FindNext()).Disabled(len(f.hits) == 0).OnClick(func() {
			defer a.touch()
			a.findStep(1)
		})
		a.iconPill("find-close", "x", locales.CloseFind()).OnClick(func() {
			defer a.touch()
			a.closeFind()
		})
	})
}

var (
	mdLink  = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	mdMarks = regexp.MustCompile("(\\*\\*|__|`)")
	mdHead  = regexp.MustCompile(`(?m)^(#{1,6}|>)\s?`)
	mdFence = regexp.MustCompile("(?m)^```.*\\n?")
)

// plain is a reply's markdown as the words it shows: no marks, links as
// their text, code without its fences.
func plain(md string) string {
	s := mdFence.ReplaceAllString(md, "")
	s = mdLink.ReplaceAllString(s, "$1")
	s = mdHead.ReplaceAllString(s, "")
	return strings.TrimSpace(mdMarks.ReplaceAllString(s, ""))
}
