package app

import (
	"bytes"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
)

type previewState struct {
	url       string
	lastBytes int
	img       ui.ImageSource
	polled    bool
}

func (a *App) previewPane() {
	p := a.p
	st := &a.previewUI
	if !st.polled {
		st.polled = true
		a.do(a.C.ReadPreview())
	}
	if st.url == "" {
		if a.C.Preview != nil && a.C.Preview.URL != "" {
			st.url = a.C.Preview.URL
		} else {
			st.url = locales.PreviewUrlPlaceholder()
		}
	}

	// Address bar + actions
	// TODO(mygo 1.0): .BorderColor(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(44), s.NoShrink(true), s.Padding(0, 12), s.Gap(8), s.Align(s.Center), s.BorderColor(p.OutlineVariant), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.url in a *ui.Signal and pass it
		// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		inp := a.textInput(&st.url)
		inp.OnSubmit(func() {
			defer a.touch()
			a.do(a.C.OpenPreview(st.url))
		})
		inp.
			Placeholder(locales.PreviewUrlPlaceholder()).Key("preview-url").
			Style(s.PlaceholderColor(p.OnSurfaceVariant), s.Font("monospace"), s.FontSize(12.5), s.TextColor(p.OnSurface), s.SingleLine(true), s.Height(32), s.Padding(0, 12), s.Radius(16), s.Background(p.SurfaceContainerHighest), s.Grow(1), s.MinWidth(0))
		goBtn := a.iconButton("preview-go", "refresh", locales.Preview())
		goBtn.OnClick(func() {
			defer a.touch()
			a.do(a.C.OpenPreview(st.url))
		})
		extBtn := a.iconButton("preview-ext", "world", locales.OpenInBrowser())
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if a.clicked(extBtn) && a.openURL != nil {
			_ = a.openURL(st.url)
		}
	})

	snap := a.C.Preview
	if snap == nil || snap.URL == "" {
		emptyState(p, "world", locales.Preview(), locales.PreviewEmpty(), func() {
			a.button("preview-open-default", locales.Preview(), "", true).OnClick(func() {
				defer a.touch()
				a.do(a.C.OpenPreview(st.url))
			})
		})
		return
	}

	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(snap.Screenshot) > 0 && len(snap.Screenshot) != st.lastBytes {
		if src, err := ui.DecodeImage(bytes.Clone(snap.Screenshot)); err == nil {
			st.img = src
			st.lastBytes = len(snap.Screenshot)
		}
	}

	a.scrollView().Style(s.Grow(1), s.Padding(12)).Children(func() {
		ui.Column().Style(s.Gap(12)).Children(func() {
			// Status header
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				title := snap.Title
				if title == "" {
					title = snap.URL
				}
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.OnSurface), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if snap.Status > 0 {
					col := p.Plus
					if snap.Status >= 400 {
						col = p.Minus
					}
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("HTTP %d", snap.Status).Style(s.Font("monospace"), s.FontSize(11.5), s.TextColor(col))
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if snap.Error != "" {
				// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(snap.Error).Style(s.FontSize(12), s.TextColor(p.Minus)).Selectable()
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.img != nil {
				w, h := ui.ImageSize(st.img)
				dispW := max(200, a.reviewWidth()-28)
				dispH := dispW * 0.62
				if w > 0 && h > 0 {
					dispH = dispW * float32(h) / float32(w)
				}
				// TODO(mygo 1.0): .Size(dispW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Image(func() ui.ImageSource { return st.img }).Fit(ui.Contain).Key("preview-shot").Style(s.Width(dispW), s.Height(dispH), s.Radius(12))
			}

			// Console & Network section
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.PreviewConsole()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.OnSurface), s.Margin(4, 0, 0, 0))
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(snap.Console) == 0 && len(snap.Network) == 0 {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.PreviewNoErrors()).Style(s.FontSize(12.5), s.TextColor(p.OnSurfaceVariant))
			} else {
				group(p, func() {
					ui.Column().Style(s.Padding(10), s.Gap(6)).Children(func() {
						for i, ce := range snap.Console {
							col := p.Primary
							if ce.Level == "error" {
								col = p.Minus
							}
							line := fmt.Sprintf("[%s] %s", strings.ToUpper(ce.Level), ce.Text)
							if ce.Source != "" {
								line += fmt.Sprintf(" (%s:%d)", ce.Source, ce.Line)
							}
							// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(line).Key(fmt.Sprint("pc:", i)).Style(s.Font("monospace"), s.FontSize(12), s.TextColor(col)).Selectable()
						}
						for i, ne := range snap.Network {
							line := fmt.Sprintf("[HTTP %d] %s %s", ne.Status, ne.URL, ne.Error)
							// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(line).Key(fmt.Sprint("pn:", i)).Style(s.Font("monospace"), s.FontSize(12), s.TextColor(p.Minus)).Selectable()
						}
					})
				})
			}
		})
	})
}
