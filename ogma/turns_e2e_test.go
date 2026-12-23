package ogma_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// turn runs a prompt to its end, allowing what it asks for, and returns the
// seq of its turn.
func (h *rpcHarness) turn(sid, text string) int64 {
	h.t.Helper()
	ends, asked := h.countEvents(sid, proto.EventTurnEnd), h.countEvents(sid, proto.EventApprovalRequest)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: text}, nil)
	waitUntil(h.t, 15*time.Second, "the end of "+text, func() bool {
		if h.countEvents(sid, proto.EventApprovalRequest) > asked {
			asked++
			h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sid, ApprovalID: h.asked(sid).ID, Allow: true}, nil)
		}
		return h.countEvents(sid, proto.EventTurnEnd) > ends
	})
	e, _ := h.lastEvent(sid, proto.EventTurnStart)
	return e.Seq
}

func (h *rpcHarness) asked(sid string) proto.Approval {
	h.t.Helper()
	e, ok := h.lastEvent(sid, proto.EventApprovalRequest)
	if !ok {
		h.t.Fatal("nothing was asked")
	}
	var a proto.Approval
	_ = json.Unmarshal(e.Data, &a)
	return a
}

func (h *rpcHarness) session(work string) proto.Session {
	h.t.Helper()
	var x proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work}, &x)
	return x
}

func holds(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || string(b) != want {
		t.Fatalf("%s holds %q (%v), want %q", filepath.Base(path), b, err, want)
	}
}

