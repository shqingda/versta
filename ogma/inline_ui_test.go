package ogma

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestUICapability(t *testing.T) {
	for _, v := range []any{nil, "1", 1.0, 2.0, []int{1}, true} {
		info := &acp.InitializeResponse{Capabilities: &acp.AgentCapabilities{Meta: acp.Meta{OgmaMetaKey: map[string]any{"intelligentUI": v}}}}
		if supportsUITools(info) != (v == 1.0) {
			t.Errorf("unexpected tool negotiation for %v", v)
		}
	}
	if supportsUITools(nil) || supportsUITools(&acp.InitializeResponse{}) || strings.Contains(uiNote("hey", true), "tool v:1") {
		t.Fatal("exposed tool instructions without a negotiated capability")
	}
}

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
	if !strings.Contains(uiNote("请用可交互面板展示", false), `"type":"app"`) {
		t.Fatal("missing interactive app instructions")
	}
	if size := len(panelInstructions(true)); size > 4000 {
		t.Errorf("the instructions grew to %d bytes", size)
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

func TestCounterHint(t *testing.T) {
	for _, text := range []string{"请用一个可交互面板，每点一次处理三个", "Show a countdown with an interactive panel"} {
		if !strings.Contains(counterHint(text), "stepper") {
			t.Fatalf("no counter guidance for %q", text)
		}
	}
	for _, text := range []string{"修复计数器，每次减一", "/review loomkit counter", "用交互面板比较两条曲线"} {
		if counterHint(text) != "" {
			t.Fatalf("unrelated request %q", text)
		}
	}
}
