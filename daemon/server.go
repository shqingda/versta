package daemon

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/shqingda/versta/proto"
)

// Kernel is the JSONL stream interface shared by in-process ogma.Server and
// the local Unix-socket daemon client/server.
type Kernel interface {
	Serve(ctx context.Context, in io.Reader, out io.Writer) error
}

// Handshake verifies client and daemon protocol/app version before attaching
// the JSONL stream.
type Handshake struct {
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
	Role     string `json:"role,omitempty"` // "desktop", "menubar", "status", "shutdown", "force-shutdown"
}

type HandshakeReply struct {
	OK         bool            `json:"ok"`
	Version    string          `json:"version"`
	InstanceID string          `json:"instanceId,omitempty"`
	PID        int             `json:"pid,omitempty"`
	Error      string          `json:"error,omitempty"`
	Residue    []string        `json:"residue,omitempty"`
	Status     *StatusSnapshot `json:"status,omitempty"`
	// Terminals confirms a "terminal" connection: a daemon from before
	// terminals answers that role as a kernel stream and leaves it false.
	Terminals bool `json:"terminals,omitempty"`
}

// DefaultShutdownTimeout is the graceful shutdown deadline before reporting residue.
const DefaultShutdownTimeout = 10 * time.Second

// Server exposes a local Kernel over a same-user 0600 Unix domain socket.
// Tasks live on the Server independently of client connections: clients may
// disconnect (⌘Q) and reconnect later without stopping running tasks.
type Server struct {
	socketPath      string
	version         string
	instanceID      string
	startedAt       time.Time
	kernel          Kernel
	onShutdown      func()
	onShutdownWait  func(ctx context.Context, force bool) []string
	shutdownTimeout time.Duration

	Idle      *IdleSupervisor
	Processes *ProcessTracker
	// Terminals, when set, are offered to "terminal" connections.
	Terminals *TerminalHub

	mu           sync.Mutex
	listener     net.Listener
	closed       bool
	shuttingDown bool
	wg           sync.WaitGroup
}

func newInstanceID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func NewServer(socketPath, version string, kernel Kernel, onShutdown func()) *Server {
	id := newInstanceID()
	return &Server{
		socketPath:      socketPath,
		version:         version,
		instanceID:      id,
		startedAt:       time.Now(),
		kernel:          kernel,
		onShutdown:      onShutdown,
		shutdownTimeout: DefaultShutdownTimeout,
		Idle:            NewIdleSupervisor(DefaultIdleTimeout, nil),
		Processes:       NewProcessTracker(id),
	}
}

// SetShutdownHandler installs a synchronous shutdown hook that performs full
// cleanup (cancel tasks, close terminals, reap children, release DB lock) and
// returns any residue descriptions if cleanup did not finish within ctx.
func (s *Server) SetShutdownHandler(fn func(ctx context.Context, force bool) []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onShutdownWait = fn
}

// SetShutdownTimeout overrides the default 10s shutdown deadline (useful in tests).
func (s *Server) SetShutdownTimeout(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d > 0 {
		s.shutdownTimeout = d
	}
}

func (s *Server) InstanceID() string { return s.instanceID }

func (s *Server) StatusSnapshot() StatusSnapshot {
	st := StatusSnapshot{
		PID:         os.Getpid(),
		InstanceID:  s.instanceID,
		Version:     s.version,
		Protocol:    proto.Version,
		StartedAt:   s.startedAt.Unix(),
		ManagedPIDs: s.Processes.AlivePIDs(),
	}
	s.Idle.FillStatus(&st)
	return st
}

// Start binds the 0600 Unix domain socket (cleaning up a stale socket only if
// no live daemon answers it) and accepts connections until ctx ends or Close.
func (s *Server) Start(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(s.socketPath), 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(s.socketPath); err == nil {
		// Probe existing socket: if a live daemon answers, refuse to take over.
		if conn, err := net.DialTimeout("unix", s.socketPath, 300*time.Millisecond); err == nil {
			_ = conn.Close()
			return errors.New("daemon already running on socket")
		}
		_ = os.Remove(s.socketPath)
	}
	ln, err := net.Listen("unix", s.socketPath)
	if err != nil {
		return err
	}
	if err := os.Chmod(s.socketPath, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(s.socketPath)
		return err
	}
	s.mu.Lock()
	s.listener = ln
	s.mu.Unlock()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		<-ctx.Done()
		_ = s.Close()
	}()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.wg.Add(1)
			go func(c net.Conn) {
				defer s.wg.Done()
				defer c.Close()
				s.handleConn(ctx, c)
			}(conn)
		}
	}()
	return nil
}

