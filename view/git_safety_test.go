package view

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// Exercise both the background stale-branch refresh and opening Changes.
// Only local workspace reads may leave the view. Never dispatch model commands.
func TestA0GitInspectorLocalOnly(t *testing.T) {
	dir, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OGMA_OFFLINE", "1")
	t.Setenv("GH_MARKER", filepath.Join(bin, "invoked"))
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/sh\necho called >> \"$GH_MARKER\"\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=fixture", "-c", "user.email=test@example.invalid", "commit", "-qm", "base", "--allow-empty"},
		{"checkout", "-qb", "feature"},
		{"remote", "add", "origin", t.TempDir()},
	} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "change"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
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
	read := func(cmds []proto.Command) {
		t.Helper()
		if len(cmds) != 1 || cmds[0].Method != proto.MethodWorkspace {
			t.Fatalf("expected local workspace read: %+v", cmds)
		}
		cmd := cmds[0]
		result, err := h.Handle(context.Background(), cmd)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		if next := s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: data}); len(next) != 0 {
			t.Fatalf("unexpected follow-up: %+v", next)
		}
		w := s.c.Workspace
		if w.Branch != "feature" || w.Base != "main" || len(w.Files) != 1 {
			t.Fatalf("workspace: %+v", w)
		}
		if _, err := os.Stat(os.Getenv("GH_MARKER")); !os.IsNotExist(err) {
			t.Error("local refresh launched gh")
		}
	}
	s.c.Workspace.BranchStale = true
	read(s.follow())
	if err := v.ShowInspector(true, ScopeUncommitted); err != nil {
		t.Fatal(err)
	}
	select {
	case cmds := <-s.out:
		read(cmds)
	default:
		t.Fatal("inspector did not request workspace")
	}
	if cmds := s.follow(); len(cmds) != 0 {
		t.Errorf("opening Changes scheduled %s", cmds[0].Method)
	}
}
