package ogma

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// 外部智能体收下提问之后，这一轮归内核，不归发起它的连接：断线后继续，
// 停止和关闭内核仍能结束它。收下之前断线则照旧取消，不能拖住旧连接。
func TestExternalTurnOutlivesConnection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		accept bool
		end    func(context.Context, *Server, string) error // 断线后怎样结束
	}{
		{"cancel", true, func(ctx context.Context, s *Server, id string) error { return s.cancel(ctx, id) }},
		{"close", true, func(_ context.Context, s *Server, _ string) error { return s.Close() }},
		{"not accepted", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, dir := t.Context(), t.TempDir()
			reply := ""
			if tc.accept {
				reply = `echo '{"id":3,"result":{"turn":{"id":"turn"}}}'`
			}
			path, asked := filepath.Join(dir, "codex"), filepath.Join(dir, "asked")
			script := `#!/bin/sh
while read -r line; do
  case "$line" in
  *'"method":"initialize"'*) echo '{"id":1,"result":{}}' ;;
  *'"method":"thread/start"'*) echo '{"id":2,"result":{"thread":{"id":"thread"}}}' ;;
  *'"method":"turn/start"'*) : > "` + asked + `"; ` + reply + ` ;;
  *'"method":"turn/interrupt"'*) echo '{"method":"turn/completed","params":{"threadId":"thread","turn":{"id":"turn","status":"interrupted"}}}' ;;
  esac
done
`
			if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			st, err := store.Open(filepath.Join(dir, "versta.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			srv := New(Options{Store: st, Command: []string{"/usr/bin/false"}, Home: dir, UserDir: dir, Stderr: io.Discard})
			defer srv.Close()
			if _, err := srv.host.SetSettings(ctx, proto.Settings{External: []proto.ExternalAgent{{ID: "codex", Enabled: true, Path: path}}}); err != nil {
				t.Fatal(err)
			}
			if err := st.CreateSession(ctx, store.Session{ID: "s", Cwd: dir, Mode: "ask", Engine: "codex"}); err != nil {
				t.Fatal(err)
			}

			conn, disconnect := context.WithCancel(ctx)
			defer disconnect()
			cmds, send := io.Pipe()
			frames, out := io.Pipe()
			served, answered := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(served)
				_ = srv.Serve(conn, cmds, out)
			}()
			go func() {
				dec := json.NewDecoder(frames)
				for {
					var f proto.Frame
					if dec.Decode(&f) != nil {
						return
					}
					if f.ID == "p" {
						close(answered)
					}
				}
			}()
			params, _ := json.Marshal(proto.Prompt{SessionID: "s", Text: "hi"})
			if err := json.NewEncoder(send).Encode(proto.Command{ID: "p", Method: proto.MethodPrompt, Params: params}); err != nil {
				t.Fatal(err)
			}
			wait := func(what string, done func() bool) {
				t.Helper()
				for deadline := time.Now().Add(10 * time.Second); !done(); time.Sleep(10 * time.Millisecond) {
					if time.Now().After(deadline) {
						t.Fatalf("timed out: %s", what)
					}
				}
			}
			closed := func(ch chan struct{}) func() bool {
				return func() bool {
					select {
					case <-ch:
						return true
					default:
						return false
					}
				}
			}
			ends := func() (out []proto.TurnEnd) {
				evs, err := st.Events(ctx, "s", 0, 0, proto.EventTurnEnd)
				if err != nil {
					t.Fatal(err)
				}
				for _, ev := range evs {
					var end proto.TurnEnd
					_ = json.Unmarshal(ev.Data, &end)
					out = append(out, end)
				}
				return out
			}
			if tc.accept {
				wait("prompt accepted", closed(answered))
			} else {
				wait("prompt sent", func() bool { _, err := os.Stat(asked); return err == nil })
			}

			disconnect()
			send.Close()
			frames.Close()
			wait("connection ends", closed(served))
			if !tc.accept {
				if got := ends(); len(got) != 1 || !strings.Contains(got[0].Error, "canceled") {
					t.Fatalf("turn ends %+v, want one cancelled", got)
				}
				return
			}
			time.Sleep(300 * time.Millisecond)
			if got := ends(); len(got) != 0 {
				t.Fatalf("turn ended with its connection: %+v", got)
			}
			if err := tc.end(ctx, srv, "s"); err != nil {
				t.Fatal(err)
			}
			wait("turn ends", func() bool { return len(ends()) > 0 })
			if got := ends(); len(got) != 1 || !got[0].Stopped {
				t.Fatalf("turn ends %+v, want one stopped", got)
			}
		})
	}
}
