package view

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// withPi is a store with Pi signed in to two providers, and Codex to none.
func withPi(t *testing.T) *Store {
	s := composing(t)
	agentsFound(t, "codex", "pi")
	s.c.Settings.External = []proto.ExternalAgent{{ID: "codex", Enabled: true}, {ID: "pi", Enabled: true}}
	s.c.SignedOut = map[string]bool{"engine:codex": true}
	s.models = map[string][]proto.Model{"engine:pi": {
		{ID: "xai/grok", Name: "Grok"}, {ID: "kimi-coding/k3", Name: "K3", Default: true},
		{ID: "kimi-coding/k3.1", Name: "K3.1"}, {ID: "xai/grok-mini", Name: "Mini"},
	}}
	s.modelsAsked = map[string]bool{}
	return s
}

func created(t *testing.T, cmds []proto.Command) (c proto.SessionCreate) {
	t.Helper()
	for _, x := range cmds {
		if x.Method == proto.MethodSessionCreate {
			if err := json.Unmarshal(x.Params, &c); err != nil {
				t.Fatal(err)
			}
			return c
		}
	}
	t.Fatalf("no session is created: %v", cmds)
	return c
}

func TestAgentOptionsListProviders(t *testing.T) {
	s := withPi(t)
	got := map[string]AgentOption{}
	for _, a := range s.agentOptions() {
		got[a.ID] = a
	}
	pi := got["pi"]
	if len(pi.Providers) != 2 || pi.Provider != "kimi-coding" || pi.Providers[0].Model != "xai/grok" || pi.Providers[1].Model != "kimi-coding/k3" || pi.Providers[1].Name != "Kimi" {
		t.Errorf("pi: %+v", pi)
	}
	if !got["codex"].SignIn || got["pi"].SignIn || got[""].SignIn {
		t.Errorf("sign-ins: %+v", got)
	}
	// One provider is told too, also when no model is marked as the default.
	one := []proto.Model{{ID: "xai/a"}, {ID: "xai/b"}}
	if p := s.providersOf(one); len(p) != 1 || p[0].Name != "xAI" || startProvider(one, "") != "xai" {
		t.Errorf("one: %+v", p)
	}
	if p := s.providersOf([]proto.Model{{ID: "gpt"}, {ID: "xai/b"}}); p != nil {
		t.Errorf("models that name none: %+v", p)
	}
}

func TestSwitchToProvider(t *testing.T) {
	s := withPi(t)
	cmds, err := s.switchAgent("pi", "xai")
	if err != nil {
		t.Fatal(err)
	}
	if c := created(t, cmds); c.Engine != "pi" || c.Model != "xai/grok" {
		t.Fatalf("created %+v", c)
	}

	// In a conversation of Pi's the other provider goes on with it.
	s = withPi(t)
	s.c.Current.Engine, s.c.Current.Model = "pi", "kimi-coding/k3.1"
	s.c.Entries = []*client.Entry{{}}
	if cmds, err := s.switchAgent("pi", "kimi-coding"); err != nil || len(cmds) != 0 {
		t.Fatalf("the same one: %v %v", cmds, err)
	}
	cmds, err = s.switchAgent("pi", "xai")
	if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodSessionUpdate || !strings.Contains(string(cmds[0].Params), "xai/grok") {
		t.Fatalf("another: %v %v", cmds, err)
	}
	if _, err := s.switchAgent("pi", "nobody"); err == nil {
		t.Error("an unknown provider was taken")
	}
	var v CurrentView
	s.pickers(&v, *s.c.Current)
	if v.Provider != "kimi-coding" || len(v.Models) != 2 || v.Model != "K3.1" {
		t.Errorf("picker: %+v", v)
	}
}

