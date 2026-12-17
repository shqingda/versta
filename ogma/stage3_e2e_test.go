package ogma_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// rpcHarness talks directly to ogma.Server over in-process JSON-line pipes so
// tests can exercise every proto command and observe every event frame.
// lockedBuffer takes what one Ogma after another writes.
type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

type rpcHarness struct {
	t      *testing.T
	srv    *ogma.Server
	st     *store.Store
	cancel context.CancelFunc
	cw     *io.PipeWriter
	stderr lockedBuffer

	mu      sync.Mutex
	prefix  string
	nextID  int
	pending map[string]chan proto.Frame
	events  []proto.Event
	ready   proto.Frame
	readyCh chan struct{}
}

func startHarness(t *testing.T, work string) *rpcHarness {
	t.Helper()
	cmd, ogmaHome := ogmaFixtureEnv(t)
	return harnessAt(t, work, cmd, ogmaHome, filepath.Join(t.TempDir(), "versta.db"))
}

func harnessAt(t *testing.T, work string, cmd []string, ogmaHome, db string, setup ...func(*ogma.Options)) *rpcHarness {
	t.Helper()
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	h := &rpcHarness{
		t:       t,
		prefix:  rand.Text(),
		st:      st,
		pending: map[string]chan proto.Frame{},
		readyCh: make(chan struct{}),
	}
	opts := ogma.Options{
		Store:     st,
		Command:   cmd,
		Home:      ogmaHome,
		Cwd:       work,
		UserDir:   h.t.TempDir(), // 测试不能执行用户自己的 hooks
		ExtraArgs: []string{"--provider", "fixture", "--model", "m"},
		Stderr:    &h.stderr,
	}
	for _, configure := range setup {
		configure(&opts)
	}
	h.srv = ogma.New(opts)
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	cr, cw := io.Pipe()
	fr, fw := io.Pipe()
	h.cw = cw
	go func() {
		_ = h.srv.Serve(ctx, cr, fw)
		_ = fw.Close()
	}()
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
				h.mu.Lock()
				h.ready = f
				h.mu.Unlock()
				close(h.readyCh)
			case proto.FrameResponse:
				h.mu.Lock()
				ch := h.pending[f.ID]
				delete(h.pending, f.ID)
				h.mu.Unlock()
				if ch != nil {
					ch <- f
				}
			case proto.FrameEvent:
				if f.Event != nil {
					h.mu.Lock()
					h.events = append(h.events, *f.Event)
					h.mu.Unlock()
				}
			}
		}
	}()
	select {
	case <-h.readyCh:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for FrameReady")
	}
	t.Cleanup(func() {
		cancel()
		_ = cw.Close()
		_ = h.srv.Close()
		_ = st.Close()
		if t.Failed() && h.stderr.String() != "" {
			t.Logf("ogma stderr:\n%s", h.stderr.String())
		}
	})
	return h
}

// call sends a command and wants it to succeed; try gives its error back.
func (h *rpcHarness) call(method string, params any, out any) {
	h.t.Helper()
	if _, err := h.try(method, params, out); err != nil {
		h.t.Fatalf("%s failed: %s", method, err)
	}
}

func (h *rpcHarness) try(method string, params any, out any) (id string, failed *proto.Error) {
	h.t.Helper()
	h.mu.Lock()
	h.nextID++
	id = fmt.Sprintf("%s-%d", h.prefix, h.nextID)
	ch := make(chan proto.Frame, 1)
	h.pending[id] = ch
	h.mu.Unlock()

	var raw json.RawMessage
	if params != nil {
		raw, _ = json.Marshal(params)
	}
	b, _ := json.Marshal(proto.Command{ID: id, Method: method, Params: raw, Receipt: true})
	if _, err := h.cw.Write(append(b, '\n')); err != nil {
		h.t.Fatalf("%s write: %v", method, err)
	}
	select {
	case f := <-ch:
		if f.Error == nil && out != nil && len(f.Result) > 0 {
			if err := json.Unmarshal(f.Result, out); err != nil {
				h.t.Fatalf("%s decode %s: %v", method, f.Result, err)
			}
		}
		return id, f.Error
	case <-time.After(20 * time.Second):
		h.t.Fatalf("%s timed out", method)
		return id, nil
	}
}

func (h *rpcHarness) countEvents(sid, typ string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, e := range h.events {
		if e.SessionID == sid && e.Type == typ {
			n++
		}
	}
	return n
}

