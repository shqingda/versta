package ogma

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// Create implements host.Runner for scheduled automations.
func (s *Server) Create(ctx context.Context, p proto.SessionCreate) (proto.Session, error) {
	return s.createSession(ctx, p)
}

// Prompt implements host.Runner for scheduled automations.
func (s *Server) Prompt(ctx context.Context, p proto.Prompt, receipt string) (proto.PromptResult, error) {
	return s.prompt(ctx, p, receipt)
}

func (s *Server) listAccounts(ctx context.Context) ([]proto.Account, error) {
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return nil, err
	}
	var resp struct {
		Providers []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Configured   bool   `json:"configured"`
			DefaultModel string `json:"defaultModel"`
		} `json:"providers"`
		Accounts []struct {
			ProviderID     string `json:"providerId"`
			Account        string `json:"account"`
			CredentialType string `json:"credentialType"`
		} `json:"accounts"`
	}
	if err := ag.CallExtension(ctx, "_ogma/accounts/list", map[string]any{}, &resp); err != nil {
		return nil, err
	}
	defaultModel := map[string]string{}
	providerName := map[string]string{}
	for _, p := range resp.Providers {
		if p.DefaultModel != "" {
			defaultModel[p.ID] = p.DefaultModel
		}
		if p.Name != "" {
			providerName[p.ID] = p.Name
		}
	}
	hasAccount := map[string]bool{}
	out := make([]proto.Account, 0, len(resp.Providers)+len(resp.Accounts))
	for _, a := range resp.Accounts {
		hasAccount[a.ProviderID] = true
		name := providerName[a.ProviderID]
		if name == "" {
			name = a.ProviderID
		}
		if a.Account != "" && a.Account != "default" {
			name += " (" + a.Account + ")"
		}
		id := a.ProviderID
		if a.Account != "" {
			id = a.ProviderID + "/" + a.Account
		}
		out = append(out, proto.Account{
			ID:           id,
			Provider:     a.ProviderID,
			Name:         name,
			Model:        defaultModel[a.ProviderID],
			Subscription: a.CredentialType == "oauth",
		})
	}
	for _, p := range resp.Providers {
		if !p.Configured || hasAccount[p.ID] {
			continue
		}
		name := p.Name
		if name == "" {
			name = p.ID
		}
		out = append(out, proto.Account{
			ID:       p.ID,
			Provider: p.ID,
			Name:     name,
			Model:    p.DefaultModel,
		})
	}
	return out, nil
}

func (s *Server) login(ctx context.Context, q proto.Login) (proto.Account, error) {
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return proto.Account{}, err
	}
	loginCtx, cancel := context.WithCancel(ctx)
	s.loginMu.Lock()
	if s.loginCancel != nil {
		s.loginCancel()
	}
	s.loginCancel = cancel
	s.loginKey = q.Key
	s.loginMu.Unlock()
	defer func() {
		cancel()
		s.loginMu.Lock()
		s.loginCancel = nil
		s.loginKey = ""
		s.loginMu.Unlock()
	}()

	method := q.Method
	if method == "" {
		if q.Key != "" {
			method = "api_key"
		} else {
			method = "oauth"
		}
	}
	params := map[string]any{
		"providerId": q.Provider,
		"method":     method,
	}
	var resp struct {
		ProviderID string `json:"providerId"`
		Account    string `json:"account"`
	}
	if err := ag.CallExtension(loginCtx, "_ogma/accounts/login", params, &resp); err != nil {
		if loginCtx.Err() != nil {
			return proto.Account{}, proto.Errorf("cancelled", "sign-in cancelled")
		}
		return proto.Account{}, err
	}
	id := resp.ProviderID
	if id == "" {
		id = q.Provider
	}
	if resp.Account != "" {
		id = id + "/" + resp.Account
	}
	return proto.Account{ID: id, Provider: q.Provider, Name: id}, nil
}

func (s *Server) cancelLogin() {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginCancel != nil {
		s.loginCancel()
		s.loginCancel = nil
	}
}

func (s *Server) logout(ctx context.Context, account string) error {
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return err
	}
	provider, label, hasLabel := strings.Cut(account, "/")
	params := map[string]any{"providerId": provider}
	if hasLabel && label != "" {
		params["account"] = label
	}
	return ag.CallExtension(ctx, "_ogma/accounts/logout", params, nil)
}

