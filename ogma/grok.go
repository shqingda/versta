package ogma

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os/exec"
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

// grok runs one turn against Grok Build's ACP v2 interface with dedicated
// permission flags, read-only plan enforcement, and _x.ai/* extension hooks.
func (t *externalTurn) grok(ctx context.Context, text string, images []proto.Image) error {
	args := append([]string{"acp"}, grokPermissionArgs(t.x.Mode)...)
	cmd := exec.CommandContext(ctx, t.path, args...)
	cmd.Dir = t.x.Cwd
	c := &externalACP{turn: t, idle: make(chan error, 1)}
	agent, err := acp.StartAgent(cmd, c)
	if err != nil {
		return err
	}
	defer agent.CloseTimeout(time.Second)

	info, err := agent.Initialize(ctx, &acp.InitializeRequest{
		ProtocolVersion: acp.CurrentProtocolVersion,
		Info:            acp.Implementation{Name: "versta", Version: "1"},
	})
	if err != nil {
		return err
	}
	if info.ProtocolVersion != acp.CurrentProtocolVersion {
		return errors.New("Grok Build: expected ACP v2")
	}

	cwd := acp.AbsolutePath(t.x.Cwd)
	id := acp.SessionID(t.x.RemoteID)
	if id == "" {
		sess, err := agent.NewSession(ctx, &acp.NewSessionRequest{Cwd: cwd, MCPServers: []acp.MCPServer{}})
		if err != nil {
			return err
		}
		id = sess.SessionID
		if err = t.s.opts.Store.SetRemoteID(ctx, t.x.ID, string(id)); err != nil {
			return err
		}
	} else if _, err = agent.ResumeSession(ctx, &acp.ResumeSessionRequest{SessionID: id, Cwd: cwd, MCPServers: []acp.MCPServer{}}); err != nil {
		return err
	}

	// Per native-capabilities.md, Grok plan mode does not rely on session/set_mode(plan);
	// enforce read-only instructions explicitly in the prompt.
	promptText := text
	if t.x.Agent == proto.AgentPlan {
		promptText = "[Read-only plan mode: do not edit files or run mutating commands; propose a clear plan only.]\n\n" + promptText
	}
	blocks := []acp.ContentBlock{}
	if promptText != "" {
		blocks = append(blocks, acp.TextBlock(promptText))
	}
	for _, im := range images {
		if im.IsImage() {
			blocks = append(blocks, acp.ImageBlock(base64.StdEncoding.EncodeToString(im.Data), acp.MediaType(im.MediaType)))
		} else {
			blocks = append(blocks, acp.TextBlock(formatFileAttachment(im)))
		}
	}
	c.mu.Lock()
	c.id = id
	c.mu.Unlock()
	if _, err = agent.Prompt(ctx, &acp.PromptRequest{SessionID: id, Prompt: blocks}); err != nil {
		return err
	}
	t.accepted <- nil
	t.accepted = nil
	select {
	case err := <-c.idle:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// GrokQuota queries Grok Build's native _x.ai/billing ACP extension.
func GrokQuota(ctx context.Context, path, cwd string) (NativeQuota, error) {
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

// FormatGrokGoal formats a native Grok /goal prompt with optional token budget.
func FormatGrokGoal(goal string, tokenBudget int) string {
	if tokenBudget > 0 {
		return fmt.Sprintf("/goal [budget:%d tokens] %s", tokenBudget, goal)
	}
	return "/goal " + goal
}
