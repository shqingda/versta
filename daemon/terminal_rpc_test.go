package daemon

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func readAll(t *testing.T, sh *RemoteShell, want string) string {
	t.Helper()
	var buf strings.Builder
	var off int64
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, next, _, _, _ := sh.ReadSized(off)
		if raw, err := base64.StdEncoding.DecodeString(data); err == nil {
			buf.Write(raw)
		}
		off = next
		if strings.Contains(buf.String(), want) {
			return buf.String()
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no %q in %q", want, buf.String())
	return ""
}

// A terminal tab's shell lives in the background: a second window (a new
// client, as after ⌘Q and reopening) attaches by the same key and gets the
// same shell, its scrollback and the program still running in it.
func TestBackgroundTerminalSurvivesWindowAndReattaches(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sockDir, err := os.MkdirTemp("/tmp", "versta-t-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(sockDir)
	sock := filepath.Join(sockDir, "d.sock")
	srv := NewServer(sock, "1", &echoKernel{}, nil)
	hub := NewTerminalHub()
	srv.Terminals = hub
	if err := srv.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	work := t.TempDir()

	first := &TerminalClient{SocketPath: sock, Version: "1", ClientID: "window-1"}
	sh, created, err := first.Attach("proj#1", work, "/bin/sh")
	if err != nil || !created {
		t.Fatalf("attach: created=%v err=%v", created, err)
	}
	pidFile := filepath.Join(work, "pid")
	if err := sh.Write("echo BEFORE_QUIT; sleep 30 & echo $! > " + pidFile + "; wait\n"); err != nil {
		t.Fatal(err)
	}
	readAll(t, sh, "BEFORE_QUIT")
	first.Close() // the window quits

	second := &TerminalClient{SocketPath: sock, Version: "1", ClientID: "window-2"}
	again, created, err := second.Attach("proj#1", work, "/bin/sh")
	if err != nil || created {
		t.Fatalf("reattach started a new shell: created=%v err=%v", created, err)
	}
	readAll(t, again, "BEFORE_QUIT") // scrollback from offset 0
	busy := false
	for i := 0; i < 50 && !busy; i++ {
		busy = again.Busy()
		time.Sleep(40 * time.Millisecond)
	}
	if !busy {
		t.Fatal("the program in the shell did not survive the window")
	}
	if again.Directory(ctx) == "" {
		t.Fatal("no working directory")
	}
	// The new window holds control: input goes through.
	if err := again.Resize(100, 30); err != nil {
		t.Fatal(err)
	}

	// An idle orphan (a tab the window no longer has) is closed by Retain;
	// a busy one is kept.
	idle, _, err := second.Attach("gone#9", work, "/bin/sh")
	if err != nil {
		t.Fatal(err)
	}
	readAll(t, idle, "") // let it start
	time.Sleep(200 * time.Millisecond)
	if n, err := second.Retain([]string{}); err != nil || n != 1 {
		t.Fatalf("retain closed %d (%v), want only the idle orphan", n, err)
	}
	if hub.AliveCount() != 1 || hub.BusyCount() != 1 {
		t.Fatalf("alive=%d busy=%d", hub.AliveCount(), hub.BusyCount())
	}

	// Shutting the background down ends the shell and what runs in it,
	// and waits for it.
	raw, _ := os.ReadFile(pidFile)
	job, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	sctx, scancel := context.WithTimeout(ctx, 5*time.Second)
	defer scancel()
	if left := hub.CloseAll(sctx); len(left) != 0 {
		t.Fatalf("residue: %v", left)
	}
	if job > 0 {
		deadline := time.Now().Add(3 * time.Second)
		for syscall.Kill(job, 0) == nil && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
		if syscall.Kill(job, 0) == nil {
			_ = syscall.Kill(job, syscall.SIGKILL)
			t.Fatalf("job %d outlived the background's terminals", job)
		}
	}
}

func TestTerminalClientWithoutBackgroundFails(t *testing.T) {
	c := &TerminalClient{SocketPath: "/nonexistent/sock", Version: "1"}
	if _, _, err := c.Attach("k", "/", "/bin/sh"); err == nil {
		t.Fatal("attach to a missing background succeeded")
	}
}

// Hold a read reply until both control requests have completed. No dependency
// on shell startup time or the long poll's exact timeout.
func TestTerminalControlDuringRead(t *testing.T) {
	c := &TerminalClient{}
	defer c.Close()
	peer := func(ch *terminalConn) net.Conn {
		client, server := net.Pipe()
		ch.conn, ch.rd = client, bufio.NewReader(client)
		server.SetDeadline(time.Now().Add(2 * time.Second))
		return server
	}
	reader, control := peer(&c.reader), peer(&c.control)
	defer reader.Close()
	defer control.Close()
	sh := &RemoteShell{c: c, key: "tab"}
	done := make(chan bool, 1)
	go func() {
		_, _, exited, _, _ := sh.ReadSized(0)
		done <- exited
	}()
	expect := func(conn net.Conn, op string) {
		t.Helper()
		var req TerminalRequest
		if err := json.NewDecoder(conn).Decode(&req); err != nil || req.Op != op {
			t.Fatalf("waiting for %s: got %q, %v", op, req.Op, err)
		}
	}
	expect(reader, "read")
	result := make(chan error, 2)
	go func() {
		result <- sh.Resize(48, 24)
		result <- sh.Write("a")
	}()
	for _, op := range []string{"resize", "write"} {
		expect(control, op)
		if err := json.NewEncoder(control).Encode(TerminalReply{}); err != nil {
			t.Fatal(err)
		}
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}
	if err := json.NewEncoder(reader).Encode(TerminalReply{}); err != nil || <-done {
		t.Fatalf("pending read failed: %v", err)
	}
}

func TestTerminalInputTakesBackControlAndSize(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "versta-window-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sock := filepath.Join(dir, "d.sock")
	srv := NewServer(sock, "1", &echoKernel{}, nil)
	srv.Terminals = NewTerminalHub()
	if err := srv.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	defer srv.Terminals.CloseAll(ctx)
	attach := func(id string) *RemoteShell {
		c := &TerminalClient{SocketPath: sock, Version: "1", ClientID: id}
		t.Cleanup(c.Close)
		sh, _, err := c.Attach("tab", dir, "/bin/sh")
		if err != nil {
			t.Fatal(err)
		}
		return sh
	}
	a, b := attach("a"), attach("b")
	if err := b.Resize(103, 31); err != nil {
		t.Fatal(err)
	}
	if err := a.Resize(52, 24); err == nil {
		t.Fatal("passive resize took over")
	}
	if err := b.Write("stty size\n"); err != nil {
		t.Fatal(err)
	}
	readAll(t, b, "31 103")
	if err := a.Write("stty size\n"); err != nil {
		t.Fatal(err)
	}
	readAll(t, a, "24 52")
	if err := b.Write("echo back-$(stty size)\n"); err != nil {
		t.Fatal(err)
	}
	readAll(t, b, "back-31 103")
}

// The daemon may apply a write and disappear before returning its reply.
// The next connection must carry the next action, never that uncertain input.
func TestTerminalLostWriteReplyIsNotReplayed(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "versta-lost-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	sock := filepath.Join(dir, "d.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	c := &TerminalClient{SocketPath: sock, Version: "1", ClientID: "window"}
	defer c.Close()
	sh := &RemoteShell{c: c, key: "tab"}
	ops := make(chan string, 2)
	go func() {
		defer close(ops)
		for i := 0; i < 2; i++ {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
			dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
			var hello Handshake
			var req TerminalRequest
			if dec.Decode(&hello) != nil || enc.Encode(HandshakeReply{OK: true, Terminals: true}) != nil || dec.Decode(&req) != nil {
				conn.Close()
				return
			}
			ops <- req.Op
			if i == 1 {
				_ = enc.Encode(TerminalReply{})
			}
			conn.Close()
		}
	}()
	if err := sh.Write("run once\n"); err == nil {
		t.Fatal("lost write was reported successful")
	}
	if err := sh.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	if first, second := <-ops, <-ops; first != "write" || second != "resize" {
		t.Fatalf("unexpected requests %q then %q", first, second)
	}
}
