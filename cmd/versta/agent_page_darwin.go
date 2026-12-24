//go:build darwin

package main

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/shqingda/versta/proto"
	"github.com/shqingda/versta/view"
)

// The pages agents work in: a web view for each session, past the window's
// edge, where it is drawn but not seen and takes no keys. It keeps nothing,
// has none of the user's sign-ins, and stays on this machine.

//go:embed agent_page.js
var agentPageScript string

//go:embed agent_errors.js
var agentErrorsScript string

const (
	agentWidth, agentHeight = 1280, 816
	// agentRest is how long a page nobody uses is kept.
	agentRest = 10 * time.Minute
	// agentLoad is how long a page may take to load.
	agentLoad = 15 * time.Second
)

type agentPage struct {
	step sync.Mutex // held for a step: an agent may ask for several at once
	web  objc.ID

	// Main thread only.
	loading bool
	err     string
	away    string // where the page wanted to go that is not on this machine
	used    time.Time
}

// wait runs fn on the main thread, after what was asked for before.
func (p *webPane) wait(fn func()) {
	done := make(chan struct{})
	p.ops <- func() { fn(); close(done) }
	<-done
}

func (p *webPane) Work(session string, job view.AgentJob, done func(view.AgentPage)) {
	go func() { done(p.work(session, job)) }()
}

func (p *webPane) work(session string, job view.AgentJob) view.AgentPage {
	var a *agentPage
	p.wait(func() {
		if a = p.agents[session]; a == nil && job.Action == proto.PageOpen {
			a = p.makeAgent(session)
		}
	})
	if a == nil {
		if job.Action == proto.PageOpen {
			return view.AgentPage{Err: "The browser could not start."}
		}
		return view.AgentPage{Err: "No page is open. Use open first."}
	}
	a.step.Lock()
	defer a.step.Unlock()
	gone := false
	p.wait(func() {
		if gone = p.agents[session] != a; gone {
			return
		}
		a.used, a.err, a.away = time.Now(), "", ""
		a.look(job.PageStep)
		if job.Action == proto.PageOpen {
			a.loading = true
			a.web.Send(sel("loadRequest:"), class("NSURLRequest").Send(sel("requestWithURL:"), nsURL(job.Address)))
		}
	})
	if gone {
		return view.AgentPage{Err: "The page was closed. Use open again."}
	}
	time.AfterFunc(agentRest+time.Second, func() { p.ops <- func() { p.restAgent(session, a) } })

	var out view.AgentPage
	var args []any
	switch job.Action {
	case proto.PageClick:
		args = []any{"click", job.Ref}
	case proto.PageType:
		args = []any{"type", job.Ref, job.Text}
	case proto.PagePress:
		args = []any{"press", job.Text}
	}
	if args != nil {
		var said struct{ Error string }
		said.Error = "The page did not answer."
		if answer, ok := p.ask(a, pageCall(args...), false); ok {
			said.Error = ""
			_ = json.Unmarshal([]byte(answer), &said)
		}
		if said.Error != "" {
			return view.AgentPage{Err: said.Error}
		}
	}
	p.settle(a, &out)
	if out.Err != "" {
		return out
	}
	state, ok := p.ask(a, pageCall("read"), false)
	if !ok {
		return view.AgentPage{Err: "The page does not answer: a script of it may be running without end."}
	}
	out.State = json.RawMessage(state)
	if errs, ok := p.ask(a, "globalThis.verstaErrors ? verstaErrors() : '[]'", true); ok {
		_ = json.Unmarshal([]byte(errs), &out.Errors)
	}
	if job.Action == proto.PageScreenshot {
		var r struct{ Text string }
		image := make(chan []byte, 1)
		p.wait(func() {
			// A picture has the screen's pixels, of which one a point is enough.
			scale := 1.0
			if win := a.web.Send(sel("window")); win != 0 {
				scale = max(1, objc.Send[float64](win, sel("backingScaleFactor")))
			}
			width := objc.Send[cgRect](a.web, sel("frame")).Size.W
			p.shoot(a.web, min(width, agentWidth)/scale, jpegImage, func(b []byte) { image <- b })
		})
		select {
		case out.Image = <-image:
		case <-time.After(10 * time.Second):
		}
		if len(out.Image) == 0 {
			return view.AgentPage{Err: "The page could not be pictured."}
		}
		// The picture says it all, but for what is wrong.
		var fields map[string]any
		if json.Unmarshal(out.State, &fields) == nil && json.Unmarshal(out.State, &r) == nil {
			delete(fields, "text")
			out.State, _ = json.Marshal(fields)
		}
	}
	return out
}

