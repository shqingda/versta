package view

import (
	"slices"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func TestPaletteLanguages(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "s", Account: "xai", Model: "grok"}
	s.models = map[string][]proto.Model{"xai": {{ID: "xai/grok", Efforts: []string{"medium", "high"}}}}
	s.c.Settings = &proto.Settings{}
	s.c.Entries = []*client.Entry{{Role: client.User, Text: "hi"}}
	defer setLanguage("")
	for _, lang := range []string{"en", "zh-Hans"} {
		setLanguage(lang)
		for _, tt := range []struct{ list, q, id string }{
			{"", "terminal", "c:terminal"}, {"", "终端", "c:terminal"}, {"", "zsh", "c:terminal"}, {"", "归档", "c:archive"}, {"", "archive", "c:archive"},
			{"", "外观", "c:settings/look"}, {"", "appearance", "c:settings/look"},
			{"modes", locales.In("en").ModeFull(), "p:full"}, {"modes", locales.In("zh-Hans").ModeFull(), "p:full"},
			{"effort", "high", "effort:high"}, {"effort", "高", "effort:high"},
		} {
			s.pal = palette{open: true, list: tt.list, query: tt.q}
			rows := s.paletteView().Rows
			i := slices.IndexFunc(rows, func(r PaletteRow) bool { return r.ID == tt.id })
			if i < 0 {
				t.Fatalf("%s %q missing %s in %v", lang, tt.q, tt.id, rows)
			}
			if tt.id == "c:terminal" && rows[i].Title != locales.In(lang).OpenTerminalPanel() {
				t.Fatal(rows[i])
			}
		}
	}
	s.pal = palette{open: true}
	if n := len(s.paletteView().Rows); n < 6 {
		t.Fatalf("empty palette too few commands: %d", n)
	}
	if _, err := s.runPalette("c:stop"); err == nil {
		t.Fatal("idle stop allowed")
	}
}
