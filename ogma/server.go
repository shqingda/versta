package ogma

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// Options configures an Ogma-backed Versta kernel.
type Options struct {
	Store *store.Store
	// Host holds the model-independent state; created from Store when nil.
	Host *host.Host
	// Command is the executable and initial arguments that start Ogma
	// (e.g. ["bun", "/path/to/ogma.mjs"] or ["/path/to/ogma"]).
	// "--acp", "--home", and "--cwd" are appended automatically.
	Command []string
	// Home is Ogma's data directory (--home). Defaults to ~/.versta/ogma.
	Home string
	// Cwd is Ogma's initial working directory (--cwd). Defaults to user home.
	Cwd string
	// ExtraArgs are appended after "--acp --home ... --cwd ...".
	ExtraArgs []string
	// Stderr receives Ogma's stderr output; io.Discard when nil.
	Stderr io.Writer
	// Env optionally overrides the subprocess environment.
	Env []string
	// IdleTimeout, when positive, exits the Ogma subprocess after all sessions
	// have been idle for that long; the next prompt or automation wakes it up.
	IdleTimeout time.Duration
}

// Server answers Versta proto commands by driving an Ogma ACP v2 subprocess.
type Server struct {
	opts Options
	host *host.Host

	instance string
	instOnce sync.Once

	agentMu      sync.Mutex
	agent        *acp.AgentProcess
	agentPID     int
	agentInfo    *acp.InitializeResponse
	agentErr     error
	agentReady   chan struct{}
	closed       bool
	idleStopping bool
	lastActive   time.Time
	crashes      []time.Time

	mu          sync.Mutex
	byVersta    map[string]*liveSession
	byOgma      map[acp.SessionID]*liveSession
	childParent map[acp.SessionID]childLink
	approvals   map[string]*pendingApproval

	loginMu     sync.Mutex
	loginCancel context.CancelFunc
	loginKey    string
}

type childLink struct {
	parent *liveSession
	callID string
}

type liveSession struct {
	verstaID string
	ogmaID   acp.SessionID
	cwd      string
	mode     string
	state    *state.Session

	running       bool
	seenRun       bool
	textBuf       strings.Builder
	thinkBuf      strings.Builder
	startedTC     map[acp.ToolCallID]bool
	endedTC       map[acp.ToolCallID]bool
	usage         proto.Usage
	queue         []queuedPrompt
	settledSteers map[string]string
	pendingShell  []proto.Shell
}

type pendingApproval struct {
	sessionID  string
	approval   proto.Approval
	permOpts   []acp.PermissionOption
	permCh     chan *acp.RequestPermissionResponse
	elicitKeys []string
	elicitCh   chan *acp.CreateElicitationResponse
}

var (
	_ acp.Client                   = (*Server)(nil)
	_ acp.CreateElicitationHandler = (*Server)(nil)
	_ acp.ExtensionHandler         = (*Server)(nil)
)

// New constructs a Server. It does not spawn Ogma yet so the caller can show
// the window before starting the subprocess.
func New(opts Options) *Server {
	h := opts.Host
	if h == nil {
		h = &host.Host{Store: opts.Store}
	}
	s := &Server{
		opts:        opts,
		host:        h,
		byVersta:    map[string]*liveSession{},
		byOgma:      map[acp.SessionID]*liveSession{},
		childParent: map[acp.SessionID]childLink{},
		approvals:   map[string]*pendingApproval{},
	}
	h.Running = s.isRunning
	h.Runner = s
	return s
}

// Instance identifies this run of the kernel.
func (s *Server) Instance() string {
	s.instOnce.Do(func() {
		b := make([]byte, 8)
		rand.Read(b)
		s.instance = hex.EncodeToString(b)
	})
	return s.instance
}

// AgentPID returns the PID of the currently running Ogma subprocess, or 0.
func (s *Server) AgentPID() int {
	s.agentMu.Lock()
	defer s.agentMu.Unlock()
	return s.agentPID
}

// Close shuts down the Ogma subprocess if it was started.
func (s *Server) Close() error {
	s.agentMu.Lock()
	s.closed = true
	ag := s.agent
	s.agent = nil
	s.agentPID = 0
	s.agentMu.Unlock()

	s.cancelAllApprovals(false)
	if ag != nil {
		return ag.Close()
	}
	return nil
}

// Capabilities reports what this kernel currently supports.
func (s *Server) Capabilities() []proto.Capability {
	return proto.AllCapabilities()
}

