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

// codexThreadOp runs one asynchronous thread operation against a fresh
// `codex app-server` and waits for it to really finish. Codex 0.177.4 schema
// (ogma/testdata/codex-0.177.4): thread/compact/start answers `{}` at once and
// reports completion with a `thread/compacted` notification. Killing
// the app-server on the bare acknowledgement would abort the work, so this
// keeps the process until the completion event, ctx's deadline, or a closed
// stream.
//
// A fresh app-server has no thread loaded: the thread is resumed first
// (thread/resume). Server-initiated requests are declined: an operation running here
// has no user to ask.
type codexOp struct {
	threadID string
	method   string
	params   func(thread string) map[string]any
	// done sees every notification after the method's response and reports
	// whether the operation has finished.
	done func(method string, params json.RawMessage) (bool, error)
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
			if err = send(2, "thread/resume", map[string]any{"threadId": op.threadID, "cwd": cwd}); err != nil {
				return err
			}
		case "2":
			var r struct {
				Thread struct {
					ID string `json:"id"`
				} `json:"thread"`
			}
			_ = json.Unmarshal(msg.Result, &r)
			if r.Thread.ID == "" || r.Thread.ID != op.threadID {
				return fmt.Errorf("codex %s: could not load thread %q", op.method, op.threadID)
			}
			if err = send(3, op.method, op.params(r.Thread.ID)); err != nil {
				return err
			}
		case "3":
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
