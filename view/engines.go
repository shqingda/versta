package view

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

type EngineRow struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Path    string   `json:"path"`
	Version string   `json:"version,omitempty"`
	Caps    []string `json:"caps,omitempty"`
	Found   bool     `json:"found"`
	Enabled bool     `json:"enabled"`
	// Custom is a user-added ACP agent (removable, renameable).
	Custom bool `json:"custom,omitempty"`
	// Protected agents (Claude Code, Antigravity) are never run for versions.
	Protected bool `json:"protected,omitempty"`
	// CustomPath is the path the user set ("" finds Binary on PATH).
	CustomPath string   `json:"customPath,omitempty"`
	Binary     string   `json:"binary,omitempty"`
	Args       []string `json:"args,omitempty"`
	// DefaultArgs are used when Args is empty.
	DefaultArgs []string `json:"defaultArgs,omitempty"`
	Env         []string `json:"env,omitempty"`
	Install     string   `json:"install,omitempty"`
	Login       string   `json:"login,omitempty"`
	Docs        string   `json:"docs,omitempty"`
	Registry    string   `json:"registry,omitempty"`
}

// customNames are the names users gave custom agents, by id.
var customNames sync.Map

func engineName(id string) string {
	if b, ok := proto.Builtin(id); ok {
		return b.Name
	}
	if strings.HasPrefix(id, "acp:") {
		if n, ok := customNames.Load(id); ok && n.(string) != "" {
			return n.(string)
		}
		return filepath.Base(strings.TrimPrefix(id, "acp:"))
	}
	return "Ogma"
}

func engineCapabilities(id string) []string {
	switch id {
	case "codex":
		return []string{"steer", "history", "fork", "compact", "subagents", "review", "goal", "quota"}
	case "grok":
		return []string{"history", "goal", "quota"}
	case "pi":
		return []string{"history"}
	case "opencode":
		return []string{"history", "oauth"}
	case "claude":
		return []string{"history"}
	default:
		return []string{"acp"}
	}
}

func lookEnginePath(id, customPath string) (string, error) {
	if customPath != "" {
		return exec.LookPath(customPath)
	}
	if p, err := exec.LookPath(id); err == nil {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", exec.ErrNotFound
	}
	extraDirs := []string{
		filepath.Join(home, ".opencode", "bin"),
		filepath.Join(home, "Library", "pnpm", "bin"),
		filepath.Join(home, ".local", "bin"),
	}
	for _, dir := range extraDirs {
		cand := filepath.Join(dir, id)
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return cand, nil
		}
	}
	return "", exec.ErrNotFound
}

// isProtectedCLI reports whether id or path refers to a protected subscription
// CLI (Claude Code or Antigravity) that must never be auto-probed or executed
// without explicit user authorization.
func isProtectedCLI(id, path string) bool {
	check := func(s string) bool {
		base := strings.ToLower(strings.TrimSpace(filepath.Base(s)))
		switch base {
		case "claude", "claude-code", "agy", "antigravity":
			return true
		}
		return false
	}
	if check(id) {
		return true
	}
	if strings.HasPrefix(id, "acp:") && check(strings.TrimPrefix(id, "acp:")) {
		return true
	}
	if path != "" && check(path) {
		return true
	}
	return false
}

func engineOptions(set *proto.Settings) []Option {
	if set == nil {
		return nil
	}
	opts := []Option{{"", "Ogma"}}
	for _, a := range set.External {
		if a.Enabled {
			opts = append(opts, Option{a.ID, engineName(a.ID)})
		}
	}
	return opts
}

func (s *Store) scanEngines() {
	set := s.c.Settings
	if set == nil {
		return
	}
	agents := []proto.ExternalAgent{}
	for _, b := range proto.BuiltinAgents {
		i := slices.IndexFunc(set.External, func(a proto.ExternalAgent) bool { return a.ID == b.ID })
		if i >= 0 {
			agents = append(agents, set.External[i])
		} else {
			agents = append(agents, proto.ExternalAgent{ID: b.ID})
		}
	}
	for _, a := range set.External {
		if strings.HasPrefix(a.ID, "acp:") {
			customNames.Store(a.ID, a.Name)
			agents = append(agents, a)
		}
	}
	s.engineRows = nil
	for _, a := range agents {
		b, builtin := proto.Builtin(a.ID)
		bin := b.Binary
		if !builtin {
			bin = defaultCustomBinary(a)
		}
		// CLI discovery checks path existence only; never execute --version or
		// spawn external/protected CLIs during startup or settings discovery.
		found, err := lookEnginePath(bin, a.Path)
		if err != nil {
			found = locales.EngineMissing()
		}
		row := EngineRow{
			ID:         a.ID,
			Name:       engineName(a.ID),
			Path:       found,
			Caps:       engineCapabilities(a.ID),
			Found:      err == nil,
			Enabled:    a.Enabled,
			Custom:     !builtin,
			Protected:  b.Protected,
			CustomPath: a.Path,
			Binary:     bin,
			Args:       a.Args,
			Env:        a.Env,
			Registry:   a.Registry,
		}
		if builtin {
			row.DefaultArgs, row.Install, row.Login, row.Docs = b.Args, b.Install, b.Login, b.Docs
		}
		row.Version = s.engineVersions[a.ID]
		s.engineRows = append(s.engineRows, row)
	}
}

// defaultCustomBinary is the command of a custom agent added before agents had
// their own path field ("acp:/usr/local/bin/x").
func defaultCustomBinary(a proto.ExternalAgent) string {
	if a.Path != "" {
		return a.Path
	}
	if p := strings.TrimPrefix(a.ID, "acp:"); strings.HasPrefix(p, "/") {
		return p
	}
	return ""
}

