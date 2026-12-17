package host

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/host/mcp"
	"github.com/shqingda/versta/host/skills"
	"github.com/shqingda/versta/proto"
)

const (
	trustKey          = "mcp.trusted"
	disabledSkillsKey = "skills.disabled"
)

func (h *Host) disabledSkills(ctx context.Context) []string {
	var names []string
	if b, err := h.Store.Setting(ctx, disabledSkillsKey); err == nil && b != nil {
		_ = json.Unmarshal(b, &names)
	}
	return names
}

func (h *Host) skillDisabled(ctx context.Context, name string) bool {
	return slices.Contains(h.disabledSkills(ctx), name)
}

func trustID(cwd string, e mcp.Entry) string {
	return cwd + "\x00" + e.Name + "\x00" + e.Fingerprint
}

func (h *Host) trusted(ctx context.Context) []string {
	var ids []string
	if b, err := h.Store.Setting(ctx, trustKey); err == nil && b != nil {
		json.Unmarshal(b, &ids)
	}
	return ids
}

// UseSkills makes the loader leave out the skills turned off and add those
// of plugins. dir takes the place of ~/.versta, and of the rest of the home
// folder, when it is not empty.
func (h *Host) UseSkills(dir string) {
	h.Skills.GlobalDir = dir
	h.Skills.Disabled = func(name string) bool { return h.skillDisabled(context.Background(), name) }
	h.Skills.ExtraSkillDirs = h.pluginSkillDirs
}

// UseMCP serves the tools of the servers in userFile and in each folder's
// .mcp.json, the latter once the user trusts them.
func (h *Host) UseMCP(userFile string) {
	h.MCP = &mcp.Hub{
		UserFile: userFile,
		Trusted: func(cwd string, e mcp.Entry) bool {
			return slices.Contains(h.trusted(context.Background()), trustID(cwd, e))
		},
		ExtraEntries: h.PluginMCPEntries,
		Changed:      func() { h.Broadcast(proto.EventMCP, struct{}{}) },
	}
}

// SkillDirs are the folders of the skills turned on in cwd, and the names
// of those turned off: their own and their folders', for an agent that
// finds skills by folder.
func (h *Host) SkillDirs(cwd string) (on, off []string) {
	disabled := h.disabledSkills(context.Background())
	on, off = []string{}, []string{}
	for _, sk := range h.Skills.LoadAll(cwd).Skills {
		if !slices.Contains(disabled, sk.Name) {
			on = append(on, sk.Dir)
			continue
		}
		off = append(off, sk.Name)
		if base := filepath.Base(sk.Dir); base != sk.Name {
			off = append(off, base)
		}
	}
	return on, off
}

// MCPList says how each server and skill is for a folder.
func (h *Host) MCPList(ctx context.Context, q proto.MCPQuery) (proto.MCPList, error) {
	out := proto.MCPList{Servers: []proto.MCPServer{}}
	if q.Cwd != "" {
		disabled := h.disabledSkills(ctx)
		for _, sk := range h.Skills.LoadAll(q.Cwd).Skills {
			out.Skills = append(out.Skills, proto.SkillInfo{
				Name:        sk.Name,
				Description: sk.Description,
				Dir:         sk.Dir,
				Body:        sk.Body,
				Project:     sk.Project,
				Disabled:    slices.Contains(disabled, sk.Name),
			})
		}
	}
	out.Commands = commands(q.Cwd, h.PluginDirs(q.Cwd, "commands")...)
	if h.FillTools != nil {
		h.FillTools(q.Cwd, &out)
	}
	if h.MCP == nil {
		return out, nil
	}
	sts, err := h.MCP.Status(q.Cwd)
	if err != nil {
		out.Error = err.Error()
	}
	for _, st := range sts {
		target := st.Server.URL
		if st.Server.Command != "" {
			target = strings.Join(append([]string{st.Server.Command}, st.Server.Args...), " ")
		}
		out.Servers = append(out.Servers, proto.MCPServer{Name: st.Name, Project: st.Project, Target: target, State: st.State, Error: st.Error, LoginURL: st.LoginURL, Tools: st.Tools, Logs: st.Logs})
	}
	out.Resources = h.MCP.Resources(q.Cwd)
	out.Prompts = h.MCP.Prompts(q.Cwd)
	return out, nil
}

