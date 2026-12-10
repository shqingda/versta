// Package app is Stratum's window: a sidebar of sessions, the transcript of
// the one shown and the composer under it, drawn with mygo's native UI
// over a client.Client.
package app

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/kernel/rpc"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

// TODO(mygo 1.0): Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// App is the state of the window. Everything in it is touched on the UI
// thread only: frames from the kernel come in through update.
type App struct {
	C *client.Client

	out        chan []proto.Command
	desk       Desktop
	marks      map[string]string // the sessions' states desk last saw
	badge      int
	awake      bool
	p          *Palette
	now        func() time.Time
	err        string // the last command that could not be sent
	draft      string // what the composer holds
	recall     string // a sent message ↑ brings back, for the next frame
	toEnd      bool   // put the composer's caret at the end of its draft
	mention    mention
	slash      slash
	rewind     rewind
	escAt      time.Time   // the last Esc in an empty composer, for a second one
	slashRun   func(i int) // runs the / menu's item i, as last shown
	slashLen   int
	filesKey   string // the folder and @ query the files were asked for
	slashAsked string // the folder the / menu last read skills for
	find       find
	btwOpen    bool
	btwFocus   bool
	btwDraft   string
	btwInput   Handle
	editing    string // the approval whose command is being changed
	cmdDraft   string // the command as changed
	cmdInput   Handle

	renaming, renameIn string // the session being renamed, in "side" or "bar"
	renameDraft        string
	renameField        Handle
	renameFocus        bool
	deleting           string // the session asked about deleting
	undone             undo   // the archiving that can be undone
	toast              struct {
		icon, text string
		at         time.Time
		said       bool      // VoiceOver has been told
		timed      time.Time // the toast whose end is timed
	}
	announcedSession  string
	announcedApproval string
	announcedBusy     bool
	cardCache         *lruCache[string, parsedCard]
	keptUnread        string // marked unread while shown
	showArchived      bool
	drafts            drafts                // keeps each session's draft in the kernel
	lists             map[string]*ListState // per-session transcript scroll state
	md                markdown.Options
	opened            map[string]bool // tool calls whose output shows
	inWork            bool            // building a finished turn's folded work
	side              sideState
	listShown         *ListState            // the transcript's list in the last frame
	hero              hero                  // where the composer of an empty session stands
	apDiffs           map[string][]diffLine // the approvals' diffs, by ID
	sys               ui.Preferences        // the desktop's accessibility preferences, read each frame
	focusSession      string                // the session the composer last took the focus for
	overWas           bool                  // the palette, settings or automations showed last frame
	removing          []string              // the sessions of the project the user asked to remove, waiting on Remove
	removingName      string
	pal               palState
	search            searchState
	stats             map[string][2]int
	rv                review
	pierre            pierreState
	itemsBuf          []item
	sideGroups        sessionGroups
	openIn            func(app, dir string) error
	openURL           func(url string) error
	hasApp            func(appName string) bool
	// version is the app's, as packaged; checkUpdates asks the updater,
	// nil where there is none.
	version      string
	checkUpdates func()

	commitMsg   string
	commitInput Handle

	composerInput   Handle
	closeWindow     func()
	reconnect       func()
	keyRepeat       bool
	visibleSessions []string
	menu            menuState

	keyOpen, keyMenu bool
	keyProvider, key string

	settingsOpen, addingAccount, setModelMenu bool
	railExpanded                              bool
	settingsPage                              string // a settingsPages id
	navPage                                   string // "", "sessions", "automations", "mcp", "settings"
	sideSearchOpen                            bool
	sideQuery                                 string
	sideSearchInput                           Handle
	sideFilter                                string // "", "run", "wait", "archived"
	settingsQuery, keysQuery, seedDraft       string
	subMenu, lightMenu                        bool
	accountsSeen                              int
	mcpUI                                     mcpState
	previewUI                                 previewState
	term                                      termState
	webTabs                                   []*browser // the panel's browser's tabs, the first made when first used
	webActive, webSeq                         int        // the tab in front; the last tab's id
	webAgent                                  time.Time  // the agent's last action in the browser
	webFocus                                  bool       // the address field takes the focus next frame
	webClearing                               bool       // the dialog that clears the browser's data shows
	clearKinds                                WebData    // what that dialog clears
	webHistory                                []webVisit // the pages the browser showed, oldest first
	historyFile                               string     // where the history is kept between runs
	historyDirty                              bool       // the history changed since it was kept
	historyQuery                              string     // Settings' search of the history
	webSuggest                                int        // the address field's suggestion picked with ↓, or -1
	webSuggestOff                             string     // the address text the suggestions were put away at
	webPick                                   string     // the suggestion Return chose, opened next frame
	webDownloads                              []*webDownload
	nextDownload                              int
	downloadsOpen                             bool // the toolbar's Downloads shows its list
	dlPrefs                                   downloadPrefs
	askSavePath                               func(name, dir string) (string, error)
	webRestored                               bool // the tabs the settings keep were opened
	clearWebData                              func(WebData) error
	webErr, webAddr                           string
	webInput                                  Handle
	newBrowser                                func() (*browser, error)
	// newTerm starts a shell for the Terminal tab, shellJob tells what runs
	// in one (foregroundJob); tests put fakes in their place.
	newTerm         func(terminal.Options) (*terminal.Terminal, error)
	shellJob        func(live []string, id string) (name string, busy bool)
	automationsOpen bool
	automationsUI   automationsState
	locale          Locale
	theme           string // the appearance last applied

	attached        []attachment
	mentionSessions []string
	thumbs          *lruCache[string, ui.ImageSource] // of sent pictures, by entry key and index
	pick            func() []string                   // the open panel
	pickDir         func() string                     // the open panel, for a folder
	update          func(func())                      // runs on the UI thread, as Serve was given
	menuRuns        []func()                          // commands from the menu bar, for the next frame

	rev               *ui.Signal[uint64]             // bumped by touch: the window is made again
	wantFocus         []*Handle                      // elements to focus once the window is made
	hovers            map[string]bool                // what the pointer is over, by key
	strs              map[*string]*ui.Signal[string] // text fields' signals, by the field they edit
	bools             map[*bool]*ui.Signal[bool]     // popovers' and switches' signals
	siteN             map[uintptr]int                // elements made at each line in this making
	ev                events                         // what happened to them since
	anims             map[string]*anim               // values on their way, by key
	frameAsked        bool                           // a making of the window is asked for the next frame
	streams           *ui.Signal[string]             // the text of the reply being written
	streamKey         int                            // its entry
	ticking           bool                           // a tick of the live values is due
	loopFrom          map[string]time.Time           // when each looping animation began
	streamDone        *ui.Signal[bool]               // the reply being written is complete
	unseen            bool                           // what came showed itself: the window need not be made again
	entered           map[string]int                 // the making each element made at a line was last in
	gen               int                            // the makings of the window, counted
	scrolls           map[string]*ui.ScrollState     // where scroll containers were, by where they are made
	lay               *ui.Signal[uint64]             // bumped as a seam is dragged: the panes' widths follow it
	dragAt            float32                        // where the pointer dragging a seam was
	sigs              map[siteKey]any                // controls' signals, by where they are made
	submits           map[string]bool                // inputs submitted, not yet seen
	cardDiffs         map[string]*cardDiff           // diff cards' lines, by call
	ctx               *ui.Context                    // the window's
	soon              func()                         // cancels the touch touchSoon asked for
	strWas            map[*string]string             // what the fields were as their signals were last given them
	boolWas           map[*bool]bool
	quietP            map[*bool]bool                   // fields of signals whose changes do not make the window again
	held              func()                           // cancels the touch waiting for an overlay to close
	seenPrev, seenNow map[siteKey]bool                 // elements that focus as they show, made last and now
	inputs            map[*string]*ui.TextInputElement // text inputs as made last
	areas             map[*string]*ui.TextAreaElement
	focusP            *string            // the input that has the focus, by its field
	siteBools         map[siteKey]*bool  // menus' open, by where they are made
	webPicked         string             // a suggestion clicked, taken as the window is made
	projOpen          map[string]*bool   // a project row menu shows
	wheelAt           time.Time          // the wheel last scrolled
	boundsAt          map[string]ui.Rect // lastBounds' last laid out
	themeKey          string
	sysDark           bool
	focusTries        int
	keepEls           map[*string]ui.Element
	keepH             *Handle
	touchAfter        bool               // a touch made while building waits for the build
	menuRev           *ui.Signal[uint64] // bumped as the app changes while a menu shows
	siteScope         any
	building          bool
	dragOver          bool                         // files are dragged over the composer
	composerArea      *ui.TextAreaElement          // the composer's area, as made last
	boundsEl          map[string]ui.Element        // elements whose last bounds are asked for
	opens             map[siteKey]*ui.Signal[bool] // dialogs' signals, by where they are made
	openWas           map[siteKey]bool             // what they were given last
}

