package view

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/shqingda/versta/proto"
)

// CLI readings (including xAI via Grok) and provider labels alone cannot
// identify a login. Keep those readings in memory only.
func (s *Store) quotaKey(id string) string {
	for _, a := range s.c.Accounts {
		if a.ID == id && a.Email != "" && a.Provider != "xai" {
			return fmt.Sprintf("v2:%x", sha256.Sum256([]byte(fmt.Sprintf("%q/%q/%q/%t", id, a.Provider, a.Email, a.Subscription))))
		}
	}
	return ""
}

// InitQuotaCache loads the saved readings from path and saves each new one.
func (s *Store) InitQuotaCache(path string) {
	saved := map[string]proto.AccountQuota{}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &saved) != nil || saved == nil {
			saved = map[string]proto.AccountQuota{}
		}
	}
	s.quotaSaved, s.quotaPath = saved, path
	s.c.QuotaRead = func(id string, q proto.AccountQuota) {
		key := s.quotaKey(id)
		if key == "" {
			return
		}
		s.quotaSaved[key] = q
		s.persistQuota()
	}
	s.c.QuotaInvalidated = func(id string) {
		delete(s.quotaAt, id)
		key := s.quotaKey(id)
		if _, ok := s.quotaSaved[key]; key != "" && ok {
			delete(s.quotaSaved, key)
			s.persistQuota()
		}
	}
}

func (s *Store) persistQuota() {
	b, err := json.Marshal(s.quotaSaved)
	tmp := s.quotaPath + ".tmp"
	if err == nil {
		err = os.MkdirAll(filepath.Dir(tmp), 0700)
	}
	if err == nil {
		err = os.WriteFile(tmp, b, 0600)
	}
	if err == nil {
		err = os.Rename(tmp, s.quotaPath)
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
	s.c.SetQuota(id, q)
	if s.c.Quota(id) != nil && !q.UpdatedAt.IsZero() {
		s.quotaAt[id] = q.UpdatedAt
	}
}
