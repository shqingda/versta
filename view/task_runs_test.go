package view

import (
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func TestAutomationDraftAndPreview(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.now = func() time.Time { return time.Date(2026, 12, 15, 10, 0, 0, 0, time.Local) }
	s.c.Settings = &proto.Settings{DefaultEngine: "codex", External: []proto.ExternalAgent{{ID: "codex", Enabled: true}, {ID: "grok"}, {ID: "acp:/bin/claude", Enabled: true}}}
	f := s.automationForm("")
	if f.Engine != "codex" || len(f.Agents) != 2 || len(f.Agents[1].Efforts) == 0 {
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
