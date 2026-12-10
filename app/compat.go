package app

import (
	"fmt"
	"github.com/shqingda/stratum/client"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The window's view was written for MyGo's immediate-mode ui, which built
// every frame from the App's plain fields. MyGo 1.0 makes a view once and
// follows signals; the App keeps its plain fields, and the window is a
// ui.Dynamic that is made again whenever rev changes. Every handler and
// every frame from the kernel bumps rev (touch), as a frame did before.
// Dynamic keeps the keyboard focus in the element in the same place, so
// that a field being typed in keeps it.

func (a *App) touch() {
	if a.rev == nil {
		return
	}
	if !a.building && len(a.wantFocus) > 0 {
		// The elements asked for show now; the window made again would
		// give the focus back where it was.
		a.flushFocus()
	}
	if a.building {
		// What the making changed shows in the next one.
		if !a.touchAfter && a.ctx != nil {
			a.touchAfter = true
			a.ctx.After(0, func() {
				a.touchAfter = false
				a.touch()
			})
		}
		return
	}
	// A menu of a session gone or busy closes now, not as the window
	// it waits for is made.
	a.syncMenus()
	// A menu or a popover open is anchored to an element the window
	// would make again, and would close: the window waits for it.
	// A field writing with an input method would lose what it composes
	// if made again: the window waits for the text to be committed.
	if a.composing() {
		if a.held == nil && a.ctx != nil {
			a.held = a.ctx.After(30*time.Millisecond, func() {
				a.held = nil
				a.touch()
			})
		}
		return
	}
	if a.overlayOpen() {
		if a.menuRev != nil {
			a.menuRev.Set(a.menuRev.Peek() + 1)
		}
		if a.held == nil && a.ctx != nil {
			a.held = a.ctx.After(30*time.Millisecond, func() {
				a.held = nil
				a.touch()
			})
		}
		return
	}
	a.rev.Set(a.rev.Peek() + 1)
}

// Handle stands for an element that the App focuses by name, as Handle
// did: the element is the one made last, and Focus focuses it once the
// window is made.
type Handle struct {
	el   ui.Element
	want bool
}

// Focus gives the keyboard to the element, now if it shows, and once it
// shows otherwise.
func (h *Handle) Focus() {
	if h == nil {
		return
	}
	h.want = true
	if theApp != nil {
		theApp.wantFocus = append(theApp.wantFocus, h)
	}
}

// Valid reports whether the element shows.
func (h *Handle) Valid() bool { return h != nil && h.el.Valid() }

// Focused reports whether the element has the keyboard.
func (h *Handle) Focused() bool { return h != nil && h.el.Valid() && h.el.Focused() }

// FocusWithin reports whether the keyboard is in the element.
func (h *Handle) FocusWithin() bool { return h != nil && h.el.Valid() && h.el.FocusWithin() }

// theApp is the App whose window is shown, for Handle.Focus.
var theApp *App

// flushFocus focuses the elements asked for, after the window was made.
func (a *App) flushFocus() {
	hs := a.wantFocus
	a.wantFocus = nil
	// The last asked wins; those asked before it are done with.
	for i := len(hs) - 1; i >= 0; i-- {
		if h := hs[i]; h.want && h.el.Valid() {
			h.el.Focus()
			for _, h := range hs {
				h.want = false
			}
			break
		}
	}
	for _, h := range hs {
		if h.want {
			a.wantFocus = append(a.wantFocus, h)
		}
	}
	// An element made but not yet in the window takes it a moment later.
	if len(a.wantFocus) > 0 && a.focusTries < 10 && a.ctx != nil {
		a.focusTries++
		a.ctx.After(0, a.flushFocus)
	} else {
		a.focusTries = 0
	}
}

// hovered reports whether the pointer is over the element named key, as
// the element's OnHover last told, and follows it from now on.
func (a *App) hovered(key string, el ui.Element) bool {
	if a.hovers == nil {
		a.hovers = map[string]bool{}
	}
	el.OnHover(func(in bool) {
		if a.hovers[key] != in {
			a.hovers[key] = in
			a.touch()
		}
	})
	return a.hovers[key]
}

// strSig returns the signal a text field edits for the plain field *p:
// the field's value is given to the signal as the window is made, and the
// user's edits are written back into the field.
func (a *App) strSig(p *string) *ui.Signal[string] {
	if a.strs == nil {
		a.strs = map[*string]*ui.Signal[string]{}
	}
	if a.strWas == nil {
		a.strWas = map[*string]string{}
	}
	sig, ok := a.strs[p]
	a.strWas[p] = *p
	if !ok {
		sig = ui.NewSignal(*p).OwnedWrite()
		a.strs[p] = sig
	} else if sig.Peek() != *p {
		sig.Set(*p)
	}
	return sig
}

// boolSig is strSig for a plain bool, as what a popover or a switch shows.
func (a *App) boolSig(p *bool) *ui.Signal[bool] {
	if a.bools == nil {
		a.bools = map[*bool]*ui.Signal[bool]{}
	}
	sig, ok := a.bools[p]
	if p == nil {
		return nil
	}
	if a.boolWas == nil {
		a.boolWas = map[*bool]bool{}
	}
	a.boolWas[p] = *p
	if !ok {
		sig = ui.NewSignal(*p).OwnedWrite()
		a.bools[p] = sig
	} else if sig.Peek() != *p {
		sig.Set(*p)
	}
	return sig
}

// syncSignals writes what widgets changed in their signals back into the
// App's fields. It runs before the window is made again, and the signals
// are read here so that a change of one makes the window again.
func (a *App) syncSignals() {
	// What a control changed comes back into the field; what the app
	// changed since stays, and goes to the control as it is made.
	// Text comes back by its field's OnChange, which touches: read
	// untracked, typing in a popover does not make the window again.
	for p, sig := range a.strs {
		if v := sig.Peek(); v != a.strWas[p] {
			*p, a.strWas[p] = v, v
		}
	}
	for p, sig := range a.bools {
		get := sig.Get
		if a.quietP[p] {
			get = sig.Peek
		}
		if v := get(); v != a.boolWas[p] {
			*p, a.boolWas[p] = v, v
		}
	}
}

// The polls of the immediate-mode ui (Clicked, Hovered…) answered for an
// element of the frame before. An element is known across makings of the
// window by where it is made: the caller's line, and how many it made
// there before in this making.
type siteKey struct {
	scope any
	pc    uintptr
	n     int
}

func (a *App) site() siteKey {
	pc, _, _, _ := runtime.Caller(2)
	if a.siteN == nil {
		a.siteN = map[uintptr]int{}
	}
	a.siteN[pc]++
	return siteKey{scope: a.siteScope, pc: pc, n: a.siteN[pc]}
}

// events are what happened to the elements since the window was made.
type events struct {
	clicks, doubles map[siteKey]bool
	hover, press    map[siteKey]bool
}

func (a *App) evs() *events {
	if a.ev.clicks == nil {
		a.ev = events{clicks: map[siteKey]bool{}, doubles: map[siteKey]bool{}, hover: map[siteKey]bool{}, press: map[siteKey]bool{}}
	}
	return &a.ev
}

// clicked reports whether el was clicked since the window was last made.
func (a *App) clicked(el ui.Element) bool {
	k, ev := a.site(), a.evs()
	el.OnClick(func() {
		ev.clicks[k] = true
		a.touch()
	})
	if ev.clicks[k] {
		delete(ev.clicks, k)
		a.touch() // what the click changed shows in the next making
		return true
	}
	return false
}

// doubleClicked is clicked for a double click.
func (a *App) doubleClicked(el ui.Element) bool {
	k, ev := a.site(), a.evs()
	el.OnPointer(func(p ui.PointerEvent) {
		if p.Kind == ui.PointerPress && p.Clicks == 2 {
			ev.doubles[k] = true
			a.touch()
		}
	})
	if ev.doubles[k] {
		delete(ev.doubles, k)
		a.touch()
		return true
	}
	return false
}

// isHovered reports whether the pointer is over el.
func (a *App) isHovered(el ui.Element) bool {
	k, ev := a.site(), a.evs()
	el.OnHover(func(in bool) {
		if ev.hover[k] != in {
			ev.hover[k] = in
			a.touchSoon()
		}
	})
	return ev.hover[k]
}

// isPressed reports whether el is held down.
func (a *App) isPressed(el ui.Element) bool {
	k, ev := a.site(), a.evs()
	// Making the window again while the pointer holds the element would
	// take the press from it, and its click: the press shows by the
	// element's s.Pressed style, not here.
	_, _ = k, ev
	return false
}

// anim is a value on its way to a target, as AnimateTo kept one for an
// element: the window is made again each frame until it arrives.
type anim struct {
	from, to, val float32
	start         time.Time
	seen          bool
	// For animLive: the value shown by bindings, moved by tick.
	sig      *ui.Signal[float32]
	an       ui.Animation
	endTouch bool // make the window again once it arrives
}

// animLive returns a getter of the value named key on its way to target,
// for a binding (s.Width(func…), s.Opacity(func…)): it moves frame by
// frame without the window being made again. With endTouch, the window
// is made again once the value arrives, for what the making decides by
// it.
func (a *App) animLive(key string, target float32, an ui.Animation, endTouch bool) func() float32 {
	if a.anims == nil {
		a.anims = map[string]*anim{}
	}
	s := a.anims[key]
	if s == nil || s.sig == nil {
		v := target
		if s != nil {
			v = s.val
		}
		s = &anim{from: v, to: v, val: v, start: a.clock(), seen: true, sig: ui.NewSignal(v)}
		a.anims[key] = s
	}
	s.an, s.endTouch = an, endTouch
	if s.to != target {
		s.from, s.to, s.start = s.val, target, a.clock()
		if a.reduceMotion() || an.Duration <= 0 {
			s.from, s.val = target, target
		}
		a.tickSoon()
	}
	sig := s.sig
	return func() float32 { return sig.Get() }
}

// animLiveEl is animLive for a value of one element, made at the
// caller's line.
func (a *App) animLiveEl(key string, target float32, an ui.Animation, endTouch bool) func() float32 {
	k := a.site()
	return a.animLive(fmt.Sprint(k.scope, ":", k.pc, ":", k.n, ":", key), target, an, endTouch)
}

func (a *App) tickSoon() {
	if a.ticking || a.ctx == nil {
		return
	}
	a.ticking = true
	a.ctx.After(8*time.Millisecond, a.tick)
}

// tick moves the live values one frame.
func (a *App) tick() {
	a.ticking = false
	now := a.clock()
	moving, ended := false, false
	for key, s := range a.anims {
		if s.sig == nil {
			continue
		}
		if s.val == s.to {
			if s.sig.Peek() != s.val {
				s.sig.Set(s.val)
			}
			continue
		}
		t := float32(1)
		if s.an.Duration > 0 {
			t = float32(now.Sub(s.start)) / float32(s.an.Duration)
		}
		if t >= 1 {
			s.val = s.to
			ended = ended || s.endTouch
		} else {
			e := max(t, 0)
			if s.an.Ease != nil {
				e = s.an.Ease(e)
			}
			s.val = s.from + (s.to-s.from)*e
			moving = true
		}
		s.sig.Set(s.val)
		a.liveMoved(key, s.val)
	}
	if moving {
		a.tickSoon()
	}
	if ended {
		a.touch()
	}
}

// animTo returns the value named key on its way to target, as an
// element's AnimateTo did.
func (a *App) animTo(key string, target float32, an ui.Animation) float32 {
	if a.anims == nil {
		a.anims = map[string]*anim{}
	}
	s := a.anims[key]
	now := a.clock()
	if s == nil || a.reduceMotion() || an.Duration <= 0 {
		a.anims[key] = &anim{from: target, to: target, val: target, start: now, seen: true}
		return target
	}
	if s.to != target {
		s.from, s.to, s.start = s.val, target, now
	}
	t := float32(now.Sub(s.start)) / float32(an.Duration)
	if t >= 1 {
		s.val = s.to
		return s.val
	}
	if t < 0 {
		t = 0
	}
	e := t
	if an.Ease != nil {
		e = an.Ease(t)
	}
	s.val = s.from + (s.to-s.from)*e
	a.frameSoon()
	return s.val
}

// animEl is animTo for a value of one element, made at the caller's line.
func (a *App) animEl(key string, target float32, an ui.Animation) float32 {
	k := a.site()
	return a.animTo(fmt.Sprint(k.scope, ":", k.pc, ":", k.n, ":", key), target, an)
}

// jump puts the value named key at v at once.
func (a *App) jump(key string, v float32) {
	if a.anims == nil {
		a.anims = map[string]*anim{}
	}
	a.anims[key] = &anim{from: v, to: v, val: v, start: a.clock(), seen: true}
}

// frameSoon makes the window again in the next frame, for what moves.
func (a *App) frameSoon() {
	if a.frameAsked {
		return
	}
	a.frameAsked = true
	ui.Current().After(8*time.Millisecond, func() {
		a.frameAsked = false
		a.touch()
	})
}

// scrollAt returns the scroll state kept for the container made at the
// caller's line, so that a container made again shows what it showed.
func (a *App) scrollAt(key string) *ui.ScrollState {
	k := a.site()
	id := fmt.Sprint(k.scope, ":", k.pc, ":", k.n, ":", key)
	if a.scrolls == nil {
		a.scrolls = map[string]*ui.ScrollState{}
	}
	st := a.scrolls[id]
	if st == nil {
		st = ui.NewScrollState()
		a.scrolls[id] = st
	}
	return st
}

// scrollView is ui.ScrollView keeping its place across makings.
func (a *App) scrollView() ui.Element {
	k := a.site()
	id := fmt.Sprint(k.scope, ":", k.pc, ":", k.n)
	if a.scrolls == nil {
		a.scrolls = map[string]*ui.ScrollState{}
	}
	st := a.scrolls[id]
	if st == nil {
		st = ui.NewScrollState()
		a.scrolls[id] = st
	}
	return ui.ScrollView().TrackScroll(st).OnScroll(a.wheel)
}

// wheel notes when the wheel last scrolled, leaving the scroll to the
// containers.
func (a *App) wheel(ui.ScrollEvent) bool {
	a.wheelAt = a.clock()
	return false
}

// ListState is a list's place, kept by the App across makings of the
// window as ui.ListState was: the list is made again with each, and keeps
// its rows' place through its ScrollState.
type ListState struct {
	Key       func(i int) any
	FollowEnd bool
	sc        *ui.ScrollState
	el        *ui.ListElement[int, any]
	pending   []func(l *ui.ListElement[int, any])
	atEnd     bool // the list before was at its end
}

// list makes a list of n rows, row making row i, in the place st keeps.
func (a *App) list(st *ListState, n int, row func(i int)) *ui.ListElement[int, any] {
	rows := make([]int, n)
	for i := range rows {
		rows[i] = i
	}
	key := st.Key
	l := ui.List(rows, func(i int) any {
		if key != nil {
			return key(i)
		}
		return i
	}, func(i int, _ ui.ListRow) {
		// A row is made when the list lays it out, maybe after the
		// window: its elements are known by the row's key.
		scope, n := a.siteScope, a.siteN
		a.siteScope, a.siteN = listRow{st, rowKey(key, i)}, map[uintptr]int{}
		defer func() { a.siteScope, a.siteN = scope, n }()
		ui.Untrack(func() struct{} { row(i); return struct{}{} })
		a.autoFocusWanted()
	})
	if st.sc == nil {
		st.sc = ui.NewScrollState()
	}
	l.TrackScroll(st.sc)
	if st.FollowEnd {
		l.FollowEnd()
	}
	if st.el != nil && st.el.Valid() && st.el.LayoutBounds().H > 0 {
		st.atEnd = st.el.AtEnd()
	} else if st.el == nil {
		st.atEnd = true
	}
	st.el = l
	ps := st.pending
	st.pending = nil
	for _, fn := range ps {
		fn(l)
	}
	return l
}

// listRow is the scope of the elements of a list's row.
type listRow struct {
	st  *ListState
	key any
}

func rowKey(key func(int) any, i int) any {
	if key != nil {
		return key(i)
	}
	return i
}

// ScrollTo shows row i, in the list made next.
func (st *ListState) ScrollTo(i int, align s.Alignment) {
	st.pending = append(st.pending, func(l *ui.ListElement[int, any]) { l.ScrollTo(i, align) })
	if theApp != nil {
		theApp.touch()
	}
}

// ScrollToEnd shows the last row, in the list made next.
func (st *ListState) ScrollToEnd() {
	st.pending = append(st.pending, func(l *ui.ListElement[int, any]) { l.ScrollToEnd() })
	if theApp != nil {
		theApp.touch()
	}
}

// HoldPlace keeps the rows where they are as the list changes, which its
// ScrollState does across makings.
func (st *ListState) HoldPlace() {}

// AtEnd reports whether the list shows its last row, as the last frame
// showed it.
func (st *ListState) AtEnd() bool {
	if st.el == nil {
		return true
	}
	if !st.el.Valid() || st.el.LayoutBounds().H == 0 {
		// Made again and not yet laid out: where the one before was.
		return st.atEnd
	}
	return st.el.AtEnd()
}

// Visible returns the first and last rows the last frame showed.
func (st *ListState) Visible() (first, last int) {
	if st.el == nil {
		return -1, -1
	}
	return st.el.Visible()
}

// openSig returns the signal a dialog or popover made at the caller's line
// shows by, given what *open says as the window is made. A close by the
// dialog itself (Escape, the backdrop, a button's handler setting the
// signal) makes the window again with *open false, as the immediate-mode
// dialog wrote false into *open in the frame it closed.
func (a *App) openSig(open *bool) *ui.Signal[bool] {
	k := a.site()
	if a.opens == nil {
		a.opens, a.openWas = map[siteKey]*ui.Signal[bool]{}, map[siteKey]bool{}
	}
	sig := a.opens[k]
	if sig == nil {
		sig = ui.NewSignal(false).OwnedWrite()
		a.opens[k] = sig
	}
	if a.openWas[k] && !sig.Get() {
		*open = false
	}
	sig.Get()
	if sig.Peek() != *open {
	}
	sig.Set(*open)
	a.openWas[k] = *open
	return sig
}

// lastBounds returns where the element named key was laid out in the last
// frame, as an element made in it was, and keeps el for the next making:
// an element made just now is not laid out yet.
func (a *App) lastBounds(key string, el ui.Element) ui.Rect {
	if a.boundsEl == nil {
		a.boundsEl = map[string]ui.Element{}
	}
	if a.boundsAt == nil {
		a.boundsAt = map[string]ui.Rect{}
	}
	// One made again before it was laid out keeps the place it had.
	if prev, ok := a.boundsEl[key]; ok && prev.Valid() {
		if r := prev.LayoutBounds(); r.W > 0 || r.H > 0 {
			a.boundsAt[key] = r
		}
	}
	a.boundsEl[key] = el
	return a.boundsAt[key]
}

// siteSig returns a signal kept for the caller's line, holding v as the
// window is made: a control given it changes it, and its OnChange says so.
func siteSig[T comparable](a *App, v T) *ui.Signal[T] {
	k := a.site()
	if a.sigs == nil {
		a.sigs = map[siteKey]any{}
	}
	sig, _ := a.sigs[k].(*ui.Signal[T])
	if sig == nil {
		sig = ui.NewSignal(v).OwnedWrite()
		a.sigs[k] = sig
	}
	if sig.Peek() != v {
		sig.Set(v)
	}
	return sig
}

// toggle is a switch showing on; set takes what it is switched to.
func (a *App) switchFor(on bool, label string, set func(bool)) ui.Element {
	sig := siteSig(a, on)
	return ui.Switch(sig, "").Label(label).OnChange(func() {
		if v := sig.Peek(); v != on {
			set(v)
		}
		a.touch()
	})
}

// submitter is an input's OnSubmit that marks key submitted, for
// submitted to report once, as the window is made next.
func (a *App) submitter(key string) func() {
	return func() {
		if a.submits == nil {
			a.submits = map[string]bool{}
		}
		a.submits[key] = true
		a.touch()
	}
}

// submitted reports whether the input submitter(key) was given submitted.
func (a *App) submitted(key string) bool {
	if a.submits[key] {
		delete(a.submits, key)
		a.touch()
		return true
	}
	return false
}

// touchSoon makes the window again a moment from now, for what follows the
// pointer: made at once, as the pointer comes to a button to press it,
// the button would be made again under it.
func (a *App) touchSoon() {
	if a.soon != nil {
		a.soon()
	}
	if a.ctx == nil {
		a.touch()
		return
	}
	// Not on the heels of a scroll: the container made again would lose
	// the place the wheel just took it to, before the window showed it.
	wait := time.Duration(0)
	if d := a.clock().Sub(a.wheelAt); d < 150*time.Millisecond {
		wait = 150*time.Millisecond - d
	}
	a.soon = a.ctx.After(wait, func() {
		a.soon = nil
		a.touch()
	})
}

// quietSig is boolSig for what a menu or a popover shows by: as it opens
// and closes the window is not made again, which would make its anchor
// again under it; the field follows as the window is made next.
func (a *App) quietSig(p *bool) *ui.Signal[bool] {
	if p == nil {
		k := a.site()
		if a.siteBools == nil {
			a.siteBools = map[siteKey]*bool{}
		}
		if p = a.siteBools[k]; p == nil {
			p = new(bool)
			a.siteBools[k] = p
		}
	}
	if a.quietP == nil {
		a.quietP = map[*bool]bool{}
	}
	a.quietP[p] = true
	return a.boolSig(p)
}

// overlayOpen reports whether a menu or a popover shows, and brings what
// they show by into their fields.
func (a *App) overlayOpen() bool {
	open := false
	for p := range a.quietP {
		if sig := a.bools[p]; sig != nil {
			v := sig.Peek()
			switch {
			case v != a.boolWas[p]:
				*p, a.boolWas[p] = v, v
			case *p != v:
				// The app opened or closed it: the window waits on
				// the signal, so it goes there now.
				v = *p
				a.boolWas[p] = v
				sig.Set(v)
			}
			open = open || v
		}
	}
	return open
}

// clock is the window's clock: the tester's in tests.
func (a *App) clock() time.Time {
	if a.ctx != nil {
		return a.ctx.Now()
	}
	return time.Now()
}

// flushFocusNow focuses the elements asked for as the window was made,
// before the window gives the focus back where it was; those not yet
// able to take it wait for flushFocus.
func (a *App) flushFocusNow() {
	// The field that had the keyboard takes it back first: what the app
	// asked to focus comes after, and wins.
	if k := a.keepH; k != nil {
		a.keepH = nil
		if k.el.Valid() && len(a.wantFocus) == 0 {
			k.el.Focus()
		}
	}
	hs := a.wantFocus
	a.wantFocus = nil
	for i := len(hs) - 1; i >= 0; i-- {
		if h := hs[i]; h.want && h.el.Valid() {
			h.el.Focus()
			// Those asked before it give way; it waits for flushFocus,
			// as the window may give the focus back where it was.
			for _, o := range hs[:i] {
				o.want = false
			}
			break
		}
	}
	for _, h := range hs {
		if h.want {
			a.wantFocus = append(a.wantFocus, h)
		}
	}
}

// autoFocus is an element's Ref that gives it the focus as it first shows,
// as AutoFocus does: made again with the window, the element takes it only
// if it did not show as the window was made last.
func (a *App) autoFocus(to ...*Handle) *ui.Element {
	k := a.site()
	h := &Handle{}
	if len(to) > 0 {
		// A field with a handle is known by it, wherever it is made.
		h = to[0]
		k = siteKey{scope: h}
	}
	if a.seenNow == nil {
		a.seenNow = map[siteKey]bool{}
	}
	a.seenNow[k] = true
	if !a.seenPrev[k] {
		h.want = true
		a.wantFocus = append([]*Handle{h}, a.wantFocus...) // asked focus wins over it
	}
	return &h.el
}

// textInput is ui.TextInputBase over *p: made again with the window, it
// keeps the caret and the selection where the one made last had them.
func (a *App) textInput(p *string) *ui.TextInputElement {
	t := ui.TextInputBase(a.strSig(p))
	t.OnChange(a.touchText)
	t.OnKey(a.keyTouch)
	if a.inputs == nil {
		a.inputs = map[*string]*ui.TextInputElement{}
	}
	if prev := a.inputs[p]; prev != nil {
		if st, en := prev.TextSelection(); st >= 0 && en >= 0 {
			t.SetTextSelection(st, en)
		}
	}
	a.inputs[p] = t
	a.keepFocus(t.Element, p)
	return t
}

// textArea is textInput for ui.TextAreaBase.
func (a *App) textArea(p *string) *ui.TextAreaElement {
	t := ui.TextAreaBase(a.strSig(p))
	t.OnChange(a.touchText)
	t.OnKey(a.keyTouch)
	if a.areas == nil {
		a.areas = map[*string]*ui.TextAreaElement{}
	}
	if prev := a.areas[p]; prev != nil {
		if st, en := prev.TextSelection(); st >= 0 && en >= 0 {
			t.SetTextSelection(st, en)
		}
	}
	a.areas[p] = t
	a.keepFocus(t.Element, p)
	return t
}

// keepFocus has the input over *p take the focus back as the window is
// made again, if it had it: the window gives it back by where elements
// are, which a row made above the input moves.
func (a *App) keepFocus(el ui.Element, p *string) {
	el.OnFocus(func(in bool) {
		switch {
		case in:
			a.focusP = p
		case !a.building && a.focusP == p:
			a.focusP = nil
		}
	})
	if a.keepEls == nil {
		a.keepEls = map[*string]ui.Element{}
	}
	a.keepEls[p] = el
	if a.focusP == p {
		a.keepH = &Handle{el: el}
	}
}

// menuBuild is a menu's build reading menuRev: while it shows, what the
// app changes shows in it, the window waiting for it to close.
func (a *App) menuBuild(build func(m *ui.Menu)) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		if a.menuRev != nil {
			a.menuRev.Get()
		}
		build(m)
	}
}

