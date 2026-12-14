package view

import (
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestQuotaFollowsSession(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "a", Account: "openrouter/work", Model: "sample"}
	left, total := 0.0, 25.0
	s.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Name: "ChatGPT", Subscription: true, Quota: &proto.AccountQuota{RemainingPct: 72, Plan: "Plus"}}, {ID: "openrouter/work", Name: "Work", Provider: "openrouter", Quota: &proto.AccountQuota{RemainingPct: -1, Currency: "USD", Remaining: &left, Total: &total}}}
	a := s.appView()
	if a.Account != "Work" || !strings.Contains(a.Quota.Summary, "$0.00 / $25.00") || a.Quota.Percent == nil || *a.Quota.Percent != 0 {
		t.Fatal(a.Quota)
	}
	s.c.Accounts[1].Quota.Total = nil
	if strings.Contains(s.appView().Quota.Summary, "/") {
		t.Fatal("invented a total")
	}
	s.c.Current.Account = "openai"
	if a := s.appView(); a.Account != "ChatGPT" || a.Plan != "Plus" || *a.Quota.Percent != 72 {
		t.Fatal(a)
	}
	if len(s.readQuota(false)) != 1 || len(s.readQuota(false)) != 0 {
		t.Fatal("duplicate quota request")
	}

	// External engines (grok/codex) must also expose quota and context usage.
	s.c.Current = &proto.Session{ID: "ext", Engine: "grok", Model: "grok-4.7"}
	if cmds := s.readQuota(false); len(cmds) != 1 || cmds[0].Method != proto.MethodQuota {
		t.Fatalf("expected external engine quota read, got %+v", cmds)
	}
	s.c.EngineQuotas["engine:grok"] = &proto.AccountQuota{
		Plan:         "Premium",
		RemainingPct: 99,
		Window:       "7d",
		Detail:       "Next reset: December 19, 14:11",
	}
	extApp := s.appView()
	if extApp.Account != "Grok Build" || extApp.Plan != "Premium" || extApp.Quota == nil || extApp.Quota.Percent == nil || *extApp.Quota.Percent != 99 || extApp.Quota.Detail != "Next reset: December 19, 14:11" {
		t.Fatalf("external quota view mismatch: %+v quota=%+v", extApp, extApp.Quota)
	}
	curView := s.current(*s.c.Current)
	if curView.Usage == nil || curView.Usage.QuotaPct != 99 {
		t.Fatalf("external current usage mismatch: %+v", curView.Usage)
	}
}