// Serve implements view.Kernel: reads proto.Command JSON lines from r and
// writes proto.Frame JSON lines to w until r ends or ctx is cancelled.
func (s *Server) Serve(ctx context.Context, r io.Reader, w io.Writer) error {
	out := &frameWriter{enc: json.NewEncoder(w)}
	out.send(proto.Frame{
		Type:         proto.FrameReady,
		Version:      proto.Version,
		Instance:     s.Instance(),
		Capabilities: s.Capabilities(),
	})

	// Warm up Ogma in the background after FrameReady is sent so the window
	// never waits on subprocess startup.
	go func() {
		_, _ = s.ensureAgent(ctx)
	}()
	if s.opts.IdleTimeout > 0 {
		go s.idleLoop(ctx)
	}
	s.host.StartAutomations(ctx)
	defer s.host.WaitAutomations()

	unsub := s.host.Subscribe(func(e proto.Event) {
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

type frameWriter struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func (w *frameWriter) send(f proto.Frame) {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.enc.Encode(f)
}

func (s *Server) ensureAgent(ctx context.Context) (*acp.AgentProcess, error) {
	s.agentMu.Lock()
	if s.closed {
		s.agentMu.Unlock()
		return nil, errors.New("ogma: server closed")
	}
	if s.agent != nil {
		ag := s.agent
		s.agentMu.Unlock()
		return ag, nil
	}
	if s.agentReady != nil {
		ch := s.agentReady
		s.agentMu.Unlock()
		select {
		case <-ch:
			s.agentMu.Lock()
			ag, err := s.agent, s.agentErr
			s.agentMu.Unlock()
			return ag, err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	ch := make(chan struct{})
	s.agentReady = ch
	s.agentMu.Unlock()

	ag, pid, info, err := s.startAgent(ctx)

	s.agentMu.Lock()
	if err == nil && s.closed {
		s.agentMu.Unlock()
		_ = ag.Close()
		close(ch)
		return nil, errors.New("ogma: server closed")
	}
	if err == nil {
		s.agent = ag
		s.agentPID = pid
		s.agentInfo = info
		s.agentErr = nil
		s.idleStopping = false
		s.lastActive = time.Now()
	} else {
		s.agentErr = err
		s.agentReady = nil // allow retry on next call
	}
	s.agentMu.Unlock()
	close(ch)
	if err == nil {
		go s.watchCrash(ag)
	}
	return ag, err
}

func (s *Server) startAgent(ctx context.Context) (*acp.AgentProcess, int, *acp.InitializeResponse, error) {
	if len(s.opts.Command) == 0 {
		return nil, 0, nil, errors.New("ogma: Command is empty")
	}
	home := s.opts.Home
	if home == "" {
		uh, err := os.UserHomeDir()
		if err != nil {
			return nil, 0, nil, err
		}
		home = filepath.Join(uh, ".versta", "ogma")
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return nil, 0, nil, err
	}
	cwd := s.opts.Cwd
	if cwd == "" {
		cwd, _ = os.UserHomeDir()
		if cwd == "" {
			cwd = home
		}
	}
	args := append([]string{}, s.opts.Command[1:]...)
	args = append(args, "--acp", "--home", home, "--cwd", cwd)
	args = append(args, s.opts.ExtraArgs...)

	cmd := exec.Command(s.opts.Command[0], args...)
	if s.opts.Stderr != nil {
		cmd.Stderr = s.opts.Stderr
	} else {
		cmd.Stderr = io.Discard
	}
	if len(s.opts.Env) > 0 {
		cmd.Env = s.opts.Env
	}

	ag, err := acp.StartAgent(cmd, s)
	if err != nil {
		return nil, 0, nil, fmt.Errorf("ogma: start: %w", err)
	}
	pid := 0
	if cmd.Process != nil {
		pid = cmd.Process.Pid
	}
	initResp, err := ag.Initialize(ctx, &acp.InitializeRequest{
		ProtocolVersion: acp.CurrentProtocolVersion,
		Info:            acp.Implementation{Name: "versta", Version: "0.1.0"},
		Capabilities: &acp.ClientCapabilities{
			Elicitation: &acp.ElicitationCapabilities{
				Form: &acp.ElicitationFormCapabilities{},
			},
		},
	})
	if err != nil {
		_ = ag.Close()
		return nil, 0, nil, fmt.Errorf("ogma: initialize: %w", err)
	}
	if initResp.ProtocolVersion != acp.CurrentProtocolVersion {
		_ = ag.Close()
		return nil, 0, nil, fmt.Errorf("ogma: unsupported ACP version %d", initResp.ProtocolVersion)
	}
	return ag, pid, initResp, nil
}

// touchActivity resets the idle timer for P6 on-demand shutdown.
func (s *Server) touchActivity() {
	s.agentMu.Lock()
	s.lastActive = time.Now()
	s.agentMu.Unlock()
}

func (s *Server) idleLoop(ctx context.Context) {
	interval := s.opts.IdleTimeout / 2
	if interval < 50*time.Millisecond {
		interval = 50 * time.Millisecond
	}
	if interval > 30*time.Second {
		interval = 30 * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			s.maybeStopIdle()
		}
	}
}

func (s *Server) maybeStopIdle() {
	s.agentMu.Lock()
	ag := s.agent
	if ag == nil || s.closed || s.idleStopping || time.Since(s.lastActive) < s.opts.IdleTimeout {
		s.agentMu.Unlock()
		return
	}
	s.agentMu.Unlock()

	// Never stop while a login is active or any session is running / waiting.
	s.loginMu.Lock()
	loggingIn := s.loginCancel != nil
	s.loginMu.Unlock()
	if loggingIn {
		return
	}
	s.mu.Lock()
	busy := len(s.approvals) > 0
	if !busy {
		for _, ls := range s.byVersta {
			if ls.running || len(ls.queue) > 0 {
				busy = true
				break
			}
		}
	}
	if busy {
		s.mu.Unlock()
		return
	}

	s.agentMu.Lock()
	if s.agent != ag || s.closed || time.Since(s.lastActive) < s.opts.IdleTimeout {
		s.agentMu.Unlock()
		s.mu.Unlock()
		return
	}
	s.idleStopping = true
	s.agent = nil
	s.agentPID = 0
	s.agentReady = nil
	s.agentMu.Unlock()

	s.byVersta = map[string]*liveSession{}
	s.byOgma = map[acp.SessionID]*liveSession{}
	s.childParent = map[acp.SessionID]childLink{}
	s.mu.Unlock()

	_ = ag.Close()
}

// watchCrash detects unexpected Ogma subprocess exits, interrupts active turns
// and pending approvals, resets live mappings, and schedules a backoff restart.
func (s *Server) watchCrash(ag *acp.AgentProcess) {
	<-ag.Done()

	s.agentMu.Lock()
	if s.closed || s.idleStopping || s.agent != ag {
		s.agentMu.Unlock()
		return
	}
	s.agent = nil
	s.agentPID = 0
	s.agentReady = nil
	now := time.Now()
	cutoff := now.Add(-5 * time.Minute)
	kept := s.crashes[:0]
	for _, t := range s.crashes {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	kept = append(kept, now)
	s.crashes = kept
	crashCount := len(kept)
	s.agentMu.Unlock()

	s.cancelAllApprovals(true)

	s.mu.Lock()
	sessions := make([]*liveSession, 0, len(s.byVersta))
	for _, ls := range s.byVersta {
		sessions = append(sessions, ls)
	}
	s.byVersta = map[string]*liveSession{}
	s.byOgma = map[acp.SessionID]*liveSession{}
	s.childParent = map[acp.SessionID]childLink{}
	s.mu.Unlock()

	ctx := context.Background()
	for _, ls := range sessions {
		if len(ls.queue) > 0 {
			returned := s.queueSnapshotLocked(ls)
			ls.queue = nil
			s.emitQueue(ls.verstaID, nil, returned)
		}
		if ls.running {
			ls.running = false
			_ = s.host.Record(ctx, ls.verstaID, proto.EventTurnEnd, proto.TurnEnd{
				Error: "Ogma process exited unexpectedly",
			})
		}
	}

	// Stop auto-restarting after 5 crashes in 5 minutes; manual retry via next
	// prompt still works.
	if crashCount >= 5 {
		return
	}
	backoffs := []time.Duration{
		500 * time.Millisecond,
		1 * time.Second,
		2 * time.Second,
		4 * time.Second,
		8 * time.Second,
	}
	delay := backoffs[min(crashCount-1, len(backoffs)-1)]
	time.Sleep(delay)
	_, _ = s.ensureAgent(context.Background())
}

func (s *Server) handle(ctx context.Context, cmd proto.Command) (any, error) {
	s.touchActivity()
	switch cmd.Method {
	case proto.MethodInitialize:
		return proto.Hello{Version: proto.Version, Instance: s.Instance()}, nil
	case proto.MethodSessionList:
		return s.listSessions(ctx)
	case proto.MethodSessionGet:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.getSession(ctx, p.SessionID) })
	case proto.MethodSessionCreate:
		return host.Run(cmd, func(p proto.SessionCreate) (any, error) { return s.createSession(ctx, p) })
	case proto.MethodSessionUpdate:
		return host.Run(cmd, func(p proto.SessionUpdate) (any, error) { return s.updateSession(ctx, p) })
	case proto.MethodSessionDelete:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return nil, s.deleteSession(ctx, p.SessionID) })
	case proto.MethodSessionFork:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.forkSession(ctx, p.SessionID) })
	case proto.MethodSessionRetitle:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.retitleSession(ctx, p.SessionID) })
	case proto.MethodPrompt:
		return host.Run(cmd, func(p proto.Prompt) (any, error) { return s.prompt(ctx, p, cmd.ID) })
	case proto.MethodQueueEdit:
		return host.Run(cmd, func(p proto.QueueEdit) (any, error) { return nil, s.editQueue(ctx, p) })
	case proto.MethodSideAsk:
		return host.Run(cmd, func(p proto.SideAsk) (any, error) { return s.sideAsk(ctx, p) })
	case proto.MethodRewind:
		return host.Run(cmd, func(p proto.Rewind) (any, error) { return s.rewindSession(ctx, p) })
	case proto.MethodChangesList:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.changesList(ctx, p.SessionID) })
	case proto.MethodChangesDiff:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return s.changesDiff(ctx, p) })
	case proto.MethodChangesRevert:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return s.changesApply(ctx, p, false) })
	case proto.MethodChangesRedo:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return s.changesApply(ctx, p, true) })
	case proto.MethodCancel:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return nil, s.cancel(ctx, p.SessionID) })
	case proto.MethodApprovalRespond:
		return host.Run(cmd, func(p proto.ApprovalAnswer) (any, error) { return nil, s.answerApproval(ctx, p) })
	case proto.MethodAccounts:
		return s.listAccounts(ctx)
	case proto.MethodModels:
		return host.Run(cmd, func(p proto.ModelsQuery) (any, error) { return s.listModels(ctx, p.Account) })
	case proto.MethodLogin:
		return host.Run(cmd, func(p proto.Login) (any, error) { return s.login(ctx, p) })
	case proto.MethodLoginCancel:
		s.cancelLogin()
		return struct{}{}, nil
	case proto.MethodLogout:
		return host.Run(cmd, func(p proto.AccountRef) (any, error) { return struct{}{}, s.logout(ctx, p.Account) })
	case proto.MethodSetSettings:
		return host.Run(cmd, func(p proto.Settings) (any, error) { return s.setSettings(ctx, p) })
	case proto.MethodShell:
		return host.Run(cmd, func(p proto.ShellRun) (any, error) { return nil, s.runShell(ctx, p) })
	case proto.MethodCommitMessage:
		return host.Run(cmd, func(p proto.CommitMessageQuery) (any, error) { return s.commitMessage(ctx, p) })
	}
	result, err := s.host.Handle(ctx, cmd)
	if errors.Is(err, host.ErrNotHere) {
		return nil, proto.Errorf("bad_request", "unsupported method %q", cmd.Method)
	}
	if err == nil {
		switch cmd.Method {
		case proto.MethodSkillSave, proto.MethodSkillToggle, proto.MethodSkillRemove,
			proto.MethodHooksSave,
			proto.MethodPluginInstall, proto.MethodPluginToggle, proto.MethodPluginRemove:
			s.reloadResourcesAsync("")
		}
	}
	return result, err
}

