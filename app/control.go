package app

import (
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
)

// ControlIndicator tells the user that the agent uses the computer, as
// Claude's computer use does: a pill floating at the top of the main
// display while a turn uses it, and esc, anywhere, to stop the turn. The
// pill lets the mouse through and keeps out of screenshots, so the agent
// neither clicks it nor sees it.
type ControlIndicator struct {
	// op keeps the window and the shortcut in the order asked; mu keeps
	// the state, which esc reads on the main thread.
	op   sync.Mutex
	mu   sync.Mutex
	on   bool
	held int
	stop func()
	// The window and the esc shortcut; tests put fakes in their place.
	show, hide func()
	bindEsc    func(fn func()) error
	unbindEsc  func()
}

const pillW, pillH = 340, 40

// ControlIndicator makes the indicator, on the window and the global
// shortcut of the system.
func (a *App) ControlIndicator() *ControlIndicator {
	ci := &ControlIndicator{}
	var win *mygo.Window
	ci.show = func() {
		if win == nil {
			win = mygo.NewWindow(mygo.WindowOptions{
				Title: locales.AgentUsingComputer(), Width: pillW, Height: pillH,
				Panel: true, Frameless: true, Transparent: true, Hidden: true, DisableResize: true,
				AlwaysOnTop: true, IgnoreMouseEvents: true, DisableShadow: false,
				CornerRadius: pillH / 2,
				Content:      ui.View(a.controlPill),
			})
			win.SetContentProtection(true)
		}
		wa := mygo.Screen.PrimaryDisplay().WorkArea
		win.SetPosition(wa.X+(wa.Width-pillW)/2, wa.Y+10)
		win.ShowInactive() // the app the agent uses keeps the keyboard
	}
	ci.hide = func() {
		if win != nil {
			win.Hide()
		}
	}
	ci.bindEsc = func(fn func()) error { return mygo.GlobalShortcut.Register("Escape", fn) }
	ci.unbindEsc = func() { mygo.GlobalShortcut.Unregister("Escape") }
	return ci
}

// Show shows the pill and takes esc to call stop.
func (ci *ControlIndicator) Show(stop func()) {
	ci.op.Lock()
	defer ci.op.Unlock()
	ci.mu.Lock()
	ci.on, ci.stop = true, stop
	held := ci.held
	ci.mu.Unlock()
	ci.show()
	if held == 0 {
		ci.bindEsc(ci.pressed)
	}
}

// Hide hides the pill and gives esc back.
func (ci *ControlIndicator) Hide() {
	ci.op.Lock()
	defer ci.op.Unlock()
	ci.mu.Lock()
	was, held := ci.on, ci.held
	ci.on, ci.stop = false, nil
	ci.mu.Unlock()
	if !was {
		return
	}
	ci.hide()
	if held == 0 {
		ci.unbindEsc()
	}
}

// Hold gives esc back while the agent itself presses it.
func (ci *ControlIndicator) Hold() (release func()) {
	ci.op.Lock()
	defer ci.op.Unlock()
	ci.mu.Lock()
	ci.held++
	first, on := ci.held == 1, ci.on
	ci.mu.Unlock()
	if first && on {
		ci.unbindEsc()
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			ci.op.Lock()
			defer ci.op.Unlock()
			ci.mu.Lock()
			ci.held--
			last, on := ci.held == 0, ci.on
			ci.mu.Unlock()
			if last && on {
				ci.bindEsc(ci.pressed)
			}
		})
	}
}

// pressed is esc: it stops the turns that use the computer.
func (ci *ControlIndicator) pressed() {
	ci.mu.Lock()
	stop := ci.stop
	ci.mu.Unlock()
	if stop != nil {
		go stop()
	}
}

// controlPill is the pill: a dot, what is going on, and the key that
// stops it.
func (a *App) controlPill() {
	c := ui.Current()
	set := a.settings()
	seed, ok := ParseSeedHex(set.SeedColor)
	if !ok {
		seed = defaultSeed
	}
	p := SeededPalette(seed, c.Theme().Dark, NormalizeColorStyle(set.ColorStyle), set.PureBlack)
	c.Root().Style(s.Background(s.Transparent))
	// TODO(mygo 1.0): .Background(p.InverseSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Grow(1), s.Gap(9), s.Align(s.Center), s.Padding(0, 16, 0, 15), s.Background(p.InverseSurface), s.Radius(pillH/2)).Children(func() {
		// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(p.Primary), s.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(p.InverseOnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.AgentUsingComputer()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.InverseOnSurface), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1))
		// TODO(mygo 1.0): .TextColor(p.InverseOnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(p.InverseOnSurface.Alpha(.28)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text("esc").Style(s.FontSize(11), s.FontWeight(500), s.TextColor(p.InverseOnSurface), s.Padding(1, 6), s.Radius(5), s.BorderWidth(1), s.BorderColor(p.InverseOnSurface.Alpha(.28)), s.SingleLine(true), s.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(p.InverseOnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.Stop()).Style(s.FontSize(12.5), s.TextColor(p.InverseOnSurface), s.SingleLine(true), s.NoShrink(true))
	})
}