func (s *Server) handleConn(ctx context.Context, conn net.Conn) {
	if err := verifyPeerUID(conn); err != nil {
		_ = json.NewEncoder(conn).Encode(HandshakeReply{OK: false, Version: s.version, Error: err.Error()})
		return
	}
	rd := bufio.NewReader(conn)
	line, err := rd.ReadBytes('\n')
	if err != nil {
		return
	}
	var hs Handshake
	if err := json.Unmarshal(line, &hs); err != nil {
		_ = json.NewEncoder(conn).Encode(HandshakeReply{OK: false, Version: s.version, Error: "invalid handshake"})
		return
	}
	// Asking how a daemon is, and stopping it, work across protocols: that is
	// how a newer app takes over from an older daemon.
	control := hs.Role == "status" || hs.Role == "shutdown" || hs.Role == "force-shutdown"
	if hs.Protocol != proto.Version && !control {
		_ = json.NewEncoder(conn).Encode(HandshakeReply{
			OK:      false,
			Version: s.version,
			Error:   fmt.Sprintf("protocol mismatch: client=%d daemon=%d", hs.Protocol, proto.Version),
		})
		return
	}
	if hs.Version != s.version {
		_ = json.NewEncoder(conn).Encode(HandshakeReply{
			OK:      false,
			Version: s.version,
			Error:   fmt.Sprintf("version mismatch: client=%q daemon=%q", hs.Version, s.version),
		})
		return
	}

	switch hs.Role {
	case "status":
		st := s.StatusSnapshot()
		_ = json.NewEncoder(conn).Encode(HandshakeReply{
			OK:         true,
			Version:    s.version,
			InstanceID: s.instanceID,
			PID:        os.Getpid(),
			Status:     &st,
		})
		return
	case "shutdown", "force-shutdown":
		force := hs.Role == "force-shutdown"
		residue, err := s.performShutdown(force)
		reply := HandshakeReply{
			OK:         err == nil && len(residue) == 0,
			Version:    s.version,
			InstanceID: s.instanceID,
			PID:        os.Getpid(),
			Residue:    residue,
		}
		if err != nil {
			reply.Error = err.Error()
		} else if len(residue) > 0 {
			reply.Error = fmt.Sprintf("shutdown incomplete: %d residue item(s)", len(residue))
		}
		_ = json.NewEncoder(conn).Encode(reply)
		return
	}

	s.mu.Lock()
	closing := s.shuttingDown || s.closed
	s.mu.Unlock()
	if !closing && hs.Role == "terminal" {
		s.serveTerminals(ctx, rd, conn)
		return
	}
	if closing {
		_ = json.NewEncoder(conn).Encode(HandshakeReply{
			OK:      false,
			Version: s.version,
			Error:   "daemon is shutting down",
		})
		return
	}

	if err := json.NewEncoder(conn).Encode(HandshakeReply{
		OK:         true,
		Version:    s.version,
		InstanceID: s.instanceID,
		PID:        os.Getpid(),
	}); err != nil {
		return
	}

	// Delegate the authenticated connection to the shared JSONL Kernel.
	// Closing this client connection cancels only this Serve call; daemon tasks keep running.
	s.Idle.ClientConnected()
	defer s.Idle.ClientDisconnected()

	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	_ = s.kernel.Serve(connCtx, rd, conn)
}

func (s *Server) performShutdown(force bool) ([]string, error) {
	s.mu.Lock()
	s.shuttingDown = true
	timeout := s.shutdownTimeout
	waitFn := s.onShutdownWait
	legacyFn := s.onShutdown
	s.mu.Unlock()

	// Stop accepting new connections immediately.
	_ = s.Close()

	shutCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var residue []string
	if waitFn != nil {
		done := make(chan []string, 1)
		go func() {
			done <- waitFn(shutCtx, force)
		}()
		select {
		case res := <-done:
			residue = append(residue, res...)
		case <-shutCtx.Done():
			residue = append(residue, "shutdown handler timed out")
		}
	} else if legacyFn != nil {
		done := make(chan struct{})
		go func() {
			defer close(done)
			legacyFn()
		}()
		select {
		case <-done:
		case <-shutCtx.Done():
			residue = append(residue, "shutdown callback timed out")
		}
	}

	// Reap any remaining managed child processes owned by this instance.
	if rem := s.Processes.ShutdownAll(shutCtx, force); len(rem) > 0 {
		for _, pid := range rem {
			residue = append(residue, fmt.Sprintf("managed_pid:%d", pid))
		}
	}

	if len(residue) > 0 {
		return residue, errors.New("daemon shutdown left residue")
	}
	return nil, nil
}

