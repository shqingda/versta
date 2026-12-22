package ogma

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// Codex 会话的 app-server 在两轮之间保持运行，见 links.go。
//
// 线程的文字记录可以用 thread/resume 恢复，进程里的东西不行：后台命令的会话、
// exec 工具存下的值、MCP 服务器和它们的状态（例如浏览器）、目标模式的自动续跑。
// 每轮重启会把这些全部丢掉，还会留下没人管的后台进程。

const (
	// codexAsideWait bounds requests a turn can do without.
	codexAsideWait = 3 * time.Second
)

// codexFirstCallID leaves 1–3 to the handshake and the first turn's requests.
const codexFirstCallID = 100

type codexReply struct {
	result json.RawMessage
	err    error
}

// codexMsg is a line of the app-server.
type codexMsg struct {
	ID     json.RawMessage
	Method string
	Params json.RawMessage
	Result json.RawMessage
	Error  *struct{ Message string }
}

// codexApplied is what the loaded thread was last told to work with.
type codexApplied struct {
	mode          string
	plan          bool
	model, effort string
}

// codexLink is a session's connection to its app-server. It lasts from turn
// to turn; the running turn takes its messages through sink.
type codexLink struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	kill func() error
	done chan struct{} // closed once the app-server is gone

	// What it was started with: another setup needs another process.
	setup   string
	bin     string    // the executable, symlinks resolved
	auth    time.Time // of the sign-in file, when last found unchanged
	applied codexApplied
	env     []string
	config  time.Time // of its settings, as the last turn left them

	mu       sync.Mutex
	enc      *json.Encoder
	next     int
	replies  map[int]chan codexReply
	thread   string
	turn     string // under way, "" between turns
	stopping bool
	closed   bool
	goal     string // status of the thread's goal, "" without one
	window   int    // of the model, as Codex reports it
	used     int    // tokens of the last model call
	lastUsed time.Time
	plog     *protocolLog
	sink     func(codexMsg)
	stray    func(codexMsg) // takes messages between turns
}

func (l *codexLink) write(v any) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.enc.Encode(v)
}

// call sends a request and waits for its answer.
func (l *codexLink) call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	return l.callAs(ctx, 0, method, params)
}

// callAs is call with a request id of its own, 0 for the next free one.
func (l *codexLink) callAs(ctx context.Context, id int, method string, params map[string]any) (json.RawMessage, error) {
	if params == nil {
		params = map[string]any{}
	}
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil, errCodexGone
	}
	if id == 0 {
		id = codexFirstCallID + l.next
		l.next++
	}
	ch := make(chan codexReply, 1)
	l.replies[id] = ch
	err := l.enc.Encode(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		delete(l.replies, id)
	}
	l.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		return r.result, r.err
	case <-ctx.Done():
		l.mu.Lock()
		delete(l.replies, id)
		l.mu.Unlock()
		return nil, ctx.Err()
	}
}

// aside is a call the turn can do without, so it never waits long for it.
func (l *codexLink) aside(ctx context.Context, method string, params map[string]any, out any) error {
	ctx, cancel := context.WithTimeout(ctx, codexAsideWait)
	defer cancel()
	raw, err := l.call(ctx, method, params)
	if err != nil || out == nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// loadPlugins waits until Codex has loaded the installed plugins. It does that
// after its handshake, and a turn that starts sooner goes without the skills
// of those it gets from the account. A Codex that cannot tell is not waited for.
func (l *codexLink) loadPlugins(ctx context.Context, cwd string) {
	_ = l.aside(ctx, "plugin/installed", map[string]any{"cwds": []string{cwd}}, nil)
}

var errCodexGone = errors.New("Codex app-server disconnected")

// deliver hands a response to the call waiting for it.
func (l *codexLink) deliver(m codexMsg) {
	var id int
	if json.Unmarshal(m.ID, &id) != nil {
		return
	}
	l.mu.Lock()
	ch, ok := l.replies[id]
	delete(l.replies, id)
	l.mu.Unlock()
	if !ok {
		return
	}
	r := codexReply{result: m.Result}
	if m.Error != nil {
		r.err = errors.New(m.Error.Message)
	}
	ch <- r
}

// read handles the app-server's output until it ends, in order: what a turn
// is told before its last message has been dealt with when it ends.
func (l *codexLink) read(out io.Reader) {
	sc := bufio.NewScanner(out)
	sc.Buffer(nil, proto.MaxLine)
	for sc.Scan() {
		l.mu.Lock()
		plog := l.plog
		l.mu.Unlock()
		plog.Line(sc.Bytes())
		var m codexMsg
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		if m.Method == "" {
			l.deliver(m)
			continue
		}
		m.Params = slices.Clone(m.Params)
		m.ID = slices.Clone(m.ID)
		l.note(m)
		l.mu.Lock()
		sink := l.sink
		if sink == nil {
			sink = l.stray
		}
		l.mu.Unlock()
		if sink != nil {
			sink(m)
		}
	}
	_ = l.cmd.Wait()
	l.mu.Lock()
	l.closed = true
	for id, ch := range l.replies {
		ch <- codexReply{err: errCodexGone}
		delete(l.replies, id)
	}
	l.mu.Unlock()
	close(l.done)
}

// note keeps what the thread's notifications say about its state.
func (l *codexLink) note(m codexMsg) {
	switch m.Method {
	case "turn/started", "thread/goal/updated", "thread/goal/cleared", "thread/tokenUsage/updated":
	default:
		return
	}
	var p struct {
		ThreadID   string
		Turn       struct{ ID string }
		Goal       struct{ Status string }
		TokenUsage struct {
			Last               struct{ TotalTokens int }
			ModelContextWindow int
		}
	}
	if json.Unmarshal(m.Params, &p) != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if p.ThreadID != l.thread {
		return
	}
	switch m.Method {
	case "turn/started":
		l.turn = p.Turn.ID
	case "thread/goal/updated":
		l.goal = p.Goal.Status
	case "thread/goal/cleared":
		l.goal = ""
	case "thread/tokenUsage/updated":
		l.used, l.window = p.TokenUsage.Last.TotalTokens, p.TokenUsage.ModelContextWindow
	}
}

// running is the thread and turn under way, once Codex has named the turn.
func (l *codexLink) running() (thread, turn string, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.thread, l.turn, !l.closed && l.thread != "" && l.turn != ""
}

func (l *codexLink) setTurn(turn string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.turn = turn
}

func (l *codexLink) goalActive() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.goal == "active" && !l.stopping && !l.closed
}

