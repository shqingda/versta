package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
)

const (
	railWidth         = 76
	railExpandedWidth = 180
)

func (a *App) curRailWidth() float32 {
	if a.railExpanded {
		return railExpandedWidth
	}
	return railWidth
}

// activeNavPage returns the active top-level destination in the stage:
// "sessions", "automations", "mcp", or "settings".
func (a *App) activeNavPage() string {
	switch {
	case a.settingsOpen:
		if a.settingsPage == "mcp" && a.navPage == "mcp" {
			return "mcp"
		}
		return "settings"
	case a.automationsOpen:
		return "automations"
	case a.navPage == "mcp":
		return "mcp"
	default:
		return "sessions"
	}
}

func (a *App) setNavPage(page string) {
	switch page {
	case "automations":
		a.openAutomations()
	case "mcp":
		a.navPage = "mcp"
		a.settingsOpen = false
		a.automationsOpen = false
		a.quiet(a.C.ReadMCP())
		a.quiet(a.C.ReadHooks())
		a.quiet(a.C.ReadPlugins())
	case "settings":
		a.openSettings()
	default:
		a.navPage = ""
		a.settingsOpen = false
		a.automationsOpen = false
	}
}

// rail renders FlClash-style collapsible NavigationSidebar on the far left.
func (a *App) rail() {
	c := ui.Current()
	p := a.p
	active := a.activeNavPage()
	topPad := float32(10)
	// TODO(mygo 1.0): c.TitleBar() returns a ui.Reader[ui.TitleBar] in 1.0: read it with Get in a binding to follow it
	if tb := c.TitleBar().Get(); tb.Left > 0 {
		// Compact macOS traffic-light clearance matching FlClash.
		topPad = max(tb.Height, 36)
	}

	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	wTarget := a.curRailWidth()
	wF := a.animLive("rail-w", wTarget, animStandard, true)
	w := wF()
	showLabels := w > railWidth+24 || wTarget > railWidth+24
	labelOp := func() float32 {
		return max(0, min(1, (wF()-railWidth-24)/(railExpandedWidth-railWidth-24)))
	}

	// TODO(mygo 1.0): .Width(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.SurfaceContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Key("nav-rail").Style(s.Width(wF), s.NoShrink(true), s.Height(s.Fill), s.Background(p.SurfaceContainer), s.Padding(0, 10, 14, 10), s.Gap(4), s.Align(s.Stretch), s.Overflow(s.Clip)).Children(func() {
		// Window drag / compact traffic-light clearance
		ui.Box().Style(s.Width(s.Fill), s.Height(topPad), s.NoShrink(true)).DragWindow()

		// Expand / collapse toggle button aligned directly over rail icons
		toggleIcon, toggleTip := "layout-sidebar-left-expand", "展开导航"
		if locales.Sessions() != "会话" {
			toggleTip = "Expand navigation"
		}
		if a.railExpanded {
			toggleIcon, toggleTip = "layout-sidebar-left-collapse", "收起导航"
			if locales.Sessions() != "会话" {
				toggleTip = "Collapse navigation"
			}
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Margin(0, 0, 6, 0), s.Padding(0, 8), s.Align(s.Center)).Children(func() {
			toggle := ui.ButtonBase().Key("rail-toggle").Style(s.Width(40), s.Height(40), s.Radius(12), s.Align(s.Center), s.Justify(s.Center)).
				Label(toggleTip).Tooltip(toggleTip)
			m3Focus(toggle, p)
			m3State(toggle, p, s.Transparent, false)
			toggle.Children(func() { sym(toggleIcon, 21, p.OnSurfaceVariant) })
			// TODO(mygo 1.0): this handler changes a.railExpanded, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			toggle.OnClick(func() {
				defer a.touch()
				a.railExpanded = !a.railExpanded
			})
		})

		// New Session action row
		a.railRow("rail-fab", "plus", locales.NewSession(), locales.NewSession()+"  ⌘N", false, showLabels, labelOp, func() {
			a.setNavPage("sessions")
			a.do(a.C.NewSession())
		})

		// Primary destinations
		a.railRow("rail:sessions", "message", locales.Sessions(), locales.Sessions(), active == "sessions", showLabels, labelOp, func() {
			a.setNavPage("sessions")
		})
		a.railRow("rail:automations", "clock-play", locales.Automations(), locales.Automations(), active == "automations", showLabels, labelOp, func() {
			a.setNavPage("automations")
		})
		a.railRow("rail:mcp", "puzzle", locales.Extensions(), locales.Extensions(), active == "mcp", showLabels, labelOp, func() {
			a.setNavPage("mcp")
		})

		ui.Spacer()

		// Settings destination + subtle status only when connecting/disconnected
		a.railRow("rail:settings", "settings", locales.Settings(), locales.Settings(), active == "settings", showLabels, labelOp, func() {
			a.setNavPage("settings")
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.C.Phase != client.Ready {
			statusColor := p.Warning
			statusText := locales.Connecting()
			if a.C.Phase == client.Disconnected {
				statusColor = p.Error
				statusText = locales.Reconnect()
			}
			ui.Row().Key("rail-status").Style(s.Width(s.Fill), s.Height(28), s.Padding(0, 8), s.Gap(8), s.Align(s.Center)).
				Label(statusText).Tooltip(statusText).Children(func() {
				ui.Box().Style(s.Width(40), s.Height(28), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .Background(statusColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(statusColor))
				})
				if showLabels {
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(statusText).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true), s.Opacity(labelOp))
				}
			})
		}
	})
}

func (a *App) railRow(key, symbol, label, tip string, active, showLabels bool, labelOp func() float32, onClick func()) {
	p := a.p
	btn := ui.ButtonBase().Key(key).Style(s.Direction(s.Horizontal), s.Width(s.Fill), s.Height(44), s.Radius(12), s.Align(s.Center), s.Justify(s.Start), s.Overflow(s.Clip)).Label(label).Tooltip(tip)
	m3Focus(btn, p)
	base := s.Transparent
	if active {
		base = p.SurfaceContainerHighest
		if p.Dark {
			base = p.SurfaceContainerHigh
		}
	}
	m3State(btn, p, base, false)
	btn.OnClick(func() {
		defer a.touch()
		onClick()
	})
	btn.Children(func() {
		if active {
			// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(13), s.Width(3.5), s.Height(18), s.Radius(1.75), s.Background(p.Primary))
		}
		icCol, fg, weight := p.OnSurfaceVariant, p.OnSurfaceVariant, 450
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		if active {
			icCol, fg, weight = p.OnSurface, p.OnSurface, 600
		}
		ui.Box().Style(s.Margin(0, 0, 0, 8), s.Width(40), s.Height(44), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
			symHover(btn, symbol, 22, icCol, p.OnSurface)
		})
		if showLabels {
			// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Weight(weight)), s.TextColor(fg), s.GroupHover(s.TextColor(p.OnSurface)), s.Padding(0, 10, 0, 2), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Opacity(labelOp))
		}
	})
}