// settle waits until the page has loaded and has stopped changing, but not
// for one that always moves.
func (p *webPane) settle(a *agentPage, out *view.AgentPage) {
	const step, quiet, patience = 100 * time.Millisecond, 300, 2500 * time.Millisecond
	time.Sleep(step)
	for start := time.Now(); ; time.Sleep(step) {
		var loading bool
		p.wait(func() {
			loading, out.Err = a.loading, a.err
			if a.away != "" {
				out.Notes = []string{"The page tried to go to " + a.away + ", which is not on this machine: it stayed where it was."}
			}
		})
		if out.Err != "" || !loading {
			break
		}
		if time.Since(start) > agentLoad {
			out.Notes = append(out.Notes, "The page is still loading.")
			break
		}
	}
	for start := time.Now(); out.Err == "" && time.Since(start) < patience; time.Sleep(step) {
		still, ok := p.ask(a, "String(verstaPage.still() > "+jsonText(quiet)+")", false)
		if !ok || still == "true" {
			return
		}
	}
}

func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func pageCall(args ...any) string {
	list := jsonText(args)
	return "verstaPage.run(" + strings.TrimSuffix(strings.TrimPrefix(list, "["), "]") + ")"
}

// ask runs a script that makes a string, in the page's own world or the
// tools', and returns that.
func (p *webPane) ask(a *agentPage, script string, page bool) (string, bool) {
	type said struct {
		text string
		ok   bool
	}
	got := make(chan said, 1)
	p.ops <- func() {
		world := agentWorld()
		if page {
			world = class("WKContentWorld").Send(sel("pageWorld"))
		}
		var block objc.Block
		block = objc.NewBlock(func(_ objc.Block, v, _ objc.ID) {
			defer block.Release()
			if v == 0 || !objc.Send[bool](v, sel("isKindOfClass:"), class("NSString")) {
				got <- said{}
				return
			}
			got <- said{goString(v), true}
		})
		a.web.Send(sel("evaluateJavaScript:inFrame:inContentWorld:completionHandler:"), nsString(script), uintptr(0), world, block)
	}
	select {
	case s := <-got:
		return s.text, s.ok
	case <-time.After(8 * time.Second):
		return "", false
	}
}

func agentWorld() objc.ID {
	return class("WKContentWorld").Send(sel("worldWithName:"), nsString("versta-agent"))
}

// look sizes the page's window, and sets how it looks.
func (a *agentPage) look(step proto.PageStep) {
	if step.Width > 0 {
		w := float64(step.Width)
		a.web.Send(sel("setFrame:"), cgRect{cgPoint{-2 * w, 0}, cgSize{w, agentHeight}})
	}
	if step.Dark != nil {
		name := "NSAppearanceNameAqua"
		if *step.Dark {
			name = "NSAppearanceNameDarkAqua"
		}
		a.web.Send(sel("setAppearance:"), class("NSAppearance").Send(sel("appearanceNamed:"), nsString(name)))
	}
}

func (p *webPane) makeAgent(session string) *agentPage {
	if !p.find() {
		return nil
	}
	if p.agentEars == 0 {
		p.agentEars = agentDelegate().Send(sel("new"))
	}
	conf := class("WKWebViewConfiguration").Send(sel("new"))
	conf.Send(sel("setWebsiteDataStore:"), class("WKWebsiteDataStore").Send(sel("nonPersistentDataStore")))
	conf.Send(sel("setApplicationNameForUserAgent:"), nsString("Version/18.0 Safari/605.1.15"))
	conf.Send(sel("setMediaTypesRequiringUserActionForPlayback:"), ^uint(0))
	add := func(script string, world objc.ID) {
		s := class("WKUserScript").Send(sel("alloc")).Send(sel("initWithSource:injectionTime:forMainFrameOnly:inContentWorld:"), nsString(script), 0, true, world)
		conf.Send(sel("userContentController")).Send(sel("addUserScript:"), s)
		s.Send(sel("release"))
	}
	add(agentErrorsScript, class("WKContentWorld").Send(sel("pageWorld")))
	add(agentPageScript, agentWorld())
	frame := cgRect{cgPoint{-2 * agentWidth, 0}, cgSize{agentWidth, agentHeight}}
	web := class("WKWebView").Send(sel("alloc")).Send(sel("initWithFrame:configuration:"), frame, conf)
	conf.Send(sel("release"))
	if web == 0 {
		return nil
	}
	web.Send(sel("setNavigationDelegate:"), p.agentEars)
	web.Send(sel("setUIDelegate:"), p.agentEars)
	const below = -1 // NSWindowBelow
	p.main.Send(sel("superview")).Send(sel("addSubview:positioned:relativeTo:"), web, below, p.main)
	a := &agentPage{web: web}
	light := false
	a.look(proto.PageStep{Dark: &light})
	if p.agents == nil {
		p.agents = map[string]*agentPage{}
	}
	p.agents[session] = a
	return a
}