// steer adds text to the running turn (turn/steer). Codex refuses it once the
// turn it names has ended, so the text never lands in the next one.
func (l *codexLink) steer(ctx context.Context, text string) error {
	thread, turn, ok := l.running()
	if !ok {
		return errors.New("Codex has not started the turn yet")
	}
	_, err := l.call(ctx, "turn/steer", map[string]any{
		"threadId":       thread,
		"input":          []map[string]any{{"type": "text", "text": text, "text_elements": []string{}}},
		"expectedTurnId": turn,
	})
	return err
}

// interrupt asks Codex to stop the running turn (turn/interrupt); the turn
// then ends with status "interrupted".
func (l *codexLink) interrupt(ctx context.Context) error {
	l.mu.Lock()
	active := l.goal == "active"
	l.stopping = true
	l.mu.Unlock()
	thread, turn, ok := l.running()
	if active && thread != "" {
		// Interrupting leaves the goal active: Codex would go on by itself.
		_, _ = l.call(ctx, "thread/goal/set", map[string]any{"threadId": thread, "status": "paused"})
	}
	if !ok {
		return errors.New("Codex has not started the turn yet")
	}
	_, err := l.call(ctx, "turn/interrupt", map[string]any{"threadId": thread, "turnId": turn})
	return err
}

func (l *codexLink) stopped() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stopping
}

func (l *codexLink) alive() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return !l.closed
}

// busyTerminals tells whether commands the thread started still run.
func (l *codexLink) busyTerminals(ctx context.Context) bool {
	l.mu.Lock()
	thread := l.thread
	l.mu.Unlock()
	var r struct{ Data []json.RawMessage }
	if thread == "" || l.aside(ctx, "thread/backgroundTerminals/list", map[string]any{"threadId": thread}, &r) != nil {
		return false
	}
	return len(r.Data) > 0
}

// shut ends the app-server. Closing its input lets it write down its thread
// and stop the commands it left running, which a kill would orphan.
func (l *codexLink) shut() {
	_ = l.in.Close()
	select {
	case <-l.done:
	case <-time.After(linkExitWait):
		_ = l.kill()
		select {
		case <-l.done:
		case <-time.After(linkExitWait):
		}
	}
}

func (l *codexLink) killNow() { _ = l.kill() }

func (l *codexLink) busy() bool { return l.busyTerminals(context.Background()) }

func (l *codexLink) rested() {
	l.config = configStamp(l.env) // Codex itself notes trusted folders there
	l.mu.Lock()
	l.lastUsed = time.Now()
	l.mu.Unlock()
}

func (l *codexLink) restedSince() (time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lastUsed, !l.closed
}

// codexArgs are the user's own arguments, before the subcommand unless they
// name it themselves.
func codexArgs(a proto.ExternalAgent) []string {
	args := slices.Clone(a.Args)
	if !slices.Contains(args, "app-server") {
		args = append(args, "app-server")
	}
	return args
}

