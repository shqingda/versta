package app

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
)

// The Terminal tab holds the user's own shells, opened in the session's
// folder as Claude's app and Codex open theirs (⌃`), a tab each as in
// Terminal.app (⌘T, ⌘W). A session keeps its shells while the app runs.

// startTerminal starts the shells of new apps; the tests start none.
var startTerminal = terminal.New

// startShell starts the user's shell for a tab. A zsh reports its folder
// at each prompt, which names the tab (termTitle): it reads zshFolder
// first, then the user's own startup files as it always does.
func startShell(o terminal.Options) (*terminal.Terminal, error) {
	if len(o.Command) > 0 || filepath.Base(loginShell()) != "zsh" {
		return startTerminal(o)
	}
	dir, err := os.MkdirTemp("", "stratum-zsh-")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, ".zshenv"), []byte(zshFolder), 0o600)
	}
	if err != nil {
		// Without it the tab keeps the folder the shell started in.
		os.RemoveAll(dir)
		return startTerminal(o)
	}
	o.Env = append(slices.Clone(o.Env), "ZDOTDIR="+dir)
	if z, ok := os.LookupEnv("ZDOTDIR"); ok {
		o.Env = append(o.Env, "STRATUM_ZDOTDIR="+z)
	}
	exit := o.OnExit
	o.OnExit = func(code int) {
		os.RemoveAll(dir)
		if exit != nil {
			exit(code)
		}
	}
	t, err := startTerminal(o)
	if err != nil {
		os.RemoveAll(dir)
	}
	return t, err
}

// loginShell is the shell terminal.New starts without a Command.
func loginShell() string {
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	if runtime.GOOS == "darwin" {
		return "/bin/zsh"
	}
	return "/bin/sh"
}

// zshFolder puts ZDOTDIR back and reads the user's .zshenv, then has the
// shell report its folder (OSC 7) at each prompt, as macOS's own zshrc
// does for Terminal.app.
const zshFolder = `if (( ${+STRATUM_ZDOTDIR} )); then
  export ZDOTDIR=$STRATUM_ZDOTDIR
  unset STRATUM_ZDOTDIR
else
  unset ZDOTDIR
fi
[[ ! -r ${ZDOTDIR-$HOME}/.zshenv ]] || source -- "${ZDOTDIR-$HOME}/.zshenv"
[[ -o interactive ]] || return 0

_stratum_folder() {
  emulate -L zsh
  builtin printf '\e]7;file://%s%s\a' "$HOST" "${PWD//\%/%25}"
}
typeset -ga precmd_functions
precmd_functions+=(_stratum_folder)
`

// TODO(mygo 1.0): Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
type termTab struct {
	id     string
	seq    int // the order shells started in, which their process IDs keep
	t      *terminal.Terminal
	h      Handle
	cwd    string
	exited bool
}

// termSet is a session's shells.
type termSet struct {
	tabs   []*termTab
	active int
	err    string // why the last shell did not start
}

// TODO(mygo 1.0): Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
type termFind struct {
	on           bool
	query, asked string
	input        Handle
}

type termState struct {
	sets  map[string]*termSet // by session ID
	seq   int
	focus bool // give the active terminal the keyboard on the next frame
	// closing is the tab waiting on the terminate dialog, and job what
	// runs in it.
	closingSession, closing, job string
	find                         termFind
	// file keeps the tabs across a quit; kept are those it kept for the
	// sessions whose terminal has not shown since.
	file string
	kept map[string][]keptTab
}

// termSet is the session's shells, made on first asking.
func (a *App) termSet(sid string) *termSet {
	if a.term.sets == nil {
		a.term.sets = map[string]*termSet{}
	}
	s := a.term.sets[sid]
	if s == nil {
		s = &termSet{}
		a.term.sets[sid] = s
	}
	return s
}