func TestChangesOfOneTurn(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.session(work).ID
	a, b := filepath.Join(work, "a.txt"), filepath.Join(work, "b.txt")

	first := h.turn(sid, "write a.txt one")
	h.turn(sid, "nothing to write")
	second := h.turn(sid, "write b.txt two")
	third := h.turn(sid, "edit a.txt one three")

	list := func() (out []proto.ChangeTurn) {
		h.t.Helper()
		h.call(proto.MethodChangesList, proto.SessionRef{SessionID: sid}, &out)
		return out
	}
	turns := list()
	if len(turns) != 3 || turns[0].TurnSeq != first || turns[1].TurnSeq != second || turns[2].TurnSeq != third {
		t.Fatalf("changes of turns %d, %d, %d: %+v", first, second, third, turns)
	}
	if f := turns[2].Files; len(f) != 1 || f[0].Added != 1 || f[0].Removed != 1 {
		t.Errorf("the edit counts as %+v", f)
	}
	at := turns[0].Files[0].Path

	var d proto.ChangeDiff
	h.call(proto.MethodChangesDiff, proto.ChangeQuery{SessionID: sid, TurnSeq: third, Path: at}, &d)
	if d.Before == nil || *d.Before != "one\n" || *d.After != "three\n" {
		t.Errorf("diff %+v", d)
	}

	// An earlier turn's edit that another went over stays, and says so.
	var res proto.ChangeResult
	h.call(proto.MethodChangesRevert, proto.ChangeQuery{SessionID: sid, TurnSeq: first}, &res)
	if len(res.Conflicts) != 1 || len(res.Paths) != 0 {
		t.Errorf("reverting what changed since: %+v", res)
	}
	if h.countEvents(sid, proto.EventChangesReverted) != 0 {
		t.Error("the log has a revert that did nothing")
	}
	holds(t, a, "three\n")

	// Only the named turn goes back, and it may go back and forth.
	for range 2 {
		h.call(proto.MethodChangesRevert, proto.ChangeQuery{SessionID: sid, TurnSeq: third}, &res)
		holds(t, a, "one\n")
		holds(t, b, "two\n")
		h.call(proto.MethodChangesRedo, proto.ChangeQuery{SessionID: sid, TurnSeq: third}, &res)
		holds(t, a, "three\n")
	}
	if got := list(); len(got) != 3 || got[2].TurnSeq != third {
		t.Errorf("after redoing: %+v", got)
	}
	if _, err := h.try(proto.MethodChangesRevert, proto.ChangeQuery{SessionID: sid, Path: at}, nil); err == nil || err.Code != "bad_request" {
		t.Errorf("reverting no turn in particular: %v", err)
	}

	// A hunk, then the rest of its turn.
	if err := os.WriteFile(b, []byte("1\n2\n3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fourth := h.turn(sid, "edit b.txt 2 two")
	at = filepath.Join(filepath.Dir(at), "b.txt")
	h.call(proto.MethodChangesRevertHunk, proto.HunkQuery{
		ChangeQuery: proto.ChangeQuery{SessionID: sid, TurnSeq: fourth, Path: at}, OldStart: 2, OldLen: 1, NewStart: 2, NewLen: 1,
	}, &res)
	holds(t, b, "1\n2\n3\n")
	if h.countEvents(sid, proto.EventChangesPatched) != 1 {
		t.Error("the log has no word of the hunk")
	}
	// It comes back, and goes again.
	hunk := proto.ChangeQuery{SessionID: sid, TurnSeq: fourth, Path: at}
	h.call(proto.MethodChangesRedoHunk, hunk, &res)
	holds(t, b, "1\ntwo\n3\n")
	h.call(proto.MethodChangesRevertHunk, proto.HunkQuery{ChangeQuery: hunk, OldStart: 2, OldLen: 1, NewStart: 2, NewLen: 1}, &res)
	holds(t, b, "1\n2\n3\n")

	// Compacting keeps what earlier turns did in reach.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Compact: true}, nil)
	h.call(proto.MethodChangesRevert, proto.ChangeQuery{SessionID: sid, TurnSeq: third}, &res)
	holds(t, a, "one\n")
}

func TestReceiptsTellWhatBecameOfCommands(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	receipt := func(id string) (r proto.Receipt) {
		t.Helper()
		h.call(proto.MethodReceipt, proto.ReceiptRef{ID: id}, &r)
		return r
	}
	var x proto.Session
	id, _ := h.try(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work}, &x)
	if r := receipt(id); r.Status != "completed" || r.Method != proto.MethodSessionCreate {
		t.Errorf("a command that went well: %+v", r)
	}
	id, err := h.try(proto.MethodChangesRevert, proto.ChangeQuery{SessionID: x.ID, TurnSeq: 99}, nil)
	if r := receipt(id); err == nil || r.Status != "failed" || r.Error != err.Message {
		t.Errorf("a command that failed with %v: %+v", err, r)
	}
	if r := receipt("never-sent"); r.Status != "unknown" {
		t.Errorf("a command never sent: %+v", r)
	}
}

func TestRewindFindsItsPrompt(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.session(work).ID
	a := filepath.Join(work, "a.txt")

	h.turn(sid, "write a.txt one")
	h.turn(sid, "fail")
	mid := h.turn(sid, "edit a.txt one two")
	h.turn(sid, "last")

	// A conflict leaves both the file and the conversation.
	if err := os.WriteFile(a, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var res proto.RewindResult
	h.call(proto.MethodRewind, proto.Rewind{SessionID: sid, TurnSeq: mid, Action: "both"}, &res)
	if len(res.Conflicts) != 1 {
		t.Fatalf("rewinding over a changed file: %+v", res)
	}
	starts := func() (out []string) {
		var page proto.EventPage
		h.call(proto.MethodEvents, proto.EventsQuery{SessionID: sid}, &page)
		for _, e := range page.Events {
			if e.Type == proto.EventTurnStart {
				var s proto.TurnStart
				_ = json.Unmarshal(e.Data, &s)
				out = append(out, s.Text)
			}
		}
		return out
	}
	if got := starts(); len(got) != 4 {
		t.Fatalf("a conflict dropped turns: %v", got)
	}

	if err := os.WriteFile(a, []byte("two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.call(proto.MethodRewind, proto.Rewind{SessionID: sid, TurnSeq: mid, Action: "both"}, &res)
	if res.Prompt != "edit a.txt one two" || len(res.Paths) != 1 {
		t.Errorf("rewound to %+v", res)
	}
	holds(t, a, "one\n")
	if got := starts(); !slices.Equal(got, []string{"write a.txt one", "fail"}) {
		t.Errorf("turns left: %v", got)
	}
	h.turn(sid, "and on")

	if _, err := h.try(proto.MethodRewind, proto.Rewind{SessionID: sid, TurnSeq: 9999, Action: "both"}, nil); err == nil {
		t.Error("rewound to a turn there is not")
	}
}

func TestWorktreeSessions(t *testing.T) {
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", work}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git: %s", out)
		}
	}
	h := startHarness(t, work)

	var x proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Worktree: true}, &x)
	if !x.Worktree || x.Cwd == work || x.Repo != work {
		t.Fatalf("not in a worktree: %+v", x)
	}
	h.turn(x.ID, "write a.txt apart")
	holds(t, filepath.Join(x.Cwd, "a.txt"), "apart\n")
	if _, err := os.Stat(filepath.Join(work, "a.txt")); err == nil {
		t.Fatal("the session wrote to the repository")
	}

	// A fork works in the repository.
	var fork proto.Session
	h.call(proto.MethodSessionFork, proto.SessionRef{SessionID: x.ID}, &fork)
	if fork.Cwd != work || fork.Worktree {
		t.Errorf("forked into %+v", fork)
	}
	h.call(proto.MethodSessionDelete, proto.SessionRef{SessionID: fork.ID}, nil)

	// Back in the repository, with the work and the conversation.
	off, tree := false, x.Cwd
	var back proto.Session
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: x.ID, Worktree: &off}, &back)
	if back.Worktree || back.Cwd != work {
		t.Fatalf("still apart: %+v", back)
	}
	holds(t, filepath.Join(work, "a.txt"), "apart\n")
	if _, err := os.Stat(tree); err == nil {
		t.Error("the worktree is still there")
	}
	h.turn(x.ID, "edit a.txt apart home")
	holds(t, filepath.Join(work, "a.txt"), "home\n")

	// Deleting a session takes its worktree along.
	var y proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Worktree: true}, &y)
	var z proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Worktree: true}, &z)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: y.ID, Text: "slow"}, nil)
	h.turn(z.ID, "write b.txt only here")
	var running proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: y.ID}, &running)
	if !running.Running {
		t.Fatal("independent worktrees did not overlap")
	}
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: y.ID}, nil)
	waitUntil(t, 10*time.Second, "cancel worktree turn", func() bool { return h.countEvents(y.ID, proto.EventTurnEnd) > 0 })
	var review proto.WorktreeReview
	h.call(proto.MethodWorktrees, proto.WorktreeAction{SessionID: z.ID, Action: "preview"}, &review)
	if review.Branch == "" || review.SessionID != z.ID {
		t.Fatal(review)
	}
	h.call(proto.MethodSessionDelete, proto.SessionRef{SessionID: y.ID}, nil)
	if _, err := os.Stat(y.Cwd); err == nil {
		t.Error("the deleted session's worktree is still there")
	}

	// Work that is nowhere else outlives its session.
	h.call(proto.MethodSessionDelete, proto.SessionRef{SessionID: z.ID}, nil)
	holds(t, filepath.Join(z.Cwd, "b.txt"), "only here\n")
}

