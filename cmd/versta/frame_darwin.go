//go:build darwin

package main

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// fullFrameRate lets w's page draw as often as its display does: WebKit holds
// pages near 60 frames a second otherwise. The switch is private API: where a
// macOS has none, the page keeps that rate. Call it right after NewWindow.
func fullFrameRate(w *mygo.Window) {
	mygo.RunOnMain(func() {
		h := w.NativeHandle()
		preferences := objc.ID(objc.GetClass("WKPreferences"))
		list, set := objc.RegisterName("_features"), objc.RegisterName("_setEnabled:forFeature:")
		if h == 0 || preferences == 0 ||
			!objc.Send[bool](preferences, objc.RegisterName("respondsToSelector:"), list) ||
			!objc.Send[bool](preferences, objc.RegisterName("instancesRespondToSelector:"), set) {
			return
		}
		name := nsString("PreferPageRenderingUpdatesNear60FPSEnabled")
		features := preferences.Send(list)
		for i := range objc.Send[uint](features, objc.RegisterName("count")) {
			feature := features.Send(objc.RegisterName("objectAtIndex:"), i)
			if !objc.Send[bool](feature.Send(objc.RegisterName("key")), objc.RegisterName("isEqualToString:"), name) {
				continue
			}
			page := objc.GetClass("WKWebView")
			eachView(objc.ID(h).Send(objc.RegisterName("contentView")), func(v objc.ID) {
				if objc.Send[bool](v, objc.RegisterName("isKindOfClass:"), page) {
					v.Send(objc.RegisterName("configuration")).Send(objc.RegisterName("preferences")).Send(set, false, feature)
				}
			})
			return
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
