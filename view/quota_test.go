package view

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestSubscriptionQuotaRetry(t *testing.T) {
	s := composing(t)
	s.c.Current.Account = "xai"
	q := &proto.AccountQuota{Status: "unavailable", RemainingPct: -1}
	s.c.Accounts = []proto.Account{{ID: "xai", Provider: "xai", Subscription: true, Quota: q}}
	now := time.Now()
	s.now = func() time.Time { return now }
	s.quotaAt["xai"] = now
	v := s.appView().Quota
	if v == nil || v.Summary == "" || v.Percent != nil || v.URL == "" {
		t.Fatalf("missing retry or dashboard link: %+v", v)
	}
	if len(s.readQuota(false)) != 0 {
		t.Fatal("retried immediately")
	}
	now = now.Add(31 * time.Second)
	if len(s.readQuota(false)) != 1 || len(s.readQuota(true)) != 0 {
		t.Fatal("expected one retry")
	}
	if v := s.appView().Quota; !v.Loading || v.Summary == "" {
		t.Fatal(v)
	}
}

// The footer can render before its first quota read and still offer refresh.
func TestUnreadQuotaOffersRefreshAndReadsOnOpen(t *testing.T) {
	s := composing(t)
	s.c.Current.Account = "xai"
	s.c.Accounts = []proto.Account{{ID: "xai", Provider: "xai", Subscription: true}}
	v := s.appView().Quota
	if v == nil || v.Summary == "" || v.Loading {
		t.Fatalf("unread quota shows no refresh: %+v", v)
	}
	if len(s.readQuota(false)) != 1 {
		t.Fatal("opening the popover did not read the quota")
	}
	if v := s.appView().Quota; !v.Loading {
		t.Fatalf("not loading after the read started: %+v", v)
	}
}

// The last good reading is on disk: opening the popover shows it at once.
// A recent one is not read again; an old one is shown while a read runs.
func TestSavedQuotaShowsAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota-cache.json")
	s := composing(t)
	s.InitQuotaCache(path)
	s.c.Current.Account = "openai"
	s.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "a@example.org", Subscription: true}}
	s.c.QuotaRead("openai", proto.AccountQuota{RemainingPct: 64, UpdatedAt: s.now().Add(-time.Minute)})

	s2 := composing(t)
	s2.InitQuotaCache(path)
	s2.c.Current.Account = "openai"
	s2.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "a@example.org", Subscription: true}}
	if n := len(s2.readQuota(false)); n != 0 {
		t.Fatalf("a minute-old reading was read again (%d)", n)
	}
	if v := s2.appView().Quota; v == nil || v.Percent == nil || *v.Percent != 64 || v.Updated == "" {
		t.Fatalf("saved reading not shown: %+v", v)
	}

	s3 := composing(t)
	s3.InitQuotaCache(path)
	s3.now = func() time.Time { return time.Now().Add(time.Hour) }
	s3.c.Current.Account = "openai"
	s3.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "a@example.org", Subscription: true}}
	if n := len(s3.readQuota(false)); n != 1 {
		t.Fatalf("an hour-old reading was not refreshed (%d)", n)
	}
	if v := s3.appView().Quota; v == nil || v.Percent == nil || *v.Percent != 64 || !v.Loading {
		t.Fatalf("old reading not shown while reading: %+v", v)
	}
}

// Pi's quota is that of the subscription it runs on; OpenCode tells none.
func TestQuotaOfPiAndOpenCode(t *testing.T) {
	s := withPi(t)
	s.c.Current.Engine, s.c.Current.Model = "pi", "xai/grok"
	if v := s.appView(); v.Account != "Pi" || v.Quota == nil || v.Quota.Summary == "" || v.Quota.URL == "" {
		t.Fatalf("not read yet: %+v", v.Quota)
	}
	if cmds := s.readQuota(true); len(cmds) != 1 || !strings.Contains(string(cmds[0].Params), "engine:pi/xai") {
		t.Fatalf("read: %v", cmds)
	}
	s.c.EngineQuotas["engine:pi/xai"] = &proto.AccountQuota{RemainingPct: 97, Plan: "Premium"}
	if v := s.appView(); v.Plan != "Premium" || *v.Quota.Percent != 97 {
		t.Fatalf("read: %+v", v.Quota)
	}
	s.c.EngineQuotas["engine:pi/xai"] = &proto.AccountQuota{Status: "unsupported", RemainingPct: -1}
	if v := s.appView(); v.Quota != nil {
		t.Errorf("with a key: %+v", v.Quota)
	}
	s.c.Current.Model = "kimi-coding/k3"
	if v := s.appView(); v.Quota != nil {
		t.Errorf("Kimi: %+v", v.Quota)
	}
	s.c.Current.Engine, s.c.Current.Model = "opencode", "opencode/big"
	s.c.EngineQuotas["engine:opencode"] = &proto.AccountQuota{RemainingPct: -1, Plan: "OpenCode", Detail: "activity"}
	if v := s.appView(); v.Quota != nil || v.Plan != "" {
		t.Errorf("OpenCode: %q %+v", v.Plan, v.Quota)
	}
}

func TestBrokenQuotaCache(t *testing.T) {
	for _, raw := range []string{"null", "", `{`, `{"old":{},"bad":false}`} {
		s := composing(t)
		path := filepath.Join(t.TempDir(), "quota.json")
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		s.InitQuotaCache(path)
		if len(s.quotaSaved) != 0 {
			t.Fatal("partial cache restored")
		}
		s.c.Accounts = []proto.Account{{ID: "x", Email: "a@example.org"}}
		s.c.QuotaRead("x", proto.AccountQuota{RemainingPct: 12})
		s.InitQuotaCache(path)
		if s.quotaSaved[s.quotaKey("x")].RemainingPct != 12 {
			t.Fatal("cache not recovered")
		}
	}
}

func TestQuotaCacheIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quota.json")
	s := composing(t)
	s.InitQuotaCache(path)
	s.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai"}}
	q := proto.AccountQuota{RemainingPct: 10, UpdatedAt: s.now()}
	s.c.QuotaRead("engine:codex", q)
	s.c.QuotaRead("openai", q)
	if len(s.quotaSaved) != 0 {
		t.Fatal("persisted unidentified quota")
	}
	s.c.Accounts[0].Email = "first@example.org"
	s.c.QuotaRead("openai", q)
	s.c.Accounts[0].Email = "second@example.org"
	s.restoreQuota("openai")
	if s.c.Quota("openai") != nil {
		t.Fatal("restored another identity")
	}
	s.c.Accounts[0].Email = "first@example.org"
	s.c.QuotaInvalidated("openai")
	s.InitQuotaCache(path)
	if len(s.quotaSaved) != 0 {
		t.Fatal("invalidation not persisted")
	}
}