func TestRulesAnswerForTheUser(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.session(work).ID
	run := func(sid, cmd string, ans proto.ApprovalAnswer) (asked bool) {
		t.Helper()
		ends, before := h.countEvents(sid, proto.EventTurnEnd), h.countEvents(sid, proto.EventApprovalRequest)
		h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "run " + cmd}, nil)
		waitUntil(t, 15*time.Second, "the end of "+cmd, func() bool {
			if !asked && h.countEvents(sid, proto.EventApprovalRequest) > before {
				asked = true
				ans.SessionID, ans.ApprovalID = sid, h.asked(sid).ID
				h.call(proto.MethodApprovalRespond, ans, nil)
			}
			return h.countEvents(sid, proto.EventTurnEnd) > ends
		})
		return asked
	}
	if !run(sid, "echo one", proto.ApprovalAnswer{Allow: true, Always: true}) {
		t.Fatal("ran a command unasked")
	}
	if r := h.asked(sid).Rule; r == nil || r.Prefix != "echo" {
		t.Fatalf("offered the rule %+v", r)
	}
	if run(sid, "echo two", proto.ApprovalAnswer{}) {
		t.Error("asked again in the session")
	}
	if !run(sid, "echo two; ls", proto.ApprovalAnswer{}) {
		t.Error("a chain of commands ran under a rule for one")
	}
	other := h.session(work).ID
	if !run(other, "echo three", proto.ApprovalAnswer{Allow: true, Always: true, Forever: true}) {
		t.Error("a session's rule counted in another")
	}
	if run(h.session(work).ID, "echo four", proto.ApprovalAnswer{}) {
		t.Error("asked though allowed for good")
	}
	var set proto.Settings
	h.call(proto.MethodSettings, nil, &set)
	if len(set.Rules) != 1 || set.Rules[0].Prefix != "echo" {
		t.Errorf("rules kept: %+v", set.Rules)
	}

	// Back from Full Access everything is asked about again.
	mode := func(m string) {
		h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sid, Mode: &m}, nil)
	}
	mode("full")
	if run(sid, "pwd", proto.ApprovalAnswer{}) {
		t.Error("asked with Full Access")
	}
	mode("ask")
	if !run(sid, "pwd", proto.ApprovalAnswer{}) {
		t.Error("did not ask after Full Access was taken back")
	}
}