// sideState groups sidebar and review-panel layout, animation, and drag state.
type sideState struct {
	noSide bool // the sidebar is hidden
	// panelWas is whether the review panel was open last frame; sideMoved
	// that opening it in a narrow window put the sidebar away, so that
	// closing it brings the sidebar back.
	panelWas, sideMoved bool
	rvOverlay           bool      // review panel floats over main when window is very narrow
	lastW               float32   // last window width seen by fitPanel
	sideOpen            float32   // how far the sidebar is out, 0 to 1, on its way
	rvTarget            float32   // where the review panel is headed
	rvOpen              float32   // how far the review inspector is out, 0 to 1
	sideW               float32   // user-adjusted sidebar width, 0 means default
	rvW                 float32   // user-adjusted review width, 0 means default
	split               splitDrag // the seam being dragged
	dockH               float32   // how tall the composer floating on the transcript was
}

// palState holds the ⌘K command palette's visibility and selection state.
type palState struct {
	open   bool   // the ⌘K palette shows
	sel    int    // its row chosen by the arrow keys
	scroll bool   // scroll palette selection into view once after ↑/↓
	filter string // "", "sessions", "actions", "files", "messages"
}

// TODO(mygo 1.0): Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// searchState holds palette search query and message-jump state.
type searchState struct {
	query       string // the palette search query
	jump        int64  // a message to scroll to, from a search
	jumpIn      string // the session it is in
	searchInput Handle
}

