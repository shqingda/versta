package ogma

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// isProtectedCLI reports whether id or path refers to a protected subscription
// CLI (Claude Code or Antigravity) that must never be auto-probed or executed
// without explicit user authorization.
func isProtectedCLI(id, path string) bool {
	check := func(s string) bool {
		base := strings.ToLower(strings.TrimSpace(filepath.Base(s)))
		switch base {
		case "claude", "claude-code", "agy", "antigravity":
			return true
		}
		return false
	}
	if check(id) {
		return true
	}
	if strings.HasPrefix(id, "acp:") && check(strings.TrimPrefix(id, "acp:")) {
		return true
	}
	return path != "" && check(path)
}

var errProtectedCLI = errors.New("protected external agent disabled")

func checkedCLI(id, path string) (string, error) {
	if isProtectedCLI(id, path) {
		return "", errProtectedCLI
	}
	bin, err := exec.LookPath(path)
	if err != nil {
		return "", err
	}
	target, err := filepath.EvalSymlinks(bin)
	if err != nil {
		return "", err
	}
	if isProtectedCLI(id, target) {
		return "", errProtectedCLI
	}
	return bin, nil
}

func (s *Server) externalPath(ctx context.Context, id string) (string, error) {
	if s.opts.OfflineDemo {
		return "", errOfflineDemo
	}
	set, err := s.host.Settings(ctx)
	if err != nil {
		return "", err
	}
	for _, a := range set.External {
		if a.ID == id && a.Enabled && isKnownExternal(id, a.Path) {
			path := a.Path
			if path == "" {
				path = defaultEngineBinary(id)
			}
			return checkedCLI(id, path)
		}
	}
	return "", fmt.Errorf("%s: external agent disabled", id)
}

func isKnownExternal(id, path string) bool {
	switch id {
	case "codex", "grok", "pi", "opencode":
		return true
	default:
		return strings.HasPrefix(id, "acp:") && id == "acp:"+path
	}
}

func defaultEngineBinary(id string) string {
	switch id {
	case "codex", "grok", "pi", "opencode":
		return id
	default:
		return ""
	}
}

// promptSession 接入会话，是选择接入方式的唯一入口。
// 三种方式共用桌面队列、审批和事件记录，其余各管各的：
//
//	内置 Ogma    一个常驻子进程服务所有会话，身份存 OgmaSession，支持插话、分叉、回退
//	Codex        每轮一个 app-server 进程，身份存 RemoteID（thread），见 codex.go
//	外部 ACP     每轮一个进程，身份存 RemoteID（session），见 external_acp.go
//
// External sessions share the desktop queue, never an Ogma session or account.
func (s *Server) promptSession(ctx context.Context, x store.Session) (*acp.AgentProcess, *liveSession, error) {
	if x.Engine == "" {
		return s.ensureLive(ctx, x)
	}
	if _, err := s.externalPath(ctx, x.Engine); err != nil {
		return nil, nil, err
	}
	lock := s.openLock(x.ID)
	lock.Lock()
	defer lock.Unlock()
	if ls := s.live(x.ID); ls != nil {
		return nil, ls, nil
	}
	q, err := s.pausedQueue(ctx, x.ID)
	if err != nil {
		return nil, nil, err
	}
	ls := &liveSession{engine: x.Engine, verstaID: x.ID, cwd: queueDir(x.Cwd), queue: q}
	s.mu.Lock()
	s.byVersta[x.ID] = ls
	s.mu.Unlock()
	return nil, ls, nil
}

// externalTurn 是外部智能体的一轮。accepted 在对方收下提问时回一次，随后置空；
// 之前失败算没发出去，之后失败才算这一轮出错。
type externalTurn struct {
	s        *Server
	x        store.Session
	path     string
	answer   strings.Builder
	accepted chan error
	seed     []byte
}

// Consume restored context only after the agent acknowledges the prompt,
// before releasing the caller or allowing another queued turn to begin.
func (t *externalTurn) acceptPrompt() {
	if t.accepted == nil {
		return
	}
	if len(t.seed) > 0 {
		_ = t.s.opts.Store.DeleteSetting(context.Background(), store.HistorySeedKey(t.x.ID))
	}
	t.accepted <- nil
	t.accepted = nil
}

func (s *Server) beginExternal(ctx context.Context, ls *liveSession, text string, images []proto.Image, seed []byte) error {
	x, err := s.host.Session(ctx, ls.verstaID)
	if err != nil {
		return err
	}
	path, err := s.externalPath(ctx, x.Engine)
	if err != nil {
		return err
	}
	turn, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	ls.stop = cancel
	s.mu.Unlock()
	accepted := make(chan error, 1)
	t := &externalTurn{s: s, x: x, path: path, accepted: accepted, seed: seed}
	go func() {
		defer cancel()
		var err error
		switch x.Engine {
		case "codex":
			err = t.codex(turn, text, images)
		case "grok":
			err = t.grok(turn, text, images)
		case "pi":
			err = t.pi(turn, text, images)
		case "opencode":
			err = t.opencode(turn, text, images)
		default:
			err = t.acp(turn, text, images)
		}
		s.mu.Lock()
		ls.stop = nil
		s.mu.Unlock()
		if t.accepted != nil {
			if err == nil {
				err = errors.New("agent exited before accepting prompt")
			}
			t.accepted <- err
			return
		}
		bg := context.Background()
		if t.answer.Len() > 0 {
			_ = s.host.Record(bg, x.ID, proto.EventMessage, proto.Text(proto.Assistant, t.answer.String()))
		}
		if cu := s.externalContextUsage(bg, x); cu.Used > 0 {
			_ = s.host.Record(bg, x.ID, proto.EventUsage, proto.Usage{
				Input:  cu.Used,
				Output: estimateTokens(t.answer.String()),
			})
		}
		end := proto.TurnEnd{Stopped: turn.Err() != nil}
		if err != nil && !end.Stopped {
			end.Error = err.Error()
		}
		_ = s.host.Record(bg, x.ID, proto.EventTurnEnd, end)
		if x.Title == "" && !end.Stopped {
			if cur, gerr := s.host.Session(bg, x.ID); gerr == nil && cur.Title == "" {
				_, _ = s.retitleExternalSession(bg, cur)
			}
		}
		s.mu.Lock()
		if end.Stopped || err != nil {
			ls.pauseQueueLocked()
		}
		ls.running = false
		s.mu.Unlock()
		s.drainNextQueued(ls, !end.Stopped && err == nil)
	}()
	return <-accepted
}

func (t *externalTurn) delta(text string) {
	if text == "" {
		return
	}
	t.answer.WriteString(text)
	t.s.host.Stream(t.x.ID, proto.EventTextDelta, proto.Delta{Text: text})
}

func (t *externalTurn) approve(ctx context.Context, a proto.Approval) bool {
	a.ID = host.NewID()
	s := t.s
	ch := make(chan bool, 1)
	s.mu.Lock()
	s.approvals[a.ID] = &pendingApproval{sessionID: t.x.ID, approval: a, external: ch}
	s.mu.Unlock()
	_ = s.host.Record(ctx, t.x.ID, proto.EventApprovalRequest, a)
	select {
	case yes := <-ch:
		return yes
	case <-ctx.Done():
		s.dropApprovals(func(p *pendingApproval) bool { return p.approval.ID == a.ID }, "cancelled")
		return false
	}
}
