package main

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/shqingda/versta/view"
)

// host is the desktop, for the view: the folder dialog, and the Dock,
// notifications, sleep and appearance (view.Desktop).
type host struct {
	awake *sleepGuard
}

func newHost() host { return host{awake: &sleepGuard{}} }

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
