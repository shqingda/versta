package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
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
		BackupPath:    "/tmp/backup.tar.gz",
		UserConfirmed: true,
	}
	if err := ValidateSwitchPrecheck(ok); err != nil {
		t.Fatalf("expected valid precheck, got %v", err)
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