// TODO(mygo 1.0): Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// menuState holds composer/header/account popover menu and model-loading state.
type menuState struct {
	session                                                                                           string
	modelMenu, modeMenu, agentMenu, detailMenu, folderMenu, worktreeMenu, branchMenu, accountMenuOpen bool
	openMenu                                                                                          bool
	modelQuery                                                                                        string
	modelSearch                                                                                       Handle
	modelsRequested                                                                                   bool
	modelsPending, modelsAccount, modelsError                                                         string
	modelsLoadedAccount                                                                               string
	hoverSub                                                                                          string
	projectMenu                                                                                       string
}

// New returns an app over c, not connected yet.
func New(c *client.Client) *App {
	a := &App{C: c, now: time.Now, webSuggest: -1, openURL: openBrowser, pick: pickFiles, pickDir: pickFolder, opened: map[string]bool{}, locale: &memLocale{},
		rv: review{asked: map[string]bool{}, diffs: newLRU[string, *fileDiff](64)}}
	a.rev = ui.NewSignal(uint64(0)).OwnedWrite()
	a.lay = ui.NewSignal(uint64(0)).OwnedWrite()
	a.menuRev = ui.NewSignal(uint64(0)).OwnedWrite()
	a.openIn = a.openInBackground
	a.newTerm, a.shellJob = startShell, foregroundJob
	return a
}

// restoreFocus puts the keyboard back in the composer when the session
// changes, and when overlays close.
func (a *App) restoreFocus() {
	id := ""
	if a.C.Current != nil {
		id = a.C.Current.ID
	}
	over := a.pal.open || a.activeNavPage() != "sessions"
	if !over && (id != a.focusSession || a.overWas) && id != "" {
		a.composerInput.Focus()
	}
	a.focusSession, a.overWas = id, over
}

// openInBackground opens dir in app off the UI thread, as LaunchServices
// can take a while to answer: a click never holds the window up. A failure
// shows as the action's error once it comes.
func shortOpenErr(err error) string {
	s := strings.TrimSpace(err.Error())
	if i := strings.Index(s, " (Error Domain="); i > 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '\n'); i > 0 {
		s = s[:i]
	}
	if len(s) > 80 {
		s = s[:80] + "…"
	}
	return s
}

func (a *App) openInBackground(app, dir string) error {
	go func() {
		err := openIn(app, dir)
		if err == nil || a.update == nil {
			return
		}
		name := app
		if name == "" {
			name = filepath.Base(dir)
		}
		a.post(func() { a.flash("alert-circle", locales.CouldntOpen(name, shortOpenErr(err))) })
	}()
	return nil
}