func (s *Server) listModels(ctx context.Context, account string) ([]proto.Model, error) {
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return nil, err
	}
	cwd := s.opts.Cwd
	if cwd == "" {
		cwd = s.opts.Home
	}
	resp, err := ag.NewSession(ctx, &acp.NewSessionRequest{
		Cwd:        acp.AbsolutePath(cwd),
		MCPServers: []acp.MCPServer{},
	})
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = ag.CloseSession(context.Background(), &acp.CloseSessionRequest{SessionID: resp.SessionID})
	}()

	providerFilter, _, _ := strings.Cut(account, "/")
	var models []proto.Model
	for _, opt := range resp.ConfigOptions {
		sel, ok := opt.Variant.(*acp.SessionConfigSelect)
		if !ok || sel.ConfigID != "model" {
			continue
		}
		add := func(id, name string) {
			if providerFilter != "" && !strings.HasPrefix(id, providerFilter+"/") && !strings.HasPrefix(id, providerFilter+"@") {
				return
			}
			models = append(models, proto.Model{
				ID:      id,
				Name:    name,
				Default: id == string(sel.CurrentValue),
			})
		}
		for _, o := range sel.Options.Options {
			add(string(o.Value), o.Name)
		}
		for _, g := range sel.Options.Groups {
			for _, o := range g.Options {
				add(string(o.Value), o.Name)
			}
		}
	}
	if models == nil {
		models = []proto.Model{}
	}
	return models, nil
}

func (s *Server) setSettings(ctx context.Context, p proto.Settings) (proto.Settings, error) {
	saved, err := s.host.SetSettings(ctx, p)
	if err != nil {
		return proto.Settings{}, err
	}
	// Sync model-role settings to Ogma when available.
	if ag, err := s.ensureAgent(ctx); err == nil {
		patch := map[string]any{}
		if p.Sub != nil && p.Sub.Model != "" {
			patch["subagentModel"] = formatModelRef(*p.Sub)
		} else {
			patch["subagentModel"] = nil
		}
		if p.Light != nil && p.Light.Model != "" {
			patch["lightModel"] = formatModelRef(*p.Light)
		} else {
			patch["lightModel"] = nil
		}
		_ = ag.CallExtension(ctx, "_ogma/settings/set", patch, nil)
	}
	return saved, nil
}

func formatModelRef(r proto.ModelRef) string {
	return formatModelID(r.Account, r.Model)
}

func formatModelID(account, model string) string {
	if model == "" {
		return ""
	}
	if account == "" || strings.Contains(model, "/") {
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
	s.host.Stream(x.ID, proto.EventShellStart, p)

	runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	c := exec.CommandContext(runCtx, "/bin/zsh", "-f", "-c", cmdText)
	c.Dir = x.Cwd
	var buf bytes.Buffer
	c.Stdout = &buf
	c.Stderr = &buf
	runErr := c.Run()
	out := buf.String()
	if len(out) > 32000 {
		out = out[:32000] + "\n… (truncated)"
	}
	stopped := runCtx.Err() != nil
	if runErr != nil && out == "" && !stopped {
		out = runErr.Error()
	}
	sh := proto.Shell{Command: cmdText, Output: out, Stopped: stopped}
	if err := s.host.Record(ctx, x.ID, proto.EventShell, sh); err != nil {
		return err
	}
	// Attach output to the next prompt sent to Ogma (B2 workaround).
	s.mu.Lock()
	if ls := s.byVersta[x.ID]; ls != nil {
		ls.pendingShell = append(ls.pendingShell, sh)
	}
	s.mu.Unlock()
	return nil
}

func (s *Server) commitMessage(ctx context.Context, p proto.CommitMessageQuery) (proto.CommitMessage, error) {
	if !filepath.IsAbs(p.Cwd) {
		return proto.CommitMessage{}, proto.Errorf("bad_request", "cwd must be absolute")
	}
	changes := host.Uncommitted(ctx, p.Cwd, 8000)
	if strings.TrimSpace(changes) == "" {
		return proto.CommitMessage{}, proto.Errorf("bad_request", "nothing to commit")
	}
	question := fmt.Sprintf("Write a concise one-line git commit message for these uncommitted changes. Output only the commit message:\n\n%s", changes)

	var ogmaID acp.SessionID
	var tempClose func()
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
		resp, err := ag.NewSession(ctx, &acp.NewSessionRequest{
			Cwd:        acp.AbsolutePath(p.Cwd),
			MCPServers: []acp.MCPServer{},
		})
		if err != nil {
			return proto.CommitMessage{}, err
		}
		ogmaID = resp.SessionID
		tempClose = func() {
			_, _ = ag.CloseSession(context.Background(), &acp.CloseSessionRequest{SessionID: ogmaID})
		}
		defer tempClose()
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
	return proto.CommitMessage{Message: strings.TrimSpace(resp.Answer)}, nil
}

func (s *Server) reloadResourcesAsync(cwd string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		ag, err := s.ensureAgent(ctx)
		if err != nil {
			return
		}
		params := map[string]any{}
		if cwd != "" {
			params["cwd"] = cwd
		}
		_ = ag.CallExtension(ctx, "_ogma/resources/reload", params, nil)
	}()
}
