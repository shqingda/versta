package client

import (
	"encoding/json"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestQuotaLateReply(t *testing.T) {
	c := New("")
	c.Phase = Ready
	c.keepAccounts([]proto.Account{{ID: "a"}, {ID: "b"}})
	a := c.ReadQuota("a")[0]
	b := c.ReadQuota("b")[0]
	c.keepAccounts([]proto.Account{{ID: "a", Email: "new@example.org"}, {ID: "b"}})
	fresh := c.ReadQuota("a")[0]
	c.Receive(resp(a.ID, proto.AccountQuota{RemainingPct: 3}))
	if !c.QuotaReading("b") || !c.QuotaReading("a") || c.Accounts[0].Quota != nil {
		t.Fatal("accepted stale response")
	}
	c.Receive(resp(b.ID, proto.AccountQuota{RemainingPct: 0}))
	if c.QuotaReading("b") || c.Accounts[1].Quota == nil || c.Accounts[1].Quota.RemainingPct != 0 {
		t.Fatal("lost zero")
	}
	c.Receive(resp(fresh.ID, proto.AccountQuota{RemainingPct: 42}))
	if c.Quota("a").RemainingPct != 42 {
		t.Fatal("lost new identity")
	}
}

func TestQuotaSurvivesAccountRefreshAndFailedRead(t *testing.T) {
	c := New("")
	c.Phase = Ready
	c.keepAccounts([]proto.Account{{ID: "xai"}})
	var saved []string
	c.QuotaRead = func(id string, q proto.AccountQuota) { saved = append(saved, id) }
	cmds := c.ReadQuota("xai")
	// The list is refreshed while the read runs: the read still lands.
	c.keepAccounts([]proto.Account{{ID: "xai"}, {ID: "openai"}})
	c.Receive(resp(cmds[0].ID, proto.AccountQuota{RemainingPct: 70}))
	if q := c.Quota("xai"); q == nil || q.RemainingPct != 70 || len(saved) != 1 {
		t.Fatalf("read lost: %+v %v", q, saved)
	}
	c.keepAccounts([]proto.Account{{ID: "xai"}})
	if q := c.Quota("xai"); q == nil || q.RemainingPct != 70 {
		t.Fatal("refreshing the list wiped the quota")
	}
	// A failed refresh keeps the good reading, marked, and saves nothing.
	cmds = c.ReadQuota("xai")
	c.Receive(resp(cmds[0].ID, proto.AccountQuota{Status: "unavailable", RemainingPct: -1}))
	if q := c.Quota("xai"); q == nil || q.RemainingPct != 70 || !q.RefreshFailed || len(saved) != 1 {
		t.Fatalf("failed refresh: %+v %v", q, saved)
	}
}

func TestUnboundQuotaPushRequestsFreshReading(t *testing.T) {
	c := New("")
	c.Phase = Ready
	var saved []string
	c.QuotaRead = func(id string, q proto.AccountQuota) { saved = append(saved, id) }
	data, _ := json.Marshal(proto.QuotaUpdate{Account: "engine:codex", Quota: proto.AccountQuota{RemainingPct: 63}})
	event := proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Type: proto.EventQuota, Data: data}}
	cmds := c.Receive(event)
	if len(cmds) != 1 || len(c.Receive(event)) != 0 || c.Quota("engine:codex") != nil || len(saved) > 0 {
		t.Fatal("unverified push was trusted or not deduplicated")
	}
	c.Receive(resp(cmds[0].ID, proto.AccountQuota{RemainingPct: 63}))
	if q := c.Quota("engine:codex"); q == nil || q.RemainingPct != 63 || len(saved) != 1 {
		t.Fatalf("%+v %v", q, saved)
	}
}

func TestQuotaIndependentReads(t *testing.T) {
	c := New("")
	c.Phase = Ready
	a := c.ReadQuota("engine:codex")[0]
	b := c.ReadQuota("engine:grok")[0]
	if len(c.ReadQuota("engine:codex")) != 0 {
		t.Fatal("duplicate read")
	}
	for _, cmd := range []proto.Command{b, a} {
		c.Receive(resp(cmd.ID, proto.AccountQuota{RemainingPct: 17}))
	}
	if c.Quota("engine:codex") == nil || c.Quota("engine:grok") == nil {
		t.Fatal("lost response")
	}
}

func TestQuotaLoginBoundaries(t *testing.T) {
	c := New("")
	c.Phase = Ready
	a := proto.Account{ID: "openai", Provider: "openai"}
	c.keepAccounts([]proto.Account{a})
	old := c.ReadQuota(a.ID)[0]
	login, err := c.Login(proto.Login{Provider: a.Provider})
	if err != nil {
		t.Fatal(err)
	}
	c.Receive(resp(login[0].ID, a))
	c.Receive(resp(old.ID, proto.AccountQuota{RemainingPct: 10}))
	if c.Quota(a.ID) != nil || c.QuotaReading(a.ID) {
		t.Fatal("old login survived")
	}
	old = c.ReadQuota(a.ID)[0]
	logout, err := c.Logout(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	c.Receive(resp(logout[0].ID, nil))
	c.keepAccounts([]proto.Account{a})
	c.Receive(resp(old.ID, proto.AccountQuota{RemainingPct: 10}))
	if c.Quota(a.ID) != nil || c.QuotaReading(a.ID) {
		t.Fatal("logout kept pending read")
	}
	pi := c.ReadQuota("engine:pi/openai-codex")[0]
	c.InvalidateAgentQuota("engine:codex")
	c.Receive(resp(pi.ID, proto.AccountQuota{RemainingPct: 10}))
	if c.Quota("engine:pi/openai-codex") != nil {
		t.Fatal("old Pi quota survived Codex sign-in")
	}
}
