package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestWorkspaceToolsWorktreeStageMemory(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@versta.local",
			"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@versta.local",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-m", "init")

	// 1. Stage / unstage + commit fingerprint drift detection.
	fp0, err := CommitPreviewFingerprint(ctx, repo)
	if err != nil || fp0.Head == "" {
		t.Fatalf("CommitPreviewFingerprint: %+v err=%v", fp0, err)
	}
	_ = os.WriteFile(filepath.Join(repo, "a.txt"), []byte("v2\n"), 0o644)
	if err := GitStage(ctx, repo, []string{"a.txt"}); err != nil {
		t.Fatalf("GitStage: %v", err)
	}
	fp1, _ := CommitPreviewFingerprint(ctx, repo)
	if fp1.IndexHash == fp0.IndexHash {
		t.Fatal("expected IndexHash to change after staging")
	}
	if err := GitUnstage(ctx, repo, []string{"a.txt"}); err != nil {
		t.Fatalf("GitUnstage: %v", err)
	}
	fp2, _ := CommitPreviewFingerprint(ctx, repo)
	if fp2.IndexHash != fp0.IndexHash {
		t.Fatal("expected IndexHash to match initial after unstaging")
	}

	// 2. Project worktree overview, kept protection, and clean removal.
	wtPath := filepath.Join(t.TempDir(), "wt-clean")
	run("worktree", "add", "-b", "wt-branch", wtPath)
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := &Host{Store: st}
	if err := h.SetWorktreeKept(ctx, wtPath, true); err != nil {
		t.Fatal(err)
	}
	list, err := h.ListProjectWorktrees(ctx, repo)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListProjectWorktrees: %+v err=%v", list, err)
	}
	if err := h.CleanProjectWorktree(ctx, repo, wtPath); err == nil {
		t.Fatal("expected kept worktree to be protected from cleanup")
	}
	if err := h.SetWorktreeKept(ctx, wtPath, false); err != nil {
		t.Fatal(err)
	}
	if err := h.CleanProjectWorktree(ctx, repo, wtPath); err != nil {
		t.Fatalf("CleanProjectWorktree after unkeep: %v", err)
	}

	// 3. Project long-term memory and formatters config.
	if err := WriteMemory("project", repo, "# Project Rules\n- Keep it clean\n"); err != nil {
		t.Fatal(err)
	}
	mem, err := ReadMemory("project", repo)
	if err != nil || mem != "# Project Rules\n- Keep it clean\n" {
		t.Fatalf("ReadMemory: %q err=%v", mem, err)
	}
	if err := SaveProjectFormatters(repo, []proto.FormatterInfo{{Command: []string{"gofmt", "-w"}, Extensions: []string{".go"}}}); err != nil {
		t.Fatal(err)
	}
}
