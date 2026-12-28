package view

import (
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// ResumeView offers to go on with a turn its quota ended, once that is back.
type ResumeView struct {
	// Item is the notice it belongs to.
	Item string `json:"item"`
	Text string `json:"text"`
	// Set is that the session goes on by itself then.
	Set bool `json:"set,omitempty"`
}

var serverWait = regexp.MustCompile(`the server asks to wait (\d+) s\)`)

// resumeView is the offer on the last notice, nil when the turn did not end
// for its quota or nothing tells when that is back.
func (s *Store) resumeView(items []Item) *ResumeView {
	it := lastNotice(items)
	if it == nil || it.Error == nil || it.Error.Category != proto.ErrQuota || s.c.Current == nil {
		return nil
	}
	at, set := s.c.Current.ResumeAt, true
	if at.IsZero() {
		at, set = s.quotaBack(it.Text), false
	}
	if at.IsZero() {
		return nil
	}
	clock := laterClock(s.now(), at)
	if set {
		return &ResumeView{Item: it.ID, Text: locales.ResumesAt(clock), Set: true}
	}
	return &ResumeView{Item: it.ID, Text: locales.QuotaBackAt(clock)}
}

// quotaBack is when a turn that failed with text can go on: what the server
// asked to wait, else when the used-up plan resets. Zero when unknown.
func (s *Store) quotaBack(text string) time.Time {
	c := s.c
	now := s.now()
	if m := serverWait.FindStringSubmatch(text); m != nil && len(c.Turns) > 0 {
		if n, err := strconv.Atoi(m[1]); err == nil && !c.Turns[len(c.Turns)-1].End.IsZero() {
			if at := c.Turns[len(c.Turns)-1].End.Add(time.Duration(n) * time.Second); at.After(now) {
				return at
			}
		}
		return time.Time{}
	}
	if q := s.activeQuota(); q != nil && q.Status == "" && q.RemainingPct >= 0 && q.RemainingPct <= 1 && q.ResetAt.After(now) {
		return q.ResetAt
	}
	return time.Time{}
}

func (s *Store) activeQuota() *proto.AccountQuota {
	if id := s.activeEngineQuotaID(); id != "" {
		return s.c.EngineQuotas[id]
	}
	if a := s.activeAccount(); a != nil {
		return a.Quota
	}
	return nil
}

// quotaEnded reads the plan's usage once after a turn that failed for it, to
// tell when it resets.
func (s *Store) quotaEnded() []proto.Command {
	c := s.c
	if c.Busy || len(c.Entries) == 0 || len(c.Turns) == 0 {
		return nil
	}
	e, seq := c.Entries[len(c.Entries)-1], c.Turns[len(c.Turns)-1].Seq
	if e.Note != "turn_fail" || s.quotaTurn == seq || proto.ClassifyError("", e.Text).Category != proto.ErrQuota {
		return nil
	}
	s.quotaTurn = seq
	return s.readQuota(true)
}

// laterClock is a time to come: "14:11", or with its day when not today.
func laterClock(now, at time.Time) string {
	now, at = now.Local(), at.Local()
	if y, m, d := now.Date(); at.Year() == y && at.Month() == m && at.Day() == d {
		return at.Format("15:04")
	}
	return at.Format("01-02 15:04")
}

// ResumeLater has the session go on by itself when its quota is back, or not.
func (v *Versta) ResumeLater(sessionID string, on bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		if err := s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		var at time.Time
		if on {
			it := lastNotice(s.items())
			if it == nil {
				return nil, errNoRequest
			}
			if at = s.quotaBack(it.Text); at.IsZero() {
				return nil, errNoRequest
			}
			at = at.Add(time.Minute) // its clock may be a little behind
		}
		return s.c.Flag(proto.SessionFlag{SessionID: sessionID, Resume: &at})
	})
}

