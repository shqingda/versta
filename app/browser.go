package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

// webPage is the page of a tab of the panel's browser: a *mygo.Page, or
// a test's.
type webPage interface {
	LoadURL(rawURL string) error
	GoBack()
	GoForward()
	Reload()
	Stop()
	EvalContext(ctx context.Context, code string) (any, error)
}

// TODO(mygo 1.0): Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)
// browser is a tab of the panel's browser, which the user and the agent
// share, as Claude's browser pane does. Its fields change on the UI
// thread, but for loads, which the page's events count from the main
// thread.
type browser struct {
	id      int
	page    webPage
	view    ui.NativeWebView // nil in tests
	capture func() ([]byte, error)
	destroy func()

	addr, shown, title string
	loading            bool
	back, forward      bool
	failed             string
	input              Handle
	viewHandle         Handle
	editing            bool // the address field has the focus

	mu    sync.Mutex
	loads int    // finished or failed loads
	err   string // the last failed load's
}

// agentShows is how long the toolbar says the agent is at work after its
// last action in the browser.
const agentShows = 3 * time.Second

// UseBrowser gives the panel's browser a way to make the web view of a
// tab: the window's, an untrusted page that only navigates and runs no Go;
// and wipe, which deletes what the browser's pages stored of the kinds
// asked (WebCookies, WebCache: the history is the app's own).
func (a *App) UseBrowser(newView func() (*mygo.WebView, error), wipe func(WebData) error) {
	a.clearWebData = wipe
	a.newBrowser = func() (*browser, error) {
		wv, err := newView()
		if err != nil {
			return nil, err
		}
		pg := wv.Page()
		b := &browser{page: pg, view: wv, capture: wv.CapturePage, destroy: wv.Destroy}
		edit := func(f func()) {
			if a.update != nil {
				a.post(f)
			}
		}
		history := func() {
			back, fwd := pg.CanGoBack(), pg.CanGoForward()
			edit(func() { b.back, b.forward = back, fwd })
		}
		pg.OnPageTitleUpdated(func(e *mygo.TitleEvent) {
			defer a.touch()
			e.PreventDefault() // the window keeps its own title
			t := e.Title
			edit(func() {
				b.title = t
				a.titleVisit(b.shown, t)
			})
		})
		pg.OnWillNavigate(func(e *mygo.NavigateEvent) {
			defer a.touch()
			if !webScheme(e.URL) {
				// Non-web schemes (mailto:, tel:, app links) are delegated to the host OS.
				e.PreventDefault()
				if a.openURL != nil {
					_ = a.openURL(e.URL)
				}
				return
			}
			edit(func() { b.loading, b.failed = true, "" })
		})
		pg.OnDidNavigate(func(u string) {
			defer a.touch()
			edit(func() {
				if !b.editing {
					b.addr = u
				}
				b.shown = u
			})
			go history()
		})
		pg.OnDidFinishLoad(func() {
			defer a.touch()
			b.mu.Lock()
			b.loads++
			b.mu.Unlock()
			edit(func() {
				b.loading = false
				a.recordVisit(b.shown, b.title)
			})
			go history()
		})
		pg.OnDidFailLoad(func(le *mygo.LoadError) {
			defer a.touch()
			b.mu.Lock()
			b.loads++
			b.err = le.Description
			b.mu.Unlock()
			edit(func() { b.loading, b.failed = false, le.Description })
		})
		// Downloads go to the Downloads folder or Settings location and appear
		// in the toolbar's Downloads list.
		pg.OnWillDownload(func(e *mygo.DownloadEvent) { a.willDownload(e) })
		pg.OnDownloadDone(func(d *mygo.Download) { a.downloadDone(d.URL, d.Path, d.Err) })
		// Target=_blank links open in a new tab.
		pg.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
			if req.UserInitiated && webScheme(req.URL) {
				u := req.URL
				edit(func() { a.newWebTab(u) })
			}
			return nil
		})
		return b, nil
	}
}

func webScheme(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "about" || u.Scheme == "blob" || u.Scheme == "data")
}

