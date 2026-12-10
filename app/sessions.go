package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

// archivedFor is how long archiving a session can be undone.
const archivedFor = 5 * time.Second

// sessionMenu is what a session's row offers on a right click.
func (a *App) sessionMenu(m *ui.Menu, s proto.Session) {
	m.Item(locales.Rename()).OnClick(func() {
		defer a.touch()
		a.rename(s, "side")
	})
	m.Item(locales.RegenerateTitle()).OnClick(func() {
		defer a.touch()
		a.do(a.C.Retitle(s.ID))
	})
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if a.state(s) == "unread" || a.state(s) == "fail" {
		m.Item(locales.MarkRead()).OnClick(func() {
			defer a.touch()
			a.send(a.C.Seen(s.ID))
		})
	} else {
		m.Item(locales.MarkUnread()).OnClick(func() {
			defer a.touch()
			a.markUnread(s.ID)
		})
	}
	pin := locales.Pin()
	if s.Pinned {
		pin = locales.Unpin()
	}
	m.Item(pin).OnClick(func() {
		defer a.touch()
		on := !s.Pinned
		a.do(a.C.Flag(proto.SessionFlag{SessionID: s.ID, Pinned: &on}))
	})
	m.Item(locales.ForkSession()).OnClick(func() {
		defer a.touch()
		a.do(a.C.Fork(s.ID))
	})
	if a.C.Current != nil && a.C.Current.ID == s.ID && !a.C.Busy && (a.C.Workspace.Branch != "" || s.Worktree) {
		wt := !s.Worktree
		lbl := locales.HandoffToWorktree()
		if !wt {
			lbl = locales.HandoffToLocal()
		}
		m.Item(lbl).OnClick(func() {
			defer a.touch()
			a.do(a.C.Update(proto.SessionUpdate{Worktree: &wt}))
		})
	}
	m.Separator()
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if s.Archived {
		m.Item(locales.Unarchive()).OnClick(func() {
			defer a.touch()
			a.archive(s, false)
		})
	} else {
		m.Item(locales.Archive()).OnClick(func() {
			defer a.touch()
			a.archive(s, true)
		})
	}
	// TODO(mygo 1.0): this handler changes a.deleting, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	m.Item(locales.DeleteSession()).OnClick(func() {
		defer a.touch()
		a.deleting = s.ID
	})
}

func (a *App) markUnread(id string) {
	mark := "unread"
	if cur := a.C.Current; cur != nil && cur.ID == id {
		a.keptUnread = id // looking at it does not read it again
	}
	a.C.Marks[id] = mark
	a.do(a.C.Flag(proto.SessionFlag{SessionID: id, Mark: &mark}))
}

// archive puts a session away, or takes it back; put away, it can be
// undone for a few seconds.
func (a *App) archive(s proto.Session, on bool) {
	cmds, err := a.C.Flag(proto.SessionFlag{SessionID: s.ID, Archived: &on})
	if a.do(cmds, err); err == nil && on {
		a.undone = undo{id: s.ID, title: title(s), at: a.now()}
	}
}

// undo is the archiving that can still be undone.
type undo struct {
	id, title string
	at        time.Time
}

// archivedToast offers to undo the archiving just done, above the footer.
func (a *App) archivedToast() {
	c := ui.Current()
	u := a.undone
	left := archivedFor - a.now().Sub(u.at)
	if u.id == "" || left <= 0 {
		a.undone = undo{}
		return
	}
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	c.After(left, a.touch)
	p := a.p
	// TODO(mygo 1.0): .Background(p.InverseSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	ui.Row().Style(a.enter(ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0), style.Y(8)), style.Margin(0, 10, 8, 10), style.Height(38), style.Padding(0, 8, 0, 12), style.Gap(8), style.Radius(12), style.Background(p.InverseSurface), style.Align(style.Center)).Children(func() {
		sym("archive", 14, p.InverseOnSurface)
		// TODO(mygo 1.0): .TextColor(p.InverseOnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.ArchivedSession(u.title)).Style(style.FontSize(13), style.TextColor(p.InverseOnSurface), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
		undoBtn := ui.ButtonBase().Key("undo-archive").Style(style.Height(26), style.Padding(0, 10), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).
			Label(locales.Undo()).Tooltip(locales.Undo() + "  ⌘Z")
		m3Focus(undoBtn, p)
		undoBtn.Children(func() {
			// TODO(mygo 1.0): .TextColor(p.InversePrimary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.Undo()).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.InversePrimary), style.SingleLine(true))
		})
		undoBtn.OnClick(func() {
			defer a.touch()
			a.undoArchive()
		})
	})
}

