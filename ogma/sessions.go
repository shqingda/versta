package ogma

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// A Versta session is backed by an Ogma session, made anew, or found again
// after Ogma restarted. Versta keeps the settings; configure brings Ogma's
// session in line with them each time one is opened.

// newOgma starts an Ogma session in the folder cwd.
func (s *Server) newOgma(ctx context.Context, ag *acp.AgentProcess, cwd string) (acp.SessionID, []acp.SessionConfigOption, error) {
	resp, err := ag.NewSession(ctx, &acp.NewSessionRequest{Cwd: acp.AbsolutePath(cwd), MCPServers: []acp.MCPServer{}, SystemPrompt: s.uiSystemPrompt(ag)})
	if err != nil {
		return "", nil, fmt.Errorf("ogma: session/new: %w", err)
	}
	return resp.SessionID, resp.ConfigOptions, nil
}

// resume opens an Ogma session that was stored.
// Without servers it has no MCP tools; syncMCP gives it those before a turn.
func (s *Server) resume(ctx context.Context, ag *acp.AgentProcess, id acp.SessionID, cwd string, servers ...acp.MCPServer) ([]acp.SessionConfigOption, error) {
	if servers == nil {
		servers = []acp.MCPServer{}
	}
	resp, err := ag.ResumeSession(ctx, &acp.ResumeSessionRequest{SessionID: id, Cwd: acp.AbsolutePath(cwd), MCPServers: servers, SystemPrompt: s.uiSystemPrompt(ag)})
	if err != nil {
		return nil, fmt.Errorf("ogma: session/resume: %w", err)
	}
	return resp.ConfigOptions, nil
}

// drop deletes an Ogma session that nothing uses any more.
func (s *Server) drop(ag *acp.AgentProcess, id acp.SessionID) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = ag.DeleteSession(ctx, &acp.DeleteSessionRequest{SessionID: id})
}

// closeOgma closes an idle Ogma session in memory while keeping its history on disk.
func (s *Server) closeOgma(ag *acp.AgentProcess, id acp.SessionID) {
	if ag == nil || id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = ag.CloseSession(ctx, &acp.CloseSessionRequest{SessionID: id})
}

const maxOpenOgmaSessions = 8

func (s *Server) evictIdleOgmaLocked(keepVerstaID string) []acp.SessionID {
	var toClose []acp.SessionID
	for len(s.byVersta) > maxOpenOgmaSessions {
		var victim *liveSession
		for id, ls := range s.byVersta {
			if id == keepVerstaID || ls.engine != "" || ls.running || ls.held || len(ls.queue) > 0 || ls.workingLocked() > 0 {
				continue
			}
			hasApproval := false
			for _, ap := range s.approvals {
				if ap.sessionID == id {
					hasApproval = true
					break
				}
			}
			if hasApproval {
				continue
			}
			if victim == nil || ls.lastUsed.Before(victim.lastUsed) {
				victim = ls
			}
		}
		if victim == nil {
			break
		}
		delete(s.byVersta, victim.verstaID)
		delete(s.byOgma, victim.ogmaID)
		if victim.ogmaID != "" {
			toClose = append(toClose, victim.ogmaID)
		}
	}
	return toClose
}

// evictIdleOgmaSessions closes the least-recently-used idle Ogma sessions when
// more than maxOpenOgmaSessions are kept open simultaneously.
func (s *Server) evictIdleOgmaSessions(ag *acp.AgentProcess, keepVerstaID string) {
	if ag == nil {
		return
	}
	s.mu.Lock()
	toClose := s.evictIdleOgmaLocked(keepVerstaID)
	s.mu.Unlock()
	for _, id := range toClose {
		go s.closeOgma(ag, id)
	}
}

// choices are the current value of a config option and the values it takes;
// ok is false when Ogma does not offer the option.
func choices(opts []acp.SessionConfigOption, id acp.SessionConfigID) (current string, values []string, ok bool) {
	for _, opt := range opts {
		sel, is := opt.Variant.(*acp.SessionConfigSelect)
		if !is || sel.ConfigID != id {
			continue
		}
		for _, o := range sel.Options.Options {
			values = append(values, string(o.Value))
		}
		for _, g := range sel.Options.Groups {
			for _, o := range g.Options {
				values = append(values, string(o.Value))
			}
		}
		return string(sel.CurrentValue), values, true
	}
	return "", nil, false
}

