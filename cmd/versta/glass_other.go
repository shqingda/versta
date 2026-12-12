//go:build !darwin

package main

import "github.com/egoist/mygo"

// systemGlass does nothing: only macOS has the system's Liquid Glass.
func systemGlass(*mygo.Window) {}
