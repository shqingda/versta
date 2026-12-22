package ogma

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/shqingda/versta/proto"
)

// claudePermissionArgs maps the session's mode to Claude Code's own. Headless
// Claude Code cannot ask, so "ask" runs in its default mode, where tools that
// need approval are refused rather than run.
func claudePermissionArgs(mode, agent string) []string {
	if agent == proto.AgentPlan {
		return []string{"--permission-mode", "plan"}
	}
	switch mode {
	case "full":
		return []string{"--permission-mode", "bypassPermissions"}
	case "auto":
		return []string{"--permission-mode", "acceptEdits"}
	default:
		return []string{"--permission-mode", "default"}
	}
}

// claudeArgs are the official CLI's documented headless flags: one prompt read
// as stream-json from stdin, events written as stream-json. The user's own
// arguments (Settings › Agents) come first.
func claudeArgs(user []string, x claudeTurnInfo) []string {
	args := append([]string{}, user...)
	args = append(args, "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose")
	args = append(args, claudePermissionArgs(x.mode, x.agent)...)
	if m := strings.TrimSpace(x.model); m != "" {
		args = append(args, "--model", m)
	}
	if x.resume != "" {
		args = append(args, "--resume", x.resume)
	}
	return args
}

type claudeTurnInfo struct{ mode, agent, model, resume string }

// claudeInput is the one user message of the turn, with images as base64.
func claudeInput(text string, images []proto.Image) ([]byte, error) {
	type obj = map[string]any
	content := []obj{}
	if text != "" {
		content = append(content, obj{"type": "text", "text": text})
	}
	for _, im := range images {
		if im.IsImage() {
			content = append(content, obj{"type": "image", "source": obj{"type": "base64", "media_type": im.MediaType, "data": base64.StdEncoding.EncodeToString(im.Data)}})
		} else {
			content = append(content, obj{"type": "text", "text": formatFileAttachment(im)})
		}
	}
	line, err := json.Marshal(obj{"type": "user", "message": obj{"role": "user", "content": content}})
	return append(line, '\n'), err
}

// claude runs one turn of the official Claude Code CLI in headless mode. Versta
// starts the unmodified `claude` binary as a child process with the user's own
// sign-in; it never reads, copies or relays Claude credentials.
func (t *externalTurn) claude(ctx context.Context, text string, images []proto.Image) error {
	resumed := t.x.RemoteID != ""
	err := t.claudeRun(ctx, text, images)
	if resumed && t.accepted != nil && ctx.Err() == nil && lostSession(err) {
		if text, err = t.startOver(ctx, text); err == nil {
			err = t.claudeRun(ctx, text, images)
		}
	}
	return err
}

func (t *externalTurn) claudeRun(ctx context.Context, text string, images []proto.Image) (resultErr error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	const setup, idle = 60 * time.Second, 10 * time.Minute
	timer := time.AfterFunc(setup, func() { cancel(fmt.Errorf("Claude Code: no output: %w", context.DeadlineExceeded)) })
	defer func() {
		timer.Stop()
		if cause := context.Cause(ctx); cause != nil && resultErr == nil {
			resultErr = cause
		}
	}()
	switch t.x.Agent {
	case proto.AgentGoal:
		text = "[Goal mode: keep working step by step until all requirements are verified and complete.]\n\n" + text
	}
	input, err := claudeInput(text, images)
	if err != nil {
		return err
	}
	args := claudeArgs(t.agent.Args, claudeTurnInfo{mode: t.x.Mode, agent: t.x.Agent, model: t.x.Model, resume: t.x.RemoteID})
	cmd := exec.CommandContext(ctx, t.path, args...)
	cmd.Dir = t.x.Cwd
	cmd.Env = agentEnv(t.agent.Env)
	cmd.Stdin = strings.NewReader(string(input))
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr := &limitedWriter{n: 4096}
	cmd.Stderr = stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = out.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	plog := t.s.protocolLog(ctx, t.x.Engine)
	defer plog.Close()
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64*1024), proto.MaxLine)
	var result *claudeEvent
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		plog.Line([]byte(line))
		var ev claudeEvent
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		timer.Reset(idle)
		if ev.SessionID != "" && ev.SessionID != t.x.RemoteID {
			if err := t.s.opts.Store.SetRemoteID(ctx, t.x.ID, ev.SessionID); err == nil {
				t.x.RemoteID = ev.SessionID
			}
		}
		switch ev.Type {
		case "system":
			if ev.Subtype == "init" {
				t.acceptPrompt()
			}
		case "assistant":
			t.acceptPrompt()
			for _, c := range ev.Message.Content {
				if c.Type == "text" {
					t.gap = true // each text comes whole
					t.delta(c.Text)
				}
			}
		case "result":
			e := ev
			result = &e
		}
		if result != nil {
			break
		}
	}
	if result == nil {
		if err := sc.Err(); err != nil {
			return err
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("Claude Code: %s", msg)
		}
		return errors.New("Claude Code exited before finishing the turn")
	}
	failure := strings.TrimSpace(strings.Join(result.Errors, "\n"))
	if result.IsError && t.x.RemoteID != "" && lostSession(errors.New(failure)) {
		return fmt.Errorf("Claude Code: %s", failure) // nothing was sent
	}
	t.acceptPrompt()
	if result.IsError {
		msg := or(strings.TrimSpace(result.Result), failure)
		if msg == "" {
			msg = result.Subtype
		}
		return fmt.Errorf("Claude Code: %s", msg)
	}
	return nil
}

type claudeEvent struct {
	Type      string   `json:"type"`
	Subtype   string   `json:"subtype"`
	SessionID string   `json:"session_id"`
	IsError   bool     `json:"is_error"`
	Result    string   `json:"result"`
	Errors    []string `json:"errors"`
	Message   struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"message"`
}

// limitedWriter keeps the first n bytes, enough to report why a CLI failed;
// safe to read while the process is still writing.
type limitedWriter struct {
	mu sync.Mutex
	b  strings.Builder
	n  int
}

func (w *limitedWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if left := w.n - w.b.Len(); left > 0 {
		if len(p) > left {
			w.b.Write(p[:left])
		} else {
			w.b.Write(p)
		}
	}
	return len(p), nil
}
