package ogma

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/mcp"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// Options configures an Ogma-backed Versta kernel.
type Options struct {
	// OfflineDemo limits the demo to the bundled fixture, including after reconnect.
	OfflineDemo bool
	// ProviderCatalog is generated from the bundled Ogma build, never a user file.
	ProviderCatalog string
	// Trace is optional and may be called concurrently. No session data is sent.
	Trace func(stage string, elapsed time.Duration)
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
	// ProtocolLogDir is where external agents' protocol logs go while the
	// user has them on (Settings.ProtocolLog); none are kept when empty.
	ProtocolLogDir string
	// Cwd is Ogma's initial working directory (--cwd). Defaults to user home.
	Cwd string
	// ExtraArgs are appended after "--acp --home ... --cwd ...".
	ExtraArgs []string
	// Stderr receives Ogma's stderr output; io.Discard when nil.
	Stderr io.Writer
	// Env optionally overrides the subprocess environment.
	Env []string
	// Ready, when set, is waited for before Ogma or an MCP server starts.
	Ready <-chan struct{}
	// MCPFile holds the user's MCP servers; none when empty. MCPTokens keeps
	// their sign-ins, and OpenURL shows a sign-in page.
	MCPFile   string
	MCPTokens mcp.TokenStore
	OpenURL   func(url string) error
	// StartTimeout is how long Ogma may take to answer once started; 30
	// seconds when zero.
	StartTimeout time.Duration
	// UserDir takes the place of the user's home for skills, plugins and
	// hooks, so that a demo keeps out of it.
	UserDir string
	// IdleTimeout, when positive, exits the Ogma subprocess after all sessions
	// have been idle for that long; the next prompt or automation wakes it up.
	IdleTimeout time.Duration
	// PlanCheckRunner runs mandatory verification checks authoritatively on the
	// host against the current workspace snapshot (never self-reported).
	PlanCheckRunner PlanCheckRunner
	// PlanReviewer performs an independent, read-only review in a separate
	// context with a distinct reviewer identity.
	PlanReviewer PlanReviewer
	// ReviewPlans has another Ogma process review them when it is nil.
	ReviewPlans bool
}

// Server answers Versta proto commands by driving an Ogma ACP v2 subprocess.
type Server struct {
	opts Options
	host *host.Host

	maxConcurrent  int
	queueOrder     uint64
	instance       string
	instOnce       sync.Once
	background     sync.Once
	stopBackground context.CancelFunc
	recovered      sync.Once // 见 endInterruptedTurns

	process

	// mu 保护下面这些会话状态。持有它时不能调用 Ogma，也不能等用户回答，
	// 否则所有会话都会卡住。需要和 agentMu 同时持有时，先拿 mu。
	mu          sync.Mutex
	byVersta    map[string]*liveSession
	byOgma      map[acp.SessionID]*liveSession
	childParent map[acp.SessionID]childLink
	approvals   map[string]*pendingApproval
	lineCounts  map[string][2]int        // lines added and removed, by edits; see countLines
	shells      map[string][]proto.Shell // run by the user since the last prompt, by session
	skills      sentSkills
	rules       map[string][]proto.Rule        // what the user allowed for the rest of a session, by session
	opening     map[string]*sync.Mutex         // held while a session is opened in Ogma, by session
	sideCancel  map[string]*context.CancelFunc // cancels in-flight /btw side question, by session

	planWork sync.WaitGroup // verifications and reviews under way

	settingsMu sync.Mutex
	catalogMu  sync.Mutex
	catalog    *catalogRequest
	providers  []proto.Provider
	extModels  map[string]extModelCache
	links      map[string]link // external agents' processes, by session; see links.go

	receiptsMu sync.Mutex
	receipts   map[string]store.Receipt // 没能写进数据库的回执，见 keepReceipt

	loginMu  sync.Mutex
	signIn   *signIn
	loginKey string
}

