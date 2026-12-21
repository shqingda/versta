package store

import (
	"context"
	"path/filepath"
	"testing"
)

// Only a database made now starts with the new look: one from before keeps
// what it has, be it nothing, an empty choice or a made one.
func TestNewInstallLook(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "versta.db")
	reopen := func(want string) {
		t.Helper()
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if got, err := s.Setting(ctx, "defaults"); err != nil || string(got) != want {
			t.Fatalf("defaults = %q, %v; want %q", got, err, want)
		}
	}
	reopen(`{"sidebar":"flush","glass":"tinted"}`)
	for _, old := range []string{"", `{"theme":"dark"}`, `{"sidebar":"flush"}`} {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if old == "" {
			_, err = s.db.Exec(`DELETE FROM settings`)
		} else {
			err = s.SetSetting(ctx, "defaults", []byte(old))
		}
		s.Close()
		if err != nil {
			t.Fatal(err)
		}
		reopen(old)
	}
}
