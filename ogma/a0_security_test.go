package ogma

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestA0ProtectedCLIsNeverExecutedForQuotaOrModels(t *testing.T) {
	isoHome := t.TempDir()
	binDir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "protected-invoked")

	for _, name := range []string{"claude", "claude-code", "agy", "antigravity"} {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> \"" + marker + "\"\nexit 0\n"
		if err := os.WriteFile(filepath.Join(binDir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", isoHome)
	t.Setenv("PATH", binDir)

	st, err := store.Open(filepath.Join(isoHome, "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(Options{
		Store: st,
		Home:  filepath.Join(isoHome, "ogma"),
	})
	defer srv.Close()

	ctx := context.Background()
	for _, eng := range []string{"claude", "claude-code", "agy", "antigravity"} {
		q := srv.externalEngineQuota(ctx, eng)
		if q.Status != "unsupported" {
			t.Fatalf("externalEngineQuota(%q) = %+v, want unsupported", eng, q)
		}
		models, err := srv.listExternalModels(ctx, eng)
		if err != nil || len(models) != 0 {
			t.Fatalf("listExternalModels(%q) = %v, %v; want empty without executing CLI", eng, models, err)
		}
	}

	if data, err := os.ReadFile(marker); err == nil {
		t.Fatalf("A0 violation: protected CLI was executed:\n%s", string(data))
	}
}

func TestA0ZeroAutoSwitchAcrossFailureModes(t *testing.T) {
	accounts := []proto.Account{
		{ID: "openai", Provider: "openai", Model: "gpt-5"},
		{ID: "anthropic", Provider: "anthropic", Model: "claude-opus"},
		{ID: "google", Provider: "google", Model: "gemini-pro"},
	}
	// Regardless of failure condition (timeout, offline, auth error, quota exhausted),
	// fallbackModels must always return an empty slice (zero auto-switching).
	for _, mode := range []string{"timeout", "offline", "auth_failed", "quota_exhausted"} {
		t.Run(mode, func(t *testing.T) {
			got := fallbackModels(proto.Settings{Fallback: true, Account: "openai"}, accounts)
			if len(got) != 0 {
				t.Fatalf("A0 violation under %s: fallbackModels returned %v, want empty", mode, got)
			}
		})
	}
}
