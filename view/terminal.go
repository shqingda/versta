package view

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/host/terminal"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// terminalThemes are named in terminal.css. Those of both lists but the
// last three follow the app's light or dark; these are dark in either.
func terminalThemes() []GroupedOption {
	follow, dark := locales.ThemesFollow(), locales.ThemesDark()
	return []GroupedOption{
		{"versta", "Versta", follow}, {"system", locales.TerminalSystem(), follow}, {"contrast", locales.TerminalContrast(), follow},
		{"catppuccin", "Catppuccin", follow}, {"everforest", "Everforest", follow}, {"github", "GitHub", follow}, {"gruvbox", "Gruvbox", follow},
		{"one", "One", follow}, {"rosepine", "Rosé Pine", follow}, {"solarized", "Solarized", follow}, {"tokyonight", "Tokyo Night", follow},
		{"dracula", "Dracula", dark}, {"monokai", "Monokai", dark}, {"nord", "Nord", dark},
	}
}

// FontRow is a font family of the system. Name is what the user's language
// calls it; Fixed tells that its letters are all as wide.
type FontRow struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Fixed bool   `json:"fixed,omitempty"`
}

// UseFonts tells how to read the system's fonts. Call it before Serve.
func (s *Store) UseFonts(read func() []FontRow) { s.fonts = sync.OnceValue(read) }

// SystemFonts lists the fonts, the fixed-width ones first. They are read
// when first asked for.
func (v *Versta) SystemFonts() []FontRow {
	if v.s.fonts == nil {
		return []FontRow{{"Menlo", "Menlo", true}, {"Monaco", "Monaco", true}, {"Courier New", "Courier New", true}}
	}
	return v.s.fonts()
}

func terminalStyle(set *proto.Settings) proto.TerminalStyle {
	var style proto.TerminalStyle
	if set != nil {
		style = set.Terminal
	}
	if style.Size == 0 {
		style.Size = 13
	}
	style.Size = max(10, min(24, style.Size))
	// Any font: one that is not there falls back when drawn. The page
	// quotes it in a style.
	if style.Font == "" || len(style.Font) > 100 || strings.ContainsAny(style.Font, "\"\\\n;") {
		style.Font = "Menlo"
	}
	if style.LineHeight == 0 {
		style.LineHeight = 115
	}
	style.LineHeight = max(100, min(200, style.LineHeight))
	if style.Scrollback == 0 {
		style.Scrollback = 5000
	}
	style.Scrollback = max(1000, min(100000, style.Scrollback))
	if style.Cursor != "bar" && style.Cursor != "underline" {
		style.Cursor = "block"
	}
	if !slices.ContainsFunc(terminalThemes(), func(o GroupedOption) bool { return o.ID == style.Theme }) {
		style.Theme = "versta"
	}
	return style
}

type TerminalPane struct {
	Style   proto.TerminalStyle `json:"style"`
	History *RunHistory         `json:"history,omitempty"`
	Ready   bool                `json:"ready,omitempty"`
	Tabs    []Option            `json:"tabs"`
	Dir     string              `json:"dir"`
	Active  string              `json:"active"`
	Confirm string              `json:"confirm,omitempty"`
	Error   string              `json:"error,omitempty"`

	keys string // see savedPane.Keys
}

type TerminalOutput struct {
	Cols   int    `json:"cols"`
	Data   string `json:"data"`
	Offset int64  `json:"offset"`
	Exited bool   `json:"exited"`
	// More says output past Offset is already there: the view keeps a
	// replayed history out of sight until it has caught up.
	More bool `json:"more,omitempty"`
}

// savedPane keeps paths out of the WebView and remains compatible with
// earlier layout files, which only carried tabs and the active ID.
type savedPane struct {
	Tabs   []Option          `json:"tabs"`
	Active string            `json:"active"`
	Dirs   map[string]string `json:"dirs,omitempty"`
	// Keys begins the keys its shells were started with, where that is not
	// the session: its tabs were a folder's before, or another session's.
	Keys string `json:"keys,omitempty"`
}

// Shell is a terminal tab's shell: a local PTY, or in background mode one
// the background owns, which outlives the window.
type Shell interface {
	ReadSized(offset int64) (data string, next int64, exited bool, cols int, more bool)
	Write(text string) error
	Resize(cols, rows int) error
	Busy() bool
	Directory(ctx context.Context) string
	Close()
}

