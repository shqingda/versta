// Package rpc serves the protocol over a stream of JSON lines: stdio for
// verstad --rpc, a pipe in tests. The app talks the same commands and
// frames over an in-process channel.
package rpc

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"sync"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/kernel/session"
	"github.com/shqingda/versta/proto"
)

// Server answers commands for one kernel.
type Server struct {
	Sessions *session.Manager
	// Accounts and Models answer the commands that reach outside the
	// kernel: signed-in accounts and their models.
	Accounts func(ctx context.Context) ([]proto.Account, error)
	Models   func(ctx context.Context, account string) ([]proto.Model, error)
	// Login signs in, telling the user what to do through progress.
	Login func(ctx context.Context, q proto.Login, progress func(proto.LoginProgress)) (proto.Account, error)

	// Logout forgets an account's credential.
	Logout func(ctx context.Context, account string) error

	loginMu     sync.Mutex
	loginCancel context.CancelFunc

	instance string
	once     sync.Once
}

// Instance names this run of the kernel; it changes on restart, so a
// client knows to read snapshots again.
func (s *Server) Instance() string {
	s.once.Do(func() {
		b := make([]byte, 8)
		rand.Read(b)
		s.instance = hex.EncodeToString(b)
	})
	return s.instance
}

// Serve reads commands from r and writes frames to w until r ends or ctx
// does. Every event of every session goes to w.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	out := &writer{enc: json.NewEncoder(w)}
	out.send(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Instance: s.Instance(), Capabilities: proto.AllCapabilities()})
	unsub := s.Sessions.Subscribe(func(e proto.Event) {
		out.send(proto.Frame{Type: proto.FrameEvent, Event: &e})
	})
	defer unsub()

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), proto.MaxLine)
	var wg sync.WaitGroup
	defer wg.Wait()
	for sc.Scan() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var cmd proto.Command
		if err := json.Unmarshal(sc.Bytes(), &cmd); err != nil {
			out.send(proto.Frame{Type: proto.FrameResponse, Error: proto.Errorf("bad_request", "not a command: %v", err)})
			continue
		}
		// Commands run concurrently: a slow one must not hold up cancel.
		wg.Add(1)
		go func() {
			defer wg.Done()
			result, err := s.handle(ctx, cmd)
			f := proto.Frame{Type: proto.FrameResponse, ID: cmd.ID}
			if err != nil {
				var pe *proto.Error
				if !errors.As(err, &pe) {
					pe = proto.Errorf("internal", "%v", err)
				}
				f.Error = pe
			} else {
				if result == nil {
					result = struct{}{}
				}
				f.Result, _ = json.Marshal(result)
			}
			out.send(f)
		}()
	}
	return sc.Err()
}

type writer struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func (w *writer) send(f proto.Frame) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.enc.Encode(f)
}

