package host

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func integrityRepo(t *testing.T) (string, func(...string) string, func(string, string)) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := gitExec(context.Background(), dir, args...)
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return out
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("a1", "base")
	write("a[1]", "base")
	git("add", ".")
	git("-c", "user.name=fixture", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	return dir, git, write
}

func TestGitLiteralStage(t *testing.T) {
	dir, git, write := integrityRepo(t)
	ctx := context.Background()
	write("a1", "other")
	write("a[1]", "target")
	if err := GitStage(ctx, dir, []string{"a[1]"}); err != nil {
		t.Fatal(err)
	}
	if got := git("diff", "--cached", "--name-only"); got != "a[1]" {
		t.Errorf("staged %q", got)
	}
	git("add", ".")
	if err := GitUnstage(ctx, dir, []string{"a[1]"}); err != nil {
		t.Fatal(err)
	}
	if got := git("diff", "--cached", "--name-only"); got != "a1" {
		t.Errorf("left staged %q", got)
	}
}

func TestGitFingerprintContent(t *testing.T) {
	dir, git, write := integrityRepo(t)
	ctx := context.Background()
	snapshot := func() (CommitFingerprint, string) {
		t.Helper()
		f, err := CommitPreviewFingerprint(ctx, dir)
		if err != nil {
			t.Fatal(err)
		}
		r, err := ComputeRepoFingerprint(ctx, "fixture", dir)
		if err != nil {
			t.Fatal(err)
		}
		return f, r.ContentHash
	}
	for _, name := range []string{"a1", "new\nfile"} {
		write(name, "\x00one")
		a, x := snapshot()
		write(name, "\x00two")
		b, y := snapshot()
		if a.StatusHash == b.StatusHash || x == y {
			t.Errorf("missed binary content drift: %q", name)
		}
	}
	git("add", "a1")
	write("a1", "fixed")
	a, x := snapshot()
	write("a1", "different index")
	git("add", "a1")
	write("a1", "fixed")
	b, y := snapshot()
	if a.IndexHash == b.IndexHash || x == y {
		t.Error("missed staged content drift")
	}
}
