package app

import (
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

const (
	reviewWidth   = 452
	maxDiffLines  = 2000 // lines a file's diff shows at most
	diffContext   = 3
	diffRowHeight = 20
)

// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// TODO(mygo 1.0): Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// review is the state of the review panel: what the session's turns
// changed in files, and taking a turn's changes back.
type review struct {
	open      bool
	tab       string // "", "term", "plan", or "files"
	fileQuery string
	// uncommitted shows what git has not got, in place of a turn: turn,
	// or the last one when 0.
	uncommitted bool
	// branch shows what the branch changed since its base, as turn -1.
	branch bool
	turn   int64
	wsRead int
	sel    string // client.DiffKey of the file shown
	asked  map[string]bool
	diffs  *lruCache[string, *fileDiff]
	// computing are the large diffs being worked out off the UI thread.
	computing map[string]bool
	// The diffs show one under another, as a List of items: jump is the
	// file to scroll to, settle the frames its landing takes, lastFirst
	// the row at the top last frame.
	list      ListState
	items     []diffItem
	jump      string
	settle    int
	lastFirst int
	folded    map[string]bool
	// remarks are the comments on lines waiting to go to the agent
	// together; writing is the line one is being written at.
	remarks     []remark
	writing     string
	remarkDraft string
	remarkInput Handle

	// tree & in-pane file preview (Files tab)
	maximized      bool
	treeHidden     bool
	treeCwd        string
	treeOpen       map[string]bool
	treeCache      map[string][]dirItem
	treeList       ListState
	previewPath    string
	previewRaw     bool
	previewLines   []string
	previewTok     [][]editor.Token
	previewErr     string
	previewLoading bool
	previewList    ListState
}

// syncReview asks for what the panel shows and the client lacks.
func (a *App) syncReview() {
	r := &a.rv
	if !a.C.CanAct() {
		return
	}
	if a.C.Workspace.BranchStale {
		a.quiet(a.C.ReadWorkspace())
	}
	ch := &a.C.Changes
	// The list is read while the panel is closed too: finished turns say
	// what they changed under them.
	if ch.Stale && !ch.Loading && (r.open || !a.C.Busy && slices.ContainsFunc(a.C.Turns, func(t client.Turn) bool { return t.Done })) {
		clear(r.asked)
		r.diffs.Clear()
		a.quiet(a.C.ListChanges())
		return
	}
	if !r.open {
		return
	}
	if ch.Loading {
		return
	}
	if r.wsRead != a.C.Workspace.Read {
		r.wsRead = a.C.Workspace.Read
		uncommittedPrefix := client.DiffKey(0, "")
		branchPrefix := client.DiffKey(-1, "")
		for _, prefix := range []string{uncommittedPrefix, branchPrefix} {
			maps.DeleteFunc(r.asked, func(k string, _ bool) bool { return strings.HasPrefix(k, prefix) })
		}
		liveUncommitted := make(map[string]bool, len(a.C.Workspace.Files))
		for _, f := range a.C.Workspace.Files {
			liveUncommitted[uncommittedPrefix+f.Path] = true
		}
		liveBranch := make(map[string]bool, len(a.C.Workspace.BaseFiles))
		for _, f := range a.C.Workspace.BaseFiles {
			liveBranch[branchPrefix+f.Path] = true
		}
		r.diffs.DeleteFunc(func(k string, _ *fileDiff) bool {
			if strings.HasPrefix(k, uncommittedPrefix) {
				return !liveUncommitted[k]
			}
			if strings.HasPrefix(k, branchPrefix) {
				return !liveBranch[k]
			}
			return false
		})
	}
	for _, t := range a.shownTurns() {
		for _, f := range t.Files {
			key := client.DiffKey(t.TurnSeq, f.Path)
			_, hasSrc := a.diffSource(key)
			if !r.asked[key] && !hasSrc {
				r.asked[key] = true
				switch t.TurnSeq {
				case 0:
					a.quiet(a.C.DiffUncommitted(f.Path))
				case -1:
					a.quiet(a.C.DiffBase(f.Path))
				default:
					a.quiet(a.C.DiffChange(t.TurnSeq, f.Path))
				}
			}
		}
	}
}

// shownTurns are what the panel lists: one turn, or the uncommitted
// files as turn 0.
func (a *App) shownTurns() []proto.ChangeTurn {
	if a.rv.branch {
		if len(a.C.Workspace.BaseFiles) == 0 {
			return nil
		}
		return []proto.ChangeTurn{{TurnSeq: -1, Files: a.C.Workspace.BaseFiles}}
	}
	if a.rv.uncommitted {
		if len(a.C.Workspace.Files) == 0 {
			return nil
		}
		return []proto.ChangeTurn{{Files: a.C.Workspace.Files}}
	}
	turns := a.C.Changes.Turns
	for _, t := range turns {
		if t.TurnSeq == a.rv.turn {
			return []proto.ChangeTurn{t}
		}
	}
	if len(turns) == 0 {
		return nil
	}
	return turns[len(turns)-1:]
}

// reviewToggle is the button in the bar that shows and hides the inspector.
func (a *App) reviewToggle() {
	p := a.p
	w := a.C.Workspace
	tip := locales.ShowChanges()
	if a.rv.open {
		tip = locales.HideChanges()
	}
	hasDiff := w.Dirty || w.Added > 0 || w.Removed > 0
	b := ui.ButtonBase().Key("review").Style(style.Direction(style.Horizontal), style.Height(32), style.Radius(10), style.Align(style.Center), style.Justify(style.Center)).
		Label(tip).Tooltip(tip + "  ⌘⌥I").Expanded(a.rv.open)
	if hasDiff {
		// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Padding(0, 10)).Style(style.Gap(5))
	} else {
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		b.Style(style.Width(32))
	}
	m3Focus(b, p)
	m3State(b, p, style.Transparent, a.rv.open)
	fg := p.OnSurfaceVariant
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if a.rv.open {
		fg = p.OnSecondaryContainer
	}
	hov := p.OnSurface
	if a.rv.open {
		hov = fg
	}
	b.Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if hasDiff {
			if w.Added > 0 {
				// TODO(mygo 1.0): .TextColor(p.Plus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("+%d", w.Added).Style(style.Font("monospace"), style.FontSize(12), style.FontWeight(600), style.TextColor(p.Plus), style.SingleLine(true))
			}
			if w.Removed > 0 {
				// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Textf("−%d", w.Removed).Style(style.Font("monospace"), style.FontSize(12), style.FontWeight(600), style.TextColor(p.Minus), style.SingleLine(true))
			}
		}
		symHover(b, "layout-sidebar-right", 18, fg, hov)
	})
	// TODO(mygo 1.0): this handler changes a.rv.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		defer a.touch()
		a.rv.open = !a.rv.open
	})
}