func (s *Server) isRunning(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ls := s.byVersta[sessionID]
	return ls != nil && ls.running
}

func (s *Server) sessionState(sessionID string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.approvals {
		if p.sessionID == sessionID {
			return "wait"
		}
	}
	if ls := s.byVersta[sessionID]; ls != nil && ls.running {
		return "run"
	}
	return ""
}

func (s *Server) listSessions(ctx context.Context) ([]proto.Session, error) {
	xs, err := s.opts.Store.Sessions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]proto.Session, 0, len(xs))
	for _, x := range xs {
		ps := s.host.SessionProto(ctx, x)
		ps.State = s.sessionState(x.ID)
		out = append(out, ps)
	}
	return out, nil
}

func (s *Server) getSession(ctx context.Context, id string) (proto.Snapshot, error) {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return proto.Snapshot{}, err
	}
	rev, err := s.opts.Store.Revision(ctx, id)
	if err != nil {
		return proto.Snapshot{}, err
	}
	s.mu.Lock()
	running := false
	var queued []proto.Queued
	if ls := s.byVersta[id]; ls != nil {
		running = ls.running
		queued = s.queueSnapshotLocked(ls)
	}
	var pending []proto.Approval
	for _, p := range s.approvals {
		if p.sessionID == id {
			pending = append(pending, p.approval)
		}
	}
	s.mu.Unlock()
	return proto.Snapshot{
		Session:   s.host.SessionProto(ctx, x),
		Revision:  rev,
		Running:   running,
		Queued:    queued,
		Approvals: pending,
		Draft:     s.host.Draft(ctx, id),
	}, nil
}

