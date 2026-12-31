package view

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/host"
)

// PanelProject is the complete set of project data available on request.
// The page keeps Version outside the app and returns it to the host on use.
type PanelProject struct {
	Head    string `json:"head"`
	Branch  string `json:"branch"`
	Files   int    `json:"files"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Test    string `json:"test"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Version string `json:"version"`
}

// ReadPanelProject runs only on the user's explicit refresh.
func (v *Versta) ReadPanelProject(ctx context.Context, session, panelKey string) (PanelProject, error) {
	return v.s.panelAction(ctx, session, panelKey, "", "read")
}

// OpenPanelProject navigates to a built-in inspector. No generated arguments,
// test commands or approvals cross this boundary.
func (v *Versta) OpenPanelProject(ctx context.Context, session, panelKey, version, target string) error {
	if target != "changes" && target != "test" {
		return errNoRequest
	}
	_, err := v.s.panelAction(ctx, session, panelKey, version, target)
	return err
}

// CheckPanelDraft authorizes a local edit to the composer. The host neither
// receives the text nor sends a prompt on behalf of an app.
func (v *Versta) CheckPanelDraft(ctx context.Context, session, panelKey, version string) error {
	_, err := v.s.panelAction(ctx, session, panelKey, version, "draft")
	return err
}

type panelSource struct {
	entry   *client.Entry
	cwd     string
	project bool
}

func (s *Store) livePanel(session, key string) panelSource {
	c := s.c
	w := &c.Workspace
	if s.page != PageSession || session == "" || key == "" || s.currentID() != session ||
		s.rewind != nil || w.Testing || w.Committing || w.Pushing || w.Merging {
		return panelSource{}
	}
	e := c.CurrentReply()
	if e == nil || panelKey(session, e) != key {
		return panelSource{}
	}
	project, ok := panelApp(e.Text)
	cwd := c.Current.Cwd
	if !ok || project && (!filepath.IsAbs(cwd) || isNoProject(cwd)) {
		return panelSource{}
	}
	return panelSource{e, cwd, project}
}

func (s *Store) panelAction(ctx context.Context, session, key, version, action string) (PanelProject, error) {
	var source panelSource
	s.call(func() { source = s.livePanel(session, key) })
	if source.entry == nil || ctx.Err() != nil {
		return PanelProject{}, errNoRequest
	}
	if !source.project {
		if action == "draft" && version == "" {
			return PanelProject{}, nil
		}
		return PanelProject{}, errNoRequest
	}
	if action != "read" && version == "" {
		return PanelProject{}, errNoRequest
	}
	// Filesystem work stays off the store loop. Reread before using a
	// result, then check for navigation, rewind or a new turn during I/O.
	w, err := host.ReadPanelWorkspace(ctx, source.cwd)
	if err != nil || action == "test" && w.Head == "" {
		return PanelProject{}, errNoRequest
	}
	var result PanelProject
	err = errNoRequest
	s.call(func() {
		if ctx.Err() != nil || s.livePanel(session, key) != source {
			return
		}
		p := PanelProject{Head: w.Head, Branch: w.Branch, Files: w.Files, Added: w.Added, Removed: w.Removed, Test: "none"}
		receipt, stale := s.c.RevisionCheck()
		if receipt != nil {
			switch {
			case stale || w.Files != 0 || w.Head != receipt.Head:
				p.Test = "stale"
			case receipt.Passed:
				p.Test = "passed"
			default:
				p.Test = "failed"
			}
		}
		var planID string
		if plan := s.c.Plan; plan != nil {
			planID, p.Total = plan.ID, len(plan.Steps)
			for _, step := range plan.Steps {
				if step.Status == "completed" {
					p.Done++
				}
			}
		}
		b, _ := json.Marshal([]any{session, key, source.entry.Key, source.cwd, w.Digest, receipt, planID, p})
		p.Version = fmt.Sprintf("%x", sha256.Sum256(b))
		if action != "read" && p.Version != version {
			return
		}
		result, err = p, nil
		if action == "read" || action == "draft" {
			return
		}
		s.front(TabChanges)
		cmds, openErr := s.showInspector(true, ScopeUncommitted)
		if openErr != nil {
			err = openErr
			return
		}
		if action == "test" {
			s.insp.testRequest++
			s.insp.testSession = session
		}
		s.send(cmds)
		s.dirty = true
	})
	return result, err
}

// panelApp recognizes one direct app block in a closed, top-level fence.
// Never trust a project flag, source string or block index from the page.
func panelApp(text string) (project, ok bool) {
	const ticks = "```"
	var fence string
	var start int
	app := false
	for pos := 0; pos < len(text); {
		line, _, more := strings.Cut(text[pos:], "\n")
		end := pos
		pos += len(line)
		if more {
			pos++
		}
		line = strings.TrimRight(line, " \t\r")
		trim := strings.TrimLeft(line, " ")
		if len(line)-len(trim) > 3 || len(trim) < 3 || trim[0] != '`' && trim[0] != '~' {
			continue
		}
		n := 1
		for n < len(trim) && trim[n] == trim[0] {
			n++
		}
		if n < 3 {
			continue
		}
		if fence == "" {
			fence = trim[:n]
			app = line == ticks+"loomkit" || line == ticks+"versta-ui"
			start = pos
			continue
		}
		if n != len(trim) || !strings.HasPrefix(trim, fence) {
			continue
		}
		fence = ""
		if !app || line != ticks {
			continue
		}
		raw := strings.TrimSuffix(strings.TrimSuffix(text[start:end], "\n"), "\r")
		if len(raw) > 4*24000 || !utf8.ValidString(raw) || panelLength(raw) > 24000 {
			continue
		}
		var p map[string]any
		if json.Unmarshal([]byte(raw), &p) != nil {
			continue
		}
		title, _ := p["title"].(string)
		blocks, _ := p["blocks"].([]any)
		if strings.TrimSpace(title) == "" || panelLength(title) > 500 || len(blocks) > 24 {
			continue
		}
		for _, item := range blocks {
			b, _ := item.(map[string]any)
			if b["type"] != "app" {
				continue
			}
			// Only a native project summary can omit the program entirely.
			rawSource, scripted := b["source"]
			source, _ := rawSource.(string)
			_, declared := b["project"]
			value, isBool := b["project"].(bool)
			if ok || b["v"] != 1.0 || declared && !isBool {
				return false, false
			}
			if scripted {
				if strings.TrimSpace(source) == "" || len(source) > 16*1024 || len(b) > 4 || !declared && len(b) > 3 {
					return false, false
				}
			} else if !value || len(b) != 3 {
				return false, false
			}
			project, ok = value, true
		}
	}
	return project, ok
}

// LoomKit measures panel and title lengths in JavaScript string units.
func panelLength(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}