// activeTerm is the shell the Terminal tab shows for the session, nil
// before one starts.
func (a *App) activeTerm() *termTab {
	if a.C.Current == nil {
		return nil
	}
	s := a.term.sets[a.C.Current.ID]
	if s == nil || len(s.tabs) == 0 {
		return nil
	}
	return s.tabs[min(s.active, len(s.tabs)-1)]
}

// termShown is whether the panel shows the Terminal tab.
func (a *App) termShown() bool {
	return a.rv.open && a.rv.tab == "term" && !a.settingsOpen && !a.automationsOpen
}

// termFocused is whether the keyboard is in the session's terminal, which
// then gets the keys a shell reads (esc, ⏎, ⇧⇥, ⌥↑, ⌥↓) before the
// window's shortcuts.
func (a *App) termFocused() bool {
	t := a.activeTerm()
	return t != nil && a.termShown() && t.h.Focused()
}

// termTheme is Kero's "paper" theme (theme = paper in Kero, the
// default), on the panel's own background so the shell shows no box.
func termTheme(p *Palette) *terminal.Theme {
	th := keroTheme(keroPaper, p.Dark)
	th.Background, th.CursorText = p.Surface, p.Surface
	return th
}

// tone and keroTheme are ported from Kero's theme.go
// (github.com/egoist/kero, MIT): the hue of a theme, how much of it its
// text takes, how vivid the programs' colors are, which lean to its hue,
// and the hue of its cursor and selection.
type tone struct{ hue, tint, vivid, accent float32 }

// keroPaper is Kero's "paper": ink on white paper, a blue cursor.
var keroPaper = tone{260, 0, 0.9, 262}

func keroTheme(t tone, dark bool) *terminal.Theme {
	tint := func(l, c float32) style.Color { return style.Oklch(l, c*t.tint, t.hue) }
	// Red, green, yellow, blue, magenta and cyan.
	hues := [6]float32{28, 145, 85, 255, 325, 195}
	ls := [6]float32{0.56, 0.56, 0.62, 0.54, 0.54, 0.56}
	cs := [6]float32{0.15, 0.13, 0.12, 0.13, 0.14, 0.09}
	bright := float32(0.05)
	th := &terminal.Theme{}
	var accent style.Color
	if dark {
		ls = [6]float32{0.70, 0.74, 0.80, 0.70, 0.72, 0.76}
		cs = [6]float32{0.14, 0.13, 0.12, 0.12, 0.13, 0.10}
		bright = 0.06
		th.Background, th.Foreground = tint(0.255, 0.02), tint(0.92, 0.015)
		th.Palette[0], th.Palette[7], th.Palette[8], th.Palette[15] = tint(0.36, 0.02), tint(0.82, 0.012), tint(0.5, 0.02), tint(0.96, 0.01)
		th.Selection = style.Oklch(0.38, 0.06, t.accent)
		accent = style.Oklch(0.74, 0.13, t.accent)
	} else {
		paper := 0.978 + 0.022*max(0, 1-t.tint/0.5)
		th.Background, th.Foreground = tint(paper, 0.012), tint(0.28, 0.03)
		th.Palette[0], th.Palette[7], th.Palette[8], th.Palette[15] = th.Foreground, tint(0.7, 0.02), tint(0.52, 0.02), tint(0.8, 0.015)
		th.Selection = style.Oklch(0.9, 0.045, t.accent)
		accent = style.Oklch(0.55, 0.13, t.accent)
	}
	for i := range 6 {
		// Toward the theme's hue, the less the farther it is, and more
		// vivid the nearer to it.
		d := float32(math.Remainder(float64(t.hue-hues[i]), 360))
		h := hues[i] + d*0.35*(1-abs32(d)/180)
		c := cs[i] * t.vivid * (1 + 0.45*max(0, 1-abs32(d)/60))
		th.Palette[1+i] = style.Oklch(ls[i], c, h)
		th.Palette[9+i] = style.Oklch(ls[i]+bright, c+0.01, h)
	}
	th.Cursor, th.CursorText, th.SelectionText = accent, th.Background, th.Foreground
	return th
}