func TestAgentMenuAndPaletteShowSessionTarget(t *testing.T) {
	s := withPi(t)
	s.c.Accounts = []proto.Account{{ID: "openai"}, {ID: "xai"}}
	s.c.Current.Account = "openai"
	defer setLanguage("")
	for _, lang := range []string{"zh-Hans", "en"} {
		s.c.Settings.Language = lang
		m := locales.In(lang)
		s.c.Current.Engine, s.c.Current.Model = "", ""
		agents := map[string]AgentOption{}
		for _, a := range s.appView().Engines {
			agents[a.ID] = a
		}
		if agents[""].Name != m.OgmaAgent() || agents[""].SwitchLabel != m.AgentThisSession() || agents["pi"].SwitchLabel != m.NewSession() {
			t.Fatalf("%s: %+v", lang, agents)
		}
		if got := agents["codex"].SwitchLabel; !strings.Contains(got, m.NewSession()) || !strings.Contains(got, m.SignInAgent()) {
			t.Fatalf("signed out: %q", got)
		}
		check := func(id, want string) {
			t.Helper()
			for _, r := range s.paletteView().Rows {
				if r.ID == id && r.Right == want {
					return
				}
			}
			t.Fatalf("%s: want %s %q in %+v", lang, id, want, s.paletteView().Rows)
		}
		s.pal = palette{open: true, list: "agents", query: "xai"}
		check("agent:|xai", m.AgentThisSession())
		check("agent:pi|xai", m.NewSession())
		s.c.Current.Engine, s.c.Current.Model = "pi", "kimi-coding/k3"
		s.pal = palette{open: true, list: "agent-providers", agent: "pi"}
		check("agent:pi|kimi-coding", "✓")
		check("agent:pi|xai", m.AgentThisSession())
		s.pal.agent = ""
		check("agent:|xai", m.NewSession())
	}
}

func TestSignedOutAgentHasNoModels(t *testing.T) {
	s := withPi(t)
	s.c.Current.Engine = "codex"
	s.models["engine:codex"] = []proto.Model{{ID: "gpt"}}
	var v CurrentView
	s.pickers(&v, *s.c.Current)
	if !v.SignIn || len(v.Models) != 0 {
		t.Errorf("%+v", v)
	}
	s.modelsAsked["engine:codex"] = true
	if !s.awaitSignIn() || s.modelsAsked["engine:codex"] || s.awaitSignIn() {
		t.Error("it is not asked again after a while")
	}
}

func TestSignInCommand(t *testing.T) {
	s := withPi(t)
	s.c.Settings.External = []proto.ExternalAgent{
		{ID: "codex", Enabled: true, Path: "/my tools/codex", Env: []string{"SECRET=x", "CODEX_HOME=/it's"}}, {ID: "pi", Enabled: true}}
	s.scanEngines()
	if got, want := s.signInCommand("codex"), `CODEX_HOME='/it'\''s' '/my tools/codex' login`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := s.signInCommand("pi"); got != "pi" {
		t.Errorf("pi: %s", got)
	}
}

func TestPaletteFindsProviders(t *testing.T) {
	s := withPi(t)
	s.pal = palette{open: true, list: "agents", query: "kimi"}
	if rows := s.paletteView().Rows; len(rows) != 1 || rows[0].Title != "Pi" || rows[0].Detail != "Kimi" || rows[0].ID != "agent:pi|kimi-coding" {
		t.Fatalf("kimi: %+v", rows)
	}
	s.pal.query = ""
	rows := s.paletteView().Rows
	if last := rows[len(rows)-1]; last.ID != "agent-providers:pi" || !last.More {
		t.Fatalf("pi: %+v", last)
	}
	if _, err := s.runPalette("agent-providers:pi"); err != nil {
		t.Fatal(err)
	}
	if v := s.paletteView(); v == nil || v.Agent != "Pi" || len(v.Rows) != 2 {
		t.Fatalf("providers: %+v", v)
	}
	cmds, err := s.runPalette("agent:pi|xai")
	if err != nil || created(t, cmds).Model != "xai/grok" {
		t.Fatalf("picked: %v %v", cmds, err)
	}
}

func TestDefaultProvider(t *testing.T) {
	s := withPi(t)
	engine, model := "pi", "xai/grok-mini"
	if _, err := s.updateSettings(SettingsPatch{DefaultEngine: &engine, EngineModel: &model}); err != nil {
		t.Fatal(err)
	}
	if s.c.Settings.EngineModel != model {
		t.Fatalf("settings: %+v", s.c.Settings)
	}
	s.prefs.open = true
	if v := s.settingsView(); v.EngineProvider != "xai" || v.EngineModel != model || len(v.EngineModels) != 2 {
		t.Errorf("view: %q %q %v", v.EngineProvider, v.EngineModel, v.EngineModels)
	}
	engine, s.c.Phase = "codex", client.Ready
	if _, err := s.updateSettings(SettingsPatch{DefaultEngine: &engine}); err != nil || s.c.Settings.EngineModel != "" {
		t.Errorf("another agent kept the model %q: %v", s.c.Settings.EngineModel, err)
	}
}