// addressTarget resolves Omnibox input into a URL, localhost/domain host, or search query.
func addressTarget(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case s == "":
		return ""
	case strings.Contains(s, "://") || strings.HasPrefix(s, "about:"):
		return s
	case !strings.ContainsAny(s, " \t"):
		host := s
		if i := strings.IndexAny(host, "/?#"); i >= 0 {
			host = host[:i]
		}
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.Trim(host, "[]")
		if host == "localhost" || strings.HasSuffix(host, ".localhost") || host == "::1" || strings.HasPrefix(host, "127.") && net.ParseIP(host) != nil {
			return "http://" + s
		}
		if strings.Contains(host, ".") {
			return "https://" + s
		}
	}
	return "https://www.google.com/search?q=" + url.QueryEscape(s)
}

// activeWeb is the tab in front, or nil before any.
func (a *App) activeWeb() *browser {
	if a.webActive < 0 || a.webActive >= len(a.webTabs) {
		return nil
	}
	return a.webTabs[a.webActive]
}

// newWebTab opens a tab in front, loading target unless it is empty.
func (a *App) newWebTab(target string) *browser {
	a.restoreWebTabs()
	if a.newBrowser == nil {
		return nil
	}
	b, err := a.newBrowser()
	if err != nil {
		a.webErr = err.Error()
		return nil
	}
	a.webSeq++
	b.id, a.webErr = a.webSeq, ""
	a.webTabs = append(a.webTabs, b)
	a.webActive = len(a.webTabs) - 1
	if target != "" {
		a.load(b, target)
	}
	return b
}

// openBrowser is the tab in front, made the first time it is needed.
func (a *App) openBrowser() *browser {
	a.restoreWebTabs()
	if b := a.activeWeb(); b != nil {
		return b
	}
	return a.newWebTab("")
}

func (a *App) load(b *browser, target string) {
	b.addr, b.loading, b.failed = target, true, ""
	if err := b.page.LoadURL(target); err != nil {
		b.loading, b.failed = false, err.Error()
		b.mu.Lock()
		b.err = err.Error()
		b.loads++
		b.mu.Unlock()
	}
}

// browse loads target in the tab in front.
func (a *App) browse(target string) {
	if b := a.openBrowser(); b != nil && target != "" {
		a.load(b, target)
	}
}

func (a *App) webTab(id int) int {
	for i, b := range a.webTabs {
		if b.id == id {
			return i
		}
	}
	return -1
}

// closeWebTab closes a tab and selects the adjacent tab (right, or left for the last).
func (a *App) closeWebTab(id int) bool {
	i := a.webTab(id)
	if i < 0 {
		return false
	}
	if d := a.webTabs[i].destroy; d != nil {
		d()
	}
	a.webTabs = append(a.webTabs[:i], a.webTabs[i+1:]...)
	if a.webActive > i || a.webActive >= len(a.webTabs) {
		a.webActive--
	}
	a.webActive = max(a.webActive, 0)
	return true
}

func (a *App) showBrowser() {
	a.rv.open, a.rv.tab = true, "preview"
}

func (a *App) browserShown() bool {
	return a.newBrowser != nil && a.rv.open && a.rv.tab == "preview"
}

func (a *App) browserFocused() bool {
	if !a.browserShown() {
		return false
	}
	if a.webInput.Focused() {
		return true
	}
	b := a.activeWeb()
	return b != nil && (b.input.Focused() || b.viewHandle.Focused())
}

