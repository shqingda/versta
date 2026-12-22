package ogma

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// agentProc is a session's process of an agent that speaks JSON lines over
// stdio: Pi, Claude Code and the ACP agents. Codex has codexLink.
type agentProc struct {
	in     io.WriteCloser
	kill   func() error
	done   chan struct{} // closed once it is gone and all it said was read
	stderr *limitedWriter

	// What it was started with: another setup needs another process.
	engine, setup string
	env           []string
	stamp         string // of its sign-in and settings, as the last turn left them
	session       string // the agent's own id of the session
	state         any    // what its protocol needs to remember
	// stray takes what it says between turns.
	stray func(*agentProc, []byte)

	mu     sync.Mutex
	enc    *json.Encoder
	turn   chan []byte // the running turn's, nil between turns
	left   chan struct{}
	nextID int
	used   time.Time
	closed bool
	plog   *protocolLog
	failed error // reading its output
}

// procSetup tells processes that differ in how they were started apart.
func procSetup(path, cwd string, args, env []string) string {
	b, _ := json.Marshal([]any{path, cwd, args, env})
	return string(b)
}

// warmProc is the session's process from the turn before, nil when there is
// none that this turn can go on with.
func (s *Server) warmProc(x store.Session, setup string) *agentProc {
	p, _ := s.linkOf(x.ID).(*agentProc)
	if p == nil {
		return nil
	}
	if _, alive := p.restedSince(); !alive || x.RemoteID == "" || p.session != x.RemoteID ||
		p.setup != setup || p.stamp != agentStamp(p.engine, p.env) {
		s.dropLink(x.ID)
		return nil
	}
	return p
}

// startProc starts the turn's agent with args, in the session's folder. stray
// takes what it says between turns.
func (t *externalTurn) startProc(args []string, setup string, stray func(*agentProc, []byte)) (*agentProc, error) {
	cmd := exec.Command(t.path, args...)
	cmd.Dir = t.x.Cwd
	cmd.Env = agentEnv(t.agent.Env)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	p := &agentProc{
		in: in, enc: json.NewEncoder(in), done: make(chan struct{}), stderr: &limitedWriter{n: 4096},
		engine: t.x.Engine, setup: setup, env: t.agent.Env, used: time.Now(), stray: stray,
	}
	cmd.Stderr = p.stderr
	cmd.WaitDelay = time.Second // what it started may hold its output open
	p.kill = killsGroup(cmd, out)
	cmd.Cancel = nil // of a context, which this has none
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	go p.read(cmd, out)
	return p, nil
}

func (p *agentProc) read(cmd *exec.Cmd, out io.Reader) {
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64*1024), proto.MaxLine)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		line := slices.Clone(sc.Bytes())
		p.mu.Lock()
		p.plog.Line(line)
		turn, left := p.turn, p.left
		p.mu.Unlock()
		if turn == nil {
			if p.stray != nil {
				p.stray(p, line)
			}
			continue
		}
		select {
		case turn <- line:
		case <-left:
		}
	}
	p.mu.Lock()
	p.failed = sc.Err()
	p.mu.Unlock()
	_ = cmd.Wait()
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	close(p.done)
}

// attach has a turn read what the agent says, first and then the rest, until
// it is released.
func (p *agentProc) attach(plog *protocolLog, first ...[]byte) (release func()) {
	turn, left := make(chan []byte, 1+len(first)), make(chan struct{})
	for _, line := range first {
		turn <- line
	}
	p.mu.Lock()
	p.turn, p.left, p.plog = turn, left, plog
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		p.turn, p.left, p.plog = nil, nil, nil
		p.mu.Unlock()
		close(left)
		plog.Close()
	}
}

// next is the agent's next line: io.EOF once it is gone.
func (p *agentProc) next(ctx context.Context) ([]byte, error) {
	p.mu.Lock()
	turn := p.turn
	p.mu.Unlock()
	select {
	case line := <-turn:
		return line, nil
	default:
	}
	select {
	case line := <-turn:
		return line, nil
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	case <-p.done:
		select {
		case line := <-turn:
			return line, nil
		default:
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.failed != nil {
			return nil, p.failed
		}
		return nil, io.EOF
	}
}

func (p *agentProc) send(v any) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.enc.Encode(v)
}

// id is the next free one of a request.
func (p *agentProc) id() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.nextID++
	return p.nextID
}

func (p *agentProc) shut() {
	_ = p.in.Close()
	select {
	case <-p.done:
	case <-time.After(linkExitWait):
		_ = p.kill()
		<-p.done
	}
}

func (p *agentProc) killNow() { _ = p.kill() }

func (p *agentProc) busy() bool { return false } // none of them can tell

func (p *agentProc) rested() {
	stamp := agentStamp(p.engine, p.env)
	p.mu.Lock()
	p.stamp, p.used = stamp, time.Now()
	p.mu.Unlock()
}

func (p *agentProc) restedSince() (time.Time, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.used, !p.closed
}

// agentStopGrace is how long an agent has to end its turn once asked to
// before its process is killed.
const agentStopGrace = 3 * time.Second

// halting lets the user's stop ask the agent first, so that its own record of
// the session has the stop and the process lasts. halted tells whether it
// was asked.
func (t *externalTurn) halting(ask func() error) (halted func() bool) {
	var mu sync.Mutex
	asked := false
	t.s.mu.Lock()
	defer t.s.mu.Unlock()
	if t.ls != nil && t.ls.stop != nil {
		stop := t.ls.stop
		t.ls.halt = func() {
			mu.Lock()
			again := asked
			asked = true
			mu.Unlock()
			if again || ask() != nil {
				stop()
				return
			}
			time.AfterFunc(agentStopGrace, stop)
		}
	}
	return func() bool {
		mu.Lock()
		defer mu.Unlock()
		return asked
	}
}

// endProc leaves the process for the next turn when the turn ended as it
// should; otherwise what state the agent is in is not known.
func (t *externalTurn) endProc(ctx context.Context, p *agentProc, err error) error {
	if t.ls != nil {
		t.s.mu.Lock()
		t.ls.halt = nil
		t.s.mu.Unlock()
	}
	if ctx.Err() != nil {
		t.s.killLink(t.x.ID, p)
		return context.Cause(ctx)
	}
	var said agentError
	if err == nil || errors.As(err, &said) || errors.Is(err, errInterrupted) {
		t.s.restLink(t.x.ID, p)
		return err
	}
	t.s.dropLink(t.x.ID)
	p.shut()
	return err
}

// agentError is the agent reporting that the turn failed; the agent itself
// is fine.
type agentError struct{ error }

func (e agentError) Unwrap() error { return e.error }
