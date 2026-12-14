package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/shqingda/versta/host/store"
)

// 执行 hooks 的命令。输入格式、环境变量和退出码的含义沿用 Claude Code 的约定，
// 已有的脚本能直接用。命令以用户的权限运行，不进沙箱。

const (
	hookTimeout  = 30 * time.Second
	maxHookReply = 16 << 10 // 给模型看的输出最多这么长
)

// hookInput 从标准输入交给命令。
type hookInput struct {
	SessionID     string          `json:"session_id"`
	Cwd           string          `json:"cwd"`
	HookEventName string          `json:"hook_event_name"`
	ToolName      string          `json:"tool_name,omitempty"`
	ToolInput     json.RawMessage `json:"tool_input,omitempty"`
	ToolResponse  string          `json:"tool_response,omitempty"`
}

// PreToolHooks 在工具执行前运行，返回阻止它的原因，空表示放行。
// 只有退出码 2 表示阻止，其他失败不影响工具。
func (h *Host) PreToolHooks(ctx context.Context, x store.Session, tool string, args json.RawMessage) string {
	in := hookInput{HookEventName: "PreToolUse", ToolName: tool, ToolInput: args}
	for _, command := range h.hooksFor(x.Cwd, in) {
		code, stdout, stderr := runHook(ctx, x, command, in)
		if code != 2 {
			continue
		}
		if stderr != "" {
			return stderr
		}
		if stdout != "" {
			return stdout
		}
		return "blocked by hook"
	}
	return ""
}

// PostToolHooks 在工具成功后运行，返回要给模型看的话。
func (h *Host) PostToolHooks(ctx context.Context, x store.Session, tool string, args json.RawMessage, output string) string {
	in := hookInput{HookEventName: "PostToolUse", ToolName: tool, ToolInput: args, ToolResponse: output}
	var notes []string
	for _, command := range h.hooksFor(x.Cwd, in) {
		code, note, stderr := runHook(ctx, x, command, in)
		if code == 2 && stderr != "" {
			note = stderr
		}
		if note != "" {
			notes = append(notes, note)
		}
	}
	return strings.Join(notes, "\n")
}

// StopHooks 在一轮正常结束后运行。
func (h *Host) StopHooks(ctx context.Context, x store.Session) {
	in := hookInput{HookEventName: "Stop"}
	for _, command := range h.hooksFor(x.Cwd, in) {
		runHook(ctx, x, command, in)
	}
}

func (h *Host) hooksFor(cwd string, in hookInput) []string {
	var commands []string
	for _, e := range h.HookCommands(cwd, in.HookEventName) {
		if in.ToolName == "" || hookMatches(e.Matcher, in.ToolName) {
			commands = append(commands, e.Command)
		}
	}
	return commands
}

// hookMatches 要求整个工具名匹配。写错的正则当作普通名字比较。
func hookMatches(matcher, tool string) bool {
	matcher = strings.TrimSpace(matcher)
	if matcher == "" || matcher == "*" {
		return true
	}
	re, err := regexp.Compile("^(?:" + matcher + ")$")
	if err != nil {
		return matcher == tool
	}
	return re.MatchString(tool)
}

func runHook(ctx context.Context, x store.Session, command string, in hookInput) (code int, stdout, stderr string) {
	ctx, cancel := context.WithTimeout(ctx, hookTimeout)
	defer cancel()
	in.SessionID, in.Cwd = x.ID, x.Cwd
	b, _ := json.Marshal(in)
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Dir = x.Cwd
	cmd.Env = append(os.Environ(), "VERSTA_SESSION_ID="+x.ID, "CLAUDE_PROJECT_DIR="+x.Cwd)
	cmd.Stdin = bytes.NewReader(b)
	// 命令留下的后台进程可能一直占着输出，不等它们。
	cmd.WaitDelay = time.Second
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		code = 1
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		}
	}
	return code, hookReply(out.Bytes()), hookReply(errOut.Bytes())
}

func hookReply(b []byte) string {
	return strings.TrimSpace(strings.ToValidUTF8(string(b[:min(len(b), maxHookReply)]), ""))
}
