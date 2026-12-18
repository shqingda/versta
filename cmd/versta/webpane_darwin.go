//go:build darwin

package main

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/shqingda/versta/view"
)

type (
	cgPoint struct{ X, Y float64 }
	cgSize  struct{ W, H float64 }
	cgRect  struct {
		Origin cgPoint
		Size   cgSize
	}
)

// webPane lays a WKWebView for each tab over the window's page: unlike a
// frame in it, they show the sites that refuse frames, and nothing in them
// reaches the app. One is made when its tab is first shown, and stays. What
// is asked of the pane runs on the main thread, in order, with nobody
// waiting: the main thread may itself be waiting for the one who asks.
type webPane struct {
	w        *mygo.Window
	ops      chan func()
	download func(name string) string

	// Main thread only.
	main  objc.ID
	ears  objc.ID // the web views' delegate
	tabs  map[int]*webTab
	front int
	frame cgRect
	shown bool

	mu     sync.Mutex
	latest map[int]view.WebState
	news   chan struct{}
}

type webTab struct {
	id    int
	web   objc.ID
	asked string
	// starting is a page having been asked for that has not answered: the
	// web view still has the address of the one before. err is why the last
	// did not come, failed its address.
	starting    bool
	err, failed string
}

// thePane is whom the delegate, of which there is one, tells.
var thePane *webPane

type desktopWebPane interface {
	view.WebPane
	SetWindow(*mygo.Window)
}

func newWebPane(w *mygo.Window, changed func(view.WebState), download func(string) string) desktopWebPane {
	p := &webPane{w: w, download: download, ops: make(chan func(), 256), tabs: map[int]*webTab{}, latest: map[int]view.WebState{}, news: make(chan struct{}, 1)}
	thePane = p
	go func() {
		for op := range p.ops {
			mygo.RunOnMain(op)
		}
	}()
	go func() {
		for range p.news {
			p.mu.Lock()
			latest := p.latest
			p.latest = map[int]view.WebState{}
			p.mu.Unlock()
			for _, st := range latest {
				changed(st)
			}
		}
	}()
	return p
}

// SetWindow attaches the host window on the main thread once NewWindow returns.
func (p *webPane) SetWindow(w *mygo.Window) { p.w = w }

func (p *webPane) Show(tab int, address string) {
	p.ops <- func() {
		p.front = tab
		if address != "" {
			p.load(tab, address)
		}
		p.lay()
	}
}

func (p *webPane) Load(tab int, address string) {
	p.ops <- func() { p.load(tab, address) }
}

func (p *webPane) load(tab int, address string) {
	t := p.tabs[tab]
	if t == nil {
		if t = p.make(tab); t == nil {
			return
		}
	}
	t.asked, t.err, t.starting = address, "", false
	t.web.Send(sel("stopLoading"))
	t.request(address)
}

func (t *webTab) request(address string) {
	t.web.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), nsURL(address)))
}

func (p *webPane) Step(how string) {
	p.ops <- func() {
		t := p.tabs[p.front]
		if t == nil {
			return
		}
		switch how {
		case "back":
			t.web.Send(sel("goBack"))
		case "forward":
			t.web.Send(sel("goForward"))
		case "reload":
			if t.err != "" { // nothing has loaded to load again
				t.err = ""
				t.request(t.failed)
				return
			}
			t.web.Send(sel("reload"))
		case "stop":
			t.web.Send(sel("stopLoading"))
			t.starting = false
			p.tell(t)
		}
	}
}

func (p *webPane) Place(x, y, w, h float64) {
	p.ops <- func() {
		p.shown = w > 0 && h > 0
		if !p.find() {
			return
		}
		if p.shown {
			b := objc.Send[cgRect](p.main, sel("bounds"))
			r := cgRect{cgPoint{b.Origin.X + x*b.Size.W, b.Origin.Y + y*b.Size.H}, cgSize{w * b.Size.W, h * b.Size.H}}
			if !objc.Send[bool](p.main, sel("isFlipped")) {
				r.Origin.Y = b.Origin.Y + b.Size.H - y*b.Size.H - r.Size.H
			}
			p.frame = objc.Send[cgRect](p.main.Send(sel("superview")), sel("convertRect:fromView:"), r, p.main)
		}
		p.lay()
	}
}

