package view

import (
	"path/filepath"
	"slices"
	"time"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// OverviewView is what the open session works with: its folder, what the
// agent is told there and the servers it may use.
type OverviewView struct {
	// Folder is where the session works: "~/Projects/shop".
	Folder string `json:"folder"`
	// Changes are the folder's files not committed, or outside git what the
	// session changed; Scope is what the inspector shows of them.
	Changes      *ChangeSummary   `json:"changes,omitempty"`
	Scope        string           `json:"scope"`
	Instructions []InstructionRow `json:"instructions"`
	MCP          []MCPRow         `json:"mcp"`
}

// InstructionRow is a file of instructions the agent reads; Folder is where
// it is, "" in the session's own.
type InstructionRow struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Folder string `json:"folder,omitempty"`
}

// instructions keep the files found, so that a streamed reply does not look
// for them at each frame.
type instructions struct {
	cwd, engine string
	read        time.Time
	rows        []InstructionRow
}

const instructionsFresh = 2 * time.Second

func (s *Store) instructionRows(cur proto.Session) []InstructionRow {
	now := s.now()
	if k := s.instr; k.rows != nil && k.cwd == cur.Cwd && k.engine == cur.Engine && now.Sub(k.read) < instructionsFresh {
		return k.rows
	}
	ogmaHome := ""
	if h, ok := s.host.(interface{ OgmaHome() string }); ok {
		ogmaHome = h.OgmaHome()
	}
	rows := []InstructionRow{}
	if cur.Cwd != "" {
		for _, path := range host.InstructionFiles(cur.Engine, cur.Cwd, ogmaHome) {
			r := InstructionRow{Path: path, Name: filepath.Base(path)}
			if dir := filepath.Dir(path); dir != cur.Cwd {
				r.Folder = tildePath(dir)
			}
			rows = append(rows, r)
		}
	}
	s.instr = instructions{cwd: cur.Cwd, engine: cur.Engine, read: now, rows: rows}
	return rows
}

func (s *Store) overview(cur proto.Session, changed *ChangeSummary) *OverviewView {
	c := s.c
	v := &OverviewView{Folder: tildePath(cur.Cwd), Changes: changed, Scope: ScopeSession, Instructions: s.instructionRows(cur), MCP: []MCPRow{}}
	if w := c.Workspace; w.Branch != "" || w.Head != "" {
		v.Scope, v.Changes = ScopeUncommitted, nil
		if len(w.Files) > 0 {
			v.Changes = &ChangeSummary{Files: len(w.Files), Added: w.Added, Removed: w.Removed}
		}
	}
	// The servers of the settings are Ogma's; another agent has its own.
	if cur.Engine == "" && c.MCPFor == cur.Cwd {
		v.MCP = s.mcpRows()
	}
	return v
}

// OpenInstructions shows an instruction file of the overview: one of the
// session's folder in the side panel, another in the editor.
func (v *Versta) OpenInstructions(path string) error {
	var cwd string
	known := false
	v.s.call(func() {
		if cur := v.s.c.Current; cur != nil {
			cwd = cur.Cwd
			known = slices.ContainsFunc(v.s.instructionRows(*cur), func(r InstructionRow) bool { return r.Path == path })
		}
	})
	if !known {
		return errNoRequest
	}
	if rel, err := filepath.Rel(cwd, path); err == nil {
		if _, ok := inside(rel); ok {
			return v.OpenFileLink(path, 0)
		}
	}
	return openFile(path)
}
