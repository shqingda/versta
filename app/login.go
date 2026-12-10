package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/llm/auth"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

// signIns are the browser sign-ins the list offers, subscriptions first.
func signIns() []struct{ provider, method, symbol, title, sub string } {
	return []struct{ provider, method, symbol, title, sub string }{
		{"codex", "codex", "brand-openai", "Sign in with ChatGPT", locales.SignInChatGPTSub()},
		{"xai", "xai", "brand-x", locales.SignInXTitle(), "SuperGrok、X Premium+"},
		{"copilot", "copilot", "brand-github", "GitHub Copilot", locales.SignInCopilotSub()},
		{"kimi-coding", "kimi", "sparkles", "Kimi Code", locales.SignInKimiSub()},
		{"openrouter", "openrouter", "route", "OpenRouter", locales.SignInOpenRouterSub()},
	}
}

// keyProviders are the providers that take an API key.
func keyProviders() []auth.Provider {
	var out []auth.Provider
	for _, p := range auth.Providers {
		if p.KeyURL != "" {
			out = append(out, p)
		}
	}
	return out
}

// needsLogin is a kernel with no account yet: the window is the sign-in.
func (a *App) needsLogin() bool {
	return a.C.Accounts != nil && len(a.C.Accounts) == 0
}

func (a *App) onboarding() {
	p := a.p
	// TODO(mygo 1.0): .Background(p.SurfaceContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.SurfaceContainer)).Children(func() {
		ui.Row().Style(style.Height(barHeight), style.NoShrink(true)).DragWindow()
		a.scrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Align(style.Center), style.Padding(16, 24, 24, 24)).Children(func() {
				ui.Row().Style(style.Width(840), style.MaxWidth(style.Percent(100)), style.Wrap(true), style.Gap(28), style.Align(style.Start), style.Justify(style.Center)).Children(func() {
					ui.Column().Style(style.Width(300), style.Grow(1), style.MinWidth(240), style.Padding(8, 0, 0, 0)).Children(func() {
						// TODO(mygo 1.0): .Background(p.PrimaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Width(56), style.Height(56), style.Radius(18), style.Background(p.PrimaryContainer), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							brandMark(32, p.OnPrimaryContainer)
						})
						// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.OnboardingTitle()).Style(style.FontSize(24), style.FontWeight(650), style.LetterSpacing(-.4), style.TextColor(p.OnSurface), style.Margin(16, 0, 6, 0))
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(locales.OnboardingLead()).Style(style.FontSize(14), style.LineHeight(1.45), style.TextColor(p.OnSurfaceVariant), style.Margin(0, 0, 16, 0))
						// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Row().Style(style.Padding(10, 14), style.Gap(8), style.Radius(12), style.Background(p.SurfaceContainerLow), style.Align(style.Center)).Children(func() {
							sym("lock", 14, p.Primary)
							// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(locales.OnboardingKeychain()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.Grow(1), style.MinWidth(0))
						})
					})
					ui.Column().Style(style.Width(440), style.MaxWidth(style.Percent(100))).Children(func() { a.loginList() })
				})
			})
		})
	})
}

// loginList is the ways to sign in, with what the one under way needs.
func (a *App) loginList() {
	p := a.p
	s := a.C.SignIn
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Radius(18), style.Background(p.SurfaceContainerLow), style.Overflow(style.Clip)).Children(func() {
		for i, o := range signIns() {
			on := s != nil && s.Method == o.method
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if a.clicked(a.loginRow(i, "login:"+o.method, o.symbol, o.title, o.sub, on)) && !on {
				a.keyOpen = false
				a.do(a.C.Login(proto.Login{Provider: o.provider, Method: o.method}))
			}
			if on {
				a.loginWait(o.provider)
			}
		}
		// TODO(mygo 1.0): this handler changes a.keyOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		a.loginRow(len(signIns()), "login:key", "key", "API key", locales.ApiKeySub(), a.keyOpen).OnClick(func() {
			defer a.touch()
			a.keyOpen = !a.keyOpen
		})
		if a.keyOpen {
			a.keyForm()
		}
	})
}

func (a *App) loginRow(i int, key, symbol, title, sub string, on bool) ui.Element {
	p := a.p
	if i > 0 {
		// TODO(mygo 1.0): .Background(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Height(1), style.Background(p.OutlineVariant))
	}
	row := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.MinHeight(46), style.Align(style.Stretch)).Label(title)
	m3Focus(row, p)
	if on {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Style(style.Background(p.SecondaryContainer.Alpha(.45)))
	} else {
		m3State(row, p, style.Color{}, false)
	}
	row.Children(func() {
		left := float32(14)
		if on && symbol != "key" {
			// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(3), style.Background(p.Primary))
			left = 11
		}
		ui.Row().Style(style.Grow(1), style.Padding(7, 14, 7, left), style.Gap(12), style.Align(style.Center)).Children(func() {
			iconBg, iconFg := p.SurfaceContainerHigh, p.OnSurface
			if on {
				iconBg, iconFg = p.PrimaryContainer, p.OnPrimaryContainer
			}
			// TODO(mygo 1.0): .Background(iconBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(style.Width(36), style.Height(36), style.Radius(12), style.Background(iconBg), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
				sym(symbol, 18, iconFg)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(style.FontSize(14), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true))
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(sub).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"))
			})
			switch {
			case on && symbol != "key":
				slot(p, "run")
			case !on:
				sym("chevron-right", 16, p.OnSurfaceVariant)
			}
		})
	})
	return row
}