// splitAccount cuts an account's ID into its provider and, for one that is
// not the provider's default account, its label.
func splitAccount(id string) (provider, label string) {
	provider, label, _ = strings.Cut(id, "/")
	return provider, label
}

// configure gives an Ogma session the model, account, effort, mode and plan mode of x,
// each where it differs. Without a model x gets the first of its account,
// rather than one of a provider that has no key. What Ogma does not offer
// is left as it is; the error is one it refused. It returns the options as
// they are then.
func (s *Server) configure(ctx context.Context, ag *acp.AgentProcess, id acp.SessionID, opts []acp.SessionConfigOption, x *store.Session) ([]acp.SessionConfigOption, error) {
	if s.opts.OfflineDemo && ((x.Account != "" && x.Account != "fixture") || (x.Model != "" && x.Model != "fixture/m")) {
		return opts, errOfflineDemo
	}
	var failed error
	set := func(config acp.SessionConfigID, value string) {
		current, values, ok := choices(opts, config)
		if !ok || current == value {
			return
		}
		// Allow live-discovered models even if the session's cached opts predate discovery.
		if config != "model" && !slices.Contains(values, value) {
			return
		}
		resp, err := ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(id, config, acp.SessionConfigValueID(value)))
		if err != nil {
			failed = err
			return
		}
		opts = resp.ConfigOptions
	}
	mode, _, _ := choices(opts, "mode")
	switch {
	case x.Mode != "" && x.Mode != "ask":
		set("mode", x.Mode)
	case mode != "ask":
		// "ask" chosen in Ogma lets edits in the folder and commands in the
		// sandbox go by; a session with no mode asks before them too, as
		// Versta says it does.
		var resp struct {
			ConfigOptions []acp.SessionConfigOption `json:"configOptions"`
		}
		if err := ag.CallExtension(ctx, "_ogma/session/clear_mode", map[string]any{"sessionId": string(id)}, &resp); err != nil {
			failed = err
		} else {
			opts = resp.ConfigOptions
		}
	}

	provider, label := splitAccount(x.Account)
	if x.Model == "" && provider != "" {
		x.Model = s.standardModel(ctx, x.Account, opts)
	}
	if m := formatModelID(provider, x.Model); m != "" {
		set("model", m)
	}
	if provider != "" {
		if label == "" {
			label = "default"
		}
		set("account", label)
	}
	// After the model: changing it takes the effort back to its default.
	if _, levels, _ := choices(opts, "thought_level"); x.Effort != "" && slices.Contains(levels, x.Effort) {
		set("thought_level", x.Effort)
	} else {
		set("thought_level", "auto")
	}
	if x.Agent == proto.AgentPlan {
		// Never work in earnest where the user was told that nothing changes.
		if _, _, ok := choices(opts, "plan"); !ok {
			return opts, proto.Errorf("unsupported", "this Ogma has no plan mode")
		}
		set("plan", "on")
	} else {
		set("plan", "off")
	}
	if _, _, ok := choices(opts, "goal"); ok {
		if x.Agent == proto.AgentGoal {
			set("goal", "on")
		} else {
			set("goal", "off")
		}
	}
	return opts, failed
}

// standardModel is the model of an account that none was picked for: the one
// from the settings, the provider's own, the one Ogma is on, or the first.
// view.effortKey goes by the same order.
func (s *Server) standardModel(ctx context.Context, account string, opts []acp.SessionConfigOption) string {
	provider, _ := splitAccount(account)
	current, values, _ := choices(opts, "model")
	var wants []string
	if set, err := s.host.Settings(ctx); err == nil && set.Account == account {
		wants = append(wants, set.Model)
	}
	if got, err := s.ogmaProviders(ctx); err == nil {
		for _, a := range got.accounts() {
			if a.ID == account {
				wants = append(wants, a.Model)
			}
		}
	}
	for _, want := range wants {
		if m := formatModelID(provider, want); m != "" && slices.Contains(values, m) {
			return m
		}
	}
	if strings.HasPrefix(current, provider+"/") {
		return current
	}
	if i := slices.IndexFunc(values, func(v string) bool { return strings.HasPrefix(v, provider+"/") }); i >= 0 {
		return values[i]
	}
	return ""
}