// browserPane is the 浏览器 tab: Chrome/M3 persistent tab strip on top,
// left-aligned Omnibox toolbar below, and the page.
func (a *App) browserPane() {
	if a.newBrowser == nil {
		a.previewPane()
		return
	}
	p := a.p
	a.restoreWebTabs()
	b := a.activeWeb()
	if b == nil && a.webAddr == "" && a.C.Preview != nil {
		a.webAddr = a.C.Preview.URL
	}
	agent := !a.webAgent.IsZero() && a.now().Sub(a.webAgent) < agentShows
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	toolbar := ui.Row().Style(style.Height(44), style.NoShrink(true), style.Padding(0, 10), style.Gap(4), style.Align(style.Center), style.Background(p.SurfaceContainerLow))
	if len(a.webTabs) == 0 {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .BorderWidth is an attribute now: put s.BorderWidth(…) in the element's Style, given a signal or a function of the state
		toolbar.Style(style.BorderWidth(0, 0, 1, 0)).Style(style.BorderColor(p.OutlineVariant.Alpha(.6)))
	}
	toolbar.Children(func() {
		if a.webButton("web-back", "chevron-left", locales.Back(), b != nil && b.back) {
			b.page.GoBack()
		}
		if a.webButton("web-forward", "chevron-right", locales.Forward(), b != nil && b.forward) {
			b.page.GoForward()
		}
		if b != nil && b.loading {
			if a.webButton("web-stop", "x", locales.StopLoading(), true) {
				b.page.Stop()
				b.loading = false
			}
		} else if a.webButton("web-reload", "refresh", locales.Reload(), b != nil && b.shown != "") {
			b.loading, b.failed = true, ""
			b.page.Reload()
		}
		addr := &a.webAddr
		h := &a.webInput
		if b != nil {
			addr, h = &b.addr, &b.input
		}
		if a.webFocus {
			a.webFocus = false
			h.Focus()
		}
		omniboxBg := p.Surface
		if p.Dark {
			omniboxBg = p.SurfaceContainerHigh
		}
		// TODO(mygo 1.0): .Background(omniboxBg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		field := ui.Row().Style(style.Height(32), style.Radius(16), style.Background(omniboxBg), style.Grow(1), style.MinWidth(0), style.Margin(0, 4), style.Padding(0, 6, 0, 12), style.Gap(6), style.Align(style.Center))
		if agent || h.Focused() {
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			field.Style(style.BorderWidth(1), style.BorderColor(p.Primary.Alpha(.55)))
		}
		field.Children(func() {
			sym("search", 14, p.OnSurfaceVariant)
			sugg := a.addressSuggestions(b, *addr, h.Focused())
			if a.webSuggest >= len(sugg) {
				a.webSuggest = -1
			}
			chosen := a.webPick
			a.webPick = ""
			// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
			_ = a.textInput(addr).OnSubmit(a.submitter("omnibox")).
				Placeholder(locales.BrowserOmnibox()).
				OnTextKey(func(k ui.TextKey) bool {
					// History & omnibox suggestions: ↓ and ↑ pick one, Return opens it.
					switch {
					case k.Key == ui.KeyDown && k.Mods == 0 && len(sugg) > 0:
						a.webSuggest = (a.webSuggest + 1) % len(sugg)
					case k.Key == ui.KeyUp && k.Mods == 0 && len(sugg) > 0:
						a.webSuggest = (a.webSuggest + len(sugg)) % (len(sugg) + 1)
						if a.webSuggest == len(sugg) {
							a.webSuggest = len(sugg) - 1
						}
					case k.Key == ui.KeyEnter && a.webSuggest >= 0 && a.webSuggest < len(sugg):
						a.webPick = sugg[a.webSuggest].URL
					case k.Key == ui.KeyEscape && len(sugg) > 0:
						a.webSuggestOff = k.Text()
					default:
						if k.Key != ui.KeyEnter {
							a.webSuggest = -1
						}
						return false
					}
					return true
				}).Key("web-url").Ref(&h.el).
				Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Grow(1), style.MinWidth(0)).Label(locales.BrowserAddress())

			if b != nil {
				b.editing = h.Focused()
			}
			if pick := a.suggestionList(field, *addr, sugg); pick != "" {
				chosen = pick
			}
			wasFirstTab := b == nil && h.Focused()
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			switch {
			case chosen != "":
				*addr = chosen
				a.webSuggest, a.webSuggestOff = -1, chosen
				a.browse(chosen)
				if a.activeWeb() != nil {
					a.webAddr = ""
					if wasFirstTab {
						a.webFocus = true
					}
				}
			case a.submitted("omnibox"):
				a.webSuggest, a.webSuggestOff = -1, *addr
				a.browse(addressTarget(*addr))
				if a.activeWeb() != nil {
					a.webAddr = ""
					if wasFirstTab {
						a.webFocus = true
					}
				}
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if agent {
				// TODO(mygo 1.0): .Background(p.PrimaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(style.Height(22), style.Radius(11), style.Padding(0, 8), style.Background(p.PrimaryContainer), style.Align(style.Center), style.NoShrink(true)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.OnPrimaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.AgentBrowsing()).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.OnPrimaryContainer), style.SingleLine(true))
				})
			}
		})
		if len(a.webTabs) == 0 && a.webButton("web-new-tab", "plus", locales.NewTab(), true) {
			a.newWebTab("")
			a.webFocus = true
		}
		if a.webButton("web-ext", "external-link", locales.OpenInBrowser(), b != nil && b.shown != "" && a.openURL != nil) {
			_ = a.openURL(b.shown)
		}
		a.downloadsButton()
		a.webMoreMenu()
	})
	if len(a.webTabs) > 0 {
		a.webTabBar()
	}
	// The toolbar or the tab bar may have opened or closed a tab: the page
	// is the one in front now, never a destroyed one.
	b = a.activeWeb()
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case a.webErr != "":
		emptyState(p, "world", locales.Browser(), a.webErr, nil)
	case b == nil:
		emptyState(p, "world", locales.Browser(), locales.BrowserEmpty(), nil)
	default:
		if b.failed != "" {
			// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(b.failed).Style(style.FontSize(12), style.TextColor(p.Minus), style.Padding(8, 14), style.NoShrink(true)).Selectable()
		}
		if b.view != nil {
			ui.WebView(b.view).Key(fmt.Sprint("web-page:", b.id)).Ref(&b.viewHandle.el).Style(style.Grow(1))
		} else {
			ui.Column().Key("web-page").Ref(&b.viewHandle.el).Style(style.Grow(1)).Label(b.shown)
		}
	}
}

