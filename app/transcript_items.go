package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

// item is a row of the transcript: an entry, a fold of steps that only
// looked around, or an approval.
type item struct {
	e    *client.Entry
	fold []*client.Entry
	ap   *proto.Approval
	live bool
	// A finished turn shows its work folded, then its last words, then
	// what it changed: work holds the steps, done the turn's index.
	work    []*client.Entry
	done    int
	turnSeq int64 // of the turn done is, for a key that survives older turns loading
	sum     bool
	older   bool // the row that loads what came before
}

func (it item) key() any {
	switch {
	case it.older:
		return "older"
	case it.ap != nil:
		return "ask:" + it.ap.ID
	case it.fold != nil:
		return "fold:" + it.fold[0].CallID
	case it.work != nil:
		return fmt.Sprintf("work:%d", it.work[0].Key)
	case it.sum:
		return fmt.Sprintf("sum:%d", it.turnSeq)
	}
	return it.e.Key
}

// browsing are the tools that only look around: runs of them fold into
// one line.
var browsing = map[string]bool{"read_file": true, "list_dir": true, "search": true, "git_status": true, "git_diff": true}

// items are the rows the transcript shows: a finished turn's steps fold
// into one line, runs of two or more finished browsing steps fold, and a
// step waiting on an approval shows only as the approval.
func (a *App) items() []item {
	es := a.C.Entries
	live := a.liveFrom()
	var asked map[*client.Entry]bool
	if len(a.C.Approvals) > 0 {
		asked = make(map[*client.Entry]bool, len(a.C.Approvals))
		for _, ap := range a.C.Approvals {
			for i := len(es) - 1; i >= 0; i-- {
				e := es[i]
				if e.Role == client.Tool && !e.Done && e.Text == ap.Tool && !asked[e] &&
					(len(e.Args) == 0 || compact(e.Args) == compact(ap.Args)) {
					asked[e] = true
					break
				}
			}
		}
	}
	out := a.itemsBuf[:0]
	for i := 0; i < len(es); {
		e := es[i]
		if t := e.Turn; e.Role == client.User && t >= 0 && t < len(a.C.Turns) && a.C.Turns[t].Done {
			j := i + 1
			for j < len(es) && es[j].Turn == t && es[j].Role != client.User {
				j++
			}
			out = append(out, item{e: e})
			out = a.finished(out, es[i+1:j], t)
			i = j
			continue
		}
		var it item
		var ok bool
		it, ok, i = a.row(es, i, live, asked)
		if ok {
			out = append(out, it)
		}
	}
	for i := range a.C.Approvals {
		out = append(out, item{ap: &a.C.Approvals[i]})
	}
	a.itemsBuf = out
	return out
}

// row is the row that starts at es[i], a fold of browsing steps or an
// entry, and the index after it.
func (a *App) row(es []*client.Entry, i, live int, asked map[*client.Entry]bool) (item, bool, int) {
	if asked[es[i]] {
		return item{}, false, i + 1
	}
	j := i
	for j < len(es) && browse(es[j]) {
		j++
	}
	if j-i >= 2 && a.settings().Detail != "all" {
		return item{fold: es[i:j], live: live >= 0 && i >= live}, true, j
	}
	return item{e: es[i], live: live >= 0 && i >= live}, true, i + 1
}

func browse(e *client.Entry) bool {
	return e.Role == client.Tool && e.Done && !e.Failed && browsing[e.Text]
}

