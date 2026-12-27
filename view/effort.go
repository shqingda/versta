package view

import (
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/shqingda/versta/proto"
)

type modelKey struct{ account, model string }

type sessionAccount struct{ session, account string }

func (s *Store) effortKey(account, model string) modelKey {
	if account == "" {
		account = s.account()
	}
	if model == "" && s.c.Settings != nil && s.c.Settings.Account == account {
		model = s.c.Settings.Model
	}
	provider, _, _ := strings.Cut(account, "/")
	for _, a := range s.c.Accounts {
		if a.ID != account {
			continue
		}
		if a.Provider != "" {
			provider = a.Provider
		}
		if model == "" {
			model = a.Model
		}
		break
	}
	if model == "" {
		for _, m := range s.models[account] {
			if m.Default {
				model = m.ID
				break
			}
		}
	}
	if model == "" && len(s.models[account]) > 0 {
		model = s.models[account][0].ID
	}
	if model != "" && provider != "" && !strings.HasPrefix(model, provider+"/") {
		model = provider + "/" + model
	}
	return modelKey{account, model}
}

// modelLevels is what is known of one model of one account.
type modelLevels struct {
	model proto.Model
	asked bool
	// retry is when to ask again after a failure, zero after none.
	retry time.Time
}

const levelsRetry = 10 * time.Second

func (s *Store) requestEfforts(account, model, session string) []proto.Command {
	var key modelKey
	if strings.HasPrefix(account, "engine:") {
		m := s.catalogModel(account, model)
		if m.ID == "" || len(m.Efforts) > 0 {
			return nil // unknown, or the list says it all
		}
		key = modelKey{account, m.ID}
	} else if key = s.effortKey(account, model); key.account == "" || key.model == "" {
		return nil
	}
	if s.levels == nil {
		s.levels = make(map[modelKey]*modelLevels)
	}
	l := s.levels[key]
	if l == nil {
		l = &modelLevels{}
		s.levels[key] = l
	}
	if l.asked && (l.retry.IsZero() || s.now().Before(l.retry)) {
		return nil
	}
	l.asked, l.retry = true, time.Time{}
	q := proto.ModelsQuery{Account: key.account, Model: key.model, SessionID: session}
	return []proto.Command{s.c.ReadModelOptions(q, func(m proto.Model, ok bool) {
		if !ok {
			l.retry = s.now().Add(levelsRetry)
			return
		}
		l.model = m
	})}
}

// refreshEngine has the lists of an external agent asked for again: its
// sign-in and settings may have changed outside Versta. What is known stays
// up until the answer comes, which the daemon has at hand if nothing changed.
func (s *Store) refreshEngine(engine string) {
	account := "engine:" + engine
	delete(s.modelsAsked, account)
	for k, l := range s.levels {
		if k.account == account {
			l.asked = false
		}
	}
}

// catalogModel is the model in the account's list; none named is its default.
func (s *Store) catalogModel(account, model string) proto.Model {
	for _, m := range s.models[account] {
		if m.ID == model || model == "" && m.Default {
			return m
		}
	}
	return proto.Model{}
}

func (s *Store) modelForEffort(cur proto.Session) proto.Model {
	if cur.Engine != "" {
		account := "engine:" + cur.Engine
		m := s.catalogModel(account, cur.Model)
		if l := s.levels[modelKey{account, m.ID}]; l != nil && len(m.Efforts) == 0 && l.model.ID != "" {
			return l.model
		}
		return m
	}
	k := s.effortKey(cur.Account, cur.Model)
	if l := s.levels[k]; l != nil && l.model.ID != "" {
		return l.model
	}
	return s.catalogModel(k.account, k.model)
}

func effortLabel(id string) string {
	for _, e := range efforts {
		if e.id == id {
			return e.name.text()
		}
	}
	r, n := utf8.DecodeRuneInString(id)
	if n == 0 {
		return ""
	}
	return string(unicode.ToUpper(r)) + id[n:]
}

func effortOptions(m proto.Model, ogma bool) []Option {
	out := []Option{}
	for _, id := range m.Efforts {
		if id == "" {
			continue
		}
		if ogma && id == "auto" {
			id = ""
		}
		if !slices.ContainsFunc(out, func(o Option) bool { return o.ID == id }) {
			out = append(out, Option{id, effortLabel(id)})
		}
	}
	return out
}

func (s *Store) currentEfforts() []Option {
	if s.c.Current == nil {
		return nil
	}
	return effortOptions(s.modelForEffort(*s.c.Current), s.c.Current.Engine == "")
}

func (s *Store) setEffortView(v *CurrentView, cur proto.Session) {
	m := s.modelForEffort(cur)
	v.Efforts = effortOptions(m, cur.Engine == "")
	v.Effort, v.EffortName = cur.Effort, ""
	if !slices.Contains(m.Efforts, cur.Effort) {
		v.Effort = m.DefaultEffort
		if cur.Engine == "" && v.Effort == "auto" {
			v.Effort = ""
		}
	}
	if v.Effort != "" && slices.Contains(m.Efforts, v.Effort) {
		v.EffortName = effortLabel(v.Effort)
	}
}

func matchesEffort(o Option, q string) bool {
	for _, e := range efforts {
		if e.id == o.ID {
			return e.name.matches(q, e.id)
		}
	}
	return strings.Contains(strings.ToLower(o.Name+" "+o.ID), q)
}