// undoArchive takes back the archiving just done, from the toast's button
// or ⌘Z, as Mail takes back a message moved away.
func (a *App) undoArchive() bool {
	u := a.undone
	if u.id == "" || a.now().Sub(u.at) >= archivedFor {
		return false
	}
	off := false
	a.do(a.C.Flag(proto.SessionFlag{SessionID: u.id, Archived: &off}))
	a.undone = undo{}
	return true
}

// flash shows a brief Apple-style HUD pill at the top center for keyboard or
// slash actions that otherwise have no visible confirmation.
func (a *App) flash(icon, text string) {
	a.toast.icon = icon
	a.toast.text = text
	a.toast.at = a.now()
	a.toast.said = false
}

const toastFor = 1800 * time.Millisecond

func (a *App) toastHUD() {
	// It shows over a menu or a popover too, as the window waits for them.
	a.live(a.toastPill)
}

func (a *App) toastPill() {
	c := ui.Current()
	t := a.toast
	left := toastFor - a.now().Sub(t.at)
	if t.text == "" || left <= 0 {
		a.toast.text = ""
		return
	}
	// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
	if a.toast.timed != t.at {
		a.toast.timed = t.at
		c.After(left, a.touch)
	}
	if !a.toast.said {
		// What the pill shows, VoiceOver says, as macOS's HUDs do.
		c.Announce(t.text)
		a.toast.said = true
	}
	p := a.p
	ui.Row().Style(style.Position(style.Absolute), style.Top(barHeight+14), style.Left(0), style.Right(0), style.Justify(style.Center), style.ZIndex(40)).PassThrough(true).Children(func() {
		// TODO(mygo 1.0): .Background(p.InverseSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
		// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
		// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
		pill := ui.Row().Key("toast-hud").Style(a.enter(ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0), style.Y(-6)), style.Height(36), style.Padding(0, 16), style.Gap(8), style.Radius(12), style.Background(p.InverseSurface), style.Align(style.Center))
		elevation2(pill, p).Children(func() {
			if t.icon != "" {
				sym(t.icon, 14, p.InversePrimary)
			}
			// TODO(mygo 1.0): .TextColor(p.InverseOnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(t.text).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.InverseOnSurface))
		})
	})
}

// deleteDialog asks before a session is deleted, which cannot be undone.
func (a *App) deleteDialog() {
	if len(a.removing) > 0 {
		a.removeProjectDialog()
		return
	}
	open := a.deleting != ""
	if !open {
		return
	}
	var s proto.Session
	for _, x := range a.C.Sessions {
		if x.ID == a.deleting {
			s = x
		}
	}
	p := a.p
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	openS := a.openSig(&open)
	ui.DialogBase(openS, func(backdrop, panel ui.Element) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		backdrop.Style(style.Background(p.Scrim))
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(400)).Style(style.Padding(24)).Style(style.Radius(28)).Style(style.Background(p.SurfaceContainerHigh)).Label(locales.DeleteTitle(title(s)))
		elevation3(panel, p).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.DeleteTitle(title(s))).Style(style.FontSize(18), style.FontWeight(600), style.TextColor(p.OnSurface))
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.DeleteBody()).Style(style.FontSize(14), style.LineHeight(1.5), style.TextColor(p.OnSurfaceVariant), style.Margin(10, 0, 20, 0))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes a.deleting, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				a.button("delete-cancel", locales.Cancel(), "esc", false).Ref(a.autoFocus()).OnClick(func() {
					defer a.touch()
					a.deleting = ""
				})
				a.dangerButton("delete-ok", locales.Delete(), "").OnClick(func() {
					defer a.touch()
					a.do(a.C.Delete(s.ID))
					a.deleting = ""
				})
			})
		})
	})
	if !open {
		a.deleting = ""
	}
}

