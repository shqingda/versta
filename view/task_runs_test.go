package view

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func TestAutomationDraftAndPreview(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.now = func() time.Time { return time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local) }
	agentsFound(t, "codex", "grok", "claude")
	s.c.Settings = &proto.Settings{DefaultEngine: "codex", External: []proto.ExternalAgent{{ID: "codex", Enabled: true}, {ID: "grok"}, {ID: "acp:/bin/claude", Enabled: true}}}
	s.models = map[string][]proto.Model{"engine:codex": {{ID: "test", Default: true, Efforts: []string{"low", "high"}}}}
	f := s.automationForm("")
	if f.Engine != "codex" || len(f.Agents) != 2 {
		t.Fatal(f)
	}
	preview, err := s.nextRun(f.Trigger)
	if err != nil || strings.Count(preview, "09:00") != 3 {
		t.Fatal(preview, err)
	}
	f.Mode, f.Name, f.Prompt = "full", "example", "test"
	if _, err = s.saveAutomation(f); err == nil {
		t.Fatal("unconfirmed save")
	}
	a := proto.Automation{ID: "old", LastStatus: "waiting", Model: "m", Effort: "high", Engine: "codex", Notify: "off"}
	s.c.Automations = &proto.AutomationList{Items: []proto.Automation{a}}
	if f = s.automationForm(a.ID); f.Model != "m" || f.Effort != "high" || f.Notify != "off" {
		t.Fatal(f)
	}
	if r := s.automationRow(a, s.now()); !r.Bad || !r.Running {
		t.Fatal(r)
	}
}

// A scheduled task offers the levels of the model it names, not those of the
// agent's default, and never saves one that the model does not take.
func TestTaskModelLevels(t *testing.T) {
	agentsFound(t, "codex", "opencode")
	s := composing(t)
	s.c.Settings.External = []proto.ExternalAgent{{ID: "codex", Enabled: true}, {ID: "opencode", Enabled: true}}
	s.models = map[string][]proto.Model{"engine:codex": {
		{ID: "a", Name: "A", Default: true, Efforts: []string{"low", "ultra"}, DefaultEffort: "low"},
		{ID: "b", Name: "B", Efforts: []string{"high", "xhigh"}, DefaultEffort: "xhigh"},
		{ID: "c", Name: "C"},
	}, "engine:opencode": {{ID: "o", Name: "O"}}}
	s.modelsAsked = map[string]bool{"engine:codex": true, "engine:opencode": true}
	for model, want := range map[string]string{"": "low/2", "a": "low/2", "b": "xhigh/2", "c": "/0", "unknown": "/0"} {
		s.task = &taskPick{"codex", model}
		v := s.taskModels()
		if got := v.Effort + "/" + strconv.Itoa(len(v.Efforts)); got != want || v.Default != "A" || len(v.Models) != 3 {
			t.Errorf("%q: %s, %+v", model, got, v)
		}
	}
	f := AutomationForm{Name: "n", Prompt: "p", Engine: "codex", Model: "b", Effort: "ultra", Trigger: Trigger{Repeat: "daily", At: "09:00"}}
	cmds, err := s.saveAutomation(f)
	if err != nil || strings.Contains(string(cmds[0].Params), "ultra") {
		t.Errorf("saved %s, %v", cmds[0].Params, err)
	}

	// An agent whose list has no levels is asked per model; a failure is
	// asked again later, not every time.
	now := time.Now()
	s.now = func() time.Time { return now }
	s.task = &taskPick{"opencode", "o"}
	ask := func() []proto.Command { return s.keepTaskModels() }
	first := ask()
	if len(first) != 1 || len(ask()) != 0 {
		t.Fatalf("asked %+v", first)
	}
	s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: first[0].ID, Error: &proto.Error{Code: "internal", Message: "no"}})
	if len(ask()) != 0 {
		t.Error("asked again at once")
	}
	now = now.Add(levelsRetry)
	again := ask()
	if len(again) != 1 {
		t.Fatal("not asked again")
	}
	reply, _ := json.Marshal([]proto.Model{{ID: "o", Efforts: []string{"tiny"}, DefaultEffort: "tiny"}})
	s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: again[0].ID, Result: reply})
	if v := s.taskModels(); v.Effort != "tiny" || len(ask()) != 0 {
		t.Errorf("%+v", v)
	}
	s.refreshEngine("opencode")
	if s.taskModels().Effort != "tiny" || len(ask()) != 2 {
		t.Error("a refresh does not ask again, or forgets what is known")
	}
}

func TestA0Registry(t *testing.T) {
	t.Setenv("VERSTA_DEMO", "fixture")
	t.Setenv("VERSTA_DEMO_MODE", "offline")
	if _, err := (&Versta{}).ACPRegistry(t.Context()); err == nil {
		t.Fatal("offline directory allowed")
	}
	agents, err := readRegistry(strings.NewReader(`{"agents":[{"id":"a","name":"A","repository":"file:///local"},{"id":"b","name":"B","repository":"https://example.org/b"},{"id":"b","name":"duplicate"}]}`))
	if err != nil || len(agents) != 2 || agents[0].Repository != "" || agents[1].Repository == "" {
		t.Fatal(agents, err)
	}
	if _, err = readRegistry(strings.NewReader("{}")); err == nil {
		t.Fatal("invalid registry")
	}
}
