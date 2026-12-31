package store

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestRevisionCheckStorage(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "versta.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	q := proto.CommitTest{SessionID: "s", Cwd: "/w", PlanID: "p", Head: "abc", Command: "TOKEN=secret make test"}
	if err := db.CreateSession(ctx, Session{ID: q.SessionID, Cwd: q.Cwd}); err != nil {
		t.Fatal(err)
	}
	begin := func() []byte {
		t.Helper()
		token, err := db.BeginRevisionCheck(ctx, q.SessionID, q.Cwd)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	check := q.Check(true)
	if err := db.FinishRevisionCheck(ctx, begin(), check); err != nil {
		t.Fatal(err)
	}
	if raw, err := db.Setting(ctx, revisionCheckKey(q.SessionID)); err != nil || bytes.Contains(raw, []byte("secret")) {
		t.Fatalf("raw command retained, err=%v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := db.LastRevisionCheck(ctx, q.SessionID, q.Cwd)
	if err != nil || got == nil || *got != check || !got.Matches(q.Command) || got.Matches("make test") {
		t.Fatalf("restore: %+v %v", got, err)
	}
	old := begin()
	if got, err := db.LastRevisionCheck(ctx, q.SessionID, q.Cwd); err != nil || got != nil {
		t.Fatalf("a pending run showed a previous pass: %+v %v", got, err)
	}
	newer := begin()
	if err := db.FinishRevisionCheck(ctx, newer, q.Check(false)); err != nil {
		t.Fatal(err)
	}
	if err := db.FinishRevisionCheck(ctx, old, check); err == nil {
		t.Fatal("superseded run overwrote the latest result")
	}
	if got, err := db.LastRevisionCheck(ctx, q.SessionID, q.Cwd); err != nil || got == nil || got.Passed {
		t.Fatalf("expected a failure: %+v %v", got, err)
	}
	other := "/other"
	if _, err := db.PatchSession(ctx, q.SessionID, SessionPatch{Cwd: &other}); err != nil {
		t.Fatal(err)
	}
	if got, err := db.LastRevisionCheck(ctx, q.SessionID, other); err != nil || got != nil {
		t.Fatalf("carried to another workspace: %+v %v", got, err)
	}
	if _, err := db.BeginRevisionCheck(ctx, q.SessionID, q.Cwd); err == nil {
		t.Fatal("accepted a stale workspace")
	}
	if err := db.DeleteSession(ctx, q.SessionID); err != nil {
		t.Fatal(err)
	}
	if raw, err := db.Setting(ctx, revisionCheckKey(q.SessionID)); err != nil || raw != nil {
		t.Fatal("session retained a receipt")
	}
}
