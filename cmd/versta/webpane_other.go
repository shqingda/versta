//go:build !darwin

package main

import (
	"github.com/egoist/mygo"
	"github.com/shqingda/versta/view"
)

type desktopWebPane interface {
	view.WebPane
	SetWindow(*mygo.Window)
}

func newWebPane(*mygo.Window, func(view.WebState), func(string) string, func(int, string, []byte)) desktopWebPane {
	return nil
}