// webTabBar is the persistent Chrome/M3 top tab strip: active tab merges into
// p.Surface below, inactive tabs sit on p.SurfaceContainerHigh, and '+' sits beside tabs.
func (a *App) webTabBar() {
	p := a.p
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.OutlineVariant.Alpha(.6)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Height(38), style.NoShrink(true), style.Padding(5, 10), style.Gap(4), style.Align(style.Center), style.Background(p.SurfaceContainerLow), style.BorderColor(p.OutlineVariant.Alpha(.6)), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i, b := range a.webTabs {
			active := i == a.webActive
			title := b.title
			if title == "" {
				if u, err := url.Parse(b.shown); err == nil && u.Host != "" {
					title = u.Host
				} else {
					title = locales.NewTab()
				}
			}
			tab := ui.ButtonBase().Key(fmt.Sprint("web-tab:", b.id)).Style(style.Height(28), style.Grow(1), style.MinWidth(0), style.Radius(14), style.Padding(0, 6, 0, 10)).
				Label(title).Tooltip(b.shown)
			m3Focus(tab, p)
			if active {
				tabBg := p.Surface
				if p.Dark {
					tabBg = p.SurfaceContainerHigh
				}
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				tab.Style(style.Background(tabBg))
			} else {
				m3State(tab, p, style.Transparent, false)
			}
			tab.Children(func() {
				ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(6), style.Align(style.Center)).Children(func() {
					col := p.OnSurfaceVariant
					weight := 400
					if active {
						col, weight = p.OnSurface, 600
					}
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(title).Style(style.FontSize(13), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.SingleLine(true), style.Ellipsis("…"), style.Grow(1), style.MinWidth(0))
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					tab.Group()
					{
						x := ui.ButtonBase().Key(fmt.Sprint("web-tab-close:", b.id)).Style(style.Width(20), style.Height(20), style.Radius(10), style.Align(style.Center), style.Justify(style.Center), reveal(active)).
							Label(locales.CloseTab()).Tooltip(locales.CloseTab())
						m3Focus(x, p)
						m3State(x, p, style.Color{}, false)
						x.Children(func() { sym("x", 12, p.OnSurfaceVariant) })
						// TODO(mygo 1.0): this handler changes closing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						x.OnClick(func() {
							defer a.touch()
							a.closeWebTab(b.id)
						})
					}
				})
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if a.clicked(tab) {
				a.webActive = i
			}
		}
		if a.webButton("web-new-tab", "plus", locales.NewTab(), true) {
			a.newWebTab("")
			a.webFocus = true
		}
	})
}