func (s *Server) createSession(ctx context.Context, p proto.SessionCreate) (proto.Session, error) {
	if p.Cwd == "" {
		return proto.Session{}, proto.Errorf("bad_request", "cwd is required")
	}
	cwd, err := filepath.Abs(p.Cwd)
	if err != nil {
		return proto.Session{}, proto.Errorf("bad_request", "cwd: %v", err)
	}
	if set, err := s.host.Settings(ctx); err == nil {
		if p.Account == "" {
			p.Account = set.Account
		}
		if p.Model == "" {
			p.Model = set.Model
		}
		if p.Effort == "" {
			p.Effort = set.Effort
		}
		if p.Mode == "" {
			p.Mode = set.Mode
		}
	}
	mode := p.Mode
	if mode == "" {
		mode = "ask"
	}
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return proto.Session{}, err
	}
	resp, err := ag.NewSession(ctx, &acp.NewSessionRequest{
		Cwd:        acp.AbsolutePath(cwd),
		MCPServers: []acp.MCPServer{},
	})
	if err != nil {
		return proto.Session{}, fmt.Errorf("ogma: session/new: %w", err)
	}
	if mode != "ask" {
		_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(resp.SessionID, "mode", acp.SessionConfigValueID(mode)))
	}
	if m := formatModelID(p.Account, p.Model); m != "" {
		_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(resp.SessionID, "model", acp.SessionConfigValueID(m)))
	} else {
		// Pick the first configured account's model rather than Ogma's unconfigured default.
		if p.Account == "" {
			if accs, err := s.listAccounts(ctx); err == nil && len(accs) > 0 {
				p.Account = accs[0].ID
			}
		}
		provFilter, _, _ := strings.Cut(p.Account, "/")
		for _, opt := range resp.ConfigOptions {
			sel, ok := opt.Variant.(*acp.SessionConfigSelect)
			if !ok || sel.ConfigID != "model" {
				continue
			}
			var picked string
			if provFilter != "" {
				for _, o := range sel.Options.Options {
					if v := string(o.Value); strings.HasPrefix(v, provFilter+"/") || strings.HasPrefix(v, provFilter+"@") {
						picked = v
						break
					}
				}
				if picked == "" {
					for _, g := range sel.Options.Groups {
						for _, o := range g.Options {
							if v := string(o.Value); strings.HasPrefix(v, provFilter+"/") || strings.HasPrefix(v, provFilter+"@") {
								picked = v
								break
							}
						}
						if picked != "" {
							break
						}
					}
				}
			}
			if picked != "" {
				p.Model = picked
				_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(resp.SessionID, "model", acp.SessionConfigValueID(picked)))
			} else if p.Account == "" && sel.CurrentValue != "" {
				p.Model = string(sel.CurrentValue)
			}
			break
		}
	}
	if p.Effort != "" {
		_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(resp.SessionID, "thought_level", acp.SessionConfigValueID(p.Effort)))
	}
	if p.Title != "" {
		_, _ = ag.SetSessionTitle(ctx, &acp.SetSessionTitleRequest{SessionID: resp.SessionID, Title: p.Title})
	}

	id := host.NewID()
	x := store.Session{
		ID:          id,
		Title:       p.Title,
		Cwd:         cwd,
		Account:     p.Account,
		Model:       p.Model,
		Effort:      p.Effort,
		Mode:        mode,
		OgmaSession: string(resp.SessionID),
	}
	if err := s.opts.Store.CreateSession(ctx, x); err != nil {
		return proto.Session{}, err
	}
	s.registerLive(id, resp.SessionID, cwd, mode)
	ps := s.host.SessionProto(ctx, x)
	_ = s.host.Record(ctx, id, proto.EventSession, ps)
	return ps, nil
}

