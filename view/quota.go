package view

import (
	"encoding/json"
	"fmt"
	"strings"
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
		models := s.c.ModelLists[id]
		if models == nil {
			models = s.models[id]
		}
		if p := startProvider(models, cur.Model); p != "" {
			id += "/" + p
		}
	}
	return id
}

func (s *Store) activeQuotaID() string {
	if id := s.activeEngineQuotaID(); id != "" {
		return id
	}
	if a := s.activeAccount(); a != nil && a.Provider != "" {
		return a.ID
	}
	return ""
}

func (s *Store) readQuota(force bool) []proto.Command {
	return s.readQuotaFor(s.activeQuotaID(), force)
}

func (s *Store) readQuotaFor(id string, force bool) []proto.Command {
	if id == "" || s.c.Phase != client.Ready || s.c.QuotaReading(id) {
		return nil
	}
	s.restoreQuota(id)
	q := s.c.Quota(id)
	// A good reading is fresh by when it was taken, which also covers one
	// Codex reported during a turn.
	if !force && q != nil && q.Status == "" && !q.RefreshFailed && !q.UpdatedAt.IsZero() && s.now().Sub(q.UpdatedAt) < 5*time.Minute {
		return nil
	}
	if !force && q != nil {
		ttl := 5 * time.Minute
		if q.Status == "unavailable" {
			ttl = 30 * time.Second
		}
		if s.now().Sub(s.quotaAt[id]) < ttl {
			return nil
		}
	}
	s.quotaAt[id] = s.now()
	return s.c.ReadQuota(id)
}

// Only follow live account changes and turn ends. Rendering, history replay
// and re-opening the same session must never poll a provider or launch a CLI.
func (s *Store) trackQuota(f proto.Frame) {
	if f.Type == proto.FrameEvent && f.Event != nil && f.Event.Type == proto.EventTurnEnd {
		s.queueTurnQuota(*f.Event)
	}
	if s.c.Phase != client.Ready || (f.Type != proto.FrameResponse && (f.Event == nil || f.Event.Type != proto.EventSession)) {
		return
	}
	id := s.activeQuotaID()
	if !s.canAutoReadQuota(id) {
		s.quotaSource = ""
		return
	}
	if id == s.quotaSource {
		return
	}
	s.quotaSource = id
	s.send(s.readQuotaFor(id, true))
}

func (s *Store) canAutoReadQuota(id string) bool {
	if id == "" {
		return false
	}
	if q := s.c.Quota(id); q != nil && q.Status == "unsupported" {
		return false
	}
	if engine, ok := strings.CutPrefix(id, "engine:"); ok {
		switch id {
		case "engine:codex", "engine:grok", "engine:pi/xai", "engine:pi/openai-codex":
		default:
			return false
		}
		engine, _, _ = strings.Cut(engine, "/")
		if s.signedOut(engine) {
			return false
		}
		if s.c.Settings != nil {
			for _, agent := range s.c.Settings.External {
				if agent.ID == engine {
					return agent.Enabled
				}
			}
		}
		return true
	}
	for _, a := range s.c.Accounts {
		if a.ID == id {
			return a.Provider != ""
		}
	}
	return false
}

func (s *Store) queueTurnQuota(e proto.Event) {
	var id string
	if e.SessionID == "" {
		return
	}
	if e.SessionID == s.currentID() {
		id = s.activeQuotaID()
	} else {
		for _, session := range s.c.Sessions {
			if session.ID == e.SessionID {
				id = session.Account
				if session.Engine != "" {
					id = s.engineQuotaID(session)
				}
				break
			}
		}
	}
	if !s.canAutoReadQuota(id) {
		return
	}
	// Allow the provider to settle usage, except when we need its reset
	// time to offer "resume later". Keep a trailing read behind a busy one.
	now := s.now()
	at := now.Add(2 * time.Second)
	var end proto.TurnEnd
	if json.Unmarshal(e.Data, &end) == nil && end.Error != "" && proto.ClassifyError("", end.Error).Category == proto.ErrQuota {
		at = now
	}
	if old, ok := s.quotaDue[id]; !ok || old.After(now) {
		s.quotaDue[id] = at
	}
}

// The first attempt after a reset consumes it, even if the read fails
// or the provider still returns the old reset time.
func (s *Store) quotaReset() time.Time {
	id := s.quotaSource
	if id != "" && s.quotaDue[id].IsZero() && !s.c.QuotaReading(id) {
		if q := s.c.Quota(id); q != nil && q.ResetAt.After(s.quotaAt[id]) && q.ResetAt.After(q.UpdatedAt) {
			return q.ResetAt
		}
	}
	return time.Time{}
}

// Share the store's frame timer so an idle app never polls.
func (s *Store) nextQuota() (time.Duration, bool) {
	if s.c.Phase != client.Ready {
		return 0, false
	}
	next := s.quotaReset()
	for id, at := range s.quotaDue {
		if !s.c.QuotaReading(id) && (next.IsZero() || at.Before(next)) {
			next = at
		}
	}
	if next.IsZero() {
		return 0, false
	}
	return max(0, next.Sub(s.now())), true
}

func (s *Store) refreshDueQuotas() {
	if s.c.Phase != client.Ready {
		return
	}
	now := s.now()
	if at := s.quotaReset(); !at.IsZero() && !at.After(now) {
		s.quotaDue[s.quotaSource] = now
	}
	for id, at := range s.quotaDue {
		if at.After(now) || s.c.QuotaReading(id) {
			continue
		}
		delete(s.quotaDue, id)
		if s.canAutoReadQuota(id) {
			s.send(s.readQuotaFor(id, true))
			s.dirty = true
		} else {
			s.quotaAt[id] = now
		}
	}
}

// QuotaFocused refreshes a stale reading after switching back to the app.
func (v *Versta) QuotaFocused() {
	s := v.s
	s.call(func() {
		id := s.quotaSource
		if !s.canAutoReadQuota(id) || s.c.Phase != client.Ready {
			return
		}
		last := s.quotaAt[id]
		if q := s.c.Quota(id); q != nil && q.UpdatedAt.After(last) {
			last = q.UpdatedAt
		}
		if s.now().Sub(last) >= time.Minute {
			s.send(s.readQuotaFor(id, true))
		}
	})
}

// QuotaOpened loads the active quota for the sidebar or popover, reusing fresh readings.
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
			v.Updated = at.Format("15:04:05")
		} else {
			v.Updated = at.Format("01-02 15:04")
		}
		if q.RefreshFailed {
			v.Updated = locales.QuotaLastSuccess(v.Updated)
		} else {
			v.Updated = locales.QuotaUpdated() + " " + v.Updated
		}
	} else if q.RefreshFailed {
		v.Updated = locales.QuotaRefreshFailed()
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
			v.Label += " " + q.Window
		}
		reset := quotaReset(s.now(), q.ResetAt)
		switch {
		case strings.Contains(strings.ToLower(q.Detail), "reset"):
			v.Detail = q.Detail // says when itself
		case reset != "" && q.Detail != "":
			v.Detail = reset + locales.ClauseSeparator() + q.Detail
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
		v := &QuotaView{Label: locales.UsageQuota(), Loading: s.c.QuotaReading(engID)}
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
	v := &QuotaView{Label: locales.UsageQuota(), Loading: s.c.QuotaReading(a.ID)}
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
