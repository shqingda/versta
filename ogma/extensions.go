package ogma

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

var errOfflineDemo = errors.New("offline demo: only the bundled fixture is available")

// Create implements host.Runner for scheduled automations.
func (s *Server) Create(ctx context.Context, p proto.SessionCreate) (proto.Session, error) {
	// Old or imported schedules must not bypass the task agent picker.
	if isProtectedCLI(p.Engine, "") {
		return proto.Session{}, errProtectedCLI
	}
	return s.createSession(ctx, p)
}

// Prompt implements host.Runner for scheduled automations.
func (s *Server) Prompt(ctx context.Context, p proto.Prompt, receipt string) (proto.PromptResult, error) {
	return s.prompt(ctx, p, receipt)
}

// ogmaProviders are the providers Ogma knows and the accounts signed in.
type ogmaProviders struct {
	Providers []struct {
		Email          string `json:"email"`
		ID             string `json:"id"`
		Name           string `json:"name"`
		Configured     bool   `json:"configured"`
		CredentialType string `json:"credentialType"`
		DefaultModel   string `json:"defaultModel"`
		Methods        []struct {
			ID string `json:"id"` // oauth, api_key
		} `json:"methods"`
	} `json:"providers"`
	// Accounts are those beside each provider's default one.
	Accounts []struct {
		Email          string `json:"email"`
		ProviderID     string `json:"providerId"`
		Account        string `json:"account"`
		CredentialType string `json:"credentialType"`
	} `json:"accounts"`
}

// Concurrent startup reads share just the in-flight RPC. Credentials and
// account configuration are never cached across refreshes or agent restarts.
type catalogRequest struct {
	agent  *acp.AgentProcess
	done   chan struct{}
	result ogmaProviders
	err    error
}

func (s *Server) invalidateCatalog() {
	s.catalogMu.Lock()
	s.catalog = nil
	s.catalogMu.Unlock()
}

func (s *Server) ogmaProviders(ctx context.Context) (ogmaProviders, error) {
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return ogmaProviders{}, err
	}
	s.catalogMu.Lock()
	if req := s.catalog; req != nil && req.agent == ag {
		s.catalogMu.Unlock()
		select {
		case <-ctx.Done():
			return ogmaProviders{}, ctx.Err()
		case <-req.done:
			return req.result, req.err
		}
	}
	req := &catalogRequest{agent: ag, done: make(chan struct{})}
	s.catalog = req
	s.catalogMu.Unlock()
	start := time.Now()
	req.err = ag.CallExtension(ctx, "_ogma/accounts/list", map[string]any{}, &req.result)
	if s.opts.Trace != nil {
		s.opts.Trace("accounts_rpc", time.Since(start))
	}
	s.catalogMu.Lock()
	if s.catalog == req {
		s.catalog = nil
	}
	close(req.done)
	s.catalogMu.Unlock()
	return req.result, req.err
}

// listProviders lists what an account can be added from.
func (s *Server) listProviders(ctx context.Context) ([]proto.Provider, error) {
	if s.opts.OfflineDemo {
		return []proto.Provider{}, nil
	}
	s.mu.Lock()
	cached := s.providers
	s.mu.Unlock()
	if len(cached) > 0 {
		return cached, nil
	}
	got, err := s.ogmaProviders(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]proto.Provider, 0, len(got.Providers))
	for _, p := range got.Providers {
		v := proto.Provider{ID: p.ID, Name: or(p.Name, p.ID)}
		for _, m := range p.Methods {
			v.SignIn = v.SignIn || m.ID == "oauth"
			v.Key = v.Key || m.ID == "api_key"
		}
		out = append(out, v)
	}
	s.mu.Lock()
	if len(s.providers) == 0 && len(out) > 0 {
		s.providers = out
	}
	s.mu.Unlock()
	return out, nil
}

