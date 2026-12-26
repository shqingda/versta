package ogma

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestMentionBringsTheLatest(t *testing.T) {
	said := func(texts ...string) (evs []store.Event) {
		for _, text := range texts {
			data, _ := json.Marshal(proto.Message{Role: "user", Parts: []proto.Part{{Text: text}}})
			evs = append(evs, store.Event{Data: data})
		}
		return
	}
	if got := latestSaid(said(strings.Repeat("a", 60), "two", "three"), 40); got != "user: two\nuser: three\n" {
		t.Errorf("%q", got)
	}
	if got := latestSaid(said("old", strings.Repeat("长", 60)+"end"), 40); len(got) > 40 || !strings.HasPrefix(got, "user: …") || !strings.HasSuffix(got, "end\n") || !utf8.ValidString(got) {
		t.Errorf("%q", got)
	}
}
