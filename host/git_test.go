package host

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func TestWorkspace(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir := t.TempDir()
	ctx := context.Background()
	if w, err := workspace(ctx, dir); err != nil || w.Branch != "" {
		t.Fatalf("outside git: %+v %v", w, err)
	}
	for _, args := range [][]string{{"init", "-q", "-b", "fix-add"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v", out, err)
		}
	}
	if w, err := workspace(ctx, dir); err != nil || w.Branch != "fix-add" {
		t.Fatalf("on a branch: %+v %v", w, err)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("1\n2\n"), 0o644)
	if w, _ := workspace(ctx, dir); !w.Dirty || w.Added != 2 || len(w.Files) != 1 || w.Files[0].Path != filepath.Join(dir, "a.txt") {
		t.Fatalf("untracked: %+v", w)
	}
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@t")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@t")
	if w, err := commit(ctx, proto.Commit{Cwd: dir, Message: "add a"}); err != nil || w.Dirty {
		t.Fatalf("commit: %+v %v", w, err)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("1\n3\n4\n"), 0o644)
	if w, _ := workspace(ctx, dir); !w.Dirty || w.Added != 2 || w.Removed != 1 || len(w.Files) != 1 || w.Files[0].Path != filepath.Join(dir, "a.txt") {
		t.Fatalf("edited: %+v", w)
	}
	d, err := workspaceDiff(ctx, proto.WorkspaceQuery{Cwd: dir, Path: filepath.Join(dir, "a.txt")})
	if err != nil || d.Before == nil || *d.Before != "1\n2\n" || d.After == nil || *d.After != "1\n3\n4\n" {
		t.Fatalf("diff %+v %v", d, err)
	}
	if d, _ := workspaceDiff(ctx, proto.WorkspaceQuery{Cwd: dir, Path: filepath.Join(dir, "new.txt")}); d.Before != nil || d.After != nil {
		t.Fatalf("a missing file: %+v", d)
	}
	if _, err := workspaceDiff(ctx, proto.WorkspaceQuery{Cwd: dir, Path: "/etc/hosts"}); err == nil {
		t.Fatal("a file outside the repository was read")
	}
	if _, err := commit(ctx, proto.Commit{Cwd: dir, Message: " "}); err == nil {
		t.Fatal("an empty message was taken")
	}
	if out, err := exec.Command("git", "-C", dir, "checkout", "-q", "--detach").CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	if w, _ := workspace(ctx, dir); len(w.Branch) < 7 {
		t.Fatalf("detached: %+v", w)
	}
	if _, err := workspace(ctx, "relative"); err == nil {
		t.Fatal("a relative cwd was taken")
	}
}

// Against its branch, a folder's changes are those since it left main,
// committed or not.
func TestBranchBase(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	dir, ctx := t.TempDir(), context.Background()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v", out, err)
		}
	}
	a := filepath.Join(dir, "a.txt")
	run("init", "-q", "-b", "main")
	os.WriteFile(a, []byte("1\n"), 0o644)
	run("add", "a.txt")
	run("commit", "-q", "-m", "a")
	run("checkout", "-q", "-b", "feature")
	os.WriteFile(a, []byte("1\n2\n"), 0o644)
	run("commit", "-q", "-am", "two")
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b\n"), 0o644)
	w, err := workspace(ctx, dir)
	if err != nil || w.Base != "main" || len(w.Files) != 1 || len(w.BaseFiles) != 2 || w.BaseFiles[0].Added != 1 {
		t.Fatalf("workspace %+v %v", w, err)
	}
	d, err := workspaceDiff(ctx, proto.WorkspaceQuery{Cwd: dir, Path: a, Base: true})
	if err != nil || d.Before == nil || *d.Before != "1\n" || *d.After != "1\n2\n" {
		t.Fatalf("diff %+v %v", d, err)
	}
}