// Quota is optional. Supports both built-in Ogma accounts and external engines
// ("engine:codex", "engine:grok", "engine:pi/xai").
func (s *Server) accountQuota(ctx context.Context, id string) (proto.AccountQuota, error) {
	if s.opts.OfflineDemo {
		return proto.AccountQuota{Status: "unsupported", RemainingPct: -1}, nil
	}
	if eng, ok := strings.CutPrefix(id, "engine:"); ok && eng != "" {
		return s.externalEngineQuota(ctx, eng), nil
	}
	q := proto.AccountQuota{RemainingPct: -1}
	provider, label := splitAccount(id)
	switch provider {
	case "openai", "openrouter", "deepseek":
		// The providers whose quota Ogma reads (@ogma/provider/quota).
	case "xai":
		// Ogma has no xAI quota: go straight to the Grok CLI rather than
		// first starting Ogma only to hear "unsupported".
		if fq := s.fallbackCLIQuota(ctx, "grok"); fq.Status == "" && (fq.RemainingPct >= 0 || fq.Detail != "") {
			return fq, nil
		}
		return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}, nil
	default:
		return proto.AccountQuota{Status: "unsupported", RemainingPct: -1}, nil
	}
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return q, err
	}
	args := map[string]string{"providerId": provider}
	if label != "" {
		args["account"] = label
	}
	run, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := ag.CallExtension(run, "_ogma/accounts/quota", args, &q); err != nil {
		q = proto.AccountQuota{Status: "unavailable", RemainingPct: -1}
	}
	return q, nil
}

func (s *Server) lookupCLIPath(ctx context.Context, engine string) string {
	if s.opts.OfflineDemo {
		return ""
	}
	if p, err := s.externalPath(ctx, engine); err == nil || errors.Is(err, errProtectedCLI) {
		return p
	}
	if p, err := checkedCLI(engine, engine); err == nil && p != "" {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		for _, sub := range []string{".local/bin/" + engine, ".opencode/bin/" + engine} {
			cand := filepath.Join(home, sub)
			if p, err := checkedCLI(engine, cand); err == nil {
				return p
			}
		}
	}
	return ""
}

// agentSettings are the user's arguments and environment for the agent.
func (s *Server) agentSettings(ctx context.Context, engine string) proto.ExternalAgent {
	a, _, _ := s.externalAgent(ctx, engine)
	return a
}

func cliQuotaTimeout(engine string) time.Duration {
	// Grok starts a new process and queries the network on each usage read.
	if engine == "grok" {
		return 15 * time.Second
	}
	return 6 * time.Second
}

func (s *Server) fallbackCLIQuota(ctx context.Context, engine string) proto.AccountQuota {
	path := s.lookupCLIPath(ctx, engine)
	if path == "" {
		return proto.AccountQuota{Status: "unsupported", RemainingPct: -1}
	}
	qctx, cancel := context.WithTimeout(ctx, cliQuotaTimeout(engine))
	defer cancel()
	switch engine {
	case "codex":
		if q, err := codexAccountQuota(qctx, path, s.startDir(), s.agentSettings(ctx, engine)); err == nil {
			return q
		}
	case "grok":
		if q, err := grokAccountQuota(qctx, path, s.startDir()); err == nil {
			return q
		}
	}
	return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}
}

func (s *Server) externalEngineQuota(ctx context.Context, engine string) proto.AccountQuota {
	engine, provider, _ := strings.Cut(engine, "/")
	if isProtectedCLI(engine, "") {
		return proto.AccountQuota{Status: "unsupported", RemainingPct: -1}
	}
	path := s.lookupCLIPath(ctx, engine)
	if path == "" {
		return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}
	}
	qctx, cancel := context.WithTimeout(ctx, cliQuotaTimeout(engine))
	defer cancel()
	switch engine {
	case "pi":
		return s.piQuota(ctx, path, provider)
	case "codex":
		if q, err := codexAccountQuota(qctx, path, s.startDir(), s.agentSettings(ctx, engine)); err == nil {
			return q
		}
		return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}
	case "grok":
		if q, err := grokAccountQuota(qctx, path, s.startDir()); err == nil {
			return q
		}
		return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}
	default:
		return proto.AccountQuota{Status: "unsupported", RemainingPct: -1}
	}
}