// live makes what fn makes again as the app changes while it shows, in a
// popover the window waits for.
func (a *App) live(fn func()) {
	k := a.site()
	ui.Dynamic(func() {
		a.menuRev.Get()
		// Made again apart from the window, its elements are known in
		// a scope of their own.
		scope, n := a.siteScope, a.siteN
		a.siteScope, a.siteN = k, map[uintptr]int{}
		defer func() { a.siteScope, a.siteN = scope, n }()
		ui.Untrack(func() struct{} { fn(); return struct{}{} })
		a.flushFocusNow()
	})
}

// touchText brings what was typed into its field and makes the window again.
func (a *App) touchText() {
	for p, sig := range a.strs {
		if v := sig.Peek(); v != a.strWas[p] {
			*p, a.strWas[p] = v, v
		}
	}
	a.touch()
}

// checkFocusP forgets the field that had the keyboard if, as the window
// is about to be made again, it no longer has it.
func (a *App) checkFocusP() {
	if a.focusP == nil {
		return
	}
	if el, ok := a.keepEls[a.focusP]; ok && el.Valid() && !el.FocusWithin() {
		a.focusP = nil
	}
}

// post runs fn on the UI thread, as update does, and makes the window
// again after it.
func (a *App) post(fn func()) {
	a.update(func() {
		fn()
		a.touch()
	})
}

