package client

import (
	"github.com/shqingda/versta/proto"
	"testing"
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