// busyWith tells whether Ogma refused a setting because the last turn has
// not quite let go.
func busyWith(err error) bool {
	return strings.Contains(err.Error(), "Stop active runs") || strings.Contains(err.Error(), "Finish or cancel")
}

// settle brings the Ogma session in line with what the user chose while a
// turn ran, which Ogma takes between turns only.
func (s *Server) settle(ctx context.Context, ag *acp.AgentProcess, ls *liveSession) error {
	// Whoever comes second waits for the change under way, not just for stale
	// to be cleared: a prompt must not go out before plan mode is on.
	ls.confMu.Lock()
	defer ls.confMu.Unlock()
	s.mu.Lock()
	stale, ogmaID, opts := ls.stale, ls.ogmaID, ls.state.ConfigOptions
	ls.stale = false
	s.mu.Unlock()
	if !stale {
		return nil
	}
	x, err := s.host.Session(ctx, ls.verstaID)
	if err != nil {
		return err
	}
	was := x
	// Ogma lets go of a turn just after it says that it ended.
	for try := 0; ; try++ {
		opts, err = s.configure(ctx, ag, ogmaID, opts, &x)
		if err == nil || try == 20 || !busyWith(err) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	s.mu.Lock()
	ls.state.ConfigOptions = opts
	ls.stale = ls.stale || err != nil
	s.mu.Unlock()
	if was.Model != x.Model {
		_, _ = s.opts.Store.ReplaceModel(ctx, was, x.Model) // the one picked for its account
	}
	return err
}

func queueDir(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return filepath.Clean(dir)
}

// registerLive has the updates of the Ogma session go to x.
func (s *Server) registerLive(x store.Session, ogmaID acp.SessionID, opts []acp.SessionConfigOption, queue []queuedPrompt) *liveSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	ls := &liveSession{
		verstaID:      x.ID,
		queue:         queue,
		ogmaID:        ogmaID,
		cwd:           queueDir(x.Cwd),
		state:         state.New(ogmaID),
		startedTC:     map[acp.ToolCallID]bool{},
		endedTC:       map[acp.ToolCallID]bool{},
		settledSteers: map[string]string{},
		lastUsed:      time.Now(),
	}
	ls.state.ConfigOptions = opts
	s.byVersta[x.ID] = ls
	s.byOgma[ogmaID] = ls
	return ls
}

// live is the session as it runs in Ogma now, nil when it does not.
func (s *Server) live(id string) *liveSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byVersta[id]
}

// openLock is what opening a session, or moving it, holds.
func (s *Server) openLock(id string) *sync.Mutex {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.opening[id]
	if m == nil {
		m = &sync.Mutex{}
		s.opening[id] = m
	}
	return m
}

// ensureLive opens x in Ogma if it is not yet.
func (s *Server) ensureLive(ctx context.Context, x store.Session) (*acp.AgentProcess, *liveSession, error) {
	if x.Engine != "" {
		return nil, nil, proto.Errorf("unsupported", "this action requires Ogma")
	}
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return nil, nil, err
	}
	if err := s.waitSettingsSynced(ctx); err != nil {
		return nil, nil, err
	}
	if ls := s.live(x.ID); ls != nil {
		s.mu.Lock()
		ls.lastUsed = time.Now()
		s.mu.Unlock()
		return ag, ls, nil
	}
	lock := s.openLock(x.ID)
	lock.Lock()
	defer lock.Unlock()
	if ls := s.live(x.ID); ls != nil {
		return ag, ls, nil // another command opened it meanwhile
	}
	if x, err = s.host.Session(ctx, x.ID); err != nil {
		return nil, nil, err
	}
	id := acp.SessionID(x.OgmaSession)
	var opts []acp.SessionConfigOption
	if id != "" {
		opts, err = s.resume(ctx, ag, id, x.Cwd)
	} else if id, opts, err = s.newOgma(ctx, ag, x.Cwd); err == nil {
		err = s.opts.Store.SetOgmaSession(ctx, x.ID, string(id))
	}
	if err != nil {
		return nil, nil, err
	}
	opts, failed := s.configure(ctx, ag, id, opts, &x)
	queue, err := s.pausedQueue(ctx, x.ID)
	if err != nil {
		return nil, nil, err
	}
	ls := s.registerLive(x, id, opts, queue)
	ls.stale = failed != nil
	s.evictIdleOgmaSessions(ag, x.ID)
	return ag, ls, nil
}