// piQuota is the quota of the subscription Pi is signed in to. Pi does not
// tell it, so the provider's own agent is asked, as for Ogma's xAI account.
func (s *Server) piQuota(ctx context.Context, path, provider string) proto.AccountQuota {
	engine := map[string]string{"xai": "grok", "openai-codex": "codex"}[provider]
	if engine == "" {
		return proto.AccountQuota{Status: "unsupported", RemainingPct: -1}
	}
	check, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, _ := agentOutput(check, path, s.agentSettings(ctx, "pi"), "auth", "check", "--provider", provider, "--json", "--no-refresh")
	var auth struct {
		Type string `json:"authType"`
	}
	if json.Unmarshal(out, &auth) != nil || auth.Type == "" {
		return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}
	}
	if auth.Type != "oauth" { // a key is paid by use
		return proto.AccountQuota{Status: "unsupported", RemainingPct: -1}
	}
	return s.fallbackCLIQuota(ctx, engine)
}

func (s *Server) listAccounts(ctx context.Context) ([]proto.Account, error) {
	if s.opts.OfflineDemo {
		return []proto.Account{{ID: "fixture", Provider: "fixture", Name: "Ogma (offline)", Model: "fixture/m"}}, nil
	}
	got, err := s.ogmaProviders(ctx)
	if err != nil {
		return nil, err
	}
	accounts := got.accounts()
	if len(accounts) > 1 {
		models, err := s.listModels(ctx, "")
		if err == nil {
			fillAccountModels(accounts, models, proto.Settings{})
		}
	}
	return accounts, nil
}

func (got ogmaProviders) accounts() []proto.Account {
	out := []proto.Account{}
	for _, p := range got.Providers {
		if p.Configured {
			out = append(out, proto.Account{
				Email:        strings.TrimSpace(p.Email),
				ID:           p.ID,
				Provider:     p.ID,
				Name:         or(p.Name, p.ID),
				Model:        p.DefaultModel,
				Subscription: p.CredentialType == "oauth",
			})
		}
		for _, a := range got.Accounts {
			if a.ProviderID == p.ID && a.Account != "" {
				out = append(out, proto.Account{
					Email:        strings.TrimSpace(a.Email),
					ID:           p.ID + "/" + a.Account,
					Provider:     p.ID,
					Name:         or(p.Name, p.ID) + " (" + a.Account + ")",
					Model:        p.DefaultModel,
					Subscription: a.CredentialType == "oauth",
				})
			}
		}
	}
	return out
}

// signIn is a sign-in under way; a new one takes its place.
type signIn struct{ cancel context.CancelFunc }

func (s *Server) login(ctx context.Context, q proto.Login) (proto.Account, error) {
	if s.opts.OfflineDemo {
		return proto.Account{}, errOfflineDemo
	}
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return proto.Account{}, err
	}
	loginCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	in := &signIn{cancel}
	s.loginMu.Lock()
	if s.signIn != nil {
		s.signIn.cancel()
	}
	s.signIn, s.loginKey = in, q.Key
	s.loginMu.Unlock()
	defer func() {
		s.loginMu.Lock()
		if s.signIn == in {
			s.signIn, s.loginKey = nil, ""
		}
		s.loginMu.Unlock()
	}()

	method := q.Method
	if q.Key != "" {
		method = "api_key"
	} else if method == "" {
		method = "oauth"
	}
	var resp struct {
		ProviderID string `json:"providerId"`
		Account    string `json:"account"`
		Email      string `json:"email"`
	}
	if err := ag.CallExtension(loginCtx, "_ogma/accounts/login", map[string]any{
		"providerId": q.Provider, "method": method,
	}, &resp); err != nil {
		if loginCtx.Err() != nil {
			return proto.Account{}, proto.Errorf("cancelled", "sign-in cancelled")
		}
		return proto.Account{}, err
	}
	s.invalidateCatalog()
	if err := s.syncSettings(ctx, ag); err != nil {
		return proto.Account{}, err
	}
	id := or(resp.ProviderID, q.Provider)
	if resp.Account != "" {
		id += "/" + resp.Account
	}
	accounts, err := s.listAccounts(ctx)
	if err == nil {
		for _, a := range accounts {
			if a.ID == id {
				return a, nil
			}
		}
	}
	return proto.Account{ID: id, Provider: q.Provider, Name: id, Email: strings.TrimSpace(resp.Email), Subscription: method == "oauth"}, nil
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (s *Server) cancelLogin() {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.signIn != nil {
		s.signIn.cancel()
		s.signIn, s.loginKey = nil, ""
	}
}

