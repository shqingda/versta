package client

import (
	"encoding/json"
	"strings"

	"github.com/shqingda/versta/proto"
)

func (c *Client) QuotaReading(id string) bool { return c.quotaReq[id] != "" }

func (c *Client) invalidateQuota(id string) {
	delete(c.quotaReq, id)
	delete(c.EngineQuotas, id)
	for i := range c.Accounts {
		if c.Accounts[i].ID == id {
			c.Accounts[i].Quota = nil
		}
	}
	if c.QuotaInvalidated != nil {
		c.QuotaInvalidated(id)
	}
}

// InvalidateAgentQuota includes other sources backed by the same CLI.
func (c *Client) InvalidateAgentQuota(id string) {
	c.invalidateQuota(id)
	switch id {
	case "engine:codex":
		c.invalidateQuota("engine:pi/openai-codex")
	case "engine:grok":
		c.invalidateQuota("engine:pi/xai")
		for _, a := range c.Accounts {
			if a.Provider == "xai" {
				c.invalidateQuota(a.ID)
			}
		}
	case "engine:pi":
		c.invalidateQuota("engine:pi/xai")
		c.invalidateQuota("engine:pi/openai-codex")
	}
}

// ReadQuota never blocks login or a turn. Discard replies superseded by
// another request or an account list change (including logout).
func (c *Client) ReadQuota(id string) []proto.Command {
	engine, _, _ := strings.Cut(id, "/")
	if id == "" || c.SignedOut[engine] || c.Phase != Ready || c.QuotaReading(id) {
		return nil
	}
	p := &pending{}
	cmd := c.send(proto.MethodQuota, proto.AccountRef{Account: id}, p)
	if c.quotaReq == nil {
		c.quotaReq = make(map[string]string)
	}
	c.quotaReq[id] = cmd.ID
	finish := func(q proto.AccountQuota) []proto.Command {
		if c.quotaReq[id] != cmd.ID {
			return nil
		}
		delete(c.quotaReq, id)
		if q.Status != "" && q.Status != "unsupported" {
			// A failed refresh does not wipe a good reading: it stays, as of
			// when it was read, marked as not refreshed.
			if old := c.Quota(id); old != nil && old.Status == "" {
				kept := *old
				kept.RefreshFailed = true
				q = kept
			}
		}
		c.putQuota(id, q)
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

// Quota is what is known of an account's or engine's quota, or nil.
func (c *Client) Quota(id string) *proto.AccountQuota {
	if strings.HasPrefix(id, "engine:") {
		return c.EngineQuotas[id]
	}
	for i := range c.Accounts {
		if c.Accounts[i].ID == id {
			return c.Accounts[i].Quota
		}
	}
	return nil
}

// SetQuota puts a quota read earlier (saved on disk) where a read puts it,
// unless one is already known.
func (c *Client) SetQuota(id string, q proto.AccountQuota) {
	if c.Quota(id) != nil {
		return
	}
	if strings.HasPrefix(id, "engine:") {
		if c.EngineQuotas == nil {
			c.EngineQuotas = map[string]*proto.AccountQuota{}
		}
		c.EngineQuotas[id] = &q
		return
	}
	for i := range c.Accounts {
		if c.Accounts[i].ID == id {
			c.Accounts[i].Quota = &q
		}
	}
}

// putQuota keeps a quota for id, and hands a good one to QuotaRead to save.
func (c *Client) putQuota(id string, q proto.AccountQuota) {
	if c.QuotaRead != nil && q.Status == "" && !q.RefreshFailed {
		c.QuotaRead(id, q)
	}
	if strings.HasPrefix(id, "engine:") {
		if c.EngineQuotas == nil {
			c.EngineQuotas = map[string]*proto.AccountQuota{}
		}
		c.EngineQuotas[id] = &q
		return
	}
	for i := range c.Accounts {
		if c.Accounts[i].ID == id {
			c.Accounts[i].Quota = &q
			break
		}
	}
}

// Unbound quota broadcasts lack an authenticated login identity. Use them as a
// refresh hint only; ReadQuota deduplicates and checks the request ID.
func (c *Client) quotaPushed(u proto.QuotaUpdate) []proto.Command {
	if u.Account == "" || u.Quota.Status != "" {
		return nil
	}
	return c.ReadQuota(u.Account)
}
