package view

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/shqingda/versta/proto"
)

// The last good quota reading of each account and engine is kept on disk,
// so opening the usage popover shows it at once, with when it was read,
// while a fresh read runs. Keeping it reads nothing from any provider.

// InitQuotaCache loads the saved readings from path and saves each new one.
func (s *Store) InitQuotaCache(path string) {
	saved := map[string]proto.AccountQuota{}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &saved)
	}
	s.quotaSaved, s.quotaPath = saved, path
	s.c.QuotaRead = func(id string, q proto.AccountQuota) {
		s.quotaSaved[id] = q
		b, err := json.Marshal(s.quotaSaved)
		if err != nil {
			return
		}
		tmp := s.quotaPath + ".tmp"
		if os.MkdirAll(filepath.Dir(tmp), 0o700) == nil && os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, s.quotaPath)
		}
	}
}

// restoreQuota shows the saved reading for id when nothing newer is known,
// and counts its age from when it was read.
func (s *Store) restoreQuota(id string) {
	q, ok := s.quotaSaved[id]
	if !ok || s.c.Quota(id) != nil {
		return
	}
	s.c.SetQuota(id, q)
	if s.c.Quota(id) != nil && !q.UpdatedAt.IsZero() {
		s.quotaAt, s.quotaFor = q.UpdatedAt, id
	}
}