func (a *App) reviewPanel() {
	p := a.p
	turns := a.shownTurns()
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	panel := ui.Column().Style(style.Background(p.SurfaceContainerLow), style.Overflow(style.Clip))
	if a.rv.maximized {
		// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Grow(1)).Style(style.MinWidth(0))
	} else {
		// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(func() float32 { a.lay.Get(); return a.reviewWidth() })).Style(style.NoShrink(true))
	}
	panel.Children(func() {
		a.reviewTabs(fileCount(turns))
		switch a.rv.tab {
		case "term":
			a.terminalPane()
			return
		case "plan":
			a.planPane()
			return
		case "files":
			a.filesPane()
			return
		case "preview":
			a.browserPane()
			return
		}
		const scopeBarH = 44
		renderScopeBar := func(row ui.Element) {
			// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
			row.Style(style.Height(scopeBarH)).Style(style.Align(style.Center)).Children(func() {
				a.scope()
				ui.Spacer()
				if a.pierre.wv != nil {
					split := a.pierre.diffStyle == "split"
					label := "Unified"
					if split {
						label = "Split"
					}
					b := ui.ButtonBase().Key("rv-diff-style").Style(style.Direction(style.Horizontal), style.Height(26), style.Padding(0, 10), style.Radius(8), style.Align(style.Center)).
						Label(label)
					m3Focus(b, p)
					m3State(b, p, p.SurfaceContainerHigh, false)
					b.Children(func() {
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(label).Style(style.FontSize(11.5), style.FontWeight(500), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
					})
					// TODO(mygo 1.0): this handler changes a.pierre.diffStyle, a.pierre.lastDiffsSig, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					b.OnClick(func() {
						defer a.touch()
						if split {
							a.pierre.diffStyle = "unified"
						} else {
							a.pierre.diffStyle = "split"
						}
						a.pierre.lastDiffsSig = ""
					})
				} else if fileCount(turns) > 1 {
					a.foldAll(turns)
				}
				add, del := a.totals(turns)
				ui.Row().Style(style.Gap(6), style.Margin(0, 14, 0, 6)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.Plus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("+%d", add).Style(style.Font("monospace"), style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.Plus))
					// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("−%d", del).Style(style.Font("monospace"), style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.Minus))
				})
			})
		}
		renderChangesBody := func() {
			ch := a.C.Changes
			switch {
			case a.C.Current == nil:
				a.reviewNote(locales.NoOpenSession())
			case (a.rv.uncommitted || a.rv.branch) && a.C.Workspace.Branch == "":
				a.reviewNote(locales.NotGitRepo())
			case a.rv.uncommitted && len(turns) == 0:
				a.reviewNote(locales.NoUncommitted())
			case a.rv.branch && a.C.Workspace.Base == "":
				a.reviewNote(locales.NoBranchBase())
			case a.rv.branch && len(turns) == 0:
				a.reviewNote(locales.NoBranchChanges(a.C.Workspace.Base))
			case a.rv.uncommitted || a.rv.branch:
				if a.pierre.wv != nil {
					a.syncPierre("diffs", turns)
					ui.WebView(a.pierre.wv).Style(style.Grow(1))
				} else {
					a.reviewFiles(turns)
					a.reviewDiff(turns)
				}
			case ch.Err != "" && len(ch.Turns) == 0:
				a.reviewNote(locales.ChangesLoadFailed(ch.Err))
			case len(ch.Turns) == 0 && (ch.Loading || ch.Stale):
				a.reviewNote(locales.Reading())
			case len(ch.Turns) == 0:
				a.reviewNote(locales.NoChangesYet())
			default:
				if a.pierre.wv != nil {
					a.syncPierre("diffs", turns)
					ui.WebView(a.pierre.wv).Style(style.Grow(1))
				} else {
					a.reviewFiles(turns)
					a.reviewDiff(turns)
				}
			}
		}
		ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
			renderScopeBar(ui.Row().Style(style.NoShrink(true)))
			ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
				renderChangesBody()
			})
		})
		if a.C.Current != nil {
			a.remarksBar()
			a.reviewFoot(turns)
		}
	})
}

