package ogma_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

func TestOgmaIdleShutdownAndWakeup(t *testing.T) {
	cmd, ogmaHome := ogmaFixtureEnv(t)
	work := t.TempDir()
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	var stderr lockedBuffer
	srv := ogma.New(ogma.Options{
		UserDir:     t.TempDir(),
		Store:       st,
		Command:     cmd,
		Home:        ogmaHome,
		Cwd:         work,
		ExtraArgs:   []string{"--provider", "fixture", "--model", "m"},
		Stderr:      &stderr,
		IdleTimeout: 350 * time.Millisecond,
	})
	ctx, cancel := context.WithCancel(context.Background())
	cr, cw := io.Pipe()
	fr, fw := io.Pipe()
	go func() {
		_ = srv.Serve(ctx, cr, fw)
		_ = fw.Close()
	}()

	var mu sync.Mutex
	pending := map[string]chan proto.Frame{}
	events := []proto.Event{}
	ready := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(fr)
		sc.Buffer(nil, proto.MaxLine)
		for sc.Scan() {
			var f proto.Frame
			if json.Unmarshal(sc.Bytes(), &f) != nil {
				continue
			}
			switch f.Type {
			case proto.FrameReady:
				close(ready)
			case proto.FrameResponse:
				mu.Lock()
				ch := pending[f.ID]
				delete(pending, f.ID)
				mu.Unlock()
				if ch != nil {
					ch <- f
				}
			case proto.FrameEvent:
				if f.Event != nil {
					mu.Lock()
					events = append(events, *f.Event)
					mu.Unlock()
				}
			}
		}
	}()
	t.Cleanup(func() {
		cancel()
		_ = cw.Close()
		_ = srv.Close()
		_ = st.Close()
		if t.Failed() && stderr.String() != "" {
			t.Logf("ogma stderr:\n%s", stderr.String())
		}
	})
	<-ready

	next := 0
	call := func(method string, params, out any) {
		t.Helper()
		next++
		id := "idle-" + string(rune('a'+next))
		ch := make(chan proto.Frame, 1)
		mu.Lock()
		pending[id] = ch
		mu.Unlock()
		var raw json.RawMessage
		if params != nil {
			raw, _ = json.Marshal(params)
		}
		b, _ := json.Marshal(proto.Command{ID: id, Method: method, Params: raw, Receipt: true})
		_, _ = cw.Write(append(b, '\n'))
		select {
		case f := <-ch:
			if f.Error != nil {
				t.Fatalf("%s: %s", method, f.Error)
			}
			if out != nil && len(f.Result) > 0 {
				_ = json.Unmarshal(f.Result, out)
			}
		case <-time.After(15 * time.Second):
			t.Fatalf("%s timed out", method)
		}
	}
	count := func(sid, typ string) int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, e := range events {
			if e.SessionID == sid && e.Type == typ {
				n++
			}
		}
		return n
	}

	var sess proto.Session
	call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work}, &sess)
	call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "before sleep"}, nil)
	waitUntil(t, 15*time.Second, "first turn ended", func() bool {
		return count(sess.ID, proto.EventTurnEnd) >= 1
	})
	pid1 := srv.AgentPID()
	if pid1 <= 0 {
		t.Fatalf("expected active PID, got %d", pid1)
	}

	// Wait for idle shutdown.
	waitUntil(t, 5*time.Second, "Ogma exited on idle", func() bool {
		return srv.AgentPID() == 0 && syscall.Kill(pid1, 0) != nil
	})

	// Next prompt wakes Ogma up in a fresh PID and resumes the session.
	call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "after wakeup"}, nil)
	waitUntil(t, 15*time.Second, "wakeup turn ended", func() bool {
		return count(sess.ID, proto.EventTurnEnd) >= 2
	})
	pid2 := srv.AgentPID()
	if pid2 <= 0 || pid2 == pid1 {
		t.Fatalf("expected new PID after wakeup, got %d (old %d)", pid2, pid1)
	}
	var page proto.EventPage
	call(proto.MethodEvents, proto.EventsQuery{SessionID: sess.ID}, &page)
	allJSON, _ := json.Marshal(page.Events)
	if !strings.Contains(string(allJSON), "echo: after wakeup") {
		t.Fatalf("expected resumed reply after wakeup, events: %s", allJSON)
	}
}
