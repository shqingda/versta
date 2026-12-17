package host

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shqingda/versta/host/skills"
	"github.com/shqingda/versta/proto"
)

type hookDoc struct {
	Hooks       map[string][]hookMatcher `json:"hooks"`
	PreToolUse  []hookMatcher            `json:"PreToolUse"`
	PostToolUse []hookMatcher            `json:"PostToolUse"`
	Stop        []hookMatcher            `json:"Stop"`
}

type hookMatcher struct {
	Matcher string        `json:"matcher"`
	Command string        `json:"command"`
	Hooks   []hookCommand `json:"hooks"`
}

type hookCommand struct {
	Type    string `json:"type"`
	Command string `json:"command"`
}

// hookFile 是一处 hooks 的来源。Project 的来自项目文件夹，跟着仓库走，
// 所以里面的命令要用户先同意。
type hookFile struct {
	path     string
	project  bool
	editable bool
}

func (h *Host) hookFiles(cwd string) []hookFile {
	var files []hookFile
	if cwd != "" {
		files = append(files,
			hookFile{filepath.Join(skills.ProjectDir(cwd), "hooks.json"), true, true},
			hookFile{filepath.Join(cwd, ".claude", "settings.json"), true, false},
		)
	}
	if global := h.Skills.GlobalRoot(); global != "" {
		files = append(files, hookFile{filepath.Join(global, "hooks.json"), false, true})
	}
	return append(files, h.pluginHookFiles(cwd)...)
}

// HookCommands 是 cwd 里某个事件现在可以执行的命令，不含还没同意的。
func (h *Host) HookCommands(cwd, event string) []proto.HookEntry {
	list, _ := h.ListHooks(context.Background(), cwd)
	return slices.DeleteFunc(list.Hooks, func(e proto.HookEntry) bool { return e.Event != event || e.Untrusted })
}

// ListHooks returns all configured hooks across project, global, Claude settings,
// and enabled plugins, indicating which entries are directly editable and
// which wait for the user's OK.
func (h *Host) ListHooks(ctx context.Context, cwd string) (proto.HooksList, error) {
	var out proto.HooksList
	trusted := h.trustedHooks(ctx)
	for _, file := range h.hookFiles(cwd) {
		b, err := os.ReadFile(file.path)
		if err != nil || len(b) == 0 {
			continue
		}
		var doc hookDoc
		if err := json.Unmarshal(b, &doc); err != nil {
			out.Error = file.path + ": " + err.Error()
			continue
		}
		flat := map[string][]hookMatcher{"PreToolUse": doc.PreToolUse, "PostToolUse": doc.PostToolUse, "Stop": doc.Stop}
		for _, event := range []string{"PreToolUse", "PostToolUse", "Stop"} {
			for _, g := range append(flat[event], doc.Hooks[event]...) {
				for _, c := range append([]hookCommand{{Command: g.Command}}, g.Hooks...) {
					command := strings.TrimSpace(c.Command)
					if command == "" || c.Type != "" && c.Type != "command" {
						continue
					}
					e := proto.HookEntry{Event: event, Matcher: g.Matcher, Command: command, Project: file.project, Source: file.path, Editable: file.editable}
					e.Untrusted = e.Project && !slices.Contains(trusted, hookTrustID(cwd, e))
					out.Hooks = append(out.Hooks, e)
				}
			}
		}
	}
	return out, nil
}

const hooksTrustKey = "hooks.trusted"

// hookTrustID 包含命令全文和触发条件，仓库改了其中任何一项都要重新同意。
func hookTrustID(cwd string, e proto.HookEntry) string {
	return strings.Join([]string{cwd, e.Event, strings.TrimSpace(e.Matcher), e.Command}, "\x00")
}

func (h *Host) trustedHooks(ctx context.Context) []string {
	var ids []string
	if b, err := h.Store.Setting(ctx, hooksTrustKey); err == nil && b != nil {
		_ = json.Unmarshal(b, &ids)
	}
	return ids
}