// autoFocusWanted has the elements asked for, made just now in a list's
// row as the list lays out, take the focus as they show.
func (a *App) autoFocusWanted() {
	for i := len(a.wantFocus) - 1; i >= 0; i-- {
		if h := a.wantFocus[i]; h.want && h.el.Valid() {
			h.el.AutoFocus()
			return
		}
	}
}

// keyTouch makes the window again after a key in a field, which its
// OnTextKey may have acted on.
func (a *App) keyTouch(ui.KeyEvent) bool {
	if a.ctx != nil {
		a.ctx.After(0, a.touch)
	}
	return false
}

// composing reports whether a field has text an input method composes.
func (a *App) composing() bool {
	if c := a.composerArea; c != nil && c.Valid() && c.Composing() {
		return true
	}
	for _, t := range a.inputs {
		if t.Valid() && t.Composing() {
			return true
		}
	}
	for _, t := range a.areas {
		if t.Valid() && t.Composing() {
			return true
		}
	}
	return false
}

// loopPhase returns a looping progress, 0 to 1 along ease every period,
// read from the clock: the window made again goes on where it was, not
// from the start, as a ui.Loop made with it would. The Loop only asks
// for the frames.
func loopPhase(period time.Duration, ease ui.Easing) func() float32 {
	c := ui.Current()
	l := ui.Loop(period, ui.Linear)
	return func() float32 {
		if l.Get() >= 1 && l.Settled() {
			return ease(1) // less motion: it rests
		}
		t := float32(c.Now().UnixNano()%int64(period)) / float32(period)
		return ease(t)
	}
}