func (a *App) reviewNote(s string) {
	ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(a.p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(s).Style(style.FontSize(13.5), style.TextColor(a.p.OnSurfaceVariant))
	})
}

// scope renders an M3 Segmented Button between last turn, uncommitted, and branch changes.
func (a *App) scope() {
	p := a.p
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Margin(0, 12), style.Padding(2), style.Radius(14), style.Background(p.SurfaceContainerHigh), style.Gap(2)).Children(func() {
		base := locales.AgainstBranch()
		if b := a.C.Workspace.Base; b != "" {
			base = locales.AgainstBase(b)
		}
		opts := []struct {
			label               string
			uncommitted, branch bool
		}{{locales.LastTurn(), false, false}, {locales.Uncommitted(), true, false}, {base, false, true}}
		for _, s := range opts {
			on := a.rv.uncommitted == s.uncommitted && a.rv.branch == s.branch
			b := ui.ButtonBase().Key(fmt.Sprintf("scope:%v:%v", s.uncommitted, s.branch)).Style(style.Direction(style.Horizontal), style.Height(26), style.Padding(0, 10), style.Gap(4), style.Radius(12), style.Align(style.Center), style.Justify(style.Center)).Label(s.label).Checked(on)
			m3Focus(b, p)
			if on {
				selBg := p.Surface
				if p.Dark {
					selBg = p.SurfaceContainerHighest
				}
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				b.Style(style.Background(selBg))
			} else {
				m3State(b, p, style.Transparent, false)
			}
			col, weight := p.OnSurfaceVariant, 500
			if on {
				col, weight = p.OnSurface, 600
			}
			b.Children(func() {
				if on {
					sym("check", 12, col)
				}
				// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.label).Style(style.FontSize(12), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.SingleLine(true))
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if a.clicked(b) && !on {
				a.rv.uncommitted, a.rv.branch, a.rv.sel, a.rv.turn = s.uncommitted, s.branch, "", 0
				if s.uncommitted || s.branch {
					a.C.Workspace.BranchStale = true
				}
			}
		}
	})
}

func fileCount(turns []proto.ChangeTurn) int {
	n := 0
	for _, t := range turns {
		n += len(t.Files)
	}
	return n
}

func (a *App) totals(turns []proto.ChangeTurn) (add, del int) {
	for _, t := range turns {
		for _, f := range t.Files {
			add, del = add+f.Added, del+f.Removed
		}
	}
	return
}

// turnLabel names a turn by the prompt that started it.
func (a *App) turnLabel(seq int64) string {
	for _, e := range a.C.Entries {
		if e.Role == client.User && e.Seq > seq {
			return e.Text
		}
	}
	return locales.ThisTurn()
}

func (a *App) reviewFiles(turns []proto.ChangeTurn) {
	if a.rv.sel == "" || !slices.ContainsFunc(turns, func(t proto.ChangeTurn) bool {
		return slices.ContainsFunc(t.Files, func(f proto.ChangeFile) bool { return client.DiffKey(t.TurnSeq, f.Path) == a.rv.sel })
	}) {
		a.rv.sel = client.DiffKey(turns[0].TurnSeq, turns[0].Files[0].Path)
	}
	a.scrollView().Style(style.NoShrink(true), style.MaxHeight(240)).Children(func() {
		ui.Column().Style(style.Padding(6, 8)).Children(func() {
			for _, t := range turns {
				for _, f := range t.Files {
					a.fileRow(t.TurnSeq, f)
				}
			}
		})
	})
}

func (a *App) fileRow(turn int64, f proto.ChangeFile) {
	p := a.p
	key := client.DiffKey(turn, f.Path)
	on := a.rv.sel == key
	row := ui.ButtonBase().Key("file:"+key).Style(style.Direction(style.Horizontal), style.Height(30), style.Padding(0, 10), style.Gap(8), style.Radius(10), style.Align(style.Center)).Label(f.Path)
	m3Focus(row, p)
	rowBg := style.Transparent
	if on {
		rowBg = p.SurfaceContainerHigh
	}
	m3State(row, p, rowBg, false)
	// TODO(mygo 1.0): this handler changes a.rv.sel, a.rv.jump, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		defer a.touch()
		a.rv.sel, a.rv.jump = key, key
	})
	gone := false
	status, col := "M", p.OnSurfaceVariant
	if d := a.fileDiff(key); d != nil {
		switch d.status {
		case 'A':
			status, col = "A", p.Plus
		case 'D':
			status, col = "D", p.Minus
			gone = true
		}
	}
	row.ContextMenu(a.menuBuild(func(m *ui.Menu) { a.fileContextMenu(m, f.Path, gone) }))
	reverted := a.C.Changes.FileReverted(turn, f.Path)
	row.Children(func() {
		// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(status).Style(style.FontSize(11.5), style.FontWeight(600), style.TextColor(col), style.Width(14), style.TextAlign(style.Center), style.NoShrink(true))
		dir, base := a.splitPath(f.Path)
		ui.Row().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if dir != "" {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(dir).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).TruncateMiddle()
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			name := ui.Text(base).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true), style.NoShrink(true))
			if reverted {
				// TODO(mygo 1.0): .Strikethrough is an attribute now: put s.Strikethrough(true) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): .TextColor is an attribute now: put s.TextColor(…) in the element's Style, given a signal or a function of the state
				name.Style(style.TextColor(p.OnSurfaceVariant)).Style(style.Strikethrough(true))
			}
		})
		ui.Row().Style(style.Gap(6), style.NoShrink(true)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.Plus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(nonzero(f.Added)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("+%d", f.Added).Style(style.Font("monospace"), style.FontSize(12), style.TextColor(p.Plus), style.Opacity(nonzero(f.Added)))
			// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Opacity(nonzero(f.Removed)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("−%d", f.Removed).Style(style.Font("monospace"), style.FontSize(12), style.TextColor(p.Minus), style.Opacity(nonzero(f.Removed)))
		})
	})
}

