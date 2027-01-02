package view

import (
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func TestTurnActivity(t *testing.T) {
	s := composing(t)
	s.c.Turns = []client.Turn{{}, {}}
	s.c.Entries = []*client.Entry{{Role: client.Tool, Text: "search", Turn: 0}}
	if got := s.turnActivity(); got != locales.RunningNow() {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		tool, detail, want string
	}{
		{"shell", "go test ./...", locales.ActivityTest()},
		{"shell", "pnpm test --filter payments", locales.ActivityTest()},
		{"shell", "export PRIVATE=value", locales.ActivityCommand()},
		{"edit_file", "private prompt", locales.ToolEdit()},
		{"unknown", "private prompt", locales.ActivityTool()},
	} {
		s.c.Entries = []*client.Entry{{Role: client.Tool, Turn: 1, Text: tc.tool, Detail: tc.detail}}
		if got := s.turnActivity(); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.tool, got, tc.want)
		}
	}
	s.c.Entries = []*client.Entry{{Role: client.Tool, Turn: 1, Text: "edit_file", Args: js(map[string]string{"path": "/private/project/app.go"})}}
	if got := s.turnActivity(); got != locales.ToolEdit()+" app.go" {
		t.Fatal(got)
	}
}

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

func TestFailureRetryNeedsAnIdentifiedTurn(t *testing.T) {
	tr := transcript{c: &client.Client{Turns: []client.Turn{{Seq: 17}}}}
	for _, tt := range []struct {
		note            string
		turn            int
		message, action string
		seq             int64
	}{
		{"fail", 0, "write failed", "", 0},
		{"turn_fail", -1, "failed", "", 0},
		{"turn_fail", 0, "failed", "retry", 17},
		{"turn_fail", 0, "401 unauthorized", "settings", 0},
		{"turn_fail", 0, "connection reset", "reconnect", 0},
	} {
		item := tr.entry(&client.Entry{Role: client.Notice, Note: tt.note, Turn: tt.turn, Text: tt.message}, "")
		if item.Error == nil || item.Error.Action != tt.action || item.TurnSeq != tt.seq {
			t.Errorf("%+v: %+v, seq %d", tt, item.Error, item.TurnSeq)
		}
	}
}

func TestRetryTurnGuardsSessionAndTurn(t *testing.T) {
	s := composing(t)
	s.c.Turns = []client.Turn{{Seq: 17, Done: true}}
	s.out = make(chan []proto.Command, 4)
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)
	v := NewService(s)
	for _, q := range []struct {
		session string
		seq     int64
	}{{"another", 17}, {"s", 0}, {"s", 16}} {
		if err := v.RetryTurn(q.session, q.seq); err == nil {
			t.Fatalf("accepted stale request: %+v", q)
		}
	}
	if len(s.out) > 0 {
		t.Fatal("stale retry sent commands")
	}
	if err := v.RetryTurn("s", 17); err != nil {
		t.Fatal(err)
	}
	select {
	case cmds := <-s.out:
		if len(cmds) != 1 || cmds[0].Method != proto.MethodRewind {
			t.Fatal(cmds)
		}
	default:
		t.Fatal("missing rewind")
	}
}

// An agent naming files in full shows them from the project's folder, so the
// row has room for the file's name; one outside keeps its full path.
func TestRowPathsFromProject(t *testing.T) {
	cwd := t.TempDir()
	tr := &transcript{c: &client.Client{Current: &proto.Session{Cwd: cwd}}}
	for path, want := range map[string]string{cwd + "/internal/store/store.go": "internal/store/store.go", "/etc/hosts": "/etc/hosts", "main.go": "main.go"} {
		e := &client.Entry{Role: client.Tool, Text: "edit_file", Detail: path, Args: []byte(`{"path":"` + path + `"}`)}
		if got := tr.toolRow(e); got.Target != want || got.Path != path {
			t.Errorf("%s shows as %q, opens %q", path, got.Target, got.Path)
		}
	}
	list := tr.toolRow(&client.Entry{Role: client.Tool, Text: "List `" + cwd + "/**/*`"})
	if strings.Contains(list.Title, cwd) {
		t.Error(list.Title)
	}
}