func (s *Server) createSession(ctx context.Context, p proto.SessionCreate) (proto.Session, error) {
	if p.Cwd == "" {
		return proto.Session{}, proto.Errorf("bad_request", "cwd is required")
	}
	cwd, err := filepath.Abs(p.Cwd)
	if err != nil {
		return proto.Session{}, proto.Errorf("bad_request", "cwd: %v", err)
	}
	if p.Engine == "default" {
		set, err := s.host.Settings(ctx)
		if err != nil {
			return proto.Session{}, err
		}
		p.Engine = set.DefaultEngine
		if p.Engine != "" && p.Model == "" {
			p.Model = set.EngineModel
		}
	}
	if p.Engine != "" {
		if _, err := s.externalPath(ctx, p.Engine); err != nil {
			return proto.Session{}, err
		}
		if p.Mode == "" {
			p.Mode = "ask"
		}
		if !host.ValidMode(p.Mode) {
			return proto.Session{}, proto.Errorf("bad_request", "unknown permission mode %q", p.Mode)
		}
		x := store.Session{Empty: true, ID: host.NewID(), Cwd: cwd, Title: p.Title, Engine: p.Engine, Mode: p.Mode, Model: p.Model, Effort: p.Effort}
		if p.Worktree {
			if err := s.host.EnableWorktree(ctx, &x); err != nil {
				return proto.Session{}, err
			}
		}
		if err := s.opts.Store.CreateSession(ctx, x); err != nil {
			if p.Worktree {
				_ = s.host.DisableWorktree(context.WithoutCancel(ctx), &x, false)
			}
			return proto.Session{}, err
		}
		return s.host.SessionProto(ctx, x), nil
	}
	if set, err := s.host.Settings(ctx); err == nil {
		if p.Account == "" {
			p.Account = set.Account
			if p.Model == "" {
				p.Model = set.Model
			}
		}
		if p.Effort == "" {
			p.Effort = set.Effort
		}
		if p.Mode == "" {
			p.Mode = set.Mode
		}
	}
	if p.Mode == "" {
		p.Mode = "ask"
	}
	if !host.ValidMode(p.Mode) {
		return proto.Session{}, proto.Errorf("bad_request", "unknown permission mode %q", p.Mode)
	}
	if p.Account == "" && p.Model == "" {
		if accs, err := s.listAccounts(ctx); err == nil && len(accs) > 0 {
			p.Account = accs[0].ID
		}
	}
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return proto.Session{}, err
	}
	x := store.Session{
		Empty: true, ID: host.NewID(), Title: p.Title, Cwd: cwd,
		Account: p.Account, Model: p.Model, Effort: p.Effort, Mode: p.Mode,
	}
	var ogmaID acp.SessionID
	undo := func() {
		ctx := context.WithoutCancel(ctx)
		if ogmaID != "" {
			s.drop(ag, ogmaID)
		}
		_ = s.host.DisableWorktree(ctx, &x, false)
	}
	if p.Worktree {
		if err := s.host.EnableWorktree(ctx, &x); err != nil {
			return proto.Session{}, err
		}
	}
	ogmaID, opts, err := s.newOgma(ctx, ag, x.Cwd)
	if err != nil {
		undo()
		return proto.Session{}, err
	}
	opts, failed := s.configure(ctx, ag, ogmaID, opts, &x)
	if p.Title != "" {
		_, _ = ag.SetSessionTitle(ctx, &acp.SetSessionTitleRequest{SessionID: ogmaID, Title: p.Title})
	}
	x.OgmaSession = string(ogmaID)
	if err := s.opts.Store.CreateSession(ctx, x); err != nil {
		undo()
		return proto.Session{}, err
	}
	s.registerLive(x, ogmaID, opts, nil).stale = failed != nil
	ps := s.host.SessionProto(ctx, x)
	_ = s.host.Record(ctx, x.ID, proto.EventSession, ps)
	return ps, nil
}