func TestPushCreatePRAndChecks(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	ctx := context.Background()
	origin := t.TempDir()
	if out, err := exec.Command("git", "init", "--bare", "-q", origin).CombinedOutput(); err != nil {
		t.Fatalf("bare init: %s %v", out, err)
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s %v", args, out, err)
		}
	}
	run("init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("1\n"), 0o644)
	run("add", "a.txt")
	run("commit", "-q", "-m", "init")
	run("remote", "add", "origin", origin)
	run("push", "-q", "-u", "origin", "main")
	run("checkout", "-q", "-b", "feat")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("2\n"), 0o644)
	run("commit", "-q", "-am", "feat commit")

	var prCreated bool
	var ghCalls []string
	oldGH := ghRun
	ghRun = func(_ context.Context, cwd string, args ...string) ([]byte, error) {
		ghCalls = append(ghCalls, strings.Join(args, " "))
		if len(args) >= 2 && args[0] == "pr" && args[1] == "create" {
			prCreated = true
			return []byte("https://github.com/example/repo/pull/42\n"), nil
		}
		if len(args) >= 2 && args[0] == "pr" && args[1] == "view" && prCreated {
			return []byte(`{"number":42,"title":"Add feature","url":"https://github.com/example/repo/pull/42","state":"OPEN","statusCheckRollup":[{"conclusion":"SUCCESS"},{"status":"COMPLETED","conclusion":"FAILURE"}]}`), nil
		}
		return nil, errors.New("no pr")
	}
	defer func() { ghRun = oldGH }()

	w, err := workspace(ctx, dir)
	if err != nil || w.Ahead != 1 || w.PR != nil {
		t.Fatalf("before push: %+v %v", w, err)
	}
	w, err = push(ctx, proto.WorkspaceQuery{Cwd: dir})
	if err != nil || w.Ahead != 0 {
		t.Fatalf("after push: %+v %v", w, err)
	}
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("3\n"), 0o644)
	run("commit", "-q", "-am", "second commit")
	if _, err = createPR(ctx, proto.CreatePR{Cwd: dir, Title: "old", Head: w.Head}); err == nil || prCreated {
		t.Fatal("published wrong commit")
	}
	head, _ := gitExec(ctx, dir, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("not committed"), 0644); err != nil {
		t.Fatal(err)
	}
	result, err := testCommit(ctx, proto.CommitTest{Cwd: dir, Head: head, Command: `test "$(cat a.txt)" = 3`})
	if err != nil || !result.Passed || result.Head != head {
		t.Fatal(err, result)
	}
	if len(ghCalls) != 0 {
		t.Fatalf("workspace refresh or push launched gh: %v", ghCalls)
	}
	run("restore", "a.txt")
	w, err = createPR(ctx, proto.CreatePR{Cwd: dir, Title: "Add feature", Head: result.Head, Branch: "feat"})
	if err != nil || !prCreated || w.Ahead != 0 || w.PR == nil || w.PR.Number != 42 || w.PR.Checks != "fail" {
		t.Fatalf("after createPR: %+v %v calls=%v", w, err, ghCalls)
	}

	if len(w.Branches) != 2 || w.Branch != "feat" {
		t.Fatalf("branches = %v current %q", w.Branches, w.Branch)
	}
	w, err = checkout(ctx, proto.Checkout{Cwd: dir, Branch: "main"})
	if err != nil || w.Branch != "main" {
		t.Fatalf("checkout main: %+v %v", w, err)
	}
}

