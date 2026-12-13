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
	"slices"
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
	// WorktreeDir holds the sessions' git worktrees when Host is nil; a
	// temporary folder by default.
	WorktreeDir string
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
	// Ready, when set, is waited for before Ogma starts.
	Ready <-chan struct{}
	// IdleTimeout, when positive, exits the Ogma subprocess after all sessions
	// have been idle for that long; the next prompt or automation wakes it up.
	IdleTimeout time.Duration
}

// Server answers Versta proto commands by driving an Ogma ACP v2 subprocess.
type Server struct {
	opts Options
	host *host.Host

	queueOrder uint64
	instance   string
	instOnce   sync.Once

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
	lineCounts  map[string][2]int        // lines added and removed, by edits; see countLines
	shells      map[string][]proto.Shell // run by the user since the last prompt, by session
	rules       map[string][]proto.Rule  // what the user allowed for the rest of a session, by session
	opening     map[string]*sync.Mutex   // held while a session is opened in Ogma, by session

	settingsMu sync.Mutex
	loginMu    sync.Mutex
	signIn     *signIn
	loginKey   string
}

type childLink struct {
	parent *liveSession
	callID string
	state  *state.Session
}

type liveSession struct {
	engine     string
	verstaID   string
	ogmaID     acp.SessionID
	cwd        string
	handoffDir string // second checkout reserved while moving a session
	state      *state.Session

	running       bool
	stop          context.CancelFunc // of the user's command under way
	held          bool               // running, but not a turn: see hold
	stale         bool               // its settings have yet to reach Ogma; see settle
	seenRun       bool
	textBuf       strings.Builder
	thinkBuf      strings.Builder
	startedTC     map[acp.ToolCallID]bool
	endedTC       map[acp.ToolCallID]bool
	usage         proto.Usage
	queue         []queuedPrompt
	settledSteers map[string]string
}

type pendingApproval struct {
	external   chan bool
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
		h = &host.Host{Store: opts.Store, WorktreeDir: opts.WorktreeDir}
	}
	s := &Server{
		opts:        opts,
		host:        h,
		byVersta:    map[string]*liveSession{},
		byOgma:      map[acp.SessionID]*liveSession{},
		childParent: map[acp.SessionID]childLink{},
		approvals:   map[string]*pendingApproval{},
		lineCounts:  map[string][2]int{},
		shells:      map[string][]proto.Shell{},
		rules:       map[string][]proto.Rule{},
		opening:     map[string]*sync.Mutex{},
	}
	h.Running = s.inTurn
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

	s.mu.Lock()
	for _, ls := range s.byVersta {
		if ls.engine != "" && ls.stop != nil {
			ls.stop()
		}
	}
	s.mu.Unlock()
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
		run := func() {
			keep := s.keepReceipt(ctx, cmd)
			result, err := s.handle(ctx, cmd)
			keep(err)
			f := proto.Frame{Type: proto.FrameResponse, ID: cmd.ID}
			if err != nil {
				f.Error = asProtoError(err)
			} else {
				if result == nil {
					result = struct{}{}
				}
				f.Result, _ = json.Marshal(result)
			}
			out.send(f)
		}
		// A fast detach or session switch must observe the preceding draft.
		if cmd.Method == proto.MethodDraftSet {
			run()
		} else {
			wg.Go(run)
		}
	}
	return sc.Err()
}

func asProtoError(err error) *proto.Error {
	var pe *proto.Error
	if errors.As(err, &pe) {
		return pe
	}
	return proto.Errorf("internal", "%v", err)
}

// mutations are the commands whose outcome a client asks for after it lost
// the answer (receipt.get).
var mutations = map[string]bool{
	proto.MethodWorktrees: true, proto.MethodPlanAction: true, proto.MethodSessionCreate: true, proto.MethodSessionUpdate: true, proto.MethodSessionDelete: true,
	proto.MethodSessionFork: true, proto.MethodSessionRetitle: true, proto.MethodPrompt: true,
	proto.MethodQueueEdit: true, proto.MethodSideAsk: true, proto.MethodRewind: true, proto.MethodShell: true,
	proto.MethodCancel: true, proto.MethodApprovalRespond: true,
	proto.MethodChangesRevert: true, proto.MethodChangesRedo: true, proto.MethodChangesRevertHunk: true, proto.MethodChangesRedoHunk: true,
}