func (h *rpcHarness) lastEvent(sid, typ string) (proto.Event, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := len(h.events) - 1; i >= 0; i-- {
		if h.events[i].SessionID == sid && h.events[i].Type == typ {
			return h.events[i], true
		}
	}
	return proto.Event{}, false
}

func TestOgmaStage3SessionFeatures(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)

	// Create session.
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work}, &sess)
	sid := sess.ID

	// 1. Queue + withdraw: start a turn that blocks on write_file approval,
	// queue two prompts ("withdrawn" and "kept"), remove "withdrawn", approve.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "write a.txt v1"}, nil)
	waitUntil(t, 15*time.Second, "approval requested", func() bool {
		return h.countEvents(sid, proto.EventApprovalRequest) >= 1
	})
	var q1, q2 proto.PromptResult
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "withdrawn"}, &q1)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "kept"}, &q2)
	if !q1.Queued || !q2.Queued {
		t.Fatalf("expected queued prompts, got %+v %+v", q1, q2)
	}
	h.call(proto.MethodQueueEdit, proto.QueueEdit{SessionID: sid, ID: q1.ID, Action: "remove"}, nil)

	ev, _ := h.lastEvent(sid, proto.EventApprovalRequest)
	var ap proto.Approval
	_ = json.Unmarshal(ev.Data, &ap)
	h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sid, ApprovalID: ap.ID, Allow: true}, nil)

	// Expect 2 turn ends: the write turn and the "kept" turn (never "withdrawn").
	waitUntil(t, 15*time.Second, "two turns ended", func() bool {
		return h.countEvents(sid, proto.EventTurnEnd) >= 2
	})
	// Check events in DB: "kept" ran, "withdrawn" did not.
	var page proto.EventPage
	h.call(proto.MethodEvents, proto.EventsQuery{SessionID: sid}, &page)
	allJSON, _ := json.Marshal(page.Events)
	if !strings.Contains(string(allJSON), "echo: kept") {
		t.Fatalf("expected queued 'kept' prompt to run, events: %s", allJSON)
	}
	if strings.Contains(string(allJSON), "withdrawn") {
		t.Fatalf("withdrawn prompt must NOT have run, events: %s", allJSON)
	}

	// 2. Changes list, diff, revert, redo.
	var turns []proto.ChangeTurn
	h.call(proto.MethodChangesList, proto.SessionRef{SessionID: sid}, &turns)
	if len(turns) == 0 || len(turns[0].Files) == 0 {
		t.Fatalf("expected file changes recorded, got %+v", turns)
	}
	aPath := turns[0].Files[0].Path
	var diff proto.ChangeDiff
	wrote := turns[0].TurnSeq
	h.call(proto.MethodChangesDiff, proto.ChangeQuery{SessionID: sid, TurnSeq: wrote, Path: aPath}, &diff)
	if diff.Before != nil || diff.After == nil || *diff.After != "v1\n" {
		t.Fatalf("expected the new file's text, got %+v", diff)
	}
	var revRes proto.ChangeResult
	h.call(proto.MethodChangesRevert, proto.ChangeQuery{SessionID: sid, TurnSeq: wrote, Path: aPath}, &revRes)
	if _, err := os.Stat(aPath); !os.IsNotExist(err) {
		t.Fatalf("expected %s removed after revert", aPath)
	}
	var redoRes proto.ChangeResult
	h.call(proto.MethodChangesRedo, proto.ChangeQuery{SessionID: sid, TurnSeq: wrote, Path: aPath}, &redoRes)
	if _, err := os.Stat(aPath); err != nil {
		t.Fatalf("expected %s restored after redo: %v", aPath, err)
	}

	// 3. Side question (/btw).
	var side proto.SideAskResult
	h.call(proto.MethodSideAsk, proto.SideAsk{SessionID: sid, Text: "quick question"}, &side)
	if strings.TrimSpace(side.Answer) == "" {
		t.Fatalf("expected non-empty side answer")
	}

	// What fills the context: the parts add up to the whole.
	var fill proto.ContextUsage
	h.call(proto.MethodContextUsage, proto.SessionRef{SessionID: sid}, &fill)
	if sum := fill.System + fill.Tools + fill.Messages + fill.Images; fill.Window <= 0 || fill.Used <= 0 || sum != fill.Used || fill.Messages <= 0 || fill.CompactAt <= 0 {
		t.Fatalf("context usage %+v", fill)
	}

	// 4. Retitle.
	var retitled proto.Session
	h.call(proto.MethodSessionRetitle, proto.SessionRef{SessionID: sid}, &retitled)
	if retitled.Title != "Fixture title" {
		t.Fatalf("title = %q, want %q", retitled.Title, "Fixture title")
	}

	// 5. Fork.
	var forked proto.Session
	h.call(proto.MethodSessionFork, proto.SessionRef{SessionID: sid}, &forked)
	if forked.ID == "" || forked.ID == sid || forked.ParentID != sid {
		t.Fatalf("unexpected forked session: %+v", forked)
	}

	// 6. Compact + follow-up turn on compacted session.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Compact: true}, nil)
	beforeEnds := h.countEvents(sid, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "after compact"}, nil)
	waitUntil(t, 15*time.Second, "turn after compact finished", func() bool {
		return h.countEvents(sid, proto.EventTurnEnd) > beforeEnds
	})

	// 7. Rewind (conversation) on forked session.
	var fpage proto.EventPage
	h.call(proto.MethodEvents, proto.EventsQuery{SessionID: forked.ID}, &fpage)
	var firstTurnSeq int64
	for _, e := range fpage.Events {
		if e.Type == proto.EventTurnStart {
			firstTurnSeq = e.Seq
			break
		}
	}
	if firstTurnSeq == 0 {
		t.Fatalf("expected at least one turn.start in forked session")
	}
	var rw proto.RewindResult
	h.call(proto.MethodRewind, proto.Rewind{SessionID: forked.ID, TurnSeq: firstTurnSeq, Action: "conversation"}, &rw)
	if rw.TurnSeq != firstTurnSeq {
		t.Fatalf("unexpected rewind result: %+v", rw)
	}

	// 8. Subagent (delegate).
	beforeEnds = h.countEvents(sid, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "delegate"}, nil)
	waitUntil(t, 15*time.Second, "delegate turn finished", func() bool {
		return h.countEvents(sid, proto.EventTurnEnd) > beforeEnds
	})
}