func nonzero(n int) float32 {
	if n == 0 {
		return 0
	}
	return 1
}

// splitPath shows a path relative to the workspace: its directory, with
// the trailing slash, and its name.
func (a *App) splitPath(path string) (dir, base string) {
	if cur := a.C.Current; cur != nil {
		if rel, err := filepath.Rel(cur.Cwd, path); err == nil && !strings.HasPrefix(rel, "..") {
			path = rel
		}
	}
	dir, base = filepath.Split(path)
	return dir, base
}

// diffItem is one row of the diffs pane: a file's head, a note, a hunk's
// head or a line. The pane is a List of them, so that only the rows in
// view are built, however long the diffs.
type diffItem struct {
	kind byte // 'f' file head, 'n' note, 'h' hunk head, 'l' line
	key  string
	turn int64
	file proto.ChangeFile
	d    *fileDiff
	hunk int
	e    edit
	note string
}

// diffItemID is a row's identity, for the List to keep its place by.
type diffItemID struct {
	key  string
	kind byte
	hunk int
	a, b int
}

func (it *diffItem) id() diffItemID {
	return diffItemID{it.key, it.kind, it.hunk, it.e.a, it.e.b}
}

// diffItems lays the files' diffs out as rows, at most maxDiffLines
// lines in all.
func (a *App) diffItems(turns []proto.ChangeTurn) []diffItem {
	items := a.rv.items[:0]
	shown := 0
	for _, t := range turns {
		for _, f := range t.Files {
			key := client.DiffKey(t.TurnSeq, f.Path)
			items = append(items, diffItem{kind: 'f', key: key, turn: t.TurnSeq, file: f})
			if a.rv.folded[key] {
				continue
			}
			note := func(s string, n int) {
				items = append(items, diffItem{kind: 'n', key: key, note: s, hunk: n})
			}
			d := a.fileDiff(key)
			switch {
			case d == nil:
				// TODO(mygo 1.0): note reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
				note(locales.Reading(), -1)
				continue
			case len(d.hunks) == 0:
				// TODO(mygo 1.0): note reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
				note(locales.NoContentChange(), -1)
				continue
			case shown >= maxDiffLines:
				// TODO(mygo 1.0): note reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
				note(locales.TooManyChanges(), -1)
				continue
			}
			if d.gaveUp {
				// TODO(mygo 1.0): note reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
				note(locales.TooManyChangesWhole(), -2)
			}
			for i, h := range d.hunks {
				if shown >= maxDiffLines {
					// TODO(mygo 1.0): note reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type
					note(locales.MoreHunks(len(d.hunks)-i), i)
					break
				}
				items = append(items, diffItem{kind: 'h', key: key, turn: t.TurnSeq, file: f, d: d, hunk: i})
				for _, e := range h.edits {
					if shown >= maxDiffLines {
						break
					}
					items = append(items, diffItem{kind: 'l', key: key, turn: t.TurnSeq, file: f, d: d, hunk: i, e: e})
					shown++
				}
			}
		}
	}
	a.rv.items = items
	return items
}