// restAgent lets go of a page that has not been used for long.
func (p *webPane) restAgent(session string, a *agentPage) {
	if p.agents[session] != a || time.Since(a.used) < agentRest {
		return
	}
	delete(p.agents, session)
	a.web.Send(sel("stopLoading"))
	a.web.Send(sel("setNavigationDelegate:"), uintptr(0))
	a.web.Send(sel("setUIDelegate:"), uintptr(0))
	a.web.Send(sel("removeFromSuperview"))
	a.web.Send(sel("release"))
}

func agentHeard(web objc.ID, fn func(*agentPage)) {
	for _, a := range thePane.agents {
		if a.web == web {
			fn(a)
			return
		}
	}
}

// agentDelegate is the class that hears the agents' web views.
var agentDelegate = sync.OnceValue(func() objc.ID {
	const cancel, allow = 0, 1 // WKNavigationActionPolicy
	const deny = 2             // WKPermissionDecision
	failed := func(web, err objc.ID) {
		const cancelled, interrupted = -999, 102
		agentHeard(web, func(a *agentPage) {
			a.loading = false
			if code := objc.Send[int](err, sel("code")); code != cancelled && code != interrupted {
				a.err = "The page did not load: " + goString(err.Send(sel("localizedDescription")))
			}
		})
	}
	c, err := objc.RegisterClass("VerstaAgentDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("webView:decidePolicyForNavigationAction:decisionHandler:"), Fn: func(_ objc.ID, _ objc.SEL, web, action objc.ID, decide objc.Block) {
			at := action.Send(sel("request")).Send(sel("URL"))
			frame := action.Send(sel("targetFrame"))
			if frame != 0 && !objc.Send[bool](frame, sel("isMainFrame")) || view.OnThisMachine(goString(at.Send(sel("absoluteString")))) {
				answer(decide, allow)
				return
			}
			agentHeard(web, func(a *agentPage) { a.away = goString(at.Send(sel("host"))) })
			answer(decide, cancel)
		}},
		{Cmd: sel("webView:didStartProvisionalNavigation:"), Fn: func(_ objc.ID, _ objc.SEL, web, _ objc.ID) {
			agentHeard(web, func(a *agentPage) { a.loading = true })
		}},
		{Cmd: sel("webView:didFinishNavigation:"), Fn: func(_ objc.ID, _ objc.SEL, web, _ objc.ID) {
			agentHeard(web, func(a *agentPage) { a.loading = false })
		}},
		{Cmd: sel("webView:didFailNavigation:withError:"), Fn: func(_ objc.ID, _ objc.SEL, web, _, err objc.ID) { failed(web, err) }},
		{Cmd: sel("webView:didFailProvisionalNavigation:withError:"), Fn: func(_ objc.ID, _ objc.SEL, web, _, err objc.ID) { failed(web, err) }},
		{Cmd: sel("webViewWebContentProcessDidTerminate:"), Fn: func(_ objc.ID, _ objc.SEL, web objc.ID) {
			agentHeard(web, func(a *agentPage) { a.loading, a.err = false, "The page crashed. Use open again." })
		}},
		// A link to a new window opens here.
		{Cmd: sel("webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:"), Fn: func(_ objc.ID, _ objc.SEL, web, _, action, _ objc.ID) objc.ID {
			web.Send(sel("loadRequest:"), action.Send(sel("request")))
			return 0
		}},
		{Cmd: sel("webView:requestMediaCapturePermissionForOrigin:initiatedByFrame:type:decisionHandler:"), Fn: func(_ objc.ID, _ objc.SEL, _, _, _ objc.ID, _ int, decide objc.Block) {
			answer(decide, deny)
		}},
	})
	if err != nil {
		panic(err) // a method's Go type has no Objective-C one
	}
	return objc.ID(c)
})
