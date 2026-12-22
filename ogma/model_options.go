package ogma

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/proto"
)

// ACP reports thought_level only for the selected model and account.
// Never change the user's live session to inspect a different selection.
func (s *Server) modelOptions(ctx context.Context, q proto.ModelsQuery) ([]proto.Model, error) {
	if engine, ok := strings.CutPrefix(q.Account, "engine:"); ok && !s.opts.OfflineDemo {
		return s.engineModelOptions(ctx, engine, q.Model)
	}
	provider, account := splitAccount(q.Account)
	if provider == "" || strings.HasPrefix(provider, "engine:") || s.opts.OfflineDemo {
		return nil, nil
	}
	if account == "" {
		account = "default"
	}
	model := formatModelID(provider, q.Model)
	var opts []acp.SessionConfigOption
	s.mu.Lock()
	if ls := s.byVersta[q.SessionID]; ls != nil && !ls.stale {
		opts = ls.state.ConfigOptions
	}
	s.mu.Unlock()
	matches := func() bool {
		current, _, _ := choices(opts, "model")
		label, _, ok := choices(opts, "account")
		return current == model && (label == account || (!ok && account == "default"))
	}
	if !matches() {
		ag, err := s.ensureAgent(ctx)
		if err != nil {
			return nil, err
		}
		id, initial, err := s.newOgma(ctx, ag, s.startDir())
		if err != nil {
			return nil, err
		}
		defer s.drop(ag, id)
		opts = initial
		for _, choice := range []struct {
			key   acp.SessionConfigID
			value string
		}{{"model", model}, {"account", account}} {
			cur, values, ok := choices(opts, choice.key)
			if !ok || cur == choice.value {
				continue
			}
			if !slices.Contains(values, choice.value) {
				return nil, nil
			}
			result, err := ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(id, choice.key, acp.SessionConfigValueID(choice.value)))
			if err != nil {
				return nil, err
			}
			opts = result.ConfigOptions
		}
		if !matches() {
			return nil, nil
		}
	}
	_, levels, _ := choices(opts, "thought_level")
	m := proto.Model{ID: model, Efforts: levels, Reasoning: len(levels) > 0}
	if slices.Contains(levels, "auto") {
		m.DefaultEffort = "auto"
	}
	return []proto.Model{m}, nil
}

// piLevels are Pi's own, from least to most.
var piLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh", "max"}

type piModel struct {
	ID, Provider, Name string
	Reasoning          bool
	Input              []string
	ThinkingLevelMap   map[string]*string
}

// levels follow Pi's getSupportedThinkingLevels: the map only names what
// differs. null takes a level away, and the two highest must be named.
func (m piModel) levels() []string {
	if !m.Reasoning {
		return nil
	}
	var out []string
	for _, level := range piLevels {
		to, named := m.ThinkingLevelMap[level]
		if named && to == nil || !named && (level == "xhigh" || level == "max") {
			continue
		}
		out = append(out, level)
	}
	return out
}

// piClamp is the level Pi uses for want on a model with these levels: the
// next one up, else the next one down.
func piClamp(levels []string, want string) string {
	i := slices.Index(piLevels, want)
	if i < 0 || len(levels) == 0 {
		return ""
	}
	for _, l := range slices.Concat(piLevels[i:], reversed(piLevels[:i])) {
		if slices.Contains(levels, l) {
			return l
		}
	}
	return ""
}

func reversed(s []string) []string {
	s = slices.Clone(s)
	slices.Reverse(s)
	return s
}

// piModelOptions asks Pi itself: its list of models says whether they think,
// but not how much. Only the model Pi would use now has a known level to
// start with; Pi keeps one per model in the user's settings.
func piModelOptions(ctx context.Context, path string, a proto.ExternalAgent) []proto.Model {
	args := append(slices.Clone(a.Args), "--mode", "rpc", "--no-session", "--no-extensions", "--no-skills", "--no-prompt-templates")
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = agentEnv(a.Env)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	kill := killsGroup(cmd, out)
	if cmd.Start() != nil {
		return nil
	}
	defer func() { _ = in.Close(); _ = kill(); _ = cmd.Wait() }()
	enc := json.NewEncoder(in)
	sc := bufio.NewScanner(out)
	sc.Buffer(nil, proto.MaxLine)
	var active piModel
	var effort string
	var list []piModel
	for _, method := range []string{"get_state", "get_available_models"} {
		if enc.Encode(map[string]string{"type": method, "id": method}) != nil {
			return nil
		}
		for sc.Scan() {
			var reply struct {
				ID      string
				Success bool
				Data    struct {
					Model         piModel
					ThinkingLevel string
					Models        []piModel
				}
			}
			if json.Unmarshal(sc.Bytes(), &reply) != nil || reply.ID != method {
				continue
			}
			if !reply.Success {
				return nil
			}
			if method == "get_state" {
				active, effort = reply.Data.Model, reply.Data.ThinkingLevel
			} else {
				list = reply.Data.Models
			}
			break
		}
	}
	prefs := piThinking(a.Env)
	var models []proto.Model
	for _, m := range list {
		if m.ID == "" || m.Provider == "" {
			continue
		}
		id, levels := m.Provider+"/"+m.ID, m.levels()
		item := proto.Model{ID: id, Name: or(m.Name, m.ID), Images: slices.Contains(m.Input, "image"),
			Default: m.ID == active.ID && m.Provider == active.Provider}
		if len(levels) > 1 {
			item.Reasoning, item.Efforts = true, levels
			item.DefaultEffort = piClamp(levels, prefs.level(id))
			if item.Default && slices.Contains(levels, effort) {
				item.DefaultEffort = effort
			}
		}
		models = append(models, item)
	}
	return models
}

// piPrefs is the part of Pi's settings that says how much a model thinks.
type piPrefs struct {
	Default string            `json:"defaultThinkingLevel"`
	Models  map[string]string `json:"modelThinkingLevels"`
}

func piThinking(env []string) (p piPrefs) {
	dir := envValue(env, "PI_CODING_AGENT_DIR")
	if dir == "" {
		home, _ := os.UserHomeDir()
		dir = filepath.Join(home, ".pi", "agent")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		_ = json.Unmarshal(b, &p)
	}
	return p
}

// level is what Pi starts the model with, before it fits it to the model.
func (p piPrefs) level(id string) string {
	return or(or(p.Models[id], p.Default), "medium") // Pi's DEFAULT_THINKING_LEVEL
}