// removeProjectDialog asks before a project's sessions are all deleted.
func (a *App) removeProjectDialog() {
	open := true
	p := a.p
	n := len(a.removing)
	head := locales.RemoveProjectTitle(a.removingName)
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	openS := a.openSig(&open)
	ui.DialogBase(openS, func(backdrop, panel ui.Element) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		backdrop.Style(style.Background(p.Scrim))
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(style.Width(400)).Style(style.Padding(24)).Style(style.Radius(28)).Style(style.Background(p.SurfaceContainerHigh)).Label(head)
		elevation3(panel, p).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(head).Style(style.FontSize(18), style.FontWeight(600), style.TextColor(p.OnSurface))
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.RemoveProjectBody(n)).Style(style.FontSize(14), style.LineHeight(1.5), style.TextColor(p.OnSurfaceVariant), style.Margin(10, 0, 20, 0))
			ui.Row().Style(style.Gap(8), style.Justify(style.End)).Children(func() {
				// TODO(mygo 1.0): this handler changes open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				a.button("remove-cancel", locales.Cancel(), "esc", false).Ref(a.autoFocus()).OnClick(func() {
					defer a.touch()
					openS.Set(false)
				})
				a.dangerButton("remove-ok", locales.RemoveProject(), "").OnClick(func() {
					defer a.touch()
					for _, id := range a.removing {
						a.do(a.C.Delete(id))
					}
					openS.Set(false)
				})
			})
		})
	})
	if !open {
		a.removing, a.removingName = nil, ""
	}
}

// rename starts giving a session a title, in the sidebar or the bar.
func (a *App) rename(s proto.Session, in string) {
	a.renaming, a.renameIn, a.renameDraft = s.ID, in, title(s)
	a.renameFocus = true
}

// renameInput is a session's title being written: Enter keeps it, Esc
// does not.
func (a *App) renameInput(s proto.Session) ui.Element {
	p := a.p
	// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.renameDraft in a *ui.Signal and pass it
	// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	ti := a.textInput(&a.renameDraft)
	in := ti.
		OnTextKey(func(k ui.TextKey) bool {
			a.renameDraft = k.Text()
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				a.commitRename()
				return true
			}
			return false
		}).Ref(&a.renameField.el).Label(locales.Rename()).Style(style.TextColor(p.OnSurface), style.Grow(1), style.MinWidth(0), style.SingleLine(true))

	if a.renameFocus {
		a.renameField.Focus()
		ti.SetTextSelection(0, len([]rune(a.renameDraft)))
		a.renameFocus = false
	} else {
		// Made again with the window, the field has the focus back once
		// the window is made: what is not focused then was clicked away.
		ui.Current().After(100*time.Millisecond, func() {
			if a.renaming != "" && !a.renameFocus && !a.renameField.Focused() {
				a.commitRename() // clicking away keeps what was written
				a.touch()
			}
		})
	}
	return in
}

func (a *App) commitRename() {
	id, t := a.renaming, a.renameDraft
	a.renaming = ""
	for _, s := range a.C.Sessions {
		if s.ID == id && t != "" && t != title(s) {
			a.do(a.C.Rename(id, t))
		}
	}
}

// nextWaiting opens the next session that waits on the user, after the
// one shown, in the sidebar's order.
func (a *App) nextWaiting() {
	cur := ""
	if a.C.Current != nil {
		cur = a.C.Current.ID
	}
	ids := a.visibleSessions
	start := 0
	for i, id := range ids {
		if id == cur {
			start = i + 1
		}
	}
	for k := range ids {
		id := ids[(start+k)%len(ids)]
		if id == cur {
			continue
		}
		for _, s := range a.C.Sessions {
			if s.ID == id && a.state(s) == "wait" {
				a.do(a.C.Open(id))
				return
			}
		}
	}
}

// markSeen clears the mark of the session the user is looking at.
func (a *App) markSeen() {
	c := ui.Current()
	cur := a.C.Current
	if cur == nil {
		a.keptUnread = ""
		return
	}
	if a.keptUnread != "" && a.keptUnread != cur.ID {
		a.keptUnread = ""
	}
	// TODO(mygo 1.0): c.WindowActive() returns a ui.Reader[bool] in 1.0: read it with Get in a binding to follow it
	if c.WindowActive().Get() && !a.C.Busy && len(a.C.Approvals) == 0 && a.keptUnread != cur.ID {
		a.send(a.C.Seen(cur.ID))
	}
}

func (a *App) sessionMarkdown() string {
	var b strings.Builder
	if cur := a.C.Current; cur != nil {
		fmt.Fprintf(&b, "# %s\n\n", title(*cur))
	}
	for _, e := range a.C.Entries {
		switch e.Role {
		case client.User:
			if e.Text != "" {
				fmt.Fprintf(&b, "## User\n\n%s\n\n", e.Text)
			}
		case client.Assistant:
			if e.Text != "" {
				fmt.Fprintf(&b, "## Assistant\n\n%s\n\n", e.Text)
			}
		case client.Tool:
			line := e.Text
			if e.Detail != "" {
				line += " " + e.Detail
			}
			fmt.Fprintf(&b, "- `%s`\n", line)
		case client.Notice:
			if e.Text != "" {
				fmt.Fprintf(&b, "> %s\n\n", e.Text)
			}
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}
