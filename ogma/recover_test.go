package ogma

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// 上次退出时回合还在进行：重开后补上 turn.end，没做完的工具调用记为失败。
// 已经正常结束的会话不受影响，重连也不会再补一次。
func TestServeEndsInterruptedTurns(t *testing.T) {
	ctx := t.Context()
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	add := func(id, typ string, data any) {
		t.Helper()
		if _, err := st.Append(ctx, id, typ, data); err != nil {
			t.Fatal(err)
		}
	}
	message := func(role proto.Role, parts ...proto.Part) proto.Message {
		return proto.Message{Role: role, Parts: parts}
	}
	for _, id := range []string{"open", "ended"} {
		if err := st.CreateSession(ctx, store.Session{ID: id, Cwd: t.TempDir(), Mode: "ask"}); err != nil {
			t.Fatal(err)
		}
		add(id, proto.EventTurnStart, proto.TurnStart{Text: "hi"})
		add(id, proto.EventMessage, message(proto.User, proto.Part{Text: "hi"}))
	}
	add("ended", proto.EventTurnEnd, proto.TurnEnd{})
	add("open", proto.EventMessage, message(proto.Assistant, proto.Part{ToolCall: &proto.ToolCall{ID: "done", Name: "read"}}))
	add("open", proto.EventMessage, message(proto.User, proto.Part{ToolResult: &proto.ToolResult{CallID: "done", Name: "read", Content: "ok"}}))
	add("open", proto.EventMessage, message(proto.Assistant, proto.Part{ToolCall: &proto.ToolCall{ID: "cut", Name: "shell"}}))

	srv := New(Options{Store: st, Command: []string{"/usr/bin/false"}, Home: t.TempDir(), Stderr: io.Discard})
	defer srv.Close()
	// 就绪帧发出时补录已经完成，收到就断开。
	serve := func() {
		t.Helper()
		sctx, cancel := context.WithCancel(ctx)
		defer cancel()
		cmds, stop := io.Pipe()
		frames, out := io.Pipe()
		done := make(chan struct{})
		go func() {
			defer close(done)
			_ = srv.Serve(sctx, cmds, out)
		}()
		var f proto.Frame
		if err := json.NewDecoder(frames).Decode(&f); err != nil || f.Type != proto.FrameReady {
			t.Fatalf("first frame %q, %v", f.Type, err)
		}
		cancel()
		stop.Close()
		frames.Close()
		<-done
	}
	serve()
	serve()

	ends, err := st.Events(ctx, "open", 0, 0, proto.EventTurnEnd)
	if err != nil || len(ends) != 1 {
		t.Fatalf("open has %d turn ends, want 1 (%v)", len(ends), err)
	}
	if ends, _ := st.Events(ctx, "ended", 0, 0, proto.EventTurnEnd); len(ends) != 1 {
		t.Fatalf("ended has %d turn ends, want 1", len(ends))
	}

	// 只给没有结果的调用补上结果，而且排在 turn.end 之前。
	log, err := st.Events(ctx, "open", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	last := log[len(log)-2:]
	var m proto.Message
	if err := json.Unmarshal(last[0].Data, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Parts) != 1 || m.Parts[0].ToolResult == nil || m.Parts[0].ToolResult.CallID != "cut" || !m.Parts[0].ToolResult.IsError {
		t.Errorf("before the end: %s", last[0].Data)
	}
	if last[1].Type != proto.EventTurnEnd {
		t.Errorf("the log ends with %s", last[1].Type)
	}
}
