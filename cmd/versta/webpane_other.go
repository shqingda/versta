//go:build !darwin

package main

import (
	"github.com/egoist/mygo"
	"github.com/shqingda/versta/view"
)

func newWebPane(*mygo.Window, func(view.WebState), func(string) string) view.WebPane { return nil }