// slow 只发出一段正文就停住。崩溃后重新打开数据库，历史里应当恰好有这段回复。
func TestOgmaCrashKeepsPartialReply(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work, db := t.TempDir(), filepath.Join(t.TempDir(), "versta.db")
	var sid string
	var shown proto.Delta
	if !t.Run("crash", func(t *testing.T) {
		h := harnessAt(t, work, cmd, home, db)
		sid = h.session(work).ID
		h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "slow"}, nil)
		waitUntil(t, 15*time.Second, "partial reply", func() bool {
			e, ok := h.lastEvent(sid, proto.EventTextDelta)
			return ok && json.Unmarshal(e.Data, &shown) == nil && shown.Text != ""
		})
		pid := h.srv.AgentPID()
		if pid <= 0 {
			t.Fatalf("invalid Ogma PID %d", pid)
		}
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, 10*time.Second, "crashed turn ended", func() bool {
			return h.countEvents(sid, proto.EventTurnEnd) > 0
		})
	}) {
		return
	}

	h := harnessAt(t, work, cmd, home, db)
	h.nextID = 100 // 重开后使用新的命令 ID
	var page proto.EventPage
	h.call(proto.MethodEvents, proto.EventsQuery{SessionID: sid}, &page)
	var replies []string
	for _, e := range page.Events {
		if e.Type != proto.EventMessage {
			continue
		}
		var m proto.Message
		if err := json.Unmarshal(e.Data, &m); err != nil {
			t.Fatal(err)
		}
		if m.Role == proto.Assistant {
			replies = append(replies, m.PlainText())
		}
	}
	if !slices.Equal(replies, []string{shown.Text}) {
		t.Fatalf("reopened replies %q, want just %q", replies, shown.Text)
	}
}

