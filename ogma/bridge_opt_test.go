package ogma

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestOgmaTokensCacheFields(t *testing.T) {
	meta := acp.Meta{
		OgmaMetaKey: map[string]any{
			"tokens": map[string]any{
				"input":      float64(1200),
				"output":     float64(340),
				"cacheRead":  float64(900),
				"cacheWrite": float64(150),
			},
		},
	}
	u, ok := ogmaTokens(meta)
	if !ok {
		t.Fatal("expected ok")
	}
	if u.Input != 1200 || u.Output != 340 || u.CacheRead != 900 || u.CacheWrite != 150 {
		t.Fatalf("unexpected usage: %+v", u)
	}

	// Backwards compatible when cache fields are omitted.
	legacy := acp.Meta{
		OgmaMetaKey: map[string]any{
			"tokens": map[string]any{
				"input":  float64(50),
				"output": float64(10),
			},
		},
	}
	u2, ok := ogmaTokens(legacy)
	if !ok || u2.Input != 50 || u2.Output != 10 || u2.CacheRead != 0 || u2.CacheWrite != 0 {
		t.Fatalf("unexpected legacy usage: %+v ok=%v", u2, ok)
	}
}

func TestSideChunkStreamingAndCancel(t *testing.T) {
	c := client.New("/tmp")
	c.Phase = client.Ready
	c.Current = &proto.Session{ID: "s1"}
	cmds, err := c.SideAsk("what is this?")
	if err != nil || len(cmds) != 1 {
		t.Fatalf("SideAsk: cmds=%v err=%v", cmds, err)
	}
	if !c.SidePending || c.SideID == "" {
		t.Fatalf("expected pending side ask with ID, got %+v", c.SideID)
	}

	// Simulate two streamed chunks matching c.SideID and one stale chunk.
	for _, ch := range []proto.SideChunk{
		{QuestionID: c.SideID, Text: "Hello "},
		{QuestionID: "other-id", Text: "IGNORED"},
		{QuestionID: c.SideID, Text: "world!"},
	} {
		raw, _ := json.Marshal(ch)
		_ = c.Receive(proto.Frame{
			Type:  proto.FrameEvent,
			Event: &proto.Event{SessionID: "s1", Type: proto.EventSideChunk, Data: raw},
		})
	}
	if c.SideAnswer != "Hello world!" {
		t.Fatalf("SideAnswer = %q, want %q", c.SideAnswer, "Hello world!")
	}

	// Dismissing while pending emits side.cancel and clears client state.
	cancelCmds := c.DismissSide()
	if len(cancelCmds) != 1 || cancelCmds[0].Method != proto.MethodSideCancel {
		t.Fatalf("expected side.cancel command, got %+v", cancelCmds)
	}
	if c.SidePending || c.SideAnswer != "" || c.SideID != "" {
		t.Fatalf("expected cleared side state")
	}

	// Server cancelSideAsk cancels registered context.
	s := New(Options{})
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.sideCancel["s1"] = &cancel
	s.mu.Unlock()
	s.cancelSideAsk("s1")
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("expected sideAsk context to be cancelled")
	}
}

func TestEvictIdleOgmaSessions(t *testing.T) {
	s := New(Options{})
	base := time.Now().Add(-time.Hour)
	for i := 0; i < maxOpenOgmaSessions+3; i++ {
		id := string(rune('a' + i))
		ls := &liveSession{
			verstaID: id,
			ogmaID:   acp.SessionID("ogma-" + id),
			lastUsed: base.Add(time.Duration(i) * time.Minute),
		}
		if i == 0 {
			ls.running = true // oldest is busy -> must NOT be evicted
		}
		s.byVersta[id] = ls
		s.byOgma[ls.ogmaID] = ls
	}
	s.mu.Lock()
	evicted := s.evictIdleOgmaLocked("k")
	s.mu.Unlock()
	if len(evicted) != 3 {
		t.Fatalf("evicted = %v, want 3 sessions", evicted)
	}
	if len(s.byVersta) != maxOpenOgmaSessions {
		t.Fatalf("len(byVersta) = %d, want %d", len(s.byVersta), maxOpenOgmaSessions)
	}
	if s.byVersta["a"] == nil {
		t.Fatal("busy session 'a' must not be evicted")
	}
	if s.byVersta["b"] != nil || s.byVersta["c"] != nil || s.byVersta["d"] != nil {
		t.Fatal("oldest idle sessions b, c, d should have been evicted")
	}
}
