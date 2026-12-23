package client

import (
	"encoding/json"
	"slices"

	"github.com/shqingda/versta/proto"
)

// ReadSettings reads what new sessions start with into Settings.
func (c *Client) ReadSettings() ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	return []proto.Command{c.read(proto.MethodSettings, nil, c.keepSettings())}, nil
}

// SaveSettings changes them; Settings shows the change at once.
func (c *Client) SaveSettings(s proto.Settings) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	c.settingsRev++
	c.Settings = &s
	return []proto.Command{c.mutate(proto.MethodSetSettings, s, c.keepSettings())}, nil
}

// keepSettings takes the settings an answer carries, unless they were
// saved again after it was asked for: a read or an earlier save answered
// late would undo the newer change.
func (c *Client) keepSettings() func(json.RawMessage) []proto.Command {
	rev := c.settingsRev
	return func(r json.RawMessage) []proto.Command {
		var s proto.Settings
		if rev == c.settingsRev && json.Unmarshal(r, &s) == nil {
			c.Settings = &s
		}
		return nil
	}
}

// Logout forgets an account.
func (c *Client) Logout(id string) ([]proto.Command, error) {
	if c.Phase != Ready {
		return nil, ErrNotReady
	}
	return []proto.Command{c.mutate(proto.MethodLogout, proto.AccountRef{Account: id}, func(json.RawMessage) []proto.Command {
		c.accountEpoch++
		c.invalidateQuota(id)
		c.Accounts = slices.DeleteFunc(c.Accounts, func(a proto.Account) bool { return a.ID == id })
		if c.Settings != nil && c.Settings.Account == id {
			c.Settings.Account, c.Settings.Model = "", ""
		}
		return nil
	})}, nil
}
