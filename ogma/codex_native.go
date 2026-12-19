package ogma

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"syscall"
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

// killsGroup gives cmd, not started yet, a process group of its own, which
// its context's end and the returned function kill whole. Killing only the
// process would leave what it started running, and holding stdout open: a read
// of it would last until that exits too.
func killsGroup(cmd *exec.Cmd, stdout io.Closer) (kill func() error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	kill = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = stdout.Close()
		return err
	}
	cmd.Cancel = kill
	return kill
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
	kill := killsGroup(cmd, stdout)
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { _ = in.Close(); _ = kill(); _ = cmd.Wait() }()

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
	if err := ctx.Err(); err != nil {
		return err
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
		Data       []NativeThread `json:"data"`
		Threads    []NativeThread `json:"threads"`
		NextCursor string         `json:"nextCursor"`
	}
	if err := codexRPC(ctx, path, cwd, "thread/list", params, &resp); err != nil {
		return nil, "", err
	}
	list := resp.Data
	if len(list) == 0 && len(resp.Threads) > 0 {
		list = resp.Threads
	}
	for i := range list {
		list[i].Engine = "codex"
	}
	return list, resp.NextCursor, nil
}

func CodexReadThread(ctx context.Context, path, cwd, threadID string) (NativeThreadDetail, error) {
	var resp struct {
		Thread   NativeThread    `json:"thread"`
		Messages []NativeMessage `json:"messages"`
		Data     []struct {
			ID       string          `json:"id"`
			Messages []NativeMessage `json:"messages"`
			Items    []struct {
				Type string `json:"type"`
				Role string `json:"role"`
				Text string `json:"text"`
			} `json:"items"`
		} `json:"data"`
	}
	if err := codexRPC(ctx, path, cwd, "thread/turns/list", map[string]any{"threadId": threadID}, &resp); err != nil {
		return NativeThreadDetail{}, err
	}
	out := NativeThreadDetail{
		Thread:   resp.Thread,
		Messages: resp.Messages,
	}
	for _, turn := range resp.Data {
		out.Messages = append(out.Messages, turn.Messages...)
		for _, item := range turn.Items {
			if item.Text != "" {
				role := item.Role
				if role == "" {
					if strings.Contains(strings.ToLower(item.Type), "user") {
						role = "user"
					} else {
						role = "assistant"
					}
				}
				out.Messages = append(out.Messages, NativeMessage{Role: role, Text: item.Text})
			}
		}
	}
	out.Thread.Engine = "codex"
	if out.Thread.ID == "" {
		out.Thread.ID = threadID
	}
	return out, nil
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

// codexThreadOp runs one asynchronous thread operation against a fresh
// `codex app-server` and waits for it to really finish. Codex 0.177.4 schema
// (ogma/testdata/codex-0.177.4): thread/compact/start answers `{}` at once and
// reports completion with a `thread/compacted` notification; review/start
// answers `{reviewThreadId, turn}` and finishes with `turn/completed` for that
// turn, the review text arriving as an `exitedReviewMode` item. Killing the
// app-server on the bare acknowledgement would abort the work, so this keeps
// the process until the completion event, ctx's deadline, or a closed stream.
//
// A fresh app-server has no thread loaded: the thread is resumed first
// (thread/resume), or, with no threadID, a read-only ephemeral thread is
// started. Server-initiated requests are declined: an operation running here
// has no user to ask.
type codexOp struct {
	threadID string
	method   string
	params   func(thread string) map[string]any
	// result sees the method's response; done sees every later notification
	// and reports whether the operation has finished.
	result func(json.RawMessage) error
	done   func(method string, params json.RawMessage) (bool, error)
}

func codexThreadOp(ctx context.Context, path, cwd string, op codexOp) error {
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
	kill := killsGroup(cmd, stdout)
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { _ = in.Close(); _ = kill(); _ = cmd.Wait() }()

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
	acked := false
	for sc.Scan() {
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &msg) != nil {
			continue
		}
		if len(msg.ID) > 0 && msg.Method != "" {
			// A server request (approval, elicitation): nobody can answer it.
			_ = enc.Encode(map[string]any{"id": msg.ID, "error": map[string]any{"code": -32000, "message": "versta: declined, no interactive client for this operation"}})
			continue
		}
		if msg.Method != "" {
			if !acked {
				continue
			}
			finished, err := op.done(msg.Method, msg.Params)
			if err != nil || finished {
				return err
			}
			continue
		}
		if msg.Error != nil {
			return fmt.Errorf("codex %s: %s", op.method, msg.Error.Message)
		}
		switch string(msg.ID) {
		case "1":
			if err = send(0, "initialized", map[string]any{}); err != nil {
				return err
			}
			if op.threadID != "" {
				err = send(2, "thread/resume", map[string]any{"threadId": op.threadID, "cwd": cwd})
			} else {
				err = send(2, "thread/start", map[string]any{"cwd": cwd, "ephemeral": true, "approvalPolicy": "never", "sandbox": "read-only"})
			}
			if err != nil {
				return err
			}
		case "2":
			var r struct {
				Thread struct {
					ID string `json:"id"`
				} `json:"thread"`
			}
			_ = json.Unmarshal(msg.Result, &r)
			if r.Thread.ID == "" || op.threadID != "" && r.Thread.ID != op.threadID {
				return fmt.Errorf("codex %s: could not load thread %q", op.method, op.threadID)
			}
			if err = send(3, op.method, op.params(r.Thread.ID)); err != nil {
				return err
			}
		case "3":
			if op.result != nil {
				if err := op.result(msg.Result); err != nil {
					return err
				}
			}
			acked = true
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if acked {
		return fmt.Errorf("codex %s: app-server exited before the operation finished", op.method)
	}
	return fmt.Errorf("codex %s: closed without response", op.method)
}

// codexTurnEnd reads a turn/completed notification: its turn id and, for a
// turn that did not complete, the reason as an error.
func codexTurnEnd(params json.RawMessage) (string, error) {
	var n struct {
		Turn struct {
			ID     string `json:"id"`
			Status string `json:"status"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"turn"`
	}
	_ = json.Unmarshal(params, &n)
	switch {
	case n.Turn.Error != nil && n.Turn.Error.Message != "":
		return n.Turn.ID, errors.New(n.Turn.Error.Message)
	case n.Turn.Status == "failed" || n.Turn.Status == "interrupted":
		return n.Turn.ID, fmt.Errorf("turn %s", n.Turn.Status)
	}
	return n.Turn.ID, nil
}

// CodexCompactThread compacts a Codex thread and returns once Codex reports
// the compaction finished (thread/compacted), not when it merely started.
func CodexCompactThread(ctx context.Context, path, cwd, threadID string) error {
	if threadID == "" {
		return errors.New("codex compact: no thread")
	}
	return codexThreadOp(ctx, path, cwd, codexOp{
		threadID: threadID,
		method:   "thread/compact/start",
		params:   func(thread string) map[string]any { return map[string]any{"threadId": thread} },
		done: func(method string, params json.RawMessage) (bool, error) {
			switch method {
			case "thread/compacted":
				var n struct {
					ThreadID string `json:"threadId"`
				}
				_ = json.Unmarshal(params, &n)
				return n.ThreadID == "" || n.ThreadID == threadID, nil
			case "turn/completed":
				// The compaction turn ended without a thread/compacted: only
				// a failure is final; a clean end still counts as compacted.
				if _, err := codexTurnEnd(params); err != nil {
					return true, fmt.Errorf("codex compact: %w", err)
				}
				return true, nil
			}
			return false, nil
		},
	})
}

// CodexChildThreads derives child threads from thread/list (filtering by parentId)
// rather than calling a nonexistent thread/children/list RPC.
func CodexChildThreads(ctx context.Context, path, cwd, parentThreadID string) ([]NativeThread, error) {
	all, _, err := CodexListThreads(ctx, path, cwd, "")
	if err != nil {
		return nil, err
	}
	var children []NativeThread
	for _, th := range all {
		if th.ParentID == parentThreadID {
			th.Engine = "codex"
			children = append(children, th)
		}
	}
	return children, nil
}

func CodexControlChild(ctx context.Context, path, cwd, childID, action, text string) error {
	return CodexControlTurn(ctx, path, cwd, childID, "", action, text)
}

// CodexControlTurn steers or interrupts a Codex turn using the Codex 0.177+
// schema (input + expectedTurnId for steer; turnId for interrupt).
func CodexControlTurn(ctx context.Context, path, cwd, threadID, turnID, action, text string) error {
	switch action {
	case "steer":
		if strings.TrimSpace(text) == "" {
			return errors.New("empty steer text")
		}
		params := map[string]any{
			"threadId": threadID,
			"input":    []map[string]any{{"type": "text", "text": text}},
		}
		if turnID != "" {
			params["expectedTurnId"] = turnID
		}
		return codexRPC(ctx, path, cwd, "turn/steer", params, nil)
	case "stop":
		params := map[string]any{"threadId": threadID}
		if turnID != "" {
			params["turnId"] = turnID
		}
		return codexRPC(ctx, path, cwd, "turn/interrupt", params, nil)
	default:
		return fmt.Errorf("unsupported codex child action %q", action)
	}
}

// CodexReview starts a structured review via review/start using threadId and a
// structured target object matching Codex 0.177+ app-server schema.
func CodexReview(ctx context.Context, path, cwd, target, ref string) (string, error) {
	return CodexReviewThread(ctx, path, cwd, "", target, ref)
}

func CodexReviewThread(ctx context.Context, path, cwd, threadID, target, ref string) (string, error) {
	var structuredTarget map[string]any
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "", "uncommitted", "uncommittedchanges":
		structuredTarget = map[string]any{"type": "uncommittedChanges"}
	case "branch", "basebranch":
		if strings.TrimSpace(ref) == "" {
			return "", errors.New("codex review: base branch required")
		}
		structuredTarget = map[string]any{"type": "baseBranch", "branch": ref}
	case "commit":
		if strings.TrimSpace(ref) == "" {
			return "", errors.New("codex review: commit sha required")
		}
		structuredTarget = map[string]any{"type": "commit", "sha": ref}
	default:
		structuredTarget = map[string]any{"type": "custom", "instructions": strings.TrimSpace(target + " " + ref)}
	}
	var turnID, review string
	err := codexThreadOp(ctx, path, cwd, codexOp{
		threadID: threadID,
		method:   "review/start",
		params: func(thread string) map[string]any {
			return map[string]any{"threadId": thread, "target": structuredTarget, "delivery": "inline"}
		},
		result: func(raw json.RawMessage) error {
			var r struct {
				Turn struct {
					ID string `json:"id"`
				} `json:"turn"`
			}
			if err := json.Unmarshal(raw, &r); err != nil || r.Turn.ID == "" {
				return errors.New("codex review/start: response has no turn")
			}
			turnID = r.Turn.ID
			return nil
		},
		done: func(method string, params json.RawMessage) (bool, error) {
			switch method {
			case "item/completed":
				var n struct {
					TurnID string `json:"turnId"`
					Item   struct {
						Type   string `json:"type"`
						Review string `json:"review"`
					} `json:"item"`
				}
				_ = json.Unmarshal(params, &n)
				if n.Item.Type == "exitedReviewMode" && (n.TurnID == "" || n.TurnID == turnID) {
					review = n.Item.Review
				}
			case "turn/completed":
				id, err := codexTurnEnd(params)
				if id != turnID {
					return false, nil
				}
				if err != nil {
					return true, fmt.Errorf("codex review: %w", err)
				}
				return true, nil
			}
			return false, nil
		},
	})
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(review) == "" {
		return "", errors.New("codex review: finished without a review")
	}
	return review, nil
}

func CodexSetGoal(ctx context.Context, path, cwd, threadID, objective string, tokenBudget int) error {
	params := map[string]any{
		"threadId":  threadID,
		"objective": objective,
		// Codex 0.177.4: "Missing provenance does not supply user
		// authorization." The goal comes from the user's own action.
		"origin": "user",
	}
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

// codexRateLimits is Codex's RateLimitSnapshot, as account/rateLimits/read
// answers it and account/rateLimits/updated pushes it during turns.
type codexRateLimits struct {
	PlanType  string           `json:"planType"`
	Primary   *codexRateWindow `json:"primary"`
	Secondary *codexRateWindow `json:"secondary"`
}

type codexRateWindow struct {
	UsedPercent        float64 `json:"usedPercent"`
	WindowDurationMins int     `json:"windowDurationMins"`
	ResetsAt           int64   `json:"resetsAt"`
}

func codexLeft(used float64) int { return max(0, min(100, int(100-used+0.5))) }

// quota turns a snapshot into Versta's quota; ok is false when it carries no
// window to show.
func (rl *codexRateLimits) quota() (proto.AccountQuota, bool) {
	if rl == nil || rl.Primary == nil {
		return proto.AccountQuota{}, false
	}
	p := rl.Primary
	q := proto.AccountQuota{
		Plan:         titlePlan(rl.PlanType),
		RemainingPct: codexLeft(p.UsedPercent),
		Window:       formatMinutesWindow(p.WindowDurationMins),
		UpdatedAt:    time.Now(),
	}
	if p.ResetsAt > 0 {
		q.ResetAt = time.Unix(p.ResetsAt, 0)
	}
	if s := rl.Secondary; s != nil {
		win := formatMinutesWindow(s.WindowDurationMins)
		if win == "" {
			win = "7d"
		}
		q.Detail = fmt.Sprintf("%s: %d%%", win, codexLeft(s.UsedPercent))
	}
	return q, true
}

func codexAccountQuota(ctx context.Context, path, cwd string) (proto.AccountQuota, error) {
	var rl struct {
		RateLimits *codexRateLimits `json:"rateLimits"`
	}
	// One manual read, no second request on failure (VERSTA-FINAL §0.1: a
	// failed account query stops and says so; it does not try another route).
	// The caller's deadline covers starting the app-server and the read.
	err := codexRPC(ctx, path, cwd, "account/rateLimits/read", map[string]any{}, &rl)
	if err == nil {
		if q, ok := rl.RateLimits.quota(); ok {
			return q, nil
		}
		err = errors.New("codex: no rate limits reported")
	}
	return proto.AccountQuota{Status: "unavailable", RemainingPct: -1}, err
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
