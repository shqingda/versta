//go:build !darwin

package main

import "github.com/egoist/mygo"

// systemGlass does nothing: only macOS has the system's Liquid Glass.
func systemGlass(*mygo.Window) {}

// fullFrameRate does nothing: only WebKit holds pages near 60 frames a second.
func fullFrameRate(*mygo.Window) {}
