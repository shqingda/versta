package ogma

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

// extModelCache is an agent's models, for the setup and sign-in they were
// asked with: another account may have others.
type extModelCache struct {
	key       string
	models    []proto.Model
	signedOut bool
	fetchedAt time.Time
}

const (
	extModelCacheTTL = 5 * time.Minute
	// extModelRetry is how long an agent that named no models is left alone.
	extModelRetry = 10 * time.Second
	// extSignedOut is how long an agent that was signed out is taken to be
	// so. A sign-in that writes its files is seen at once.
	extSignedOut = time.Minute
)

// errSignedOut is an agent that said it can run no model before a sign-in.
var errSignedOut = proto.Errorf(proto.CodeSignedOut, "the agent is not signed in")

// listExternalModels asks an enabled external CLI (codex, grok, pi, opencode)
// for the models its account has now.
func (s *Server) listExternalModels(ctx context.Context, engine string) ([]proto.Model, error) {
	if isProtectedCLI(engine, "") {
		// Protected subscription CLIs must never be auto-probed for models.
		return []proto.Model{}, nil
	}
	agent, path, err := s.externalAgent(ctx, engine)
	if err != nil {
		return []proto.Model{}, nil
	}
	key := extModelKey(path, agent)
	if models, out, ok := s.knownModels(engine, key); out {
		return nil, errSignedOut
	} else if ok {
		return models, nil
	}

	// A caller that gave up does not spoil the list for the others.
	probeCtx, cancel := context.WithTimeout(ctx, acpCatalogWait)
	defer cancel()
	var models []proto.Model
	var signedOut bool
	switch engine {
	case "codex":
		models, signedOut = codexModelsNow(probeCtx, path, agent)
	case "grok":
		models, signedOut = s.grokModels(probeCtx, path, agent)
	case "opencode":
		if models = s.acpCatalog(probeCtx, engine, path, agent, acpCommand(agent), ""); len(models) == 0 && probeCtx.Err() == nil {
			models = probeOpenCodeModels(probeCtx, path, agent)
		}
	case "pi":
		models, signedOut = probePiModels(probeCtx, path, agent)
	default:
		models = s.acpCatalog(probeCtx, engine, path, agent, agentArgs(agent), "")
	}
	if models == nil {
		models = []proto.Model{}
	}
	if ctx.Err() == nil {
		s.keepModels(engine, key, models, signedOut)
	}
	if signedOut {
		return nil, errSignedOut
	}
	return models, nil
}

// knownModels is what the agent said last, while that still holds.
func (s *Server) knownModels(engine, key string) (models []proto.Model, signedOut, ok bool) {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	c, ok := s.extModels[engine]
	ttl := extModelCacheTTL
	if c.signedOut {
		ttl = extSignedOut
	} else if len(c.models) == 0 {
		ttl = extModelRetry
	}
	if !ok || c.key != key || time.Since(c.fetchedAt) >= ttl {
		return nil, false, false
	}
	return slices.Clone(c.models), c.signedOut, true
}

func (s *Server) keepModels(engine, key string, models []proto.Model, signedOut bool) {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if s.extModels == nil {
		s.extModels = make(map[string]extModelCache)
	}
	s.extModels[engine] = extModelCache{key: key, models: slices.Clone(models), signedOut: signedOut, fetchedAt: time.Now()}
}

func extModelKey(path string, a proto.ExternalAgent) string {
	return codexSetup(path, "", a) + agentStamp(a.ID, a.Env)
}

