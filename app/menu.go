package app

import (
	"slices"

	"github.com/egoist/mygo"

	"github.com/shqingda/stratum/locales"
)

// MenuBar is the app's own commands for the menu bar, each with the
// shortcut the window already answers to: a Session menu, Settings,
// and the sidebar / inspector toggles for the View menu.
func (a *App) MenuBar() (session []*mygo.MenuItem, settings *mygo.MenuItem, view []*mygo.MenuItem, clearHistory *mygo.MenuItem) {
	item := func(label, acc string, run func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Accelerator: acc, Click: func(*mygo.MenuItem, *mygo.Window) { a.fromMenu(run) }}
	}
	session = []*mygo.MenuItem{
		item(locales.NewSession(), "CmdOrCtrl+N", func() { a.do(a.C.NewSession()) }),
		item(locales.Search(), "CmdOrCtrl+K", a.openPalette),
		mygo.Separator(),
		item(locales.FindInSession(), "CmdOrCtrl+F", a.findCommand),
		item(locales.NextWaiting(), "CmdOrCtrl+J", func() { a.nextWaiting() }),
		item(locales.PreviousSession(), "CmdOrCtrl+[", func() { a.stepSession(-1) }),
		item(locales.NextSession(), "CmdOrCtrl+]", func() { a.stepSession(1) }),
		mygo.Separator(),
		item(locales.FocusComposer(), "CmdOrCtrl+L", func() { a.composerInput.Focus() }),
		item(locales.CopyLastReply(), "CmdOrCtrl+Alt+C", func() { a.copyLastReply() }),
		// ⌘. stops what runs, as it does in Terminal and Xcode.
		item(locales.Stop(), "CmdOrCtrl+.", func() { a.stopTurn() }),
		item(locales.Archive(), "CmdOrCtrl+Shift+A", func() {
			if a.C.Current != nil && !a.settingsOpen && !a.automationsOpen {
				s := *a.C.Current
				a.archive(s, !s.Archived)
			}
		}),
		mygo.Separator(),
		item(locales.Close(), "CmdOrCtrl+W", a.closeOrDismiss),
	}
	settings = item(locales.Settings()+"…", "CmdOrCtrl+,", func() {
		if !a.settingsOpen {
			a.openSettings()
		}
	})
	// App menu clears browser data directly.
	clearHistory = item(locales.ClearHistory()+"…", "", func() { a.askClearWeb() })
	view = []*mygo.MenuItem{
		item(locales.ToggleSidebarMenu(), "CmdOrCtrl+\\", func() { a.toggleSide() }),
		item(locales.ToggleInspector(), "CmdOrCtrl+Alt+I", func() {
			if !a.settingsOpen && !a.automationsOpen {
				a.rv.open = !a.rv.open
			}
		}),
		item(locales.ShowTerminal(), "Ctrl+`", func() {
			if !a.settingsOpen && !a.automationsOpen {
				a.toggleTerminal()
			}
		}),
		mygo.Separator(),
		// Text sizes scale step by step from the View menu.
		item(locales.ActualSize(), "CmdOrCtrl+0", func() { a.zoomText(0) }),
		item(locales.ZoomIn(), "CmdOrCtrl+Plus", func() { a.zoomText(1) }),
		item(locales.ZoomOut(), "CmdOrCtrl+-", func() { a.zoomText(-1) }),
		mygo.Separator(),
		{Role: mygo.RoleToggleFullScreen},
	}
	return
}

// textSizes are the text sizes, smallest first: Settings' three.
var textSizes = []string{"small", "", "large"}

// zoomText steps the text size by step, or sets it back with 0.
func (a *App) zoomText(step int) {
	if a.C.Settings == nil {
		return
	}
	s := *a.C.Settings
	i := 1
	if step != 0 {
		i = max(slices.Index(textSizes, s.TextSize), 0) + step
	}
	i = min(max(i, 0), len(textSizes)-1)
	if textSizes[i] == s.TextSize {
		return
	}
	s.TextSize = textSizes[i]
	a.do(a.C.SaveSettings(s))
}

// stopTurn stops the running turn.
func (a *App) stopTurn() {
	if a.C.Busy {
		a.do(a.C.Cancel())
	}
}

// fromMenu runs a menu command in the next frame, where it has the
// window's context.
func (a *App) fromMenu(run func()) {
	if a.update == nil {
		return
	}
	a.post(func() { a.menuRuns = append(a.menuRuns, run) })
}

// runMenu runs the commands the menu bar sent since the last frame.
func (a *App) runMenu() {
	runs := a.menuRuns
	a.menuRuns = nil
	for _, run := range runs {
		run()
	}
}