func TestUserCommandsHoldTheSession(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.session(work).ID
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.call(proto.MethodShell, proto.ShellRun{SessionID: sid, Command: "echo started; sleep 30"}, nil)
	}()
	waitUntil(t, 10*time.Second, "the command", func() bool { return h.countEvents(sid, proto.EventShellStart) == 1 })
	var res proto.PromptResult
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "what did it say"}, &res)
	if !res.Queued {
		t.Error("a prompt did not wait for the command")
	}
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the command was not stopped")
	}
	waitUntil(t, 10*time.Second, "the prompt that waited", func() bool { return h.countEvents(sid, proto.EventTurnEnd) == 1 })
	var page proto.EventPage
	h.call(proto.MethodEvents, proto.EventsQuery{SessionID: sid}, &page)
	if b, _ := json.Marshal(page.Events); !strings.Contains(string(b), "[User ran: !echo started") {
		t.Error("the model was not told of the command")
	}
}

func TestBrowserSignInWaitsForTheBrowser(t *testing.T) {
	h := startHarness(t, t.TempDir())
	done := make(chan *proto.Error, 1)
	go func() {
		_, err := h.try(proto.MethodLogin, proto.Login{Provider: "openai", Method: "oauth"}, nil)
		done <- err
	}()
	var p proto.LoginProgress
	waitUntil(t, 10*time.Second, "the page to open", func() bool {
		select {
		case err := <-done:
			if err != nil && strings.Contains(err.Message, "is in use") {
				t.Skip("another sign-in holds the port")
			}
			t.Fatalf("the sign-in ended by itself: %v", err)
		default:
		}
		e, ok := h.lastEvent("", proto.EventLogin)
		_ = json.Unmarshal(e.Data, &p)
		return ok && p.URL != ""
	})
	select {
	case err := <-done:
		t.Fatalf("the sign-in ended by itself: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	h.call(proto.MethodLoginCancel, nil, nil)
	select {
	case err := <-done:
		if err == nil || err.Code != "cancelled" {
			t.Errorf("given up: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the sign-in did not end")
	}

	var ps []proto.Provider
	h.call(proto.MethodProviders, nil, &ps)
	if len(ps) < 30 || !slices.ContainsFunc(ps, func(p proto.Provider) bool { return p.ID == "kimi-coding" && p.SignIn && p.Key }) {
		t.Errorf("providers: %+v", ps)
	}
}

// In plan mode nothing changes, whatever the model is told to do.
func TestPlanMode(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.session(work).ID
	set := func(agent string) {
		h.t.Helper()
		var x proto.Session
		h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sid, Agent: &agent}, &x)
		if x.Agent != agent {
			h.t.Fatalf("agent %q, want %q", x.Agent, agent)
		}
	}
	set(proto.AgentPlan)
	h.turn(sid, "write a.txt one")
	if _, err := os.Stat(filepath.Join(work, "a.txt")); !os.IsNotExist(err) {
		t.Fatalf("plan mode wrote a file (%v)", err)
	}
	set("")
	h.turn(sid, "write a.txt one")
	holds(t, filepath.Join(work, "a.txt"), "one\n")
}

// The page sends "/plan TEXT" as a settings change and a prompt, back to
// back. The prompt must find plan mode on, not race it.
func TestPromptWaitsForPlanMode(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	for i := range 6 {
		sid := h.session(work).ID
		name := fmt.Sprintf("race-%d.txt", i)
		var lines []byte
		for n, c := range []struct {
			method string
			params any
		}{
			{proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sid, Agent: new(proto.AgentPlan)}},
			{proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "write " + name + " one"}},
		} {
			params, _ := json.Marshal(c.params)
			line, _ := json.Marshal(proto.Command{ID: fmt.Sprintf("race-%s-%d", sid, n), Method: c.method, Params: params})
			lines = append(append(lines, line...), '\n')
		}
		if _, err := h.cw.Write(lines); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, 20*time.Second, "turn end", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > 0 })
		h.mu.Lock()
		for _, e := range h.events {
			var end proto.TurnEnd
			if e.SessionID == sid && e.Type == proto.EventTurnEnd && json.Unmarshal(e.Data, &end) == nil && end.Error != "" {
				t.Errorf("session %d: turn failed: %s", i, end.Error)
			}
		}
		h.mu.Unlock()
		if _, err := os.Stat(filepath.Join(work, name)); !os.IsNotExist(err) {
			t.Errorf("session %d: the prompt ran before plan mode (%v)", i, err)
		}
	}
}