// reviewDiff shows the files' diffs one under another; picking a file
// scrolls to it, and scrolling picks the file at the top.
func (a *App) reviewDiff(turns []proto.ChangeTurn) {
	if a.rv.folded == nil {
		a.rv.folded = map[string]bool{}
	}
	items := a.diffItems(turns)
	st := &a.rv.list
	st.Key = func(i int) any { return a.rv.items[i].id() }
	first, _ := st.Visible()
	switch {
	case a.rv.jump != "":
		for i := range items {
			if items[i].kind == 'f' && items[i].key == a.rv.jump {
				st.ScrollTo(i, style.Start)
				break
			}
		}
		a.rv.jump, a.rv.settle = "", 2
	case a.rv.settle > 0:
		// The jump lands as the next frames are laid out.
		a.rv.settle--
		a.rv.lastFirst = first
	case first != a.rv.lastFirst && first >= 0 && first < len(items):
		a.rv.lastFirst = first
		a.rv.sel = items[first].key
	}
	a.list(st, len(items), func(i int) { a.diffItemView(&a.rv.items[i]) }).Style(style.Grow(1), style.MinHeight(0))
}

// diffItemView shows one row of the diffs pane.
func (a *App) diffItemView(it *diffItem) {
	p := a.p
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch it.kind {
	case 'f':
		a.fileHead(it.key, it.file)
	case 'n':
		pad := float32(6)
		if it.hunk >= 0 {
			pad = 8
		}
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(it.note).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.Padding(pad, 14))
	case 'h':
		h := it.d.hunks[it.hunk]
		ui.Row().Style(style.Height(30), style.Padding(0, 8, 0, 14), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(h.head()).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Grow(1), style.MinWidth(0))
			if it.turn > 0 && !a.C.Changes.FileReverted(it.turn, it.file.Path) {
				b := a.barButton("hunk", "arrow-back-up", locales.UndoHunk(), func() {}).Style(style.Height(24))
				b.Disabled(a.C.Busy).Tooltip(map[bool]string{true: locales.CantRestoreWhileRunning()}[a.C.Busy])
				b.OnClick(func() {
					defer a.touch()
					a.do(a.C.RevertHunk(it.turn, it.file.Path, h.oldStart, h.oldLen, h.newStart, h.newLen))
				})
			}
		})
	case 'l':
		a.diffRow(it.file.Path, it.d, it.e)
	}
}

