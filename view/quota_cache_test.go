package view

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func floatPtr(v float64) *float64 { return &v }

func TestQuotaCacheRejectsMalformedAndInvalidEntries(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	tsNow := now.Format(time.RFC3339)
	tsFuture := now.Add(2 * time.Minute).Format(time.RFC3339)

	base := composing(t)
	base.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "user@example.org", Subscription: true}}
	key := base.quotaKey("openai")
	if !strings.HasPrefix(key, "v2:") {
		t.Fatalf("expected v2: key prefix, got %q", key)
	}

	cases := []struct {
		name string
		body string
	}{
		{name: "empty file", body: ""},
		{name: "truncated json", body: fmt.Sprintf(`{%q:{"remainingPct":50`, key)},
		{name: "top-level null", body: "null"},
		{name: "top-level array", body: "[]"},
		{name: "top-level number", body: "42"},
		{name: "nested null", body: fmt.Sprintf(`{%q:null}`, key)},
		{name: "wrong entry type", body: fmt.Sprintf(`{%q:"bad"}`, key)},
		{name: "wrong remainingPct string type", body: fmt.Sprintf(`{%q:{"remainingPct":"50","updatedAt":%q}}`, key, tsNow)},
		{name: "wrong remainingPct float type", body: fmt.Sprintf(`{%q:{"remainingPct":50.5,"updatedAt":%q}}`, key, tsNow)},
		{name: "missing remainingPct must not fabricate zero", body: fmt.Sprintf(`{%q:{"updatedAt":%q}}`, key, tsNow)},
		{name: "null remainingPct must not fabricate zero", body: fmt.Sprintf(`{%q:{"remainingPct":null,"updatedAt":%q}}`, key, tsNow)},
		{name: "missing v2 key prefix", body: fmt.Sprintf(`{"legacy-key":{"remainingPct":50,"updatedAt":%q}}`, tsNow)},
		{name: "mixed valid and invalid entry fails closed", body: fmt.Sprintf(`{%q:{"remainingPct":50,"updatedAt":%q},"v2:bad":null}`, key, tsNow)},
		{name: "invalid empty -1 with nil remaining and empty detail", body: fmt.Sprintf(`{%q:{"remainingPct":-1,"updatedAt":%q}}`, key, tsNow)},
		{name: "invalid empty -1 with whitespace detail", body: fmt.Sprintf(`{%q:{"remainingPct":-1,"detail":"   ","updatedAt":%q}}`, key, tsNow)},
		{name: "remainingPct below -1", body: fmt.Sprintf(`{%q:{"remainingPct":-2,"updatedAt":%q}}`, key, tsNow)},
		{name: "remainingPct above 100", body: fmt.Sprintf(`{%q:{"remainingPct":101,"updatedAt":%q}}`, key, tsNow)},
		{name: "negative remaining balance", body: fmt.Sprintf(`{%q:{"remainingPct":-1,"remaining":-0.5,"updatedAt":%q}}`, key, tsNow)},
		{name: "negative total balance", body: fmt.Sprintf(`{%q:{"remainingPct":-1,"remaining":5,"total":-1,"updatedAt":%q}}`, key, tsNow)},
		{name: "total smaller than remaining", body: fmt.Sprintf(`{%q:{"remainingPct":-1,"remaining":15,"total":10,"updatedAt":%q}}`, key, tsNow)},
		{name: "non-empty status", body: fmt.Sprintf(`{%q:{"status":"unavailable","remainingPct":50,"updatedAt":%q}}`, key, tsNow)},
		{name: "refreshFailed true", body: fmt.Sprintf(`{%q:{"refreshFailed":true,"remainingPct":50,"updatedAt":%q}}`, key, tsNow)},
		{name: "missing updatedAt", body: fmt.Sprintf(`{%q:{"remainingPct":50}}`, key)},
		{name: "far-future updatedAt", body: fmt.Sprintf(`{%q:{"remainingPct":50,"updatedAt":%q}}`, key, tsFuture)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "quota.json")
			if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			s := composing(t)
			s.now = func() time.Time { return now }
			s.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "user@example.org", Subscription: true}}
			s.InitQuotaCache(path)
			if len(s.quotaSaved) != 0 {
				t.Fatalf("expected empty cache on %s, got %+v", tc.name, s.quotaSaved)
			}
			s.restoreQuota("openai")
			if q := s.c.Quota("openai"); q != nil {
				t.Fatalf("expected nil restored quota on %s, got %+v", tc.name, q)
			}
		})
	}
}

