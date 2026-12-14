package ogma

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

// NativeThread is a session/thread reported by an external CLI's native history.
type NativeThread struct {
	Engine    string `json:"engine"`
	ID        string `json:"id"`
	Title     string `json:"title"`
	Cwd       string `json:"cwd,omitempty"`
	Model     string `json:"model,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
	State     string `json:"state,omitempty"`
	ParentID  string `json:"parentId,omitempty"`
}

// NativeMessage is one message read from an external CLI's native history.
type NativeMessage struct {
	Role string `json:"role"`
	Text string `json:"text"`
	At   int64  `json:"at,omitempty"`
}

// NativeThreadDetail is a full read-only snapshot of a native external thread.
type NativeThreadDetail struct {
	Thread   NativeThread    `json:"thread"`
	Messages []NativeMessage `json:"messages"`
}

// NativeQuota reports plan/billing usage for engines with native quota APIs.
type NativeQuota struct {
	Engine       string `json:"engine"`
	Summary      string `json:"summary"`
	RemainingPct int    `json:"remainingPct"` // -1 when unavailable
	Detail       string `json:"detail,omitempty"`
}

func codexPermissionPolicy(mode string, plan bool) (policy, sandbox string) {
	if plan {
		return "on-request", "read-only"
	}
	switch mode {
	case "full":
		return "never", "danger-full-access"
	default:
		return "on-request", "workspace-write"
	}
}

// codexRPC runs a single initialized JSON-RPC request against `codex app-server`
// and decodes the response into out.
func codexRPC(ctx context.Context, path, cwd, method string, params map[string]any, out any) error {
	cmd := exec.CommandContext(ctx, path, "app-server")
	if cwd != "" {
		cmd.Dir = cwd
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { _ = in.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	enc := json.NewEncoder(in)
	send := func(id int, m string, p map[string]any) error {
		req := map[string]any{"method": m, "params": p}
		if id != 0 {
			req["id"] = id
		}
		return enc.Encode(req)
	}
	if err = send(1, "initialize", map[string]any{"clientInfo": map[string]any{"name": "versta", "version": "1"}}); err != nil {
		return err
	}
	sc := bufio.NewScanner(stdout)
	sc.Buffer(nil, proto.MaxLine)
	for sc.Scan() {
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err = json.Unmarshal(sc.Bytes(), &msg); err != nil {
			continue
		}
		if msg.Error != nil {
			return errors.New(msg.Error.Message)
		}
		switch string(msg.ID) {
		case "1":
			if err = send(0, "initialized", map[string]any{}); err != nil {
				return err
			}
			if params == nil {
				params = map[string]any{}
			}
			if err = send(2, method, params); err != nil {
				return err
			}
		case "2":
			if out != nil && len(msg.Result) > 0 {
				return json.Unmarshal(msg.Result, out)
			}
			return nil
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return fmt.Errorf("codex %s: closed without response", method)
}

func CodexListThreads(ctx context.Context, path, cwd, cursor string) ([]NativeThread, string, error) {
	params := map[string]any{"cwd": cwd}
	if cursor != "" {
		params["cursor"] = cursor
	}
	var resp struct {
		Threads    []NativeThread `json:"threads"`
		NextCursor string         `json:"nextCursor"`
	}
	if err := codexRPC(ctx, path, cwd, "thread/list", params, &resp); err != nil {
		return nil, "", err
	}
	for i := range resp.Threads {
		resp.Threads[i].Engine = "codex"
	}
	return resp.Threads, resp.NextCursor, nil
}

func CodexReadThread(ctx context.Context, path, cwd, threadID string) (NativeThreadDetail, error) {
	var resp NativeThreadDetail
	if err := codexRPC(ctx, path, cwd, "thread/read", map[string]any{"threadId": threadID}, &resp); err != nil {
		return resp, err
	}
	resp.Thread.Engine = "codex"
	if resp.Thread.ID == "" {
		resp.Thread.ID = threadID
	}
	return resp, nil
}

func CodexForkThread(ctx context.Context, path, cwd, threadID string) (string, error) {
	var resp struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	if err := codexRPC(ctx, path, cwd, "thread/fork", map[string]any{"threadId": threadID}, &resp); err != nil {
		return "", err
	}
	if resp.Thread.ID == "" {
		return "", errors.New("codex thread/fork returned empty thread id")
	}
	return resp.Thread.ID, nil
}

func CodexCompactThread(ctx context.Context, path, cwd, threadID string) error {
	return codexRPC(ctx, path, cwd, "thread/compact", map[string]any{"threadId": threadID}, nil)
}

func CodexChildThreads(ctx context.Context, path, cwd, parentThreadID string) ([]NativeThread, error) {
	var resp struct {
		Threads []NativeThread `json:"threads"`
	}
	if err := codexRPC(ctx, path, cwd, "thread/children/list", map[string]any{"threadId": parentThreadID}, &resp); err != nil {
		return nil, err
	}
	for i := range resp.Threads {
		resp.Threads[i].Engine = "codex"
		if resp.Threads[i].ParentID == "" {
			resp.Threads[i].ParentID = parentThreadID
		}
	}
	return resp.Threads, nil
}

func CodexControlChild(ctx context.Context, path, cwd, childID, action, text string) error {
	switch action {
	case "steer":
		if strings.TrimSpace(text) == "" {
			return errors.New("empty steer text")
		}
		return codexRPC(ctx, path, cwd, "turn/steer", map[string]any{"threadId": childID, "text": text}, nil)
	case "stop":
		return codexRPC(ctx, path, cwd, "turn/interrupt", map[string]any{"threadId": childID}, nil)
	default:
		return fmt.Errorf("unsupported codex child action %q", action)
	}
}

func CodexReview(ctx context.Context, path, cwd, target, ref string) (string, error) {
	params := map[string]any{"cwd": cwd, "target": target}
	if ref != "" {
		params["ref"] = ref
	}
	var resp struct {
		ReviewID string `json:"reviewId"`
		Summary  string `json:"summary"`
	}
	if err := codexRPC(ctx, path, cwd, "review/start", params, &resp); err != nil {
		return "", err
	}
	if resp.Summary != "" {
		return resp.Summary, nil
	}
	return resp.ReviewID, nil
}

func CodexSetGoal(ctx context.Context, path, cwd, threadID, goal string, tokenBudget int) error {
	params := map[string]any{"threadId": threadID, "goal": goal}
	if tokenBudget > 0 {
		params["tokenBudget"] = tokenBudget
	}
	return codexRPC(ctx, path, cwd, "thread/goal/set", params, nil)
}

func formatMinutesWindow(mins int) string {
	if mins <= 0 {
		return ""
	}
	if mins%(24*60) == 0 {
		return fmt.Sprintf("%dd", mins/(24*60))
	}
	if mins%60 == 0 {
		return fmt.Sprintf("%dh", mins/60)
	}
	return fmt.Sprintf("%dm", mins)
}

func titlePlan(plan string) string {
	plan = strings.TrimSpace(plan)
	if plan == "" {
		return ""
	}
	return strings.ToUpper(plan[:1]) + strings.ToLower(plan[1:])
}

func codexAccountQuota(ctx context.Context, path, cwd string) (proto.AccountQuota, error) {
	var rl struct {
		RateLimits *struct {
			PlanType string `json:"planType"`
			Primary  *struct {
				UsedPercent        float64 `json:"usedPercent"`
				WindowDurationMins int     `json:"windowDurationMins"`
				ResetsAt           int64   `json:"resetsAt"`
			} `json:"primary"`
			Secondary *struct {
				UsedPercent        float64 `json:"usedPercent"`
				WindowDurationMins int     `json:"windowDurationMins"`
				ResetsAt           int64   `json:"resetsAt"`
			} `json:"secondary"`
		} `json:"rateLimits"`
	}
	rlCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := codexRPC(rlCtx, path, cwd, "account/rateLimits/read", map[string]any{}, &rl); err == nil && rl.RateLimits != nil && rl.RateLimits.Primary != nil {
		p := rl.RateLimits.Primary
		rem := int(100 - p.UsedPercent + 0.5)
		if rem < 0 {
			rem = 0
		} else if rem > 100 {
			rem = 100
		}
		q := proto.AccountQuota{
			Plan:         titlePlan(rl.RateLimits.PlanType),
			RemainingPct: rem,
			Window:       formatMinutesWindow(p.WindowDurationMins),
			UpdatedAt:    time.Now(),
		}
		if p.ResetsAt > 0 {
			q.ResetAt = time.Unix(p.ResetsAt, 0)
		}
		if s := rl.RateLimits.Secondary; s != nil {
			srem := int(100 - s.UsedPercent + 0.5)
			if srem < 0 {
				srem = 0
			} else if srem > 100 {
				srem = 100
			}
			win := formatMinutesWindow(s.WindowDurationMins)
			if win == "" {
				win = "7d"
			}
			q.Detail = fmt.Sprintf("%s: %d%%", win, srem)
		}
		return q, nil
	}
	// Fallback to legacy account/usage RPC for older/fixture servers.
	var resp struct {
		Summary      string `json:"summary"`
		RemainingPct int    `json:"remainingPct"`
		Detail       string `json:"detail"`
	}
	resp.RemainingPct = -1
	if err := codexRPC(ctx, path, cwd, "account/usage", map[string]any{}, &resp); err != nil {
		return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}, err
	}
	return proto.AccountQuota{
		RemainingPct: resp.RemainingPct,
		Detail:       resp.Detail,
		UpdatedAt:    time.Now(),
	}, nil
}

func CodexQuota(ctx context.Context, path, cwd string) (NativeQuota, error) {
	q, err := codexAccountQuota(ctx, path, cwd)
	if err != nil {
		return NativeQuota{Engine: "codex", RemainingPct: -1}, err
	}
	summary := q.Plan
	if q.RemainingPct >= 0 {
		if summary != "" {
			summary += " · "
		}
		summary += fmt.Sprintf("%d%%", q.RemainingPct)
	}
	return NativeQuota{Engine: "codex", Summary: summary, RemainingPct: q.RemainingPct, Detail: q.Detail}, nil
}