// MCPTrust lets a folder's server run, or stops trusting it.
func (h *Host) MCPTrust(ctx context.Context, t proto.MCPTrust) (proto.MCPList, error) {
	if h.MCP == nil {
		return proto.MCPList{}, proto.Errorf("bad_request", "MCP is off")
	}
	e, ok := h.MCP.ProjectEntry(t.Cwd, t.Name)
	if !ok {
		return proto.MCPList{}, proto.Errorf("not_found", "no project server %q in %s", t.Name, t.Cwd)
	}
	id := trustID(t.Cwd, e)
	ids := slices.DeleteFunc(h.trusted(ctx), func(x string) bool { return strings.HasPrefix(x, t.Cwd+"\x00"+t.Name+"\x00") })
	if t.Trust {
		ids = append(ids, id)
	}
	b, _ := json.Marshal(ids)
	if err := h.Store.SetSetting(ctx, trustKey, b); err != nil {
		return proto.MCPList{}, err
	}
	if !t.Trust {
		h.MCP.Disconnect(t.Cwd, t.Name, true)
	}
	return h.MCPList(ctx, proto.MCPQuery{Cwd: t.Cwd})
}

func (h *Host) mcpConfigPath(cwd string, project bool) (string, error) {
	if project {
		if strings.TrimSpace(cwd) == "" {
			return "", proto.Errorf("bad_request", "cwd is required for a project MCP server")
		}
		return filepath.Join(cwd, ".mcp.json"), nil
	}
	if h.MCP == nil || h.MCP.UserFile == "" {
		return "", proto.Errorf("bad_request", "user MCP config path is not set")
	}
	return h.MCP.UserFile, nil
}

// MCPSave adds or updates an MCP server in ~/.versta/mcp.json or <cwd>/.mcp.json.
func (h *Host) MCPSave(ctx context.Context, s proto.MCPSave) (proto.MCPList, error) {
	if h.MCP == nil {
		return proto.MCPList{}, proto.Errorf("bad_request", "MCP is off")
	}
	name := strings.TrimSpace(s.Name)
	cmd := strings.TrimSpace(s.Command)
	url := strings.TrimSpace(s.URL)
	if name == "" || (cmd == "" && url == "") {
		return proto.MCPList{}, proto.Errorf("bad_request", "server name and command or URL are required")
	}
	path, err := h.mcpConfigPath(s.Cwd, s.Project)
	if err != nil {
		return proto.MCPList{}, err
	}
	doc := map[string]any{}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return proto.MCPList{}, proto.Errorf("bad_request", "invalid MCP configuration file")
	}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &doc); err != nil {
			return proto.MCPList{}, proto.Errorf("bad_request", "%s: %v", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return proto.MCPList{}, err
	}
	servers := map[string]mcp.Server{}
	if raw, ok := doc["mcpServers"]; ok {
		rb, _ := json.Marshal(raw)
		_ = json.Unmarshal(rb, &servers)
	}
	entry := servers[name]
	if url != "" {
		entry.URL = url
		entry.Command, entry.Args = "", nil
	} else {
		entry.Command = cmd
		entry.Args = s.Args
		entry.URL = ""
	}
	servers[name] = entry
	doc["mcpServers"] = servers
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return proto.MCPList{}, err
	}
	outBytes, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return proto.MCPList{}, err
	}
	if err := skills.WriteLocalFile(filepath.Dir(path), filepath.Base(path), append(outBytes, '\n')); err != nil {
		return proto.MCPList{}, err
	}
	if s.Project {
		es, _ := mcp.Load(h.MCP.UserFile, s.Cwd)
		if i := slices.IndexFunc(es, func(e mcp.Entry) bool { return e.Name == name && e.Project }); i >= 0 {
			ids := slices.DeleteFunc(h.trusted(ctx), func(x string) bool { return strings.HasPrefix(x, s.Cwd+"\x00"+name+"\x00") })
			ids = append(ids, trustID(s.Cwd, es[i]))
			tb, _ := json.Marshal(ids)
			_ = h.Store.SetSetting(ctx, trustKey, tb)
		}
	}
	h.MCP.Disconnect(s.Cwd, name, s.Project)
	h.Broadcast(proto.EventMCP, struct{}{})
	return h.MCPList(ctx, proto.MCPQuery{Cwd: s.Cwd})
}