func (s *Server) logout(ctx context.Context, account string) error {
	if s.opts.OfflineDemo {
		return errOfflineDemo
	}
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return err
	}
	provider, label := splitAccount(account)
	params := map[string]any{"providerId": provider}
	if label != "" {
		params["account"] = label
	}
	if err := ag.CallExtension(ctx, "_ogma/accounts/logout", params, nil); err != nil {
		return err
	}
	s.invalidateCatalog()
	return s.syncSettings(ctx, ag)
}

func (s *Server) listModels(ctx context.Context, account string) ([]proto.Model, error) {
	if s.opts.OfflineDemo {
		return []proto.Model{{ID: "fixture/m", Name: "fixture/m", Default: true}}, nil
	}
	if eng, ok := strings.CutPrefix(account, "engine:"); ok && eng != "" {
		return s.listExternalModels(ctx, eng)
	}
	if account == "*" {
		account = ""
	}
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return nil, err
	}
	return s.agentModels(ctx, ag, account)
}

func (s *Server) agentModels(ctx context.Context, ag *acp.AgentProcess, account string) ([]proto.Model, error) {
	// Ogma lists models with a session; one made for it is deleted again.
	id, opts, err := s.newOgma(ctx, ag, s.startDir())
	if err != nil {
		return nil, err
	}
	defer s.drop(ag, id)

	provider, _ := splitAccount(account)
	models := []proto.Model{}
	for _, opt := range opts {
		sel, ok := opt.Variant.(*acp.SessionConfigSelect)
		if !ok || sel.ConfigID != "model" {
			continue
		}
		all := slices.Clone(sel.Options.Options)
		for _, g := range sel.Options.Groups {
			all = append(all, g.Options...)
		}
		for _, o := range all {
			id := string(o.Value)
			if provider != "" && !strings.HasPrefix(id, provider+"/") {
				continue
			}
			models = append(models, proto.Model{ID: id, Name: o.Name, Default: id == string(sel.CurrentValue)})
		}
	}
	return models, nil
}

// startDir is the folder Ogma is started in.
func (s *Server) startDir() string {
	if s.opts.Cwd != "" {
		return s.opts.Cwd
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "/"
}

func (s *Server) setSettings(ctx context.Context, p proto.Settings) (proto.Settings, error) {
	saved, err := s.host.SetSettings(ctx, p)
	if err != nil {
		return proto.Settings{}, err
	}
	if s.opts.Home != "" {
		// Mirror BackgroundDaemon & DaemonIdleMinutes next to versta.db so the
		// next desktop startup can decide its mode BEFORE opening SQLite.
		prefPath := filepath.Join(filepath.Dir(s.opts.Home), "daemon-mode.json")
		if raw, mErr := json.Marshal(struct {
			Enabled     bool `json:"enabled"`
			IdleMinutes int  `json:"idleMinutes,omitempty"`
		}{Enabled: saved.BackgroundDaemon, IdleMinutes: saved.DaemonIdleMinutes}); mErr == nil {
			_ = os.WriteFile(prefPath, raw, 0o600)
		}
	}
	s.mu.Lock()
	changed := s.maxConcurrent != saved.MaxConcurrent
	s.maxConcurrent = saved.MaxConcurrent
	s.mu.Unlock()
	if changed {
		s.drainAvailable()
	}
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return saved, nil
	} // Local preferences remain usable offline.
	s.invalidateCatalog()
	return saved, s.syncSettings(ctx, ag)
}