func TestQuotaCacheAcceptsValidReadings(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name  string
		quota proto.AccountQuota
		check func(t *testing.T, got *proto.AccountQuota)
	}{
		{
			name:  "valid zero percent",
			quota: proto.AccountQuota{RemainingPct: 0, UpdatedAt: now},
			check: func(t *testing.T, got *proto.AccountQuota) {
				if got.RemainingPct != 0 {
					t.Fatalf("got pct=%d, want 0", got.RemainingPct)
				}
			},
		},
		{
			name:  "balance only with -1 percent",
			quota: proto.AccountQuota{RemainingPct: -1, Remaining: floatPtr(12.5), Currency: "USD", UpdatedAt: now},
			check: func(t *testing.T, got *proto.AccountQuota) {
				if got.RemainingPct != -1 || got.Remaining == nil || *got.Remaining != 12.5 {
					t.Fatalf("got %+v", got)
				}
			},
		},
		{
			name:  "balance with total >= remaining",
			quota: proto.AccountQuota{RemainingPct: -1, Remaining: floatPtr(12.5), Total: floatPtr(25.0), Currency: "USD", UpdatedAt: now},
			check: func(t *testing.T, got *proto.AccountQuota) {
				if got.Remaining == nil || *got.Remaining != 12.5 || got.Total == nil || *got.Total != 25.0 {
					t.Fatalf("got %+v", got)
				}
			},
		},
		{
			name:  "balance with zero total (unlimited)",
			quota: proto.AccountQuota{RemainingPct: -1, Remaining: floatPtr(5.0), Total: floatPtr(0.0), UpdatedAt: now},
			check: func(t *testing.T, got *proto.AccountQuota) {
				if got.Remaining == nil || *got.Remaining != 5.0 || got.Total == nil || *got.Total != 0.0 {
					t.Fatalf("got %+v", got)
				}
			},
		},
		{
			name:  "detail only reading",
			quota: proto.AccountQuota{RemainingPct: -1, Detail: "Unlimited", UpdatedAt: now},
			check: func(t *testing.T, got *proto.AccountQuota) {
				if got.Detail != "Unlimited" {
					t.Fatalf("got %+v", got)
				}
			},
		},
		{
			name:  "30s NTP forward skew accepted",
			quota: proto.AccountQuota{RemainingPct: 88, UpdatedAt: now.Add(30 * time.Second)},
			check: func(t *testing.T, got *proto.AccountQuota) {
				if got.RemainingPct != 88 {
					t.Fatalf("got pct=%d, want 88", got.RemainingPct)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "quota.json")
			s1 := composing(t)
			s1.now = func() time.Time { return now }
			s1.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "user@example.org", Subscription: true}}
			s1.InitQuotaCache(path)
			s1.c.QuotaRead("openai", tc.quota)

			s2 := composing(t)
			s2.now = func() time.Time { return now }
			s2.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "user@example.org", Subscription: true}}
			s2.InitQuotaCache(path)
			s2.restoreQuota("openai")
			got := s2.c.Quota("openai")
			if got == nil {
				t.Fatalf("expected restored quota for %s, got nil", tc.name)
			}
			tc.check(t, got)
		})
	}
}

func TestQuotaCacheQuotaReadValidation(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "quota.json")

	s := composing(t)
	s.now = func() time.Time { return now }
	s.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "user@example.org", Subscription: true}}
	s.InitQuotaCache(path)

	bad := []proto.AccountQuota{
		{RemainingPct: -1, UpdatedAt: now},
		{RemainingPct: -1, Detail: "  ", UpdatedAt: now},
		{RemainingPct: -1, Remaining: floatPtr(-1), UpdatedAt: now},
		{RemainingPct: -1, Remaining: floatPtr(math.NaN()), UpdatedAt: now},
		{RemainingPct: -1, Remaining: floatPtr(math.Inf(1)), UpdatedAt: now},
		{RemainingPct: -1, Remaining: floatPtr(20), Total: floatPtr(10), UpdatedAt: now},
		{RemainingPct: -1, Total: floatPtr(math.NaN()), UpdatedAt: now},
		{RemainingPct: 101, UpdatedAt: now},
		{RemainingPct: 50, Status: "unavailable", UpdatedAt: now},
		{RemainingPct: 50, RefreshFailed: true, UpdatedAt: now},
		{RemainingPct: 50, UpdatedAt: now.Add(2 * time.Minute)},
	}
	for i, q := range bad {
		s.c.QuotaRead("openai", q)
		if len(s.quotaSaved) != 0 {
			t.Fatalf("case %d: invalid quota was persisted: %+v", i, q)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cache file should not exist after only invalid readings, err=%v", err)
	}
}

