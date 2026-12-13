//go:build darwin

package main

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// systemGlass lets w's page use the system's Liquid Glass: WebKit parses
// -apple-visual-effect (packages/ui/styles/glass.css) only in a web view with
// _useSystemAppearance on. That switch is private API: where a macOS has
// none, the page draws its own glass. Call it right after NewWindow, before
// the page's styles are read.
func systemGlass(w *mygo.Window) {
	mygo.RunOnMain(func() {
		if h := w.NativeHandle(); h != 0 {
			eachView(objc.ID(h).Send(objc.RegisterName("contentView")), func(v objc.ID) {
				set := objc.RegisterName("_setUseSystemAppearance:")
				if objc.Send[bool](v, objc.RegisterName("respondsToSelector:"), set) {
					v.Send(set, true)
				}
			})
		}
	})
}

// eachView calls fn for v and every view in it.
func eachView(v objc.ID, fn func(objc.ID)) {
	if v == 0 {
		return
	}
	fn(v)
	subs := v.Send(objc.RegisterName("subviews"))
	for i := range objc.Send[uint](subs, objc.RegisterName("count")) {
		eachView(subs.Send(objc.RegisterName("objectAtIndex:"), i), fn)
	}
}