// Serialize read + send so a concurrent login cannot restore a stale list.
func (s *Server) syncSettings(ctx context.Context, ag *acp.AgentProcess) error {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	p, err := s.host.Settings(ctx)
	if err != nil {
		return err
	}
	return s.sendSettingsPatch(ctx, ag, p)
}

func (s *Server) syncSettingsWith(ctx context.Context, ag *acp.AgentProcess, p proto.Settings) error {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	return s.sendSettingsPatch(ctx, ag, p)
}

func (s *Server) sendSettingsPatch(ctx context.Context, ag *acp.AgentProcess, p proto.Settings) error {
	patch := map[string]any{}
	if !s.opts.OfflineDemo && p.Sub != nil && p.Sub.Model != "" {
		patch["subagentModel"] = formatModelRef(*p.Sub)
	} else {
		patch["subagentModel"] = nil
	}
	if !s.opts.OfflineDemo && p.Light != nil && p.Light.Model != "" {
		patch["lightModel"] = formatModelRef(*p.Light)
	} else {
		patch["lightModel"] = nil
	}
	// Automatic account/provider fallback is permanently disabled for account safety.
	patch["fallback"] = fallbackModels(p, nil)
	return ag.CallExtension(ctx, "_ogma/settings/set", patch, nil)
}

// ACP v2 lists the available models in session config options. The
// account catalog need not include a default model.
func fillAccountModels(accounts []proto.Account, models []proto.Model, p proto.Settings) {
	primary, _ := splitAccount(p.Account)
	preferred := formatModelID(primary, p.Model)
	for i := range accounts {
		a := &accounts[i]
		for _, m := range models {
			if !strings.HasPrefix(m.ID, a.Provider+"/") {
				continue
			}
			if a.Model == "" || m.Default || m.ID == preferred {
				a.Model = m.ID
			}
			if m.ID == preferred {
				break
			}
		}
	}
}

// fallbackModels always returns an empty slice: automatic switching across
// accounts, providers, or auth methods is disabled to protect user accounts.
func fallbackModels(_ proto.Settings, _ []proto.Account) []string {
	return []string{}
}

// formatModelRef names a model as Ogma's settings do: provider/model, or
// provider@account/model for another account than the provider's default.
func formatModelRef(r proto.ModelRef) string {
	provider, label := splitAccount(r.Account)
	m := formatModelID(provider, r.Model)
	if label != "" {
		if model, ok := strings.CutPrefix(m, provider+"/"); ok {
			return provider + "@" + label + "/" + model
		}
	}
	return m
}

// formatModelID is the model as Ogma's options name it, provider/model:
// Versta keeps models as listModels gives them, with the provider.
func formatModelID(account, model string) string {
	if model == "" {
		return ""
	}
	if account == "" || strings.HasPrefix(model, account+"/") {
		return model
	}
	return account + "/" + model
}

func (s *Server) runShell(ctx context.Context, p proto.ShellRun) error {
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return err
	}
	cmdText := strings.TrimSpace(p.Command)
	if cmdText == "" {
		return proto.Errorf("bad_request", "empty command")
	}
	_, ls, err := s.ensureLive(ctx, x)
	if err != nil {
		return err
	}
	release, err := s.hold(ls)
	if err != nil {
		return err
	}
	defer release()
	runCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	s.mu.Lock()
	ls.stop = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		ls.stop = nil
		s.mu.Unlock()
	}()
	s.host.Stream(x.ID, proto.EventShellStart, p)

	c := exec.CommandContext(runCtx, "/bin/zsh", "-f", "-c", cmdText)
	c.Dir = x.Cwd
	// What the command started goes with it, and cannot hold its output open.
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGKILL) }
	c.WaitDelay = 2 * time.Second
	var buf bytes.Buffer
	c.Stdout = &buf
	c.Stderr = &buf
	runErr := c.Run()
	out := strings.ToValidUTF8(buf.String(), "\uFFFD")
	if len(out) > 32000 {
		out = strings.ToValidUTF8(out[:32000], "") + "\n… (truncated)"
	}
	stopped := runCtx.Err() != nil
	if runErr != nil && out == "" && !stopped {
		out = runErr.Error()
	}
	sh := proto.Shell{Command: cmdText, Output: out, Stopped: stopped}
	// The output goes with the next prompt: Ogma has no way to add to a
	// conversation without starting a turn.
	s.mu.Lock()
	s.shells[x.ID] = append(s.shells[x.ID], sh)
	s.mu.Unlock()
	return s.host.Record(context.WithoutCancel(ctx), x.ID, proto.EventShell, sh)
}

