package ogma

import (
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"sync"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/proto"
)

// errNotACPv2: the agent answered initialize with another version (v1); the
// turn is retried over the v1/v2 compatible runner before anything was sent.
var errNotACPv2 = errors.New("expected ACP v2")

// One executable speaking ACP v2 over stdio. Ignore history replayed on resume.
type externalACP struct {
	turn    *externalTurn
	mu      sync.Mutex
	id      acp.SessionID
	running bool
	idle    chan error
}

func (c *externalACP) SessionUpdate(_ context.Context, n *acp.UpdateSessionNotification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id == "" || n.SessionID != c.id {
		return nil
	}
	switch u := n.Update.Variant.(type) {
	case *acp.AgentMessageChunk:
		if text, ok := u.Content.Text(); ok {
			c.turn.delta(text)
		}
	case *acp.ToolCallUpdate:
		c.turn.gap = true
	case *acp.StateUpdate:
		switch st := u.Variant.(type) {
		case *acp.RunningStateUpdate:
			c.running = true
		case *acp.IdleStateUpdate:
			if !c.running && st.StopReason == nil {
				return nil
			}
			var err error
			if st.Error != nil {
				err = errors.New(st.Error.Message)
			}
			c.id = ""
			c.idle <- err
		}
	}
	return nil
}

func (c *externalACP) RequestPermission(ctx context.Context, p *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
	a := approvalFromPermission("", p, nil)
	a.Rule = nil
	kind := acp.PermissionOptionKindRejectOnce
	if c.turn.approve(ctx, a) {
		kind = acp.PermissionOptionKindAllowOnce
	}
	if id := findOption(p.Options, kind); id != "" {
		return acp.SelectedOutcome(id), nil
	}
	return acp.CancelledOutcome(), nil
}

func (t *externalTurn) acp(ctx context.Context, text string, images []proto.Image) error {
	cmd := exec.CommandContext(ctx, t.path, agentArgs(t.agent)...)
	cmd.Dir = t.x.Cwd
	cmd.Env = agentEnv(t.agent.Env)
	c := &externalACP{turn: t, idle: make(chan error, 1)}
	agent, err := acp.StartAgent(cmd, c)
	if err != nil {
		return err
	}
	defer agent.CloseTimeout(time.Second)
	info, err := agent.Initialize(ctx, &acp.InitializeRequest{ProtocolVersion: acp.CurrentProtocolVersion, Info: acp.Implementation{Name: "versta", Version: "1"}})
	if err != nil {
		return err
	}
	if info.ProtocolVersion != acp.CurrentProtocolVersion {
		return errNotACPv2
	}
	cwd := acp.AbsolutePath(t.x.Cwd)
	if t.x.RemoteID != "" {
		_, err = agent.ResumeSession(ctx, &acp.ResumeSessionRequest{SessionID: acp.SessionID(t.x.RemoteID), Cwd: cwd, MCPServers: []acp.MCPServer{}})
		if lostSession(err) {
			text, err = t.startOver(ctx, text)
		}
		if err != nil {
			return err
		}
	}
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
	}
	blocks := []acp.ContentBlock{}
	if text != "" {
		blocks = append(blocks, acp.TextBlock(text))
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
	t.acceptPrompt()
	select {
	case err := <-c.idle:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-agent.Done():
		return errors.New("ACP agent disconnected")
	}
}
