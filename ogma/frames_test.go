package ogma

import (
	"bufio"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// A window that stops reading holds up neither the kernel nor other windows,
// and is cut off once too much waits for it.
func TestStuckWindowDoesNotStallKernel(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "versta-frames-*") // a socket's path is short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	st, err := store.Open(filepath.Join(dir, "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st, Command: []string{"/usr/bin/false"}, Home: dir, UserDir: dir, Stderr: io.Discard})
	defer s.Close()
	sock := filepath.Join(dir, "d.sock")
	d := daemon.NewServer(sock, "1", s, nil)
	if err := d.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	dial := func() (net.Conn, *bufio.Reader) {
		t.Helper()
		c, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		enc := json.NewEncoder(c)
		_ = enc.Encode(daemon.Handshake{Protocol: proto.Version, Version: "1", Role: "desktop"})
		_ = enc.Encode(proto.Command{ID: "x", Method: proto.MethodInitialize})
		rd := bufio.NewReader(c)
		for { // the answer comes once the connection hears events
			line, err := rd.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(line, `"response"`) {
				return c, rd
			}
		}
	}
	publish := func(n int) {
		t.Helper()
		text, done := strings.Repeat("x", 1024), make(chan struct{})
		go func() {
			defer close(done)
			for range n {
				s.host.Stream("bg", proto.EventTextDelta, proto.Delta{Text: text})
			}
			s.host.Stream("bg", "last", nil)
		}()
		select {
		case <-done:
		case <-time.After(20 * time.Second):
			t.Fatal("publishing waits for a window that does not read")
		}
	}

	stuck, stuckRd := dial()
	defer stuck.Close()
	good, rd := dial()
	defer good.Close()
	got := make(chan int, 1)
	go func() {
		n := 0
		for {
			line, err := rd.ReadString('\n')
			if err != nil || strings.Contains(line, `"last"`) {
				got <- n
				return
			}
			n++
		}
	}()
	publish(3000)
	select {
	case n := <-got:
		if n != 3000 {
			t.Fatalf("the other window got %d of 3000 events", n)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the other window is held up")
	}
	good.Close()

	publish(maxQueuedEvents/1024 + 1000)
	_ = stuck.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err := io.Copy(io.Discard, stuckRd); err != nil {
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			t.Fatal("the stuck window was not cut off")
		}
	}
}

// What was sent before the end still goes out, in order; nothing after it.
func TestFramesFlushOnFinish(t *testing.T) {
	r, w := io.Pipe()
	f := newFrameWriter(w, func() { t.Error("cut off") })
	ids := []string{"a", "b", "c"}
	for _, id := range ids {
		f.send(proto.Frame{Type: proto.FrameResponse, ID: id})
	}
	go func() { f.finish(t.Context()); w.Close() }()
	// Nothing is read yet, so finish has begun but cannot be done.
	for closed := false; !closed; time.Sleep(time.Millisecond) {
		f.mu.Lock()
		closed = f.closed
		f.mu.Unlock()
	}
	f.send(proto.Frame{Type: proto.FrameResponse, ID: "late"})
	dec := json.NewDecoder(r)
	for _, id := range ids {
		var got proto.Frame
		if err := dec.Decode(&got); err != nil || got.ID != id {
			t.Fatalf("got %q, %v, want %q", got.ID, err, id)
		}
	}
	if err := dec.Decode(&proto.Frame{}); err != io.EOF {
		t.Fatalf("after the end: %v", err)
	}
}
