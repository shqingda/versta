package store

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestStore(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "versta.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSession(ctx, Session{ID: "s1", Cwd: "/w", Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
	s.CreateSession(ctx, Session{ID: "s2", Cwd: "/w", Mode: "auto"})

	// Concurrent appends get distinct, gapless seqs.
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if _, err := s.Append(ctx, "s1", "note", map[string]int{"i": i}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	s.Append(ctx, "s1", MessageEvent, proto.Text(proto.User, "hi"))
	s.Append(ctx, "s1", MessageEvent, proto.Message{Role: proto.Assistant, Parts: []proto.Part{{ToolCall: &proto.ToolCall{ID: "c", Name: "f", Args: []byte(`{}`)}}}})
	if rev, _ := s.Revision(ctx, "s1"); rev != 22 {
		t.Errorf("revision %d", rev)
	}
	evs, _ := s.Events(ctx, "s1", 18, 2)
	if len(evs) != 2 || evs[0].Seq != 19 || evs[1].Seq != 20 {
		t.Errorf("%+v", evs)
	}
	msgs, err := s.Messages(ctx, "s1")
	if err != nil || len(msgs) != 2 || msgs[0].PlainText() != "hi" || msgs[1].Parts[0].ToolCall.Name != "f" {
		t.Fatalf("%+v %v", msgs, err)
	}

	// The last appended-to session lists first, and settings persist.
	list, _ := s.Sessions(ctx)
	if len(list) != 2 || list[0].ID != "s1" {
		t.Errorf("%+v", list)
	}
	title, model := "Fix tests", "m"
	if _, err := s.PatchSession(ctx, "s2", SessionPatch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if x, err := s.PatchSession(ctx, "s2", SessionPatch{Model: &model}); err != nil || x.Title != title {
		t.Fatalf("one change undid another: %+v %v", x, err)
	}
	if ok, err := s.ReplaceTitle(ctx, "s2", "", "generated"); ok || err != nil {
		t.Errorf("a generated title replaced the user's: %v %v", ok, err)
	}
	if ok, err := s.ReplaceModel(ctx, Session{ID: "s2", Model: "older"}, "x"); ok || err != nil {
		t.Errorf("a picked model replaced the user's: %v %v", ok, err)
	}
	s.Close()

	s, _ = Open(path) // survives reopening
	defer s.Close()
	if x, _ := s.GetSession(ctx, "s2"); x.Title != "Fix tests" || x.Model != "m" || x.Mode != "auto" {
		t.Errorf("%+v", x)
	}
	if _, err := s.GetSession(ctx, "nope"); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
	s.DeleteSession(ctx, "s1")
	if evs, _ := s.Events(ctx, "s1", 0, 0); len(evs) != 0 {
		t.Error("events outlived their session")
	}

	s.PutReceipt(ctx, Receipt{ID: "r1", Method: "prompt", Status: "accepted"})
	s.PutReceipt(ctx, Receipt{ID: "r1", Method: "prompt", Status: "completed"})
	if r, _ := s.GetReceipt(ctx, "r1"); r.Status != "completed" {
		t.Error(r)
	}
}

func TestDraftVisibilityFromHistory(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "draft.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.CreateSession(ctx, Session{ID: "draft"}); err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{proto.EventSession, proto.EventTurnStart} {
		if _, err = db.Append(ctx, "draft", typ, struct{}{}); err != nil {
			t.Fatal(err)
		}
		list, err := db.Sessions(ctx)
		if err != nil || len(list) != 1 || list[0].Empty != (typ == proto.EventSession) {
			t.Fatalf("%s: %+v %v", typ, list, err)
		}
	}
}

// A prompt that waits its turn is kept over a restart, and its session has to
// be in the list for the user to find it.
func TestQueuedSessionIsNotEmpty(t *testing.T) {
	ctx := t.Context()
	db, err := Open(filepath.Join(t.TempDir(), "queued.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.CreateSession(ctx, Session{ID: "waits"}); err != nil {
		t.Fatal(err)
	}
	if err = db.Enqueue(ctx, "waits", PendingPrompt{ID: "p", Text: "hello"}); err != nil {
		t.Fatal(err)
	}
	if x, err := db.GetSession(ctx, "waits"); err != nil || x.Empty {
		t.Fatalf("%+v %v", x, err)
	}
}
