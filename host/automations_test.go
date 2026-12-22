package host

import (
	"testing"
	"time"
)

func TestNextCronRun(t *testing.T) {
	base := time.Date(2026, 11, 18, 8, 15, 0, 0, time.UTC)
	next, err := NextCronRun("0 9 * * 1-5", base)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC) // 2026-11-18 is Wednesday
	if !next.Equal(want) {
		t.Fatalf("got %v, want %v", next, want)
	}

	nextH, err := NextCronRun("@hourly", base)
	if err != nil {
		t.Fatal(err)
	}
	if !nextH.Equal(want) {
		t.Fatalf("@hourly got %v, want %v", nextH, want)
	}

	nextE, err := NextCronRun("@every 30m", base)
	if err != nil {
		t.Fatal(err)
	}
	if !nextE.Equal(base.Add(30 * time.Minute)) {
		t.Fatalf("@every 30m got %v", nextE)
	}

	if _, err := NextCronRun("bad cron", base); err == nil {
		t.Fatal("expected error for invalid cron")
	}
}

func TestCronDays(t *testing.T) {
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct{ expr, from, want string }{
		{"0 9 * * 7", "2026-12-22 10:00", "2026-12-27 09:00"},
		{"0 9 * * 5-7", "2026-12-26 10:00", "2026-12-27 09:00"},
		{"5/10 * * * *", "2026-12-22 10:06", "2026-12-22 10:15"},
		{"5/10 * * * *", "2026-12-22 10:55", "2026-12-22 11:05"},
		{"0 9 1 * 1", "2026-12-22 10:00", "2026-12-28 09:00"},   // the Monday
		{"0 9 1 * 1", "2026-12-28 10:00", "2027-01-01 09:00"},   // the first
		{"0 9 1 * *", "2026-12-22 10:00", "2027-01-01 09:00"},   // only the first
		{"0 9 */2 * 1", "2026-12-22 10:00", "2027-01-11 09:00"}, // a Monday with an odd date
		{"30 0 29 2 *", "2026-12-22 10:00", "2028-02-29 00:30"},
	} {
		got, err := NextCronRun(c.expr, at(c.from))
		if err != nil || !got.Equal(at(c.want)) {
			t.Errorf("%s after %s: %v, %v; want %s", c.expr, c.from, got, err, c.want)
		}
	}
	for _, bad := range []string{"0 9 * * 8", "0 9 31 2 *", "60 * * * *"} {
		if got, err := NextCronRun(bad, at("2026-12-22 10:00")); err == nil {
			t.Errorf("%s: %v", bad, got)
		}
	}
}