// snoozeTimes are the times a session can be put off to.
func snoozeTimes(now time.Time) []struct {
	id, name string
	at       time.Time
} {
	now = now.Local()
	day := func(days, hour int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+days, hour, 0, 0, 0, now.Location())
	}
	monday := (int(time.Monday)-int(now.Weekday())+6)%7 + 1
	type choice = struct {
		id, name string
		at       time.Time
	}
	out := []choice{{"hour", locales.SnoozeHour(), now.Add(time.Hour)}}
	if evening := day(0, 18); evening.After(now.Add(time.Hour)) {
		out = append(out, choice{"evening", locales.SnoozeEvening(), evening})
	}
	out = append(out, choice{"tomorrow", locales.SnoozeTomorrow(), day(1, 9)})
	if monday > 1 {
		out = append(out, choice{"monday", locales.SnoozeMonday(), day(monday, 9)})
	}
	return out
}

// SnoozeChoice is a time to put a session off to.
type SnoozeChoice struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Time string `json:"time"`
}

// SnoozeChoices are the times to offer now.
func (v *Versta) SnoozeChoices() []SnoozeChoice {
	out := []SnoozeChoice{}
	for _, c := range snoozeTimes(v.s.now()) {
		out = append(out, SnoozeChoice{ID: c.id, Name: c.name, Time: laterClock(v.s.now(), c.at)})
	}
	return out
}

// Snooze puts the session id off to one of SnoozeChoices, "" back into the
// sidebar.
func (v *Versta) Snooze(id, choice string) error {
	return v.s.act(func() ([]proto.Command, error) {
		var until time.Time
		for _, c := range snoozeTimes(v.s.now()) {
			if c.id == choice {
				until = c.at
			}
		}
		if choice != "" && until.IsZero() {
			return nil, errNoRequest
		}
		return v.s.c.Flag(proto.SessionFlag{SessionID: id, Snooze: &until})
	})
}

// snoozed is a session put off to later that nothing brought back.
func (s *Store) snoozed(x proto.Session) bool {
	if !x.SnoozedUntil.After(s.now()) {
		return false
	}
	m := s.mark(x)
	return m != "wait" && m != "run"
}

// wokenFirst is the sessions as listed, newest first, with those back from
// being put off where a change at that moment would have put them.
func wokenFirst(now time.Time, sessions []proto.Session) []proto.Session {
	woke := func(x proto.Session) bool { return x.SnoozedUntil.After(x.Updated) && !x.SnoozedUntil.After(now) }
	if !slices.ContainsFunc(sessions, woke) {
		return sessions
	}
	out := make([]proto.Session, 0, len(sessions))
	var back []proto.Session
	for _, x := range sessions {
		if woke(x) {
			back = append(back, x)
		} else {
			out = append(out, x)
		}
	}
	slices.SortStableFunc(back, func(a, b proto.Session) int { return a.SnoozedUntil.Compare(b.SnoozedUntil) })
	for _, x := range back {
		i := slices.IndexFunc(out, func(y proto.Session) bool {
			return !y.Updated.After(x.SnoozedUntil) && !y.SnoozedUntil.After(x.SnoozedUntil)
		})
		if i < 0 {
			i = len(out)
		}
		out = slices.Insert(out, i, x)
	}
	return out
}

// lastNotice is the notice a turn ended with, past what it changed and made.
func lastNotice(items []Item) *Item {
	i := len(items) - 1
	for i > 0 && (items[i].Kind == ItemTurnSummary || items[i].Kind == ItemPreview) {
		i--
	}
	if i < 0 || items[i].Kind != ItemNotice {
		return nil
	}
	return &items[i]
}

// restView is how the last turn came to rest, nil when it simply finished or
// something was said after it.
func restView(items []Item) *RestView {
	for i := len(items) - 1; i >= 0; i-- {
		switch it := items[i]; it.Kind {
		case ItemNotice:
			switch {
			case it.Tone == ToneWarn && it.Detail == "stalled":
				return &RestView{Item: it.ID, Text: it.Text, Action: RestStop}
			case it.Tone == ToneWarn && (it.Detail == "continue" || it.Detail == "missing_end"):
				return &RestView{Item: it.ID, Text: it.Text, Action: RestContinue}
			case it.Tone == ToneBad:
				return nil // its card says how to go on
			}
		case ItemUserMessage, ItemAgentMessage:
			return nil
		}
	}
	return nil
}
