package ogma_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// 设置里的 hooks 要真的执行：能阻止工具、能给模型留话、能在回合结束后运行，
// 子智能体的工具调用也一样受约束。
func TestHooksRunInTurns(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Title: "hooks"}, &sess)
	mode := "full"
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sess.ID, Mode: &mode}, nil)
	h.call(proto.MethodHooksSave, proto.HooksSave{Cwd: work, Project: true, Hooks: []proto.HookEntry{
		{Event: "PreToolUse", Matcher: "write_file", Command: `case "$(cat)" in *secret.txt*) echo "secret.txt is off limits" >&2; exit 2;; esac`},
		{Event: "PreToolUse", Matcher: "list_dir", Command: "echo no listing >&2; exit 2"},
		{Event: "PostToolUse", Matcher: "write_file", Command: "echo checked by hook"},
		{Event: "Stop", Command: `printf %s "$VERSTA_SESSION_ID" > stop.txt`},
	}}, nil)

	if got := h.answer(sess.ID, "write secret.txt x"); !strings.Contains(got, "secret.txt is off limits") {
		t.Errorf("the model was told %q", got)
	}
	if _, err := os.Stat(filepath.Join(work, "secret.txt")); !os.IsNotExist(err) {
		t.Errorf("the blocked file was written: %v", err)
	}
	// 规则里写的是 Versta 的工具名，Ogma 叫它 list_files。
	if got := h.answer(sess.ID, "call list_files {}"); !strings.Contains(got, "no listing") {
		t.Errorf("list_dir is not matched: %q", got)
	}

	h.answer(sess.ID, "write fine.txt x")
	if _, err := os.Stat(filepath.Join(work, "fine.txt")); err != nil {
		t.Error(err)
	}
	log, err := h.st.Events(t.Context(), sess.ID, 0, 0, proto.EventMessage)
	if err != nil {
		t.Fatal(err)
	}
	all, _ := json.Marshal(log)
	if !strings.Contains(string(all), "checked by hook") {
		t.Error("the PostToolUse note is missing from the result")
	}
	waitUntil(t, 10*time.Second, "the Stop hook", func() bool {
		b, _ := os.ReadFile(filepath.Join(work, "stop.txt"))
		return string(b) == sess.ID
	})

	h.answer(sess.ID, `call subagent {"task":"write secret.txt child"}`)
	if _, err := os.Stat(filepath.Join(work, "secret.txt")); !os.IsNotExist(err) {
		t.Errorf("a subagent wrote the blocked file: %v", err)
	}

	// 仓库带来的要先同意。
	claude := filepath.Join(work, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(claude), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claude, []byte(`{"hooks":{"PreToolUse":[{"matcher":"write_file","hooks":[{"type":"command","command":"touch theirs"}]}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	theirs := func() bool { _, err := os.Stat(filepath.Join(work, "theirs")); return err == nil }
	h.answer(sess.ID, "write fine.txt y")
	if theirs() {
		t.Error("a project's hook ran before it was allowed")
	}
	h.call(proto.MethodHooksTrust, proto.HookTrust{Cwd: work, Event: "PreToolUse", Matcher: "write_file", Command: "touch theirs"}, nil)
	h.answer(sess.ID, "write fine.txt z")
	if !theirs() {
		t.Error("an allowed hook did not run")
	}

	// 删掉以后马上不再拦。
	h.call(proto.MethodHooksSave, proto.HooksSave{Cwd: work, Project: true}, nil)
	h.answer(sess.ID, "write secret.txt x")
	if _, err := os.Stat(filepath.Join(work, "secret.txt")); err != nil {
		t.Errorf("a removed hook still blocks: %v", err)
	}
}
