package view

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestSnoozedSessionsComeBackOnTop(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local) // a Friday
	s := NewStore("", nil, func(Patch) {})
	s.now = func() time.Time { return now }
	s.c.Phase = client.Ready
	s.c.Sessions = []proto.Session{
		{ID: "new", Cwd: "/w", Updated: now},
		{ID: "old", Cwd: "/w", Updated: now.Add(-3 * time.Hour)},
		{ID: "off", Cwd: "/w", Updated: now.Add(-5 * time.Hour), SnoozedUntil: now.Add(time.Hour)},
	}
	ids := func() (out []string) {
		for _, r := range s.sessionRows() {
			out = append(out, r.ID+" "+string(r.Group))
		}
		return
	}
	if got := ids(); !slices.Equal(got, []string{"new recent", "old recent"}) {
		t.Fatal(got)
	}
	s.showArchived = true
	if got := ids(); !slices.Equal(got, []string{"new recent", "old recent", "off snoozed"}) {
		t.Fatal(got)
	}
	s.showArchived = false
	s.c.Marks["off"] = "wait"
	if got := ids(); got[0] != "off waiting" {
		t.Fatal("hid what waits for the user", got)
	}
	delete(s.c.Marks, "off")
	now = now.Add(time.Hour)
	if got := ids(); !slices.Equal(got, []string{"off recent", "new recent", "old recent"}) {
		t.Fatal(got)
	}
	s.c.Sessions[0].Updated = now.Add(time.Minute)
	if got := ids(); got[0] != "new recent" || got[1] != "off recent" {
		t.Fatal("stays above newer work", got)
	}
}

func TestSnoozeTimes(t *testing.T) {
	at := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, time.Local) }
	for now, want := range map[time.Time]string{
		at(25, 12, 0):  "hour 25 13:00, evening 25 18:00, tomorrow 26 09:00, monday 28 09:00",
		at(25, 17, 30): "hour 25 18:30, tomorrow 26 09:00, monday 28 09:00",
		at(27, 20, 0):  "hour 27 21:00, tomorrow 28 09:00", // on a Sunday they are one
		at(21, 8, 0):   "hour 21 09:00, evening 21 18:00, tomorrow 22 09:00, monday 28 09:00",
	} {
		var got []string
		for _, c := range snoozeTimes(now) {
			got = append(got, c.id+c.at.Format(" 02 15:04"))
		}
		if strings.Join(got, ", ") != want {
			t.Errorf("%v: %v", now, got)
		}
	}
}

func TestQuotaBack(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local)
	s := NewStore("", nil, func(Patch) {})
	s.now = func() time.Time { return now }
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "x", Engine: "grok"}
	s.c.Turns = []client.Turn{{Seq: 1, End: now.Add(-time.Minute)}}
	notice := []Item{{ID: "n", Kind: ItemNotice, Text: "429 rate limit (the server asks to wait 3600 s)", Error: &proto.ErrorInfo{Category: proto.ErrQuota}}, {Kind: ItemTurnSummary}}
	r := s.resumeView(notice)
	if r == nil || r.Item != "n" || r.Set || !strings.Contains(r.Text, "12:59") {
		t.Fatalf("%+v", r)
	}
	notice[0].Text = "429 quota exceeded"
	if r := s.resumeView(notice); r != nil {
		t.Fatalf("no time is known: %+v", r)
	}
	s.c.EngineQuotas["engine:grok"] = &proto.AccountQuota{RemainingPct: 0, ResetAt: now.Add(26 * time.Hour)}
	if r := s.resumeView(notice); r == nil || !strings.Contains(r.Text, "12-26 14:00") {
		t.Fatalf("%+v", r)
	}
	s.c.EngineQuotas["engine:grok"].RemainingPct = 40
	if r := s.resumeView(notice); r != nil {
		t.Fatalf("the plan is not used up: %+v", r)
	}
	s.c.Current.ResumeAt = now.Add(time.Hour)
	if r := s.resumeView(notice); r == nil || !r.Set || !strings.Contains(r.Text, "13:00") {
		t.Fatalf("%+v", r)
	}
	notice[0].Error.Category = proto.ErrAuth
	if r := s.resumeView(notice); r != nil {
		t.Fatalf("%+v", r)
	}
}