func (s *Server) handle(ctx context.Context, cmd proto.Command) (any, error) {
	m := s.Sessions
	switch cmd.Method {
	case proto.MethodInitialize:
		return proto.Hello{Version: proto.Version, Instance: s.Instance()}, nil
	case proto.MethodSessionList:
		return m.List(ctx)
	case proto.MethodCancel:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) {
			m.Cancel(p.SessionID)
			return nil, nil
		})
	case proto.MethodAccounts:
		if s.Accounts == nil {
			return []proto.Account{}, nil
		}
		return s.Accounts(ctx)
	case proto.MethodModels:
		return host.Run(cmd, func(p proto.ModelsQuery) (any, error) {
			if s.Models == nil {
				return []proto.Model{}, nil
			}
			return s.Models(ctx, p.Account)
		})
	case proto.MethodLoginCancel:
		s.cancelLogin(nil)
		return struct{}{}, nil
	case proto.MethodLogout:
		return host.Run(cmd, func(p proto.AccountRef) (any, error) {
			if s.Logout == nil {
				return nil, proto.Errorf("bad_request", "sign-out is not available")
			}
			return struct{}{}, s.Logout(ctx, p.Account)
		})
	case proto.MethodSessionCreate:
		return host.Run(cmd, func(p proto.SessionCreate) (any, error) { return m.Create(ctx, p) })
	case proto.MethodSessionGet:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return m.Get(ctx, p.SessionID) })
	case proto.MethodSessionUpdate:
		return host.Run(cmd, func(p proto.SessionUpdate) (any, error) { return m.Update(ctx, p) })
	case proto.MethodSessionFork:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return m.Fork(ctx, p) })
	case proto.MethodSessionRetitle:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return m.Retitle(ctx, p.SessionID) })
	case proto.MethodSessionDelete:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return nil, m.Delete(ctx, p.SessionID) })
	case proto.MethodPrompt:
		return host.Run(cmd, func(p proto.Prompt) (any, error) { return m.Prompt(ctx, p, cmd.ID) })
	case proto.MethodSideAsk:
		return host.Run(cmd, func(p proto.SideAsk) (any, error) { return m.SideAsk(ctx, p) })
	case proto.MethodShell:
		return host.Run(cmd, func(p proto.ShellRun) (any, error) { return nil, m.Shell(ctx, p) })
	case proto.MethodRewind:
		return host.Run(cmd, func(p proto.Rewind) (any, error) { return m.Rewind(ctx, p) })
	case proto.MethodQueueEdit:
		return host.Run(cmd, func(p proto.QueueEdit) (any, error) { return nil, m.EditQueue(p) })
	case proto.MethodApprovalRespond:
		return host.Run(cmd, func(p proto.ApprovalAnswer) (any, error) { return nil, m.Answer(p) })
	case proto.MethodChangesList:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return m.ChangesList(ctx, p.SessionID) })
	case proto.MethodChangesDiff:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return m.ChangesDiff(ctx, p) })
	case proto.MethodChangesRevert:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return m.ChangesApply(ctx, p, false) })
	case proto.MethodChangesRedo:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return m.ChangesApply(ctx, p, true) })
	case proto.MethodChangesRevertHunk:
		return host.Run(cmd, func(p proto.HunkQuery) (any, error) { return m.ChangesRevertHunk(ctx, p) })
	case proto.MethodCommitMessage:
		return host.Run(cmd, func(p proto.CommitMessageQuery) (any, error) { return s.commitMessage(ctx, p) })
	case proto.MethodLogin:
		return host.Run(cmd, func(p proto.Login) (any, error) { return s.login(ctx, p) })
	}
	result, err := m.Handle(ctx, cmd)
	if errors.Is(err, host.ErrNotHere) {
		return nil, proto.Errorf("bad_request", "unknown method %q", cmd.Method)
	}
	return result, err
}

// commitMessage has the light model sum up what a folder has not committed.
func (s *Server) commitMessage(ctx context.Context, p proto.CommitMessageQuery) (any, error) {
	if !filepath.IsAbs(p.Cwd) {
		return nil, proto.Errorf("bad_request", "cwd must be absolute")
	}
	changes := host.Uncommitted(ctx, p.Cwd, 8000)
	if strings.TrimSpace(changes) == "" {
		return nil, proto.Errorf("bad_request", "nothing to commit")
	}
	msg, err := s.Sessions.CommitMessage(ctx, p.SessionID, changes)
	if err != nil {
		return nil, err
	}
	return proto.CommitMessage{Message: msg}, nil
}

// login runs one sign-in at a time: a new one ends the last.
func (s *Server) login(ctx context.Context, q proto.Login) (proto.Account, error) {
	if s.Login == nil {
		return proto.Account{}, proto.Errorf("bad_request", "sign-in is not available")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.cancelLogin(cancel)
	a, err := s.Login(ctx, q, func(p proto.LoginProgress) { s.Sessions.Broadcast(proto.EventLogin, p) })
	if ctx.Err() != nil {
		return a, proto.Errorf("cancelled", "sign-in cancelled")
	}
	return a, err
}

func (s *Server) cancelLogin(next context.CancelFunc) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginCancel != nil {
		s.loginCancel()
	}
	s.loginCancel = next
}