// keepReceipt records that a mutation was received; the function returned
// records what became of it, before the answer is sent. Once a command is
// answered "unknown" to receipt.get, it was never carried out.
func (s *Server) keepReceipt(ctx context.Context, cmd proto.Command) func(error) {
	if cmd.ID == "" || !mutations[cmd.Method] {
		return func(error) {}
	}
	var ref proto.SessionRef
	_ = json.Unmarshal(cmd.Params, &ref)
	ctx = context.WithoutCancel(ctx)
	r := store.Receipt{ID: cmd.ID, SessionID: ref.SessionID, Method: cmd.Method, Status: "accepted"}
	_ = s.opts.Store.PutReceipt(ctx, r)
	return func(err error) {
		r.Status = "completed"
		if err != nil {
			r.Status, r.Error = "failed", asProtoError(err).Message
		}
		_ = s.opts.Store.PutReceipt(ctx, r)
	}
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
	if err == nil {
		// Reconcile pre-existing preferences before the first turn after an upgrade.
		if pref, e := s.host.Settings(ctx); e == nil && pref.Fallback {
			_ = s.syncSettings(ctx, ag)
		}
	}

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
		cwd = s.startDir()
	}
	args := append([]string{}, s.opts.Command[1:]...)
	args = append(args, "--acp", "--home", home, "--cwd", cwd)
	args = append(args, s.opts.ExtraArgs...)

	if s.opts.Ready != nil {
		select {
		case <-s.opts.Ready:
		case <-ctx.Done():
			return nil, 0, nil, ctx.Err()
		}
	}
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
	loggingIn := s.signIn != nil
	s.loginMu.Unlock()
	if loggingIn {
		return
	}
	s.mu.Lock()
	busy := len(s.approvals) > 0
	if !busy {
		for _, ls := range s.byVersta {
			if ls.running {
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

	s.dropApprovals(func(p *pendingApproval) bool { return p.external == nil }, "Ogma process exited")

	s.mu.Lock()
	type left struct {
		verstaID string
		returned []proto.Queued
		turn     bool
	}
	var sessions []left
	for _, ls := range s.byVersta {
		if ls.engine != "" {
			continue
		}
		delete(s.byVersta, ls.verstaID)
		sessions = append(sessions, left{ls.verstaID, s.queueSnapshotLocked(ls), ls.running && !ls.held})
		ls.queue, ls.running = nil, false
	}
	s.byOgma = map[acp.SessionID]*liveSession{}
	s.childParent = map[acp.SessionID]childLink{}
	s.mu.Unlock()
	ctx := context.Background()
	for _, ls := range sessions {
		if len(ls.returned) > 0 {
			s.emitQueue(ls.verstaID, ls.returned, nil)
		}
		if ls.turn {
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
	case proto.MethodReadPlan:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.readPlan(ctx, p.SessionID) })
	case proto.MethodPlanAction:
		return host.Run(cmd, func(p proto.PlanAction) (any, error) { return nil, s.planAction(ctx, p, cmd.ID) })
	case proto.MethodInitialize:
		return proto.Hello{Version: proto.Version, Instance: s.Instance()}, nil
	case proto.MethodSessionList:
		return s.listSessions(ctx)
	case proto.MethodSessionGet:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.getSession(ctx, p.SessionID) })
	case proto.MethodSessionCreate:
		return host.Run(cmd, func(p proto.SessionCreate) (any, error) { return s.createSession(ctx, p) })
	case proto.MethodWorktrees:
		return host.Run(cmd, func(a proto.WorktreeAction) (any, error) {
			x, err := s.host.Session(ctx, a.SessionID)
			if err != nil {
				return nil, err
			}
			if a.Action != "preview" {
				if ls := s.live(x.ID); ls != nil {
					release, err := s.hold(ls)
					if err != nil {
						return nil, err
					}
					defer release()
				}
			}
			return s.host.ReviewWorktrees(ctx, x, a)
		})
	case proto.MethodSessionUpdate:
		return host.Run(cmd, func(p proto.SessionUpdate) (any, error) { return s.updateSession(ctx, p) })
	case proto.MethodSessionDelete:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return nil, s.deleteSession(ctx, p.SessionID) })
	case proto.MethodSessionFork:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.forkSession(ctx, p.SessionID) })
	case proto.MethodSessionRetitle:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.retitleSession(ctx, p.SessionID) })
	case proto.MethodPrompt:
		return host.Run(cmd, func(p proto.Prompt) (any, error) {
			result, err := s.prompt(ctx, p, cmd.ID)
			if err == nil && len(p.Images) > 0 {
				_ = s.opts.Store.ClearSentImages(ctx, p.SessionID, p.Images)
			}
			return result, err
		})
	case proto.MethodQueueEdit:
		return host.Run(cmd, func(p proto.QueueEdit) (any, error) { return nil, s.editQueue(ctx, p) })
	case proto.MethodSideAsk:
		return host.Run(cmd, func(p proto.SideAsk) (any, error) { return s.sideAsk(ctx, p) })
	case proto.MethodContextUsage:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return s.contextUsage(ctx, p.SessionID) })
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
	case proto.MethodChangesRevertHunk:
		return host.Run(cmd, func(p proto.HunkQuery) (any, error) { return s.changesRevertHunk(ctx, p) })
	case proto.MethodChangesRedoHunk:
		return host.Run(cmd, func(p proto.ChangeQuery) (any, error) { return s.changesRedoHunk(ctx, p) })
	case proto.MethodCancel:
		return host.Run(cmd, func(p proto.SessionRef) (any, error) { return nil, s.cancel(ctx, p.SessionID) })
	case proto.MethodApprovalRespond:
		return host.Run(cmd, func(p proto.ApprovalAnswer) (any, error) { return nil, s.answerApproval(ctx, p) })
	case proto.MethodProviders:
		return s.listProviders(ctx)
	case proto.MethodQuota:
		return host.Run(cmd, func(p proto.AccountRef) (any, error) { return s.accountQuota(ctx, p.Account) })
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
			s.reloadResourcesAsync()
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

