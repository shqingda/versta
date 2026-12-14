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

func hooksHost(t *testing.T) (*Host, store.Session) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h := &Host{Store: st}
	h.UseSkills(t.TempDir())
	return h, store.Session{ID: "s1", Cwd: t.TempDir()}
}

func TestHooksRun(t *testing.T) {
	h, x := hooksHost(t)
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

// 仓库带来的 hooks 要用户同意才运行，内容变了要重新同意。
func TestProjectHooksNeedTrust(t *testing.T) {
	h, x := hooksHost(t)
	write := func(path, command string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(hookDoc{PreToolUse: []hookMatcher{{Command: command}}})
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	blocked := func(want string) {
		t.Helper()
		if got := h.PreToolHooks(t.Context(), x, "shell", nil); got != want {
			t.Errorf("blocked with %q, want %q", got, want)
		}
	}
	trust := func(command string) {
		t.Helper()
		if _, err := h.TrustHook(t.Context(), proto.HookTrust{Cwd: x.Cwd, Event: "PreToolUse", Command: command}); err != nil {
			t.Fatal(err)
		}
	}
	says := func(text string) string { return "echo " + text + "; exit 2" }

	for _, path := range []string{
		filepath.Join(x.Cwd, ".claude", "settings.json"),
		filepath.Join(x.Cwd, ".versta", "plugins", "p", "hooks", "hooks.json"),
	} {
		if strings.Contains(path, "plugins") {
			manifest := filepath.Join(x.Cwd, ".versta", "plugins", "p", "plugin.json")
			if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(manifest, []byte(`{"name":"p"}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		write(path, says("one"))
		list, err := h.ListHooks(t.Context(), x.Cwd)
		if err != nil || len(list.Hooks) != 1 {
			t.Fatalf("%s: %+v %v", path, list, err)
		}
		if strings.Contains(path, "settings.json") {
			blocked("")
			trust(says("one"))
		}
		blocked("one")
		write(path, says("two"))
		blocked("")
		os.Remove(path)
	}

	// 用户自己加的直接可用，但不会顺带同意列表里仓库带来的那条。
	write(filepath.Join(x.Cwd, ".versta", "hooks.json"), says("theirs"))
	list, err := h.ListHooks(t.Context(), x.Cwd)
	if err != nil {
		t.Fatal(err)
	}
	mine := proto.HookEntry{Event: "PreToolUse", Command: says("mine")}
	list, err = h.SaveHooks(t.Context(), proto.HooksSave{Cwd: x.Cwd, Project: true, Hooks: append(list.Hooks, mine)})
	if err != nil || len(list.Hooks) != 2 || !list.Hooks[0].Untrusted || list.Hooks[1].Untrusted {
		t.Fatalf("after saving: %+v %v", list, err)
	}
	blocked("mine")

	// 删掉就不再算同意过，仓库以后再带来同样的也要问。
	if _, err := h.SaveHooks(t.Context(), proto.HooksSave{Cwd: x.Cwd, Project: true}); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(x.Cwd, ".versta", "hooks.json"), says("mine"))
	blocked("")

	// 全局的是用户自己的，不用问。
	write(filepath.Join(h.Skills.GlobalRoot(), "hooks.json"), says("global"))
	blocked("global")
}