func TestPlanReviewAndResume(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.session(work).ID
	agent := proto.AgentPlan
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sid, Agent: &agent}, nil)
	h.turn(sid, "plan demo")
	read := func() proto.Plan {
		var p proto.Plan
		h.call(proto.MethodReadPlan, proto.SessionRef{SessionID: sid}, &p)
		return p
	}
	p := read()
	if p.Approved || len(p.Steps) != 1 || p.Validation != "Check the file" {
		t.Fatalf("proposal %+v", p)
	}
	action := func(a string) {
		h.call(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: a}, nil)
	}
	action("approve")
	waitUntil(t, 10*time.Second, "step in progress", func() bool { return h.countEvents(sid, proto.EventPlanChanged) >= 2 })
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	waitUntil(t, 10*time.Second, "pause", func() bool { return h.countEvents(sid, proto.EventTurnEnd) >= 2 })
	if _, err := os.Stat(filepath.Join(work, "demo.txt")); !os.IsNotExist(err) {
		t.Fatal("ran before resume")
	}
	if got := read(); !got.Approved || got.Complete() || got.Accepted || got.Acceptance.Stage != proto.PlanStagePaused || got.Pause == nil || got.Pause.Kind != "cancelled" || got.Pause.StepIndex != 1 {
		t.Fatalf("not paused with durable reason %+v", got)
	}
	action("resume")
	waitUntil(t, 10*time.Second, "write approval", func() bool { return h.countEvents(sid, proto.EventApprovalRequest) > 0 })
	h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sid, ApprovalID: h.asked(sid).ID, Allow: true}, nil)
	waitUntil(t, 10*time.Second, "completed", func() bool { return h.countEvents(sid, proto.EventTurnEnd) >= 3 })
	holds(t, filepath.Join(work, "demo.txt"), "done")
	if got := read(); !got.Complete() || got.Accepted || got.Acceptance.Stage != proto.PlanStageBlocked || len(got.Acceptance.Blockers) == 0 || len(got.Steps[0].Evidence.Tools) == 0 {
		t.Fatalf("expected strict blocked acceptance (no auto-accept), got %+v", got)
	}
}

type stubCheckRunner struct {
	run func(ctx context.Context, req ogma.PlanCheckRequest) (proto.PlanCheck, error)
}

func (s *stubCheckRunner) RunCheck(ctx context.Context, req ogma.PlanCheckRequest) (proto.PlanCheck, error) {
	return s.run(ctx, req)
}

type stubPlanReviewer struct {
	review func(ctx context.Context, req ogma.PlanReviewRequest) (proto.PlanReview, error)
}

func (s *stubPlanReviewer) Review(ctx context.Context, req ogma.PlanReviewRequest) (proto.PlanReview, error) {
	return s.review(ctx, req)
}

