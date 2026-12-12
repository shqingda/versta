package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/host/store"
)

// Deleting a session never takes work that is nowhere else with it.
func TestDeletedWorktreeKeepsWork(t *testing.T) {
	ctx := context.Background()
	git := func(dir string, args ...string) {
		t.Helper()
		args = append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	repo := t.TempDir()
	git(repo, "init", "-q", "-b", "main")
	git(repo, "commit", "-q", "--allow-empty", "-m", "first")
	st, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := &Host{Store: st, WorktreeDir: t.TempDir()}

	write := func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "f"), []byte(dir), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(dir string) { write(dir); git(dir, "add", "f"); git(dir, "commit", "-q", "-m", "work") }
	for id, c := range map[string]struct {
		work                  func(dir string)
		keepsDir, keepsBranch bool
	}{
		"clean000": {work: func(string) {}},
		"dirty000": {work: write, keepsDir: true, keepsBranch: true},
		"ahead000": {work: commit, keepsBranch: true},
		"merged00": {work: func(dir string) { commit(dir); git(repo, "merge", "-q", "versta/merged00") }},
		"detached": {work: func(dir string) { git(dir, "checkout", "-q", "--detach"); commit(dir) }, keepsDir: true, keepsBranch: true},
	} {
		x := store.Session{ID: id, Cwd: repo}
		if err := h.EnableWorktree(ctx, &x); err != nil {
			t.Fatal(id, err)
		}
		c.work(x.Cwd)
		if err := h.DisableWorktree(ctx, &x, false); err != nil {
			t.Fatal(id, err)
		}
		_, dirErr := os.Stat(x.Cwd)
		_, brErr := gitExec(ctx, repo, "rev-parse", "--verify", "-q", "refs/heads/versta/"+id)
		if (dirErr == nil) != c.keepsDir || (brErr == nil) != c.keepsBranch {
			t.Errorf("%s: folder kept %v, branch kept %v", id, dirErr == nil, brErr == nil)
		}
	}
}
