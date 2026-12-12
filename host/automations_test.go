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
