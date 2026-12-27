//go:build !darwin

package main

import "github.com/egoist/mygo"

// fullFrameRate does nothing: only WebKit holds pages near 60 frames a second.
func fullFrameRate(*mygo.Window) {}