// codexHome is where Codex, started with env, keeps its settings.
func codexHome(env []string) string {
	if home := envValue(env, "CODEX_HOME"); home != "" {
		return home
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex")
}

// configStamp is when the user's Codex settings last changed.
func configStamp(env []string) time.Time {
	if fi, err := os.Stat(filepath.Join(codexHome(env), "config.toml")); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

// signInStamp is when Codex's sign-in last changed. The file is not read.
func signInStamp(env []string) time.Time {
	if fi, err := os.Stat(filepath.Join(codexHome(env), "auth.json")); err == nil {
		return fi.ModTime()
	}
	return time.Time{}
}

// startCodex starts an app-server and introduces Versta to it.
func startCodex(ctx context.Context, path, cwd string, a proto.ExternalAgent) (*codexLink, error) {
	cmd := exec.Command(path, codexArgs(a)...)
	cmd.Dir = cwd
	cmd.Env = agentEnv(a.Env)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	bin, err := filepath.EvalSymlinks(path)
	if err != nil {
		bin = path
	}
	l := &codexLink{
		cmd: cmd, in: in, enc: json.NewEncoder(in), done: make(chan struct{}),
		replies: map[int]chan codexReply{}, lastUsed: time.Now(),
		setup: codexSetup(path, cwd, a), bin: bin, auth: signInStamp(a.Env), env: a.Env, config: configStamp(a.Env),
		kill: func() error {
			err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			_ = out.Close()
			return err
		},
	}
	go l.read(out)
	_, err = l.callAs(ctx, 1, "initialize", map[string]any{
		"clientInfo": map[string]any{"name": "versta", "version": "1"},
		// collaborationMode and the background terminals need it.
		"capabilities": map[string]any{"experimentalApi": true},
	})
	if err == nil {
		err = l.write(map[string]any{"method": "initialized", "params": map[string]any{}})
	}
	if err != nil {
		_ = l.kill()
		return nil, err
	}
	return l, nil
}

func codexSetup(path, cwd string, a proto.ExternalAgent) string {
	b, _ := json.Marshal([]any{path, cwd, codexArgs(a), a.Env})
	return string(b)
}

// codexAccountID is who path is signed in as, asked of a process of its own.
func codexAccountID(ctx context.Context, path string, a proto.ExternalAgent) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, codexAsideWait)
	defer cancel()
	l, err := startCodex(ctx, path, "", a)
	if err != nil {
		return "", err
	}
	defer l.shut()
	return l.accountID(ctx)
}

func (l *codexLink) accountID(ctx context.Context) (string, error) {
	raw, err := l.call(ctx, "account/read", map[string]any{"refreshToken": false})
	return string(raw), err
}

// warmCodex is the session's app-server from the turn before, nil when there
// is none that this turn can go on with.
func (s *Server) warmCodex(ctx context.Context, x store.Session, path string, a proto.ExternalAgent) *codexLink {
	l, _ := s.linkOf(x.ID).(*codexLink)
	if l == nil {
		return nil
	}
	l.mu.Lock()
	thread := l.thread
	l.mu.Unlock()
	keep := l.alive() && x.RemoteID != "" && thread == x.RemoteID && l.setup == codexSetup(path, x.Cwd, a)
	if keep {
		bin, err := filepath.EvalSymlinks(path)
		// Codex was updated, or its settings, such as the MCP servers, changed.
		if (err == nil && bin != l.bin || !configStamp(a.Env).Equal(l.config)) && !l.busyTerminals(ctx) {
			keep = false
		}
	}
	if now := signInStamp(a.Env); keep && !now.Equal(l.auth) {
		// Codex rewrites the file as it renews its sign-in. Only another
		// account needs another process.
		had, err := l.accountID(ctx)
		if err == nil {
			var has string
			if has, err = codexAccountID(ctx, path, a); err == nil {
				keep = had == has
				l.auth = now
			}
		}
	}
	if !keep {
		s.dropLink(x.ID)
		return nil
	}
	return l
}

func (s *Server) setCodexLink(ls *liveSession, link *codexLink) {
	if ls == nil {
		return
	}
	s.mu.Lock()
	ls.codex = link
	s.mu.Unlock()
}

// codexStopGrace is how long a Codex turn has to end after turn/interrupt
// before its app-server is killed.
var codexStopGrace = 10 * time.Second

// codexInterruptWait is how long Codex has to answer turn/interrupt.
var codexInterruptWait = 2 * time.Second

// stopCodex has Codex interrupt its running turn, so the thread records the
// stop; when Codex cannot, or does not end the turn in time, the turn's
// process is killed as before.
func stopCodex(link *codexLink, kill context.CancelFunc, wait, grace time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if err := link.interrupt(ctx); err != nil {
		kill()
		return
	}
	time.AfterFunc(grace, kill)
}
