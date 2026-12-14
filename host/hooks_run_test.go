package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestHooksRun(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := &Host{Store: st}
	h.UseSkills(t.TempDir())
	x := store.Session{ID: "s1", Cwd: t.TempDir()}
	save := func(hooks ...proto.HookEntry) {
		t.Helper()
		if _, err := h.SaveHooks(t.Context(), proto.HooksSave{Cwd: x.Cwd, Project: true, Hooks: hooks}); err != nil {
			t.Fatal(err)
		}
	}
	args := json.RawMessage(`{"path":"a.txt"}`)

	save(
		proto.HookEntry{Event: "PreToolUse", Matcher: "read_file", Command: "echo other >&2; exit 2"},
		proto.HookEntry{Event: "PreToolUse", Command: "exit 1"}, // 失败不等于阻止
		proto.HookEntry{Event: "PreToolUse", Matcher: "write_file|edit_file", Command: `cat > in.json; echo "$VERSTA_SESSION_ID says no" >&2; exit 2`},
	)
	if got := h.PreToolHooks(t.Context(), x, "write_file", args); got != "s1 says no" {
		t.Errorf("blocked with %q", got)
	}
	b, _ := os.ReadFile(filepath.Join(x.Cwd, "in.json"))
	for _, want := range []string{`"hook_event_name":"PreToolUse"`, `"tool_name":"write_file"`, `"tool_input":{"path":"a.txt"}`, `"session_id":"s1"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the command was given %s, without %s", b, want)
		}
	}
	if got := h.PreToolHooks(t.Context(), x, "shell", args); got != "" {
		t.Errorf("another tool is blocked with %q", got)
	}

	save(
		proto.HookEntry{Event: "PostToolUse", Matcher: "*", Command: "echo formatted"},
		proto.HookEntry{Event: "PostToolUse", Command: "echo out; echo wrong >&2; exit 2"},
	)
	if got := h.PostToolHooks(t.Context(), x, "write_file", args, "ok"); got != "formatted\nwrong" {
		t.Errorf("notes %q", got)
	}
}
