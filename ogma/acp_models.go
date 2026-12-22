package ogma

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// acpAsk starts the agent for a question that no session is about.
func (s *Server) acpAsk(ctx context.Context, engine, path string, a proto.ExternalAgent, args []string, ask func(r *acpRun, hello acpHello) error) error {
	t := &externalTurn{s: s, x: store.Session{Engine: engine, Cwd: s.startDir()}, path: path, agent: a}
	p, err := t.startProc(args, "", strayACP)
	if err != nil {
		return err
	}
	defer p.shut()
	defer p.attach(nil)()
	// The caller's deadline bounds the silence.
	r := &acpRun{t: t, p: p, a: &acpSession{}, label: engine, ctx: ctx, quiet: time.Hour, timer: time.NewTimer(time.Hour)}
	defer r.timer.Stop()
	hello, err := r.greet()
	if err == nil {
		err = ask(r, hello)
	}
	if ctx.Err() != nil {
		_ = p.kill()
	}
	return err
}

// acpCatalog reads an agent's models off a session made for it, which is
// deleted again; an agent that cannot delete one is not asked. Only the model
// the session has says which levels it takes: want names another to try.
func (s *Server) acpCatalog(ctx context.Context, engine, path string, a proto.ExternalAgent, args []string, want string) (models []proto.Model) {
	_ = s.acpAsk(ctx, engine, path, a, args, func(r *acpRun, hello acpHello) error {
		if len(hello.AgentCapabilities.SessionCapabilities.Delete) == 0 {
			return nil
		}
		raw, err := r.call("session/new", obj{"cwd": s.startDir(), "mcpServers": []any{}})
		if err != nil {
			return err
		}
		var made struct {
			SessionID string `json:"sessionId"`
		}
		if err := json.Unmarshal(raw, &made); err != nil || made.SessionID == "" {
			return err
		}
		r.p.session = made.SessionID
		defer func() { _, _ = r.call("session/delete", obj{"sessionId": made.SessionID}) }()
		r.a.take(raw)
		model, ok := r.a.option("model", "model")
		if !ok {
			return nil
		}
		standard := model.current()
		if want != "" && want != standard {
			if !slices.Contains(model.values(), want) {
				return nil
			}
			if err := r.set(model, want); err != nil {
				return err
			}
		}
		effort, _ := r.a.effort()
		now := or(want, standard)
		for _, c := range model.choices() {
			m := proto.Model{ID: c.Value, Name: or(c.Name, c.Value), Default: c.Value == standard, Images: true}
			if c.Value == now {
				m.Efforts, m.DefaultEffort = effort.values(), effort.current()
				// The agent's own choice is no level above the others.
				if i := slices.Index(m.Efforts, "default"); i > 0 {
					m.Efforts = slices.Insert(slices.Delete(m.Efforts, i, i+1), 0, "default")
				}
				m.Reasoning = len(m.Efforts) > 0
			}
			if want == "" || c.Value == want {
				models = append(models, m)
			}
		}
		return nil
	})
	return models
}

// engineModelOptions is what the agent says of one model, where its list does
// not say how much each may think.
func (s *Server) engineModelOptions(ctx context.Context, engine, model string) ([]proto.Model, error) {
	models, err := s.listExternalModels(ctx, engine)
	if err != nil || model == "" {
		return nil, nil // the list itself says why
	}
	m, ok := findModel(models, model)
	if !ok || !asksPerModel(engine) || len(m.Efforts) > 0 {
		if !ok {
			return nil, nil
		}
		return []proto.Model{m}, nil
	}
	agent, path, err := s.externalAgent(ctx, engine)
	if err != nil {
		return nil, nil
	}
	name, key := engine+"\x00"+model, extModelKey(path, agent)
	if known, _, ok := s.knownModels(name, key); ok {
		return known, nil
	}
	ctx, cancel := context.WithTimeout(ctx, acpCatalogWait)
	defer cancel()
	found := s.acpCatalog(ctx, engine, path, agent, engineACPArgs(agent), model)
	if ctx.Err() == nil {
		s.keepModels(name, key, found, false)
	}
	return found, nil
}

const acpCatalogWait = 15 * time.Second

// asksPerModel tells the agents whose list leaves out the levels.
func asksPerModel(engine string) bool {
	switch engine {
	case "codex", "grok", "pi", "claude":
		return false
	}
	return true
}

func engineACPArgs(a proto.ExternalAgent) []string {
	if a.ID == "opencode" {
		return acpCommand(a)
	}
	return agentArgs(a)
}

// grokModelState is what Grok tells of its models in the handshake.
type grokModelState struct {
	Current string `json:"currentModelId"`
	Models  []struct {
		ID   string `json:"modelId"`
		Name string `json:"name"`
		Meta struct {
			Effort  string `json:"reasoningEffort"` // what it has now
			Efforts []struct {
				Value   string `json:"value"`
				Default bool   `json:"default"`
			} `json:"reasoningEfforts"`
		} `json:"_meta"`
	} `json:"availableModels"`
}

func (g grokModelState) models() (out []proto.Model) {
	for _, m := range g.Models {
		if m.ID == "" {
			continue
		}
		item := proto.Model{ID: m.ID, Name: or(m.Name, m.ID), Default: m.ID == g.Current, Images: true}
		for _, e := range m.Meta.Efforts {
			if e.Value == "" || slices.Contains(item.Efforts, e.Value) {
				continue
			}
			item.Efforts = append(item.Efforts, e.Value)
			if e.Default {
				item.DefaultEffort = e.Value
			}
		}
		if slices.Contains(item.Efforts, m.Meta.Effort) {
			item.DefaultEffort = m.Meta.Effort
		}
		item.Reasoning = len(item.Efforts) > 0
		out = append(out, item)
	}
	return out
}

// grokModels asks Grok for its models without a session. A Grok too old to
// say prints a list of names.
func (s *Server) grokModels(ctx context.Context, path string, a proto.ExternalAgent) (models []proto.Model, signedOut bool) {
	_ = s.acpAsk(ctx, "grok", path, a, acpCommand(a), func(_ *acpRun, hello acpHello) error {
		models = hello.Meta.ModelState.models()
		// Signed out it still names one model, its placeholder.
		signedOut = len(models) == 1 && models[0].ID == "default" &&
			!slices.ContainsFunc(hello.AuthMethods, func(m acpAuth) bool { return m.ID == "cached_token" })
		return nil
	})
	if len(models) == 0 && ctx.Err() == nil {
		models = probeGrokModels(ctx, path, a)
	}
	return models, signedOut
}
