package ogma

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestUINote(t *testing.T) {
	for _, q := range []string{"hello", "比较这两种方案", "对比两个分支", "修复图表组件的交互", "compare the two parsers", "fix the calculator", "build an interactive chart"} {
		if uiNote(q, false) != "" {
			t.Errorf("%q gets the instructions", q)
		}
		if !strings.Contains(uiNote(q, true), "```loomkit") {
			t.Errorf("%q goes without the instructions", q)
		}
	}
	for _, q := range []string{"请用交互图表比较每人 20 元和 35 元的套餐", "用 LoomKit 展示", "answer with an interactive chart"} {
		if uiNote(q, false) == "" {
			t.Errorf("%q goes without the instructions", q)
		}
	}
	for _, q := range []string{"", "/review"} {
		if uiNote(q, true) != "" {
			t.Errorf("%q is no longer a command", q)
		}
	}
	if len(loomkitPrompt) > 2600 {
		t.Errorf("the instructions grew to %d bytes", len(loomkitPrompt))
	}
}

// The instructions go along once, and again after a compaction dropped them.
func TestUIDue(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st, UserDir: dir})
	defer s.Close()
	ctx := t.Context()
	due := func(id string, want bool, when string) {
		t.Helper()
		if s.uiDue(ctx, id) != want {
			t.Errorf("%s: due = %v", when, !want)
		}
	}
	for id, engine := range map[string]string{"own": "", "cx": "codex"} {
		if err := st.CreateSession(ctx, store.Session{ID: id, Engine: engine, Cwd: "/"}); err != nil {
			t.Fatal(err)
		}
	}
	due("own", false, "Ogma")
	due("cx", true, "first turn")
	record := func(kind string, data any) {
		t.Helper()
		if err := s.host.Record(ctx, "cx", kind, data); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetRemoteID(ctx, "cx", "thread"); err != nil {
		t.Fatal(err)
	}
	record(proto.EventMessage, proto.Message{Role: proto.User})
	due("cx", false, "second turn")
	record(proto.EventCompaction, proto.Compaction{})
	due("cx", true, "after a compaction")
	record(proto.EventMessage, proto.Message{Role: proto.User})
	due("cx", false, "after that")
}