// agentStamp changes with the agent's sign-in and its own settings. The files
// are not read.
func agentStamp(engine string, env []string) string {
	home, _ := os.UserHomeDir()
	at := func(key, dir string) string { return or(envValue(env, key), dir) }
	var files []string
	switch engine {
	case "codex":
		dir := codexHome(env)
		files = []string{filepath.Join(dir, "auth.json"), filepath.Join(dir, "config.toml")}
	case "pi":
		dir := at("PI_CODING_AGENT_DIR", filepath.Join(home, ".pi", "agent"))
		for _, f := range []string{"auth.json", "settings.json", "models.json"} {
			files = append(files, filepath.Join(dir, f))
		}
	case "grok":
		dir := at("GROK_HOME", filepath.Join(home, ".grok"))
		files = []string{filepath.Join(dir, "auth.json"), filepath.Join(dir, "config.toml")}
	case "opencode":
		files = []string{
			filepath.Join(at("XDG_DATA_HOME", filepath.Join(home, ".local", "share")), "opencode", "auth.json"),
			filepath.Join(at("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "opencode", "opencode.json"),
			filepath.Join(at("XDG_CONFIG_HOME", filepath.Join(home, ".config")), "opencode", "opencode.jsonc"),
		}
	}
	var b strings.Builder
	for _, f := range files {
		if fi, err := os.Stat(f); err == nil {
			fmt.Fprintf(&b, "|%d", fi.ModTime().UnixNano())
		} else {
			b.WriteString("|-")
		}
	}
	return b.String()
}

// envValue is what key is for an agent started with env.
func envValue(env []string, key string) string {
	v := os.Getenv(key)
	for _, kv := range env {
		if s, ok := strings.CutPrefix(kv, key+"="); ok {
			v = s
		}
	}
	return v
}

// probeCodexModels asks a Codex app-server of its own for the models the
// signed-in account may use.
func probeCodexModels(ctx context.Context, path string, agent ...proto.ExternalAgent) []proto.Model {
	models, _ := codexModelsNow(ctx, path, firstAgent(agent))
	return models
}

// codexModelsNow also tells whether Codex needs a sign-in first: it lists its
// models without one.
func codexModelsNow(ctx context.Context, path string, a proto.ExternalAgent) (models []proto.Model, signedOut bool) {
	l, err := startCodex(ctx, path, "", a)
	if err != nil {
		return nil, false
	}
	stop := context.AfterFunc(ctx, func() { _ = l.kill() })
	defer func() { stop(); l.shut() }()
	if models = l.catalog(ctx, ""); models == nil {
		return nil, false
	}
	var r struct {
		Account *struct{} `json:"account"`
		Needs   bool      `json:"requiresOpenaiAuth"`
	}
	err = l.aside(ctx, "account/read", map[string]any{"refreshToken": false}, &r)
	return models, err == nil && r.Account == nil && r.Needs
}

// catalog is Codex's model list, with what Codex runs unasked marked: the
// model its own settings name, else the account's default. A model starts with
// the effort those settings name when it offers it, else with its own default.
func (l *codexLink) catalog(ctx context.Context, cwd string) []proto.Model {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	models := []proto.Model{}
	cursor, id := "", 2
	l.mu.Lock()
	if l.thread != "" {
		id = 0 // the handshake has used it
	}
	l.mu.Unlock()
	for range 20 { // pages
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := l.callAs(ctx, id, "model/list", params)
		if err != nil {
			return nil
		}
		id = 0
		page, next, err := codexModels(raw)
		if err != nil {
			return nil
		}
		models = append(models, page...)
		if cursor = next; cursor == "" {
			break
		}
	}
	var r struct {
		Config struct {
			Model  string `json:"model"`
			Effort string `json:"model_reasoning_effort"`
		} `json:"config"`
	}
	params := map[string]any{"includeLayers": false}
	if cwd != "" {
		params["cwd"] = cwd
	}
	_ = l.aside(ctx, "config/read", params, &r)
	if _, ok := findModel(models, r.Config.Model); ok {
		for i := range models {
			models[i].Default = models[i].ID == r.Config.Model
		}
	}
	for i := range models {
		if slices.Contains(models[i].Efforts, r.Config.Effort) {
			models[i].DefaultEffort = r.Config.Effort
		}
	}
	return models
}

func codexModels(raw json.RawMessage) (models []proto.Model, next string, err error) {
	var res struct {
		NextCursor string `json:"nextCursor"`
		Data       []struct {
			ID                        string   `json:"id"`
			Model                     string   `json:"model"`
			DisplayName               string   `json:"displayName"`
			Hidden                    bool     `json:"hidden"`
			IsDefault                 bool     `json:"isDefault"`
			InputModalities           []string `json:"inputModalities"`
			DefaultEffort             string   `json:"defaultReasoningEffort"`
			SupportedReasoningEfforts []struct {
				ReasoningEffort string `json:"reasoningEffort"`
			} `json:"supportedReasoningEfforts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, "", err
	}
	for _, item := range res.Data {
		// Turns take the model's own name, which the id need not be.
		id := firstNonEmpty(item.Model, item.ID)
		if item.Hidden || id == "" {
			continue
		}
		var levels []string
		for _, e := range item.SupportedReasoningEfforts {
			if level := strings.TrimSpace(e.ReasoningEffort); level != "" && !slices.Contains(levels, level) {
				levels = append(levels, level)
			}
		}
		m := proto.Model{
			ID: id, Name: firstNonEmpty(item.DisplayName, id), Default: item.IsDefault,
			Efforts: levels, Reasoning: len(levels) > 0,
			Images: slices.Contains(item.InputModalities, "image"),
		}
		if slices.Contains(levels, item.DefaultEffort) {
			m.DefaultEffort = item.DefaultEffort
		}
		models = append(models, m)
	}
	return models, res.NextCursor, nil
}

// agentOutput runs a listing command of the agent in the user's setup.
func agentOutput(ctx context.Context, path string, a proto.ExternalAgent, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = agentEnv(a.Env)
	cmd.WaitDelay = time.Second // a child may hold its output open
	return cmd.Output()
}

// probeGrokModels parses `grok models` output.
func probeGrokModels(ctx context.Context, path string, a proto.ExternalAgent) []proto.Model {
	out, err := agentOutput(ctx, path, a, "models")
	if err != nil {
		return nil
	}
	var models []proto.Model
	seen := map[string]bool{}
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		isDefault := false
		if strings.HasPrefix(line, "* ") {
			isDefault = true
			line = strings.TrimSpace(strings.TrimPrefix(line, "* "))
		} else if strings.HasPrefix(line, "- ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "- "))
		} else {
			continue
		}
		if strings.HasSuffix(line, "(default)") {
			isDefault = true
			line = strings.TrimSpace(strings.TrimSuffix(line, "(default)"))
		}
		// Take first whitespace-delimited token as model ID.
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		id := fields[0]
		if id == "" || id == "default" || seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, proto.Model{
			ID:      id,
			Name:    id,
			Default: isDefault,
			Images:  true,
		})
	}
	return models
}

// probeOpenCodeModels parses `opencode models` output (one provider/model per line).
func probeOpenCodeModels(ctx context.Context, path string, a proto.ExternalAgent) []proto.Model {
	out, err := agentOutput(ctx, path, a, "models")
	if err != nil {
		return nil
	}
	var models []proto.Model
	seen := map[string]bool{}
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.ContainsAny(line, " \t") || !strings.Contains(line, "/") {
			continue
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		models = append(models, proto.Model{
			ID:     line,
			Name:   line,
			Images: true,
		})
	}
	return models
}

// probePiModels parses `pi --list-models` output.
func probePiModels(ctx context.Context, path string, a proto.ExternalAgent) (models []proto.Model, signedOut bool) {
	if models := piModelOptions(ctx, path, a); len(models) != 0 {
		return models, false
	}
	cmd := exec.CommandContext(ctx, path, "--list-models")
	cmd.Env = agentEnv(a.Env)
	cmd.WaitDelay = time.Second // a child may hold its output open
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, false
	}
	seen := map[string]bool{}
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "No models available") {
			return nil, true // it lists those of the providers signed in to
		}
		if line == "" ||
			strings.HasPrefix(line, "Warning:") ||
			strings.HasPrefix(line, "/") ||
			strings.HasPrefix(line, "provider") ||
			strings.HasPrefix(line, "PROVIDER") ||
			strings.HasPrefix(line, "-") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		id := fields[0]
		if len(fields) >= 2 && !strings.Contains(id, "/") && !strings.HasPrefix(fields[1], "(") {
			id = fields[0] + "/" + fields[1]
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		models = append(models, proto.Model{
			ID:   id,
			Name: id,
		})
	}
	return models, false
}
