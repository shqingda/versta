package view

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

const (
	quotaCacheKeyPrefix = "v2:"
	quotaCacheMaxSkew   = time.Minute
)

// CLI readings (including xAI via Grok) and provider labels alone cannot
// identify a login. Keep those readings in memory only.
func (s *Store) quotaKey(id string) string {
	for _, a := range s.c.Accounts {
		if a.ID != id {
			continue
		}
		email := strings.ToLower(strings.TrimSpace(a.Email))
		provider := strings.ToLower(strings.TrimSpace(a.Provider))
		if email != "" && provider != "xai" {
			return fmt.Sprintf("%s%x", quotaCacheKeyPrefix, sha256.Sum256([]byte(fmt.Sprintf("%q/%q/%q/%t", id, provider, email, a.Subscription))))
		}
	}
	return ""
}

// validCachedQuota validates that q represents a trustworthy, non-corrupt quota
// reading safe to restore from disk or persist to disk.
func validCachedQuota(q *proto.AccountQuota, now time.Time) bool {
	if q == nil {
		return false
	}
	if q.Status != "" || q.RefreshFailed {
		return false
	}
	if q.UpdatedAt.IsZero() || q.UpdatedAt.After(now.Add(quotaCacheMaxSkew)) {
		return false
	}
	if q.RemainingPct < -1 || q.RemainingPct > 100 {
		return false
	}
	if q.Remaining != nil {
		rem := *q.Remaining
		if math.IsNaN(rem) || math.IsInf(rem, 0) || rem < 0 {
			return false
		}
	}
	if q.Total != nil {
		tot := *q.Total
		if math.IsNaN(tot) || math.IsInf(tot, 0) || tot < 0 {
			return false
		}
		if q.Remaining != nil && tot > 0 && tot < *q.Remaining {
			return false
		}
	}
	hasPct := q.RemainingPct >= 0 && q.RemainingPct <= 100
	hasBalance := q.Remaining != nil && *q.Remaining >= 0
	hasDetail := strings.TrimSpace(q.Detail) != ""
	return hasPct || hasBalance || hasDetail
}

func cloneQuota(q proto.AccountQuota) proto.AccountQuota {
	if q.Remaining != nil {
		v := *q.Remaining
		q.Remaining = &v
	}
	if q.Total != nil {
		v := *q.Total
		q.Total = &v
	}
	return q
}

// InitQuotaCache loads the saved readings from path and saves each new one.
func (s *Store) InitQuotaCache(path string) {
	saved := map[string]proto.AccountQuota{}
	if b, err := os.ReadFile(path); err == nil {
		var entries map[string]json.RawMessage
		if json.Unmarshal(b, &entries) == nil && entries != nil {
			now := s.now()
			for key, raw := range entries {
				if !strings.HasPrefix(key, quotaCacheKeyPrefix) {
					clear(saved)
					break
				}
				var q *proto.AccountQuota
				var fields struct {
					Percent *int `json:"remainingPct"`
				}
				if json.Unmarshal(raw, &q) != nil ||
					json.Unmarshal(raw, &fields) != nil ||
					q == nil ||
					fields.Percent == nil ||
					!validCachedQuota(q, now) {
					clear(saved)
					break
				}
				saved[key] = cloneQuota(*q)
			}
		}
	}
	s.quotaSaved, s.quotaPath = saved, path
	s.c.QuotaRead = func(id string, q proto.AccountQuota) {
		key := s.quotaKey(id)
		if key == "" {
			return
		}
		now := s.now()
		if q.UpdatedAt.IsZero() {
			q.UpdatedAt = now
		}
		if !validCachedQuota(&q, now) {
			return
		}
		s.quotaSaved[key] = cloneQuota(q)
		s.persistQuota()
	}
}

func (s *Store) forgetQuota(id string) {
	delete(s.quotaAt, id)
	delete(s.quotaDue, id)
	if s.quotaSource == id {
		s.quotaSource = ""
	}
	key := s.quotaKey(id)
	if _, ok := s.quotaSaved[key]; key != "" && ok {
		delete(s.quotaSaved, key)
		s.persistQuota()
	}
}

func (s *Store) persistQuota() {
	b, err := json.Marshal(s.quotaSaved)
	dir := filepath.Dir(s.quotaPath)
	if err == nil {
		err = os.MkdirAll(dir, 0700)
	}
	if err == nil {
		var f *os.File
		f, err = os.CreateTemp(dir, ".quota-*.tmp")
		if err == nil {
			tmpPath := f.Name()
			defer os.Remove(tmpPath)
			_, err = f.Write(b)
			if err == nil {
				err = f.Sync()
			}
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err == nil {
				err = os.Rename(tmpPath, s.quotaPath)
			}
		}
	}
	if err != nil {
		log.Printf("quota cache: could not persist reading (%T)", err)
	}
}

// restoreQuota shows the saved reading for id when nothing newer is known,
// and counts its age from when it was read.
func (s *Store) restoreQuota(id string) {
	key := s.quotaKey(id)
	if key == "" {
		return
	}
	q, ok := s.quotaSaved[key]
	if !ok || s.c.Quota(id) != nil {
		return
	}
	if !validCachedQuota(&q, s.now()) {
		return
	}
	s.c.SetQuota(id, cloneQuota(q))
	if s.c.Quota(id) != nil && !q.UpdatedAt.IsZero() {
		s.quotaAt[id] = q.UpdatedAt
	}
}
