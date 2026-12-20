package main

import (
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/shqingda/versta/locales"
)

// mainWindow is the app's window, once there is one. In background mode
// closing it hides it, which windowHidden tells.
var (
	mainWindow   atomic.Pointer[mygo.Window]
	windowHidden atomic.Bool
	// inBackgroundMode is set while the app uses the background.
	inBackgroundMode atomic.Bool
)

// handleClose has closing the window quit the app, which may ask first and
// leave the window as it is. In background mode it hides the window instead,
// so that the app stays in the menu bar, notifies and keeps the machine awake
// while the background works.
func handleClose(w *mygo.Window, background bool) {
	// Main thread only.
	var quitting, leaving bool
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	mygo.App.OnQuitCanceled(func() { quitting = false })
	w.OnClose(func(e *mygo.CloseEvent) {
		if quitting {
			return
		}
		e.PreventDefault()
		if !background {
			mygo.App.Quit()
			return
		}
		if w.IsFullScreen() {
			// Hidden in full screen, it would leave its empty space behind.
			leaving = true
			w.SetFullScreen(false)
			return
		}
		w.Hide()
	})
	w.OnLeaveFullScreen(func() {
		if leaving {
			leaving = false
			w.Hide()
		}
	})
	w.OnHide(func() { windowHidden.Store(true) })
	w.OnShow(func() { windowHidden.Store(false) })
	// The Dock icon, or opening the app again.
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			showWindow()
		}
	})
}

// showWindow brings the app's window to the front.
func showWindow() {
	if w := mainWindow.Load(); w != nil {
		w.Show()
		w.Focus()
	}
}

// quitItem is ⌘Q. In background mode the menu bar item takes over from the
// app (runMenuBar); an update, a relaunch and the end of the session only
// quit.
func quitItem() *mygo.MenuItem {
	return &mygo.MenuItem{Label: locales.QuitApp(), Accelerator: "CmdOrCtrl+Q", Click: func(*mygo.MenuItem, *mygo.Window) {
		if !inBackgroundMode.Load() {
			mygo.App.Quit()
			return
		}
		go leaveToMenuBar()
	}}
}
