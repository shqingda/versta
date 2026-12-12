package main

import (
	"github.com/egoist/mygo"
	"testing"
)

func TestMenuActions(t *testing.T) {
	keys := map[string]string{}
	var check func(*mygo.MenuItem)
	check = func(item *mygo.MenuItem) {
		if item.ID != "" {
			if item.Label == "" || item.Click == nil {
				t.Errorf("incomplete menu item %s", item.ID)
			}
			if key := item.Accelerator; key != "" {
				if prev := keys[key]; prev != "" {
					t.Errorf("%s used by %s and %s", key, prev, item.ID)
				}
				keys[key] = item.ID
			}
		}
		for _, child := range item.Submenu {
			check(child)
		}
	}
	check(sessionMenu())
	check(displayMenu())
	if keys["CmdOrCtrl+9"] != "9" || keys["CmdOrCtrl+W"] != "close" {
		t.Fatal(keys)
	}
}
