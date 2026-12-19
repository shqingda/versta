package view

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// StartView is what a session with nothing in it yet offers: a line on
// its folder and ways to begin, picked from how the folder stands.
type StartView struct {
	// Sub is the line under the heading: "main 分支 · 2 个未提交改动".
	Sub     string                `json:"sub,omitempty"`
	Starts  []Start               `json:"starts"`
	Commits []proto.CommitSummary `json:"commits,omitempty"`
	Recent  []string              `json:"recent,omitempty"`
}

// Start is a way to begin; StartWith sends its prompt.
type Start struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// fresh is the open session having nothing in it yet.
func (s *Store) fresh() bool {
	c := s.c
	return c.Current != nil && len(c.Entries) == 0 && !c.Busy && len(c.Queued) == 0
}

// startView offers ways to begin in the open session's folder.
func (s *Store) startView() *StartView {
	if !s.fresh() {
		return nil
	}
	c := s.c
	ws := c.Workspace
	v := &StartView{Starts: []Start{}}
	if ws.Branch != "" {
		v.Sub = locales.BranchLine(ws.Branch)
		if n := len(ws.Files); n > 0 {
			v.Sub += " · " + locales.UncommittedChanges(n)
		}
	}
	for _, st := range s.starts() {
		v.Starts = append(v.Starts, Start{ID: st.id, Title: st.title, Detail: st.detail})
	}
	if len(ws.Commits) > 0 {
		v.Commits = ws.Commits[:min(5, len(ws.Commits))]
	}
	evalPath := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	cleanRel := func(raw string) (string, bool) {
		p := filepath.Clean(raw)
		cwd := c.Current.Cwd
		if filepath.IsAbs(p) {
			if cwd == "" {
				return "", false
			}
			rel, err := filepath.Rel(evalPath(cwd), evalPath(p))
			if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
				return "", false
			}
			p = rel
		}
		p = filepath.ToSlash(p)
		if p == "." || p == "" || strings.HasPrefix(p, "/var/") || strings.HasPrefix(p, "/private/var/") || strings.HasPrefix(p, "/tmp/") {
			return "", false
		}
		if isSearchIgnoredPath(p) {
			return "", false
		}
		return p, true
	}
	if len(ws.Recent) > 0 {
		for _, r := range ws.Recent {
			if rel, ok := cleanRel(r.Path); ok {
				v.Recent = append(v.Recent, rel)
				if len(v.Recent) >= 6 {
					break
				}
			}
		}
	} else if len(ws.Files) > 0 {
		for _, f := range ws.Files {
			if rel, ok := cleanRel(f.Path); ok {
				v.Recent = append(v.Recent, rel)
				if len(v.Recent) >= 6 {
					break
				}
			}
		}
	}
	return v
}

type offer struct {
	id, title, detail, prompt string
}

// starts are the ways to begin the folder suggests: its tests, when it
// has a test command; its uncommitted changes; a guide, when it has none.
func (s *Store) starts() []offer {
	c := s.c
	cwd := c.Current.Cwd
	var out []offer
	if cmd := testCommand(cwd); cmd != "" {
		out = append(out, offer{"tests", locales.StartTests(), locales.StartTestsDetail(cmd), locales.StartTestsPrompt(cmd)})
	}
	if ws := c.Workspace; len(ws.Files) > 0 {
		out = append(out, offer{"review", locales.StartReview(), locales.StartReviewDetail(strconv.Itoa(len(ws.Files)), strconv.Itoa(ws.Added), strconv.Itoa(ws.Removed)), reviewPrompt(c.Current)})
	}
	if !exists(filepath.Join(cwd, "AGENTS.md")) && !exists(filepath.Join(cwd, "CLAUDE.md")) {
		out = append(out, offer{"agents", locales.StartAgents(), locales.StartAgentsDetail(), locales.InitPrompt()})
	}
	return out
}