func TestQuotaCacheIdentityCaseAndAccountSwitch(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "quota.json")

	// Missing or whitespace-only email and xAI accounts stay memory-only.
	s := composing(t)
	s.now = func() time.Time { return now }
	s.c.Accounts = []proto.Account{
		{ID: "no-email", Provider: "openai", Subscription: true},
		{ID: "blank-email", Provider: "openai", Email: "   ", Subscription: true},
		{ID: "xai-sub", Provider: "xAI", Email: "user@example.org", Subscription: true},
		{ID: "openai", Provider: "OpenAI", Email: "  Alice@Example.COM ", Subscription: true},
	}
	s.InitQuotaCache(path)

	q := proto.AccountQuota{RemainingPct: 73, UpdatedAt: now}
	s.c.QuotaRead("no-email", q)
	s.c.QuotaRead("blank-email", q)
	s.c.QuotaRead("xai-sub", q)
	if len(s.quotaSaved) != 0 {
		t.Fatalf("unidentified or xai accounts should not persist: %+v", s.quotaSaved)
	}

	// Persist under mixed-case / padded email, then restart with lowercase email.
	s.c.QuotaRead("openai", q)
	if len(s.quotaSaved) != 1 {
		t.Fatalf("expected 1 saved entry, got %d", len(s.quotaSaved))
	}

	s2 := composing(t)
	s2.now = func() time.Time { return now }
	s2.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "alice@example.com", Subscription: true}}
	s2.InitQuotaCache(path)
	s2.restoreQuota("openai")
	if got := s2.c.Quota("openai"); got == nil || got.RemainingPct != 73 {
		t.Fatalf("case-insensitive email restore failed: got %+v", got)
	}

	// Account switch + restart to a different email must NOT restore Alice's quota.
	s3 := composing(t)
	s3.now = func() time.Time { return now }
	s3.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "bob@example.com", Subscription: true}}
	s3.InitQuotaCache(path)
	s3.restoreQuota("openai")
	if got := s3.c.Quota("openai"); got != nil {
		t.Fatalf("different account restored prior identity's quota: %+v", got)
	}

	// Save Bob's quota, switch back to Alice on another restart, and verify both stay isolated.
	s3.c.QuotaRead("openai", proto.AccountQuota{RemainingPct: 19, UpdatedAt: now})

	s4 := composing(t)
	s4.now = func() time.Time { return now }
	s4.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "alice@example.com", Subscription: true}}
	s4.InitQuotaCache(path)
	s4.restoreQuota("openai")
	if got := s4.c.Quota("openai"); got == nil || got.RemainingPct != 73 {
		t.Fatalf("alice's reading should remain 73 after bob wrote 19, got %+v", got)
	}
}

func TestQuotaCacheConcurrentReads(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "quota.json")

	writer := composing(t)
	writer.now = func() time.Time { return now }
	writer.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "race@example.org", Subscription: true}}
	writer.InitQuotaCache(path)
	writer.c.QuotaRead("openai", proto.AccountQuota{RemainingPct: 50, UpdatedAt: now})

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	done := make(chan struct{})

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(done)
		for i := 0; i < 120; i++ {
			writer.c.QuotaRead("openai", proto.AccountQuota{RemainingPct: i % 101, UpdatedAt: now})
		}
	}()

	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				b, err := os.ReadFile(path)
				if err != nil {
					errs <- fmt.Errorf("read failed: %w", err)
					return
				}
				if !json.Valid(b) {
					errs <- fmt.Errorf("invalid partial json: %q", string(b))
					return
				}
				reader := composing(t)
				reader.now = func() time.Time { return now }
				reader.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "race@example.org", Subscription: true}}
				reader.InitQuotaCache(path)
				reader.restoreQuota("openai")
				if q := reader.c.Quota("openai"); q == nil || q.RemainingPct < 0 || q.RemainingPct > 100 {
					errs <- fmt.Errorf("bad restored quota: %+v", q)
					return
				}
			}
		}()
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

func TestQuotaCacheWriteFailureLeavesExistingFileIntact(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	t.Run("dot tmp collision does not block atomic replace", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "quota.json")
		if err := os.Mkdir(path+".tmp", 0700); err != nil {
			t.Fatal(err)
		}
		s := composing(t)
		s.now = func() time.Time { return now }
		s.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "user@example.org", Subscription: true}}
		s.InitQuotaCache(path)
		s.c.QuotaRead("openai", proto.AccountQuota{RemainingPct: 44, UpdatedAt: now})

		s2 := composing(t)
		s2.now = func() time.Time { return now }
		s2.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "user@example.org", Subscription: true}}
		s2.InitQuotaCache(path)
		s2.restoreQuota("openai")
		if got := s2.c.Quota("openai"); got == nil || got.RemainingPct != 44 {
			t.Fatalf("expected 44 after .tmp dir collision, got %+v", got)
		}
	})

	t.Run("read-only dir preserves existing cache file and logs error type only", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root bypasses directory write permissions")
		}
		dir := filepath.Join(t.TempDir(), "ro-secret-dir")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "quota.json")

		s := composing(t)
		s.now = func() time.Time { return now }
		s.c.Accounts = []proto.Account{{ID: "openai", Provider: "openai", Email: "secret-user@example.org", Subscription: true}}
		s.InitQuotaCache(path)
		s.c.QuotaRead("openai", proto.AccountQuota{RemainingPct: 62, UpdatedAt: now})
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		if err := os.Chmod(dir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0700)

		var logBuf bytes.Buffer
		origOut := log.Writer()
		log.SetOutput(&logBuf)
		defer log.SetOutput(origOut)

		s.c.QuotaRead("openai", proto.AccountQuota{RemainingPct: 11, UpdatedAt: now})

		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) {
			t.Fatalf("existing cache file changed on failed write: before=%q after=%q", before, after)
		}
		logged := logBuf.String()
		if !strings.Contains(logged, "quota cache: could not persist reading (") {
			t.Fatalf("expected error-type log, got %q", logged)
		}
		if strings.Contains(logged, "ro-secret-dir") || strings.Contains(logged, "secret-user") {
			t.Fatalf("log leaked path or identity: %q", logged)
		}
	})
}
