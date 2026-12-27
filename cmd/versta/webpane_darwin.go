//go:build darwin

package main

import (
	_ "embed"
	"encoding/json"
	"slices"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/shqingda/versta/locales"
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
	marked   func(tab int, notes string, shot []byte)

	// Main thread only.
	main  objc.ID
	ears  objc.ID // the web views' delegate
	tabs  map[int]*webTab
	front int
	// picture is the web view a page is pictured in, while it is.
	picture objc.ID
	// agents are the pages agents work in, by session; see agent_page_darwin.go.
	agents    map[string]*agentPage
	agentEars objc.ID // their delegate
	frame     cgRect
	shown     bool
	// holes are where the window's page shows through, and is what is pressed.
	holes []webHole

	mu     sync.Mutex
	latest map[int]view.WebState
	news   chan struct{}
}

type webHole struct {
	cgRect
	corner float64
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
	marking     bool // the user marks the page, which may say what
}

// thePane is whom the delegate, of which there is one, tells.
var thePane *webPane

type desktopWebPane interface {
	view.WebPane
	SetWindow(*mygo.Window)
}

func newWebPane(w *mygo.Window, changed func(view.WebState), download func(string) string, marked func(int, string, []byte)) desktopWebPane {
	p := &webPane{w: w, download: download, marked: marked, ops: make(chan func(), 256), tabs: map[int]*webTab{}, latest: map[int]view.WebState{}, news: make(chan struct{}, 1)}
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

func (p *webPane) Place(x, y, w, h float64, holes []float64) {
	p.ops <- func() {
		p.shown = w > 0 && h > 0
		if !p.find() {
			return
		}
		if p.shown {
			b := objc.Send[cgRect](p.main, sel("bounds"))
			flipped := objc.Send[bool](p.main, sel("isFlipped"))
			in := func(x, y, w, h float64) cgRect {
				r := cgRect{cgPoint{b.Origin.X + x*b.Size.W, b.Origin.Y + y*b.Size.H}, cgSize{w * b.Size.W, h * b.Size.H}}
				if !flipped {
					r.Origin.Y = b.Origin.Y + b.Size.H - y*b.Size.H - r.Size.H
				}
				return objc.Send[cgRect](p.main.Send(sel("superview")), sel("convertRect:fromView:"), r, p.main)
			}
			p.frame, p.holes = in(x, y, w, h), nil
			for h := range slices.Chunk(holes, 5) {
				p.holes = append(p.holes, webHole{in(h[0], h[1], h[2], h[3]), h[4] * b.Size.W})
			}
		}
		p.lay()
	}
}

// lay shows the tab in front where the pane is, and hides the others.
func (p *webPane) lay() {
	for _, t := range p.tabs {
		if t.id == p.front && p.shown {
			t.web.Send(sel("setFrame:"), p.frame)
			p.cut(t.web)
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

// cut leaves the holes out of a web view that is where the pane is.
func (p *webPane) cut(web objc.ID) {
	layer := web.Send(sel("layer"))
	if len(p.holes) == 0 {
		layer.Send(sel("setMask:"), uintptr(0))
		return
	}
	whole := objc.Send[cgRect](web, sel("bounds"))
	path := class("NSBezierPath").Send(sel("bezierPathWithRect:"), whole).Send(sel("CGPath")).Send(sel("retain"))
	for _, h := range p.holes { // one by one, as a menu may stand over the composer
		r := objc.Send[cgRect](web, sel("convertRect:fromView:"), h.cgRect, web.Send(sel("superview")))
		corner := min(h.corner, r.Size.W/2, r.Size.H/2)
		hole := class("NSBezierPath").Send(sel("bezierPathWithRoundedRect:xRadius:yRadius:"), r, corner, corner)
		rest := subtractPath()(path, hole.Send(sel("CGPath")), false)
		path.Send(sel("release"))
		path = rest
	}
	// Its size and place change at once, as the web view's do.
	class("CATransaction").Send(sel("begin"))
	class("CATransaction").Send(sel("setDisableActions:"), true)
	mask := class("CAShapeLayer").Send(sel("layer"))
	mask.Send(sel("setFrame:"), whole)
	mask.Send(sel("setPath:"), path)
	path.Send(sel("release"))
	layer.Send(sel("setMask:"), mask)
	class("CATransaction").Send(sel("commit"))
}

var subtractPath = sync.OnceValue(func() (subtract func(path, from objc.ID, evenOdd bool) objc.ID) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	purego.RegisterLibFunc(&subtract, lib, "CGPathCreateCopyBySubtractingPath")
	return subtract
})

// around is how far from a hole a press is still for what is in it.
const around = 6

// webViewClass is a web view that lets go of what is pressed in a hole.
var webViewClass = sync.OnceValue(func() objc.ID {
	hitTest, mouseDown := sel("hitTest:"), sel("mouseDown:")
	// WKWebView's own, not the superclass's: watched is seen to by a class
	// put under this one, whose superclass this is.
	var own func(objc.ID, objc.SEL, cgPoint) objc.ID
	var press func(objc.ID, objc.SEL, objc.ID)
	lib, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		panic(err)
	}
	var implementation func(objc.Class, objc.SEL) uintptr
	purego.RegisterLibFunc(&implementation, lib, "class_getMethodImplementation")
	purego.RegisterFunc(&own, implementation(objc.GetClass("WKWebView"), hitTest))
	purego.RegisterFunc(&press, implementation(objc.GetClass("WKWebView"), mouseDown))
	// The point is two floats, which come as it does.
	c, err := objc.RegisterClass("VerstaWebView", objc.GetClass("WKWebView"), nil, nil, []objc.MethodDef{
		{Cmd: hitTest, Fn: func(self objc.ID, cmd objc.SEL, x, y float64) objc.ID {
			for _, h := range thePane.holes {
				if x >= h.Origin.X-around && x <= h.Origin.X+h.Size.W+around && y >= h.Origin.Y-around && y <= h.Origin.Y+h.Size.H+around {
					return 0
				}
			}
			return own(self, cmd, cgPoint{x, y})
		}},
		{Cmd: mouseDown, Fn: func(self objc.ID, cmd objc.SEL, event objc.ID) {
			go PagePressed.Emit(thePane.w, true)
			press(self, cmd, event)
		}},
	})
	if err != nil {
		panic(err)
	}
	return objc.ID(c)
})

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
		t.web.Send(sel("configuration")).Send(sel("userContentController")).Send(sel("removeAllScriptMessageHandlers"))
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
	if p.ears == 0 {
		p.ears = webDelegate().Send(sel("new"))
	}
	conf.Send(sel("userContentController")).Send(sel("addScriptMessageHandler:contentWorld:name:"), p.ears, marksWorld(), nsString("verstaMarks"))
	web := webViewClass().Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), p.frame, conf)
	conf.Send(sel("release"))
	if web == 0 {
		return nil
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

//go:embed annotate.js
var annotate string

// marksWorld is where the tools to mark a page run, apart from its scripts.
func marksWorld() objc.ID {
	return class("WKContentWorld").Send(sel("worldWithName:"), nsString("versta-marks"))
}

func (t *webTab) run(script string) {
	t.web.Send(sel("evaluateJavaScript:inFrame:inContentWorld:completionHandler:"), nsString(script), uintptr(0), marksWorld(), uintptr(0))
}

func (p *webPane) Mark(tab int, on bool) {
	words, _ := json.Marshal(map[string]string{
		"pick": locales.MarkPick(), "pen": locales.MarkPen(), "box": locales.MarkBox(), "text": locales.MarkText(),
		"undo": locales.Undo(), "close": locales.Close(), "done": locales.Done(),
	})
	p.ops <- func() {
		t := p.tabs[tab]
		if t == nil {
			go p.marked(tab, "", nil)
			return
		}
		t.marking = on
		if !on {
			t.run("globalThis.verstaMarks?.end()")
			return
		}
		t.run("(" + annotate + ")(" + string(words) + "); undefined")
		if win := t.web.Send(sel("window")); win != 0 {
			win.Send(sel("makeFirstResponder:"), t.web)
		}
	}
}

// maxMarks bounds what the tools say of the marks.
const maxMarks = 256 << 10

// hearMarks takes what the tools to mark a page say, while they are in use.
func (p *webPane) hearMarks(message objc.ID) {
	if !objc.Send[bool](message.Send(sel("frameInfo")), sel("isMainFrame")) {
		return
	}
	body := message.Send(sel("body"))
	if !objc.Send[bool](body, sel("isKindOfClass:"), class("NSString")) || objc.Send[uint](body, sel("length")) > maxMarks {
		return
	}
	var said struct {
		Type  string
		Notes json.RawMessage
	}
	if json.Unmarshal([]byte(goString(body)), &said) != nil {
		return
	}
	heard(message.Send(sel("webView")), func(t *webTab) {
		if !t.marking {
			return
		}
		t.marking = false
		if said.Type != "done" {
			go p.marked(t.id, "", nil)
			return
		}
		p.shoot(t.web, 0, pngImage, func(shot []byte) {
			t.run("globalThis.verstaMarks?.end()")
			go p.marked(t.id, string(said.Notes), shot)
		})
	})
}

// A page is pictured as a desktop window shows it, in the shape of the card.
const pictureWidth, pictureHeight = 1280, 816

// Shoot loads the page again, off the window's edge and as wide as a desktop
// window: beside the session it may be narrow, or show its middle.
func (p *webPane) Shoot(tab int, width float64, done func([]byte)) {
	p.ops <- func() {
		p.endPicture()
		t := p.tabs[tab]
		if t == nil || !p.shown || p.front != tab {
			go done(nil)
			return
		}
		at := t.web.Send(sel("URL"))
		if at == 0 {
			go done(nil)
			return
		}
		conf := class("WKWebViewConfiguration").Send(sel("new"))
		conf.Send(sel("setApplicationNameForUserAgent:"), nsString("Version/18.0 Safari/605.1.15"))
		conf.Send(sel("setMediaTypesRequiringUserActionForPlayback:"), ^uint(0)) // it is not to be heard
		frame := cgRect{cgPoint{-2 * pictureWidth, 0}, cgSize{pictureWidth, pictureHeight}}
		web := class("WKWebView").Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), frame, conf)
		conf.Send(sel("release"))
		if web == 0 {
			go done(nil)
			return
		}
		const below = -1 // NSWindowBelow
		p.main.Send(sel("superview")).Send(sel("addSubview:positioned:relativeTo:"), web, below, p.main)
		web.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), at))
		p.picture = web
		go p.awaitPicture(web, width, done)
	}
}

