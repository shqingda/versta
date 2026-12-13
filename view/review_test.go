package view

import (
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestReviewScopes(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, nil, nil)
	s.c.Current = &proto.Session{ID: "s", Cwd: dir}
	s.c.Phase = client.Ready
	s.page = PageSession
	s.insp.open = true
	s.insp.scope = ScopeTurn
	s.c.Turns = []client.Turn{{Seq: 2}, {Seq: 5}}
	s.c.Changes.Turns = []proto.ChangeTurn{{TurnSeq: 2, Files: []proto.ChangeFile{{Path: dir + "/old"}}}, {TurnSeq: 5, Files: []proto.ChangeFile{{Path: dir + "/new"}}}}
	_, files := s.inspectorView()
	if len(files) != 1 || files[0].Path != "new" {
		t.Fatal(files)
	}
	s.insp.scope = ScopeBase
	s.c.Workspace.Base = "main"
	s.c.Workspace.BaseFiles = []proto.ChangeFile{{Path: dir + "/base"}}
	v, files := s.inspectorView()
	if len(files) != 1 || files[0].Path != "base" || v.CanDiscard || v.CanCommit || v.CanRevert {
		t.Fatal(files, v)
	}
}

func TestPartialText(t *testing.T) {
	const gap = "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n"
	p := proto.PartialFile{Before: "old\r\n" + gap + "end", After: "new\r\nextra\r\n" + gap + "changed"}
	edits, _ := myers(splitLines(p.Before), splitLines(p.After))
	groups := hunks(edits, contextLines)
	if len(groups) != 2 {
		t.Fatal(groups)
	}
	for skip, want := range []string{"old\r\n" + gap + "changed", "new\r\nextra\r\n" + gap + "end"} {
		p.Skip = []string{groups[skip].head()}
		if got := partialText(p, groups); got != want {
			t.Fatalf("got %q", got)
		}
	}
}