// Serve connects the app to a kernel on in-process pipes until ctx ends.
// update runs a function on the UI thread and draws again after it, as
// mygo.Window.Update does.
func (a *App) Serve(ctx context.Context, srv *rpc.Server, update func(func())) {
	cr, cw := io.Pipe()
	fr, fw := io.Pipe()
	a.out = make(chan []proto.Command, 256)
	update = a.touching(update)
	a.update = update
	go func() { srv.Serve(ctx, cr, fw); fw.Close() }()
	// Commands go out on their own goroutine, so that the UI thread never
	// waits on a pipe the kernel is not reading yet.
	go func() {
		for {
			select {
			case cmds := <-a.out:
				for _, cmd := range cmds {
					b, _ := json.Marshal(cmd)
					if _, err := cw.Write(append(b, '\n')); err != nil {
						return
					}
				}
			case <-ctx.Done():
				cw.Close()
				return
			}
		}
	}()
	go func() {
		sc := bufio.NewScanner(fr)
		sc.Buffer(nil, proto.MaxLine)
		for sc.Scan() {
			var f proto.Frame
			if json.Unmarshal(sc.Bytes(), &f) != nil {
				continue
			}
			client.PreDecodeFrame(&f)
			update(func() { a.receive(f) })
		}
		err := sc.Err()
		if err == nil {
			err = io.EOF
		}
		update(func() { a.C.Disconnected(err); a.menu.modelsPending = "" })
	}()
}

func (a *App) send(cmds []proto.Command) {
	if len(cmds) > 0 && a.out != nil {
		a.out <- cmds
	}
}

// do sends what an action of the user's returned, or keeps its error to
// show.
func (a *App) do(cmds []proto.Command, err error) {
	if err != nil {
		a.err = err.Error()
		return
	}
	a.err = ""
	a.send(cmds)
}

// quiet sends what the app asked for by itself, leaving the error of the
// user's last action as it is.
func (a *App) quiet(cmds []proto.Command, err error) {
	if err == nil {
		a.send(cmds)
	}
}

// touching returns update that makes the window again after each function.
func (a *App) touching(update func(func())) func(func()) {
	return func(fn func()) {
		update(func() {
			a.unseen = false
			fn()
			if !a.unseen {
				a.touch()
			}
			a.unseen = false
		})
	}
}

// View makes the window: a Dynamic made again from the App's fields
// whenever they change (see compat.go).
func (a *App) View() {
	theApp = a
	c := ui.Current()
	a.ctx = c
	ui.Dynamic(func() {
		a.rev.Get()
		a.building = true
		scope := a.siteScope
		a.siteScope = nil // the window's elements are known by no row
		defer func() { a.building, a.siteScope = false, scope }()
		a.syncSignals()
		// The window is made again as these change, and as rev is
		// bumped; nothing else it reads as it is made (focus, hover)
		// makes it again.
		c.Size().Get()
		c.WindowActive().Get()
		c.TitleBar().Get()
		if !a.themeOwn() {
			a.sysDark = c.Theme().Dark
		}
		clear(a.siteN)
		a.gen++
		a.seenPrev, a.seenNow = a.seenNow, nil
		ui.Untrack(func() struct{} { a.checkFocusP(); a.frame(); return struct{}{} })
		a.flushFocusNow()
		c.After(0, a.flushFocus)
	})
}