// awaitPicture takes the picture once the page is there and had a moment to
// draw, or gives it up when another is wanted or it takes too long.
func (p *webPane) awaitPicture(web objc.ID, width float64, done func([]byte)) {
	const step, settle, patience = 100 * time.Millisecond, time.Second, 15 * time.Second
	loaded := time.Duration(0)
	for waited := time.Duration(0); waited < patience; waited += step {
		time.Sleep(step)
		says := make(chan [2]bool, 1)
		p.ops <- func() {
			current := p.picture == web
			says <- [2]bool{current, current && objc.Send[bool](web, sel("isLoading"))}
		}
		now := <-says
		if !now[0] {
			done(nil)
			return
		}
		if now[1] {
			loaded = 0
		} else if loaded += step; loaded >= settle {
			break
		}
	}
	p.ops <- func() {
		if p.picture != web || loaded < settle {
			if p.picture == web {
				p.endPicture()
			}
			go done(nil)
			return
		}
		p.shoot(web, width, jpegImage, func(b []byte) {
			if p.picture == web {
				p.endPicture()
			}
			go done(b)
		})
	}
}

func (p *webPane) endPicture() {
	if p.picture == 0 {
		return
	}
	p.picture.Send(sel("stopLoading"))
	p.picture.Send(sel("removeFromSuperview"))
	p.picture.Send(sel("release"))
	p.picture = 0
}

