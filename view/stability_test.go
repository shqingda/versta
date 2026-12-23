package view

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func TestAuditFiles(t *testing.T) {
	s := composing(t)
	v := NewService(s)
	go func() {
		for f := range s.jobs {
			f()
		}
	}()
	defer close(s.jobs)

	d := t.TempDir()
	p := filepath.Join(d, "ok")
	if err := os.WriteFile(p, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	paths, err := v.attachPaths(s.c.Current, d, []string{p, p + "missing"})
	if err == nil {
		t.Errorf("missing file succeeded paths=%v attached=%d", paths, len(s.c.DraftImages))
	} else if !strings.Contains(err.Error(), locales.AttachmentMissing()) {
		t.Errorf("expected localized AttachmentMissing error, got %q", err.Error())
	}

	// Inner directory named "..notes" inside cwd MUST stay relative (not treated as parent traversal).
	dotNotes := filepath.Join(d, "..notes")
	if err := os.Mkdir(dotNotes, 0o755); err != nil {
		t.Fatal(err)
	}
	mention, err := v.attachPaths(s.c.Current, d, []string{dotNotes})
	if err != nil || len(mention) != 1 || mention[0] != "..notes" {
		t.Fatalf("inner ..notes dir: mention=%v err=%v", mention, err)
	}

	old := s.c.Current
	s.c.Current = &proto.Session{ID: "s"}
	if v.commitAttachments(old, []proto.Image{{Name: "stale"}}) == nil {
		t.Fatal("stale session binding accepted")
	}

	s.call(func() { s.c.DraftImages = nil })
	var cur *proto.Session
	s.call(func() { cur = s.c.Current })
	go func() {
		select {
		case <-t.Context().Done():
			return
		case cmds := <-s.out:
			cmd := cmds[0]
			s.call(func() { s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID}) })
		}
	}()
	if err := v.commitAttachments(cur, []proto.Image{{Data: make([]byte, maxAttached)}}); err != nil {
		t.Fatal(err)
	}
	if v.commitAttachments(cur, []proto.Image{{Data: []byte{1}}}) == nil {
		t.Fatal("over limit attachment accepted")
	}
}

