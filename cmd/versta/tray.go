package main

import (
	_ "embed"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/view"
)

// desktopStore is the window's view store, set once the app is ready; the
// host's RestartApp and QuitDaemon read from it what a quit would cut off.
var desktopStore *view.Store

// exitReasons names, in the app's language, what quitting would interrupt.
func exitReasons(e view.ExitState) string {
	var r []string
	if e.Running > 0 {
		r = append(r, locales.ExitRunning(e.Running))
	}
	if e.Waiting > 0 {
		r = append(r, locales.ExitWaiting(e.Waiting))
	}
	if e.Terminals > 0 {
		r = append(r, locales.ExitTerminals(e.Terminals))
	}
	if e.Jobs > 0 {
		r = append(r, locales.ExitJobs(e.Jobs))
	}
	if e.Automations > 0 {
		r = append(r, locales.ExitAutomations(e.Automations))
	}
	if e.UnsavedDrafts > 0 {
		r = append(r, locales.ExitUnsavedDrafts(e.UnsavedDrafts))
	}
	if len(r) == 0 && e.Unknown {
		r = append(r, locales.ExitUnknown())
	}
	return strings.Join(r, locales.ListSeparator())
}

// confirmInterrupt asks before an action that would cut off e's work; it
// says yes at once when there is none.
func confirmInterrupt(w *mygo.Window, e view.ExitState, proceed string) bool {
	if !e.Blocked() {
		return true
	}
	detail := locales.QuitInterruptsNote()
	if e.UnsavedDrafts > 0 {
		if e.Running+e.Waiting+e.Terminals+e.Automations == 0 && !e.Unknown {
			detail = locales.UnsavedDraftCloseWarning()
		} else {
			detail = locales.UnsavedDraftCloseWarning() + "\n" + detail
		}
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             w,
		Title:              locales.QuitInterruptsTitle(),
		Message:            locales.QuitInterruptsBody(exitReasons(e)),
		Detail:             detail,
		Buttons:            []string{locales.Cancel(), proceed},
		DefaultButton:      0,
		CancelButton:       0,
		DestructiveButtons: []int{1},
	})
	return err == nil && res.Button == 1
}

// RestartApp relaunches Versta so a changed background mode takes effect.
// mygo's Relaunch quits first and starts the new instance only once the quit
// went through, so a quit the user cancels leaves exactly one instance.
func (host) RestartApp() error {
	mygo.App.Relaunch()
	return nil
}

// QuitDaemon stops the background and everything it started, after saying
// what that interrupts, then quits the window. A stop that times out or
// leaves processes behind is reported, not passed off as done.
func (host) QuitDaemon() error {
	return quitDaemonAndApp(nil)
}

func quitDaemonAndApp(w *mygo.Window) error {
	var e view.ExitState
	if desktopStore != nil {
		e = desktopStore.ExitState()
	}
	if windowHidden.Load() {
		w = nil // a sheet of it would not show
	}
	if w == nil {
		mygo.App.Focus()
	}
	res, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent:             w,
		Title:              locales.QuitDaemonTitle(),
		Message:            locales.QuitDaemonBody(exitReasons(e)),
		Buttons:            []string{locales.Cancel(), locales.QuitDaemonOK()},
		DefaultButton:      0,
		CancelButton:       0,
		DestructiveButtons: []int{1},
	})
	if err != nil || res.Button != 1 {
		return nil
	}
	if err := quitDaemon(daemonDemo, false); err != nil {
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{
			Parent:  w,
			Title:   locales.QuitDaemonFailed(),
			Message: err.Error(),
		})
		return err
	}
	quittingDaemon = true
	mygo.App.Quit()
	return nil
}

// trayIcon is the Versta mark at 18 pt (36 px for Retina) as a template: a
// filled squircle with the app icon's three slabs knocked out, tinted by
// macOS to match the menu bar like the icons beside it.
// design/icon/tray.swift draws it. A number shows beside it only while
// sessions run or wait.
//
//go:embed tray_icon.png
var trayIcon []byte

