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
	c.quotaReq, c.QuotaReading = "", ""
	c.Accounts, c.AccountsErr = accs, ""
}

func (c *Client) listAccounts() proto.Command {
	p := &pending{}
	p.done = func(r json.RawMessage) []proto.Command {
		var accs []proto.Account
		_ = json.Unmarshal(r, &accs)
		c.keepAccounts(accs)
		return nil
	}
	p.failed = func(e *proto.Error) []proto.Command {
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
