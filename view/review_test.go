package view

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestReviewSummaryWithoutInspector(t *testing.T) {
	v, dir := s3Service(t)
	s := v.s
	s.page = PageSession
	event := func(seq int64, kind string, data any) {
		t.Helper()
		raw, _ := json.Marshal(data)
		s.c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{SessionID: s.currentID(), Seq: seq, Type: kind, Data: raw}})
	}
	reply := func(cmd proto.Command, result any) {
		t.Helper()
		raw, _ := json.Marshal(result)
		s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: raw})
	}
	event(1, proto.EventTurnStart, proto.TurnStart{})
	event(2, proto.EventMessage, proto.Text(proto.User, "fix"))
	event(3, proto.EventToolEnd, proto.ToolEvent{
		Call:   proto.ToolCall{ID: "edit", Name: "edit_file", Args: []byte(`{"path":"a"}`)},
		Result: &proto.ToolResult{CallID: "edit"},
	})
	read := func() proto.Command {
		t.Helper()
		var found proto.Command
		for _, cmd := range s.follow() {
			switch cmd.Method {
			case proto.MethodChangesList:
				found = cmd
			case proto.MethodChangesDiff:
				t.Fatal("fetched a diff before it was visible")
			}
		}
		return found
	}
	if read().ID != "" {
		t.Fatal("requested a summary mid-turn")
	}
	event(4, proto.EventMessage, proto.Text(proto.Assistant, "fixed"))
	event(5, proto.EventTurnEnd, proto.TurnEnd{})
	cmd := read()
	if cmd.ID == "" || read().ID != "" {
		t.Fatal("expected one summary request after editing with both panels shut")
	}
	path := filepath.Join(dir, "a")
	rows := []proto.ChangeTurn{{TurnSeq: 1, Files: []proto.ChangeFile{{Path: path, Added: 1, Removed: 1}}}}
	reply(cmd, rows)
	snapshot := s.project()
	if snapshot.Inspector != nil || snapshot.Current.Changes == nil || snapshot.Current.Changes.Added != 1 ||
		!slices.ContainsFunc(snapshot.Items, func(item Item) bool {
			return item.Kind == ItemTurnSummary && item.Summary != nil && item.Summary.Removed == 1
		}) {
		t.Fatalf("missing review entry: %+v %+v", snapshot.Current.Changes, snapshot.Items)
	}
	s.insp.open, s.insp.scope, s.insp.tab = true, ScopeSession, TabFiles
	// The title count and turn link both select the same session scope.
	if err := v.ShowInspector(true, ScopeSession); err != nil {
		t.Fatal(err)
	}
	select {
	case commands := <-s.out:
		if len(commands) != 1 || commands[0].Method != proto.MethodChangesList {
			t.Fatal(commands)
		}
		reply(commands[0], rows)
	default:
		t.Fatal("refresh did not re-read the existing scope")
	}
	panel, files := s.inspectorView()
	if panel.Tab != TabChanges || panel.Scope != ScopeSession || len(files) != 1 || files[0].Path != "a" || files[0].Diff != nil {
		t.Fatal(panel, files)
	}
	cmds, err := s.readDiff(files[0].ID)
	if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodChangesDiff {
		t.Fatal(cmds, err)
	}
	before, after := "one", "two"
	reply(cmds[0], proto.ChangeDiff{Path: path, Before: &before, After: &after})
	if _, files := s.inspectorView(); files[0].Diff == nil || len(files[0].Diff.Hunks) != 1 {
		t.Fatal(files)
	}
}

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
