package main

import (
	"context"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/view"
)

// host is the desktop, for the view: the folder dialog, and the Dock,
// notifications, sleep and appearance (view.Desktop).
type host struct {
	awake *sleepGuard
}

func newHost() host { return host{awake: &sleepGuard{}} }

func (host) CloseWindow() {
	if w := mygo.FocusedWindow(); w != nil {
		w.Close()
	}
}
func (host) CheckForUpdates()   { updater.CheckForUpdates() }
func (host) Badge(n int)        { mygo.App.SetBadgeCount(n) }
func (h host) SetAwake(on bool) { h.awake.Set(on) }

// Active is false once the window is closed, though the app may still be
// the one in front.
func (host) Active() bool { return !windowHidden.Load() && mygo.App.IsActive() }

func (host) Appearance(theme string) {
	src := mygo.ThemeSystem
	switch theme {
	case "light":
		src = mygo.ThemeLight
	case "dark":
		src = mygo.ThemeDark
	}
	mygo.Theme.SetSource(src)
}

// keepPreviousApp keeps the version an update has replaced, to go back to.
var keepPreviousApp = func() {}

const notePrefix = "session:"

func (host) Notify(id, title, body string) {
	if !mygo.NotificationsSupported() {
		return
	}
	if err := mygo.NewNotification(mygo.NotificationOptions{ID: notePrefix + id, Title: title, Body: body, Group: id}).Show(); err != nil {
		log.Printf("notification: %v", err)
	}
}

// openFromNotifications opens a notification's session when it is clicked.
func openFromNotifications(s *view.Store) {
	mygo.App.OnNotificationClick(func(id string) {
		sid, ok := strings.CutPrefix(id, notePrefix)
		if !ok {
			return
		}
		mygo.App.Focus()
		showWindow()
		if sid != "" { // else about the background
			go s.OpenNotice(sid)
		}
	})
}

// How long a window stays unseen for a page that is loaded but does not
// paint, and for one that never loads.
const (
	paintWait = 400 * time.Millisecond
	loadWait  = 3 * time.Second
)

// showWhenPainted orders w in at once, almost transparent: that costs time
// which then passes while the page loads, and gives WebKit its display clock
// for the first frame. The window turns opaque with the page's first painted
// content, or its placeholder. A failed or suspended page must never leave
// the window invisible. painted, if any, runs after that.
func showWhenPainted(w *mygo.Window, show, painted func()) {
	opacity := w.Opacity()
	w.SetOpacity(.001)
	show()
	reveal := sync.OnceFunc(func() {
		if !w.IsDestroyed() {
			w.SetOpacity(opacity)
		}
		if painted != nil {
			painted()
		}
	})
	time.AfterFunc(loadWait, reveal)
	w.OnReadyToShow(func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), paintWait)
			defer cancel()
			_, _ = w.Page().EvalContext(ctx, `await new Promise(done => {
				const look = () => requestAnimationFrame(document.documentElement.dataset.boot === "waiting" ? look : done);
				look();
			})`)
			reveal()
		}()
	})
}

// settings is the settings window while it is open.
var (
	settingsMu sync.Mutex
	settings   *mygo.Window
)

func (host) OpenSettings(closed func()) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	if settings != nil {
		settings.Show()
		settings.Focus()
		return
	}
	settings = mygo.NewWindow(mygo.WindowOptions{
		Title:           locales.Settings(),
		URL:             "/?window=settings",
		Width:           940,
		Height:          690,
		MinWidth:        760,
		MinHeight:       520,
		StateKey:        "settings",
		TitleBarStyle:   mygo.TitleBarHiddenInset,
		Hidden:          true,
		Transparent:     true,
		Vibrancy:        mygo.VibrancyGlass,
		BackgroundColor: "#00000000",

		TrafficLightPosition: trafficLights,
	})
	w := settings
	systemGlass(w)
	fullFrameRate(w)
	showWhenPainted(w, w.Show, nil)
	// OnClosed runs on the main thread, which an OpenSettings may be
	// waiting on with the lock held.
	w.OnClosed(func() {
		go func() {
			settingsMu.Lock()
			if settings == w {
				settings = nil
			}
			settingsMu.Unlock()
			closed()
		}()
	})
}

// ShowMain brings the main window to the front.
func (host) ShowMain() { showWindow() }

func (host) Version() string { return mygo.App.Version() }

// ClearBrowsingData deletes what sites stored in the app's pages: the
// inspector's browser shares the app's session, whose own pages keep
// nothing there.
func (host) ClearBrowsingData() error {
	return mygo.DefaultSession().ClearData(mygo.SiteDataAll)
}

func (host) BrowserMenu(ctx context.Context, x, y float64) (string, error) {
	win := mygo.CallerWindow(ctx)
	if win == nil {
		return "", nil
	}
	w, h := win.ContentSize()
	picked := make(chan string, 1)
	item := func(id, title string) *mygo.MenuItem {
		return &mygo.MenuItem{Label: title + "…", Click: func(*mygo.MenuItem, *mygo.Window) { picked <- id }}
	}
	mygo.NewMenu([]*mygo.MenuItem{
		item("settings", locales.BrowserSettings()),
		item("clear", locales.ClearBrowserData()),
	}).PopupAt(win, int(x*float64(w)), int(y*float64(h)))
	// PopupAt returns as the menu closes; what was clicked may run just after.
	select {
	case id := <-picked:
		if id != "clear" {
			return id, nil
		}
	case <-time.After(300 * time.Millisecond):
		return "", nil
	}
	r, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: win, Message: locales.ClearBrowserData(), Detail: locales.ClearWebBody(),
		Buttons: []string{locales.ClearWebOK(), locales.Cancel()}, DefaultButton: 1, CancelButton: 1, DestructiveButtons: []int{0},
	})
	if err != nil || r.Button != 0 {
		return "", err
	}
	return "clear", nil
}