// process 是内置 Ogma 子进程的状态，由 agentMu 保护，见 process.go。
type process struct {
	agentMu   sync.Mutex
	agent     *acp.AgentProcess
	agentPID  int
	agentInfo *acp.InitializeResponse
	agentErr  error
	// agentReady 在启动期间不为空，同时到来的请求都等它，只启动一个进程。
	agentReady    chan struct{}
	settingsReady chan struct{}
	closed        bool
	idleStopping  bool // 主动退出，watchCrash 不把它当成崩溃
	lastActive    time.Time
	crashes       []time.Time
}

type childLink struct {
	parent *liveSession
	callID string
	nested bool // started by another sub-agent, whose call it shows under
	state  *state.Session
}

// liveSession 是已经接入智能体的会话。桌面这一侧的运行状态和队列三种接入方式共用，
// 身份、恢复和能力差异各自处理，见 engine 和 promptSession。
type liveSession struct {
	engine     string // 空为内置 Ogma，"codex" 为 Codex app-server，"acp:路径" 为外部 ACP
	verstaID   string
	ogmaID     acp.SessionID
	cwd        string
	handoffDir string // second checkout reserved while moving a session
	state      *state.Session

	running   bool
	stop      context.CancelFunc // of the user's command under way
	halt      func()             // asks the agent to end its turn; stop is what follows
	held      bool               // running, but not a turn: see hold
	planWork  string             // "verify" or "review" while one runs; see workOnPlan
	planStop  context.CancelFunc // ends it
	planRows  []proto.PlanCheck  // the checks as they come along
	stale     bool               // its settings have yet to reach Ogma; see settle
	confMu    sync.Mutex         // held while its settings go to Ogma, which takes one change at a time
	seenRun   bool
	textBuf   strings.Builder
	thinkBuf  strings.Builder
	startedTC map[acp.ToolCallID]bool
	endedTC   map[acp.ToolCallID]bool
	// graphCalls are the calls that do a task of a graph; see subagents.go.
	graphCalls map[acp.ToolCallID]proto.TaskState
	usage      proto.Usage
	// turnTokens are the input and output tokens of the running turn, from
	// the cumulative counts Ogma puts in usage_update's _meta; tokensSeen is
	// the last such count, haveTokens whether Ogma sent any this turn.
	turnTokens    proto.Usage
	tokensSeen    proto.Usage
	haveTokens    bool
	queue         []queuedPrompt
	settledSteers map[string]string
	codex         *codexLink // the running Codex turn's connection, see codex.go

	// 已经交给 Ogma 的 MCP 服务器，见 resources.go。
	mcp              sentMCP
	resumed          chan struct{} // 不为空时，下一条状态通知来自 resume，不属于回合
	lastUsed         time.Time
	lastActivityUnix atomic.Int64
}

