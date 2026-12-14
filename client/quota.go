package client

import (
	"encoding/json"
	"strings"

	"github.com/shqingda/versta/proto"
)

// ReadQuota never blocks login or a turn. Discard replies superseded by
// another request or an account list change (including logout).
func (c *Client) ReadQuota(id string) []proto.Command {
	if id == "" || c.Phase != Ready || c.QuotaReading == id {
		return nil
	}
	p := &pending{}
	cmd := c.send(proto.MethodQuota, proto.AccountRef{Account: id}, p)
	c.quotaReq, c.QuotaReading = cmd.ID, id
	finish := func(q proto.AccountQuota) []proto.Command {
		if c.quotaReq != cmd.ID {
			return nil
		}
		c.quotaReq, c.QuotaReading = "", ""
		if strings.HasPrefix(id, "engine:") {
			if c.EngineQuotas == nil {
				c.EngineQuotas = map[string]*proto.AccountQuota{}
			}
			c.EngineQuotas[id] = &q
			return nil
		}
		for i := range c.Accounts {
			if c.Accounts[i].ID == id {
				c.Accounts[i].Quota = &q
				break
			}
		}
		return nil
	}
	p.failed = func(*proto.Error) []proto.Command {
		return finish(proto.AccountQuota{Status: "unavailable", RemainingPct: -1})
	}
	p.done = func(raw json.RawMessage) []proto.Command {
		q := proto.AccountQuota{RemainingPct: -1}
		if json.Unmarshal(raw, &q) != nil {
			return p.failed(nil)
		}
		return finish(q)
	}
	return []proto.Command{cmd}
}