// lay shows the tab in front where the pane is, and hides the others.
func (p *webPane) lay() {
	for _, t := range p.tabs {
		if t.id == p.front && p.shown {
			t.web.Send(sel("setFrame:"), p.frame)
			t.web.Send(sel("setHidden:"), false)
			continue
		}
		// The keys go back to the window's page with it.
		if win := t.web.Send(sel("window")); win != 0 {
			r := win.Send(sel("firstResponder"))
			if r != 0 && objc.Send[bool](r, sel("isKindOfClass:"), class("NSView")) && objc.Send[bool](r, sel("isDescendantOf:"), t.web) {
				win.Send(sel("makeFirstResponder:"), p.main)
			}
		}
		t.web.Send(sel("setHidden:"), true)
	}
}

func (p *webPane) Close(tab int) {
	p.ops <- func() {
		t := p.tabs[tab]
		if t == nil {
			return
		}
		if p.front == tab {
			p.front = 0
			p.lay()
		}
		delete(p.tabs, tab)
		t.web.Send(sel("stopLoading"))
		for _, key := range watched {
			t.web.Send(sel("removeObserver:forKeyPath:"), p.ears, nsString(key))
		}
		t.web.Send(sel("setNavigationDelegate:"), uintptr(0))
		t.web.Send(sel("setUIDelegate:"), uintptr(0))
		t.web.Send(sel("removeFromSuperview"))
		t.web.Send(sel("release"))
	}
}

// watched are the properties of the web view that make a WebState.
var watched = []string{"URL", "title", "loading", "canGoBack", "canGoForward"}

// find looks up the window's page, over which the web view goes.
func (p *webPane) find() bool {
	if p.main != 0 {
		return true
	}
	if p.w == nil {
		return false
	}
	h := p.w.NativeHandle()
	if h == 0 {
		return false
	}
	eachView(objc.ID(h).Send(sel("contentView")), func(v objc.ID) {
		if p.main == 0 && objc.Send[bool](v, sel("isKindOfClass:"), class("WKWebView")) {
			p.main = v
		}
	})
	return p.main != 0
}

// make creates tab's web view over the window's page, hidden until laid.
func (p *webPane) make(tab int) *webTab {
	if !p.find() {
		return nil
	}
	conf := class("WKWebViewConfiguration").Send(sel("new"))
	// As Safari says it: some sites give a web view that does not a lesser page.
	conf.Send(sel("setApplicationNameForUserAgent:"), nsString("Version/18.0 Safari/605.1.15"))
	web := class("WKWebView").Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), p.frame, conf)
	conf.Send(sel("release"))
	if web == 0 {
		return nil
	}
	if p.ears == 0 {
		p.ears = webDelegate().Send(sel("new"))
	}
	web.Send(sel("setNavigationDelegate:"), p.ears)
	web.Send(sel("setUIDelegate:"), p.ears)
	web.Send(sel("setAllowsBackForwardNavigationGestures:"), true)
	web.Send(sel("setHidden:"), true)
	for _, key := range watched {
		web.Send(sel("addObserver:forKeyPath:options:context:"), p.ears, nsString(key), uint(0), uintptr(0))
	}
	const above = 1 // NSWindowAbove
	p.main.Send(sel("superview")).Send(sel("addSubview:positioned:relativeTo:"), web, above, p.main)
	t := &webTab{id: tab, web: web}
	p.tabs[tab] = t
	return t
}

// heard calls fn for the tab whose web view the delegate hears.
func heard(web objc.ID, fn func(*webTab)) {
	for _, t := range thePane.tabs {
		if t.web == web {
			fn(t)
			return
		}
	}
}

// tell passes on what a tab shows now, the latest if it changes
// faster than it is heard.
func (p *webPane) tell(t *webTab) {
	st := view.WebState{
		Tab:     t.id,
		Asked:   t.asked,
		Title:   goString(t.web.Send(sel("title"))),
		Back:    objc.Send[bool](t.web, sel("canGoBack")),
		Forward: objc.Send[bool](t.web, sel("canGoForward")),
		Loading: t.starting || objc.Send[bool](t.web, sel("isLoading")),
		Err:     t.err,
	}
	if u := t.web.Send(sel("URL")); u != 0 {
		st.URL = goString(u.Send(sel("absoluteString")))
	}
	p.mu.Lock()
	p.latest[t.id] = st
	p.mu.Unlock()
	select {
	case p.news <- struct{}{}:
	default:
	}
}

