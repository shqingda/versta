package view

import (
	"testing"

	"github.com/shqingda/versta/client"
)

func TestPanelIdentity(t *testing.T) {
	e := client.Entry{Seq: 7, Done: true, Role: client.Assistant, Text: "intro\n```loomkit\n{}\n```"}
	key := panelKey("one", &e)
	e.Key = 300
	if len(key) != 32 || key != panelKey("one", &e) || key == panelKey("two", &e) {
		t.Fatal("panel identity must survive paging and stay scoped to the session")
	}
	e.Text += " revised"
	if panelKey("one", &e) == key {
		t.Fatal("a changed answer kept the old choices")
	}
	e.Done = false
	if panelKey("one", &e) != "" {
		t.Fatal("a live reply can only be held in memory")
	}
}