// loopSince is loopPhase for the element made at key: its loop starts
// when the element first came, as a 0.x Loop keyed on it did, and goes on
// where it was when the window is made again.
func (a *App) loopSince(key string, period time.Duration, ease ui.Easing) func() float32 {
	c := ui.Current()
	l := ui.Loop(period, ui.Linear)
	if a.loopFrom == nil {
		a.loopFrom = map[string]time.Time{}
	}
	from, ok := a.loopFrom[key]
	if !ok {
		from = c.Now()
		a.loopFrom[key] = from
	}
	return func() float32 {
		if l.Get() >= 1 && l.Settled() {
			return ease(1)
		}
		d := c.Now().Sub(from) % period
		return ease(float32(d) / float32(period))
	}
}

// liveV reads the live value named key in a binding, which follows it.
func (a *App) liveV(key string) float32 {
	if s := a.anims[key]; s != nil && s.sig != nil {
		return s.sig.Get()
	}
	return 0
}

// liveMoved keeps the fields the making reads as the live values move.
func (a *App) liveMoved(key string, v float32) {
	switch key {
	case "side":
		a.side.sideOpen = v
	case "review":
		a.side.rvOpen = v
	}
}

// reveal shows an element by its group's hover or focus (Element.Group),
// fading, as a message's actions do: the window is not made again for
// the pointer. Shown is it shown anyway.
func reveal(shown bool) s.Attr {
	fade := ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 120 * time.Millisecond}})
	if shown {
		return s.Of(s.Opacity(1), fade)
	}
	return s.Of(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.FocusWithin(s.Opacity(1)), fade)
}