func (ls *liveSession) markActivity(at time.Time) {
	if ls == nil {
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	ls.lastActivityUnix.Store(at.UnixNano())
}

func (ls *liveSession) lastActivity() time.Time {
	if ls == nil {
		return time.Time{}
	}
	ns := ls.lastActivityUnix.Load()
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns)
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
		receipts:    map[string]store.Receipt{},
		byOgma:      map[acp.SessionID]*liveSession{},
		childParent: map[acp.SessionID]childLink{},
		approvals:   map[string]*pendingApproval{},
		lineCounts:  map[string][2]int{},
		shells:      map[string][]proto.Shell{},
		rules:       map[string][]proto.Rule{},
		opening:     map[string]*sync.Mutex{},
		sideCancel:  map[string]*context.CancelFunc{},
	}
	if opts.ProviderCatalog != "" {
		if data, err := os.ReadFile(opts.ProviderCatalog); err == nil {
			var rows []proto.Provider
			if json.Unmarshal(data, &rows) == nil {
				s.providers = rows
			}
		}
	}
	h.UseSkills(opts.UserDir)
	h.UseMCP(opts.MCPFile)
	h.MCP.Tokens, h.MCP.OpenURL, h.MCP.Ready = opts.MCPTokens, opts.OpenURL, opts.Ready
	if opts.ReviewPlans && opts.PlanReviewer == nil {
		s.opts.PlanReviewer = sessionReviewer{s}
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

// Close shuts down the Ogma subprocess if it was started.
func (s *Server) Close() error {
	s.background.Do(func() {}) // prevent late startup during shutdown
	if s.stopBackground != nil {
		s.stopBackground()
		s.host.WaitAutomations()
	}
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
		if ls.planStop != nil {
			ls.planStop()
		}
	}
	s.mu.Unlock()
	s.planWork.Wait() // leaves no command or reviewer behind
	s.cancelAllApprovals(false)
	s.closeLinks()
	s.host.MCP.Close()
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
	// 要赶在客户端读会话之前补完。失败不妨碍使用，只留下提示。
	s.recovered.Do(func() {
		if set, err := s.host.Settings(ctx); err == nil {
			s.mu.Lock()
			s.maxConcurrent = set.MaxConcurrent
			s.mu.Unlock()
		}
		if err := s.endInterruptedTurns(ctx); err != nil && s.opts.Stderr != nil {
			fmt.Fprintf(s.opts.Stderr, "versta: end interrupted turns: %v\n", err)
		}
	})
	out := newFrameWriter(w, func() {
		// The client stopped reading. Cut it off, so that it reads the log
		// again when it comes back; closing both ends frees whoever waits.
		for _, end := range []any{w, r} {
			if c, ok := end.(io.Closer); ok {
				_ = c.Close()
			}
		}
	})
	defer out.finish(ctx)
	out.send(proto.Frame{
		Type:         proto.FrameReady,
		Version:      proto.Version,
		Instance:     s.Instance(),
		Capabilities: s.Capabilities(),
	})

	// A socket disconnect must neither stop the scheduler nor wait for it.
	// Start Ogma lazily on demand, never just for a connection.
	s.background.Do(func() {
		bg, cancel := context.WithCancel(context.Background())
		s.stopBackground = cancel
		if s.opts.IdleTimeout > 0 {
			go s.idleLoop(bg)
		}
		s.host.StartAutomations(bg)
	})

	unsub := s.host.Subscribe(func(e proto.Event) {
		out.send(proto.Frame{Type: proto.FrameEvent, Event: &e})
	})
	defer unsub()

	sc := bufio.NewScanner(r)
	sc.Buffer(nil, proto.MaxLine)
	var wg sync.WaitGroup
	defer wg.Wait()
	// "/plan TEXT" sends a settings change and a prompt back to back: the
	// prompt must not start under the old settings.
	updates := map[string]chan struct{}{}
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
			keep, err := s.keepReceipt(ctx, cmd)
			if err != nil {
				out.send(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Error: asProtoError(err)})
				return
			}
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
		switch cmd.Method {
		case proto.MethodDraftSet:
			run()
		case proto.MethodSessionUpdate:
			var u proto.SessionUpdate
			if json.Unmarshal(cmd.Params, &u) != nil || u.Worktree != nil {
				wg.Go(run) // a move takes long, and prompts sent meanwhile queue
				continue
			}
			before, done := updates[u.SessionID], make(chan struct{})
			updates[u.SessionID] = done // closed once the earlier ones are through too
			wg.Go(func() {
				defer close(done)
				run()
				if before != nil {
					<-before
				}
			})
		case proto.MethodPrompt, proto.MethodPlanAction:
			var ref proto.SessionRef
			_ = json.Unmarshal(cmd.Params, &ref)
			before := updates[ref.SessionID]
			wg.Go(func() {
				if before != nil {
					<-before
				}
				run()
			})
		default:
			wg.Go(run)
		}
	}
	return sc.Err()
}
