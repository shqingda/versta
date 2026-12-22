package ogma

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"syscall"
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

	// timer ends the turn when the agent is silent for too long; it rests
	// while the user decides.
	timer  *time.Timer
	quiet  time.Duration
	asking int
}

const (
	acpSetupWait = 30 * time.Second
	acpIdleWait  = 5 * time.Minute
)

// heard is the agent having said something.
func (c *externalACP) heardLocked() {
	if c.asking == 0 {
		c.timer.Reset(c.quiet)
	}
}

func (c *externalACP) SessionUpdate(_ context.Context, n *acp.UpdateSessionNotification) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.id == "" || n.SessionID != c.id {
		return nil
	}
	c.heardLocked()
	switch u := n.Update.Variant.(type) {
	case *acp.AgentThoughtChunk:
		if text, ok := u.Content.Text(); ok {
			c.turn.think(text)
		}
	case *acp.AgentMessageChunk:
		if text, ok := u.Content.Text(); ok {
			c.turn.delta(text)
		}
	case *acp.ToolCallUpdate:
		if raw, err := json.Marshal(u); err == nil {
			c.turn.acpUpdate(raw)
		}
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
	kinds := []acp.PermissionOptionKind{acp.PermissionOptionKindAllowOnce, acp.PermissionOptionKindAllowAlways}
	if c.turn.x.Mode != "full" && !c.ask(ctx, p) {
		kinds = []acp.PermissionOptionKind{acp.PermissionOptionKindRejectOnce, acp.PermissionOptionKindRejectAlways}
	}
	if id := findOption(p.Options, kinds...); id != "" {
		return acp.SelectedOutcome(id), nil
	}
	return acp.CancelledOutcome(), nil
}

func (c *externalACP) ask(ctx context.Context, p *acp.RequestPermissionRequest) bool {
	a := approvalFromPermission("", p, nil)
	a.Rule = nil
	c.mu.Lock()
	if sub, ok := variantOf[*acp.ToolCallPermissionSubject](p.Subject); ok {
		if raw, err := json.Marshal(sub.ToolCall); err == nil {
			reason := a.Reason
			a = c.turn.acpApproval(raw)
			a.Reason = reason
		}
	}
	c.asking++
	c.timer.Stop()
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.asking--
		c.heardLocked()
		c.mu.Unlock()
	}()
	return c.turn.approve(ctx, a)
}

func variantOf[T any](s *acp.RequestPermissionSubject) (T, bool) {
	var none T
	if s == nil {
		return none, false
	}
	v, ok := s.Variant.(T)
	return v, ok
}

func (t *externalTurn) acp(ctx context.Context, text string, images []proto.Image) error {
	return t.acpTimed(ctx, text, images, acpSetupWait, acpIdleWait)
}

func (t *externalTurn) acpTimed(ctx context.Context, text string, images []proto.Image, setup, idle time.Duration) (failed error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	c := &externalACP{turn: t, idle: make(chan error, 1), quiet: setup}
	c.timer = t.silence(setup, func() {
		cancel(fmt.Errorf("%s: ACP response timeout: %w", or(t.agent.Name, t.x.Engine), context.DeadlineExceeded))
	})
	defer func() {
		c.timer.Stop()
		if cause := context.Cause(ctx); cause != nil {
			failed = cause
		}
	}()
	cmd := exec.CommandContext(ctx, t.path, agentArgs(t.agent)...)
	cmd.Dir = t.x.Cwd
	cmd.Env = agentEnv(t.agent.Env)
	// A stop takes along what the agent started: it may itself be a script
	// around the one that does the work.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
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
	c.id, c.quiet = id, idle
	c.heardLocked()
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