// enter is the attributes an element comes in from, with its transition,
// the first time it shows: made again with the window, as it is for any
// change, it shows where it was and comes in no more.
func (a *App) enter(an ui.Animation, from ...s.Attr) s.Attr {
	return a.enterOf(fmt.Sprint(a.site()), an, from...)
}

// enterAs is enter for an element made at the caller's line in place of
// another, as an icon for a state: what it is, key, comes in.
func (a *App) enterAs(key any, an ui.Animation, from ...s.Attr) s.Attr {
	return a.enterOf(fmt.Sprint(a.site(), key), an, from...)
}

func (a *App) enterOf(k string, an ui.Animation, from ...s.Attr) s.Attr {
	if a.entered == nil {
		a.entered = map[string]int{}
	}
	prev, seen := a.entered[k]
	a.entered[k] = a.gen
	if seen && prev >= a.gen-1 {
		return s.Of()
	}
	return s.Of(s.Enter(from...), ui.Animate(&ui.Transition{Opacity: true, Pose: true, Animation: an}))
}

// streamSrc returns the signal the reply being written shows by: as its
// text grows, the signal is set and the window is not made again
// (streamed), so the reply goes on coming in, fading, where it is.
func (a *App) streamSrc(e *client.Entry) *ui.Signal[string] {
	if a.streams == nil || a.streamKey != e.Key {
		a.streams = ui.NewSignal(e.Text)
		a.streamDone = ui.NewSignal(false)
		a.streamKey = e.Key
	} else if a.streams.Peek() != e.Text {
		a.streams.Set(e.Text)
	}
	return a.streams
}