func (s *Server) commitMessage(ctx context.Context, p proto.CommitMessageQuery) (proto.CommitMessage, error) {
	if !filepath.IsAbs(p.Cwd) {
		return proto.CommitMessage{}, proto.Errorf("bad_request", "cwd must be absolute")
	}
	// Ogma 的 side_question 最多接收 16000 个 UTF-16 码元。
	// 用 UTF-8 字节数作保守上限，先扣除固定提示词。
	instruction := "Write a concise one-line git commit message for these uncommitted changes. Output only the commit message:\n\n"
	read := host.Uncommitted
	if p.PR {
		instruction = "Write a pull request for these changes of a git branch, in the language its commits are written in. Output only this: a concise title on the first line, an empty line, then a short Markdown body that says what changes for whom and why, and what a reviewer should look at. State nothing the changes do not show, such as tests having been run.\n\n"
		if t := host.PRTemplate(ctx, p.Cwd); t != "" {
			instruction += "The body follows this template:\n" + t + "\n\n"
		}
		read = host.BranchChanges
	}
	changes := read(ctx, p.Cwd, 16000-len(instruction))
	if strings.TrimSpace(changes) == "" {
		return proto.CommitMessage{}, proto.Errorf("bad_request", "nothing to commit")
	}
	question := instruction + changes

	var ogmaID acp.SessionID
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return proto.CommitMessage{}, err
	}
	if p.SessionID != "" {
		if x, err := s.host.Session(ctx, p.SessionID); err == nil {
			if _, ls, err := s.ensureLive(ctx, x); err == nil {
				ogmaID = ls.ogmaID
			}
		}
	}
	if ogmaID == "" {
		id, _, err := s.newOgma(ctx, ag, p.Cwd)
		if err != nil {
			return proto.CommitMessage{}, err
		}
		ogmaID = id
		defer s.drop(ag, id)
	}
	var resp struct {
		Answer string `json:"answer"`
	}
	if err := ag.CallExtension(ctx, "_ogma/session/side_question", map[string]any{
		"sessionId": string(ogmaID),
		"question":  question,
	}, &resp); err != nil {
		return proto.CommitMessage{}, err
	}
	answer := strings.TrimSpace(resp.Answer)
	if !p.PR {
		return proto.CommitMessage{Message: answer}, nil
	}
	title, body, _ := strings.Cut(answer, "\n")
	return proto.CommitMessage{Message: strings.TrimSpace(strings.TrimLeft(title, "# ")), Body: strings.TrimSpace(body)}, nil
}

// reloadResourcesAsync has Ogma read skills and plugins again, in
// each folder that has a session open. When the agent is already running,
// reload synchronously so the very next prompt sees the updated skills.
func (s *Server) reloadResourcesAsync() {
	s.agentMu.Lock()
	ag := s.agent
	s.agentMu.Unlock()
	if ag == nil {
		return
	}
	dirs := map[string]bool{"": true}
	s.mu.Lock()
	for _, ls := range s.byVersta {
		dirs[ls.cwd] = true
	}
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for dir := range dirs {
		params := map[string]any{}
		if dir != "" {
			params["cwd"] = dir
		}
		_ = ag.CallExtension(ctx, "_ogma/resources/reload", params, nil)
	}
}