func (s *Server) registerLive(verstaID string, ogmaID acp.SessionID, cwd, mode string) *liveSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	ls := &liveSession{
		verstaID:      verstaID,
		ogmaID:        ogmaID,
		cwd:           cwd,
		mode:          mode,
		state:         state.New(ogmaID),
		startedTC:     map[acp.ToolCallID]bool{},
		endedTC:       map[acp.ToolCallID]bool{},
		settledSteers: map[string]string{},
	}
	s.byVersta[verstaID] = ls
	s.byOgma[ogmaID] = ls
	return ls
}

func (s *Server) ensureLive(ctx context.Context, x store.Session) (*acp.AgentProcess, *liveSession, error) {
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return nil, nil, err
	}
	s.mu.Lock()
	ls := s.byVersta[x.ID]
	s.mu.Unlock()
	if ls != nil {
		return ag, ls, nil
	}
	mode := x.Mode
	if mode == "" {
		mode = "ask"
	}
	if x.OgmaSession != "" {
		ogmaID := acp.SessionID(x.OgmaSession)
		_, err := ag.ResumeSession(ctx, &acp.ResumeSessionRequest{
			SessionID:  ogmaID,
			Cwd:        acp.AbsolutePath(x.Cwd),
			MCPServers: []acp.MCPServer{},
		})
		if err != nil {
			return nil, nil, fmt.Errorf("ogma: session/resume: %w", err)
		}
		if mode != "ask" {
			_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(ogmaID, "mode", acp.SessionConfigValueID(mode)))
		}
		ls = s.registerLive(x.ID, ogmaID, x.Cwd, mode)
		return ag, ls, nil
	}
	resp, err := ag.NewSession(ctx, &acp.NewSessionRequest{
		Cwd:        acp.AbsolutePath(x.Cwd),
		MCPServers: []acp.MCPServer{},
	})
	if err != nil {
		return nil, nil, fmt.Errorf("ogma: session/new: %w", err)
	}
	if mode != "ask" {
		_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(resp.SessionID, "mode", acp.SessionConfigValueID(mode)))
	}
	if err := s.opts.Store.SetOgmaSession(ctx, x.ID, string(resp.SessionID)); err != nil {
		return nil, nil, err
	}
	ls = s.registerLive(x.ID, resp.SessionID, x.Cwd, mode)
	return ag, ls, nil
}

func (s *Server) updateSession(ctx context.Context, p proto.SessionUpdate) (proto.Session, error) {
	x, err := s.host.Session(ctx, p.SessionID)
	if err != nil {
		return proto.Session{}, err
	}
	if p.Title != nil {
		x.Title = *p.Title
	}
	if p.Account != nil {
		x.Account = *p.Account
	}
	if p.Model != nil {
		x.Model = *p.Model
	}
	if p.Effort != nil {
		x.Effort = *p.Effort
	}
	if p.Mode != nil {
		x.Mode = *p.Mode
	}
	if p.Agent != nil {
		x.Agent = *p.Agent
	}
	if err := s.opts.Store.UpdateSession(ctx, x); err != nil {
		return proto.Session{}, err
	}
	s.mu.Lock()
	ls := s.byVersta[x.ID]
	if ls != nil && p.Mode != nil {
		ls.mode = *p.Mode
	}
	s.mu.Unlock()
	if ls != nil {
		if ag, err := s.ensureAgent(ctx); err == nil {
			if p.Mode != nil {
				_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(ls.ogmaID, "mode", acp.SessionConfigValueID(*p.Mode)))
			}
			if p.Model != nil || p.Account != nil {
				if m := formatModelID(x.Account, x.Model); m != "" {
					_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(ls.ogmaID, "model", acp.SessionConfigValueID(m)))
				}
			}
			if p.Effort != nil && *p.Effort != "" {
				_, _ = ag.SetSessionConfigOption(ctx, acp.SetConfigOptionValue(ls.ogmaID, "thought_level", acp.SessionConfigValueID(*p.Effort)))
			}
			if p.Title != nil {
				_, _ = ag.SetSessionTitle(ctx, &acp.SetSessionTitleRequest{SessionID: ls.ogmaID, Title: *p.Title})
			}
		}
	}
	ps := s.host.SessionProto(ctx, x)
	_ = s.host.Record(ctx, x.ID, proto.EventSession, ps)
	return ps, nil
}

