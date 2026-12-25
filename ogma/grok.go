package ogma

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

const grokLabel = "Grok Build"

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
	args := append(acpCommand(t.agent), grokPermissionArgs(t.x.Mode)...)
	if m := strings.TrimSpace(t.x.Model); m != "" {
		args = append(args, "--model", m)
	}
	if e := strings.TrimSpace(t.x.Effort); e != "" {
		args = append(args, "--reasoning-effort", e)
	}
	return t.runACP(ctx, grokLabel, args, text, images)
}

var grokPctRe = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*%`)

// parseGrokUsageOutput reads `grok usage` (no session id): the plan's usage
// from Grok's background service, as rows such as "Weekly limit  42% used
// Resets December 20, 10:00". The words around the figure say whether it is
// used or left; without either it is taken as used, as Grok's /usage shows.
func parseGrokUsageOutput(out string) (proto.AccountQuota, bool) {
	q := proto.AccountQuota{RemainingPct: -1, UpdatedAt: time.Now()}
	var resets []string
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
		case strings.Contains(low, "managed by your team"):
			q.Detail = line
			found = true
		case strings.Contains(low, "weekly limit") || strings.Contains(low, "monthly limit") ||
			strings.Contains(low, "daily limit") || strings.Contains(low, "usage limit"):
			m := grokPctRe.FindStringSubmatch(line)
			if len(m) != 2 {
				break
			}
			pct, err := strconv.ParseFloat(m[1], 64)
			if err != nil {
				break
			}
			rem := 100 - pct
			if strings.Contains(low, "left") || strings.Contains(low, "remaining") {
				rem = pct
			}
			r := max(0, min(100, int(rem+0.5)))
			// The tightest limit is the one that stops work.
			if q.RemainingPct < 0 || r < q.RemainingPct {
				q.RemainingPct = r
				switch {
				case strings.Contains(low, "weekly"):
					q.Window = "7d"
				case strings.Contains(low, "monthly"):
					q.Window = "monthly"
				case strings.Contains(low, "daily"):
					q.Window = "24h"
				}
			}
			if i := strings.Index(low, "reset"); i >= 0 {
				resets = append(resets, strings.TrimSpace(line[i:]))
			}
			found = true
		case strings.HasPrefix(low, "next reset") || strings.HasPrefix(low, "reset"):
			resets = append(resets, line)
			found = true
		}
	}
	if len(resets) > 0 && q.Detail == "" {
		q.Detail = resets[0]
		q.ResetAt = grokResetTime(resets[0], q.UpdatedAt)
	}
	return q, found
}

var grokResetRe = regexp.MustCompile(`([A-Z][a-z]+ \d{1,2}, \d{1,2}:\d{2})\s*$`)

// grokResetTime reads "Next reset: December 26, 14:11", the user's own time
// without its year; zero for one that names no hour.
func grokResetTime(text string, now time.Time) time.Time {
	m := grokResetRe.FindStringSubmatch(text)
	if m == nil {
		return time.Time{}
	}
	now = now.Local()
	at, err := time.ParseInLocation("2006 January 2, 15:04", fmt.Sprintf("%d %s", now.Year(), m[1]), now.Location())
	if err != nil {
		return time.Time{}
	}
	if at.Before(now.AddDate(0, -6, 0)) {
		at = at.AddDate(1, 0, 0) // read in December for January
	}
	return at
}

// grokAccountQuota is one `grok usage`. Grok has no other way to read the
// plan's usage: no ACP method reports it, so a failure is reported as such
// rather than tried again another way (VERSTA-FINAL §0.1).
func grokAccountQuota(ctx context.Context, path, cwd string) (proto.AccountQuota, error) {
	cmd := exec.CommandContext(ctx, path, "usage")
	if cwd != "" {
		cmd.Dir = cwd
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if q, ok := parseGrokUsageOutput(string(out)); ok {
		return q, nil
	}
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		msg, _, _ = strings.Cut(msg, "\n")
		return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}, fmt.Errorf("grok usage: %s", msg)
	}
	if err == nil {
		err = fmt.Errorf("grok usage: unrecognised output")
	}
	return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}, err
}

// FormatGrokGoal formats a native Grok /goal prompt with optional token budget.
func FormatGrokGoal(goal string, tokenBudget int) string {
	if tokenBudget > 0 {
		return fmt.Sprintf("/goal [budget:%d tokens] %s", tokenBudget, goal)
	}
	return "/goal " + goal
}