func (s *Server) updateSession(ctx context.Context, p proto.SessionUpdate) (proto.Session, error) {
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return proto.Session{}, err
	}
	if x.Engine != "" && (p.Account != nil && *p.Account != "") {
		return proto.Session{}, proto.Errorf("unsupported", "managed by external agent")
	}
	if p.Mode != nil && !host.ValidMode(*p.Mode) {
		return proto.Session{}, proto.Errorf("bad_request", "unknown permission mode %q", *p.Mode)
	}
	patch := store.SessionPatch{Title: p.Title, Account: p.Account, Model: p.Model, Effort: p.Effort, Mode: p.Mode, Agent: p.Agent}
	if p.Worktree != nil {
		if x.Engine != "" {
			if x.RemoteID != "" || s.isRunning(x.ID) {
				return proto.Session{}, proto.Errorf("conflict", "worktree must be set before the first external agent turn")
			}
			if *p.Worktree {
				if err := s.host.EnableWorktree(ctx, &x); err != nil {
					return proto.Session{}, err
				}
			} else {
				if err := s.host.DisableWorktree(ctx, &x, true); err != nil {
					return proto.Session{}, err
				}
			}
			patch.Cwd = &x.Cwd
		} else if err := s.moveSession(ctx, &x, *p.Worktree, nil); err != nil {
			return proto.Session{}, err
		}
	}
	if p.WorktreeBase != nil {
		if s.isRunning(x.ID) {
			return proto.Session{}, proto.Errorf("conflict", "a turn is running")
		}
		if err := s.host.StartWorktreeFrom(ctx, &x, *p.WorktreeBase); err != nil {
			return proto.Session{}, err
		}
	}
	if x, err = s.opts.Store.PatchSession(ctx, x.ID, patch); err != nil {
		return proto.Session{}, err
	}
	if ls := s.live(x.ID); ls != nil && x.Engine == "" {
		if ag, err := s.ensureAgent(ctx); err == nil {
			if p.Title != nil {
				_, _ = ag.SetSessionTitle(ctx, &acp.SetSessionTitleRequest{SessionID: ls.ogmaID, Title: *p.Title})
			}
			if p.Mode != nil || p.Model != nil || p.Account != nil || p.Effort != nil || p.Agent != nil {
				s.mu.Lock()
				ls.stale = true
				s.mu.Unlock()
				// The mode counts from the next call; the rest waits for a
				// turn under way to end.
				if s.isRunning(x.ID) {
					ls.confMu.Lock()
					s.mu.Lock()
					opts := ls.state.ConfigOptions
					s.mu.Unlock()
					opts, _ = s.configure(ctx, ag, ls.ogmaID, opts, &x)
					s.mu.Lock()
					ls.state.ConfigOptions = opts
					s.mu.Unlock()
					ls.confMu.Unlock()
				} else if err := s.settle(ctx, ag, ls); err != nil {
					return proto.Session{}, err
				} else if x, err = s.host.Session(ctx, x.ID); err != nil {
					return proto.Session{}, err
				}
			}
		}
	}
	ps := s.host.SessionProto(ctx, x)
	_ = s.host.Record(ctx, x.ID, proto.EventSession, ps)
	return ps, nil
}