// TestPlanStrictAcceptanceLifecycleE2E covers end-to-end strict acceptance
// through real Ogma ACP RPCs: no auto-accept, verify, anti-self-review,
// changes_requested, independent approval, explicit user confirm, double-click
// rejection, restart persistence, and immediate invalidation on 1-byte edit.
func TestPlanStrictAcceptanceLifecycleE2E(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	db := filepath.Join(t.TempDir(), "versta.db")

	zero := 0
	runner := &stubCheckRunner{
		run: func(_ context.Context, req ogma.PlanCheckRequest) (proto.PlanCheck, error) {
			return proto.PlanCheck{
				ID:            req.Check.ID,
				Title:         req.Check.Title,
				Required:      true,
				Phase:         "verification",
				Status:        proto.CheckPassed,
				ExitCode:      &zero,
				OutputState:   "full",
				PlanHash:      req.PlanHash,
				WorkspaceHash: req.WorkspaceHash,
			}, nil
		},
	}

	reviewMode := "self"
	reviewer := &stubPlanReviewer{
		review: func(_ context.Context, req ogma.PlanReviewRequest) (proto.PlanReview, error) {
			switch reviewMode {
			case "self":
				return proto.PlanReview{
					ID:                 "rev-self",
					Status:             "approved",
					ExecutorActorID:    req.ExecutorActorID,
					ExecutorSessionID:  req.ExecutorSessionID,
					ReviewerActorID:    req.ExecutorActorID, // forbidden self-review
					ReviewerSessionID:  "rev-sess-other",
					ReadOnly:           true,
					IndependentContext: true,
					Binding:            req.Binding,
				}, nil
			case "changes":
				return proto.PlanReview{
					ID:                 "rev-changes",
					Status:             "changes_requested",
					Summary:            "Needs fix",
					ExecutorActorID:    req.ExecutorActorID,
					ExecutorSessionID:  req.ExecutorSessionID,
					ReviewerActorID:    "reviewer:independent",
					ReviewerSessionID:  "rev-sess-1",
					ReadOnly:           true,
					IndependentContext: true,
					Binding:            req.Binding,
					Findings: []proto.PlanFinding{
						{Severity: "P2", Title: "minor"},
						{Severity: "P0", Title: "critical"},
					},
				}, nil
			default:
				return proto.PlanReview{
					ID:                 "rev-approved",
					Status:             "approved",
					Summary:            "Independent review passed",
					ExecutorActorID:    req.ExecutorActorID,
					ExecutorSessionID:  req.ExecutorSessionID,
					ReviewerActorID:    "reviewer:independent",
					ReviewerSessionID:  "rev-sess-2",
					ReadOnly:           true,
					IndependentContext: true,
					Binding:            req.Binding,
				}, nil
			}
		},
	}

	h := harnessAt(t, work, cmd, home, db, func(o *ogma.Options) {
		o.PlanCheckRunner = runner
		o.PlanReviewer = reviewer
	})
	sid := h.session(work).ID
	agent := proto.AgentPlan
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sid, Agent: &agent}, nil)
	h.turn(sid, "plan demo")

	read := func(cur *rpcHarness) proto.Plan {
		t.Helper()
		var p proto.Plan
		cur.call(proto.MethodReadPlan, proto.SessionRef{SessionID: sid}, &p)
		return p
	}

	p := read(h)
	h.call(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "approve"}, nil)
	waitUntil(t, 10*time.Second, "step in progress", func() bool { return h.countEvents(sid, proto.EventPlanChanged) >= 2 })
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	waitUntil(t, 10*time.Second, "paused turn", func() bool { return h.countEvents(sid, proto.EventTurnEnd) >= 2 })
	h.call(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "resume"}, nil)
	waitUntil(t, 10*time.Second, "write approval", func() bool { return h.countEvents(sid, proto.EventApprovalRequest) > 0 })
	h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sid, ApprovalID: h.asked(sid).ID, Allow: true}, nil)
	waitUntil(t, 10*time.Second, "completed steps", func() bool { return h.countEvents(sid, proto.EventTurnEnd) >= 3 })

	// Step complete, but strictly blocked before verify/review/accept.
	got := read(h)
	if !got.Complete() || got.Accepted || got.Acceptance.Stage != proto.PlanStageBlocked || !got.Acceptance.CanVerify {
		t.Fatalf("after steps complete: %+v", got)
	}
	if _, err := h.try(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "accept", ExpectedBinding: got.Binding.Digest}, nil); err == nil || err.Code != "conflict" {
		t.Fatalf("accept before verification must fail with conflict, got %v", err)
	}
	if _, err := h.try(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "review", ExpectedBinding: got.Binding.Digest}, nil); err == nil || err.Code != "conflict" {
		t.Fatalf("review before verification must fail with conflict, got %v", err)
	}

	// Host-verified check runs and passes -> pending_review.
	h.call(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "verify"}, nil)
	got = read(h)
	if got.Acceptance.Stage != proto.PlanStagePendingReview || got.Acceptance.VerificationState != "passed" || !got.Acceptance.CanReview || got.Accepted {
		t.Fatalf("after verify: %+v", got.Acceptance)
	}

	// Executor self-review rejected.
	if _, err := h.try(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "review", ExpectedBinding: got.Binding.Digest}, nil); err == nil || err.Code != "conflict" {
		t.Fatalf("self-review must fail with conflict, got %v", err)
	}
	got = read(h)
	if got.Acceptance.Stage != proto.PlanStageBlocked || got.Accepted {
		t.Fatalf("after rejected self-review: %+v", got.Acceptance)
	}

	// Independent changes_requested blocks and sorts findings by severity.
	reviewMode = "changes"
	h.call(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "review", ExpectedBinding: got.Binding.Digest}, nil)
	got = read(h)
	if got.Acceptance.Stage != proto.PlanStageBlocked || got.Acceptance.ReviewState != "changes_requested" || got.Accepted {
		t.Fatalf("after changes_requested: %+v", got.Acceptance)
	}
	if got.Acceptance.Review == nil || len(got.Acceptance.Review.Findings) != 2 || got.Acceptance.Review.Findings[0].Severity != "P0" {
		t.Fatalf("findings not sorted: %+v", got.Acceptance.Review)
	}

	// Independent approved review advances to pending_acceptance (NOT yet accepted!).
	reviewMode = "approved"
	h.call(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "review", ExpectedBinding: got.Binding.Digest}, nil)
	got = read(h)
	if got.Acceptance.Stage != proto.PlanStagePendingAcceptance || !got.Acceptance.CanAccept || got.Accepted {
		t.Fatalf("after independent review approved: %+v", got.Acceptance)
	}

	// Stale ExpectedBinding rejected.
	if _, err := h.try(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "accept", ExpectedBinding: "wrong-digest", ExpectedReviewID: got.Acceptance.Review.ID}, nil); err == nil || err.Code != "conflict" {
		t.Fatalf("stale accept must fail with conflict, got %v", err)
	}

	// Explicit user confirmation succeeds.
	acceptedDigest := got.Binding.Digest
	acceptedReviewID := got.Acceptance.Review.ID
	h.call(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "accept", ExpectedBinding: acceptedDigest, ExpectedReviewID: acceptedReviewID}, nil)
	got = read(h)
	if got.Acceptance.Stage != proto.PlanStageAccepted || !got.Accepted || got.Acceptance.Record == nil || got.Acceptance.Record.ReviewID != "rev-approved" {
		t.Fatalf("after explicit accept: %+v", got)
	}

	// Double-click duplicate accept rejected cleanly.
	if _, err := h.try(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "accept", ExpectedBinding: acceptedDigest, ExpectedReviewID: acceptedReviewID}, nil); err == nil || err.Code != "conflict" {
		t.Fatalf("duplicate accept must fail with conflict, got %v", err)
	}

	// Close first harness and reopen fresh server against same DB & workspace.
	h.cancel()
	_ = h.cw.Close()
	_ = h.srv.Close()
	_ = h.st.Close()

	h2 := harnessAt(t, work, cmd, home, db, func(o *ogma.Options) {
		o.PlanCheckRunner = runner
		o.PlanReviewer = reviewer
	})
	reopened := read(h2)
	if !reopened.Accepted || reopened.Acceptance.Stage != proto.PlanStageAccepted || reopened.Binding.Digest != acceptedDigest {
		t.Fatalf("acceptance did not persist across restart: %+v", reopened)
	}

	// Modifying 1 byte in workspace immediately invalidates acceptance to historical-only.
	if err := os.WriteFile(filepath.Join(work, "demo.txt"), []byte("donE"), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := read(h2)
	if stale.Accepted || stale.Acceptance.Stage != proto.PlanStageBlocked || stale.Acceptance.UserState != "stale" || stale.Acceptance.ReviewState != "stale" {
		t.Fatalf("1-byte workspace edit did not invalidate acceptance: %+v", stale)
	}
	if _, err := h2.try(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "accept", ExpectedBinding: acceptedDigest, ExpectedReviewID: acceptedReviewID}, nil); err == nil || err.Code != "conflict" {
		t.Fatalf("accept after 1-byte edit must fail with conflict, got %v", err)
	}
}