// ShellStarter starts, or finds again, the shell of the tab key ("session
// id#tab id") in dir.
type ShellStarter func(key, dir, shell string) (Shell, error)

func localShell(_, dir, shell string) (Shell, error) {
	sh, err := terminal.Start(dir, shell)
	if err != nil {
		return nil, err
	}
	return sh, nil
}

type closedTerm struct {
	session string
	cwd     string
	tab     Option
	shell   Shell
}

// terminals are those of every session. A terminal is the session's it was
// opened in: another one in the same folder starts without it.
type terminals struct {
	mu          sync.Mutex // shutdown runs outside the store loop
	saved       map[string]savedPane
	path, shell string
	next        int
	layouts     map[string]*TerminalPane // by session ID
	gone        map[string]bool          // sessions asked to be deleted; true when a new one takes its place
	live        sync.Map                 // tab ID -> Shell, also read outside the view loop
	parked      []closedTerm
	// starter starts the shells; detached says they belong to the
	// background and outlive the window.
	starter  ShellStarter
	detached bool
}

func (t *terminals) start(key, dir, shell string) (Shell, error) {
	if t.starter != nil {
		return t.starter(key, dir, shell)
	}
	return localShell(key, dir, shell)
}

// UseBackgroundShells makes terminal tabs use the background's shells,
// started by start, before InitTerminals.
func (s *Store) UseBackgroundShells(start ShellStarter) {
	s.terms.starter, s.terms.detached = start, true
}

// TerminalKeys are the keys of every tab in the saved layout, as given to a
// ShellStarter: the shells the window can show again.
func (s *Store) TerminalKeys() []string {
	t := &s.terms
	t.mu.Lock()
	defer t.mu.Unlock()
	var keys []string
	for id, p := range t.saved {
		for _, tab := range p.Tabs {
			keys = append(keys, or(p.Keys, id)+"#"+tab.ID)
		}
	}
	return keys
}

// InitTerminals runs before Serve. Restore the tab strip, never old input or
// output. Each shell starts lazily when its tab becomes visible.
func (s *Store) InitTerminals(path string) {
	t := &s.terms
	t.path = path
	t.shell = or(os.Getenv("SHELL"), "/bin/zsh")
	b, _ := os.ReadFile(path)
	var saved map[string]savedPane
	if json.Unmarshal(b, &saved) != nil {
		return
	}
	t.layouts = map[string]*TerminalPane{}
	t.saved = saved
	for dir, disk := range saved {
		p := TerminalPane{Tabs: slices.Clone(disk.Tabs), Active: disk.Active, keys: disk.Keys}
		if len(p.Tabs) == 0 || p.index(p.Active) < 0 {
			continue
		}
		t.layouts[dir] = &p
		for _, tab := range p.Tabs {
			n, _ := strconv.Atoi(tab.ID)
			t.next = max(n, t.next)
		}
	}
}

func (s *Store) CloseTerminals() {
	t := &s.terms
	t.mu.Lock()
	defer t.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	changed := false
	for project, pane := range t.saved {
		for _, tab := range pane.Tabs {
			if value, ok := t.live.Load(tab.ID); ok {
				if dir := value.(Shell).Directory(ctx); dir != "" {
					if pane.Dirs == nil {
						pane.Dirs = map[string]string{}
					}
					changed = true
					pane.Dirs[tab.ID] = dir
				}
			}
		}
		t.saved[project] = pane
	}
	if changed {
		_ = t.writeLayout()
	}
	// Background shells go on without the window; only the ones parked
	// for ⌘Z, which no tab will find again, end.
	t.live.Range(func(id, value any) bool {
		t.live.Delete(id)
		if !t.detached {
			value.(Shell).Close()
		}
		return true
	})
	for _, ct := range t.parked {
		if ct.shell != nil {
			ct.shell.Close()
		}
	}
	t.parked = nil
}