// webButton is a Chrome/M3 toolbar icon button.
func (a *App) webButton(key, symbol, tip string, enabled bool) bool {
	bt := ui.ButtonBase().Key(key).Style(style.Width(30), style.Height(30), style.Radius(15), style.Align(style.Center), style.Justify(style.Center)).Label(tip).Tooltip(tip).Disabled(!enabled)
	col := a.p.OnSurfaceVariant.Alpha(.38)
	if enabled {
		m3Focus(bt, a.p)
		m3State(bt, a.p, style.Color{}, false)
		col = a.p.OnSurfaceVariant
	}
	bt.Children(func() { sym(symbol, 18, col) })
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return enabled && a.clicked(bt)
}

// BrowserDriver is the panel's browser for the agent's browser tool
// (preview.Driver): what it does shows in the panel.
func (a *App) BrowserDriver() *BrowserDriver { return &BrowserDriver{a: a} }

// BrowserDriver drives the panel's browser from the kernel's goroutines.
type BrowserDriver struct{ a *App }

var errNoBrowser = errors.New("the browser panel is not available on this system")

// onUI runs f on the UI thread and waits for it.
func (d *BrowserDriver) onUI(ctx context.Context, f func()) error {
	if d.a.update == nil {
		f()
		return nil
	}
	done := make(chan struct{})
	d.a.update(func() { f(); close(done) })
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// page shows the panel's browser and returns its tab in front, made if
// need be.
func (d *BrowserDriver) page(ctx context.Context) (*browser, error) {
	var b *browser
	err := d.onUI(ctx, func() {
		b = d.a.openBrowser()
		if b != nil {
			d.a.showBrowser()
		}
	})
	if err == nil && b == nil {
		err = errNoBrowser
	}
	return b, err
}

// current is the tab in front as it is, without showing the panel:
// reading a page does not take it from what the user looks at.
func (d *BrowserDriver) current(ctx context.Context) (*browser, error) {
	var b *browser
	if err := d.onUI(ctx, func() { b = d.a.openBrowser() }); err != nil {
		return nil, err
	}
	if b == nil {
		return nil, errNoBrowser
	}
	return b, nil
}

// wait returns after the page's next load, or its failure.
func (b *browser) wait(ctx context.Context, from int) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for {
		b.mu.Lock()
		n, err := b.loads, b.err
		b.mu.Unlock()
		if n != from {
			if err != "" {
				return errors.New(err)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return errors.New("the page did not finish loading in 20s")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (b *browser) mark() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.err = ""
	return b.loads
}

// Navigate loads url in the tab in front and waits for it.
func (d *BrowserDriver) Navigate(ctx context.Context, u string) error {
	b, err := d.page(ctx)
	if err != nil {
		return err
	}
	from := b.mark()
	if err := d.onUI(ctx, func() { d.a.load(b, u) }); err != nil {
		return err
	}
	return b.wait(ctx, from)
}

// Step goes back, forward or reloads, and waits for the page.
func (d *BrowserDriver) Step(ctx context.Context, step string) error {
	b, err := d.page(ctx)
	if err != nil {
		return err
	}
	from := b.mark()
	var refused error
	if err := d.onUI(ctx, func() {
		switch {
		case step == "back" && b.back:
			b.page.GoBack()
		case step == "forward" && b.forward:
			b.page.GoForward()
		case step == "reload" && b.shown != "":
			b.loading = true
			b.page.Reload()
		default:
			refused = errors.New("browser: no page to go " + step + " to")
		}
	}); err != nil {
		return err
	}
	if refused != nil {
		return refused
	}
	return b.wait(ctx, from)
}

// Eval runs JavaScript in the page in front.
func (d *BrowserDriver) Eval(ctx context.Context, js string) (any, error) {
	b, err := d.current(ctx)
	if err != nil {
		return nil, err
	}
	return b.page.EvalContext(ctx, js)
}

// Capture is a PNG of the page in front.
func (d *BrowserDriver) Capture(ctx context.Context) ([]byte, error) {
	b, err := d.page(ctx)
	if err != nil {
		return nil, err
	}
	if b.capture == nil {
		return nil, errNoBrowser
	}
	return b.capture()
}

// Tabs lists the tabs, without making one.
func (d *BrowserDriver) Tabs(ctx context.Context) ([]proto.BrowserTab, error) {
	var tabs []proto.BrowserTab
	err := d.onUI(ctx, func() {
		d.a.restoreWebTabs()
		for i, b := range d.a.webTabs {
			tabs = append(tabs, proto.BrowserTab{ID: b.id, URL: b.shown, Title: b.title, Active: i == d.a.webActive})
		}
	})
	return tabs, err
}

// OpenTab opens a tab in front, and waits for url to load in it.
func (d *BrowserDriver) OpenTab(ctx context.Context, u string) error {
	var b *browser
	if err := d.onUI(ctx, func() {
		if b = d.a.newWebTab(u); b != nil {
			d.a.showBrowser()
		}
	}); err != nil {
		return err
	}
	if b == nil {
		return errNoBrowser
	}
	if u == "" {
		return nil
	}
	return b.wait(ctx, 0)
}

// SelectTab brings a tab to the front.
func (d *BrowserDriver) SelectTab(ctx context.Context, id int) error {
	found := false
	if err := d.onUI(ctx, func() {
		if i := d.a.webTab(id); i >= 0 {
			d.a.webActive, found = i, true
			d.a.showBrowser()
		}
	}); err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("browser: no tab %d; tabs lists them", id)
	}
	return nil
}

// CloseTab closes a tab.
func (d *BrowserDriver) CloseTab(ctx context.Context, id int) error {
	found := false
	if err := d.onUI(ctx, func() { found = d.a.closeWebTab(id) }); err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("browser: no tab %d; tabs lists them", id)
	}
	return nil
}

// Acting shows the agent at work in the toolbar, for agentShows after
// its last action.
func (d *BrowserDriver) Acting() {
	if d.a.update == nil {
		return
	}
	d.a.update(func() { d.a.webAgent = d.a.now() })
	time.AfterFunc(agentShows+50*time.Millisecond, func() { d.a.update(func() {}) })
}

// restoreWebTabs opens the tabs the settings keep, once, the first time
// the browser shows or the agent uses it.
func (a *App) restoreWebTabs() {
	if a.webRestored || a.newBrowser == nil || a.C.Settings == nil {
		return
	}
	a.webRestored = true
	if len(a.webTabs) > 0 {
		return
	}
	set := a.C.Settings
	for _, u := range set.BrowserTabs {
		if a.newWebTab(u) == nil {
			break
		}
	}
	if set.BrowserTab >= 0 && set.BrowserTab < len(a.webTabs) {
		a.webActive = set.BrowserTab
	}
}

// saveWebTabs keeps the tabs' pages in the settings when they changed,
// once those the settings kept were opened.
func (a *App) saveWebTabs() {
	if !a.webRestored || a.C.Settings == nil {
		return
	}
	var urls []string
	active := 0
	for i, b := range a.webTabs {
		if b.shown == "" || b.shown == "about:blank" {
			continue
		}
		if i == a.webActive {
			active = len(urls)
		}
		urls = append(urls, b.shown)
	}
	s := *a.C.Settings
	if slices.Equal(s.BrowserTabs, urls) && s.BrowserTab == active {
		return
	}
	s.BrowserTabs, s.BrowserTab = urls, active
	a.do(a.C.SaveSettings(s))
}