func TestAuditCache(t *testing.T) {
	s := composing(t)
	s.c.Accounts = []proto.Account{{ID: "a", Email: "audit@example.invalid", Provider: "openai"}}
	path := filepath.Join(t.TempDir(), "cache")
	key := s.quotaKey("a")
	if err := os.WriteFile(path, []byte(`{"`+key+`":null}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.InitQuotaCache(path)
	s.restoreQuota("a")
	if q := s.c.Quota("a"); q != nil {
		t.Errorf("null restored pct=%v status=%q", q.RemainingPct, q.Status)
	}
	s.quotaPath = filepath.Join(path, "bad")
	s.c.Accounts[0].Quota = nil
	s.c.Current.Account = "a"
	cmd := s.readQuota(true)[0]
	b, _ := json.Marshal(proto.AccountQuota{RemainingPct: 78})
	s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: b})
	if s.c.Quota("a").RemainingPct != 78 {
		t.Fatal("lost reading on write failure")
	}
}

func TestAuditOfflineAndReconnectCanEdit(t *testing.T) {
	s := composing(t)
	for _, phase := range []client.Phase{client.Disconnected, client.Starting, client.Handshaking, client.Syncing} {
		s.c.Phase = phase
		comp := s.composer()
		if !comp.CanEdit || comp.CanSend {
			t.Errorf("phase %s with bound session: CanEdit=%v CanSend=%v", phase, comp.CanEdit, comp.CanSend)
		}
	}
	// Unbound workspace that is Ready with non-empty Cwd must allow editing too.
	s.c.Current = nil
	s.c.Phase = client.Ready
	if comp := s.composer(); !comp.CanEdit || !comp.CanSend {
		t.Errorf("ready unbound with cwd: CanEdit=%v CanSend=%v", comp.CanEdit, comp.CanSend)
	}
	s.c.Cwd = ""
	if comp := s.composer(); comp.CanEdit || comp.CanSend {
		t.Errorf("ready unbound without cwd: CanEdit=%v CanSend=%v", comp.CanEdit, comp.CanSend)
	}
}

func TestAuditANSI(t *testing.T) {
	s := composing(t)
	var p proto.Plan
	if err := json.Unmarshal([]byte(`{"id":"p","approved":true,"steps":[{"text":"step","status":"completed","evidence":{"tools":[{"name":"terminal_read","status":"completed","preview":"\u001b[0m测试"}]}}]}`), &p); err != nil {
		t.Fatal(err)
	}
	s.c.Plan = &p
	var v View
	s.projectPlan(&v)
	if strings.Contains(v.Items[0].Detail, "\x1b") {
		t.Errorf("raw=%q", v.Items[0].Detail)
	}
}

func TestAuditRejectedPrompt(t *testing.T) {
	s := composing(t)
	v := NewService(s)
	go func() {
		for f := range s.jobs {
			f()
		}
	}()
	defer close(s.jobs)

	s.c.DraftImages = []proto.Image{{Name: "a", Data: []byte{1}}}
	done := make(chan error, 1)
	go func() { done <- v.Submit("s", "sent") }()
	cmd := (<-s.out)[0]
	select {
	case <-done:
		t.Fatal("returned before rejection")
	default:
	}
	s.call(func() {
		s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Error: proto.Errorf("busy", "rejected")})
	})
	if <-done == nil {
		t.Error("lost rejection")
	}
	if len(s.c.DraftImages) == 0 {
		t.Error("attachments cleared despite rejection")
	}
}

func TestComposerActionWaitsForShellApprovalAndClearsOnClosedPipe(t *testing.T) {
	s := composing(t)
	v := NewService(s)
	go func() {
		for f := range s.jobs {
			f()
		}
	}()
	defer close(s.jobs)

	// 1. !shell via Submit waits for MethodShell ACK.
	done := make(chan error, 1)
	go func() { done <- v.Submit("s", "!echo hi") }()
	cmd := (<-s.out)[0]
	if cmd.Method != proto.MethodShell {
		t.Fatalf("expected MethodShell, got %s", cmd.Method)
	}
	select {
	case <-done:
		t.Fatal("Submit(!shell) returned before kernel ACK")
	default:
	}
	s.call(func() { s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID}) })
	if err := <-done; err != nil {
		t.Fatalf("Submit(!shell) failed: %v", err)
	}

	// 2. Approval reply via Submit waits for MethodApprovalRespond ACK.
	s.call(func() { s.c.Approvals = []proto.Approval{{ID: "ap1", Kind: "question"}} })
	go func() { done <- v.Submit("s", "yes") }()
	cmd = (<-s.out)[0]
	if cmd.Method != proto.MethodApprovalRespond {
		t.Fatalf("expected MethodApprovalRespond, got %s", cmd.Method)
	}
	select {
	case <-done:
		t.Fatal("Submit(approval) returned before kernel ACK")
	default:
	}
	s.call(func() { s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID}) })
	if err := <-done; err != nil {
		t.Fatalf("Submit(approval) failed: %v", err)
	}

	// 3. Pipe closing mid-flight returns uncertain error and clears composerWrites[id].
	closed := make(chan struct{})
	s.call(func() {
		s.c.Approvals = nil
		s.outClosed = closed
	})
	go func() { done <- v.Prompt("s", "in-flight") }()
	cmd = (<-s.out)[0]
	close(closed)
	err := <-done
	var pe *proto.Error
	if !errors.As(err, &pe) || pe.Code != "uncertain" || !strings.Contains(pe.Message, cmd.ID) {
		t.Fatalf("expected uncertain error for closed pipe, got %v", err)
	}
	// Wait for loop to process queued cleanup; CanSend must not remain stuck false.
	var stuck bool
	s.call(func() { stuck = s.composerWrites["s"] != 0 })
	if stuck {
		t.Fatal("composerWrites[s] stayed stuck after closed pipe")
	}
}

func TestResolvedSendProjectionAndDismiss(t *testing.T) {
	s := composing(t)
	v := NewService(s)
	go func() {
		for f := range s.jobs {
			f()
		}
	}()
	defer close(s.jobs)

	s.call(func() {
		s.c.ResolvedSends = []client.ResolvedSend{
			{ID: "cmd-9", SessionID: "s", Method: proto.MethodPrompt, Status: "completed", Text: "hello"},
		}
	})
	var comp ComposerView
	s.call(func() { comp = s.composer() })
	if comp.ResolvedSend == nil || comp.ResolvedSend.ID != "cmd-9" || comp.ResolvedSend.Status != "completed" || comp.ResolvedSend.Text != "hello" {
		t.Fatalf("unexpected ResolvedSend: %+v", comp.ResolvedSend)
	}
	if err := v.DismissSendResolution("cmd-9"); err != nil {
		t.Fatal(err)
	}
	s.call(func() { comp = s.composer() })
	if comp.ResolvedSend != nil {
		t.Fatalf("ResolvedSend not dismissed: %+v", comp.ResolvedSend)
	}
}

func TestExitStateUnsavedDrafts(t *testing.T) {
	s := composing(t)
	v := NewService(s)
	go func() {
		for f := range s.jobs {
			f()
		}
	}()
	defer close(s.jobs)

	if err := v.SetPendingDrafts(2); err != nil {
		t.Fatal(err)
	}
	e := s.ExitState()
	if e.UnsavedDrafts != 2 || !e.Blocked() {
		t.Fatalf("expected ExitState with 2 unsaved drafts blocked, got %+v", e)
	}
	if err := v.SetPendingDrafts(0); err != nil {
		t.Fatal(err)
	}
	e = s.ExitState()
	if e.UnsavedDrafts != 0 || e.Blocked() {
		t.Fatalf("expected unblocked ExitState, got %+v", e)
	}
}

func TestNonTerminalToolsPreserveRawContentInDisplayAndToolOutput(t *testing.T) {
	s := composing(t)
	v := NewService(s)
	go func() {
		for f := range s.jobs {
			f()
		}
	}()
	defer close(s.jobs)

	rawFile := "const esc = \"\x1b[31m\";\r\nfoo\bbar"
	rawShell := "\x1b[32mPASS\x1b[0m\r\n10%\r20%"
	s.call(func() {
		s.c.Entries = []*client.Entry{
			{Key: 10, Role: client.Tool, Text: "read_file", Detail: "a.go", Output: rawFile, Done: true, CallID: "r1"},
			{Key: 11, Role: client.Tool, Text: "shell", Detail: "go test", Output: rawShell, Done: true, CallID: "s1"},
		}
	})

	readTC := toolCall(s.c.Entries[0])
	if len(readTC.Content) != 1 || readTC.Content[0].Text != rawFile {
		t.Fatalf("read_file display was corrupted: got %q, want %q", readTC.Content[0].Text, rawFile)
	}
	shellTC := toolCall(s.c.Entries[1])
	if len(shellTC.Content) != 1 || shellTC.Content[0].Text != "PASS\n20%" {
		t.Fatalf("shell display was not cleaned: got %q", shellTC.Content[0].Text)
	}

	gotRead, err := v.ToolOutput("s", 10)
	if err != nil || gotRead != rawFile {
		t.Fatalf("ToolOutput(read_file) = %q (%v), want verbatim %q", gotRead, err, rawFile)
	}
	gotShell, err := v.ToolOutput("s", 11)
	if err != nil || gotShell != "PASS\n20%" {
		t.Fatalf("ToolOutput(shell) = %q (%v), want cleaned %q", gotShell, err, "PASS\n20%")
	}
}

func TestAuditAtomic(t *testing.T) {
	s := composing(t)
	s.c.Accounts = []proto.Account{{ID: "a", Email: "a@example.invalid"}}
	p := filepath.Join(t.TempDir(), "q")
	s.InitQuotaCache(p)
	s.c.QuotaRead("a", proto.AccountQuota{RemainingPct: 10})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 150; i++ {
			s.c.QuotaRead("a", proto.AccountQuota{RemainingPct: i % 100})
		}
	}()
	for i := 0; i < 500; i++ {
		b, e := os.ReadFile(p)
		if e != nil || !json.Valid(b) {
			t.Fatal("partial read")
		}
	}
	<-done
}

func TestAuditAck(t *testing.T) {
	s := composing(t)
	v := NewService(s)
	go func() {
		for f := range s.jobs {
			f()
		}
	}()
	defer close(s.jobs)

	for _, kind := range []string{"ok", "conflict", "disconnect"} {
		done := make(chan error, 1)
		go func() {
			_, e := v.SetDraft(t.Context(), "s", kind, s.c.DraftBase("s"), "")
			done <- e
		}()
		cmd := (<-s.out)[0]
		select {
		case <-done:
			t.Fatal("early success")
		default:
		}
		s.call(func() {
			f := proto.Frame{Type: proto.FrameResponse, ID: cmd.ID}
			switch kind {
			case "disconnect":
				s.c.Disconnected(nil)
				return
			case "conflict":
				f.Error = proto.Errorf("draft_conflict", "conflict")
			}
			s.c.Receive(f)
		})
		if e := <-done; (kind == "ok") != (e == nil) || s.c.DraftBase("s") != proto.DraftRevision([]byte("ok")) {
			t.Fatal(kind, e)
		}
	}
}

func TestAuditFastChange(t *testing.T) {
	s := composing(t)
	s.c.Current.Engine = "codex"
	a := s.readQuota(false)[0]
	s.c.Current.Engine = "grok"
	b := s.readQuota(false)[0]
	s.c.Current.Engine = "codex"
	if len(s.readQuota(true)) != 0 {
		t.Fatal("duplicate quota read")
	}
	for i, r := range []proto.Command{b, a} {
		data, _ := json.Marshal(proto.AccountQuota{RemainingPct: 10 + i})
		s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: r.ID, Result: data})
	}
	if *s.appView().Quota.Percent != 11 {
		t.Fatal("wrong quota source")
	}
}

func TestTerminalDisplay(t *testing.T) {
	for raw, want := range map[string]string{
		"\x1b[0m中文🎉\r\n[0m":  "中文🎉\n[0m",
		"10%\r20%":           "20%",
		"a界\bx":              "ax",
		"\x1b]0;title\x07ok": "ok",
		"abc\x1b[3":          "abc",
	} {
		if got := terminalText(raw); got != want {
			t.Errorf("%q -> %q want %q", raw, got, want)
		}
	}
}

func TestNoFinalReply(t *testing.T) {
	s := composing(t)
	s.c.Turns = []client.Turn{{Seq: 1, Done: true}}
	s.c.Entries = []*client.Entry{
		{Role: client.User, Turn: 0},
		{Role: client.Tool, Turn: 0, Done: true, Text: "shell", Key: 1},
	}
	check := func(want bool) {
		t.Helper()
		for _, it := range s.items() {
			if it.ID == "no-reply:1" {
				if !want || it.Parent != "" || it.Detail != "continue" || it.Tone != ToneWarn {
					t.Fatalf("unexpected no-reply item: %+v", it)
				}
				return
			}
		}
		if want {
			t.Fatal("missing no-reply notice")
		}
	}
	check(true)
	s.c.Entries = append(s.c.Entries, &client.Entry{Role: client.Notice, Turn: 0, Note: "limit", Key: 2})
	check(false)
	s.c.Entries[2] = &client.Entry{Role: client.Assistant, Turn: 0, Text: "done", Key: 2, Done: true}
	check(false)
}
