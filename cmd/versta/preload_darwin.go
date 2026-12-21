//go:build darwin

package main

import (
	"github.com/ebitengine/purego"
)

// preload has the system read in what making a web view asks it for on the
// main thread, the graphics renderers and the user's fonts, while that thread
// is still setting AppKit up. The answers are not used: the system keeps them.
func preload() {
	go func() {
		gl, err := purego.Dlopen("/System/Library/Frameworks/OpenGL.framework/OpenGL", purego.RTLD_LAZY)
		if err != nil {
			return
		}
		var query func(mask uint32, info *uintptr, count *int32) int32
		var destroy func(info uintptr) int32
		purego.RegisterLibFunc(&query, gl, "CGLQueryRendererInfo")
		purego.RegisterLibFunc(&destroy, gl, "CGLDestroyRendererInfo")
		var info uintptr
		var count int32
		if query(^uint32(0), &info, &count) == 0 && info != 0 {
			destroy(info)
		}
	}()
	go func() {
		text, err := purego.Dlopen("/System/Library/Frameworks/CoreText.framework/CoreText", purego.RTLD_LAZY)
		if err != nil {
			return
		}
		foundation, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY)
		if err != nil {
			return
		}
		var fonts func() uintptr
		var release func(uintptr)
		purego.RegisterLibFunc(&fonts, text, "CTFontManagerCopyAvailableFontURLs")
		purego.RegisterLibFunc(&release, foundation, "CFRelease")
		if list := fonts(); list != 0 {
			release(list)
		}
	}()
}
