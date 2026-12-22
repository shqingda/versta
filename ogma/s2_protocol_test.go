package ogma

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestS2ExternalCodeRewindRefusesWithoutSnapshot(t *testing.T) {
	isoHome := t.TempDir()
	st, err := store.Open(filepath.Join(isoHome, "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	srv := New(Options{Store: st, Home: filepath.Join(isoHome, "ogma")})
	defer srv.Close()

	ctx := context.Background()
	x := store.Session{ID: "ext-1", Cwd: isoHome, Engine: "codex", Mode: "ask"}
	if err := st.CreateSession(ctx, x); err != nil {
		t.Fatal(err)
	}
	if err := srv.host.Record(ctx, x.ID, proto.EventTurnStart, proto.TurnStart{Text: "hi"}); err != nil {
		t.Fatal(err)
	}

	for _, action := range []string{"code", "both"} {
		if _, err := srv.rewindExternalSession(ctx, x, proto.Rewind{SessionID: x.ID, Action: action}); err == nil {
			t.Fatalf("expected explicit refusal for external rewind action=%q without snapshot", action)
		}
	}
}