func (t *terminals) save() error {
	if t.path == "" {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	snapshot := map[string]savedPane{}
	for dir, p := range t.layouts {
		dirs := t.saved[dir].Dirs
		for id := range dirs {
			if p.index(id) < 0 {
				delete(dirs, id)
			}
		}
		snapshot[dir] = savedPane{Tabs: slices.Clone(p.Tabs), Active: p.Active, Dirs: dirs, Keys: p.keys}
	}
	t.saved = snapshot
	return t.writeLayout()
}

func (t *terminals) writeLayout() error {
	b, err := json.Marshal(t.saved)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(t.path), ".tabs-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), t.path)
}

func (p *TerminalPane) index(id string) int {
	return slices.IndexFunc(p.Tabs, func(x Option) bool { return x.ID == id })
}

// sweepTerminals gives the terminals saved by folder, as they once were, to
// the session last at work there, and ends those of deleted sessions.
func (s *Store) sweepTerminals() {
	t, c := &s.terms, s.c
	if c.Phase != client.Ready || c.Current == nil {
		return
	}
	give := func(from, to string) {
		p := t.layouts[from]
		p.keys = or(p.keys, from)
		delete(t.layouts, from)
		t.layouts[to] = p
		t.mu.Lock()
		if t.saved == nil {
			t.saved = map[string]savedPane{}
		}
		t.saved[to] = t.saved[from]
		t.mu.Unlock()
	}
	changed := false
	for dir := range maps.Clone(t.layouts) {
		if !filepath.IsAbs(dir) {
			continue
		}
		last := proto.Session{}
		for _, x := range c.Sessions {
			if x.Cwd == dir && !x.Empty && t.layouts[x.ID] == nil && (last.ID == "" || x.Updated.After(last.Updated)) {
				last = x
			}
		}
		if last.ID != "" {
			give(dir, last.ID)
		} else {
			delete(t.layouts, dir)
		}
		changed = true
	}
	for id, replaced := range t.gone {
		if slices.ContainsFunc(c.Sessions, func(x proto.Session) bool { return x.ID == id }) {
			continue
		}
		delete(t.gone, id)
		p, now := t.layouts[id], c.Current.ID
		if p == nil {
			continue
		}
		changed = true
		if replaced && now != id && t.layouts[now] == nil {
			give(id, now)
			if s.insp.root == id {
				s.insp.root = now
			}
			continue
		}
		delete(t.layouts, id)
		for _, tab := range p.Tabs {
			if sh, ok := t.live.LoadAndDelete(tab.ID); ok {
				sh.(Shell).Close()
			}
		}
	}
	if changed {
		_ = t.save() // tried again with the next change
	}
}

// sessionGone has the terminals of session id end once it is deleted, or go
// to the session that takes its place.
func (s *Store) sessionGone(id string, replaced bool) {
	if s.terms.gone == nil {
		s.terms.gone = map[string]bool{}
	}
	s.terms.gone[id] = replaced
}

func (s *Store) terminalPane() *TerminalPane {
	if s.c.Current == nil {
		return nil
	}
	p := s.terms.layouts[s.c.Current.ID]
	if p == nil {
		return &TerminalPane{Tabs: []Option{}}
	}
	snapshot := *p
	snapshot.Dir = tildePath(s.c.Current.Cwd)
	snapshot.Style = terminalStyle(s.c.Settings)
	if s.insp.history {
		snapshot.History = s.runHistory()
	}
	_, snapshot.Ready = s.terms.live.Load(p.Active)
	// Numbered as they stand, so that the only one left is the first.
	snapshot.Tabs = slices.Clone(p.Tabs)
	for i := range snapshot.Tabs {
		snapshot.Tabs[i].Name = filepath.Base(s.terms.shell) + " " + strconv.Itoa(i+1)
	}
	return &snapshot
}

func (v *Versta) TerminalAction(op, id string) error {
	return v.s.act(func() ([]proto.Command, error) { return nil, v.s.terminalAction(op, id) })
}

func (s *Store) terminalAction(op, id string) error {
	if s.c.Current == nil || s.c.Current.Cwd == "" {
		return errNoSession
	}
	session := s.c.Current.ID
	t := &s.terms
	if t.layouts == nil {
		t.layouts = map[string]*TerminalPane{}
	}
	p := t.layouts[session]
	if p == nil {
		if op != "open" && op != "new" {
			return errNoRequest
		}
		p = &TerminalPane{Tabs: []Option{}}
		t.layouts[session] = p
	}
	i := p.index(id)
	if op == "history" {
		s.insp.history = !s.insp.history
		return nil
	}
	if op == "select" || op == "new" {
		s.insp.history = false
	}
	if op == "new" {
		s.front(TabTerminal)
	}
	switch op {
	case "open", "new":
		if op == "new" || len(p.Tabs) == 0 {
			t.next++
			p.Active = strconv.Itoa(t.next)
			p.Tabs = append(p.Tabs, Option{ID: p.Active})
		}
	case "select":
		if i < 0 {
			return errNoRequest
		}
		p.Active = id
	case "close":
		if i < 0 {
			return errNoRequest
		}
		// A shell waiting at its prompt has nothing to lose; park it briefly
		// so ⌘Z can restore its exact working directory and scrollback.
		if value, ok := t.live.Load(id); ok && value.(Shell).Busy() {
			p.Confirm, p.Active = id, id // what is asked about shows
			s.insp.tab = TabTerminal
			return nil
		}
		return s.closeTerminal(session, p, i, true)
	case "cancel":
		p.Confirm = ""
		return nil
	case "confirm":
		if i < 0 || p.Confirm != id {
			return errNoRequest
		}
		return s.closeTerminal(session, p, i, false)
	default:
		return errNoRequest
	}
	return s.startTerminal(session, p)
}

// closeTerminal ends (or parks when idle) the i-th shell and shows the one
// of the panel beside it.
func (s *Store) closeTerminal(session string, p *TerminalPane, i int, park bool) error {
	t, tab := &s.terms, p.Tabs[i]
	id := tab.ID
	next := s.beside(TabTerminal + ":" + id)
	s.insp.closedTab(TabTerminal)
	closedDir := s.c.Current.Cwd
	var parkedShell Shell
	if value, ok := t.live.LoadAndDelete(id); ok {
		sh := value.(Shell)
		if d := sh.Directory(context.Background()); d != "" {
			closedDir = d
		}
		if park && !sh.Busy() {
			parkedShell = sh
		} else {
			sh.Close()
		}
	}
	t.mu.Lock()
	t.parked = append(t.parked, closedTerm{session: session, cwd: closedDir, tab: tab, shell: parkedShell})
	if len(t.parked) > 5 {
		old := t.parked[0]
		t.parked = t.parked[1:]
		if old.shell != nil {
			old.shell.Close()
		}
	}
	t.mu.Unlock()
	p.Tabs = slices.Delete(p.Tabs, i, i+1)
	p.Confirm = ""
	if len(p.Tabs) == 0 {
		delete(t.layouts, session)
	} else if p.Active == id {
		p.Active = p.Tabs[min(i, len(p.Tabs)-1)].ID
	}
	if err := t.save(); err != nil || next == "" {
		return err
	}
	_, err := s.selectTab(next)
	return err
}

// reopenClosedTerminal restores the last closed terminal tab of the current
// session, unparking the exact live shell and scrollback when available.
func (s *Store) reopenClosedTerminal() error {
	if s.c.Current == nil || s.c.Current.Cwd == "" {
		return nil
	}
	session := s.c.Current.ID
	t := &s.terms
	t.mu.Lock()
	idx := -1
	for i := len(t.parked) - 1; i >= 0; i-- {
		if t.parked[i].session == session {
			idx = i
			break
		}
	}
	if idx < 0 {
		t.mu.Unlock()
		return nil
	}
	ct := t.parked[idx]
	t.parked = slices.Delete(t.parked, idx, idx+1)
	t.mu.Unlock()

	if t.layouts == nil {
		t.layouts = map[string]*TerminalPane{}
	}
	p := t.layouts[session]
	if p == nil {
		p = &TerminalPane{Tabs: []Option{}}
		t.layouts[session] = p
	}
	s.insp.open = true
	s.front(TabTerminal)
	if ct.shell != nil {
		t.live.Store(ct.tab.ID, ct.shell)
		p.Tabs = append(p.Tabs, ct.tab)
		p.Active = ct.tab.ID
		return t.save()
	}
	t.next++
	newID := strconv.Itoa(t.next)
	p.Tabs = append(p.Tabs, Option{ID: newID, Name: ct.tab.Name})
	p.Active = newID
	if ct.cwd != "" {
		t.mu.Lock()
		if t.saved == nil {
			t.saved = map[string]savedPane{}
		}
		sp := t.saved[session]
		if sp.Dirs == nil {
			sp.Dirs = map[string]string{}
		}
		sp.Dirs[newID] = ct.cwd
		t.saved[session] = sp
		t.mu.Unlock()
	}
	return s.startTerminal(session, p)
}

// startTerminal gives the tab shown its shell, where it was last.
func (s *Store) startTerminal(session string, p *TerminalPane) error {
	t, dir := &s.terms, s.c.Current.Cwd
	p.Error = ""
	if _, ok := t.live.Load(p.Active); !ok {
		t.mu.Lock()
		cwd := t.saved[session].Dirs[p.Active]
		t.mu.Unlock()
		if cwd == "" || !filepath.IsAbs(cwd) {
			cwd = dir
		}
		key := or(p.keys, session) + "#" + p.Active
		sh, err := t.start(key, cwd, t.shell)
		if err != nil && cwd != dir {
			sh, err = t.start(key, dir, t.shell)
		}
		if err != nil {
			p.Error = err.Error()
			return err
		}
		t.live.Store(p.Active, sh)
	}
	return t.save()
}

// The byte stream bypasses snapshots and other windows. Never hold the
// store loop while waiting on a slow program.
func (v *Versta) TerminalRead(id string, offset int64) TerminalOutput {
	value, ok := v.s.terms.live.Load(id)
	if !ok {
		return TerminalOutput{Exited: true}
	}
	data, next, done, cols, more := value.(Shell).ReadSized(offset)
	return TerminalOutput{Cols: cols, Data: data, Offset: next, Exited: done, More: more}
}
func (v *Versta) TerminalInput(id, text string) error {
	if value, ok := v.s.terms.live.Load(id); ok {
		return value.(Shell).Write(text)
	}
	return errNoRequest
}
func (v *Versta) TerminalResize(id string, cols, rows int) error {
	if value, ok := v.s.terms.live.Load(id); ok {
		return value.(Shell).Resize(cols, rows)
	}
	return errNoRequest
}

type RunHistory struct {
	Runs []TerminalRun `json:"runs"`
	// CanRun is the session taking a command now.
	CanRun bool `json:"canRun"`
}

// TerminalRun is one command and what it printed.
type TerminalRun struct {
	ID          string  `json:"id"`
	Command     string  `json:"command"`
	CommandToks []Tok   `json:"commandToks,omitempty"`
	Output      string  `json:"output,omitempty"`
	OutputToks  [][]Tok `json:"outputToks,omitempty"`
	Running     bool    `json:"running,omitempty"`
	Failed      bool    `json:"failed,omitempty"`
	// Mine is a command the user typed, not the agent's.
	Mine bool `json:"mine,omitempty"`
}

func (s *Store) runHistory() *RunHistory {
	c := s.c
	p := &RunHistory{Runs: []TerminalRun{}, CanRun: c.Phase == client.Ready && !c.Busy}
	for _, e := range c.Entries {
		if e.Role != client.Tool || e.Text != "shell" {
			continue
		}
		out := tail(e.Output, 400)
		r := TerminalRun{
			ID:          "run" + strconv.Itoa(e.Key),
			Command:     e.Detail,
			CommandToks: highlightCommand(e.Detail),
			Output:      out,
			OutputToks:  highlightOutput(out),
			Running:     !e.Done,
			Failed:      e.Failed,
			Mine:        e.Typed,
		}
		p.Runs = append(p.Runs, r)
	}
	return p
}

// tail keeps the last n lines of s.
func tail(s string, n int) string {
	s = strings.TrimRight(s, "\n")
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return locales.LinesAbove(len(lines)-n) + "\n" + strings.Join(lines[len(lines)-n:], "\n")
}

func dirOverlaps(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	sep := string(filepath.Separator)
	a = strings.TrimSuffix(a, sep) + sep
	b = strings.TrimSuffix(b, sep) + sep
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

func matchesAnyDir(dir string, roots []string) bool {
	for _, r := range roots {
		if dirOverlaps(dir, r) {
			return true
		}
	}
	return false
}

// busyTerminalsIn counts live terminal tabs running a foreground command
// whose layout root or live working directory overlaps any of roots.
func (s *Store) busyTerminalsIn(roots []string) int {
	t := &s.terms
	count := 0
	for dir, p := range t.layouts {
		for _, tab := range p.Tabs {
			v, ok := t.live.Load(tab.ID)
			if !ok {
				continue
			}
			sh := v.(Shell)
			if !sh.Busy() {
				continue
			}
			tabDir := sh.Directory(context.Background())
			if tabDir == "" {
				tabDir = dir
			}
			if matchesAnyDir(dir, roots) || matchesAnyDir(tabDir, roots) {
				count++
			}
		}
	}
	return count
}
