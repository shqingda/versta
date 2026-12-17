package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/host/store"
)

func TestS4RepoFingerprintTracksWorkingTree(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-m", "init")

	fp1, err := ComputeRepoFingerprint(context.Background(), "versta", dir)
	if err != nil {
		t.Fatal(err)
	}
	if fp1.Dirty || fp1.Head == "" || fp1.ContentHash == "" {
		t.Fatalf("unexpected clean fingerprint: %+v", fp1)
	}

	// Uncommitted change must alter ContentHash even though HEAD is unchanged.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fp2, err := ComputeRepoFingerprint(context.Background(), "versta", dir)
	if err != nil {
		t.Fatal(err)
	}
	if !fp2.Dirty || fp2.Head != fp1.Head || fp2.ContentHash == fp1.ContentHash {
		t.Fatalf("expected dirty fingerprint with different content hash: fp1=%+v fp2=%+v", fp1, fp2)
	}
}

func TestS4IsolatedPreviewStripsCredentialsAndUpdateKeys(t *testing.T) {
	cfg, err := BuildIsolatedPreviewConfig(t.TempDir(), "cand-1", []string{
		"PATH=/usr/bin",
		"ANTHROPIC_API_KEY=sk-ant-secret",
		"OPENAI_API_KEY=sk-openai-secret",
		"GEMINI_API_KEY=AIza-secret",
		"VERSTA_UPDATE_KEY=priv-key",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"ANTHROPIC_API_KEY", "OPENAI_API_KEY", "GEMINI_API_KEY", "VERSTA_UPDATE_KEY"} {
		if _, ok := cfg.Env[forbidden]; ok {
			t.Fatalf("preview env inherited forbidden var %q", forbidden)
		}
	}
	if cfg.Env["HOME"] != cfg.HomeDir || cfg.AppID != "com.versta.preview.cand-1" {
		t.Fatalf("unexpected preview config: %+v", cfg)
	}
}

func TestS4SwitchPrecheckGates(t *testing.T) {
	ok := SwitchPrecheck{
		ExpectedHash:  "abc",
		ActualHash:    "abc",
		RunningTasks:  0,
		TestsPassed:   true,
		DBCompatible:  true,
		BackupPath:    filepath.Join(t.TempDir(), "backup"),
		UserConfirmed: true,
	}
	if err := os.WriteFile(ok.BackupPath, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSwitchPrecheck(ok); err != nil {
		t.Fatalf("expected valid precheck, got %v", err)
	}
	for _, deny := range []func(*SwitchPrecheck){
		func(c *SwitchPrecheck) { c.TestsPassed = false },
		func(c *SwitchPrecheck) { c.DBCompatible = false },
		func(c *SwitchPrecheck) { c.RunningTasks = 1 },
		func(c *SwitchPrecheck) { c.BackupPath = t.TempDir() },
		func(c *SwitchPrecheck) { c.BackupPath = "" },
	} {
		blocked := ok
		deny(&blocked)
		if ValidateSwitchPrecheck(blocked) == nil {
			t.Fatal("unsafe switch accepted")
		}
	}
	bad := ok
	bad.UserConfirmed = false
	if err := ValidateSwitchPrecheck(bad); err == nil {
		t.Fatal("expected error without user confirmation")
	}
	bad2 := ok
	bad2.ActualHash = "different"
	if err := ValidateSwitchPrecheck(bad2); err == nil {
		t.Fatal("expected error on fingerprint mismatch")
	}
}

func TestS4ParallelWorktrees(t *testing.T) {
	for _, name := range []string{"versta", "ogma", "acp-go"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			git := func(cwd string, args ...string) {
				t.Helper()
				cmd := exec.Command("git", append([]string{"-C", cwd, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid"}, args...)...)
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			}
			git(dir, "init", "-b", "main")
			git(dir, "commit", "--allow-empty", "-m", "base")
			st, err := store.Open(filepath.Join(t.TempDir(), "db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			h := Host{Store: st, WorktreeDir: t.TempDir()}
			x := store.Session{ID: NewID(), Cwd: dir}
			if err := h.EnableWorktree(t.Context(), &x); err != nil {
				t.Fatal(err)
			}
			fingerprint := func() string {
				fp, err := ComputeRepoFingerprint(t.Context(), name, x.Cwd)
				if err != nil {
					t.Fatal(err)
				}
				return fp.ContentHash
			}
			write := func(content string) {
				if err := os.WriteFile(filepath.Join(x.Cwd, "change"), []byte(content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			clean := fingerprint()
			write("one")
			untracked := fingerprint()
			git(x.Cwd, "add", "change")
			write("work")
			first := fingerprint()
			write("two")
			git(x.Cwd, "add", "change")
			write("work")
			if clean == untracked || first == fingerprint() {
				t.Fatal("missed untracked or index-only drift")
			}
			if _, err := os.Stat(filepath.Join(dir, "change")); !os.IsNotExist(err) {
				t.Fatal("primary checkout changed")
			}
		})
	}
}

func TestS4IsolationBoundaries(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{"", "x/../../escape", ".", "a b"} {
		if _, err := BuildIsolatedPreviewConfig(root, id, nil); err == nil {
			t.Fatalf("accepted %q", id)
		}
	}
	a, err := BuildIsolatedPreviewConfig(root, "dev", []string{"SSH_AUTH_SOCK=secret", "NODE_OPTIONS=secret", "GH_TOKEN=secret", "VERSTA_DEMO_MODE=real", "PATH=secret"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := BuildIsolatedPreviewConfig(root, "dev", nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range a.Env {
		if v == "secret" {
			t.Fatal(k)
		}
	}
	if a.Env["VERSTA_DEMO"] != a.RootDir || a.Env["VERSTA_DEMO_MODE"] != "offline" || a.Env["OGMA_OFFLINE"] != "1" || a.SocketPath == b.SocketPath || a.DBPath == b.DBPath || a.CacheDir == b.CacheDir {
		t.Fatal("reused or misdirected preview")
	}
}