// MCPRemove deletes an MCP server from ~/.versta/mcp.json or <cwd>/.mcp.json.
func (h *Host) MCPRemove(ctx context.Context, r proto.MCPRemove) (proto.MCPList, error) {
	if h.MCP == nil {
		return proto.MCPList{}, proto.Errorf("bad_request", "MCP is off")
	}
	path, err := h.mcpConfigPath(r.Cwd, r.Project)
	if err != nil {
		return proto.MCPList{}, err
	}
	doc := map[string]any{}
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return proto.MCPList{}, proto.Errorf("bad_request", "invalid MCP configuration file")
	}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &doc); err != nil {
			return proto.MCPList{}, proto.Errorf("bad_request", "%s: %v", path, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return proto.MCPList{}, err
	}
	servers := map[string]mcp.Server{}
	if raw, ok := doc["mcpServers"]; ok {
		rb, _ := json.Marshal(raw)
		_ = json.Unmarshal(rb, &servers)
	}
	delete(servers, r.Name)
	doc["mcpServers"] = servers
	if fileExists(path) || len(servers) > 0 {
		outBytes, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return proto.MCPList{}, err
		}
		if err := skills.WriteLocalFile(filepath.Dir(path), filepath.Base(path), append(outBytes, '\n')); err != nil {
			return proto.MCPList{}, err
		}
	}
	if r.Project {
		ids := slices.DeleteFunc(h.trusted(ctx), func(x string) bool { return strings.HasPrefix(x, r.Cwd+"\x00"+r.Name+"\x00") })
		tb, _ := json.Marshal(ids)
		_ = h.Store.SetSetting(ctx, trustKey, tb)
	}
	h.MCP.Disconnect(r.Cwd, r.Name, r.Project)
	h.Broadcast(proto.EventMCP, struct{}{})
	return h.MCPList(ctx, proto.MCPQuery{Cwd: r.Cwd})
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// SkillToggle enables or disables a skill by name.
func (h *Host) SkillToggle(ctx context.Context, t proto.SkillToggle) (proto.MCPList, error) {
	name := strings.TrimSpace(t.Name)
	if name == "" {
		return proto.MCPList{}, proto.Errorf("bad_request", "skill name is required")
	}
	disabled := slices.DeleteFunc(h.disabledSkills(ctx), func(n string) bool { return n == name })
	if !t.Enabled {
		disabled = append(disabled, name)
	}
	b, _ := json.Marshal(disabled)
	if err := h.Store.SetSetting(ctx, disabledSkillsKey, b); err != nil {
		return proto.MCPList{}, err
	}
	return h.MCPList(ctx, proto.MCPQuery{Cwd: t.Cwd})
}

func (h *Host) skillsRoot(cwd string, project bool) (string, error) {
	if project {
		if strings.TrimSpace(cwd) == "" {
			return "", proto.Errorf("bad_request", "cwd is required for a project skill")
		}
		return filepath.Join(skills.ProjectDir(cwd), "skills"), nil
	}
	global := h.Skills.GlobalRoot()
	if global == "" {
		return "", proto.Errorf("bad_request", "global skills folder is unavailable")
	}
	return filepath.Join(global, "skills"), nil
}

