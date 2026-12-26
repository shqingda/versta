package view

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func TestS6ComposerAndRewindLanguages(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "s", Account: "offline", Model: "text"}
	s.c.Turns = []client.Turn{{Seq: 4}}
	s.c.Entries = []*client.Entry{{Role: client.User, Text: "prompt", Turn: 0}}
	s.c.DraftImages = []proto.Image{{MediaType: "image/png", Name: "test.png"}}
	s.models = map[string][]proto.Model{"offline": {{ID: "text"}, {ID: "vision", Images: true}}}
	defer setLanguage("")
	for _, lang := range []string{"en", "zh-Hans"} {
		setLanguage(lang)
		s.c.Current.Model = "text"
		if got := s.composer().ImageWarning; got == "" || got != locales.In(lang).NoImageSupport() {
			t.Fatal(lang, got)
		}
		s.c.Current.Model = "vision"
		if got := s.composer().ImageWarning; got != "" {
			t.Fatal(got)
		}
		if r := s.rewindView(4); r == nil || !slices.Contains(r.Actions, Option{"summarize_before", locales.In(lang).RewindSummarizeBefore()}) {
			t.Fatal(lang, r)
		}
	}
}

// The recorded web views predate several preferences and contain Chinese
// captions. Render the live Go labels alongside the fixture data for S6.
func TestS6OfflineLabels(t *testing.T) {
	if os.Getenv("S6_LABELS") != "1" || os.Getenv("OGMA_OFFLINE") != "1" {
		t.Skip("scripts/verify-s6.sh")
	}
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "s"}
	s.engineRows = []EngineRow{}
	s.prefs.open = true
	s.pal.open = true
	defer setLanguage("")
	data := map[string]any{}
	for _, lang := range []string{"en", "zh-Hans"} {
		setLanguage(lang)
		s.c.Settings = &proto.Settings{Language: lang}
		s.enginesOf = s.c.Settings
		settings := s.settingsView()
		var tabs []Option
		for _, tab := range inspectorTabs {
			tabs = append(tabs, Option{tab, tabName(tab)})
		}
		data[lang] = map[string]any{
			"tabs": tabs, "palette": s.paletteView(), "commands": s.commands(),
			"placeholder": locales.ComposerPlaceholder(), "image": locales.NoImageSupport(), "title": locales.NewSession(),
			"start": StartView{Sub: locales.BranchLine("main") + locales.ClauseSeparator() + locales.UncommittedChanges(2), Starts: []Start{
				{ID: "review", Title: locales.StartReview(), Detail: locales.StartReviewDetail("2", "2", "1")},
				{ID: "agents", Title: locales.StartAgents(), Detail: locales.StartAgentsDetail()},
			}},
			"settings": map[string]any{
				"language": lang, "languages": settings.Languages, "returnKeys": settings.ReturnKeys,
				"codeThemes": settings.CodeThemes, "shortcuts": settings.Shortcuts,
				"terminal": settings.Terminal, "terminalThemes": settings.TerminalThemes,
				"roles": settings.Roles, "efforts": settings.Efforts, "engineOptions": settings.EngineOptions,
			},
		}
	}
	b, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(os.Getenv("HOME"), "s6-labels.json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(b); err != nil {
		t.Fatal(err)
	}
}