// frame builds the window using Material You tonal strata containers, as
// a frame of the immediate-mode ui did.
func (a *App) frame() {
	c := ui.Current()
	a.syncMenus()
	a.syncReview()
	a.sys = c.Preferences()
	if a.reduceMotion() {
		c.DisableAnimations()
	}
	set := a.settings()
	seed, ok := ParseSeedHex(set.SeedColor)
	if !ok {
		seed = defaultSeed
	}
	style := NormalizeColorStyle(set.ColorStyle)
	lightP := SeededPalette(seed, false, style, false)
	darkP := SeededPalette(seed, true, style, set.PureBlack)

	// Auto follows the system: the window is given both themes and
	// tells which it shows. A theme of the app's own is set as it is.
	themeKey := fmt.Sprint(set.Theme, seed, style, set.PureBlack)
	if set.Theme == "" && a.themeKey != themeKey {
		c.SetThemes(Theme(lightP, false), Theme(darkP, true))
		c.SetTheme(nil)
	}
	isDark := a.sysDark
	switch set.Theme {
	case "dark":
		isDark = true
	case "light":
		isDark = false
	}
	darkTarget := float32(0)
	if isDark {
		darkTarget = 1
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	themeMix := a.animTo("theme", darkTarget, animColor)
	a.p = PaletteLerpBetween(lightP, darkP, themeMix)
	if set.Theme != "" || themeMix != darkTarget {
		c.SetTheme(Theme(a.p, isDark))
		a.themeKey = ""
	} else if a.themeKey != themeKey {
		c.SetTheme(nil)
		a.themeKey = themeKey
	}
	if z := textZoom(set.TextSize); c.Zoom() != z {
		c.SetZoom(z)
	}
	// TODO(mygo 1.0): .Background(a.p.SurfaceContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	c.Root().Style(mygostyle.Background(a.p.SurfaceContainer))

	if a.needsLogin() {
		a.onboarding()
		a.clearWebDialog()
		a.keys()
		return
	}
	a.runMenu()
	a.syncDraft()
	a.markSeen()
	a.syncAnnounce()
	a.sweepTerminals()
	if a.pierre.focusComposerNext {
		a.pierre.focusComposerNext = false
		a.composerInput.Focus()
	}

	activePage := a.activeNavPage()
	a.fitPanel()
	rvTarget := float32(0)
	if a.rv.open && activePage == "sessions" {
		rvTarget = 1
	}
	a.side.rvOpen = a.animLive("review", rvTarget, animStandard, true)()
	a.side.rvTarget = rvTarget

	// TODO(mygo 1.0): .Background(a.p.SurfaceContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	shell := ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill), mygostyle.Align(mygostyle.Stretch), mygostyle.Background(a.p.SurfaceContainer))
	target := float32(1)
	if a.side.noSide {
		target = 0
	}
	a.side.sideOpen = a.animLive("side", target, animStandard, true)()
	sideTarget := target

	shell.Children(func() {
		a.rail()
		stage := ui.Row().Key("stage").Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Padding(8, 8, 8, 0), mygostyle.Align(mygostyle.Stretch))
		stage.Children(func() {
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch activePage {
			case "settings":
				// TODO(mygo 1.0): .Background(a.p.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
				// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
				// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
				ui.Box().Key("view-settings").Style(a.enter(ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, mygostyle.Opacity(0)), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Radius(18), mygostyle.Background(a.p.Surface), mygostyle.Overflow(mygostyle.Clip)).
					Children(func() { a.settingsView() })
				a.visibleSessions = a.sessionOrder()
			case "automations":
				// TODO(mygo 1.0): .Background(a.p.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("view-automations").Style(a.enter(ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, mygostyle.Opacity(0)), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Radius(18), mygostyle.Background(a.p.Surface), mygostyle.Overflow(mygostyle.Clip)).
					Children(func() { a.automationsView() })
				a.visibleSessions = a.sessionOrder()
			case "mcp":
				// TODO(mygo 1.0): .Background(a.p.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("view-extensions").Style(a.enter(ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, mygostyle.Opacity(0)), mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Radius(18), mygostyle.Background(a.p.Surface), mygostyle.Overflow(mygostyle.Clip)).
					Children(func() { a.extensionsView() })
				a.visibleSessions = a.sessionOrder()
			default:
				sw := a.sideWidth()
				if a.side.sideOpen > 0.001 || sideTarget > 0 {
					_ = sw
					// TODO(mygo 1.0): .Width(sideW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(mygostyle.Width(func() float32 { a.lay.Get(); return float32(math.Round(float64(a.liveV("side") * a.sideWidth()))) }), mygostyle.NoShrink(true), mygostyle.Align(mygostyle.Stretch), mygostyle.Overflow(mygostyle.Clip)).
						Children(func() { a.sidebar() })
					if a.side.sideOpen > 0.99 && sideTarget == 1 {
						a.splitHandle("split-side", func(dx float32) { a.resizeSide(dx) }, a.resetSideWidth)
					} else {
						// TODO(mygo 1.0): .Width(8 * a.side.sideOpen) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(mygostyle.Width(func() float32 { return 8 * a.liveV("side") }), mygostyle.NoShrink(true))
					}
				} else {
					a.visibleSessions = a.sessionOrder()
				}
				a.main()
			}
		})
	})

	a.palette()
	a.toastHUD()
	a.clearWebDialog()
	a.saveWebTabs()
	a.syncDownloadPrefs()
	a.keys()
	a.restoreFocus()
}