func validSkillName(name string) bool {
	return name != "" && !strings.ContainsAny(name, `/\`) && name != "." && name != ".."
}

// SkillSave creates a skill or installs skills from a local folder or git URL.
func (h *Host) SkillSave(ctx context.Context, s proto.SkillSave) (proto.MCPList, error) {
	root, err := h.skillsRoot(s.Cwd, s.Project)
	if err != nil {
		return proto.MCPList{}, err
	}
	if src := strings.TrimSpace(s.Source); src != "" {
		if err := installSkillsFromSource(ctx, src, root); err != nil {
			return proto.MCPList{}, err
		}
		return h.MCPList(ctx, proto.MCPQuery{Cwd: s.Cwd})
	}
	name := strings.TrimSpace(s.Name)
	desc := strings.TrimSpace(s.Description)
	if !validSkillName(name) || desc == "" {
		return proto.MCPList{}, proto.Errorf("bad_request", "skill name and description are required")
	}
	data := []byte(formatSkillDoc(name, desc, s.Body))
	if s.Project {
		err = skills.WriteConfig(s.Cwd, "SKILL.md", data, "skills", name)
	} else {
		dir := filepath.Join(root, name)
		if err = os.MkdirAll(dir, 0700); err == nil {
			err = skills.WriteLocalFile(dir, "SKILL.md", data)
		}
	}
	if err != nil {
		return proto.MCPList{}, err
	}
	return h.MCPList(ctx, proto.MCPQuery{Cwd: s.Cwd})
}

// SkillRemove deletes an installed skill directory.
func (h *Host) SkillRemove(ctx context.Context, r proto.SkillRemove) (proto.MCPList, error) {
	name := strings.TrimSpace(r.Name)
	if !validSkillName(name) {
		return proto.MCPList{}, proto.Errorf("bad_request", "invalid skill name")
	}
	root, err := h.skillsRoot(r.Cwd, r.Project)
	if err != nil {
		return proto.MCPList{}, err
	}
	if r.Project {
		err = skills.RemoveSkill(r.Cwd, name)
	} else {
		err = os.RemoveAll(filepath.Join(root, name))
	}
	if err != nil {
		return proto.MCPList{}, err
	}
	return h.MCPList(ctx, proto.MCPQuery{Cwd: r.Cwd})
}

func formatSkillDoc(name, desc, body string) string {
	nb, _ := json.Marshal(strings.Join(strings.Fields(name), " "))
	db, _ := json.Marshal(strings.Join(strings.Fields(desc), " "))
	body = strings.TrimSpace(body)
	if body != "" {
		body += "\n"
	}
	return "---\nname: " + string(nb) + "\ndescription: " + string(db) + "\n---\n" + body
}

func installSkillsFromSource(ctx context.Context, src, targetRoot string) error {
	srcDir := src
	if info, err := os.Stat(src); err != nil || !info.IsDir() {
		tmp, err := os.MkdirTemp("", "versta-skill-src-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		cloneCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		out, err := exec.CommandContext(cloneCtx, "git", "clone", "--depth", "1", src, tmp).CombinedOutput()
		if err != nil {
			return proto.Errorf("bad_request", "git clone: %s", strings.TrimSpace(string(out)))
		}
		srcDir = tmp
	}
	candidates := findSkillDirs(srcDir)
	if len(candidates) == 0 {
		return proto.Errorf("not_found", "no SKILL.md found in %s", src)
	}
	for _, c := range candidates {
		data, err := os.ReadFile(filepath.Join(c, "SKILL.md"))
		if err != nil {
			return err
		}
		sk, err := skills.Parse(data)
		if err != nil {
			return proto.Errorf("bad_request", "invalid SKILL.md in %s: %v", c, err)
		}
		name := sk.Name
		if !validSkillName(name) {
			name = filepath.Base(c)
		}
		if !validSkillName(name) {
			return proto.Errorf("bad_request", "invalid skill name %q", sk.Name)
		}
		if err := copySkillDir(c, filepath.Join(targetRoot, name)); err != nil {
			return err
		}
	}
	return nil
}

func findSkillDirs(root string) []string {
	if fileExists(filepath.Join(root, "SKILL.md")) {
		return []string{root}
	}
	var out []string
	for _, pattern := range []string{
		filepath.Join(root, "*", "SKILL.md"),
		filepath.Join(root, "skills", "*", "SKILL.md"),
	} {
		matches, _ := filepath.Glob(pattern)
		for _, m := range matches {
			out = append(out, filepath.Dir(m))
		}
		if len(out) > 0 {
			break
		}
	}
	return out
}

func copySkillDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 || e.Name() == ".git" {
			continue
		}
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := copySkillDir(sp, dp); err != nil {
				return err
			}
			continue
		}
		in, err := os.Open(sp)
		if err != nil {
			return err
		}
		out, err := os.OpenFile(dp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			in.Close()
			return err
		}
		_, copyErr := io.Copy(out, in)
		in.Close()
		if closeErr := out.Close(); copyErr != nil {
			return copyErr
		} else if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

// commands reads the saved prompts for cwd: the folder's own first, then
// the user's, then those of plugins (extra); a name already taken is
// skipped. The first line is the description, unless the file starts with
// front matter.
func commands(cwd string, extra ...string) []proto.CommandInfo {
	var dirs []string
	if cwd != "" {
		dirs = append(dirs, filepath.Join(cwd, ".versta", "commands"), filepath.Join(cwd, ".claude", "commands"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".versta", "commands"))
	}
	dirs = append(dirs, extra...)
	var out []proto.CommandInfo
	seen := map[string]bool{}
	for _, dir := range dirs {
		names, _ := filepath.Glob(filepath.Join(dir, "*.md"))
		for _, path := range names {
			name := strings.TrimSuffix(filepath.Base(path), ".md")
			b, err := os.ReadFile(path)
			if err != nil || seen[name] || len(b) > 64<<10 {
				continue
			}
			seen[name] = true
			body, desc := strings.TrimSpace(string(b)), ""
			if rest, ok := strings.CutPrefix(body, "---\n"); ok {
				if front, after, ok := strings.Cut(rest, "\n---"); ok {
					body = strings.TrimSpace(after)
					for _, line := range strings.Split(front, "\n") {
						if v, ok := strings.CutPrefix(line, "description:"); ok {
							desc = strings.Trim(strings.TrimSpace(v), `"'`)
						}
					}
				}
			}
			if desc == "" {
				desc, _, _ = strings.Cut(body, "\n")
				desc = strings.TrimLeft(desc, "# ")
			}
			out = append(out, proto.CommandInfo{Name: name, Description: desc, Body: body})
		}
	}
	return out
}

// MCPRetry connects to the server again.
func (h *Host) MCPRetry(ctx context.Context, r proto.MCPRef) (proto.MCPList, error) {
	if h.MCP == nil {
		return proto.MCPList{}, proto.Errorf("bad_request", "MCP is off")
	}
	if !h.MCP.Retry(r.Cwd, r.Name) {
		return proto.MCPList{}, proto.Errorf("not_found", "no server %q", r.Name)
	}
	return h.MCPList(ctx, proto.MCPQuery{Cwd: r.Cwd})
}

// MCPLogin signs in to a remote server in the browser, then connects.
func (h *Host) MCPLogin(ctx context.Context, r proto.MCPRef) (proto.MCPList, error) {
	if h.MCP == nil {
		return proto.MCPList{}, proto.Errorf("bad_request", "MCP is off")
	}
	ok, err := h.MCP.Login(r.Cwd, r.Name)
	if !ok {
		return proto.MCPList{}, proto.Errorf("not_found", "no server %q", r.Name)
	}
	if err != nil {
		return proto.MCPList{}, proto.Errorf("bad_request", "%s", err.Error())
	}
	return h.MCPList(ctx, proto.MCPQuery{Cwd: r.Cwd})
}
