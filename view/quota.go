package view

import (
	"fmt"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

type QuotaView struct {
	Summary string `json:"summary"`
	Detail  string `json:"detail,omitempty"`
	Label   string `json:"label"`
	Model   string `json:"model,omitempty"`
	URL     string `json:"url,omitempty"`
	Updated string `json:"updated,omitempty"`
	Loading bool   `json:"loading,omitempty"`
	Percent *int   `json:"percent,omitempty"`
}

func (s *Store) activeAccount() *proto.Account {
	if s.c.Current != nil && s.c.Current.Engine != "" {
		return nil
	}
	id := s.account()
	if cur := s.c.Current; cur != nil && cur.Account != "" {
		id = cur.Account
	}
	for i := range s.c.Accounts {
		if s.c.Accounts[i].ID == id {
			return &s.c.Accounts[i]
		}
	}
	return nil
}

func (s *Store) activeEngineQuotaID() string {
	if s.c.Current != nil && s.c.Current.Engine != "" {
		return s.engineQuotaID(*s.c.Current)
	}
	return ""
}

// engineQuotaID names the quota of a session's agent. Pi runs on the
// subscriptions of others: "engine:pi/xai".
func (s *Store) engineQuotaID(cur proto.Session) string {
	id := "engine:" + cur.Engine
	if cur.Engine == "pi" {
		if p := startProvider(s.models[id], cur.Model); p != "" {
			id += "/" + p
		}
	}
	return id
}

func (s *Store) readQuota(force bool) []proto.Command {
	if s.c.Phase != client.Ready {
		return nil
	}
	id := s.activeEngineQuotaID()
	q := s.c.EngineQuotas[id]
	if id == "" {
		a := s.activeAccount()
		if a == nil || a.Provider == "" {
			return nil
		}
		id, q = a.ID, a.Quota
	}
	s.restoreQuota(id)
	q = s.c.Quota(id)
	if s.c.QuotaReading == id {
		return nil
	}
	// A good reading is fresh by when it was taken, which also covers one
	// Codex reported during a turn.
	if !force && q != nil && q.Status == "" && !q.RefreshFailed && !q.UpdatedAt.IsZero() && s.now().Sub(q.UpdatedAt) < 5*time.Minute {
		return nil
	}
	if !force && q != nil && s.quotaFor == id {
		ttl := 5 * time.Minute
		if q.Status == "unavailable" {
			ttl = 30 * time.Second
		}
		if s.now().Sub(s.quotaAt) < ttl {
			return nil
		}
	}
	s.quotaAt, s.quotaFor = s.now(), id
	return s.c.ReadQuota(id)
}

// QuotaOpened reads the quota when the user opens the usage popover, unless a
// recent reading is still fresh. Versta never reads quotas on its own at
// start, in the background or on a timer (VERSTA-FINAL §0.1); opening the
// popover is the user asking.
func (v *Versta) QuotaOpened() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.readQuota(false), nil })
}

func (v *Versta) RefreshQuota() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.readQuota(true), nil })
}

