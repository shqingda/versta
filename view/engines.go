package view

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

type EngineRow struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Found   bool   `json:"found"`
	Enabled bool   `json:"enabled"`
}

func engineName(id string) string {
	if id == "codex" {
		return "Codex CLI"
	}
	if strings.HasPrefix(id, "acp:") {
		return filepath.Base(id) + " · ACP v2"
	}
	return "Ogma"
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
	if !slices.ContainsFunc(agents, func(a proto.ExternalAgent) bool { return a.ID == "codex" }) {
		agents = append([]proto.ExternalAgent{{ID: "codex"}}, agents...)
	}
	s.engineRows = nil
	for _, a := range agents {
		path := a.Path
		if path == "" && a.ID == "codex" {
			path = "codex"
		}
		found, err := exec.LookPath(path)
		if err != nil {
			found = locales.EngineMissing()
		}
		s.engineRows = append(s.engineRows, EngineRow{a.ID, engineName(a.ID), found, err == nil, a.Enabled})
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
	} else if id != "codex" {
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
			if id != "codex" && (path == "" || id != "acp:"+path) {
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
