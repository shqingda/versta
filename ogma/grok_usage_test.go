package ogma

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseGrokUsageRows(t *testing.T) {
	for _, c := range []struct {
		out    string
		pct    int
		window string
		detail string
	}{
		{"Usage\nWeekly limit   42% used   Resets December 20, 10:00\nMonthly limit  10% used   Resets January 1, 00:00\n", 58, "7d", "Resets December 20, 10:00"},
		{"Weekly limit 30% left\n", 30, "7d", ""},
		{"Plan: SuperGrok\nWeekly limit: 12.5%\nNext reset: Dec 20\n", 88, "7d", "Next reset: Dec 20"},
		{"Monthly limit 95% used\nWeekly limit 20% used\n", 5, "monthly", ""},
	} {
		q, ok := parseGrokUsageOutput(c.out)
		if !ok || q.RemainingPct != c.pct || q.Window != c.window || q.Detail != c.detail {
			t.Errorf("%q: %+v", c.out, q)
		}
	}
	if q, ok := parseGrokUsageOutput("Usage limits are managed by your team.\n"); !ok || q.Detail == "" || q.RemainingPct != -1 {
		t.Errorf("team-managed: %+v", q)
	}
	if _, ok := parseGrokUsageOutput(""); ok {
		t.Error("empty output parsed")
	}
}

func TestGrokResetTime(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local)
	for text, want := range map[string]time.Time{
		"Next reset: December 26, 14:11": time.Date(2026, 12, 26, 14, 11, 0, 0, time.Local),
		"Resets January 1, 00:00":        time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local),
		"Next reset: Dec 20":             {},
		"Managed by your team":           {},
	} {
		if at := grokResetTime(text, now); !at.Equal(want) {
			t.Errorf("%s: %v", text, at)
		}
	}
}

// A failed `grok usage` says why, once: no second process, no ACP detour.
func TestGrokUsageFailureIsOneProcess(t *testing.T) {
	dir := t.TempDir()
	count := filepath.Join(dir, "count")
	bin := filepath.Join(dir, "grok")
	os.WriteFile(bin, []byte("#!/bin/sh\necho x >> "+count+"\necho 'Error: you are not signed in' >&2\nexit 1\n"), 0o755)
	q, err := grokAccountQuota(context.Background(), bin, dir)
	if err == nil || !strings.Contains(err.Error(), "not signed in") || q.Status != "unavailable" {
		t.Fatalf("%+v %v", q, err)
	}
	b, _ := os.ReadFile(count)
	if n := strings.Count(string(b), "x"); n != 1 {
		t.Fatalf("grok ran %d times", n)
	}
}