func TestOgmaCrashDuringRunAndApproval(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)

	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work}, &sess)
	sid := sess.ID

	// 1. Crash (SIGKILL) while a slow turn is running.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "slow"}, nil)
	waitUntil(t, 15*time.Second, "slow turn streaming", func() bool {
		return h.countEvents(sid, proto.EventTextDelta) >= 1
	})
	pid1 := h.srv.AgentPID()
	if pid1 <= 0 {
		t.Fatalf("expected valid Ogma PID, got %d", pid1)
	}
	if err := syscall.Kill(pid1, syscall.SIGKILL); err != nil {
		t.Fatalf("kill %d: %v", pid1, err)
	}
	waitUntil(t, 10*time.Second, "running turn ended on crash", func() bool {
		return h.countEvents(sid, proto.EventTurnEnd) >= 1
	})
	ev, _ := h.lastEvent(sid, proto.EventTurnEnd)
	var end proto.TurnEnd
	_ = json.Unmarshal(ev.Data, &end)
	if end.Error == "" {
		t.Fatalf("expected non-empty error on crashed turn, got %+v", end)
	}

	// Next prompt recovers automatically in a new Ogma process.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "recovered after run crash"}, nil)
	waitUntil(t, 15*time.Second, "recovered turn finished", func() bool {
		return h.countEvents(sid, proto.EventTurnEnd) >= 2
	})

	// 2. Crash (SIGKILL) while waiting on an approval.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "write crash.txt hi"}, nil)
	waitUntil(t, 15*time.Second, "approval requested before crash", func() bool {
		return h.countEvents(sid, proto.EventApprovalRequest) >= 1
	})
	pid2 := h.srv.AgentPID()
	if pid2 <= 0 || pid2 == pid1 {
		t.Fatalf("expected new Ogma PID, got %d (old %d)", pid2, pid1)
	}
	if err := syscall.Kill(pid2, syscall.SIGKILL); err != nil {
		t.Fatalf("kill %d: %v", pid2, err)
	}
	waitUntil(t, 10*time.Second, "approval cleared and turn ended on crash", func() bool {
		return h.countEvents(sid, proto.EventApprovalResolved) >= 1 && h.countEvents(sid, proto.EventTurnEnd) >= 3
	})

	// 等批准的那次调用不会再有结果，要记为失败，否则界面一直显示它在运行。
	if calls, open := h.toolCalls(sid); calls == 0 || len(open) > 0 {
		t.Errorf("%d tool calls, without a result after the crash: %v", calls, open)
	}

	// Next prompt succeeds again.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "recovered after approval crash"}, nil)
	waitUntil(t, 15*time.Second, "second recovered turn finished", func() bool {
		return h.countEvents(sid, proto.EventTurnEnd) >= 4
	})

	// 3. Clean Close leaves no orphan Ogma process.
	pid3 := h.srv.AgentPID()
	if err := h.srv.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	waitUntil(t, 5*time.Second, "Ogma process exited", func() bool {
		return syscall.Kill(pid3, 0) != nil
	})
}

// toolCalls counts the calls in a session's log and names those without a result.
func (h *rpcHarness) toolCalls(sid string) (calls int, open []string) {
	h.t.Helper()
	log, err := h.st.Events(h.t.Context(), sid, 0, 0, proto.EventMessage)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, e := range log {
		var m proto.Message
		_ = json.Unmarshal(e.Data, &m)
		for _, p := range m.Parts {
			if p.ToolCall != nil {
				calls++
				open = append(open, p.ToolCall.ID)
			}
			if r := p.ToolResult; r != nil {
				open = slices.DeleteFunc(open, func(id string) bool { return id == r.CallID })
			}
		}
	}
	return calls, open
}

// 停下一轮或 Ogma 崩溃，排队的消息都留在队列里，等用户发送或删除。
func TestQueueSurvivesStopAndCrash(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	for _, end := range []string{"stop", "crash"} {
		sid := h.session(work).ID
		h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "slow"}, nil)
		waitUntil(t, 15*time.Second, "slow turn", func() bool { return h.countEvents(sid, proto.EventTextDelta) > 0 })
		h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "waiting"}, nil)
		if end == "stop" {
			h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
		} else if err := syscall.Kill(h.srv.AgentPID(), syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, 15*time.Second, "turn end", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > 0 })
		var snap proto.Snapshot
		h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &snap)
		if snap.Running || len(snap.Queued) != 1 || snap.Queued[0].Text != "waiting" {
			t.Fatalf("after a %s the queue is %+v", end, snap.Queued)
		}
		var shown proto.Queue
		e, _ := h.lastEvent(sid, proto.EventQueue)
		_ = json.Unmarshal(e.Data, &shown)
		if len(shown.Items) != 1 || shown.Items[0].Text != "waiting" {
			t.Errorf("after a %s the window was told %+v", end, shown)
		}
		h.call(proto.MethodQueueEdit, proto.QueueEdit{SessionID: sid, ID: snap.Queued[0].ID, Action: "steer"}, nil)
		waitUntil(t, 15*time.Second, "sent by hand", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > 1 })
	}
}