// reduceMotion is whether to keep still what would move: as the user set
// in Stratum, or in macOS (Accessibility › Display › Reduce motion).
func (a *App) reduceMotion() bool {
	return a.settings().ReduceMotion || a.sys.ReduceMotion
}

const (
	sideMinWidth   = 220
	sideMaxWidth   = 360
	reviewMinWidth = 360
	reviewMaxWidth = 680
)

// The sidebar and the review panel keep the widths the user drags them
// to, across launches, as Finder's and Mail's do.
func (a *App) sideWidth() float32 {
	w := a.side.sideW
	if w <= 0 {
		w = a.settings().SidebarWidth
	}
	if w <= 0 {
		return sidebarWidth
	}
	return max(sideMinWidth, min(sideMaxWidth, w))
}

func (a *App) reviewWidth() float32 {
	w := a.side.rvW
	if w <= 0 {
		w = a.settings().InspectorWidth
	}
	if w <= 0 {
		return reviewWidth
	}
	return max(reviewMinWidth, min(reviewMaxWidth, w))
}

// splitDrag is a seam under the pointer: the width it had when pressed,
// and the width the pointer asks for, which runs past the limits so that
// the seam meets the pointer again where it left it.
type splitDrag struct {
	key        string
	start, raw float32
}

func (a *App) dragSplit(key string, width float32, dx float32) *splitDrag {
	d := &a.side.split
	if d.key != key {
		*d = splitDrag{key: key, start: width, raw: width}
	}
	d.raw += dx
	return d
}

func (a *App) resizeSide(dx float32) {
	d := a.dragSplit("split-side", a.sideWidth(), dx)
	a.side.sideW = max(sideMinWidth, min(sideMaxWidth, d.raw))
}

func (a *App) resetSideWidth() {
	a.side.sideW = sidebarWidth
	a.saveWidths()
}

func (a *App) resizeReview(dx float32) {
	d := a.dragSplit("split-review", a.reviewWidth(), -dx)
	a.side.rvW = max(reviewMinWidth, min(reviewMaxWidth, d.raw))
}

func (a *App) resetReviewWidth() {
	a.side.rvW = reviewWidth
	a.saveWidths()
}

// saveWidths keeps the seams' widths in the settings, once a drag ends.
func (a *App) saveWidths() {
	if a.C.Settings == nil {
		return
	}
	s := *a.C.Settings
	side, rv := a.sideWidth(), a.reviewWidth()
	if side == sidebarWidth {
		side = 0
	}
	if rv == reviewWidth {
		rv = 0
	}
	if s.SidebarWidth == side && s.InspectorWidth == rv {
		return
	}
	s.SidebarWidth, s.InspectorWidth = side, rv
	a.do(a.C.SaveSettings(s))
}

// splitHandle draws an 8pt ergonomic M3 pill drag handle between tonal panes.
// Hovering or dragging reveals a 4×36dp rounded pill; double-clicking resets width.
func (a *App) splitHandle(key string, onDrag func(dx float32), onReset func()) {
	p := a.p
	h := ui.Box().Key(key).Style(mygostyle.Width(8), mygostyle.Height(mygostyle.Fill), mygostyle.NoShrink(true), mygostyle.Cursor(mygostyle.CursorResizeColumn), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center))
	// A drag moves the seam through a.lay, which the panes' widths follow,
	// without making the window again: the handle keeps the pointer.
	h.OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Clicks == 2 {
				onReset()
				a.touch()
				return
			}
			a.dragAt = ev.Window.X
		case ui.PointerMove:
			if dx := ev.Window.X - a.dragAt; dx != 0 {
				a.dragAt = ev.Window.X
				onDrag(dx)
				a.lay.Set(a.lay.Peek() + 1)
			}
		case ui.PointerRelease, ui.PointerCancel:
			if a.side.split.key == key {
				a.side.split = splitDrag{}
				a.saveWidths()
			}
			a.touch()
		}
	})
	h.Children(func() {
		ui.Box().Style(mygostyle.Width(3), mygostyle.Height(32), mygostyle.Radius(1.5), mygostyle.Background(p.OutlineVariant.Alpha(.5)),
			mygostyle.Hover(mygostyle.Background(p.OnSurfaceVariant)), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}, Size: true, Colors: true}))
	})
}