func abs32(x float32) float32 {
	if x < 0 {
		return -x
	}
	return x
}

// addTerminal starts a shell in the session's folder and shows it.
func (a *App) addTerminal() {
	if cur := a.C.Current; cur != nil {
		a.addTerminalAt(cur.Cwd, nil)
	}
}

// addTerminalAt starts a shell in dir, under what an earlier one showed.
func (a *App) addTerminalAt(dir string, history []byte) {
	cur := a.C.Current
	if cur == nil || a.newTerm == nil {
		return
	}
	set := a.termSet(cur.ID)
	a.term.seq++
	id := fmt.Sprintf("t%d", a.term.seq)
	sid := cur.ID
	t, err := a.newTerm(terminal.Options{
		Dir:              dir,
		ShellIntegration: true,
		Theme:            termTheme(PaletteFor(false)),
		DarkTheme:        termTheme(PaletteFor(true)),
		Padding:          terminal.Padding{X: 14, Y: 8},
		// A blinking bar, as the user's Kero has it (cursor-style = bar).
		Cursor: terminal.CursorBar,
		OnExit: func(code int) {
			if a.update != nil {
				a.post(func() { a.termExited(sid, id, code) })
			}
		},
	})
	if err != nil {
		if len(set.tabs) > 0 {
			a.flash("alert-circle", locales.TerminalFailed())
			return
		}
		set.err = err.Error()
		return
	}
	if len(history) > 0 {
		t.Feed(history)
		t.Feed([]byte("\x1b[0m\r\n\x1b[2m" + locales.RestoredSession() + "\x1b[0m\r\n"))
	}
	set.err = ""
	set.tabs = append(set.tabs, &termTab{id: id, seq: a.term.seq, t: t, cwd: dir})
	a.selectTerminal(set, len(set.tabs)-1)
}

// selectTerminal shows the set's i-th shell and gives it the keyboard; a
// find goes on in it.
func (a *App) selectTerminal(set *termSet, i int) {
	if set.active != i && set.active < len(set.tabs) && a.term.find.on {
		set.tabs[set.active].t.EndSearch()
		a.term.find.asked = ""
	}
	set.active = i
	a.term.focus = true
}

// termExited marks a shell that ended; one that ended cleanly closes its
// tab, as Terminal.app does by default.
func (a *App) termExited(sid, id string, code int) {
	set := a.term.sets[sid]
	if set == nil {
		return
	}
	for _, tab := range set.tabs {
		if tab.id == id {
			tab.exited = true
			if code == 0 {
				a.dropTerminal(sid, id)
			}
			return
		}
	}
}

// dropTerminal hangs up a shell and closes its tab; the keyboard goes to
// the tab beside it, or to the composer after the last.
func (a *App) dropTerminal(sid, id string) {
	set := a.term.sets[sid]
	if set == nil {
		return
	}
	i := -1
	for j, tab := range set.tabs {
		if tab.id == id {
			i = j
		}
	}
	if i < 0 {
		return
	}
	tab := set.tabs[i]
	go tab.t.Close()
	if i == set.active && a.term.find.on {
		a.term.find = termFind{}
	}
	set.tabs = append(set.tabs[:i], set.tabs[i+1:]...)
	if i < set.active || set.active >= len(set.tabs) {
		set.active = max(set.active-1, 0)
	}
	if a.term.closing == id {
		a.term.closingSession, a.term.closing, a.term.job = "", "", ""
	}
	current := a.C.Current != nil && a.C.Current.ID == sid
	if len(set.tabs) == 0 {
		a.term.focus = false
		if current {
			a.pierre.focusComposerNext = true
		}
		return
	}
	if current {
		a.term.focus = true
	}
}

