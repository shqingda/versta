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

// webPane is a WKWebView of its own over the window's page: unlike a frame
// in it, it shows the sites that refuse frames, and nothing in it reaches
// the app. It is made when first needed. What is asked of it runs on the
// main thread, in order, with nobody waiting: the main thread may itself
// be waiting for the one who asks.
type webPane struct {
	w        *mygo.Window
	ops      chan func()
	download func(name string) string

	// Main thread only.
	main, web objc.ID
	ears      objc.ID // the web view's delegate
	frame     cgRect
	shown     bool
	asked     string
	// starting is a page having been asked for that has not answered: the
	// web view still has the address of the one before. err is why the last
	// did not come, failed its address.
	starting    bool
	err, failed string

	mu     sync.Mutex
	latest view.WebState
	news   chan struct{}
}

// thePane is whom the delegate, of which there is one, tells.
var thePane *webPane

func newWebPane(w *mygo.Window, changed func(view.WebState), download func(string) string) view.WebPane {
	p := &webPane{w: w, download: download, ops: make(chan func(), 256), news: make(chan struct{}, 1)}
	thePane = p
	go func() {
		for op := range p.ops {
			mygo.RunOnMain(op)
		}
	}()
	go func() {
		for range p.news {
			p.mu.Lock()
			st := p.latest
			p.mu.Unlock()
			changed(st)
		}
	}()
	return p
}

func (p *webPane) Load(address string, fresh bool) {
	p.ops <- func() {
		if fresh {
			p.drop()
		}
		if address == "" && p.web == 0 || !p.make() {
			return
		}
		p.asked, p.err, p.starting = address, "", false
		p.web.Send(sel("stopLoading"))
		if address == "" {
			address = "about:blank"
		}
		p.web.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), nsURL(address)))
	}
}

func (p *webPane) Step(how string) {
	p.ops <- func() {
		if p.web == 0 {
			return
		}
		switch how {
		case "back":
			p.web.Send(sel("goBack"))
		case "forward":
			p.web.Send(sel("goForward"))
		case "reload":
			if p.err != "" { // nothing has loaded to load again
				p.err = ""
				p.web.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), nsURL(p.failed)))
				return
			}
			p.web.Send(sel("reload"))
		case "stop":
			p.web.Send(sel("stopLoading"))
			p.starting = false
			p.tell()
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
		if p.web != 0 {
			p.web.Send(sel("setFrame:"), p.frame)
			p.web.Send(sel("setHidden:"), !p.shown)
		}
	}
}

// drop closes the web view, and its way back with it.
func (p *webPane) drop() {
	if p.web == 0 {
		return
	}
	web := p.web
	p.web = 0
	web.Send(sel("stopLoading"))
	for _, key := range watched {
		web.Send(sel("removeObserver:forKeyPath:"), p.ears, nsString(key))
	}
	web.Send(sel("setNavigationDelegate:"), uintptr(0))
	web.Send(sel("setUIDelegate:"), uintptr(0))
	web.Send(sel("removeFromSuperview"))
	web.Send(sel("release"))
}

// watched are the properties of the web view that make a WebState.
var watched = []string{"URL", "title", "loading", "canGoBack", "canGoForward"}

// find looks up the window's page, over which the web view goes.
func (p *webPane) find() bool {
	if p.main != 0 {
		return true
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

// make creates the web view over the window's page, where it was last placed.
func (p *webPane) make() bool {
	if p.web != 0 {
		return true
	}
	if !p.find() {
		return false
	}
	conf := class("WKWebViewConfiguration").Send(sel("new"))
	// As Safari says it: some sites give a web view that does not a lesser page.
	conf.Send(sel("setApplicationNameForUserAgent:"), nsString("Version/18.0 Safari/605.1.15"))
	web := class("WKWebView").Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), p.frame, conf)
	conf.Send(sel("release"))
	if web == 0 {
		return false
	}
	if p.ears == 0 {
		p.ears = webDelegate().Send(sel("new"))
	}
	web.Send(sel("setNavigationDelegate:"), p.ears)
	web.Send(sel("setUIDelegate:"), p.ears)
	web.Send(sel("setAllowsBackForwardNavigationGestures:"), true)
	web.Send(sel("setHidden:"), !p.shown)
	for _, key := range watched {
		web.Send(sel("addObserver:forKeyPath:options:context:"), p.ears, nsString(key), uint(0), uintptr(0))
	}
	const above = 1 // NSWindowAbove
	p.main.Send(sel("superview")).Send(sel("addSubview:positioned:relativeTo:"), web, above, p.main)
	p.web = web
	return true
}

// tell passes on what the web view shows now, the latest if it changes
// faster than it is heard.
func (p *webPane) tell() {
	st := view.WebState{
		Asked:   p.asked,
		Title:   goString(p.web.Send(sel("title"))),
		Back:    objc.Send[bool](p.web, sel("canGoBack")),
		Forward: objc.Send[bool](p.web, sel("canGoForward")),
		Loading: p.starting || objc.Send[bool](p.web, sel("isLoading")),
		Err:     p.err,
	}
	if u := p.web.Send(sel("URL")); u != 0 {
		st.URL = goString(u.Send(sel("absoluteString")))
	}
	p.mu.Lock()
	p.latest = st
	p.mu.Unlock()
	select {
	case p.news <- struct{}{}:
	default:
	}
}

func (p *webPane) fail(err objc.ID) {
	const cancelled, becameDownload = -999, 102
	code := objc.Send[int](err, sel("code"))
	if code == cancelled {
		return // by the next one, or by stop, which tells
	}
	p.starting = false
	if code != becameDownload {
		p.err, p.failed = goString(err.Send(sel("localizedDescription"))), p.asked
		if u := err.Send(sel("userInfo")).Send(sel("objectForKey:"), nsString("NSErrorFailingURLKey")); u != 0 {
			p.failed = goString(u.Send(sel("absoluteString")))
		}
	}
	p.tell()
}

// webDelegate is the class that hears the web view.
var webDelegate = sync.OnceValue(func() objc.ID {
	const allow, toDownload = 1, 2 // WKNavigationResponsePolicy
	c, err := objc.RegisterClass("VerstaWebDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("observeValueForKeyPath:ofObject:change:context:"), Fn: func(_ objc.ID, _ objc.SEL, _, _, _ objc.ID, _ uintptr) {
			if thePane.web != 0 {
				thePane.tell()
			}
		}},
		{Cmd: sel("webView:didStartProvisionalNavigation:"), Fn: func(_ objc.ID, _ objc.SEL, _, _ objc.ID) { thePane.starting, thePane.err = true, "" }},
		{Cmd: sel("webView:didCommitNavigation:"), Fn: func(_ objc.ID, _ objc.SEL, _, _ objc.ID) {
			thePane.starting = false
			thePane.tell()
		}},
		{Cmd: sel("webView:didFailProvisionalNavigation:withError:"), Fn: func(_ objc.ID, _ objc.SEL, _, _, err objc.ID) { thePane.fail(err) }},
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