func TestWorktreeHandoffSafety(t *testing.T) {
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return string(out)
	}
	write := func(dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git(work, "init", "-q", "-b", "main")
	git(work, "config", "user.name", "fixture")
	git(work, "config", "user.email", "fixture@example.invalid")
	write(work, ".gitignore", "ignored\n")
	write(work, "file", "base\n")
	git(work, "add", ".")
	git(work, "commit", "-qm", "base")
	h := startHarness(t, work)
	create := func() proto.Session {
		var x proto.Session
		h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Worktree: true}, &x)
		return x
	}
	off := false
	x := create()
	write(x.Cwd, "ignored", "unique")
	if _, fail := h.try(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: x.ID, Worktree: &off}, nil); fail == nil || fail.Code != "conflict" {
		t.Fatalf("expected conflict for ignored work, got %v", fail)
	} else {
		holds(t, filepath.Join(x.Cwd, "ignored"), "unique")
	}
	h.call(proto.MethodSessionDelete, proto.SessionRef{SessionID: x.ID}, nil)
	local := h.session(work)
	manage := func(action, target string) []proto.Leftover {
		t.Helper()
		var review proto.WorktreeReview
		h.call(proto.MethodWorktrees, proto.WorktreeAction{SessionID: local.ID, Action: action, Target: target}, &review)
		return review.Leftovers
	}
	rows := manage("preview", "")
	if len(rows) != 1 || rows[0].Safe || rows[0].Path != x.Cwd {
		t.Fatalf("expected protected worktree: %+v", rows)
	}
	branch := rows[0].Branch
	if _, fail := h.try(proto.MethodWorktrees, proto.WorktreeAction{SessionID: local.ID, Action: "clean", Target: branch}, nil); fail == nil || fail.Code != "conflict" {
		t.Fatalf("unsafe clean: %v", fail)
	}
	holds(t, filepath.Join(x.Cwd, "ignored"), "unique")
	if err := os.Remove(filepath.Join(x.Cwd, "ignored")); err != nil {
		t.Fatal(err)
	}
	if rows := manage("preview", ""); len(rows) != 1 || !rows[0].Safe {
		t.Fatalf("expected cleanable worktree: %+v", rows)
	}
	if len(manage("clean", branch)) != 0 || len(manage("preview", "")) != 0 {
		t.Fatal("leftover still listed")
	}
	if _, err := os.Stat(x.Cwd); !os.IsNotExist(err) || git(work, "branch", "--list", branch) != "" {
		t.Fatal("cleanup left directory or branch")
	}

	// Resolve a real divergence through the same actions as SessionMenu.
	z := create()
	for dir, value := range map[string]string{work: "local", z.Cwd: "session"} {
		write(dir, "file", value+"\n")
		git(dir, "commit", "-qam", value)
	}
	review := func(action, target string) proto.WorktreeReview {
		t.Helper()
		var result proto.WorktreeReview
		h.call(proto.MethodWorktrees, proto.WorktreeAction{SessionID: z.ID, Action: action, Target: target}, &result)
		return result
	}
	if !review("preview", "").Diverged || !slices.Equal(review("merge", "").Conflicts, []string{"file"}) {
		t.Fatal("missing conflict")
	}
	if review("abort", "").Merging {
		t.Fatal("merge did not abort")
	}
	holds(t, filepath.Join(z.Cwd, "file"), "session\n")
	review("merge", "")
	if len(review("session", "file").Conflicts) != 0 || review("finish", "").Merging {
		t.Fatal("merge did not finish")
	}
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: z.ID, Worktree: &off}, nil)
	holds(t, filepath.Join(work, "file"), "session\n")

	y := create()
	write(y.Cwd, "file", "index\n")
	git(y.Cwd, "add", "file")
	write(y.Cwd, "file", "working\n")
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: y.ID, Worktree: &off}, nil)
	holds(t, filepath.Join(work, "file"), "working\n")
	if got := git(work, "show", ":file"); got != "index\n" {
		t.Errorf("lost staged version: %q", got)
	}
}

