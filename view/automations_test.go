package view

import (
	"testing"
	"time"
)

// A trigger the sheet makes reads back as itself.
func TestTriggerRoundTrip(t *testing.T) {
	for _, tr := range []Trigger{
		{Repeat: "daily", At: "09:00"},
		{Repeat: "weekdays", At: "17:30"},
		{Repeat: "weekly", At: "02:05", Weekday: 5},
		{Repeat: "hourly"},
		{Repeat: "every", Every: "30m"},
		{Repeat: "every", Every: "2h"},
		{Repeat: "cron", Cron: "*/15 9-17 * * 1-5"},
	} {
		sched, err := tr.schedule()
		if err != nil {
			t.Fatalf("%+v: %v", tr, err)
		}
		if got := triggerOf(sched); got != tr {
			t.Errorf("%+v → %q → %+v", tr, sched, got)
		}
	}
	for _, bad := range []Trigger{{Repeat: "daily", At: "25:00"}, {Repeat: "every", Every: "10s"}, {Repeat: "cron", Cron: "* *"}, {Repeat: "weekly", At: "09:00", Weekday: 9}} {
		if s, err := bad.schedule(); err == nil {
			t.Errorf("%+v made %q", bad, s)
		}
	}
	if got := triggerOf("@daily"); got != (Trigger{Repeat: "daily", At: "00:00"}) {
		t.Errorf("@daily: %+v", got)
	}
}

func TestWhen(t *testing.T) {
	now := time.Date(2026, 12, 10, 15, 0, 0, 0, time.Local) // a Thursday
	for at, want := range map[time.Time]string{
		now.Add(time.Hour):       "今天 16:00",
		now.Add(18 * time.Hour):  "明天 09:00",
		now.Add(-20 * time.Hour): "昨天 19:00",
		now.Add(66 * time.Hour):  "周日 09:00",
		now.Add(240 * time.Hour): "12-20 15:00",
	} {
		if got := when(now, at); got != want {
			t.Errorf("%v: %q, want %q", at, got, want)
		}
	}
}
