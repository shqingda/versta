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
		return "engine:" + s.c.Current.Engine
	}
	return ""
}

func (s *Store) readQuota(force bool) []proto.Command {
	if s.c.Phase != client.Ready {
		return nil
	}
	if engID := s.activeEngineQuotaID(); engID != "" {
		if s.c.QuotaReading == engID {
			return nil
		}
		if !force && s.c.EngineQuotas[engID] != nil && s.quotaFor == engID && s.now().Sub(s.quotaAt) < 5*time.Minute {
			return nil
		}
		s.quotaAt, s.quotaFor = s.now(), engID
		return s.c.ReadQuota(engID)
	}
	a := s.activeAccount()
	if a == nil || a.Provider == "" || s.c.QuotaReading == a.ID {
		return nil
	}
	if !force && a.Quota != nil && s.quotaFor == a.ID && s.now().Sub(s.quotaAt) < 5*time.Minute {
		return nil
	}
	s.quotaAt, s.quotaFor = s.now(), a.ID
	return s.c.ReadQuota(a.ID)
}

func (v *Versta) RefreshQuota() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.readQuota(true), nil })
}

func (s *Store) fillQuotaView(app *AppView, v *QuotaView, q *proto.AccountQuota) {
	if q == nil {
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
		return
	}
	if !q.UpdatedAt.IsZero() {
		v.Updated = q.UpdatedAt.Local().Format("15:04")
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
		engID := "engine:" + eng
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
		case "opencode":
			v.URL = "https://opencode.ai/"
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