// foldAll folds every file's diff, or opens them all when all are.
func (a *App) foldAll(turns []proto.ChangeTurn) {
	all := fileCount(turns) > 0
	for _, t := range turns {
		for _, f := range t.Files {
			all = all && a.rv.folded[client.DiffKey(t.TurnSeq, f.Path)]
		}
	}
	label, symbol := locales.CollapseAll(), "fold"
	if all {
		label, symbol = locales.ExpandAll(), "fold-down"
	}
	// TODO(mygo 1.0): this handler changes a.rv.folded, a.rv.folded[client.DiffKey(t.TurnSeq, f.Path)], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	a.iconPill("fold-all", symbol, label).OnClick(func() {
		defer a.touch()
		if a.rv.folded == nil {
			a.rv.folded = map[string]bool{}
		}
		for _, t := range turns {
			for _, f := range t.Files {
				a.rv.folded[client.DiffKey(t.TurnSeq, f.Path)] = !all
			}
		}
	})
}

// fileHead names a file over its diff: clicked, it folds the diff, and
// its name opens the file in the editor.
func (a *App) fileHead(key string, f proto.ChangeFile) {
	p := a.p
	folded := a.rv.folded[key]
	dir, base := a.splitPath(f.Path)
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	head := ui.ButtonBase().Key("head:"+key).Style(style.Direction(style.Horizontal), style.Height(34), style.Padding(0, 12, 0, 10), style.Gap(6), style.Align(style.Center), style.Background(p.SurfaceContainerHigh)).Label(dir + base).Expanded(!folded)
	m3Focus(head, p)
	m3State(head, p, p.SurfaceContainerHigh, false)
	gone := false
	if d := a.fileDiff(key); d != nil && d.status == 'D' {
		gone = true
	}
	head.ContextMenu(a.menuBuild(func(m *ui.Menu) { a.fileContextMenu(m, f.Path, gone) }))
	head.Children(func() {
		sym(map[bool]string{true: "chevron-right", false: "chevron-down"}[folded], 14, p.OnSurfaceVariant)
		name := ui.ButtonBase().Key("name:"+key).Style(style.Direction(style.Horizontal), style.MinWidth(0), style.Shrink(1)).Label(locales.OpenInEditor()).Tooltip(locales.OpenInEditor()).Disabled(gone)
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		hover := false
		if !gone {
			name.Group()
		}
		name.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if dir != "" {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(dir).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Shrink(1), style.MinWidth(0)).TruncateMiddle()
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			t := ui.Text(base).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.OnSurface), style.SingleLine(true), style.NoShrink(true))
			if !gone {
				t.Style(style.GroupHover(style.Underline(true)))
			}
			if hover {
				// TODO(mygo 1.0): .Underline is an attribute now: put s.Underline(true) in the element's Style, given a signal or a function of the state
				t.Style(style.Underline(true))
			}
		})
		name.OnClick(func() {
			defer a.touch()
			edLabel, edApp := a.preferredEditor()
			if err := a.openIn(edApp, f.Path); err != nil {
				if edLabel == "" {
					edLabel = filepath.Base(f.Path)
				}
				a.flash("alert-circle", locales.CouldntOpen(edLabel, shortOpenErr(err)))
			}
		})
		ui.Spacer()
		// TODO(mygo 1.0): .TextColor(p.Plus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(nonzero(f.Added)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("+%d", f.Added).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.Plus), style.Opacity(nonzero(f.Added)))
		// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Opacity(nonzero(f.Removed)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Opacity(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Textf("−%d", f.Removed).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.Minus), style.Opacity(nonzero(f.Removed)))
	})
	// TODO(mygo 1.0): this handler changes a.rv.folded[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	head.OnClick(func() {
		defer a.touch()
		a.rv.folded[key] = !folded
	})
}