// 第二个 Versta 打开同一份数据时，前一个正在进行的回合不能被标为中断。
func TestSecondVerstaLeavesTurnsAlone(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work, db := t.TempDir(), filepath.Join(t.TempDir(), "versta.db")
	first := harnessAt(t, work, cmd, home, db)
	sid := first.session(work).ID
	first.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "slow"}, nil)
	waitUntil(t, 15*time.Second, "slow turn", func() bool { return first.countEvents(sid, proto.EventTextDelta) > 0 })

	harnessAt(t, work, cmd, home, db)
	if ends, err := first.st.Events(t.Context(), sid, 0, 0, proto.EventTurnEnd); err != nil || len(ends) != 0 {
		t.Fatalf("the second one ended the turn: %v, %v", ends, err)
	}
	first.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	waitUntil(t, 15*time.Second, "its own end", func() bool { return first.countEvents(sid, proto.EventTurnEnd) == 1 })
}

func TestQueueAfterRestart(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work, db := t.TempDir(), filepath.Join(t.TempDir(), "versta.db")
	var sid string
	if !t.Run("enqueue", func(t *testing.T) {
		h := harnessAt(t, work, cmd, home, db)
		sid = h.session(work).ID
		h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "write a.txt v1"}, nil)
		waitUntil(t, 15*time.Second, "approval", func() bool { return h.countEvents(sid, proto.EventApprovalRequest) > 0 })
		for _, text := range []string{"remove", "kept", "later"} {
			h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: text}, nil)
		}
	}) {
		return
	}
	h := harnessAt(t, work, cmd, home, db)

	var snap proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &snap)
	if snap.Running || len(snap.Queued) != 3 || snap.Queued[0].Text != "remove" || snap.Queued[1].Text != "kept" {
		t.Fatalf("restored %+v", snap.Queued)
	}
	h.call(proto.MethodQueueEdit, proto.QueueEdit{SessionID: sid, ID: snap.Queued[2].ID, Action: "edit", Text: "edited"}, nil)
	h.call(proto.MethodQueueEdit, proto.QueueEdit{SessionID: sid, ID: snap.Queued[0].ID, Action: "remove"}, nil)
	h.call(proto.MethodQueueEdit, proto.QueueEdit{SessionID: sid, ID: snap.Queued[1].ID, Action: "steer"}, nil)
	waitUntil(t, 15*time.Second, "manual send", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > 0 })
	var after proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &after)
	pending, err := h.st.PendingPrompts(context.Background(), sid)
	if err != nil || after.Running || len(after.Queued) != 1 || len(pending) != 1 || pending[0].Text != "edited" || !after.Queued[0].Paused {
		t.Fatalf("queue %+v, stored %+v, err %v", after.Queued, pending, err)
	}
	var page proto.EventPage
	h.call(proto.MethodEvents, proto.EventsQuery{SessionID: sid}, &page)
	if b, _ := json.Marshal(page.Events); !strings.Contains(string(b), "echo: kept") {
		t.Fatal("selected prompt did not run")
	}
	h.call(proto.MethodQueueEdit, proto.QueueEdit{SessionID: sid, Action: "resume"}, nil)
	waitUntil(t, 10*time.Second, "resumed queue", func() bool { return h.countEvents(sid, proto.EventTurnEnd) == 2 })
}

func TestDraftImageAfterRestart(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work, db := t.TempDir(), filepath.Join(t.TempDir(), "versta.db")
	var sid string
	data := []byte("\x89PNG\r\n\x1a\nfixture")
	if !t.Run("save", func(t *testing.T) {
		h := harnessAt(t, work, cmd, home, db)
		sid = h.session(work).ID
		images := []proto.Image{{Name: "shot.png", ID: "i", MediaType: "image/png", Data: data}}
		h.call(proto.MethodDraftSet, proto.DraftSet{SessionID: sid, Images: &images}, nil)
		h.call(proto.MethodDraftSet, proto.DraftSet{SessionID: sid, Text: "explain"}, nil)
	}) {
		return
	}
	h := harnessAt(t, work, cmd, home, db)
	h.nextID = 100
	var snap proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &snap)
	if snap.Draft != "explain" || len(snap.DraftImages) != 1 || snap.DraftImages[0].Name != "shot.png" || !bytes.Equal(snap.DraftImages[0].Data, data) {
		t.Fatal("draft did not round-trip")
	}
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: snap.Draft, Images: snap.DraftImages}, nil)
	var after proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &after)
	if len(after.DraftImages) != 0 {
		t.Fatal("sent attachment stayed in the draft")
	}
}

