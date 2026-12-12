package view

import (
	"testing"

	"github.com/shqingda/versta/proto"
)

// The settings window tells what is on its way from what is not there.
func TestSettingsLoading(t *testing.T) {
	s := composing(t)
	s.prefs.open = true
	if v := s.settingsView(); v.AccountsNote != "" || !v.ModelsLoading {
		t.Errorf("before the accounts: %q, %v", v.AccountsNote, v.ModelsLoading)
	}
	s.c.AccountsErr = "no engine"
	if v := s.settingsView(); v.AccountsNote != "no engine" || v.ModelsLoading {
		t.Errorf("failed: %q, %v", v.AccountsNote, v.ModelsLoading)
	}
	s.c.Accounts, s.c.AccountsErr = []proto.Account{}, ""
	if v := s.settingsView(); v.AccountsNote == "" || v.ModelsLoading {
		t.Errorf("none: %q, %v", v.AccountsNote, v.ModelsLoading)
	}
	s.c.Accounts = []proto.Account{{ID: "a", Name: "A"}}
	if v := s.settingsView(); v.AccountsNote != "" || !v.ModelsLoading {
		t.Errorf("before the models: %q, %v", v.AccountsNote, v.ModelsLoading)
	}
	s.c.ModelsFailed = "a"
	if s.settingsView().ModelsLoading {
		t.Error("models that failed are still on their way")
	}
	s.c.ModelsFailed, s.models = "", map[string][]proto.Model{"a": {{ID: "m"}}}
	if v := s.settingsView(); v.ModelsLoading || len(v.Models) != 1 {
		t.Errorf("read: %v, %v", v.ModelsLoading, v.Models)
	}
}