func (p *webPane) fail(t *webTab, err objc.ID) {
	const cancelled, becameDownload = -999, 102
	code := objc.Send[int](err, sel("code"))
	if code == cancelled {
		return // by the next one, or by stop, which tells
	}
	t.starting = false
	if code != becameDownload {
		t.err, t.failed = goString(err.Send(sel("localizedDescription"))), t.asked
		if u := err.Send(sel("userInfo")).Send(sel("objectForKey:"), nsString("NSErrorFailingURLKey")); u != 0 {
			t.failed = goString(u.Send(sel("absoluteString")))
		}
	}
	p.tell(t)
}

// webDelegate is the class that hears the web view.
var webDelegate = sync.OnceValue(func() objc.ID {
	const allow, toDownload = 1, 2 // WKNavigationResponsePolicy
	c, err := objc.RegisterClass("VerstaWebDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("observeValueForKeyPath:ofObject:change:context:"), Fn: func(_ objc.ID, _ objc.SEL, _, web, _ objc.ID, _ uintptr) { heard(web, thePane.tell) }},
		{Cmd: sel("webView:didStartProvisionalNavigation:"), Fn: func(_ objc.ID, _ objc.SEL, web, _ objc.ID) {
			heard(web, func(t *webTab) { t.starting, t.err = true, "" })
		}},
		{Cmd: sel("webView:didCommitNavigation:"), Fn: func(_ objc.ID, _ objc.SEL, web, _ objc.ID) {
			heard(web, func(t *webTab) {
				t.starting = false
				thePane.tell(t)
			})
		}},
		{Cmd: sel("webView:didFailProvisionalNavigation:withError:"), Fn: func(_ objc.ID, _ objc.SEL, web, _, err objc.ID) {
			heard(web, func(t *webTab) { thePane.fail(t, err) })
		}},
		// A link to a new window opens here.
		{Cmd: sel("webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:"), Fn: func(_ objc.ID, _ objc.SEL, web, _, action, _ objc.ID) objc.ID {
			web.Send(sel("loadRequest:"), action.Send(sel("request")))
			return 0
		}},
		{Cmd: sel("webView:decidePolicyForNavigationResponse:decisionHandler:"), Fn: func(_ objc.ID, _ objc.SEL, _, response objc.ID, decide objc.Block) {
			if objc.Send[bool](response, sel("canShowMIMEType")) {
				answer(decide, allow)
			} else {
				answer(decide, toDownload)
			}
		}},
		{Cmd: sel("webView:navigationResponse:didBecomeDownload:"), Fn: func(self objc.ID, _ objc.SEL, _, _, d objc.ID) { d.Send(sel("setDelegate:"), self) }},
		{Cmd: sel("webView:navigationAction:didBecomeDownload:"), Fn: func(self objc.ID, _ objc.SEL, _, _, d objc.ID) { d.Send(sel("setDelegate:"), self) }},
		{Cmd: sel("download:decideDestinationUsingResponse:suggestedFilename:completionHandler:"), Fn: func(_ objc.ID, _ objc.SEL, _, _, name objc.ID, done objc.Block) {
			answer(done, uintptr(class("NSURL").Send(sel("fileURLWithPath:"), nsString(thePane.download(goString(name))))))
		}},
	})
	if err != nil {
		panic(err) // a method's Go type has no Objective-C one
	}
	return objc.ID(c)
})

// answer calls the block WebKit waits for. Package objc calls only blocks
// made in Go; every block keeps its function after a pointer and two ints.
func answer(b objc.Block, with uintptr) {
	words := *(**[3]uintptr)(unsafe.Pointer(&b))
	purego.SyscallN(words[2], uintptr(b), with)
}

func sel(name string) objc.SEL  { return objc.RegisterName(name) }
func class(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func nsString(s string) objc.ID { return class("NSString").Send(sel("stringWithUTF8String:"), s) }
func nsURL(s string) objc.ID    { return class("NSURL").Send(sel("URLWithString:"), nsString(s)) }

func goString(s objc.ID) string {
	if s == 0 {
		return ""
	}
	return objc.Send[string](s, sel("UTF8String"))
}
