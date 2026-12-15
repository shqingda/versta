package view

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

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
}

func engineName(id string) string {
	switch id {
	case "codex":
		return "Codex CLI"
	case "grok":
		return "Grok Build"
	case "pi":
		return "Pi"
	case "opencode":
		return "OpenCode v2"
	}
	if strings.HasPrefix(id, "acp:") {
		return filepath.Base(id) + " · ACP v2"
	}
	return "Ogma"
}

func engineCapabilities(id string) []string {
	switch id {
	case "codex":
		return []string{"steer", "history", "fork", "compact", "subagents", "review", "goal", "quota"}
	case "grok":
		return []string{"steer", "history", "goal", "quota"}
	case "pi":
		return []string{"steer", "history"}
	case "opencode":
		return []string{"history", "oauth"}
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
	agents := slices.Clone(set.External)
	for _, builtin := range []string{"codex", "grok", "pi", "opencode"} {
		if !slices.ContainsFunc(agents, func(a proto.ExternalAgent) bool { return a.ID == builtin }) {
			agents = append(agents, proto.ExternalAgent{ID: builtin})
		}
	}
	s.engineRows = nil
	for _, a := range agents {
		found, err := lookEnginePath(a.ID, a.Path)
		if err != nil {
			found = locales.EngineMissing()
		}
		// CLI discovery checks path existence only; never execute --version or
		// spawn external/protected CLIs during startup or settings discovery.
		s.engineRows = append(s.engineRows, EngineRow{
			ID:      a.ID,
			Name:    engineName(a.ID),
			Path:    found,
			Caps:    engineCapabilities(a.ID),
			Found:   err == nil,
			Enabled: a.Enabled && !isProtectedCLI(a.ID, found),
		})
	}
}

func (v *Versta) RefreshEngines() error {
	return v.s.act(func() ([]proto.Command, error) { v.s.scanEngines(); return nil, nil })
}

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
		id = "acp:" + path
	} else if !slices.Contains([]string{"codex", "grok", "pi", "opencode"}, id) {
		return errNoRequest
	}
	return v.s.setExternal(id, path, true)
}

func (v *Versta) EnableEngine(id string, on bool) error { return v.s.setExternal(id, "", on) }

func (s *Store) setExternal(id, path string, on bool) error {
	return s.act(func() ([]proto.Command, error) {
		if s.c.Settings == nil {
			return nil, errNoRequest
		}
		set := *s.c.Settings
		set.External = slices.Clone(set.External)
		i := slices.IndexFunc(set.External, func(a proto.ExternalAgent) bool { return a.ID == id })
		if i < 0 {
			if !slices.Contains([]string{"codex", "grok", "pi", "opencode"}, id) && (path == "" || id != "acp:"+path) {
				return nil, errNoRequest
			}
			i = len(set.External)
			set.External = append(set.External, proto.ExternalAgent{ID: id})
		}
		a := &set.External[i]
		if path != "" {
			a.Path = path
		}
		a.Enabled = on
		if !on && set.DefaultEngine == id {
			set.DefaultEngine = ""
		}
		cmds, err := s.c.SaveSettings(set)
		delete(s.modelsAsked, "engine:"+id)
		s.scanEngines()
		return cmds, err
	})
}

func (v *Versta) NewWithEngine(id string) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.page = PageSession
		return v.s.c.NewWithEngine(id)
	})
}