// moveSession moves x into a git worktree of its own, or back to its
// folder, and its conversation with it: Ogma's sessions stay in the folder
// they were made in, so it goes on in a branch of its own there.
func (s *Server) moveSession(ctx context.Context, x *store.Session, worktree bool, merged *proto.MergePR) error {
	repo, in := s.host.WorktreeRepo(ctx, x.ID)
	if in == worktree {
		return nil
	}
	ag, ls, err := s.ensureLive(ctx, *x)
	if err != nil {
		return err
	}
	if in {
		repo = queueDir(repo)
	}
	release, err := s.holdMove(ls, repo)
	if err != nil {
		return err
	}
	defer release()
	if worktree {
		err = s.host.EnableWorktree(ctx, x)
	} else if merged != nil {
		err = s.host.FinishMergedWorktree(ctx, x, *merged)
	} else {
		err = s.host.DisableWorktree(ctx, x, true)
	}
	if err != nil {
		return err
	}
	// Kept before the conversation moves: the folder has changed by now.
	now, err := s.opts.Store.PatchSession(ctx, x.ID, store.SessionPatch{Cwd: &x.Cwd})
	if err != nil {
		return err
	}
	*x = now
	var next acp.SessionID
	if turns, err := s.opts.Store.Events(ctx, x.ID, 0, 1, proto.EventTurnStart); err == nil && len(turns) == 0 {
		next, _, err = s.newOgma(ctx, ag, x.Cwd)
		if err != nil {
			return err
		}
	} else if next, err = s.branch(ctx, ag, ls.ogmaID, x.Cwd); err != nil {
		return err
	}
	if err := s.goOn(ctx, ag, ls, *x, next, 0, false); err != nil {
		return err
	}
	s.mu.Lock()
	ls.cwd = queueDir(x.Cwd)
	s.mu.Unlock()
	return nil
}

// branch copies an Ogma session into the folder cwd.
func (s *Server) branch(ctx context.Context, ag *acp.AgentProcess, from acp.SessionID, cwd string) (acp.SessionID, error) {
	var resp struct {
		SessionID acp.SessionID `json:"sessionId"`
	}
	err := ag.CallExtension(ctx, "_ogma/session/fork", map[string]any{"sessionId": string(from), "cwd": cwd}, &resp)
	if err == nil && resp.SessionID == "" {
		err = proto.Errorf("internal", "Ogma made no branch")
	}
	return resp.SessionID, err
}

func (s *Server) deleteSession(ctx context.Context, id string) error {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return err
	}
	if s.isRunning(id) {
		_ = s.cancel(ctx, id)
		for try := 0; try < 50 && s.isRunning(id); try++ {
			time.Sleep(100 * time.Millisecond)
		}
	}
	s.dropApprovals(func(p *pendingApproval) bool { return p.sessionID == id }, "")
	past := s.past(ctx, id)
	s.dropLink(id)
	s.mu.Lock()
	if ls := s.byVersta[id]; ls != nil {
		delete(s.byVersta, id)
		delete(s.byOgma, ls.ogmaID)
		for child, link := range s.childParent {
			if link.parent == ls {
				delete(s.childParent, child)
			}
		}
	}
	delete(s.rules, id)
	delete(s.shells, id)
	s.mu.Unlock()
	if ag, err := s.ensureAgent(ctx); err == nil {
		if x.OgmaSession != "" {
			s.drop(ag, acp.SessionID(x.OgmaSession))
		}
		for _, p := range past {
			s.drop(ag, p.ID)
		}
	}
	_ = s.host.DisableWorktree(ctx, &x, false)
	_ = s.opts.Store.DeleteSetting(ctx, pastKey(id))
	if id == filepath.Base(id) {
		_ = os.RemoveAll(s.attachmentDir(id))
	}
	return s.opts.Store.DeleteSession(ctx, id)
}

func (s *Server) mergePR(ctx context.Context, p proto.MergePR) (proto.MergeResult, error) {
	var result proto.MergeResult
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return result, err
	}
	if s.isRunning(x.ID) {
		return result, errTurnRunning
	}
	if err := host.MergePR(ctx, x.Cwd, p); err != nil {
		return result, err
	}
	if _, in := s.host.WorktreeRepo(ctx, x.ID); in {
		// External threads are bound to the original cwd.
		if x.Engine != "" {
			result.Warning = "external agent session still uses this worktree"
		} else if err := s.moveSession(ctx, &x, false, &p); err != nil {
			result.Warning = err.Error()
		}
		if current, err := s.host.Session(ctx, x.ID); err == nil {
			x = current
		}
		_ = s.host.Record(ctx, x.ID, proto.EventSession, s.host.SessionProto(ctx, x))
	}
	result.Session = s.host.SessionProto(ctx, x)
	return result, nil
}