func (s *Server) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	ln := s.listener
	s.mu.Unlock()
	var err error
	if ln != nil {
		err = ln.Close()
	}
	_ = os.Remove(s.socketPath)
	return err
}

// SocketKernel implements view.Kernel by dialing a running local daemon over
// its Unix domain socket, performing the version handshake, and piping JSONL.
type SocketKernel struct {
	SocketPath string
	Version    string
}

func (k *SocketKernel) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", k.SocketPath)
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := json.NewEncoder(conn).Encode(Handshake{Protocol: proto.Version, Version: k.Version, Role: "desktop"}); err != nil {
		return err
	}
	rd := bufio.NewReader(conn)
	line, err := rd.ReadBytes('\n')
	if err != nil {
		return err
	}
	var reply HandshakeReply
	if err := json.Unmarshal(line, &reply); err != nil {
		return err
	}
	if !reply.OK {
		return errors.New(reply.Error)
	}

	errCh := make(chan error, 2)
	go func() {
		_, err := io.Copy(conn, in)
		errCh <- err
	}()
	go func() {
		_, err := io.Copy(out, rd)
		errCh <- err
	}()
	select {
	case <-ctx.Done():
		_ = conn.Close()
		return ctx.Err()
	case err := <-errCh:
		return err
	}
}

// VersionError is a daemon refusing a client of another build.
type VersionError struct {
	Daemon  string // the daemon's version
	Message string
}

func (e *VersionError) Error() string { return e.Message }

func refused(reply HandshakeReply, version string) error {
	if reply.Version != "" && reply.Version != version {
		return &VersionError{Daemon: reply.Version, Message: reply.Error}
	}
	return errors.New(reply.Error)
}

// RequestStatus queries the live status of a running daemon on socketPath.
func RequestStatus(ctx context.Context, socketPath, version string) (*StatusSnapshot, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(Handshake{Protocol: proto.Version, Version: version, Role: "status"}); err != nil {
		return nil, err
	}
	var reply HandshakeReply
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return nil, err
	}
	if !reply.OK {
		return nil, refused(reply, version)
	}
	if reply.Status == nil {
		return nil, errors.New("daemon returned empty status")
	}
	return reply.Status, nil
}

// RequestShutdown asks a running daemon on socketPath to shut down cleanly and
// waits until the daemon finishes cleanup (and, if running in a separate OS
// process, until that process exits) so no DB lock or zombie process remains.
func RequestShutdown(ctx context.Context, socketPath, version string) error {
	return requestShutdownRole(ctx, socketPath, version, "shutdown")
}

// RequestForceShutdown requests shutdown with verified-instance-only SIGKILL
// fallback for stuck child processes owned by the daemon.
func RequestForceShutdown(ctx context.Context, socketPath, version string) error {
	return requestShutdownRole(ctx, socketPath, version, "force-shutdown")
}

func requestShutdownRole(ctx context.Context, socketPath, version, role string) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(Handshake{Protocol: proto.Version, Version: version, Role: role}); err != nil {
		return err
	}
	var reply HandshakeReply
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return err
	}
	if !reply.OK {
		if len(reply.Residue) > 0 {
			return fmt.Errorf("%s (residue: %v)", reply.Error, reply.Residue)
		}
		return refused(reply, version)
	}
	// If the daemon runs in a separate process, wait for it to actually exit so
	// no file lock or process remains after --quit-daemon returns success.
	if reply.PID > 0 && reply.PID != os.Getpid() {
		deadline := time.Now().Add(DefaultShutdownTimeout)
		if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
			deadline = dl
		}
		for processAlive(reply.PID) {
			if time.Now().After(deadline) {
				return fmt.Errorf("daemon pid %d still alive after shutdown", reply.PID)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(20 * time.Millisecond):
			}
		}
	}
	return nil
}
