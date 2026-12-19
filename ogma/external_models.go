package ogma

import (
	"bufio"
	"context"
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

type extModelCache struct {
	models    []proto.Model
	fetchedAt time.Time
}

const extModelCacheTTL = 5 * time.Minute

// listExternalModels queries an enabled external CLI (codex, grok, pi, opencode)
// for its live available model list, caching results for 5 minutes.
func (s *Server) listExternalModels(ctx context.Context, engine string) ([]proto.Model, error) {
	if isProtectedCLI(engine, "") {
		// Protected subscription CLIs must never be auto-probed for models.
		return []proto.Model{}, nil
	}
	s.catalogMu.Lock()
	if c, ok := s.extModels[engine]; ok && time.Since(c.fetchedAt) < extModelCacheTTL {
		out := slices.Clone(c.models)
		s.catalogMu.Unlock()
		return out, nil
	}
	s.catalogMu.Unlock()

	path, err := s.externalPath(ctx, engine)
	if err != nil {
		return []proto.Model{}, nil
	}

	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	var models []proto.Model
	switch engine {
	case "codex":
		models = probeCodexModels(probeCtx, path)
	case "grok":
		models = probeGrokModels(probeCtx, path)
	case "opencode":
		models = probeOpenCodeModels(probeCtx, path)
	case "pi":
		models = probePiModels(probeCtx, path)
	}
	if models == nil {
		models = []proto.Model{}
	}

	s.catalogMu.Lock()
	if s.extModels == nil {
		s.extModels = make(map[string]extModelCache)
	}
	s.extModels[engine] = extModelCache{models: slices.Clone(models), fetchedAt: time.Now()}
	s.catalogMu.Unlock()
	return models, nil
}

// probeCodexModels queries `codex app-server` via JSON-RPC `model/list`.
func probeCodexModels(ctx context.Context, path string) []proto.Model {
	cmd := exec.CommandContext(ctx, path, "app-server")
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	kill := killsGroup(cmd, out)
	if err := cmd.Start(); err != nil {
		return nil
	}
	defer func() {
		_ = in.Close()
		_ = kill()
		_ = cmd.Wait()
	}()

	enc := json.NewEncoder(in)
	if err := enc.Encode(map[string]any{
		"id":     1,
		"method": "initialize",
		"params": map[string]any{"clientInfo": map[string]any{"name": "versta", "version": "1"}},
	}); err != nil {
		return nil
	}

	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64*1024), proto.MaxLine)
	for sc.Scan() {
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
		}
		if json.Unmarshal(sc.Bytes(), &msg) != nil {
			continue
		}
		switch string(msg.ID) {
		case "1":
			_ = enc.Encode(map[string]any{"method": "initialized", "params": map[string]any{}})
			_ = enc.Encode(map[string]any{"id": 2, "method": "model/list", "params": map[string]any{}})
		case "2":
			var res struct {
				Data []struct {
					ID                        string   `json:"id"`
					Model                     string   `json:"model"`
					DisplayName               string   `json:"displayName"`
					Hidden                    bool     `json:"hidden"`
					IsDefault                 bool     `json:"isDefault"`
					InputModalities           []string `json:"inputModalities"`
					SupportedReasoningEfforts []struct {
						ReasoningEffort string `json:"reasoningEffort"`
					} `json:"supportedReasoningEfforts"`
				} `json:"data"`
			}
			if json.Unmarshal(msg.Result, &res) != nil {
				return nil
			}
			models := make([]proto.Model, 0, len(res.Data))
			for _, item := range res.Data {
				if item.Hidden {
					continue
				}
				id := item.ID
				if id == "" {
					id = item.Model
				}
				if id == "" {
					continue
				}
				name := item.DisplayName
				if name == "" {
					name = id
				}
				models = append(models, proto.Model{
					ID:        id,
					Name:      name,
					Default:   item.IsDefault,
					Reasoning: len(item.SupportedReasoningEfforts) > 0,
					Images:    slices.Contains(item.InputModalities, "image"),
				})
			}
			return models
		}
	}
	return nil
}

// probeGrokModels parses `grok models` output.
func probeGrokModels(ctx context.Context, path string) []proto.Model {
	out, err := exec.CommandContext(ctx, path, "models").Output()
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
			ID:        id,
			Name:      id,
			Default:   isDefault,
			Reasoning: true,
			Images:    true,
		})
	}
	return models
}

// probeOpenCodeModels parses `opencode models` output (one provider/model per line).
func probeOpenCodeModels(ctx context.Context, path string) []proto.Model {
	out, err := exec.CommandContext(ctx, path, "models").Output()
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
			ID:        line,
			Name:      line,
			Reasoning: true,
			Images:    true,
		})
	}
	return models
}

// probePiModels parses `pi --list-models` output.
func probePiModels(ctx context.Context, path string) []proto.Model {
	out, err := exec.CommandContext(ctx, path, "--list-models").Output()
	if err != nil {
		return nil
	}
	var models []proto.Model
	seen := map[string]bool{}
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" ||
			strings.HasPrefix(line, "Warning:") ||
			strings.HasPrefix(line, "No models") ||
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
			ID:        id,
			Name:      id,
			Reasoning: true,
		})
	}
	return models
}