// loginWait says what the sign-in under way waits for.
func (a *App) loginWait(provider string) {
	c := ui.Current()
	p := a.p
	s := a.C.SignIn
	ui.Column().Style(style.Padding(4, 16, 16, 64), style.Gap(8)).Children(func() {
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case s.Err != "":
			// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.SignInFailed(s.Err)).Style(style.FontSize(13.5), style.TextColor(p.Minus)).Selectable()
		case s.Code != "":
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.DeviceCodeVisit(strings.TrimPrefix(s.CodeURL, "https://"))).Style(style.FontSize(13.5), style.TextColor(p.OnSurfaceVariant)).Selectable()
			ui.Row().Style(style.Gap(6)).Children(func() {
				for _, r := range s.Code {
					if r == '-' {
						// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text("-").Style(style.FontSize(17), style.Font("monospace"), style.TextColor(p.OnSurfaceVariant), style.Width(10), style.TextAlign(style.Center), style.AlignSelf(style.Center))
						continue
					}
					// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(style.Width(28), style.Height(36), style.Radius(8), style.Background(p.SurfaceContainerHigh), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(string(r)).Style(style.FontSize(17), style.FontWeight(600), style.Font("monospace"), style.TextColor(p.OnSurface))
					})
				}
			})
		case s.URL != "":
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.SignInBrowserOpened()).Style(style.FontSize(13.5), style.TextColor(p.OnSurfaceVariant))
		default:
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.OpeningBrowser()).Style(style.FontSize(13.5), style.TextColor(p.OnSurfaceVariant))
		}
		ui.Row().Style(style.Gap(8)).Children(func() {
			if s.Code != "" && s.Err == "" {
				a.barButton("login-copy", "copy", locales.CopyCode(), func() {}).OnClick(func() {
					defer a.touch()
					c.WriteClipboard(s.Code)
				})
			}
			if s.URL != "" && s.Code == "" && s.Err == "" && s.Method == "codex" {
				a.button("login-device", locales.UseDeviceCode(), "", false).OnClick(func() {
					defer a.touch()
					a.do(a.C.Login(proto.Login{Provider: provider, Method: s.Method, Device: true}))
				})
			}
			label := locales.Cancel()
			if s.Err != "" {
				label = locales.Ok()
			}
			a.ghost("login-cancel", label).OnClick(func() {
				defer a.touch()
				a.do(a.C.CancelLogin())
			})
		})
	})
}

// keyForm takes an API key for a provider.
func (a *App) keyForm() {
	p := a.p
	providers := keyProviders()
	if a.keyProvider == "" {
		a.keyProvider = providers[0].ID
	}
	name := a.keyProvider
	for _, kp := range providers {
		if kp.ID == a.keyProvider {
			name = kp.Name
		}
	}
	s := a.C.SignIn
	ui.Column().Style(style.Padding(4, 16, 16, 64), style.Gap(10)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			a.barButton("key-provider", "selector", name, func() {}).Style(style.NoShrink(true)).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
				for _, kp := range providers {
					// TODO(mygo 1.0): this handler changes a.keyProvider, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					m.Item(kp.Name).ID("key:" + kp.ID).Checked(kp.ID == a.keyProvider).OnClick(func() {
						defer a.touch()
						a.keyProvider = kp.ID
					})
				}
			}), a.menuOptions(&a.keyMenu))
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.key in a *ui.Signal and pass it
			// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			a.textInput(&a.key).Password(true).Placeholder(locales.PasteKey()).Label("API key").Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Grow(1), style.MinWidth(0), style.Height(34), style.Radius(10), style.Background(p.SurfaceContainerHighest), style.Padding(0, 12))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if s != nil && s.Method == "" && s.Err != "" {
			// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.KeySaveFailed(s.Err)).Style(style.FontSize(13.5), style.TextColor(p.Minus)).Selectable()
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			b := a.button("key-save", locales.Save(), "", true)
			b.Disabled(strings.TrimSpace(a.key) == "" || s != nil && s.Method == "" && s.Err == "")
			// TODO(mygo 1.0): this handler changes a.key, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			b.OnClick(func() {
				defer a.touch()
				cmds, err := a.C.Login(proto.Login{Provider: a.keyProvider, Key: a.key})
				a.key = ""
				a.do(cmds, err)
			})
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.KeyCreateAt(keyURL(providers, a.keyProvider))).Style(style.FontSize(13), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0)).Selectable()
		})
	})
}

func keyURL(providers []auth.Provider, id string) string {
	for _, kp := range providers {
		if kp.ID == id {
			return strings.TrimPrefix(kp.KeyURL, "https://")
		}
	}
	return ""
}

func (a *App) ghost(key, label string) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(32), style.Padding(0, 12), style.Radius(16), style.Align(style.Center)).Label(label)
	m3Focus(b, p)
	m3State(b, p, style.Color{}, false)
	b.Children(func() {
		// TODO(mygo 1.0): .TextColor(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.Primary), style.SingleLine(true))
	})
	return b
}