func (s *Server) deleteSession(ctx context.Context, id string) error {
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	ls := s.byVersta[id]
	if ls != nil {
		delete(s.byVersta, id)
		delete(s.byOgma, ls.ogmaID)
	}
	s.mu.Unlock()
	if x.OgmaSession != "" {
		if ag, err := s.ensureAgent(ctx); err == nil {
			_, _ = ag.DeleteSession(ctx, &acp.DeleteSessionRequest{SessionID: acp.SessionID(x.OgmaSession)})
		}
	}
	return s.opts.Store.DeleteSession(ctx, id)
}

func (s *Server) cancel(ctx context.Context, sessionID string) error {
	s.mu.Lock()
	ls := s.byVersta[sessionID]
	s.mu.Unlock()
	if ls == nil {
		return nil
	}
	ag, err := s.ensureAgent(ctx)
	if err != nil {
		return err
	}
	return ag.CancelSession(ctx, &acp.CancelSessionNotification{SessionID: ls.ogmaID})
}

func (s *Server) answerApproval(ctx context.Context, ans proto.ApprovalAnswer) error {
	s.mu.Lock()
	p, ok := s.approvals[ans.ApprovalID]
	if ok {
		delete(s.approvals, ans.ApprovalID)
	}
	s.mu.Unlock()
	if !ok {
		return proto.Errorf("not_found", "no pending approval %s", ans.ApprovalID)
	}
	_ = s.host.Record(ctx, p.sessionID, proto.EventApprovalResolved, ans)
	if p.permCh != nil {
		p.permCh <- buildPermissionResponse(p.permOpts, ans)
	} else if p.elicitCh != nil {
		p.elicitCh <- buildElicitationResponse(p.elicitKeys, ans)
	}
	return nil
}

func (s *Server) cancelAllApprovals(recordResolved bool) {
	s.mu.Lock()
	pending := s.approvals
	s.approvals = map[string]*pendingApproval{}
	s.mu.Unlock()
	ctx := context.Background()
	for id, p := range pending {
		if recordResolved {
			_ = s.host.Record(ctx, p.sessionID, proto.EventApprovalResolved, proto.ApprovalAnswer{
				SessionID:  p.sessionID,
				ApprovalID: id,
				Allow:      false,
				Text:       "Ogma process exited",
			})
		}
		if p.permCh != nil {
			select {
			case p.permCh <- acp.CancelledOutcome():
			default:
			}
		} else if p.elicitCh != nil {
			select {
			case p.elicitCh <- &acp.CreateElicitationResponse{Action: acp.ElicitationActionCancel}:
			default:
			}
		}
	}
}

// --- acp.Client, acp.CreateElicitationHandler, acp.ExtensionHandler ---

func (s *Server) HandleExtension(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case "_ogma/session/steered":
		var ev struct {
			SessionID  string `json:"sessionId"`
			SteeringID string `json:"steeringId"`
			State      string `json:"state"`
		}
		if err := json.Unmarshal(params, &ev); err != nil {
			return nil, nil
		}
		s.mu.Lock()
		ls := s.byOgma[acp.SessionID(ev.SessionID)]
		if ls == nil {
			s.mu.Unlock()
			return nil, nil
		}
		removed, snap := s.popQueuedBySteeringIDLocked(ls, ev.SteeringID)
		verstaID := ls.verstaID
		if removed == nil {
			// Notification arrived before _ogma/session/steer response.
			ls.settledSteers[ev.SteeringID] = ev.State
			s.mu.Unlock()
			return nil, nil
		}
		s.mu.Unlock()
		s.finishSteer(ctx, verstaID, *removed, ev.State, snap)
		return nil, nil

	case "_ogma/session/fallback":
		var ev struct {
			SessionID string `json:"sessionId"`
			Model     string `json:"model"`
		}
		if err := json.Unmarshal(params, &ev); err != nil {
			return nil, nil
		}
		s.mu.Lock()
		ls := s.byOgma[acp.SessionID(ev.SessionID)]
		s.mu.Unlock()
		if ls != nil {
			_ = s.host.Record(ctx, ls.verstaID, proto.EventFallback, proto.Fallback{To: ev.Model})
		}
		return nil, nil

	case "_ogma/accounts/event":
		var ev struct {
			Event struct {
				Type            string `json:"type"`
				URL             string `json:"url"`
				Code            string `json:"code"`
				CodeURL         string `json:"codeUrl"`
				UserCode        string `json:"userCode"`
				VerificationURI string `json:"verificationUri"`
			} `json:"event"`
		}
		if json.Unmarshal(params, &ev) == nil {
			code := ev.Event.UserCode
			if code == "" {
				code = ev.Event.Code
			}
			codeURL := ev.Event.VerificationURI
			if codeURL == "" {
				codeURL = ev.Event.CodeURL
			}
			lp := proto.LoginProgress{URL: ev.Event.URL, Code: code, CodeURL: codeURL}
			if lp.URL != "" || lp.Code != "" || lp.CodeURL != "" {
				s.host.Broadcast(proto.EventLogin, lp)
			}
		}
		return nil, nil

	case "_ogma/accounts/prompt":
		s.loginMu.Lock()
		key := s.loginKey
		s.loginMu.Unlock()
		return map[string]string{"value": key}, nil
	}
	return nil, acp.NewMethodNotFound(method)
}