func (a *App) fileContextMenu(m *ui.Menu, path string, gone bool) {
	c := ui.Current()
	openItem := m.Item(locales.OpenInEditor())
	if gone {
		openItem.Disabled(true)
	}
	openItem.OnClick(func() {
		defer a.touch()
		if !gone {
			edLabel, edApp := a.preferredEditor()
			if err := a.openIn(edApp, path); err != nil {
				if edLabel == "" {
					edLabel = filepath.Base(path)
				}
				a.flash("alert-circle", locales.CouldntOpen(edLabel, shortOpenErr(err)))
			}
		}
	})
	m.Item(locales.RevealInFinder()).OnClick(func() {
		defer a.touch()
		_ = exec.Command("open", "-R", path).Start()
	})
	m.Item(locales.CopyPath()).OnClick(func() {
		defer a.touch()
		dir, base := a.splitPath(path)
		c.WriteClipboard(dir + base)
	})
}

// diffRow is one line: old and new line numbers, the sign and the text.
func (a *App) diffRow(path string, d *fileDiff, e edit) {
	p := a.p
	var bg, signCol style.Color
	text, sign := "", ""
	var toks []editor.Token
	isNew := true
	idx := e.b
	bgAlpha := float32(.20)
	if p.Dark {
		bgAlpha = .14
	}
	switch e.op {
	case '+':
		bg, signCol, sign, text = p.PlusContainer.Alpha(bgAlpha), p.Plus, "+", d.new[e.b]
		if d.newTok != nil {
			toks = d.newTok[e.b]
		}
	case '-':
		isNew, idx = false, e.a
		bg, signCol, sign, text = p.MinusContainer.Alpha(bgAlpha), p.Minus, "−", d.old[e.a]
		if d.oldTok != nil {
			toks = d.oldTok[e.a]
		}
	default:
		text = d.new[e.b]
		if d.newTok != nil {
			toks = d.newTok[e.b]
		}
	}
	num := func(i int) string {
		if i < 0 {
			return ""
		}
		return strconv.Itoa(i + 1)
	}
	type diffLineKey struct{ a, b int }
	at := lineRemark(path, d, e)
	row := ui.Row().Key(diffLineKey{e.a, e.b}).Style(style.Height(diffRowHeight), style.Align(style.Center))
	if e.op != ' ' {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(bg))
	}
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	row.Group()
	row.Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, n := range [2]string{num(e.a), num(e.b)} {
			if i == 1 {
				// The number, and over it the button to remark the line,
				// shown by the row's hover: the window is not made again.
				writing := a.rv.writing != "" && a.rv.writing == at.at()
				gutter := ui.Box().Style(style.Width(38), style.Height(diffRowHeight), style.NoShrink(true))
				gutter.Children(func() {
					ui.Text(n).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant.Alpha(.65)), style.Width(38), style.TextAlign(style.End), style.Padding(0, 4, 0, 0), style.SingleLine(true), style.GroupHover(style.Opacity(0)))
					b := ui.ButtonBase().Key("remark").Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(38), style.Height(diffRowHeight), style.Align(style.Center), style.Justify(style.Center), reveal(writing)).Label(locales.AddRemark()).Tooltip(locales.AddRemark())
					b.Children(func() {
						// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(18), style.Height(18), style.Radius(6), style.Background(p.Primary), style.Align(style.Center), style.Justify(style.Center)).Children(func() { sym("plus", 12, p.OnPrimary) })
					})
					b.OnClick(func() {
						defer a.touch()
						a.writeRemark(at)
					})
				})
				continue
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant.Alpha(.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(n).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant.Alpha(.65)), style.Width(38), style.TextAlign(style.End), style.Padding(0, 4, 0, 0), style.NoShrink(true), style.SingleLine(true))
		}
		// TODO(mygo 1.0): .TextColor(signCol) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(sign).Style(style.Font("monospace"), style.FontSize(12.5), style.TextColor(signCol), style.Width(16), style.TextAlign(style.Center), style.NoShrink(true))
		ui.Spans(a.cachedDiffSpans(d, isNew, idx, text, toks)).Style(style.SingleLine(true), style.Padding(0, 6), style.Grow(1), style.MinWidth(0)).PreserveSpaces().
			Selectable()
	})
	if len(a.rv.remarks) > 0 || a.rv.writing != "" {
		a.remarksAt(at)
	}
}