func TestOgmaRollingCompaction(t *testing.T) {
	work := t.TempDir()
	for i := 1; i <= 7; i++ {
		if err := os.WriteFile(filepath.Join(work, fmt.Sprintf("part-%d.txt", i)), []byte(strings.Repeat("!?!?!?!!\n", 850)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	h := startHarness(t, work)
	sid := h.session(work).ID
	h.turn(sid, "rolling fixture")
	end, _ := h.lastEvent(sid, proto.EventTurnEnd)
	delta, _ := h.lastEvent(sid, proto.EventTextDelta)
	var reply proto.Delta
	_ = json.Unmarshal(delta.Data, &reply)
	var checkpoints int
	if _, err := fmt.Sscanf(reply.Text, "rolling complete %d", &checkpoints); err != nil || checkpoints < 2 || h.countEvents(sid, proto.EventToolStart) != 7 || h.countEvents(sid, proto.EventToolEnd) != 7 {
		t.Fatalf("end=%s delta=%s calls=%d results=%d", end.Data, delta.Data, h.countEvents(sid, proto.EventToolStart), h.countEvents(sid, proto.EventToolEnd))
	}
	var outcome proto.TurnEnd
	if err := json.Unmarshal(end.Data, &outcome); err != nil || outcome.Error != "" || outcome.Stopped || outcome.Limit {
		t.Fatalf("turn did not complete: %s", end.Data)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	seen := map[string]bool{}
	for _, e := range h.events {
		if e.SessionID != sid || e.Type != proto.EventToolEnd {
			continue
		}
		var tool proto.ToolEvent
		if err := json.Unmarshal(e.Data, &tool); err != nil || tool.Result == nil || tool.Result.IsError || tool.Result.Skipped || tool.Result.CallID == "" || seen[tool.Result.CallID] {
			t.Fatalf("duplicate or unsuccessful read: %.300s", e.Data)
		}
		seen[tool.Result.CallID] = true
	}
	t.Logf("%d distinct checkpoints, 7 completed reads", checkpoints)
}
