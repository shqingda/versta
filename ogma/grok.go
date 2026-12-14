package ogma

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/proto"
)

func grokPermissionArgs(mode string) []string {
	switch mode {
	case "full":
		return []string{"--always-approve"}
	case "auto":
		return []string{"--permission-mode", "auto"}
	default:
		return []string{"--permission-mode", "default"}
	}
}

// grok runs one turn against Grok Build's ACP interface (supporting both ACP v1
// and ACP v2) with dedicated permission flags, optional --model, plan/goal
// modes, and _x.ai/* extension hooks.
func (t *externalTurn) grok(ctx context.Context, text string, images []proto.Image) error {
	args := append([]string{"acp"}, grokPermissionArgs(t.x.Mode)...)
	if m := strings.TrimSpace(t.x.Model); m != "" {
		args = append(args, "--model", m)
	}
	if e := strings.TrimSpace(t.x.Effort); e != "" {
		args = append(args, "--reasoning-effort", e)
	}
	return t.runACPCompat(ctx, "Grok Build", args, text, images)
}

var grokPctRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*%`)

func parseGrokUsageOutput(out string) (proto.AccountQuota, bool) {
	q := proto.AccountQuota{RemainingPct: -1, UpdatedAt: time.Now()}
	var resetLine string
	found := false
	for _, raw := range strings.Split(out, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		low := strings.ToLower(line)
		switch {
		case strings.HasPrefix(low, "plan:"):
			q.Plan = strings.TrimSpace(line[len("plan:"):])
			found = true
		case strings.Contains(low, "weekly limit:") || strings.Contains(low, "daily limit:") || strings.Contains(low, "usage limit:"):
			if m := grokPctRe.FindStringSubmatch(line); len(m) == 2 {
				if used, err := strconv.ParseFloat(m[1], 64); err == nil {
					rem := int(100 - used + 0.5)
					if rem < 0 {
						rem = 0
					} else if rem > 100 {
						rem = 100
					}
					q.RemainingPct = rem
					if strings.Contains(low, "weekly") {
						q.Window = "7d"
					} else if strings.Contains(low, "daily") {
						q.Window = "24h"
					}
					found = true
				}
			}
		case strings.HasPrefix(low, "next reset:") || strings.HasPrefix(low, "resets"):
			resetLine = line
			found = true
		}
	}
	if resetLine != "" {
		q.Detail = resetLine
	}
	return q, found
}

func grokAccountQuota(ctx context.Context, path, cwd string) (proto.AccountQuota, error) {
	cmd := exec.CommandContext(ctx, path, "usage")
	if cwd != "" {
		cmd.Dir = cwd
	}
	if out, err := cmd.Output(); err == nil {
		if q, ok := parseGrokUsageOutput(string(out)); ok {
			return q, nil
		}
	}
	// Fallback to ACP _x.ai/billing extension.
	nq, err := grokACPQuota(ctx, path, cwd)
	if err != nil {
		return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}, err
	}
	return proto.AccountQuota{
		Plan:         nq.Summary,
		RemainingPct: nq.RemainingPct,
		Detail:       nq.Detail,
		UpdatedAt:    time.Now(),
	}, nil
}

func grokACPQuota(ctx context.Context, path, cwd string) (NativeQuota, error) {
	cmd := exec.CommandContext(ctx, path, "acp")
	if cwd != "" {
		cmd.Dir = cwd
	}
	c := &externalACP{idle: make(chan error, 1)}
	agent, err := acp.StartAgent(cmd, c)
	if err != nil {
		return NativeQuota{Engine: "grok", RemainingPct: -1}, err
	}
	defer agent.CloseTimeout(time.Second)
	if _, err := agent.Initialize(ctx, &acp.InitializeRequest{
		ProtocolVersion: acp.CurrentProtocolVersion,
		Info:            acp.Implementation{Name: "versta", Version: "1"},
	}); err != nil {
		return NativeQuota{Engine: "grok", RemainingPct: -1}, err
	}
	var resp struct {
		Summary      string `json:"summary"`
		RemainingPct int    `json:"remainingPct"`
		Detail       string `json:"detail"`
	}
	resp.RemainingPct = -1
	if err := agent.CallExtension(ctx, "_x.ai/billing", map[string]any{}, &resp); err != nil {
		return NativeQuota{Engine: "grok", RemainingPct: -1}, err
	}
	return NativeQuota{Engine: "grok", Summary: resp.Summary, RemainingPct: resp.RemainingPct, Detail: resp.Detail}, nil
}

// GrokQuota queries Grok Build's usage via `grok usage` or ACP _x.ai/billing.
func GrokQuota(ctx context.Context, path, cwd string) (NativeQuota, error) {
	q, err := grokAccountQuota(ctx, path, cwd)
	if err != nil {
		return NativeQuota{Engine: "grok", RemainingPct: -1}, err
	}
	summary := q.Plan
	if q.RemainingPct >= 0 {
		if summary != "" {
			summary += " · "
		}
		summary += fmt.Sprintf("%d%%", q.RemainingPct)
	}
	return NativeQuota{Engine: "grok", Summary: summary, RemainingPct: q.RemainingPct, Detail: q.Detail}, nil
}

// FormatGrokGoal formats a native Grok /goal prompt with optional token budget.
func FormatGrokGoal(goal string, tokenBudget int) string {
	if tokenBudget > 0 {
		return fmt.Sprintf("/goal [budget:%d tokens] %s", tokenBudget, goal)
	}
	return "/goal " + goal
}