// TestWorkspaceOverview reads what an empty session shows of its folder:
// the latest commits and the files changed last, in git and out of it.
func TestWorkspaceOverview(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	ctx := context.Background()
	dir := t.TempDir()
	if w, _ := workspace(ctx, dir); len(w.Recent) != 0 || len(w.Commits) != 0 {
		t.Fatalf("an empty folder: %+v", w)
	}
	old := time.Now().Add(-time.Hour)
	for name, at := range map[string]time.Time{"old.go": old, "new.go": time.Now(), ".env": time.Now().Add(time.Minute)} {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte("x\n"), 0o644)
		os.Chtimes(p, at, at)
	}
	w, _ := workspace(ctx, dir)
	if len(w.Recent) != 2 || w.Recent[0].Path != filepath.Join(dir, "new.go") || w.Recent[1].Path != filepath.Join(dir, "old.go") {
		t.Fatalf("outside git, newest first and no secrets: %+v", w.Recent)
	}
	t.Setenv("GIT_AUTHOR_NAME", "t")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@t")
	t.Setenv("GIT_COMMITTER_NAME", "t")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@t")
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "first"}, {"commit", "-q", "--allow-empty", "-m", "second"}, {"commit", "-q", "--allow-empty", "-m", "third: with colon"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v", out, err)
		}
	}
	w, _ = workspace(ctx, dir)
	if len(w.Commits) != 2 || w.Commits[0].Subject != "third: with colon" || w.Commits[1].Subject != "second" || w.Commits[0].Hash == "" || w.Commits[0].Time == 0 {
		t.Fatalf("commits: %+v", w.Commits)
	}
	if len(w.Recent) != 2 || w.Recent[0].Path != filepath.Join(dir, "new.go") {
		t.Fatalf("in git: %+v", w.Recent)
	}
}

func TestCommitSelection(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	for _, who := range []string{"AUTHOR", "COMMITTER"} {
		t.Setenv("GIT_"+who+"_NAME", "test")
		t.Setenv("GIT_"+who+"_EMAIL", "t@t")
	}
	run := func(args ...string) string {
		out, err := gitExec(ctx, dir, args...)
		if err != nil {
			t.Fatal(out, err)
		}
		return strings.TrimSpace(out)
	}
	run("init", "-q", "-b", "test")
	for _, name := range []string{"a[1].txt", "a1.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	run("add", "a1.txt")
	p := proto.Commit{Cwd: dir, Message: "one", Paths: []string{}}
	if _, err := commit(ctx, p); err == nil {
		t.Fatal("accepted empty selection")
	}
	p.Paths = []string{filepath.Join(dir, "a[1].txt")}
	if _, err := commit(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got := run("ls-tree", "--name-only", "HEAD"); got != "a[1].txt" {
		t.Fatal(got)
	}
	if got := run("diff", "--cached", "--name-only"); got != "a1.txt" {
		t.Fatal(got)
	}
	path := p.Paths[0]
	part := proto.PartialFile{Before: "test", After: "first\ntest\nlast", Text: "first\ntest"}
	p.Partial = map[string]proto.PartialFile{path: part}
	if _, err := commit(ctx, p); err == nil {
		t.Fatal("stale review accepted")
	}
	if err := os.WriteFile(path, []byte(part.After), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := commit(ctx, p); err != nil {
		t.Fatal(err)
	}
	if run("show", "HEAD:a[1].txt") != part.Text || run("show", ":a[1].txt") != part.Text || run("diff", "--cached", "--name-only") != "a1.txt" || run("show", ":a1.txt") != "test" {
		t.Fatal("wrong commit or staging")
	}
	if b, _ := os.ReadFile(path); string(b) != part.After {
		t.Fatal("working file overwritten")
	}
}

func TestReadPRSaysWhyThereIsNone(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/example/demo.git"}} {
		if out, err := gitExec(t.Context(), dir, args...); err != nil {
			t.Fatal(out)
		}
	}
	old := ghRun
	defer func() { ghRun = old }()
	for _, c := range []struct {
		out  string
		err  error
		want string
	}{
		{"", &exec.Error{Name: "gh", Err: exec.ErrNotFound}, proto.PRNoGH},
		{"no pull requests found for branch \"x\"\n", errors.New("exit status 1"), proto.PRNone},
		{"HTTP 401: Bad credentials\nTry gh auth login\n", errors.New("exit status 1"), "HTTP 401: Bad credentials"},
	} {
		ghRun = func(context.Context, string, ...string) ([]byte, error) { return []byte(c.out), c.err }
		if pr, why := readPR(t.Context(), dir, "x", "main"); pr != nil || why != c.want {
			t.Errorf("%v: %v, %q", c, pr, why)
		}
	}
}
