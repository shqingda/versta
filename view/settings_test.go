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

type fakeUpdateHost struct {
	Host
	checks    bool
	downloads bool
}

func (h *fakeUpdateHost) AutomaticChecks() bool        { return h.checks }
func (h *fakeUpdateHost) SetAutomaticChecks(on bool)   { h.checks = on }
func (h *fakeUpdateHost) AutomaticDownloads() bool     { return h.downloads }
func (h *fakeUpdateHost) SetAutomaticDownloads(on bool) { h.downloads = on }

func TestSettingsUpdatePrefs(t *testing.T) {
	s := composing(t)
	s.prefs.open = true
	if v := s.settingsView(); v.AutoCheckUpdates != nil || v.AutoDownloadUpdates != nil {
		t.Fatalf("without updatePrefs host, want nil: %+v %+v", v.AutoCheckUpdates, v.AutoDownloadUpdates)
	}
	h := &fakeUpdateHost{checks: true, downloads: false}
	s.host = h
	v := s.settingsView()
	if v.AutoCheckUpdates == nil || !*v.AutoCheckUpdates || v.AutoDownloadUpdates == nil || *v.AutoDownloadUpdates {
		t.Fatalf("initial update prefs: checks=%v downloads=%v", v.AutoCheckUpdates, v.AutoDownloadUpdates)
	}
	off, on := false, true
	if _, err := s.updateSettings(SettingsPatch{AutoCheckUpdates: &off, AutoDownloadUpdates: &on}); err != nil {
		t.Fatalf("updateSettings: %v", err)
	}
	if h.checks || !h.downloads {
		t.Fatalf("host not updated: checks=%v downloads=%v", h.checks, h.downloads)
	}
	v = s.settingsView()
	if v.AutoCheckUpdates == nil || *v.AutoCheckUpdates || v.AutoDownloadUpdates == nil || !*v.AutoDownloadUpdates {
		t.Fatalf("updated prefs not reflected: checks=%v downloads=%v", v.AutoCheckUpdates, v.AutoDownloadUpdates)
	}
}