// testCommand guesses how the folder runs its tests.
func testCommand(cwd string) string {
	for _, t := range []struct{ file, cmd string }{
		{"go.mod", "go test ./..."},
		{"Cargo.toml", "cargo test"},
		{"package.json", "npm test"},
		{"pyproject.toml", "pytest"},
	} {
		if exists(filepath.Join(cwd, t.file)) {
			return t.cmd
		}
	}
	return ""
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// startWith begins the open session the way id says.
func (s *Store) startWith(id string) ([]proto.Command, error) {
	if !s.fresh() {
		return nil, errNoRequest
	}
	for _, st := range s.starts() {
		if st.id == id {
			return s.c.Prompt(st.prompt)
		}
	}
	return nil, errNoRequest
}

// freshComposer adds to the composer what a new session's footer shows:
// the folder, the branch, and whether to work in a worktree.
func (s *Store) freshComposer(v *ComposerView) {
	if !s.fresh() {
		return
	}
	c := s.c
	v.Fresh = true
	v.Project = projectName(c.Current.Cwd)
	v.Branch = c.Workspace.Branch
	v.Branches = append([]string{}, c.Workspace.Branches...)
	v.Worktree = c.Current.Worktree
	v.CanWorktree = c.Workspace.Branch != ""
}

func defaultExternalModelLabel() string {
	if locales.Language() == "Language" {
		return "Default (CLI)"
	}
	return "默认模型"
}

// pickers fills in the model and effort menus of the open session,
// including models from all connected accounts and ordering favorites/recent first.
func (s *Store) pickers(v *CurrentView, cur proto.Session) {
	v.ModelID = cur.Model
	v.Models, v.Efforts = []Option{}, []Option{}
	if cur.Engine != "" {
		defLabel := defaultExternalModelLabel()
		v.Models = []Option{{ID: "", Name: defLabel}}
		for _, m := range s.models["engine:"+cur.Engine] {
			name := m.Name
			if name == "" {
				name = m.ID
			}
			v.Models = append(v.Models, Option{ID: m.ID, Name: name})
		}
		matched := false
		for _, opt := range v.Models {
			if opt.ID == cur.Model {
				v.Model = opt.Name
				matched = true
				break
			}
		}
		if !matched && cur.Model != "" {
			v.Models = append(v.Models, Option{ID: cur.Model, Name: cur.Model})
			v.Model = cur.Model
		} else if cur.Model == "" {
			v.Model = defLabel
		}
		if cur.Engine == "codex" || cur.Engine == "grok" || cur.Engine == "pi" {
			v.Efforts = []Option{
				{ID: "", Name: locales.EffortDefault()},
				{ID: "low", Name: locales.EffortLow()},
				{ID: "medium", Name: locales.EffortMedium()},
				{ID: "high", Name: locales.EffortHigh()},
			}
			for _, e := range v.Efforts {
				if e.ID == cur.Effort && e.ID != "" {
					v.EffortName = e.Name
				}
			}
		}
		return
	}
	acc := cur.Account
	if acc == "" || len(s.models[acc]) == 0 {
		if def := s.account(); def != "" {
			acc = def
		}
	}
	var favs, recents []string
	if s.c.Settings != nil {
		favs = s.c.Settings.FavoriteModels
		recents = s.c.Settings.RecentModels
	}
	isFav := func(key string) bool {
		for _, f := range favs {
			if f == key {
				return true
			}
		}
		return false
	}
	recentIdx := func(key string) int {
		for i, r := range recents {
			if r == key {
				return i
			}
		}
		return -1
	}
	matched := false
	type ranked struct {
		opt    Option
		fav    bool
		recent int
		same   bool
	}
	var all []ranked
	addAccount := func(aID, aName, aProv string) {
		if aProv == "" {
			aProv, _, _ = strings.Cut(aID, "/")
		}
		for _, m := range s.models[aID] {
			bare := strings.TrimPrefix(m.ID, aProv+"/")
			key := aID + "/" + bare
			id := m.ID
			label := or(m.Name, bare)
			fav := isFav(key) || isFav(m.ID) || isFav(bare)
			if fav {
				label = "★ " + label
			}
			ri := recentIdx(key)
			if ri < 0 {
				ri = recentIdx(m.ID)
			}
			if ri < 0 {
				ri = recentIdx(bare)
			}
			all = append(all, ranked{opt: Option{id, label}, fav: fav, recent: ri, same: true})
			if m.ID == cur.Model || bare == cur.Model || key == cur.Model {
				v.ModelID = id
				v.Model = or(m.Name, bare)
				matched = true
			}
		}
	}
	if acc != "" {
		accName, accProv := acc, ""
		for _, a := range s.c.Accounts {
			if a.ID == acc {
				accName, accProv = a.Name, a.Provider
				break
			}
		}
		addAccount(acc, accName, accProv)
	}
	// Stable tier ordering: favorites -> recent -> current account -> other accounts.
	for _, r := range all {
		if r.fav {
			v.Models = append(v.Models, r.opt)
		}
	}
	for _, r := range all {
		if !r.fav && r.recent >= 0 {
			v.Models = append(v.Models, r.opt)
		}
	}
	for _, r := range all {
		if !r.fav && r.recent < 0 {
			v.Models = append(v.Models, r.opt)
		}
	}
	if !matched {
		if len(v.Models) > 0 {
			// Prefer the configured default model if it belongs to this account.
			picked := v.Models[0]
			if s.c.Settings != nil && s.c.Settings.Model != "" {
				for _, m := range v.Models {
					if m.ID == s.c.Settings.Model || m.ID == acc+"/"+s.c.Settings.Model || strings.TrimPrefix(m.ID, acc+"/") == s.c.Settings.Model {
						picked = m
						break
					}
				}
			}
			v.ModelID = picked.ID
			v.Model = picked.Name
		} else if len(s.c.Accounts) == 0 {
			// Never show an unconfigured fallback model when no account is logged in.
			v.Model = ""
			v.ModelID = ""
		}
	}
	for _, e := range efforts {
		v.Efforts = append(v.Efforts, Option{e.id, e.name.text()})
		if e.id == cur.Effort && e.id != "" {
			v.EffortName = e.name.text()
		}
	}
}

// keepModels keeps the client's model list by account, and asks for the
// open session's account's when it has none.
func (s *Store) keepModels() []proto.Command {
	c := s.c
	if s.models == nil {
		s.models = map[string][]proto.Model{}
		s.modelsAsked = map[string]bool{}
	}
	// Reset asked cache when the signed-in account list changes (login/logout).
	var key strings.Builder
	for _, a := range c.Accounts {
		key.WriteString(a.ID)
		key.WriteByte('\x00')
	}
	if k := key.String(); k != s.accountsKey {
		s.accountsKey = k
		clear(s.modelsAsked)
	}
	if c.ModelsFor == "*" {
		for _, a := range c.Accounts {
			prov := a.Provider
			if prov == "" {
				prov, _, _ = strings.Cut(a.ID, "/")
			}
			var bucket []proto.Model
			for _, m := range c.Models {
				if strings.HasPrefix(m.ID, prov+"/") {
					bucket = append(bucket, m)
				}
			}
			s.models[a.ID] = bucket
		}
	} else if c.ModelsFor != "" {
		s.models[c.ModelsFor] = c.Models
	}
	if c.Phase != client.Ready || c.Current == nil {
		return nil
	}
	var cmds []proto.Command
	cwd := c.Current.Cwd
	if cwd != "" && s.skillsCwd != cwd {
		s.skillsCwd = cwd
		if mc, err := c.ReadMCP(); err == nil {
			cmds = append(cmds, mc...)
		}
	}
	acc := c.Current.Account
	if c.Current.Engine != "" {
		acc = "engine:" + c.Current.Engine
	} else if len(c.Accounts) > 1 {
		acc = "*"
	} else if acc == "" {
		acc = s.account()
	}
	if acc != "" && !s.modelsAsked[acc] {
		s.modelsAsked[acc] = true
		if mc, err := c.ListModels(acc); err == nil {
			cmds = append(cmds, mc...)
		}
	}
	return cmds
}

// rowAgo is a sidebar row's time: none for the open session while it has
// nothing in it.
func (s *Store) rowAgo(now time.Time, x proto.Session) string {
	if c := s.c; c.Current != nil && c.Current.ID == x.ID && s.fresh() {
		return ""
	}
	if x.Updated.IsZero() {
		return ""
	}
	elapsed := now.Sub(x.Updated)
	switch {
	case elapsed < time.Minute:
		return locales.JustNow()
	case elapsed < time.Hour:
		return strconv.Itoa(int(elapsed/time.Minute)) + "m"
	case elapsed < 24*time.Hour:
		return strconv.Itoa(int(elapsed/time.Hour)) + "h"
	default:
		return strconv.Itoa(int(elapsed/(24*time.Hour))) + "d"
	}
}

// moveFresh moves the open session, while it has nothing in it, to the
// folder cwd: a new session there takes its place.
func (s *Store) moveFresh(cwd string) ([]proto.Command, error) {
	c := s.c
	old := ""
	if s.fresh() {
		old = c.Current.ID
	}
	var cmds []proto.Command
	if old != "" {
		// Delete must be queued before NewSessionIn transitions Phase to Syncing.
		del, err := c.Delete(old)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, del...)
	}
	created, err := c.NewSessionIn(cwd)
	if err != nil {
		return nil, err
	}
	s.movingFresh = old != ""
	return append(cmds, created...), nil
}