func (s *Server) SessionUpdate(ctx context.Context, n *acp.UpdateSessionNotification) error {
	s.touchActivity()
	s.mu.Lock()
	ls := s.byOgma[n.SessionID]
	if ls == nil {
		// Child subagent session update: forward tool calls as task.step on parent.
		if link, ok := s.childParent[n.SessionID]; ok {
			if tc, ok := n.Update.Variant.(*acp.ToolCallUpdate); ok {
				if name, ok := tc.Name.Get(); ok && name != "" {
					raw, _ := tc.RawInput.Get()
					normName, normArgs := normalizeTool(name, raw)
					parentID := link.parent.verstaID
					callID := link.callID
					s.mu.Unlock()
					s.host.Stream(parentID, proto.EventTaskStep, proto.TaskStep{
						CallID: callID,
						Call:   proto.ToolCall{ID: string(tc.ToolCallID), Name: normName, Args: normArgs},
					})
					return nil
				}
			}
		}
		s.mu.Unlock()
		return nil
	}
	_ = ls.state.Apply(n)
	verstaID := ls.verstaID

	switch u := n.Update.Variant.(type) {
	case *acp.SubagentUpdate:
		callID := ""
		for _, tc := range ls.state.ToolCalls {
			if tc.Name != nil && (*tc.Name == "subagent" || *tc.Name == "task") && tc.Status == acp.ToolCallStatusInProgress {
				callID = string(tc.ID)
				break
			}
		}
		s.childParent[u.SessionID] = childLink{parent: ls, callID: callID}
		s.mu.Unlock()
		return nil

	case *acp.AgentThoughtChunk:
		text, ok := u.Content.Text()
		if ok && text != "" {
			ls.thinkBuf.WriteString(text)
			s.mu.Unlock()
			s.host.Stream(verstaID, proto.EventThinkingDelta, proto.Delta{Text: text})
			return nil
		}
		s.mu.Unlock()
		return nil

	case *acp.AgentMessageChunk:
		text, ok := u.Content.Text()
		if ok && text != "" {
			ls.textBuf.WriteString(text)
			s.mu.Unlock()
			s.host.Stream(verstaID, proto.EventTextDelta, proto.Delta{Text: text})
			return nil
		}
		s.mu.Unlock()
		return nil

	case *acp.ToolCallUpdate:
		tc := ls.state.ToolCalls[u.ToolCallID]
		if tc == nil {
			s.mu.Unlock()
			return nil
		}
		name := ""
		if tc.Name != nil {
			name = *tc.Name
		}
		normName, normArgs := normalizeTool(name, tc.RawInput)
		call := proto.ToolCall{ID: string(tc.ID), Name: normName, Args: normArgs}

		startedNow := !ls.startedTC[tc.ID]
		var preMsg *proto.Message
		if startedNow {
			ls.startedTC[tc.ID] = true
			parts := flushAssistantParts(ls)
			parts = append(parts, proto.Part{ToolCall: &call})
			preMsg = &proto.Message{Role: proto.Assistant, Parts: parts}
		}
		endedNow := (tc.Status == acp.ToolCallStatusCompleted || tc.Status == acp.ToolCallStatusFailed) && !ls.endedTC[tc.ID]
		var endRes *proto.ToolResult
		var endDiff string
		if endedNow {
			ls.endedTC[tc.ID] = true
			content, diff := extractToolContent(tc.Content)
			endDiff = diff
			endRes = &proto.ToolResult{
				CallID:  string(tc.ID),
				Name:    normName,
				Content: content,
				IsError: tc.Status == acp.ToolCallStatusFailed,
			}
		}
		s.mu.Unlock()

		if preMsg != nil {
			_ = s.host.Record(ctx, verstaID, proto.EventMessage, *preMsg)
			s.host.Stream(verstaID, proto.EventToolStart, proto.ToolEvent{Call: call})
		}
		if endRes != nil {
			s.host.Stream(verstaID, proto.EventToolEnd, proto.ToolEvent{Call: call, Result: endRes, Diff: endDiff})
			_ = s.host.Record(ctx, verstaID, proto.EventMessage, proto.Message{
				Role:  proto.User,
				Parts: []proto.Part{{ToolResult: endRes}},
			})
		}
		return nil

	case *acp.UsageUpdate:
		if used, ok := u.Used.Get(); ok {
			ls.usage.Input = int(used)
		}
		usage := ls.usage
		s.mu.Unlock()
		s.host.Stream(verstaID, proto.EventUsage, usage)
		return nil

	case *acp.SessionInfoUpdate:
		title, ok := u.Title.Get()
		s.mu.Unlock()
		if ok && title != "" {
			if x, err := s.host.Session(ctx, verstaID); err == nil && x.Title != title {
				x.Title = title
				if s.opts.Store.UpdateSession(ctx, x) == nil {
					_ = s.host.Record(ctx, verstaID, proto.EventSession, s.host.SessionProto(ctx, x))
				}
			}
		}
		return nil

	case *acp.StateUpdate:
		switch st := u.Variant.(type) {
		case *acp.RunningStateUpdate:
			ls.running = true
			ls.seenRun = true
			s.mu.Unlock()
			return nil
		case *acp.IdleStateUpdate:
			wasRunning := ls.running || ls.seenRun
			ls.running = false
			ls.seenRun = false
			parts := flushAssistantParts(ls)
			usage := ls.usage
			ogmaID := ls.ogmaID
			s.mu.Unlock()
			if !wasRunning {
				return nil
			}
			if len(parts) > 0 {
				_ = s.host.Record(ctx, verstaID, proto.EventMessage, proto.Message{Role: proto.Assistant, Parts: parts})
			}
			end := proto.TurnEnd{Usage: usage}
			if st.StopReason != nil && *st.StopReason == acp.StopReasonCancelled {
				end.Stopped = true
			}
			if st.Error != nil {
				end.Error = st.Error.Message
			}
			_ = s.host.Record(ctx, verstaID, proto.EventTurnEnd, end)
			endedCleanly := !end.Stopped && end.Error == ""
			s.drainNextQueued(ls, endedCleanly)
			if endedCleanly {
				go s.fetchSuggestion(verstaID, ogmaID)
			}
			return nil
		}
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	return nil
}

func flushAssistantParts(ls *liveSession) []proto.Part {
	var parts []proto.Part
	if ls.thinkBuf.Len() > 0 {
		parts = append(parts, proto.Part{Thinking: &proto.Thinking{Text: ls.thinkBuf.String()}})
		ls.thinkBuf.Reset()
	}
	if ls.textBuf.Len() > 0 {
		parts = append(parts, proto.Part{Text: ls.textBuf.String()})
		ls.textBuf.Reset()
	}
	return parts
}

func (s *Server) RequestPermission(ctx context.Context, req *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
	s.mu.Lock()
	ls := s.byOgma[req.SessionID]
	if ls == nil {
		if link, ok := s.childParent[req.SessionID]; ok {
			ls = link.parent
		}
	}
	if ls == nil {
		s.mu.Unlock()
		return acp.CancelledOutcome(), nil
	}
	var tc *state.ToolCall
	if req.Subject != nil {
		if sub, ok := req.Subject.Variant.(*acp.ToolCallPermissionSubject); ok {
			tc = ls.state.ToolCalls[sub.ToolCall.ToolCallID]
		}
	}
	id := host.NewID()
	approval := approvalFromPermission(id, req, tc)
	ch := make(chan *acp.RequestPermissionResponse, 1)
	s.approvals[id] = &pendingApproval{
		sessionID: ls.verstaID,
		approval:  approval,
		permOpts:  req.Options,
		permCh:    ch,
	}
	verstaID := ls.verstaID
	s.mu.Unlock()

	_ = s.host.Record(ctx, verstaID, proto.EventApprovalRequest, approval)

	select {
	case resp := <-ch:
		return resp, nil
	case <-ctx.Done():
		s.mu.Lock()
		_, stillPending := s.approvals[id]
		delete(s.approvals, id)
		s.mu.Unlock()
		if stillPending {
			_ = s.host.Record(context.Background(), verstaID, proto.EventApprovalResolved, proto.ApprovalAnswer{
				SessionID:  verstaID,
				ApprovalID: id,
				Allow:      false,
				Text:       "cancelled",
			})
		}
		return acp.CancelledOutcome(), ctx.Err()
	}
}

func (s *Server) CreateElicitation(ctx context.Context, req *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	form, ok := req.Variant.(*acp.ElicitationFormMode)
	if !ok || form.SessionID == nil {
		return &acp.CreateElicitationResponse{Action: acp.ElicitationActionDecline}, nil
	}
	s.mu.Lock()
	ls := s.byOgma[*form.SessionID]
	if ls == nil {
		s.mu.Unlock()
		return &acp.CreateElicitationResponse{Action: acp.ElicitationActionCancel}, nil
	}
	id := host.NewID()
	approval, keys := approvalFromElicitation(id, form)
	ch := make(chan *acp.CreateElicitationResponse, 1)
	s.approvals[id] = &pendingApproval{
		sessionID:  ls.verstaID,
		approval:   approval,
		elicitKeys: keys,
		elicitCh:   ch,
	}
	verstaID := ls.verstaID
	s.mu.Unlock()

	_ = s.host.Record(ctx, verstaID, proto.EventApprovalRequest, approval)

	select {
	case resp := <-ch:
		return resp, nil
	case <-ctx.Done():
		s.mu.Lock()
		_, stillPending := s.approvals[id]
		delete(s.approvals, id)
		s.mu.Unlock()
		if stillPending {
			_ = s.host.Record(context.Background(), verstaID, proto.EventApprovalResolved, proto.ApprovalAnswer{
				SessionID:  verstaID,
				ApprovalID: id,
				Allow:      false,
				Text:       "cancelled",
			})
		}
		return &acp.CreateElicitationResponse{Action: acp.ElicitationActionCancel}, ctx.Err()
	}
}
