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

func (s *Store) readQuota(force bool) []proto.Command {
	a := s.activeAccount()
	if s.c.Phase != client.Ready || a == nil || a.Provider == "" || s.c.QuotaReading == a.ID {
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

func (s *Store) accountFooter(app *AppView) {
	a := s.activeAccount()
	if a == nil {
		return
	}
	app.Account = a.Name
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
	q := a.Quota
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
		v.Detail = quotaReset(s.now(), q.ResetAt)
	}
}