// inTurn tells whether a turn runs, not counting what else holds the
// session; see hold.
func (s *Server) inTurn(sessionID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ls := s.byVersta[sessionID]
	return ls != nil && ls.running && !ls.held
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
	} else {
		q, err := s.pausedQueue(ctx, id)
		if err != nil {
			s.mu.Unlock()
			return proto.Snapshot{}, err
		}
		queued = s.queueSnapshotLocked(&liveSession{queue: q})
	}
	var pending []proto.Approval
	for _, p := range s.approvals {
		if p.sessionID == id {
			pending = append(pending, p.approval)
		}
	}
	s.mu.Unlock()
	images, err := s.host.DraftImages(ctx, id)
	if err != nil {
		return proto.Snapshot{}, err
	}
	return proto.Snapshot{
		DraftImages: images,
		Session:     s.host.SessionProto(ctx, x),
		Revision:    rev,
		Running:     running,
		Queued:      queued,
		Approvals:   pending,
		Draft:       s.host.Draft(ctx, id),
	}, nil
}

func (s *Server) cancel(ctx context.Context, sessionID string) error {
	s.mu.Lock()
	ls := s.byVersta[sessionID]
	var stop context.CancelFunc
	if ls != nil {
		stop = ls.stop
	}
	s.mu.Unlock()
	if stop != nil {
		stop()
		return nil
	}
	if ls == nil || ls.engine != "" {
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
	// A command the user changed is allowed this once: the rule was for the
	// one asked about.
	if r := p.approval.Rule; r != nil && ans.Allow && (ans.Command == "" || ans.Command == p.approval.Command) {
		if ans.Forever {
			s.host.AddRule(ctx, *r)
		} else if ans.Always {
			s.mu.Lock()
			s.rules[p.sessionID] = append(s.rules[p.sessionID], *r)
			s.mu.Unlock()
		}
	}
	_ = s.host.Record(ctx, p.sessionID, proto.EventApprovalResolved, ans)
	if p.external != nil {
		p.external <- ans.Allow && (ans.Command == "" || ans.Command == p.approval.Command)
	} else if p.permCh != nil {
		p.permCh <- buildPermissionResponse(p.permOpts, ans)
	} else if p.elicitCh != nil {
		p.elicitCh <- buildElicitationResponse(p.elicitKeys, ans)
	}
	return nil
}

func (s *Server) cancelAllApprovals(recordResolved bool) {
	why := ""
	if recordResolved {
		why = "Ogma process exited"
	}
	s.dropApprovals(func(*pendingApproval) bool { return true }, why)
}

// dropApprovals answers the approvals that match with a cancellation; the
// log tells why, unless that is "".
func (s *Server) dropApprovals(match func(*pendingApproval) bool, why string) {
	dropped := map[string]*pendingApproval{}
	s.mu.Lock()
	for id, p := range s.approvals {
		if match(p) {
			dropped[id] = p
			delete(s.approvals, id)
		}
	}
	s.mu.Unlock()
	for id, p := range dropped {
		if why != "" {
			_ = s.host.Record(context.Background(), p.sessionID, proto.EventApprovalResolved, proto.ApprovalAnswer{
				SessionID: p.sessionID, ApprovalID: id, Text: why,
			})
		}
		// Each channel has room for its one answer.
		if p.external != nil {
			p.external <- false
		} else if p.permCh != nil {
			p.permCh <- acp.CancelledOutcome()
		} else if p.elicitCh != nil {
			p.elicitCh <- &acp.CreateElicitationResponse{Action: acp.ElicitationActionCancel}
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
		var ask struct {
			Prompt struct {
				Type string `json:"type"`
			} `json:"prompt"`
		}
		_ = json.Unmarshal(params, &ask)
		s.loginMu.Lock()
		key := s.loginKey
		s.loginMu.Unlock()
		if key != "" && (ask.Prompt.Type == "secret" || ask.Prompt.Type == "text") {
			return map[string]string{"value": key}, nil
		}
		// A sign-in in the browser also takes the page's address pasted in,
		// which Versta has no place for: the question stays open until the
		// browser comes back or the user gives up.
		<-ctx.Done()
		return nil, ctx.Err()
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
			_ = link.state.Apply(n)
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
	case *acp.PlanUpdate:
		s.mu.Unlock()
		s.host.Stream(verstaID, proto.EventPlanChanged, struct{}{})
		return nil
	case *acp.SubagentUpdate:
		callID := ""
		for _, tc := range ls.state.ToolCalls {
			if tc.Name != nil && (*tc.Name == "subagent" || *tc.Name == "task") && tc.Status == acp.ToolCallStatusInProgress {
				callID = string(tc.ID)
				break
			}
		}
		// A sub-agent is told of again with each change of its state.
		link, known := s.childParent[u.SessionID]
		if !known {
			link = childLink{parent: ls, state: state.New(u.SessionID)}
		}
		if link.callID == "" {
			link.callID = callID
		}
		s.childParent[u.SessionID] = link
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
			if ls.held {
				s.mu.Unlock()
				return nil
			}
			ls.running = true
			ls.seenRun = true
			s.mu.Unlock()
			return nil
		case *acp.IdleStateUpdate:
			if ls.held {
				s.mu.Unlock()
				return nil
			}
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
			if set, err := s.host.Settings(ctx); endedCleanly && err == nil && !set.NoSuggestions {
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
	ls, calls := s.ownerLocked(req.SessionID)
	if ls == nil {
		s.mu.Unlock()
		return acp.CancelledOutcome(), nil
	}
	var tc *state.ToolCall
	if req.Subject != nil {
		switch sub := req.Subject.Variant.(type) {
		case *acp.ToolCallPermissionSubject:
			tc = calls.ToolCalls[sub.ToolCall.ToolCallID]
		case *acp.CommandPermissionSubject:
			if sub.ToolCallID != nil {
				tc = calls.ToolCalls[*sub.ToolCallID]
			}
		}
	}
	id := host.NewID()
	approval := approvalFromPermission(id, req, tc)
	// Ogma offers to allow for good only what it does not have to ask about
	// each time, as it must outside the sandbox; rules cover nothing else.
	if findOption(req.Options, acp.PermissionOptionKindAllowAlways) != "" {
		call := ruleCall(approval)
		if rule := host.RuleFor(call); !call.Exec || rule.Prefix != "" {
			approval.Rule = &rule
		}
		allowed := func(r proto.Rule) bool { return host.RuleAllows(r, call) }
		if slices.ContainsFunc(s.rules[ls.verstaID], allowed) {
			s.mu.Unlock()
			return buildPermissionResponse(req.Options, proto.ApprovalAnswer{Allow: true}), nil
		}
		s.mu.Unlock()
		if set, err := s.host.Settings(ctx); err == nil && slices.ContainsFunc(set.Rules, allowed) {
			return buildPermissionResponse(req.Options, proto.ApprovalAnswer{Allow: true}), nil
		}
		s.mu.Lock()
	}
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

// ownerLocked finds the session an Ogma session belongs to, itself or the
// one whose sub-agent it is, and what is known of its tool calls.
func (s *Server) ownerLocked(id acp.SessionID) (*liveSession, *state.Session) {
	if ls := s.byOgma[id]; ls != nil {
		return ls, ls.state
	}
	if link, ok := s.childParent[id]; ok {
		return link.parent, link.state
	}
	return nil, nil
}

// ruleCall is what rules look at in what an approval asks for.
func ruleCall(a proto.Approval) host.Call {
	c := host.Call{Tool: a.Tool, Exec: a.Command != "", Command: a.Command}
	var args struct {
		Unrestricted bool `json:"unrestricted"`
	}
	_ = json.Unmarshal(a.Args, &args)
	c.Unrestricted = args.Unrestricted
	return c
}

func (s *Server) CreateElicitation(ctx context.Context, req *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	form, ok := req.Variant.(*acp.ElicitationFormMode)
	if !ok || form.SessionID == nil {
		return &acp.CreateElicitationResponse{Action: acp.ElicitationActionDecline}, nil
	}
	s.mu.Lock()
	ls, _ := s.ownerLocked(*form.SessionID)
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
