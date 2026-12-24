package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestNewWorktree(t *testing.T) {
	ctx := t.Context()
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) {
		t.Helper()
		p := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	write("f", "main")
	write("package-lock.json", "{}")
	write(".gitignore", "node_modules/\n.env*\n*.key\n")
	write(".worktreeinclude", "# local settings\n**/.env.local\n*.key\n!no.key\n")
	git("add", ".")
	git("commit", "-q", "-m", "first")
	git("checkout", "-q", "-b", "next")
	write("f", "next")
	git("commit", "-q", "-am", "second")
	git("checkout", "-q", "main")
	for _, f := range []string{"a/b/.env.local", ".env.local", "x/y.key", "no.key", ".env", "node_modules/p/index.js"} {
		write(f, f)
	}

	// npm stands in for the real one: it is told by its arguments.
	bin := t.TempDir()
	npm := func(script string) {
		if err := os.WriteFile(filepath.Join(bin, "npm"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	npm("mkdir -p node_modules/p && echo ran npm $*")
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	st, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := &Host{Store: st, WorktreeDir: t.TempDir()}
	x := store.Session{ID: "newtree0", Cwd: repo, Mode: "ask"}
	if err := st.CreateSession(ctx, x); err != nil {
		t.Fatal(err)
	}
	if err := h.EnableWorktree(ctx, &x); err != nil {
		t.Fatal(err)
	}
	for f, want := range map[string]bool{"a/b/.env.local": true, ".env.local": true, "x/y.key": true, "no.key": false, ".env": false} {
		if _, err := os.Stat(filepath.Join(x.Cwd, f)); (err == nil) != want {
			t.Errorf("%s copied: %v", f, err == nil)
		}
	}
	in := h.Installing(x.ID)
	if in == nil {
		t.Fatal("nothing installed")
	}
	if <-in.Done; in.Err != nil || in.Output != "ran npm ci" {
		t.Fatalf("%+v", in)
	}
	if h.Installing(x.ID) != nil {
		t.Error("told twice")
	}
	if p := h.SessionProto(ctx, x); p.WorktreeBase != "main" {
		t.Errorf("%+v", p)
	}

	// From another branch, the repository's folder staying where it is.
	if err := h.StartWorktreeFrom(ctx, &x, "gone"); err == nil {
		t.Error("no such branch")
	}
	if err := h.StartWorktreeFrom(ctx, &x, "next"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(x.Cwd, "f")); string(b) != "next" || git("branch", "--show-current") != "main" {
		t.Fatalf("%s", b)
	}
	if p := h.SessionProto(ctx, x); p.WorktreeBase != "next" {
		t.Errorf("%+v", p)
	}
	// Turned off again before anything was done: nothing is merged or left.
	tree := x.Cwd
	if err := h.DisableWorktree(ctx, &x, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(tree); err == nil || x.Cwd != git("rev-parse", "--show-toplevel") || git("branch", "--list", "versta/*") != "" {
		t.Error("left behind", x.Cwd, git("branch"))
	}
	if b, _ := os.ReadFile(filepath.Join(repo, "f")); string(b) != "main" {
		t.Errorf("%s", b)
	}

	// Turning it off stops an installation, and all it started.
	npm("sleep 60 & wait")
	if err := h.EnableWorktree(ctx, &x); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := h.DisableWorktree(ctx, &x, true); err != nil || time.Since(start) > 5*time.Second {
		t.Fatal(err, time.Since(start))
	}

	// Once it has begun, it stays on its branch.
	if err := h.EnableWorktree(ctx, &x); err != nil {
		t.Fatal(err)
	}
	h.stopInstall(x.ID)
	if _, err := st.Append(ctx, x.ID, proto.EventTurnStart, proto.TurnStart{}); err != nil {
		t.Fatal(err)
	}
	if h.StartWorktreeFrom(ctx, &x, "next") == nil {
		t.Error("moved a session at work")
	}

	// Without an installed copy in the repository, nothing is run.
	if err := os.RemoveAll(filepath.Join(repo, "node_modules")); err != nil {
		t.Fatal(err)
	}
	if got := installCommand(repo, x.Cwd); got != "" {
		t.Error(got)
	}
}