func (v *Versta) RefreshEngines() error {
	return v.s.act(func() ([]proto.Command, error) { v.s.scanEngines(); return nil, nil })
}

// ChooseEngine asks for an agent's executable: a built-in agent's custom
// path, or ("acp") a new custom ACP agent.
func (v *Versta) ChooseEngine(ctx context.Context, id string) error {
	paths, err := v.s.host.ChooseFiles(ctx)
	if err != nil || len(paths) == 0 {
		return err
	}
	path, err := exec.LookPath(paths[0])
	if err != nil {
		return err
	}
	if id == "acp" {
		return v.SaveAgent(AgentForm{Name: filepath.Base(path), Path: path, Enabled: true})
	}
	if _, ok := proto.Builtin(id); !ok && !strings.HasPrefix(id, "acp:") {
		return errNoRequest
	}
	return v.s.updateExternal(id, func(a *proto.ExternalAgent) { a.Path = path })
}

func (v *Versta) EnableEngine(id string, on bool) error {
	return v.s.updateExternal(id, func(a *proto.ExternalAgent) { a.Enabled = on })
}

// AgentForm is what Settings › Agents edits: a custom agent in full, or a
// built-in agent's path, arguments and environment (ID set, Name ignored).
type AgentForm struct {
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Args     []string `json:"args,omitempty"`
	Env      []string `json:"env,omitempty"`
	Enabled  bool     `json:"enabled"`
	Registry string   `json:"registry,omitempty"`
}

func (f *AgentForm) clean() error {
	f.Name, f.Path = strings.TrimSpace(f.Name), strings.TrimSpace(f.Path)
	f.Args, f.Env = cleanLines(f.Args), cleanLines(f.Env)
	for _, kv := range f.Env {
		if k, _, ok := strings.Cut(kv, "="); !ok || strings.TrimSpace(k) == "" || strings.ContainsAny(k, " \t") {
			return fmt.Errorf("%s: %q", locales.AgentEnvInvalid(), kv)
		}
	}
	return nil
}

// SaveAgent adds a custom ACP agent (no ID) or changes an agent's path,
// arguments and environment.
func (v *Versta) SaveAgent(f AgentForm) error {
	if err := f.clean(); err != nil {
		return err
	}
	if f.ID != "" {
		return v.s.updateExternal(f.ID, func(a *proto.ExternalAgent) {
			if strings.HasPrefix(a.ID, "acp:") && f.Name != "" {
				a.Name = f.Name
				customNames.Store(a.ID, f.Name)
			}
			a.Path, a.Args, a.Env = f.Path, f.Args, f.Env
		})
	}
	if f.Name == "" || f.Path == "" {
		return errors.New(locales.AgentNeedsNameAndPath())
	}
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Settings == nil {
			return nil, errNoRequest
		}
		set := *v.s.c.Settings
		set.External = slices.Clone(set.External)
		base := "acp:" + agentSlug(f.Name)
		id := base
		for n := 2; slices.ContainsFunc(set.External, func(a proto.ExternalAgent) bool { return a.ID == id }); n++ {
			id = fmt.Sprintf("%s-%d", base, n)
		}
		set.External = append(set.External, proto.ExternalAgent{ID: id, Name: f.Name, Path: f.Path, Args: f.Args, Env: f.Env, Enabled: f.Enabled, Registry: f.Registry})
		customNames.Store(id, f.Name)
		cmds, err := v.s.c.SaveSettings(set)
		v.s.scanEngines()
		return cmds, err
	})
}

// RemoveAgent forgets a custom agent; its sessions keep their history.
func (v *Versta) RemoveAgent(id string) error {
	if !strings.HasPrefix(id, "acp:") {
		return errNoRequest
	}
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Settings == nil {
			return nil, errNoRequest
		}
		set := *v.s.c.Settings
		set.External = slices.DeleteFunc(slices.Clone(set.External), func(a proto.ExternalAgent) bool { return a.ID == id })
		if set.DefaultEngine == id {
			set.DefaultEngine = ""
		}
		cmds, err := v.s.c.SaveSettings(set)
		v.s.scanEngines()
		return cmds, err
	})
}

func cleanLines(in []string) []string {
	out := []string{}
	for _, l := range in {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func agentSlug(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	if s := strings.Trim(b.String(), "-"); s != "" {
		return s
	}
	return "agent"
}

func (s *Store) updateExternal(id string, change func(*proto.ExternalAgent)) error {
	return s.act(func() ([]proto.Command, error) {
		if s.c.Settings == nil {
			return nil, errNoRequest
		}
		set := *s.c.Settings
		set.External = slices.Clone(set.External)
		i := slices.IndexFunc(set.External, func(a proto.ExternalAgent) bool { return a.ID == id })
		if i < 0 {
			if _, ok := proto.Builtin(id); !ok {
				return nil, errNoRequest
			}
			i = len(set.External)
			set.External = append(set.External, proto.ExternalAgent{ID: id})
		}
		a := &set.External[i]
		a.Args, a.Env = slices.Clone(a.Args), slices.Clone(a.Env)
		change(a)
		if !a.Enabled && set.DefaultEngine == id {
			set.DefaultEngine = ""
		}
		cmds, err := s.c.SaveSettings(set)
		delete(s.modelsAsked, "engine:"+id)
		delete(s.engineVersions, id)
		s.scanEngines()
		return cmds, err
	})
}

func (v *Versta) NewWithEngine(id string) error {
	return v.s.act(func() ([]proto.Command, error) {
		cwd := ""
		if v.s.fresh() {
			cwd = v.s.c.Current.Cwd
		}
		return v.s.newChat(cwd, id)
	})
}
