package view

import (
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// A running step says when it began, for its seconds; a finished one not.
func TestRunningSince(t *testing.T) {
	began := time.UnixMilli(1_700_000_000_000)
	e := &client.Entry{Role: client.Tool, Text: "shell", Detail: "go test ./...", Began: began}
	if tc := toolCall(e); tc.Status != ToolInProgress || tc.Since != began.UnixMilli() {
		t.Errorf("running %+v", tc)
	}
	e.Done = true
	if tc := toolCall(e); tc.Since != 0 {
		t.Errorf("finished %+v", tc)
	}
}

func TestEditDiffOgmaFormats(t *testing.T) {
	// Single edit with Ogma "Updated <relPath>" output and absolute arg path.
	e1 := &client.Entry{
		Role:   client.Tool,
		Text:   "edit_file",
		Done:   true,
		Args:   []byte(`{"path":"/Users/demo/repo/apps/api/package.json","old_text":"\"version\": \"1.0.0\"","new_text":"\"version\": \"2.0.0\""}`),
		Output: "Updated apps/api/package.json",
	}
	tc1 := toolCall(e1)
	if len(tc1.Content) != 1 || tc1.Content[0].Type != "diff" || tc1.Content[0].Diff == nil {
		t.Fatalf("expected inline diff for single edit_file, got %+v", tc1.Content)
	}
	if tc1.Content[0].Diff.Added != 1 || tc1.Content[0].Diff.Removed != 1 {
		t.Fatalf("unexpected diff counts: %+v", tc1.Content[0].Diff)
	}

	// Multi-edit with Ogma edits[] array and "Updated <relPath> (2 replacements)".
	e2 := &client.Entry{
		Role:   client.Tool,
		Text:   "edit_file",
		Done:   true,
		Args:   []byte(`{"path":"/Users/demo/repo/apps/web/package.json","edits":[{"oldText":"\"a\": \"1\"","newText":"\"a\": \"2\""},{"oldText":"\"b\": \"1\"","newText":"\"b\": \"2\""}]}`),
		Output: "Updated apps/web/package.json (2 replacements)",
	}
	tc2 := toolCall(e2)
	if len(tc2.Content) != 1 || tc2.Content[0].Type != "diff" || tc2.Content[0].Diff == nil {
		t.Fatalf("expected inline diff for multi-edit edit_file, got %+v", tc2.Content)
	}
	if tc2.Content[0].Diff.Added != 2 || tc2.Content[0].Diff.Removed != 2 || len(tc2.Content[0].Diff.Hunks) != 2 {
		t.Fatalf("unexpected multi-edit diff: %+v", tc2.Content[0].Diff)
	}

	// write_file with Ogma "Wrote <relPath> (<N> bytes)".
	e3 := &client.Entry{
		Role:   client.Tool,
		Text:   "write_file",
		Done:   true,
		Args:   []byte(`{"path":"/Users/demo/repo/hello.txt","content":"line1\nline2\n"}`),
		Output: "Wrote hello.txt (12 bytes)",
	}
	tc3 := toolCall(e3)
	if len(tc3.Content) != 1 || tc3.Content[0].Type != "diff" || tc3.Content[0].Diff == nil || tc3.Content[0].Diff.Added != 2 {
		t.Fatalf("expected inline diff for write_file, got %+v", tc3.Content)
	}
}

func TestMoveFreshDeletesOldBeforeCreatingNew(t *testing.T) {
	v, dir := s3Service(t)
	other := t.TempDir()
	v.s.c.Current = &proto.Session{ID: "old-fresh", Cwd: dir}
	cmds, err := v.s.moveFresh(other)
	if err != nil {
		t.Fatalf("moveFresh failed: %v", err)
	}
	if len(cmds) != 2 || cmds[0].Method != proto.MethodSessionDelete || cmds[1].Method != proto.MethodSessionCreate {
		t.Fatalf("expected delete then create, got %+v", cmds)
	}
}

// A finished call's row is made once, and again when the call or the
// language changes.
func TestFinishedCallIsMadeOnce(t *testing.T) {
	s := NewStore("/w", nil, nil)
	e := &client.Entry{Key: 1, Role: client.Tool, Text: "edit_file", CallID: "c", Turn: -1, Done: true,
		Args: []byte(`{"path":"a.go","old_text":"a := 1","new_text":"a := 2"}`), Output: "Updated a.go (1 replacement at line 3)"}
	s.c.Entries = []*client.Entry{e}
	row := func() *ToolCall { return s.items()[0].Tool }
	first := row()
	if len(first.Content) != 1 || first.Content[0].Diff == nil {
		t.Fatalf("no diff: %+v", first)
	}
	if row() != first {
		t.Error("made again though nothing changed")
	}
	e.Failed, e.Output = true, "no match"
	if got := row(); got == first || got.Status != ToolFailed {
		t.Errorf("kept the old row of a changed call: %+v", got)
	}
	e.Done = false
	if got := row(); got.Status != ToolInProgress {
		t.Errorf("a call running again shows %s", got.Status)
	}
	s.c.Entries = nil
	s.items()
	if len(s.calls) != 0 {
		t.Error("kept rows that went away")
	}
}