const jpegImage, pngImage = 3, 4 // NSBitmapImageFileType

// shoot calls done, on the main thread, with a picture of what web shows, width
// points wide or as wide as it is.
func (p *webPane) shoot(web objc.ID, width float64, kind uint, done func([]byte)) {
	conf := class("WKSnapshotConfiguration").Send(sel("new"))
	if width > 0 {
		conf.Send(sel("setSnapshotWidth:"), class("NSNumber").Send(sel("numberWithDouble:"), width))
	}
	var block objc.Block
	block = objc.NewBlock(func(_ objc.Block, image, _ objc.ID) {
		defer block.Release()
		var b []byte
		if image != 0 {
			if tiff := image.Send(sel("TIFFRepresentation")); tiff != 0 {
				if bits := class("NSBitmapImageRep").Send(sel("imageRepWithData:"), tiff); bits != 0 {
					data := bits.Send(sel("representationUsingType:properties:"), kind, class("NSDictionary").Send(sel("dictionary")))
					if n := objc.Send[uint](data, sel("length")); data != 0 && n > 0 {
						b = make([]byte, n)
						data.Send(sel("getBytes:length:"), unsafe.Pointer(&b[0]), n)
					}
				}
			}
		}
		done(b)
	})
	web.Send(sel("takeSnapshotWithConfiguration:completionHandler:"), conf, block)
	conf.Send(sel("release"))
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
				t.starting, t.marking = false, false
				thePane.tell(t)
			})
		}},
		{Cmd: sel("webView:didFailProvisionalNavigation:withError:"), Fn: func(_ objc.ID, _ objc.SEL, web, _, err objc.ID) {
			heard(web, func(t *webTab) { thePane.fail(t, err) })
		}},
		{Cmd: sel("userContentController:didReceiveScriptMessage:"), Fn: func(_ objc.ID, _ objc.SEL, _, message objc.ID) { thePane.hearMarks(message) }},
		// A link to a new window opens here.
		{Cmd: sel("webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:"), Fn: func(_ objc.ID, _ objc.SEL, web, _, action, _ objc.ID) objc.ID {
			web.Send(sel("loadRequest:"), action.Send(sel("request")))
			return 0
		}},
		{Cmd: sel("webView:runOpenPanelWithParameters:initiatedByFrame:completionHandler:"), Fn: func(_ objc.ID, _ objc.SEL, web, params, _ objc.ID, done objc.Block) {
			chooseFiles(web, params, done)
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

// chooseFiles asks for the files a page's file field wants, over its window.
func chooseFiles(web, params objc.ID, done objc.Block) {
	win := web.Send(sel("window"))
	if win == 0 {
		answer(done, 0)
		return
	}
	done = done.Copy()
	panel := class("NSOpenPanel").Send(sel("openPanel"))
	panel.Send(sel("retain"))
	panel.Send(sel("setAllowsMultipleSelection:"), objc.Send[bool](params, sel("allowsMultipleSelection")))
	panel.Send(sel("setCanChooseDirectories:"), objc.Send[bool](params, sel("allowsDirectories")))
	var block objc.Block
	block = objc.NewBlock(func(_ objc.Block, response int) {
		defer block.Release()
		var urls objc.ID   // none: cancelled
		if response == 1 { // NSModalResponseOK
			urls = panel.Send(sel("URLs"))
		}
		answer(done, uintptr(urls))
		done.Release()
		panel.Send(sel("release"))
	})
	panel.Send(sel("beginSheetModalForWindow:completionHandler:"), win, block)
}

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
