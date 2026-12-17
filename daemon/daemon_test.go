package daemon

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

type echoKernel struct {
	connections atomic.Int32
}

func (e *echoKernel) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	e.connections.Add(1)
	sc := bufio.NewScanner(in)
	sc.Buffer(nil, proto.MaxLine)
	for sc.Scan() {
		if _, err := out.Write(append(sc.Bytes(), '\n')); err != nil {
			return err
		}
	}
	return sc.Err()
}

func TestDaemonSocketReconnectVersionAndShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Use short path under /tmp to stay well within macOS 104-byte Unix socket limit.
	sockDir, err := os.MkdirTemp("/tmp", "versta-d-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(sockDir)
	sock := filepath.Join(sockDir, "d.sock")

	// Leave a stale socket file behind to verify startup cleanup.
	if err := os.WriteFile(sock, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}

	var shut atomic.Bool
	k := &echoKernel{}
	srv := NewServer(sock, "1.0.0", k, func() { shut.Store(true) })
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer srv.Close()

	// Verify 0600 permissions (same-user access only).
	fi, err := os.Stat(sock)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 socket perms, got %o", fi.Mode().Perm())
	}

	// Starting a second daemon on the same live socket must fail.
	srv2 := NewServer(sock, "1.0.0", k, nil)
	if err := srv2.Start(ctx); err == nil {
		t.Fatal("expected second daemon on live socket to fail")
	}

	// Wrong protocol version must be rejected.
	rawConn, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	_ = json.NewEncoder(rawConn).Encode(Handshake{Protocol: proto.Version + 99, Version: "bad"})
	var badReply HandshakeReply
	_ = json.NewDecoder(rawConn).Decode(&badReply)
	_ = rawConn.Close()
	if badReply.OK || !strings.Contains(badReply.Error, "protocol mismatch") {
		t.Fatalf("expected protocol mismatch rejection, got %+v", badReply)
	}

	// Connect, exchange JSONL, disconnect, and reconnect again.
	for i := 0; i < 2; i++ {
		sk := &SocketKernel{SocketPath: sock, Version: "1.0.0"}
		rIn, wIn := io.Pipe()
		rOut, wOut := io.Pipe()
		cctx, ccancel := context.WithCancel(ctx)
		go func() { _ = sk.Serve(cctx, rIn, wOut) }()
		want := `{"ping":true}`
		if i == 1 {
			want = `{"ping":"` + strings.Repeat("x", 96<<10) + `"}`
		}
		_, _ = wIn.Write([]byte(want + "\n"))
		line, err := bufio.NewReader(rOut).ReadString('\n')
		if err != nil || line != want+"\n" {
			t.Fatalf("round %d: received %d bytes, want %d, err=%v", i, len(line), len(want)+1, err)
		}
		ccancel()
		_ = wIn.Close()
		_ = rOut.Close()
	}
	if k.connections.Load() != 2 {
		t.Fatalf("expected 2 connections, got %d", k.connections.Load())
	}

	// Graceful shutdown request triggers callback.
	if err := RequestShutdown(ctx, sock, "1.0.0"); err != nil {
		t.Fatalf("RequestShutdown: %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for !shut.Load() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !shut.Load() {
		t.Fatal("expected shutdown callback to run")
	}
}

func TestRotatingLog(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "runtime.log")
	log, err := OpenRotatingLog(p, 64, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	for i := 0; i < 5; i++ {
		if _, err := log.Write([]byte(strings.Repeat("x", 40) + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(p + ".1"); err != nil {
		t.Fatalf("expected rotated backup .1: %v", err)
	}
}

func TestTerminalHubScrollbackAndLease(t *testing.T) {
	hub := NewTerminalHub()
	defer hub.CloseAll(context.Background())

	id, err := hub.Start(t.TempDir(), "/bin/sh", "client-a")
	if err != nil {
		t.Fatalf("Start PTY: %v", err)
	}
	if err := hub.Write(id, "client-a", "echo DAEMON_PTY_OK\n"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	// Another client cannot hijack without takeover=true.
	if err := hub.ClaimControl(id, "client-b", false); err == nil {
		t.Fatal("expected lease conflict for client-b without takeover")
	}
	// Client B can still read buffered scrollback (reconnect preview).
	var buf strings.Builder
	var off int64
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		chunk, next, _, _, _, err := hub.Read(id, off)
		if err != nil {
			t.Fatal(err)
		}
		if chunk != "" {
			if raw, err := base64.StdEncoding.DecodeString(chunk); err == nil {
				buf.Write(raw)
			}
		}
		off = next
		if strings.Contains(buf.String(), "DAEMON_PTY_OK") {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !strings.Contains(buf.String(), "DAEMON_PTY_OK") {
		t.Fatalf("scrollback missing output: %q", buf.String())
	}
	// Explicit takeover succeeds and transfers control.
	if err := hub.ClaimControl(id, "client-b", true); err != nil {
		t.Fatalf("takeover failed: %v", err)
	}
}
