package main

import (
	"strings"
	"sync"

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
func (host) Active() bool       { return mygo.App.IsActive() }
func (host) Badge(n int)        { mygo.App.SetBadgeCount(n) }
func (h host) SetAwake(on bool) { h.awake.Set(on) }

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

const notePrefix = "session:"

func (host) Notify(id, title, body string) {
	if !mygo.NotificationsSupported() {
		return
	}
	mygo.NewNotification(mygo.NotificationOptions{ID: notePrefix + id, Title: title, Body: body, Group: id}).Show()
}

// openFromNotifications opens a notification's session when it is clicked.
func openFromNotifications(v *view.Versta) {
	mygo.App.OnNotificationClick(func(id string) {
		sid, ok := strings.CutPrefix(id, notePrefix)
		if !ok || strings.HasPrefix(sid, "auto:") {
			return
		}
		mygo.App.Focus()
		go v.OpenSession(sid)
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
		Transparent:     true,
		Vibrancy:        mygo.VibrancyGlass,
		BackgroundColor: "#00000000",

		TrafficLightPosition: trafficLights,
	})
	w := settings
	systemGlass(w)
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

func (host) Version() string { return mygo.App.Version() }

// ClearBrowsingData deletes what sites stored in the app's pages: the
// inspector's browser shares the app's session, whose own pages keep
// nothing there.
func (host) ClearBrowsingData() error {
	return mygo.DefaultSession().ClearData(mygo.SiteDataAll)
}
