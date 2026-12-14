package view

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestDeleteProjectDataPreservesSourceFiles(t *testing.T) {
	s := composing(t)
	projectDir := t.TempDir()
	srcFile := filepath.Join(projectDir, "main.go")
	if err := os.WriteFile(srcFile, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wtDir := filepath.Join(t.TempDir(), "wt-1")
	s.c.Sessions = []proto.Session{
		{ID: "s1", Cwd: projectDir, State: "run"},
		{ID: "s2", Cwd: wtDir, Repo: projectDir, Worktree: true},
		{ID: "s3", Cwd: t.TempDir()},
	}
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)
	v := &Versta{s: s}

	info, err := v.ProjectRemovalInfo(projectDir)
	if err != nil {
		t.Fatalf("ProjectRemovalInfo: %v", err)
	}
	if info.Sessions != 2 || info.Running != 1 {
		t.Fatalf("unexpected info: %+v", info)
	}

	cmds, err := s.deleteProjectData(projectDir, false)
	if err != nil {
		t.Fatalf("deleteProjectData: %v", err)
	}
	deleted := 0
	for _, c := range cmds {
		if c.Method == proto.MethodSessionDelete {
			deleted++
			b, _ := json.Marshal(c.Params)
			if strings.Contains(string(b), `"s3"`) {
				t.Fatalf("deleted unrelated session: %s", b)
			}
		}
	}
	if deleted != 2 {
		t.Fatalf("expected 2 session deletes, got %d", deleted)
	}
	if data, err := os.ReadFile(srcFile); err != nil || string(data) != "package main\n" {
		t.Fatalf("project source file must be preserved: %v %q", err, data)
	}
}
