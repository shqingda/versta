package view

import (
	"slices"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Desktop is what the app tells the system about its sessions: a Dock
// badge with how many wait on the user, a notification when one starts
// waiting or finishes while the app is in the background, keeping the
// machine awake while one runs, and the app's appearance. A Host may be a
// Desktop too.
type Desktop interface {
	Active() bool
	Badge(n int)
	// Notify shows a notification about the session id; clicking it opens
	// the session (the app calls Versta.OpenSession).
	Notify(id, title, body string)
	SetAwake(on bool)
	// Appearance shows the app light, dark, or as the system is ("").
	Appearance(theme string)
}

// desk is what was last told to the Desktop.
type desk struct {
	marks map[string]string
	badge int
	awake bool
	theme string
}

// watch compares the sessions' states with those last seen and tells the
// Desktop what changed. It runs on the loop, after frames from the kernel.
func (s *Store) watch() {
	d, ok := s.host.(Desktop)
	if !ok || s.c.Phase != client.Ready {
		return
	}
	c := s.c
	set := proto.Settings{}
	if c.Settings != nil {
		set = *c.Settings
	}
	if set.Theme != s.desk.theme {
		s.desk.theme = set.Theme
		d.Appearance(set.Theme)
	}
	first := s.desk.marks == nil
	if first {
		s.desk.marks = map[string]string{}
	}
	quiet := func(kind string) bool { return slices.Contains(set.Quiet, kind) }
	active := !first && d.Active() && set.NotifyWhen != "always"
	waiting, running := 0, false
	for _, x := range c.Sessions {
		st := s.mark(x)
		switch st {
		case "wait":
			waiting++
		case "run":
			running = true
		}
		was, known := s.desk.marks[x.ID]
		s.desk.marks[x.ID] = st
		if c.TaskSessions[x.ID] {
			if st != "run" && st != "wait" && was != "" {
				delete(c.TaskSessions, x.ID)
			}
			continue
		}
		if first || !known || active || st == was || set.NotifyWhen == "never" {
			continue
		}
		switch {
		case st == "wait" && !quiet("wait"):
			d.Notify(x.ID, sessionTitle(x), locales.NotifyWait())
		case was == "run" && st == "fail" && !quiet("fail"):
			d.Notify(x.ID, sessionTitle(x), locales.NotifyFail())
		case was == "run" && (st == "unread" || st == "") && !quiet("done"):
			d.Notify(x.ID, sessionTitle(x), locales.NotifyDone())
		}
	}
	for _, it := range c.AutomationAlerts {
		if set.NotifyWhen == "never" || active || it.Notify == "off" {
			continue
		}
		var body string
		switch it.LastStatus {
		case "waiting":
			if quiet("wait") {
				continue
			}
			body = locales.NotifyWait()
		case "error":
			if quiet("fail") {
				continue
			}
			body = locales.AutomationFailed(it.LastError)
		case "ok":
			if quiet("done") || it.Notify == "attention" {
				continue
			}
			body = locales.AutomationDone()
		default:
			continue
		}
		// Use the session from this run, even if another run finishes before the click.
		id := it.LastSessionID
		if id == "" {
			id = "auto:" + it.ID
		}
		d.Notify(id, it.Name, body)
	}
	c.AutomationAlerts = nil
	if quiet("badge") {
		waiting = 0
	}
	if waiting != s.desk.badge {
		s.desk.badge = waiting
		d.Badge(waiting)
	}
	if awake := set.PreventSleep && running; awake != s.desk.awake {
		s.desk.awake = awake
		d.SetAwake(awake)
	}
}