// TrustHook 同意执行项目里的一条 hook。参数是界面上显示的内容，
// 文件在这期间变了也不会放行用户没看过的命令。
func (h *Host) TrustHook(ctx context.Context, t proto.HookTrust) (proto.HooksList, error) {
	id := hookTrustID(t.Cwd, proto.HookEntry{Event: t.Event, Matcher: t.Matcher, Command: t.Command})
	if ids := h.trustedHooks(ctx); !slices.Contains(ids, id) {
		b, _ := json.Marshal(append(ids, id))
		if err := h.Store.SetSetting(ctx, hooksTrustKey, b); err != nil {
			return proto.HooksList{}, err
		}
	}
	return h.ListHooks(ctx, t.Cwd)
}

// trustSaved 同意用户自己写下的项目 hooks。保存时会带上整份列表，
// 其中还没同意的保持原样；已经删掉的不再算同意过。
func (h *Host) trustSaved(ctx context.Context, cwd string, saved []proto.HookEntry) error {
	list, err := h.ListHooks(ctx, cwd)
	if err != nil {
		return err
	}
	here := map[string]bool{}
	for _, e := range list.Hooks {
		if e.Project {
			here[hookTrustID(cwd, e)] = true
		}
	}
	ids := slices.DeleteFunc(h.trustedHooks(ctx), func(id string) bool {
		return strings.HasPrefix(id, cwd+"\x00") && !here[id]
	})
	for _, e := range saved {
		e.Command = strings.TrimSpace(e.Command)
		if id := hookTrustID(cwd, e); !e.Untrusted && here[id] && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	b, _ := json.Marshal(ids)
	return h.Store.SetSetting(ctx, hooksTrustKey, b)
}

// SaveHooks writes the editable hooks for project (.versta/hooks.json) or
// global (~/.versta/hooks.json) scope and returns the updated hook list.
func (h *Host) SaveHooks(ctx context.Context, s proto.HooksSave) (proto.HooksList, error) {
	var target string
	if s.Project {
		if strings.TrimSpace(s.Cwd) == "" {
			return proto.HooksList{}, proto.Errorf("bad_request", "cwd is required for project hooks")
		}
		target = filepath.Join(skills.ProjectDir(s.Cwd), "hooks.json")
	} else {
		global := h.Skills.GlobalRoot()
		if global == "" {
			return proto.HooksList{}, proto.Errorf("internal", "cannot determine global versta dir")
		}
		target = filepath.Join(global, "hooks.json")
	}

	doc := hookDoc{
		Hooks: make(map[string][]hookMatcher),
	}
	for _, h := range s.Hooks {
		cmd := strings.TrimSpace(h.Command)
		if cmd == "" {
			continue
		}
		ev := h.Event
		if ev != "PreToolUse" && ev != "PostToolUse" && ev != "Stop" {
			return proto.HooksList{}, proto.Errorf("bad_request", "unsupported hook event %q", ev)
		}
		doc.Hooks[ev] = append(doc.Hooks[ev], hookMatcher{
			Matcher: strings.TrimSpace(h.Matcher),
			Hooks:   []hookCommand{{Type: "command", Command: cmd}},
		})
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return proto.HooksList{}, err
	}
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return proto.HooksList{}, err
	}
	if s.Project {
		err = skills.WriteConfig(s.Cwd, "hooks.json", append(b, '\n'))
	} else {
		err = skills.WriteLocalFile(filepath.Dir(target), "hooks.json", append(b, '\n'))
	}
	if err != nil {
		return proto.HooksList{}, err
	}
	if s.Project {
		if err := h.trustSaved(ctx, s.Cwd, s.Hooks); err != nil {
			return proto.HooksList{}, err
		}
	}
	return h.ListHooks(ctx, s.Cwd)
}
