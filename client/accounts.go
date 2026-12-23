package client

import (
	"encoding/json"
	"strings"

	"github.com/shqingda/versta/proto"
)

// 账号、提供方和模型名称。

// keepAccounts takes the accounts as read: none is not nil.
func (c *Client) keepAccounts(accs []proto.Account) {
	if accs == nil {
		accs = []proto.Account{}
	}
	// A provider label can survive an identity change. Only carry over an
	// in-flight read when the identity fields still match.
	for _, old := range c.Accounts {
		same := false
		for i, a := range accs {
			if old.ID == a.ID && old.Provider == a.Provider && old.Email == a.Email && old.Subscription == a.Subscription && old.Name == a.Name {
				same = true
				if a.Quota == nil {
					accs[i].Quota = old.Quota
				}
				break
			}
		}
		if !same {
			c.invalidateQuota(old.ID)
		}
	}
	c.Accounts, c.AccountsErr = accs, ""
}

func (c *Client) listAccounts() proto.Command {
	c.accountEpoch++
	epoch := c.accountEpoch
	p := &pending{}
	p.done = func(r json.RawMessage) []proto.Command {
		if epoch != c.accountEpoch {
			return nil
		}
		var accs []proto.Account
		if json.Unmarshal(r, &accs) != nil {
			return nil
		}
		c.keepAccounts(accs)
		return nil
	}
	p.failed = func(e *proto.Error) []proto.Command {
		if epoch != c.accountEpoch {
			return nil
		}
		c.AccountsErr = e.Message
		c.failed(proto.MethodAccounts, e)
		return nil
	}
	return c.send(proto.MethodAccounts, nil, p)
}

func (c *Client) listProviders() proto.Command {
	return c.read(proto.MethodProviders, nil, func(r json.RawMessage) []proto.Command {
		_ = json.Unmarshal(r, &c.Providers)
		return nil
	})
}

// modelName shows "account/model" as the account's name and the model.
func (c *Client) modelName(ref string) string {
	i := strings.LastIndex(ref, "/")
	if i < 0 {
		return ref
	}
	account, model := ref[:i], ref[i+1:]
	for _, a := range c.Accounts {
		if a.ID == account && a.Name != "" {
			account = a.Name
		}
	}
	return account + " · " + model
}
