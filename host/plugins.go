package host

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/shqingda/versta/host/mcp"
	"github.com/shqingda/versta/host/skills"
	"github.com/shqingda/versta/proto"
)

const disabledPluginsKey = "plugins:disabled"

type pluginManifest struct {
	Name        string                     `json:"name"`
	Version     string                     `json:"version"`
	Description string                     `json:"description"`
	Author      string                     `json:"author"`
	Skills      paths                      `json:"skills"`
	Commands    paths                      `json:"commands"`
	Agents      paths                      `json:"agents"`
	Hooks       string                     `json:"hooks"`
	MCPServers  map[string]json.RawMessage `json:"mcpServers"`
}

// paths are folders of a plugin, relative to it: one as a string, or a
// list, as Claude Code's plugin.json allows.
type paths []string

func (p *paths) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*p = paths{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*p = many
	return nil
}

// PluginDirs are the folders of enabled plugins that hold kind (commands
// or agents): the manifest's, or the folder named kind.
func (h *Host) PluginDirs(cwd, kind string) []string {
	disabled := h.disabledPlugins(context.Background())
	var out []string
	for _, p := range h.scanPluginDirs(cwd) {
		man, ok := readPluginManifest(p.dir)
		if !ok || disabled[man.Name] {
			continue
		}
		roots := map[string]paths{"commands": man.Commands, "agents": man.Agents}[kind]
		if len(roots) == 0 {
			roots = paths{kind}
		}
		for _, r := range roots {
			dir := filepath.Join(p.dir, r)
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				out = append(out, dir)
			}
		}
	}
	return out
}

func (h *Host) globalPluginsDir() string {
	global := h.Skills.GlobalRoot()
	if global == "" {
		return ""
	}
	return filepath.Join(global, "plugins")
}

func (h *Host) disabledPlugins(ctx context.Context) map[string]bool {
	out := make(map[string]bool)
	if h.Store == nil {
		return out
	}
	b, err := h.Store.Setting(ctx, disabledPluginsKey)
	if err != nil || len(b) == 0 {
		return out
	}
	var names []string
	if json.Unmarshal(b, &names) == nil {
		for _, n := range names {
			out[n] = true
		}
	}
	return out
}

func (h *Host) setPluginDisabled(ctx context.Context, name string, disabled bool) error {
	cur := h.disabledPlugins(ctx)
	if disabled {
		cur[name] = true
	} else {
		delete(cur, name)
	}
	names := make([]string, 0, len(cur))
	for k := range cur {
		names = append(names, k)
	}
	sort.Strings(names)
	b, _ := json.Marshal(names)
	return h.Store.SetSetting(ctx, disabledPluginsKey, b)
}

func readPluginManifest(dir string) (pluginManifest, bool) {
	candidates := []string{
		filepath.Join(dir, ".versta-plugin", "plugin.json"),
		filepath.Join(dir, ".claude-plugin", "plugin.json"),
		filepath.Join(dir, "plugin.json"),
	}
	for _, p := range candidates {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var man pluginManifest
		if json.Unmarshal(b, &man) == nil {
			if man.Name == "" {
				man.Name = filepath.Base(dir)
			}
			return man, true
		}
	}
	return pluginManifest{}, false
}

func (h *Host) scanPluginDirs(cwd string) []struct {
	dir     string
	project bool
} {
	var roots []struct {
		dir     string
		project bool
	}
	if cwd != "" {
		roots = append(roots, struct {
			dir     string
			project bool
		}{filepath.Join(skills.ProjectDir(cwd), "plugins"), true})
	}
	if gd := h.globalPluginsDir(); gd != "" {
		roots = append(roots, struct {
			dir     string
			project bool
		}{gd, false})
	}
	var out []struct {
		dir     string
		project bool
	}
	for _, r := range roots {
		if !pluginRootSafe(r.dir) {
			continue
		}
		entries, err := os.ReadDir(r.dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			out = append(out, struct {
				dir     string
				project bool
			}{filepath.Join(r.dir, e.Name()), r.project})
		}
	}
	return out
}

func (h *Host) pluginHookFiles(cwd string) []hookFile {
	disabled := h.disabledPlugins(context.Background())
	var files []hookFile
	for _, p := range h.scanPluginDirs(cwd) {
		man, ok := readPluginManifest(p.dir)
		if !ok || disabled[man.Name] {
			continue
		}
		hookRel := man.Hooks
		if hookRel == "" {
			hookRel = filepath.Join("hooks", "hooks.json")
		}
		hp := filepath.Join(p.dir, hookRel)
		if _, err := os.Stat(hp); err == nil {
			files = append(files, hookFile{path: hp, project: p.project})
		}
	}
	return files
}