// askCloseTerminal closes a tab, first asking when a job runs in its
// shell, as Terminal.app asks before it ends running processes.
func (a *App) askCloseTerminal(sid string, tab *termTab) {
	if tab.exited || a.shellJob == nil {
		a.dropTerminal(sid, tab.id)
		return
	}
	id, job, live := tab.id, a.shellJob, a.liveTerminals()
	answer := func(name string, busy bool) {
		if !busy {
			a.dropTerminal(sid, id)
			return
		}
		a.term.closingSession, a.term.closing, a.term.job = sid, id, name
	}
	if a.update == nil {
		answer(job(live, id))
		return
	}
	// ps takes a moment: the window never waits on it.
	go func() {
		name, busy := job(live, id)
		a.post(func() { answer(name, busy) })
	}()
}

// liveTerminals are the tabs whose shells run, of every session, in the
// order the shells started.
func (a *App) liveTerminals() []string {
	var tabs []*termTab
	for _, set := range a.term.sets {
		for _, tab := range set.tabs {
			if !tab.exited {
				tabs = append(tabs, tab)
			}
		}
	}
	slices.SortFunc(tabs, func(x, y *termTab) int { return x.seq - y.seq })
	ids := make([]string, len(tabs))
	for i, tab := range tabs {
		ids[i] = tab.id
	}
	return ids
}

// closeActiveTerminal is ⌘W in a terminal.
func (a *App) closeActiveTerminal() {
	if tab := a.activeTerm(); tab != nil {
		a.askCloseTerminal(a.C.Current.ID, tab)
	}
}

// toggleTerminal is ⌃`: it shows the session's terminal, starting one if
// none runs, and hides the panel when the terminal shows already.
func (a *App) toggleTerminal() {
	if a.C.Current == nil {
		return
	}
	if a.termShown() {
		a.rv.open = false
		a.pierre.focusComposerNext = true
		return
	}
	a.showTerminal()
}

// showTerminal opens the Terminal tab with the keyboard in it.
func (a *App) showTerminal() {
	a.rv.open, a.rv.tab = true, "term"
	if a.C.Current == nil {
		return
	}
	if set := a.termSet(a.C.Current.ID); len(set.tabs) == 0 {
		set.err = ""
		if !a.reopenTerminals(a.C.Current.ID) {
			a.addTerminal()
		}
		return
	}
	a.term.focus = true
}

// openTerminalIn opens a new terminal tab in dir and shows the Terminal pane.
func (a *App) openTerminalIn(dir string) {
	a.rv.open, a.rv.tab = true, "term"
	if a.C.Current == nil {
		return
	}
	if dir == "" {
		dir = a.C.Current.Cwd
	}
	a.addTerminalAt(dir, nil)
}

// sweepTerminals hangs up the shells of sessions that are gone.
func (a *App) sweepTerminals() {
	if len(a.term.sets) == 0 || !a.C.CanAct() {
		return
	}
	for sid, set := range a.term.sets {
		found := false
		for _, s := range a.C.Sessions {
			if s.ID == sid {
				found = true
				break
			}
		}
		if found {
			continue
		}
		for _, tab := range set.tabs {
			go tab.t.Close()
		}
		delete(a.term.sets, sid)
	}
}

// termTitle names a tab with its shell's folder, as Ghostty does: the
// folder the shell reported, else the title its program set, else the
// folder it started in.
func termTitle(tab *termTab) string {
	home, _ := os.UserHomeDir()
	if tab.t != nil {
		if dir := tab.t.Dir(); dir != "" {
			return shortDir(dir, home)
		}
		if s := strings.TrimSpace(tab.t.Title()); s != "" {
			return s
		}
	}
	return shortDir(tab.cwd, home)
}

// shortDir is a folder as Ghostty's zsh integration titles a tab with it
// (%(4~|…/%3~|%~)): from ~ in the home folder, and of four names or more
// the last three after "…/".
func shortDir(dir, home string) string {
	if home != "" && home != "/" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		dir = "~" + dir[len(home):]
	}
	names := strings.Split(strings.TrimPrefix(dir, "/"), "/")
	if len(names) >= 4 {
		return "…/" + strings.Join(names[len(names)-3:], "/")
	}
	return dir
}

