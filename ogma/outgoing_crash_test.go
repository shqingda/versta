package ogma_test

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
	"github.com/shqingda/versta/view"
)

// The process that wrote the command ids is killed with SIGKILL. The next
// process looks the ids up and writes the results into the session. It does
// not send the commands again.
func TestOutgoingSurvivesKill(t *testing.T) {
	work := t.TempDir()
	dir := t.TempDir()
	db := filepath.Join(dir, "versta.db")
	ready := filepath.Join(dir, "ready")
	child := exec.Command(os.Args[0], "-test.run=^TestOutgoingCrashChild$", "-test.v")
	child.Env = append(os.Environ(),
		"VERSTA_OUTGOING_CHILD=1",
		"VERSTA_OUTGOING_DB="+db,
		"VERSTA_OUTGOING_DIR="+dir,
		"VERSTA_OUTGOING_WORK="+work,
		"VERSTA_OUTGOING_READY="+ready,
	)
	var out lockedBuffer
	child.Stdout, child.Stderr = &out, &out
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill() })
	exited := make(chan struct{})
	go func() { _ = child.Wait(); close(exited) }()

	deadline := time.Now().Add(20 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		select {
		case <-exited:
			t.Fatalf("child ended before it was ready:\n%s", out.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("child never got ready:\n%s", out.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := child.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatalf("kill: %v\n%s", err, out.String())
	}
	<-exited

	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv := ogma.New(ogma.Options{
		Store: st, Command: []string{"/usr/bin/false"}, Home: t.TempDir(), UserDir: t.TempDir(), Stderr: io.Discard,
	})
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	vs := view.NewStore(work, nil, nil)
	vs.SetOutgoingDir(dir)
	go vs.Serve(ctx, srv)

	var notes []proto.OutcomeNote
	waitUntil(t, 15*time.Second, "both outcomes in the session", func() bool {
		evs, err := st.Events(context.Background(), "s-out", 0, 0, proto.EventOutcome)
		if err != nil || len(evs) < 2 {
			return false
		}
		notes = notes[:0]
		for _, e := range evs {
			var n proto.OutcomeNote
			if json.Unmarshal(e.Data, &n) == nil {
				notes = append(notes, n)
			}
		}
		return len(notes) >= 2
	})
	got := map[string]string{}
	for _, n := range notes {
		got[n.ID] = n.Status
		if n.Text == "" || n.SessionID != "s-out" {
			t.Errorf("note %+v", n)
		}
	}
	if got["done-id"] != "completed" || got["missing-id"] != "uncertain" {
		t.Fatalf("outcomes %v", got)
	}
	starts, err := st.Events(context.Background(), "s-out", 0, 0, proto.EventTurnStart)
	if err != nil || len(starts) != 0 {
		t.Fatalf("a killed command was sent again: %d %v", len(starts), err)
	}
	waitUntil(t, 5*time.Second, "an empty journal", func() bool { return len(view.ReadOutgoing(dir)) == 0 })
}

// A command that was answered is not looked up at the next start, and says
// nothing in its session; nor does a broken file stop anything.
func TestAnsweredCommandsLeaveTheJournal(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.CreateSession(context.Background(), store.Session{ID: "s1", Cwd: dir, Mode: "ask", Title: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "outgoing.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(work func(*view.Versta)) {
		srv := ogma.New(ogma.Options{
			Store: st, Command: []string{"/usr/bin/false"}, Home: t.TempDir(), UserDir: t.TempDir(), Stderr: io.Discard,
		})
		defer srv.Close()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		vs := view.NewStore(dir, nil, nil)
		vs.SetOutgoingDir(dir)
		go vs.Serve(ctx, srv)
		work(view.NewService(vs))
	}
	run(func(v *view.Versta) {
		waitUntil(t, 10*time.Second, "the new title", func() bool {
			_ = v.Rename("s1", "new")
			x, err := st.GetSession(context.Background(), "s1")
			return err == nil && x.Title == "new"
		})
		waitUntil(t, 5*time.Second, "an empty journal", func() bool {
			b, _ := os.ReadFile(filepath.Join(dir, "outgoing.json"))
			return string(b) == "[]"
		})
	})
	run(func(*view.Versta) { time.Sleep(500 * time.Millisecond) })
	evs, err := st.Events(context.Background(), "s1", 0, 0, proto.EventOutcome)
	if err != nil || len(evs) != 0 {
		t.Fatalf("told about answered commands: %d %v", len(evs), err)
	}
}

func TestOutgoingCrashChild(t *testing.T) {
	if os.Getenv("VERSTA_OUTGOING_CHILD") != "1" {
		t.Skip("run by TestOutgoingSurvivesKill")
	}
	st, err := store.Open(os.Getenv("VERSTA_OUTGOING_DB"))
	if err != nil {
		t.Fatal(err)
	}
	work := os.Getenv("VERSTA_OUTGOING_WORK")
	if err := st.CreateSession(context.Background(), store.Session{ID: "s-out", Cwd: work, Mode: "ask"}); err != nil {
		t.Fatal(err)
	}
	if err := st.PutReceipt(context.Background(), store.Receipt{
		ID: "done-id", SessionID: "s-out", Method: proto.MethodCommit, Status: "completed",
	}); err != nil {
		t.Fatal(err)
	}
	// Flush before the parent kills this process. No body is written.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if err := view.WriteOutgoing(os.Getenv("VERSTA_OUTGOING_DIR"), []view.Outgoing{
		{ID: "done-id", Method: proto.MethodCommit, SessionID: "s-out"},
		{ID: "missing-id", Method: proto.MethodPrompt, SessionID: "s-out"},
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("VERSTA_OUTGOING_READY"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Hour)
}
