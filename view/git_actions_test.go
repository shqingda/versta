package view

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

func TestGitInspectorSelection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OGMA_OFFLINE", "1")
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return string(out)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	git("config", "user.name", "fixture")
	git("config", "user.email", "test@example.invalid")
	const name = "a[1].txt"
	path := filepath.Join(dir, name)
	mid := strings.Repeat("line\n", 12)
	base, edited := "one\n"+mid+"two\n", "first\n"+mid+"last\n"
	write(name, base)
	write("a1.txt", "base")
	git("add", ".")
	git("commit", "-qm", "base")
	write(name, edited)
	write("a1.txt", "staged")
	git("add", "a1.txt")
	write("a1.txt", "working")

	s := NewStore(dir, nil, nil)
	s.c.Current = &proto.Session{ID: "active", Cwd: dir}
	s.c.Phase = client.Ready
	go func() {
		for job := range s.jobs {
			job()
		}
	}()
	defer close(s.jobs)
	v := &Versta{s: s}
	h := &host.Host{}
	dispatch := func(err error, method string, wantConflict bool) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var cmds []proto.Command
		select {
		case cmds = <-s.out:
		default:
			t.Fatal("no command")
		}
		if len(cmds) != 1 || cmds[0].Method != method {
			t.Fatalf("expected %s, got %+v", method, cmds)
		}
		cmd := cmds[0]
		result, err := h.Handle(context.Background(), cmd)
		frame := proto.Frame{Type: proto.FrameResponse, ID: cmd.ID}
		if wantConflict {
			e, ok := err.(*proto.Error)
			if !ok || e.Code != "conflict" {
				t.Fatalf("expected conflict, got %v", err)
			}
			frame.Error = e
		} else {
			if err != nil {
				t.Fatal(err)
			}
			frame.Result, err = json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
		}
		s.c.Receive(frame)
	}
	dispatch(v.ShowInspector(true, ScopeUncommitted), proto.MethodWorkspace, false)
	dispatch(v.ReadDiff("w:"+path), proto.MethodWorkspaceDiff, false)
	_, files := s.inspectorView()
	var header string
	for _, f := range files {
		if f.Abs == path && f.SelectHunks {
			header = f.Diff.Hunks[1].Header
		}
	}
	if header == "" {
		t.Fatal("missing selectable hunks")
	}
	if err := v.SelectCommitHunk(path, header, false); err != nil {
		t.Fatal(err)
	}
	dispatch(v.Commit("first only", false), proto.MethodCommit, false)
	if git("show", "HEAD:"+name) != "first\n"+mid+"two\n" || git("show", "HEAD:a1.txt") != "base" {
		t.Fatal("wrong commit content")
	}
	check := func(name, want string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(b) != want {
			t.Fatalf("%s: got %q, err %v", name, b, err)
		}
	}
	check(name, edited)
	dispatch(v.ReadDiff("w:"+path), proto.MethodWorkspaceDiff, false)
	dispatch(v.Discard(path), proto.MethodDiscard, false)
	check(name, "first\n"+mid+"two\n")
	check("a1.txt", "working")
	if git("show", ":a1.txt") != "staged" {
		t.Fatal("unrelated index entry lost")
	}
	dispatch(v.ReadDiff("w:"+filepath.Join(dir, "a1.txt")), proto.MethodWorkspaceDiff, false)
	write("a1.txt", "changed")
	dispatch(v.Discard(filepath.Join(dir, "a1.txt")), proto.MethodDiscard, true)
	check("a1.txt", "changed")
	write(name, "reviewed")
	refresh := func() {
		t.Helper()
		if err := v.ShowInspector(false, ScopeUncommitted); err != nil {
			t.Fatal(err)
		}
		dispatch(v.ShowInspector(true, ScopeUncommitted), proto.MethodWorkspace, false)
	}
	refresh()
	dispatch(v.ReadDiff("w:"+path), proto.MethodWorkspaceDiff, false)
	if err := v.SelectCommitFile(path, true); err != nil {
		t.Fatal(err)
	}
	write(name, "modified")
	head := git("rev-parse", "HEAD")
	dispatch(v.Commit("stale", false), proto.MethodCommit, true)
	if git("rev-parse", "HEAD") != head {
		t.Fatal("committed content changed since review")
	}
	check(name, "modified")

	refresh()
	write("late", "not reviewed")
	dispatch(v.Discard(""), proto.MethodDiscard, false)
	check("late", "not reviewed")
}