// terminalPane is the Terminal tab: the session's shells, a tab each.
func (a *App) terminalPane() {
	p := a.p
	cur := a.C.Current
	if cur == nil {
		a.reviewNote(locales.NoOpenSession())
		return
	}
	// A shell starts when the user opens the terminal (showTerminal), not
	// for each session passed through with the tab showing.
	set := a.termSet(cur.ID)
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Height(42), style.NoShrink(true), style.Padding(0, 8, 0, 10), style.Gap(4), style.Align(style.Center), style.Background(p.SurfaceContainerLow), style.BorderColor(p.OutlineVariant), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(2), style.Align(style.Center)).Children(func() {
			for i, tab := range set.tabs {
				a.termTabButton(cur.ID, set, i, tab)
			}
		})
		a.iconButtonSized("term-new", "plus", locales.NewTerminal(), 15).OnClick(func() {
			defer a.touch()
			a.addTerminal()
		})
	})
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case len(set.tabs) == 0 && set.err != "":
		emptyState(p, "terminal-2", locales.TerminalFailed(), set.err, func() {
			// TODO(mygo 1.0): this handler changes set.err, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			a.button("term-retry", locales.Retry(), "", true).OnClick(func() {
				defer a.touch()
				set.err = ""
				a.addTerminal()
			})
		})
	case len(set.tabs) == 0:
		emptyState(p, "terminal-2", locales.NoTerminal(), "", func() {
			a.button("term-open", locales.NewTerminal(), "⌘T", true).OnClick(func() {
				defer a.touch()
				a.addTerminal()
			})
		})
	default:
		tab := set.tabs[min(set.active, len(set.tabs)-1)]
		ui.Box().Key("term-body").Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			// TODO(mygo 1.0): c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For
			terminal.View(tab.t).Style(style.Width(style.Fill), style.Height(style.Fill)).Ref(&tab.h.el)
			a.termFindBar(tab)
		})
		if a.term.focus {
			a.term.focus = false
			tab.h.Focus()
		}
	}
	a.terminateDialog()
}

// termTabLabel disambiguates duplicate terminal tab titles with (2), (3), etc.
func termTabLabel(tabs []*termTab, idx int) string {
	base := termTitle(tabs[idx])
	occ := 0
	for j := 0; j < idx; j++ {
		if termTitle(tabs[j]) == base {
			occ++
		}
	}
	if occ == 0 {
		return base
	}
	return fmt.Sprintf("%s (%d)", base, occ+1)
}

func termTabTooltip(tab *termTab) string {
	if tab.t != nil {
		if dir := tab.t.Dir(); dir != "" {
			return dir
		}
	}
	return tab.cwd
}