func TestQueueAcrossSessions(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	a, b := h.session(work).ID, h.session(work).ID
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: a, Text: "slow"}, nil)
	var result proto.PromptResult
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: b, Text: "second", Steer: true}, &result)
	var snap proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: b}, &snap)
	if !result.Queued || snap.Running || len(snap.Queued) != 1 || snap.Queued[0].WaitingFor != a {
		t.Fatalf("not waiting for first session: %+v", snap)
	}
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: a}, nil)
	waitUntil(t, 10*time.Second, "second session", func() bool { return h.countEvents(b, proto.EventTurnEnd) == 1 })
}

func TestRestoreSessionBackup(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	original := h.session(work)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: original.ID, Text: "history"}, nil)
	waitUntil(t, 10*time.Second, "completed turn", func() bool { return h.countEvents(original.ID, proto.EventTurnEnd) == 1 })
	h.call(proto.MethodDraftSet, proto.DraftSet{SessionID: original.ID, Text: "draft"}, nil)
	file := proto.BackupFile{Path: filepath.Join(t.TempDir(), "session.json"), SessionID: original.ID}
	h.call(proto.MethodBackup, file, nil)
	var copy proto.Session
	h.call(proto.MethodRestore, proto.BackupFile{Path: file.Path, Cwd: work}, &copy)
	var snap proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: copy.ID}, &snap)
	if copy.ID == original.ID || snap.Draft != "draft" || snap.Running || snap.Session.Mode != "ask" {
		t.Fatalf("bad restore: %+v", snap)
	}
	for _, id := range []string{original.ID, copy.ID} {
		var page proto.EventPage
		h.call(proto.MethodEvents, proto.EventsQuery{SessionID: id}, &page)
		if b, _ := json.Marshal(page.Events); !strings.Contains(string(b), "echo: history") {
			t.Fatal("missing history", id)
		}
	}
}

func TestElectronBackup(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	file := filepath.Join(t.TempDir(), "old.json")
	data := `{"format":"versta-session","version":1,"session":{"title":"old","draft":"continue","mode":"full"},
 "messages":[
  {"kind":"user","text":"research","state":"done"},
  {"kind":"assistant","text":"found","state":"done"},
  {"kind":"approval","text":"not granted","state":"pending"},
  {"kind":"user","text":"unconfirmed request","state":"pending"},
  {"kind":"tool","text":"interrupted tool","state":"running"}
 ],"queuedInputs":[{"text":"never run"}],"assets":[]}`
	if err := os.WriteFile(file, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	var x proto.Session
	h.call(proto.MethodRestore, proto.BackupFile{Path: file, Cwd: work}, &x)
	var snap proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: x.ID}, &snap)
	if snap.Draft != "continue" || snap.Session.Mode != "ask" || snap.Running || len(snap.Queued)+len(snap.Approvals) != 0 {
		t.Fatalf("unsafe restore %+v", snap)
	}
	reply := h.answer(x.ID, "next")
	if !strings.Contains(reply, "found") {
		t.Fatal(reply)
	}
	for _, omitted := range []string{"never run", "not granted", "unconfirmed request", "interrupted tool"} {
		if strings.Contains(reply, omitted) {
			t.Fatalf("sent expired history %q to model", omitted)
		}
	}
	if got := h.answer(x.ID, "again"); got != "echo: again" {
		t.Fatal(got)
	}
}

func TestDirectoryAndConcurrencyQueue(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "nested")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	h := startHarness(t, root)
	a, b, c := h.session(root).ID, h.session(child).ID, h.session(t.TempDir()).ID
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: a, Text: "slow"}, nil)
	var result proto.PromptResult
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: b, Text: "nested"}, &result)
	if !result.Queued {
		t.Fatal("nested directory ran concurrently")
	}
	h.call(proto.MethodSetSettings, proto.Settings{MaxConcurrent: 1}, nil)
	result = proto.PromptResult{}
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: c, Text: "other"}, &result)
	if !result.Queued {
		t.Fatal("concurrency cap ignored")
	}
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: a}, nil)
	waitUntil(t, 10*time.Second, "both queued sessions", func() bool {
		return h.countEvents(b, proto.EventTurnEnd) == 1 && h.countEvents(c, proto.EventTurnEnd) == 1
	})
}
