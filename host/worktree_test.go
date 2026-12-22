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
	if err := os.WriteFile(filepath.Join(repo, ".env"), []byte("KEY=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	ignored := func(name string) func(string) {
		return func(dir string) {
			exclude := filepath.Join(repo, ".git", "info", "exclude")
			_ = os.MkdirAll(filepath.Dir(exclude), 0o755)
			_ = os.WriteFile(exclude, []byte("node_modules\n.env\n*.local\n"), 0o644)
			_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
			if err := os.WriteFile(filepath.Join(dir, name), []byte("KEY=1"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	commit := func(dir string) { write(dir); git(dir, "add", "f"); git(dir, "commit", "-q", "-m", "work") }
	for id, c := range map[string]struct {
		work                  func(dir string)
		keepsDir, keepsBranch bool
	}{
		"clean000": {work: func(string) {}},
		"rebuilt0": {work: ignored("node_modules/a/index.js")},
		"copied00": {work: ignored(".env")},
		"secret00": {work: ignored("notes.local"), keepsDir: true, keepsBranch: true},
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

func TestReviewConflict(t *testing.T) {
	ctx := context.Background()
	repo := t.TempDir()
	git := func(dir string, args ...string) {
		t.Helper()
		if out, err := gitExec(ctx, dir, args...); err != nil {
			t.Fatal(args, out)
		}
	}
	git(repo, "init", "-q", "-b", "main")
	git(repo, "config", "user.name", "test")
	git(repo, "config", "user.email", "test@example.invalid")
	write := func(dir, value string) {
		if err := os.WriteFile(filepath.Join(dir, "file name"), []byte(value+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		git(dir, "add", ".")
		git(dir, "commit", "-qm", value)
	}
	write(repo, "base")
	st, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := Host{Store: st, WorktreeDir: t.TempDir()}
	x, y := store.Session{ID: "first", Cwd: repo}, store.Session{ID: "second", Cwd: repo}
	for _, s := range []*store.Session{&x, &y} {
		if err := h.EnableWorktree(ctx, s); err != nil {
			t.Fatal(err)
		}
		if err := st.CreateSession(ctx, *s); err != nil {
			t.Fatal(err)
		}
		write(s.Cwd, s.ID)
	}
	if err := h.DisableWorktree(ctx, &x, true); err != nil {
		t.Fatal(err)
	}
	review := func(action, target string) proto.WorktreeReview {
		t.Helper()
		w, err := h.ReviewWorktrees(ctx, y, proto.WorktreeAction{Action: action, Target: target})
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	if !review("preview", "").Diverged || len(review("merge", "").Conflicts) != 1 {
		t.Fatal("expected conflict")
	}
	if err := h.DisableWorktree(ctx, &y, true); err == nil {
		t.Fatal("handoff during merge")
	}
	review("abort", "")
	for dir, want := range map[string]string{repo: "first", y.Cwd: "second"} {
		if data, err := os.ReadFile(filepath.Join(dir, "file name")); err != nil || string(data) != want+"\n" {
			t.Fatal(dir, string(data), err)
		}
	}
	review("merge", "")
	if len(review("session", "file name").Conflicts) != 0 {
		t.Fatal("still conflicted")
	}
	review("finish", "")
	if err := h.DisableWorktree(ctx, &y, false); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteSession(ctx, y.ID); err != nil {
		t.Fatal(err)
	}
	y = x
	if w := review("preview", ""); len(w.Leftovers) != 1 || w.Leftovers[0].Safe {
		t.Fatal(w)
	}
	git(repo, "merge", "--ff-only", "versta/second")
	if w := review("clean", "versta/second"); len(w.Leftovers) != 0 {
		t.Fatal(w)
	}
}