// helloShown is an empty session, whose composer sits in the middle.
func (a *App) helloShown() bool {
	return a.C.CanAct() && len(a.C.Entries) == 0 && len(a.C.Approvals) == 0
}

// main renders the main conversation stage and optional right supporting workbench
// inside borderless Material You rounded tonal strata islands.
func (a *App) main() {
	c := ui.Current()
	p := a.p
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.rv.open && a.rv.maximized {
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key("rv-max").Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Radius(18), mygostyle.Background(p.SurfaceContainerLow), mygostyle.Align(mygostyle.Stretch), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
			a.reviewPanel()
		})
		return
	}
	// TODO(mygo 1.0): .Background(p.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	sheet := ui.Column().Key("sheet").Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Radius(18), mygostyle.Background(p.Surface), mygostyle.Overflow(mygostyle.Clip))
	a.hero.sheet = a.lastBounds("sheet", sheet)
	sheet.Children(func() {
		a.bar()
		a.transcript()
		if a.C.Current != nil && a.C.CanAct() {
			a.composer()
		}
		a.findBar()
		a.sideAskCard()
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.side.rvOpen > 0.001 || a.side.rvTarget > 0 {
		rw := a.reviewWidth()
		if a.side.rvOverlay {
			// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
			w := c.Size().Get().Width
			if w > 0 {
				rw = min(rw, (w-a.curRailWidth()-16)*0.85)
			}
			// TODO(mygo 1.0): .Width(rw) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			rvWrap := ui.Row().Style(mygostyle.Position(mygostyle.Absolute), mygostyle.Top(0), mygostyle.Bottom(0), mygostyle.Right(0), mygostyle.Width(rw), mygostyle.ZIndex(20), mygostyle.Radius(18), mygostyle.Background(p.SurfaceContainerLow), mygostyle.Align(mygostyle.Stretch), mygostyle.Overflow(mygostyle.Clip))
			elevation3(rvWrap, p)
			if true {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				rvWrap.Style(mygostyle.X(func() float32 { return (1 - a.liveV("review")) * 24 }), ui.LiveOpacity(func() float32 { return min(1, a.liveV("review")*1.35) }))
			}
			rvWrap.Children(func() {
				a.reviewPanel()
			})
		} else {
			if a.side.rvOpen > 0.99 && a.side.rvTarget == 1 {
				a.splitHandle("split-review", func(dx float32) { a.resizeReview(dx) }, a.resetReviewWidth)
			} else {
				// TODO(mygo 1.0): .Width(8 * a.side.rvOpen) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(mygostyle.Width(func() float32 { return 8 * a.liveV("review") }), mygostyle.NoShrink(true))
			}
			// TODO(mygo 1.0): .Width(a.side.rvOpen * rw) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			rvWrap := ui.Row().Style(mygostyle.Width(func() float32 { a.lay.Get(); return a.liveV("review") * a.reviewWidth() }), mygostyle.NoShrink(true), mygostyle.Radius(18), mygostyle.Background(p.SurfaceContainerLow), mygostyle.Align(mygostyle.Stretch), mygostyle.Overflow(mygostyle.Clip))
			if true {
				// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
				rvWrap.Style(mygostyle.X(func() float32 { return (1 - a.liveV("review")) * 12 }), ui.LiveOpacity(func() float32 { return min(1, a.liveV("review")*1.35) }))
			}
			rvWrap.Children(func() {
				a.reviewPanel()
			})
		}
	}
}

// textZoom is how much the window's content is zoomed for a text size.
func textZoom(size string) float32 {
	switch size {
	case "small":
		return .9
	case "large":
		return 1.15
	}
	return 1
}

// minMain is the narrowest the session's sheet gets beside the panel
// before the sidebar makes room.
const minMain = 580

// fitPanel puts the sidebar away when the review panel opens in a window
// too narrow for all three, overlays the panel when even without the sidebar
// the main sheet would be narrower than minMain, and restores the sidebar when
// the window widens or the panel closes.
func (a *App) fitPanel() {
	c := ui.Current()
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w := c.Size().Get().Width
	stageW := max(0, w-a.curRailWidth()-8)
	if a.rv.open == a.side.panelWas && stageW == a.side.lastW {
		return
	}
	a.side.panelWas = a.rv.open
	a.side.lastW = stageW
	if !a.rv.open {
		a.side.rvOverlay = false
		if a.side.sideMoved {
			a.side.noSide, a.side.sideMoved = false, false
		}
		return
	}
	needAll := a.sideWidth() + a.reviewWidth() + minMain
	if !a.side.noSide && stageW < needAll {
		a.side.noSide, a.side.sideMoved = true, true
	} else if a.side.sideMoved && stageW >= needAll {
		a.side.noSide, a.side.sideMoved = false, false
	}
	a.side.rvOverlay = stageW < a.reviewWidth()+minMain+8
}

// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// transcriptList returns the scroll state for the active session.
func (a *App) transcriptList() *ListState {
	id := ""
	if a.C.Current != nil {
		id = a.C.Current.ID
	}
	if a.lists == nil {
		a.lists = map[string]*ListState{}
	}
	st := a.lists[id]
	if st == nil {
		st = &ListState{}
		a.lists[id] = st
	}
	return st
}

// SetReconnect registers a callback to reconnect when the kernel disconnects.
func (a *App) SetReconnect(fn func()) {
	a.reconnect = fn
}

// SetCloseWindow registers the host window close callback used by ⌘W
// once no modal sheet or overlay is open.
func (a *App) SetCloseWindow(fn func()) {
	a.closeWindow = fn
}

// closeOrDismiss handles ⌘W in layers: close active overlay/sheet first
// (Command Palette, Settings, Automations, Find bar), then close the main window.
func (a *App) closeOrDismiss() {
	switch {
	case a.termFocused():
		// ⌘W in a terminal closes its tab, as in Terminal.app.
		a.closeActiveTerminal()
	case a.browserFocused():
		if b := a.activeWeb(); b != nil {
			a.closeWebTab(b.id)
		} else {
			a.rv.open = false
		}
	case a.pal.open:
		a.pal.open, a.search.query = false, ""
	case a.btwOpen:
		a.btwOpen = false
	case a.settingsOpen:
		a.settingsOpen = false
		a.navPage = ""
	case a.automationsOpen:
		if a.automationsUI.deletingID != "" {
			a.automationsUI.deletingID, a.automationsUI.deletingName = "", ""
		} else {
			a.automationsOpen = false
			a.navPage = ""
		}
	case a.navPage == "mcp":
		a.navPage = ""
	case a.find.on:
		a.closeFind()
	case a.closeWindow != nil:
		a.closeWindow()
	}
}

// toggleSide shows or hides the sidebar as the user asks, which the panel
// then leaves alone.
func (a *App) toggleSide() {
	defer a.touch()
	a.side.noSide, a.side.sideMoved = !a.side.noSide, false
}

// syncAnnounce informs VoiceOver when a new approval arrives or a turn ends.
func (a *App) syncAnnounce() {
	c := ui.Current()
	sid := a.sessionID()
	if sid != a.announcedSession {
		a.announcedSession = sid
		a.announcedBusy = a.C.Busy
		a.announcedApproval = ""
		if len(a.C.Approvals) > 0 {
			a.announcedApproval = a.C.Approvals[0].ID
		}
		return
	}
	if len(a.C.Approvals) > 0 {
		id := a.C.Approvals[0].ID
		if id != a.announcedApproval {
			a.announcedApproval = id
			c.Announce(locales.NotifyWait())
		}
	} else {
		a.announcedApproval = ""
	}
	if a.announcedBusy && !a.C.Busy && len(a.C.Approvals) == 0 {
		failed := a.C.Current != nil && a.C.Current.Mark == "fail"
		if !failed {
			if n := len(a.C.Entries); n > 0 {
				last := a.C.Entries[n-1]
				failed = last.Role == client.Notice && last.Note == "fail"
			}
		}
		if failed {
			c.Announce(locales.NotifyFail())
		} else {
			c.Announce(locales.NotifyDone())
		}
	}
	a.announcedBusy = a.C.Busy
}

// themeOwn reports whether the window shows a theme the app set itself,
// not the system's.
func (a *App) themeOwn() bool {
	return a.themeKey == ""
}