// termTabButton is a shell's tab: its title, and on hover the close
// button on its right.
func (a *App) termTabButton(sid string, set *termSet, i int, tab *termTab) {
	p := a.p
	on := i == set.active
	name := termTabLabel(set.tabs, i)
	row := ui.Row().Key("term-tab:"+tab.id).Style(style.Height(28), style.Padding(0, 4), style.Gap(2), style.Radius(10), style.Align(style.Center), style.Shrink(1), style.MinWidth(76), style.MaxWidth(200))
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	row.Group()
	hover := false // shown by the row's hover, with no making
	fg, weight := p.OnSurfaceVariant, 500
	switch {
	case on:
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(p.SecondaryContainer))
		fg, weight = p.OnSecondaryContainer, 600
	default:
		row.Style(style.Hover(style.Background(p.Hover)))
	}
	if tab.exited {
		fg = p.OnSurfaceVariant
	}
	row.Children(func() {
		b := ui.ButtonBase().Key("term-sel:"+tab.id).Style(style.Direction(style.Horizontal), style.Grow(1), style.MinWidth(0), style.Height(28), style.Padding(0, 2, 0, 8), style.Align(style.Center)).Label(name).Tooltip(termTabTooltip(tab))
		m3Focus(b, p)
		b.Children(func() {
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(name).Style(style.FontSize(12.5), style.FontWeight(style.Weight(weight)), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
		})
		b.OnClick(func() {
			defer a.touch()
			a.selectTerminal(set, i)
		})
		x := ui.ButtonBase().Key("term-x:"+tab.id).Style(style.Width(22), style.Height(22), style.Radius(6), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Label(locales.CloseTerminal()).Tooltip(locales.CloseTerminal())
		m3Focus(x, p)
		m3State(x, p, style.Transparent, false)
		x.Style(reveal(on || hover))
		x.Children(func() { sym("x", 11, fg) })
		x.OnClick(func() {
			defer a.touch()
			a.askCloseTerminal(sid, tab)
		})
	})
}

// openTermFind is ⌘F in a terminal, which finds in its scrollback, as
// Ghostty's find does.
func (a *App) openTermFind() {
	a.term.find.on = true
	a.term.find.input.Focus()
}

func (a *App) closeTermFind() {
	if tab := a.activeTerm(); tab != nil {
		tab.t.EndSearch()
	}
	a.term.find = termFind{}
	a.term.focus = true
}

// termFindStep moves to the match above (older output, 1) or below (-1).
func (a *App) termFindStep(up int) {
	tab := a.activeTerm()
	if tab == nil || !a.term.find.on {
		return
	}
	if up > 0 {
		tab.t.SearchNext()
	} else {
		tab.t.SearchPrevious()
	}
}

// termFindBar floats at the top right of the terminal, as the find bar of
// the conversation floats over it.
func (a *App) termFindBar(tab *termTab) {
	f := &a.term.find
	if !f.on {
		return
	}
	if f.query != f.asked {
		f.asked = f.query
		tab.t.Search(f.query)
	}
	st := tab.t.SearchStatus()
	p := a.p
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	bar := ui.Row().Key("term-find").Style(a.enter(ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0), style.Y(-6), style.Scale(.98)), style.Position(style.Absolute), style.Top(10), style.Right(14), style.Width(310), style.Height(40), style.Padding(0, 6, 0, 14), style.Gap(6), style.Radius(20), style.Background(p.SurfaceContainerHigh), style.Align(style.Center))
	elevation2(bar, p)
	bar.Children(func() {
		sym("search", 14, p.OnSurfaceVariant)
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep f.query in a *ui.Signal and pass it
		// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		a.textInput(&f.query).Placeholder(locales.FindInTerminal()).
			OnTextKey(func(k ui.TextKey) bool {
				f.query = k.Text()
				switch {
				case k.Key == ui.KeyEnter && k.Mods == 0, k.Key == ui.KeyUp && k.Mods == 0:
					a.termFindStep(1)
				case k.Key == ui.KeyEnter && k.Mods == ui.Shift, k.Key == ui.KeyDown && k.Mods == 0:
					a.termFindStep(-1)
				default:
					return false
				}
				return true
			}).Ref(&f.input.el).Label(locales.FindInTerminal()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13.5), style.TextColor(p.OnSurface), style.Grow(1), style.MinWidth(0), style.SingleLine(true))

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(f.query) != "" {
			col := p.OnSurfaceVariant
			if st.Total == 0 && !st.Searching {
				col = p.Error
			}
			// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("%d/%d", st.Selected, st.Total).Style(style.FontSize(12.5), style.TextColor(col), style.SingleLine(true), style.NoShrink(true), style.FontFeatures("tnum"))
		}
		a.iconPill("term-find-up", "chevron-up", locales.FindPrevious()).Disabled(st.Total == 0).OnClick(func() {
			defer a.touch()
			a.termFindStep(1)
		})
		a.iconPill("term-find-down", "chevron-down", locales.FindNext()).Disabled(st.Total == 0).OnClick(func() {
			defer a.touch()
			a.termFindStep(-1)
		})
		a.iconPill("term-find-close", "x", locales.CloseFind()).OnClick(func() {
			defer a.touch()
			a.closeTermFind()
		})
	})
}

