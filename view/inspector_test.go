package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// Diffs are read when the page asks, made once, and sent once.
func TestManyChanges(t *testing.T) {
	s := NewStore("", nil, nil)
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "s", Cwd: "/w"}
	s.insp.open, s.insp.scope = true, ScopeUncommitted
	w := &s.c.Workspace
	w.Read, w.Diffs = 1, map[string]proto.ChangeDiff{}
	for i := range 2000 {
		w.Files = append(w.Files, proto.ChangeFile{Path: fmt.Sprintf("/w/%d.go", i), Added: 1, Binary: i == 7})
	}
	for _, cmd := range s.follow() {
		if cmd.Method == proto.MethodWorkspaceDiff {
			t.Fatal("a diff was read unasked")
		}
	}
	if cmds, err := s.readDiff("w:/w/3.go"); err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodWorkspaceDiff {
		t.Fatal(cmds, err)
	}
	if cmds, _ := s.readDiff("w:/etc/passwd"); len(cmds) != 0 {
		t.Fatal("read a file that is not of the changes")
	}
	after := strings.Repeat("x", maxLineChars+50) + "\nshort\n"
	w.Diffs["/w/3.go"] = proto.ChangeDiff{After: &after}

	d := newDiffer()
	_, files := s.inspectorView()
	if ops := collOps(d, nil, CollChanges, files); len(ops) != 2001 {
		t.Fatal(len(ops))
	}
	if l := files[3].Diff.Hunks[0].Lines[0].Text; len(l) > maxLineChars+3 {
		t.Error("a long line is whole:", len(l))
	}
	if f := files[7]; f.Diff == nil || f.Diff.Note == "" || len(f.Diff.Hunks) != 0 {
		t.Error("a binary file:", f.Diff)
	}
	_, again := s.inspectorView()
	if again[3].Diff != files[3].Diff {
		t.Error("the diff was made again")
	}
	if ops := collOps(d, nil, CollChanges, again); len(ops) != 0 {
		t.Error("sent again:", len(ops))
	}
	other := "other\n"
	w.Diffs["/w/3.go"] = proto.ChangeDiff{After: &other}
	_, files = s.inspectorView()
	if ops := collOps(d, nil, CollChanges, files); len(ops) != 1 || ops[0].ID != "w:/w/3.go" {
		t.Error("a new diff:", ops)
	}
}