func (h *Host) pluginSkillDirs(cwd string) []skills.SkillDir {
	disabled := h.disabledPlugins(context.Background())
	var out []skills.SkillDir
	for _, p := range h.scanPluginDirs(cwd) {
		man, ok := readPluginManifest(p.dir)
		if !ok || disabled[man.Name] {
			continue
		}
		roots := man.Skills
		if len(roots) == 0 {
			roots = []string{"skills"}
		}
		for _, r := range roots {
			sd := filepath.Join(p.dir, r)
			if info, err := os.Stat(sd); err == nil && info.IsDir() {
				out = append(out, skills.SkillDir{Dir: sd, Project: p.project})
			}
		}
	}
	return out
}

// PluginMCPEntries are the MCP servers of enabled plugins.
func (h *Host) PluginMCPEntries(cwd string) []mcp.Entry {
	disabled := h.disabledPlugins(context.Background())
	var out []mcp.Entry
	for _, p := range h.scanPluginDirs(cwd) {
		man, ok := readPluginManifest(p.dir)
		if !ok || disabled[man.Name] || len(man.MCPServers) == 0 {
			continue
		}
		out = append(out, mcp.EntriesFromRaw(p.project, man.MCPServers)...)
	}
	return out
}

// ListPlugins lists installed global and project plugins.
func (h *Host) ListPlugins(ctx context.Context, cwd string) (proto.PluginList, error) {
	disabled := h.disabledPlugins(ctx)
	var out proto.PluginList
	for _, p := range h.scanPluginDirs(cwd) {
		man, ok := readPluginManifest(p.dir)
		if !ok {
			man = pluginManifest{Name: filepath.Base(p.dir)}
		}
		skillCount := countPluginSkills(p.dir, man.Skills)
		hookCount := countPluginHooks(p.dir, man.Hooks)
		mcpNames := make([]string, 0, len(man.MCPServers))
		for k := range man.MCPServers {
			mcpNames = append(mcpNames, k)
		}
		sort.Strings(mcpNames)
		out.Plugins = append(out.Plugins, proto.PluginInfo{
			Name:        man.Name,
			Version:     man.Version,
			Description: man.Description,
			Author:      man.Author,
			Dir:         p.dir,
			Project:     p.project,
			Enabled:     !disabled[man.Name],
			Skills:      skillCount,
			Hooks:       hookCount,
			MCPServers:  mcpNames,
		})
	}
	return out, nil
}

func countPluginSkills(dir string, roots []string) int {
	if len(roots) == 0 {
		roots = []string{"skills"}
	}
	n := 0
	for _, r := range roots {
		entries, err := os.ReadDir(filepath.Join(dir, r))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() {
				if _, err := os.Stat(filepath.Join(dir, r, e.Name(), "SKILL.md")); err == nil {
					n++
				}
			}
		}
	}
	return n
}

func countPluginHooks(dir, hookRel string) int {
	if hookRel == "" {
		hookRel = filepath.Join("hooks", "hooks.json")
	}
	b, err := os.ReadFile(filepath.Join(dir, hookRel))
	if err != nil {
		return 0
	}
	var doc hookDoc
	if json.Unmarshal(b, &doc) != nil {
		return 0
	}
	n := len(doc.PreToolUse) + len(doc.PostToolUse) + len(doc.Stop)
	for _, g := range doc.Hooks {
		n += len(g)
	}
	return n
}