// finished appends the rows of a finished turn after its prompt: the steps
// folded, the last thing it said, the notes after it, and its summary.
func (a *App) finished(out []item, body []*client.Entry, t int) []item {
	tail := len(body)
	for tail > 0 && body[tail-1].Role == client.Notice {
		tail--
	}
	last := -1
	if tail > 0 && body[tail-1].Role == client.Assistant {
		last = tail - 1
	}
	work := body[:tail]
	if last >= 0 {
		work = body[:last]
	}
	if a.settings().Detail == "" && slices.ContainsFunc(work, func(e *client.Entry) bool { return e.Role == client.Tool }) {
		out = append(out, item{work: work, done: t})
	} else {
		for i := 0; i < len(work); {
			var it item
			var ok bool
			it, ok, i = a.row(work, i, -1, nil)
			if ok {
				out = append(out, it)
			}
		}
	}
	if last >= 0 {
		out = append(out, item{e: body[last]})
	}
	for _, e := range body[tail:] {
		out = append(out, item{e: e})
	}
	return append(out, item{sum: true, done: t, turnSeq: a.C.Turns[t].Seq})
}

// fold is a run of browsing steps as one line, "浏览了 4 个文件，搜索 1
// 次", that opens to the steps.
func (a *App) fold(steps []*client.Entry) {
	p := a.p
	count := map[string]int{}
	for _, e := range steps {
		count[e.Text]++
	}
	var parts []string
	add := func(n int, say func(int) string) {
		if n > 0 {
			parts = append(parts, say(n))
		}
	}
	add(count["read_file"], locales.BrowsedFiles)
	add(count["list_dir"], locales.ListedDirs)
	add(count["search"], locales.SearchedTimes)
	add(count["git_status"]+count["git_diff"], locales.GitLooks)
	key := "fold:" + steps[0].CallID
	open := a.opened[key]
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.inWork && len(count) == 1 && count["read_file"] > 0 {
		// In a finished turn's work, reads are a step naming the files.
		var names []string
		for _, e := range steps {
			names = append(names, e.Detail)
		}
		row := ui.ButtonBase().Key(key).Style(s.Direction(s.Horizontal), s.Height(30), s.Padding(0, 8), s.Margin(0, -8), s.Gap(8), s.Radius(8), s.Align(s.Center)).Label(locales.Browse() + " " + strings.Join(names, " ")).Expanded(open)
		m3Focus(row, p)
		m3State(row, p, s.Transparent, false)
		// TODO(mygo 1.0): this handler changes open, a.opened[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			defer a.touch()
			a.transcriptList().HoldPlace()
			open = !open
			a.opened[key] = open
		})
		row.Children(func() {
			ui.Box().Style(s.Width(16), s.Align(s.Center), s.Justify(s.Center)).Children(func() { sym("file-search", 15, p.OnSurfaceVariant) })
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.Browse()).Style(s.FontSize(13), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true), s.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.Join(names, " ")).Style(s.Font("monospace"), s.FontSize(12.5), s.TextColor(p.OnSurface), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).PreserveSpaces()
			ui.Spacer()
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			row.Group()
			disclosureChevron(key, open, 10, p.OnSurfaceVariant, reveal(open))
		})
	} else {
		row := ui.ButtonBase().Key(key).Style(s.Direction(s.Horizontal), s.Height(30), s.Padding(0, 8), s.Margin(0, -8), s.Gap(7), s.Radius(8), s.Align(s.Center)).Label(locales.ExpandSteps()).Expanded(open)
		m3Focus(row, p)
		m3State(row, p, s.Transparent, false)
		row.OnClick(func() {
			defer a.touch()
			a.transcriptList().HoldPlace()
			open = !open
			a.opened[key] = open
		})
		row.Children(func() {
			disclosureChevron(key, open, 12, p.OnSurfaceVariant)
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.Join(parts, locales.ClauseSeparator())).Style(s.FontSize(13), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true))
			ui.Spacer()
		})
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if open {
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		ui.Column().Style(a.enter(ui.Animation{Duration: 120 * time.Millisecond, Ease: ui.EaseOut}, s.Opacity(0)), s.Margin(2, 0, 8, 0)).
			Children(func() {
				for _, e := range steps {
					ui.Column().Key(e.Key).Children(func() { a.card(e) })
				}
			})
	}
}
