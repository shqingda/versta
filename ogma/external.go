package ogma

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func (s *Server) externalPath(ctx context.Context, id string) (string, error) {
	set, err := s.host.Settings(ctx)
	if err != nil {
		return "", err
	}
	for _, a := range set.External {
		if a.ID == id && a.Enabled && (id == "codex" || id == "acp:"+a.Path) {
			path := a.Path
			if path == "" && id == "codex" {
				path = "codex"
			}
			return exec.LookPath(path)
		}
	}
	return "", fmt.Errorf("%s: external agent disabled", id)
}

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

type externalTurn struct {
	s        *Server
	x        store.Session
	path     string
	answer   strings.Builder
	accepted chan error
}

func (s *Server) beginExternal(ctx context.Context, ls *liveSession, text string, images []proto.Image) error {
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
	t := &externalTurn{s: s, x: x, path: path, accepted: accepted}
	go func() {
		defer cancel()
		var err error
		if x.Engine == "codex" {
			err = t.codex(turn, text, images)
		} else {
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
		end := proto.TurnEnd{Stopped: turn.Err() != nil}
		if err != nil && !end.Stopped {
			end.Error = err.Error()
		}
		_ = s.host.Record(bg, x.ID, proto.EventTurnEnd, end)
		s.mu.Lock()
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