// streamEnded reports whether what came ended the reply being written,
// and lets what it has still to show come in, as 0.x did: the window,
// which would make it again and show it whole at once, waits for it.
func (a *App) streamEnded() bool {
	if a.streams == nil || a.streamDone == nil || a.streamDone.Peek() || a.ctx == nil {
		return false
	}
	for _, e := range a.C.Entries {
		if e.Key != a.streamKey {
			continue
		}
		if !e.Done || e.Role != client.Assistant {
			return false
		}
		if a.streams.Peek() != e.Text {
			a.streams.Set(e.Text)
		}
		a.streamDone.Set(true)
		a.ctx.After(600*time.Millisecond, a.touch)
		return true
	}
	return false
}

// shape is what of the session the window shows, but for the text of the
// reply being written.
func (a *App) shape() string {
	c := a.C
	var b strings.Builder
	id := ""
	if c.Current != nil {
		id = c.Current.ID
	}
	fmt.Fprint(&b, id, len(c.Entries), len(c.Approvals), c.Busy, c.Phase, len(c.Turns), len(c.Sessions), len(c.Queued), c.Err)
	for _, e := range c.Entries {
		fmt.Fprint(&b, "|", e.Key, e.Role, e.Done, e.Failed, len(e.Steps), len(e.Tasks))
		if e.Role != client.Assistant || e.Done {
			fmt.Fprint(&b, len(e.Text), len(e.Output), e.Detail)
		}
	}
	return b.String()
}

// streamed reports whether what came changed only the reply being
// written, and shows it: the window need not be made again.
func (a *App) streamed(before string) bool {
	if a.streams == nil || a.shape() != before {
		return false
	}
	n := len(a.C.Entries)
	if n == 0 {
		return false
	}
	e := a.C.Entries[n-1]
	if e.Key != a.streamKey || e.Role != client.Assistant || e.Done {
		return false
	}
	if a.streams.Peek() != e.Text {
		a.streams.Set(e.Text)
	}
	return true
}
