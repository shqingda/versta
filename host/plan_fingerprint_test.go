package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=tester",
		"GIT_AUTHOR_EMAIL=tester@example.invalid",
		"GIT_COMMITTER_NAME=tester",
		"GIT_COMMITTER_EMAIL=tester@example.invalid",
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestWorkspaceFingerprintValidation(t *testing.T) {
	ctx := t.Context()
	if _, err := WorkspaceFingerprint(ctx, ""); err == nil {
		t.Fatal("empty dir must fail closed")
	}
	if _, err := WorkspaceFingerprint(ctx, "relative/path"); err == nil {
		t.Fatal("relative dir must fail closed")
	}
	if _, err := WorkspaceFingerprint(ctx, filepath.Join(t.TempDir(), "does-not-exist")); err == nil {
		t.Fatal("missing dir must fail closed")
	}
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := WorkspaceFingerprint(ctx, file); err == nil {
		t.Fatal("regular file path must fail closed")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := WorkspaceFingerprint(cancelled, t.TempDir()); err == nil {
		t.Fatal("cancelled context must fail closed")
	}
}

func TestWorkspaceFingerprintGitRepo(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	aPath := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(aPath, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Unborn HEAD falls back cleanly to fs fingerprint.
	unborn, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || !strings.HasPrefix(unborn, "fs:") {
		t.Fatalf("unborn HEAD fingerprint = %q, %v; want fs: prefix", unborn, err)
	}

	runGit(t, dir, "add", "a.txt")
	runGit(t, dir, "commit", "-qm", "initial")

	base, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || !strings.HasPrefix(base, "git:") {
		t.Fatalf("committed git fingerprint = %q, %v; want git: prefix", base, err)
	}
	again, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || again != base {
		t.Fatalf("non-deterministic git fingerprint: %q vs %q (%v)", again, base, err)
	}

	// 1-byte working tree edit mutates fingerprint.
	if err := os.WriteFile(aPath, []byte("onE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	edited, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || edited == base {
		t.Fatalf("1-byte edit did not change fingerprint: %q (%v)", edited, err)
	}

	// Staging the edit mutates the index hash as well.
	runGit(t, dir, "add", "a.txt")
	staged, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || staged == edited || staged == base {
		t.Fatalf("staging did not change fingerprint: staged=%q edited=%q base=%q (%v)", staged, edited, base, err)
	}

	// Committing mutates HEAD.
	runGit(t, dir, "commit", "-qm", "second")
	committed, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || committed == staged || committed == base {
		t.Fatalf("commit did not change fingerprint: %q (%v)", committed, err)
	}

	// Untracked file mutates fingerprint.
	untracked := filepath.Join(dir, "extra.txt")
	if err := os.WriteFile(untracked, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	withUntracked, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || withUntracked == committed {
		t.Fatalf("untracked file did not change fingerprint: %q (%v)", withUntracked, err)
	}
}

func TestWorkspaceFingerprintNonGitAndCaps(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	f1 := filepath.Join(dir, "main.go")
	if err := os.WriteFile(f1, []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Skipped directories must not affect fingerprint.
	if err := os.MkdirAll(filepath.Join(dir, "node_modules", "pkg"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "node_modules", "pkg", "index.js"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	fp1, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || !strings.HasPrefix(fp1, "fs:") {
		t.Fatalf("non-git fingerprint = %q, %v", fp1, err)
	}
	// Modifying ignored node_modules leaves fingerprint unchanged.
	if err := os.WriteFile(filepath.Join(dir, "node_modules", "pkg", "index.js"), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	fp2, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || fp2 != fp1 {
		t.Fatalf("node_modules change altered fingerprint: %q vs %q (%v)", fp2, fp1, err)
	}

	// 1-byte edit changes fingerprint.
	if err := os.WriteFile(f1, []byte("package Main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fp3, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || fp3 == fp1 {
		t.Fatalf("1-byte edit did not change fs fingerprint: %q (%v)", fp3, err)
	}

	// Symlink target is hashed directly without dereferencing (even dangling symlinks).
	link := filepath.Join(dir, "dangling")
	if err := os.Symlink("/nonexistent/target/a", link); err != nil {
		t.Fatal(err)
	}
	fpLink1, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || fpLink1 == fp3 {
		t.Fatalf("symlink did not change fingerprint: %q (%v)", fpLink1, err)
	}
	_ = os.Remove(link)
	if err := os.Symlink("/nonexistent/target/b", link); err != nil {
		t.Fatal(err)
	}
	fpLink2, err := WorkspaceFingerprint(ctx, dir)
	if err != nil || fpLink2 == fpLink1 {
		t.Fatalf("symlink target change did not alter fingerprint: %q (%v)", fpLink2, err)
	}

	// File count cap fails closed.
	origFiles := maxFingerprintFiles
	maxFingerprintFiles = 1
	_, err = WorkspaceFingerprint(ctx, dir)
	maxFingerprintFiles = origFiles
	if err == nil {
		t.Fatal("exceeding maxFingerprintFiles must fail closed")
	}

	// Byte cap fails closed.
	origBytes := maxFingerprintBytes
	maxFingerprintBytes = 4
	_, err = WorkspaceFingerprint(ctx, dir)
	maxFingerprintBytes = origBytes
	if err == nil {
		t.Fatal("exceeding maxFingerprintBytes must fail closed")
	}

	// Special file (FIFO) fails closed.
	fifoDir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(fifoDir, "pipe"), 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	if _, err := WorkspaceFingerprint(ctx, fifoDir); err == nil {
		t.Fatal("FIFO in workspace must fail closed")
	}
}
