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
	c.Receive(resp(a.ID, proto.AccountQuota{RemainingPct: 3}))
	if c.QuotaReading != "b" || c.Accounts[0].Quota != nil {
		t.Fatal("accepted stale response")
	}
	c.Receive(resp(b.ID, proto.AccountQuota{RemainingPct: 0}))
	if c.QuotaReading != "" || c.Accounts[1].Quota == nil || c.Accounts[1].Quota.RemainingPct != 0 {
		t.Fatal("lost zero")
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

func TestPushedQuotaIsKeptAndSaved(t *testing.T) {
	c := New("")
	c.Phase = Ready
	var saved []string
	c.QuotaRead = func(id string, q proto.AccountQuota) { saved = append(saved, id) }
	data, _ := json.Marshal(proto.QuotaUpdate{Account: "engine:codex", Quota: proto.AccountQuota{RemainingPct: 63}})
	c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Type: proto.EventQuota, Data: data}})
	if q := c.Quota("engine:codex"); q == nil || q.RemainingPct != 63 || len(saved) != 1 {
		t.Fatalf("%+v %v", q, saved)
	}
}
