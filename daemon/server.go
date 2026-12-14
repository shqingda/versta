package daemon

import (
	"bufio"
	"context"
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
	Role     string `json:"role,omitempty"` // "desktop", "menubar", "shutdown"
}

type HandshakeReply struct {
	OK      bool   `json:"ok"`
	Version string `json:"version"`
	Error   string `json:"error,omitempty"`
}

// Server exposes a local Kernel over a same-user 0600 Unix domain socket.
// Tasks live on the Server independently of client connections: clients may
// disconnect (⌘Q) and reconnect later without stopping running tasks.
type Server struct {
	socketPath string
	version    string
	kernel     Kernel
	onShutdown func()

	mu       sync.Mutex
	listener net.Listener
	closed   bool
	wg       sync.WaitGroup
}

func NewServer(socketPath, version string, kernel Kernel, onShutdown func()) *Server {
	return &Server{
		socketPath: socketPath,
		version:    version,
		kernel:     kernel,
		onShutdown: onShutdown,
	}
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
	rd := bufio.NewReaderSize(conn, 64<<10)
	line, err := rd.ReadBytes('\n')
	if err != nil {
		return
	}
	var hs Handshake
	if err := json.Unmarshal(line, &hs); err != nil {
		_ = json.NewEncoder(conn).Encode(HandshakeReply{OK: false, Version: s.version, Error: "invalid handshake"})
		return
	}
	if hs.Protocol != proto.Version {
		_ = json.NewEncoder(conn).Encode(HandshakeReply{
			OK:      false,
			Version: s.version,
			Error:   fmt.Sprintf("protocol mismatch: client=%d daemon=%d", hs.Protocol, proto.Version),
		})
		return
	}
	if hs.Role == "shutdown" {
		_ = json.NewEncoder(conn).Encode(HandshakeReply{OK: true, Version: s.version})
		if s.onShutdown != nil {
			go s.onShutdown()
		}
		go s.Close()
		return
	}
	if err := json.NewEncoder(conn).Encode(HandshakeReply{OK: true, Version: s.version}); err != nil {
		return
	}
	// Delegate the authenticated connection to the shared JSONL Kernel.
	// Closing this client connection cancels only this Serve call; daemon tasks keep running.
	connCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	_ = s.kernel.Serve(connCtx, rd, conn)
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
	rd := bufio.NewReaderSize(conn, 64<<10)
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

// RequestShutdown asks a running daemon on socketPath to shut down cleanly.
func RequestShutdown(ctx context.Context, socketPath, version string) error {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "unix", socketPath)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := json.NewEncoder(conn).Encode(Handshake{Protocol: proto.Version, Version: version, Role: "shutdown"}); err != nil {
		return err
	}
	var reply HandshakeReply
	if err := json.NewDecoder(conn).Decode(&reply); err != nil {
		return err
	}
	if !reply.OK {
		return errors.New(reply.Error)
	}
	return nil
}
