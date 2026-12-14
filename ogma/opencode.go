package ogma

import (
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/proto"
)

var semverMajorRe = regexp.MustCompile(`\b(\d+)\.(\d+)\.(\d+)\b`)

// CheckOpenCodeV2 verifies that an OpenCode binary reports CLI version >= 2.0.0.
func CheckOpenCodeV2(ctx context.Context, path string) (version string, ok bool) {
	out, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	if err != nil {
		return "", false
	}
	raw := strings.TrimSpace(string(out))
	m := semverMajorRe.FindStringSubmatch(raw)
	if len(m) < 4 {
		return raw, false
	}
	return m[0], m[1] >= "2"
}

// opencode runs one turn against OpenCode v2's `opencode acp` interface.
func (t *externalTurn) opencode(ctx context.Context, text string, images []proto.Image) error {
	cmd := exec.CommandContext(ctx, t.path, "acp")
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
		return errors.New("OpenCode: expected ACP v2")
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
