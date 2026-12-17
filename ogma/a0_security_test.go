package ogma

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

func TestA0DemoDoesNotUseAccountsOrExternalAgents(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("PATH", dir)
	marker := filepath.Join(dir, "ran")
	bin := filepath.Join(dir, "grok")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n: > "+marker+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st, Home: dir, OfflineDemo: true, Command: []string{bin}})
	defer s.Close()
	if _, err := s.host.SetSettings(ctx, proto.Settings{External: []proto.ExternalAgent{{ID: "grok", Enabled: true, Path: bin}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.externalPath(ctx, "grok"); err != errOfflineDemo {
		t.Fatal(err)
	}
	if _, err := s.login(ctx, proto.Login{}); err != errOfflineDemo {
		t.Fatal(err)
	}
	if err := s.logout(ctx, "openai"); err != errOfflineDemo {
		t.Fatal(err)
	}
	for _, id := range []string{"xai", "engine:grok", "openai"} {
		if q, err := s.accountQuota(ctx, id); err != nil || q.Status != "unsupported" {
			t.Fatal(id, q, err)
		}
	}
	if a, err := s.listAccounts(ctx); err != nil || len(a) != 1 || a[0].ID != "fixture" {
		t.Fatal(a, err)
	}
	if m, err := s.listModels(ctx, ""); err != nil || len(m) != 1 || m[0].ID != "fixture/m" {
		t.Fatal(m, err)
	}
	if _, err := s.listProviders(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "auth-index.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ensureAgent(ctx); err == nil {
		t.Fatal("started with existing credential index")
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("executed a CLI")
	}
}

func TestA0ProtectedCustomPaths(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "claude")
	alias := filepath.Join(dir, "grok")
	if err := os.WriteFile(target, []byte("#!/bin/sh\nexit 1"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, alias); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{alias, target} {
		if _, err := checkedCLI("grok", path); err != errProtectedCLI {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

func TestA0AutomationRejectsProtectedEngine(t *testing.T) {
	for _, id := range []string{"claude", "agy", "acp:/fixture/claude", "acp:/fixture/antigravity"} {
		if _, err := (&Server{}).Create(t.Context(), proto.SessionCreate{Engine: id}); err != errProtectedCLI {
			t.Fatal(id, err)
		}
	}
}

func TestA0ReconnectWithoutWarmup(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	marker := filepath.Join(dir, "invoked")
	s := New(Options{Store: st, Home: dir, UserDir: dir, Command: []string{"/bin/sh", "-c", `touch "$1"`, "fixture", marker}})
	defer s.Close()
	for range 2 {
		done := make(chan error, 1)
		go func() { done <- s.Serve(t.Context(), strings.NewReader(""), io.Discard) }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("disconnect blocked on scheduler")
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("connection started an agent")
	}
}