// terminateDialog asks before a tab whose shell runs a job closes.
func (a *App) terminateDialog() {
	if a.term.closing == "" {
		return
	}
	open := true
	p := a.p
	body := locales.TerminateBodyAny()
	if a.term.job != "" {
		body = locales.TerminateBody(a.term.job)
	}
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	openS := a.openSig(&open)
	ui.DialogBase(openS, func(backdrop, panel ui.Element) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		backdrop.Style(style.Background(p.Scrim))
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(400)).Style(style.Padding(24)).Style(style.Radius(28)).Style(style.Background(p.SurfaceContainerHigh)).Label(locales.TerminateTitle())
		elevation3(panel, p).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.TerminateTitle()).Style(style.FontSize(18), style.FontWeight(600), style.TextColor(p.OnSurface))
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(body).Style(style.FontSize(14), style.LineHeight(1.5), style.TextColor(p.OnSurfaceVariant), style.Margin(10, 0, 20, 0))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				a.button("terminate-cancel", locales.Cancel(), "esc", false).Ref(a.autoFocus()).OnClick(func() {
					defer a.touch()
					openS.Set(false)
				})
				a.dangerButton("terminate-ok", locales.Terminate(), "").OnClick(func() {
					defer a.touch()
					a.dropTerminal(a.term.closingSession, a.term.closing)
					openS.Set(false)
				})
			})
		})
	})
	if !open {
		a.term.closingSession, a.term.closing, a.term.job = "", "", ""
		a.term.focus = true
	}
}

// foregroundJob reports what runs in front in the shell of the tab id,
// from ps, as Terminal.app asks before it ends running processes. The
// app's shells are its children that lead a session on a terminal of
// their own; they started in the order of live, the live tabs, and their
// process IDs grow in that order. A job holds the shell's terminal when
// the terminal's foreground process group is not the shell's, as shells'
// background helpers (gitstatusd) do not. What ps cannot tell counts as
// busy.
func foregroundJob(live []string, id string) (name string, busy bool) {
	out, err := exec.Command("ps", "-A", "-ww", "-o", "pid=,ppid=,pgid=,tpgid=,tty=,command=").Output()
	if err != nil {
		return "", true
	}
	type proc struct {
		pid, ppid, pgid, tpgid int
		tty, cmd               string
	}
	var procs []proc
	for _, line := range bytes.Split(out, []byte{'\n'}) {
		f := strings.Fields(string(line))
		if len(f) < 6 {
			continue
		}
		var n [4]int
		ok := true
		for i := range n {
			if n[i], err = strconv.Atoi(f[i]); err != nil {
				ok = false
			}
		}
		if ok {
			procs = append(procs, proc{n[0], n[1], n[2], n[3], f[4], f[5]})
		}
	}
	self, own := os.Getpid(), ""
	for _, p := range procs {
		if p.pid == self {
			own = p.tty
		}
	}
	var shells []proc
	for _, p := range procs {
		if p.ppid == self && p.pid == p.pgid && p.tty != "??" && p.tty != own {
			shells = append(shells, p)
		}
	}
	slices.SortFunc(shells, func(x, y proc) int { return x.pid - y.pid })
	at := slices.Index(live, id)
	if at < 0 || len(shells) != len(live) {
		return "", true
	}
	sh := shells[at]
	if sh.tpgid <= 0 || sh.tpgid == sh.pgid {
		return "", false
	}
	for _, p := range procs {
		if p.pgid == sh.tpgid {
			return strings.TrimPrefix(filepath.Base(p.cmd), "-"), true
		}
	}
	return "", true
}