func (a *App) reviewFoot(turns []proto.ChangeTurn) {
	p := a.p
	var turn int64
	for _, t := range turns {
		for _, f := range t.Files {
			if client.DiffKey(t.TurnSeq, f.Path) == a.rv.sel {
				turn = t.TurnSeq
			}
		}
	}
	w := a.C.Workspace
	dirty := w.Dirty
	if turn <= 0 && !dirty && w.Ahead == 0 && w.PR == nil {
		return
	}
	reverted := a.C.Changes.Reverted[turn]
	ui.Row().Style(style.Height(barHeight), style.NoShrink(true), style.Padding(0, 12), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if dirty {
			a.commitField()
		} else {
			note := ""
			if turn > 0 {
				note = a.turnLabel(turn)
				if reverted {
					note = locales.Undone(note)
				}
			} else if w.Ahead > 0 {
				note = locales.AheadCommits(w.Ahead)
			} else if w.PR != nil {
				note = w.PR.Title
			}
			if note != "" {
				// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Height(30), style.Grow(1), style.MinWidth(0), style.Radius(10), style.Background(p.SurfaceContainerHigh), style.Padding(0, 10), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(note).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
				})
			} else {
				ui.Spacer()
			}
		}
		if turn > 0 {
			label := locales.UndoTurn()
			if reverted {
				label = locales.RedoTurn()
			}
			b := a.button("revert", label, "", !reverted && !dirty && w.Ahead == 0)
			b.Disabled(a.C.Busy)
			if a.C.Busy {
				b.Tooltip(locales.CantRestoreWhileRunning())
			}
			b.OnClick(func() {
				defer a.touch()
				a.do(a.C.Revert(turn, "", reverted))
			})
		}
		switch {
		case dirty:
			a.commitGo()
		case w.PR != nil:
			a.prButton()
		case w.Ahead > 0:
			pushBtn := a.button("push", locales.Push(), "", w.Branch == w.Base)
			pushBtn.Disabled(w.Pushing || a.C.Busy)
			pushBtn.OnClick(func() {
				defer a.touch()
				a.do(a.C.Push())
			})
			if w.Branch != "" && w.Branch != w.Base {
				prBtn := a.button("create-pr", locales.CreatePr(), "", true)
				prBtn.Disabled(w.Pushing || a.C.Busy)
				prBtn.OnClick(func() {
					defer a.touch()
					a.do(a.C.CreatePR(a.prTitle(), ""))
				})
			}
		}
	})
}