// InstallPlugin installs a plugin package from a local directory or git URL.
func (h *Host) InstallPlugin(ctx context.Context, p proto.PluginInstall) (proto.PluginList, error) {
	src := strings.TrimSpace(p.Source)
	if src == "" {
		return proto.PluginList{}, proto.Errorf("bad_request", "plugin source is required")
	}
	var baseDir string
	if p.Project {
		if strings.TrimSpace(p.Cwd) == "" {
			return proto.PluginList{}, proto.Errorf("bad_request", "cwd is required for project plugin")
		}
		baseDir = filepath.Join(skills.ProjectDir(p.Cwd), "plugins")
	} else {
		baseDir = h.globalPluginsDir()
	}
	if baseDir == "" {
		return proto.PluginList{}, proto.Errorf("internal", "cannot determine plugins directory")
	}
	if !pluginRootSafe(baseDir) {
		return proto.PluginList{}, proto.Errorf("bad_request", "invalid plugin directory")
	}
	if err := os.MkdirAll(baseDir, 0700); err != nil {
		return proto.PluginList{}, err
	}
	isGit := strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "git@") || strings.HasSuffix(src, ".git")
	name := strings.TrimSuffix(filepath.Base(strings.TrimRight(src, "/")), ".git")
	if !isGit {
		var err error
		src, err = filepath.EvalSymlinks(src)
		if err != nil {
			return proto.PluginList{}, err
		}
		src, err = filepath.Abs(src)
		if err != nil {
			return proto.PluginList{}, err
		}
		if info, err := os.Stat(src); err != nil || !info.IsDir() {
			return proto.PluginList{}, proto.Errorf("bad_request", "plugin source is not a directory")
		}
		base, err := filepath.EvalSymlinks(baseDir)
		if err != nil {
			return proto.PluginList{}, err
		}
		if rel, err := filepath.Rel(src, base); err == nil && filepath.IsLocal(rel) {
			return proto.PluginList{}, proto.Errorf("bad_request", "plugin source contains the installation folder")
		}
		name = filepath.Base(src)
		if man, ok := readPluginManifest(src); ok && man.Name != "" {
			name = man.Name
		}
	}
	if !filepath.IsLocal(name) || name == "." || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return proto.PluginList{}, proto.Errorf("bad_request", "invalid plugin name %q", name)
	}
	dst := filepath.Join(baseDir, name)
	// Never remove the installed copy before a clone or local copy succeeds.
	tmp, err := os.MkdirTemp(baseDir, ".install-")
	if err != nil {
		return proto.PluginList{}, err
	}
	defer os.RemoveAll(tmp)
	next := filepath.Join(tmp, "next")
	if isGit {
		cmd := exec.CommandContext(ctx, "git", "clone", "--depth", "1", "--", src, next)
		if out, err := cmd.CombinedOutput(); err != nil {
			return proto.PluginList{}, proto.Errorf("internal", "git clone plugin: %s", strings.TrimSpace(string(out)))
		}
	} else if err := copyTree(src, next); err != nil {
		return proto.PluginList{}, err
	}
	if err := ctx.Err(); err != nil {
		return proto.PluginList{}, err
	}
	old := filepath.Join(baseDir, ".previous-"+NewID())
	moved := false
	if err := os.Rename(dst, old); err == nil {
		moved = true
	} else if !os.IsNotExist(err) {
		return proto.PluginList{}, err
	}
	if err := os.Rename(next, dst); err != nil {
		if moved {
			if rollback := os.Rename(old, dst); rollback != nil {
				return proto.PluginList{}, proto.Errorf("internal", "plugin restore failed; original saved at %s", old)
			}
		}
		return proto.PluginList{}, err
	}
	if moved {
		_ = os.RemoveAll(old)
	}
	return h.ListPlugins(ctx, p.Cwd)
}

func pluginRootSafe(dir string) bool {
	for _, p := range []string{filepath.Dir(dir), dir} {
		if info, err := os.Lstat(p); err == nil {
			if !info.IsDir() {
				return false
			}
		} else if !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

// TogglePlugin enables or disables an installed plugin.
func (h *Host) TogglePlugin(ctx context.Context, p proto.PluginToggle) (proto.PluginList, error) {
	if strings.TrimSpace(p.Name) == "" {
		return proto.PluginList{}, proto.Errorf("bad_request", "plugin name is required")
	}
	if err := h.setPluginDisabled(ctx, p.Name, !p.Enabled); err != nil {
		return proto.PluginList{}, err
	}
	return h.ListPlugins(ctx, p.Cwd)
}

// RemovePlugin uninstalls a plugin by name.
func (h *Host) RemovePlugin(ctx context.Context, p proto.PluginRemove) (proto.PluginList, error) {
	for _, pl := range h.scanPluginDirs(p.Cwd) {
		man, ok := readPluginManifest(pl.dir)
		name := filepath.Base(pl.dir)
		if ok && man.Name != "" {
			name = man.Name
		}
		if name == p.Name {
			if err := os.RemoveAll(pl.dir); err != nil {
				return proto.PluginList{}, err
			}
		}
	}
	return h.ListPlugins(ctx, p.Cwd)
}