func (s *Store) fillQuotaView(app *AppView, v *QuotaView, q *proto.AccountQuota) {
	if q == nil {
		// Not read yet: say so, which also shows the refresh button.
		v.Summary = locales.QuotaNotRead()
		if v.Loading {
			v.Summary = locales.QuotaLoading()
		}
		return
	}
	if q.Status == "unsupported" {
		if v.URL == "" {
			app.Quota = nil
		}
		return
	}
	if q.Status != "" {
		v.Summary = locales.QuotaError()
		if v.Loading {
			v.Summary = locales.QuotaLoading()
		}
		return
	}
	if !q.UpdatedAt.IsZero() {
		at := q.UpdatedAt.Local()
		if y, m, d := s.now().Date(); at.Year() == y && at.Month() == m && at.Day() == d {
			v.Updated = at.Format("15:04")
		} else {
			v.Updated = at.Format("01-02 15:04")
		}
	}
	if q.RefreshFailed && !v.Loading {
		defer func() {
			if v.Detail != "" {
				v.Detail += " · "
			}
			v.Detail += locales.QuotaRefreshFailed()
		}()
	}
	if q.Plan != "" {
		app.Plan = q.Plan
	}
	if q.Remaining != nil {
		currency := q.Currency + " "
		if q.Currency == "USD" {
			currency = "$"
		} else if q.Currency == "CNY" {
			currency = "¥"
		}
		money := func(value float64) string { return fmt.Sprintf("%s%.2f", currency, value) }
		v.Label = locales.QuotaBalance()
		v.Summary = locales.QuotaLeft() + " " + money(*q.Remaining)
		if q.Total != nil {
			v.Label = locales.QuotaKeyLimit()
			v.Summary += " / " + money(*q.Total)
			if *q.Total > 0 {
				pct := int(100 * max(0, min(1, *q.Remaining / *q.Total)))
				v.Percent = &pct
			}
		}
	} else if q.RemainingPct >= 0 && q.RemainingPct <= 100 {
		v.Percent = &q.RemainingPct
		v.Summary = locales.QuotaRemaining(q.RemainingPct)
		if q.Window != "" {
			v.Label += " · " + q.Window
		}
		reset := quotaReset(s.now(), q.ResetAt)
		switch {
		case reset != "" && q.Detail != "":
			v.Detail = reset + " · " + q.Detail
		case reset != "":
			v.Detail = reset
		case q.Detail != "":
			v.Detail = q.Detail
		}
	} else if q.Detail != "" {
		v.Summary = q.Detail
	}
}

func (s *Store) accountFooter(app *AppView) {
	if cur := s.c.Current; cur != nil && cur.Engine != "" {
		eng := cur.Engine
		engID := s.engineQuotaID(*cur)
		app.Account = engineName(eng)
		v := &QuotaView{Label: locales.UsageQuota(), Loading: s.c.QuotaReading == engID}
		if cur.Model != "" {
			v.Model = cur.Model
		}
		switch eng {
		case "codex":
			v.URL = "https://chatgpt.com/codex/settings/usage"
		case "grok":
			v.URL = "https://grok.com/dashboard"
		case "pi":
			switch engID {
			case "engine:pi/xai":
				v.URL = "https://grok.com/dashboard"
			case "engine:pi/openai-codex":
				v.URL = "https://chatgpt.com/codex/settings/usage"
			default:
				return
			}
			if q := s.c.EngineQuotas[engID]; q != nil && q.Status == "unsupported" {
				return // signed in with a key
			}
		default:
			return // it tells no quota
		}
		app.Quota = v
		s.fillQuotaView(app, v, s.c.EngineQuotas[engID])
		return
	}
	a := s.activeAccount()
	if a == nil {
		return
	}
	app.Account = a.Name
	app.AccountID = a.ID
	if len(s.c.Accounts) > 1 {
		app.Accounts = make([]Option, 0, len(s.c.Accounts))
		for _, acc := range s.c.Accounts {
			app.Accounts = append(app.Accounts, Option{ID: acc.ID, Name: or(acc.Name, acc.ID)})
		}
	}
	app.Plan = locales.ApiKey()
	if a.Subscription {
		app.Plan = locales.Subscription()
	}
	v := &QuotaView{Label: locales.UsageQuota(), Loading: s.c.QuotaReading == a.ID}
	app.Quota = v
	if c := s.c.Current; c != nil {
		v.Model = c.Model
	}
	if m, ok := s.modelInfo(); ok && m.Name != "" {
		v.Model = m.Name
	}
	switch a.Provider {
	case "xai":
		v.URL = "https://console.x.ai/"
		if a.Subscription {
			v.URL = "https://grok.com/dashboard"
		}
	case "openai":
		v.URL = "https://platform.openai.com/usage"
		if a.Subscription {
			v.URL = "https://chatgpt.com/codex/settings/usage"
		}
	case "openrouter":
		v.URL = "https://openrouter.ai/activity"
	case "deepseek":
		v.URL = "https://platform.deepseek.com/usage"
	}
	s.fillQuotaView(app, v, a.Quota)
}