// daemonDemo is the demo directory the app started with ("" normally), and
// quittingDaemon says the background was already stopped on purpose.
var (
	daemonDemo     string
	quittingDaemon bool
)

// setupDaemonTray adds the menu bar item of background mode (option A): what
// runs, a jump to the session waiting for the user, stopping every running
// task, the window, and quitting the background completely. open shows the
// window, on the session id when there is one. The menu is
// rebuilt only when what it shows changes, so an open menu is not replaced
// under the pointer.
func setupDaemonTray(w *mygo.Window, store *view.Store, open func(id string)) *mygo.Tray {
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "versta-daemon", Icon: trayIcon, IconIsTemplate: true, ToolTip: "Versta"})
	if err != nil {
		return nil
	}
	var shown string
	// rebuild runs off the main thread: it waits on the view loop, which
	// may be waiting on the main thread or not started yet. Only the menu
	// itself is touched on the main thread.
	rebuild := func() {
		e, ok := store.ExitStateWithin(2 * time.Second)
		if !ok {
			return
		}
		status := locales.TrayIdle()
		title := ""
		if e.Blocked() {
			status = locales.TrayBusy(exitReasons(e))
		}
		if n := e.Running + e.Waiting; n > 0 {
			title = strconv.Itoa(n)
		}
		key := status + "\x00" + title + "\x00" + e.WaitingID + "\x00" + strings.Join(e.RunningIDs, ",")
		if key == shown {
			return
		}
		shown = key
		items := []*mygo.MenuItem{{Label: status, Disabled: true}, mygo.Separator()}
		if id := e.WaitingID; id != "" {
			items = append(items, &mygo.MenuItem{Label: locales.TrayOpenWaiting(), Click: func(*mygo.MenuItem, *mygo.Window) {
				open(id)
			}})
		}
		if ids := e.RunningIDs; len(ids) > 0 {
			items = append(items, &mygo.MenuItem{Label: locales.TrayStopAll(), Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() {
					for _, id := range ids {
						_ = store.StopRunning(id)
					}
				}()
			}})
		}
		items = append(items,
			&mygo.MenuItem{Label: locales.TrayOpenWindow(), Click: func(*mygo.MenuItem, *mygo.Window) {
				open("")
			}},
			mygo.Separator(),
			&mygo.MenuItem{Label: locales.TrayQuitDaemon(), Click: func(*mygo.MenuItem, *mygo.Window) {
				go func() { _ = quitDaemonAndApp(w) }()
			}},
		)
		mygo.RunOnMain(func() {
			tray.SetTitle(title)
			tray.SetMenu(mygo.NewMenu(items))
		})
	}
	// Until the first state is read the menu offers what needs none.
	tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: locales.TrayOpenWindow(), Click: func(*mygo.MenuItem, *mygo.Window) { open("") }},
		mygo.Separator(),
		{Label: locales.TrayQuitDaemon(), Click: func(*mygo.MenuItem, *mygo.Window) { go func() { _ = quitDaemonAndApp(w) }() }},
	}))
	stop := make(chan struct{})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		select {
		case <-stop:
		default:
			close(stop)
		}
	})
	go func() {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		rebuild()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				rebuild()
			}
		}
	}()
	return tray
}

// installQuitBlocker asks before ⌘Q cuts off work in in-process mode, naming
// it. In background mode the work goes on without the desktop, except unsaved
// local offline drafts in the window which would be discarded on quit; an OS
// session end is never held up.
func installQuitBlocker(w *mygo.Window, store *view.Store, useDaemon bool) {
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if e.SessionEnding || quittingDaemon {
			return
		}
		st := store.ExitState()
		if useDaemon {
			st = view.ExitState{UnsavedDrafts: st.UnsavedDrafts}
		}
		parent := w
		if windowHidden.Load() {
			parent = nil
		}
		if !confirmInterrupt(parent, st, locales.QuitAnyway()) {
			e.PreventDefault()
		}
	})
}
