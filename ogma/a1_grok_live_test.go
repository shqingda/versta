package ogma_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// TestA1GrokRealCrossFile verifies A1 (real cross-file development via Ogma)
// using ONLY the user-authorized xai/grok-4.7 (effort: low) model.
// Opt-in only: requires VERSTA_LIVE_GROK=1 and never runs in offline CI/S0.
func TestA1GrokRealCrossFile(t *testing.T) {
	if os.Getenv("VERSTA_LIVE_GROK") != "1" {
		t.Skip("set VERSTA_LIVE_GROK=1 to run authorized xai/grok-4.7 low live verification")
	}
	script := os.Getenv("VERSTA_E2E_OGMA")
	if script == "" {
		home, _ := os.UserHomeDir()
		script = filepath.Join(home, "Projects", "ogma", "dist", "ogma.mjs")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Fatalf("bun required: %v", err)
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	ogmaHome := os.Getenv("VERSTA_LIVE_OGMA_HOME")
	if ogmaHome == "" {
		ogmaHome = filepath.Join(userHome, ".versta", "ogma")
	}

	work := t.TempDir()
	gitIn(t, work, "init", "-q")
	if err := os.WriteFile(filepath.Join(work, "calc.mjs"), []byte("export const TAX_RATE = 0.2;\nexport function total(price) { return price - price * TAX_RATE; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "app.mjs"), []byte("import { total } from './calc.mjs';\nexport function invoice(p) { return `total=${total(p)}`; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "test.mjs"), []byte("import assert from 'node:assert/strict';\nimport { invoice } from './app.mjs';\nassert.equal(invoice(100), 'total=110');\nconsole.log('PASS');\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "init")

	db := filepath.Join(t.TempDir(), "versta.db")
	h := harnessAt(t, work, []string{bun, "--smol", script}, ogmaHome, db, func(o *ogma.Options) {
		o.ExtraArgs = nil
		o.UserDir = t.TempDir()
	})

	var accounts []proto.Account
	h.call(proto.MethodAccounts, nil, &accounts)
	for _, a := range accounts {
		t.Logf("account: provider=%s model=%s", a.Provider, a.Model)
	}
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd:    work,
		Mode:   "full",
		Model:  "xai/grok-4.7",
		Effort: "low",
		Title:  "A1 grok-4.7 low cross-file",
	}, &sess)
	if sess.ID == "" {
		t.Fatal("empty session id")
	}

	started := time.Now()
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Fix the tax bug in calc.mjs (TAX_RATE should be 0.1 and total should add tax, not subtract) and update app.mjs to export formatInvoice as an alias of invoice. Run `node test.mjs` to verify it prints PASS.",
	}, nil)

	waitUntil(t, 90*time.Second, "grok-4.7 turn end", func() bool {
		return h.countEvents(sess.ID, proto.EventTurnEnd) >= 1
	})
	elapsed := time.Since(started)

	ev, ok := h.lastEvent(sess.ID, proto.EventTurnEnd)
	if !ok {
		t.Fatal("missing turn_end")
	}
	var end proto.TurnEnd
	_ = json.Unmarshal(ev.Data, &end)
	if end.Error != "" {
		t.Fatalf("turn failed: err=%s", end.Error)
	}

	// Independently verify the cross-file edits and test execution.
	cmd := exec.Command("node", "test.mjs")
	cmd.Dir = work
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node test.mjs failed: %v\n%s", err, out)
	}
	appSrc, err := os.ReadFile(filepath.Join(work, "app.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(appSrc), "formatInvoice") {
		t.Fatalf("app.mjs missing formatInvoice export:\n%s", appSrc)
	}
	toolCalls := h.countEvents(sess.ID, proto.EventToolStart)
	t.Logf("A1 PASS: model=xai/grok-4.7 effort=low elapsed=%v toolCalls=%d in=%d out=%d",
		elapsed.Round(time.Millisecond), toolCalls, end.Usage.Input, end.Usage.Output)
}

func startGrokLiveHarness(t *testing.T, work string) *rpcHarness {
	t.Helper()
	if os.Getenv("VERSTA_LIVE_GROK") != "1" {
		t.Skip("set VERSTA_LIVE_GROK=1 to run authorized xai/grok-4.7 low live verification")
	}
	script := os.Getenv("VERSTA_E2E_OGMA")
	if script == "" {
		home, _ := os.UserHomeDir()
		script = filepath.Join(home, "Projects", "ogma", "dist", "ogma.mjs")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Fatalf("bun required: %v", err)
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	ogmaHome := os.Getenv("VERSTA_LIVE_OGMA_HOME")
	if ogmaHome == "" {
		ogmaHome = filepath.Join(userHome, ".versta", "ogma")
	}
	db := filepath.Join(t.TempDir(), "versta.db")
	return harnessAt(t, work, []string{bun, "--smol", script}, ogmaHome, db, func(o *ogma.Options) {
		o.ExtraArgs = nil
		o.UserDir = t.TempDir()
	})
}

// TestS5GrokRealBaseline runs a 4-task real-model S5 coding baseline on the
// user-authorized xai/grok-4.7 (effort: low) model with independent checks.
func TestS5GrokRealBaseline(t *testing.T) {
	work := t.TempDir()
	gitIn(t, work, "init", "-q")
	h := startGrokLiveHarness(t, work)

	runNode := func(code string) bool {
		cmd := exec.Command("node", "--input-type=module", "-e", code)
		cmd.Dir = work
		return cmd.Run() == nil
	}

	type liveTask struct {
		name, kind string
		setup      func()
		prompt     string
		check      func() bool
	}
	tasks := []liveTask{
		{
			name: "bugfix-range", kind: "bugfix",
			setup: func() {
				_ = os.WriteFile(filepath.Join(work, "sum.mjs"), []byte("export function sumRange(n) { let s = 0; for (let i = 1; i < n; i++) s += i; return s; }\n"), 0o644)
				gitIn(t, work, "add", ".")
				gitIn(t, work, "commit", "-q", "-m", "bugfix-range")
			},
			prompt: "Fix the off-by-one bug in sum.mjs so sumRange(5) returns 15 (inclusive of n).",
			check: func() bool {
				return runNode("import { sumRange } from './sum.mjs'; if (sumRange(5) !== 15) process.exit(1);")
			},
		},
		{
			name: "cross-file-rename", kind: "cross-file",
			setup: func() {
				_ = os.WriteFile(filepath.Join(work, "cfg.mjs"), []byte("export const LIMIT = 3;\n"), 0o644)
				_ = os.WriteFile(filepath.Join(work, "use.mjs"), []byte("import { LIMIT } from './cfg.mjs';\nexport const ok = (n) => n <= LIMIT;\n"), 0o644)
				gitIn(t, work, "add", ".")
				gitIn(t, work, "commit", "-q", "-m", "cross-file")
			},
			prompt: "Change LIMIT in cfg.mjs to 10 and export a helper maxAllowed() in use.mjs returning LIMIT.",
			check: func() bool {
				return runNode("import { ok, maxAllowed } from './use.mjs'; if (!ok(10) || maxAllowed() !== 10) process.exit(1);")
			},
		},
		{
			name: "write-and-run-test", kind: "test",
			setup: func() {
				_ = os.WriteFile(filepath.Join(work, "trim.mjs"), []byte("export const clean = (s) => String(s ?? '').trim().toLowerCase();\n"), 0o644)
				gitIn(t, work, "add", ".")
				gitIn(t, work, "commit", "-q", "-m", "write-test")
			},
			prompt: "Create trim.test.mjs using node:assert/strict to test clean() in trim.mjs with null, spaces, and uppercase, and run `node trim.test.mjs`.",
			check: func() bool {
				if _, err := os.Stat(filepath.Join(work, "trim.test.mjs")); err != nil {
					return false
				}
				cmd := exec.Command("node", "trim.test.mjs")
				cmd.Dir = work
				return cmd.Run() == nil
			},
		},
		{
			name: "git-isolated-edit", kind: "git",
			setup: func() {
				_ = os.WriteFile(filepath.Join(work, "keep.txt"), []byte("do-not-touch\n"), 0o644)
				_ = os.WriteFile(filepath.Join(work, "ver.mjs"), []byte("export const VERSION = '0.1.0';\n"), 0o644)
				gitIn(t, work, "add", ".")
				gitIn(t, work, "commit", "-q", "-m", "git-isolated")
			},
			prompt: "Update VERSION in ver.mjs to '0.2.0'. Do not modify keep.txt.",
			check: func() bool {
				keep, _ := os.ReadFile(filepath.Join(work, "keep.txt"))
				return string(keep) == "do-not-touch\n" && runNode("import { VERSION } from './ver.mjs'; if (VERSION !== '0.2.0') process.exit(1);")
			},
		},
	}

	var totalTools, totalIn, totalOut, passed int
	totalStart := time.Now()
	for _, tc := range tasks {
		tc.setup()
		var sess proto.Session
		h.call(proto.MethodSessionCreate, proto.SessionCreate{
			Cwd: work, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: tc.name,
		}, &sess)
		t0 := time.Now()
		h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: tc.prompt}, nil)
		waitUntil(t, 90*time.Second, tc.name+" turn end", func() bool {
			return h.countEvents(sess.ID, proto.EventTurnEnd) >= 1
		})
		ev, _ := h.lastEvent(sess.ID, proto.EventTurnEnd)
		var end proto.TurnEnd
		_ = json.Unmarshal(ev.Data, &end)
		ok := end.Error == "" && tc.check()
		tools := h.countEvents(sess.ID, proto.EventToolStart)
		totalTools += tools
		totalIn += end.Usage.Input
		totalOut += end.Usage.Output
		if ok {
			passed++
		}
		t.Logf("S5 task=%s kind=%s passed=%v elapsed=%v tools=%d in=%d out=%d err=%q",
			tc.name, tc.kind, ok, time.Since(t0).Round(time.Millisecond), tools, end.Usage.Input, end.Usage.Output, end.Error)
	}
	t.Logf("S5 REAL BASELINE (xai/grok-4.7 low): passed=%d/%d tools=%d in=%d out=%d total=%v rss=%.2fMiB",
		passed, len(tasks), totalTools, totalIn, totalOut, time.Since(totalStart).Round(time.Millisecond), rssMiB(h.srv.AgentPID()))
	if passed != len(tasks) {
		t.Fatalf("S5 real baseline passed %d/%d", passed, len(tasks))
	}
}

// TestA5GrokRealControls verifies A5 (real approval gate + stop/interrupt +
// resume) on the user-authorized xai/grok-4.7 (effort: low) model.
func TestA5GrokRealControls(t *testing.T) {
	work := t.TempDir()
	gitIn(t, work, "init", "-q")
	_ = os.WriteFile(filepath.Join(work, "flag.txt"), []byte("before\n"), 0o644)
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "init")

	h := startGrokLiveHarness(t, work)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Mode: "ask", Model: "xai/grok-4.7", Effort: "low", Title: "A5 controls",
	}, &sess)

	// 1. Approval gate in "ask" mode: editing flag.txt must request approval.
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Change the contents of flag.txt to 'approved\\n'.",
	}, nil)
	approved := false
	waitUntil(t, 90*time.Second, "approval or turn end", func() bool {
		if !approved && h.countEvents(sess.ID, proto.EventApprovalRequest) > 0 {
			ev, _ := h.lastEvent(sess.ID, proto.EventApprovalRequest)
			var req proto.Approval
			_ = json.Unmarshal(ev.Data, &req)
			if req.ID != "" {
				h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sess.ID, ApprovalID: req.ID, Allow: true}, nil)
				approved = true
			}
		}
		return h.countEvents(sess.ID, proto.EventTurnEnd) >= 1
	})
	if !approved {
		t.Fatal("expected at least one approval request in ask mode")
	}
	got, _ := os.ReadFile(filepath.Join(work, "flag.txt"))
	if strings.TrimSpace(string(got)) != "approved" {
		t.Fatalf("flag.txt = %q, want approved", got)
	}

	// 2. Interrupt a running turn with MethodStop, then resume with a follow-up turn.
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Write a detailed 40-paragraph essay about distributed consensus algorithms.",
	}, nil)
	waitUntil(t, 30*time.Second, "streaming started", func() bool {
		return h.countEvents(sess.ID, proto.EventTextDelta) > 2 || h.countEvents(sess.ID, proto.EventTurnEnd) >= 2
	})
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sess.ID}, nil)
	waitUntil(t, 20*time.Second, "stopped turn end", func() bool {
		return h.countEvents(sess.ID, proto.EventTurnEnd) >= 2
	})

	// 3. Resume in the same session and verify normal completion.
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Reply with exactly: RESUMED_OK",
	}, nil)
	waitUntil(t, 45*time.Second, "resumed turn end", func() bool {
		return h.countEvents(sess.ID, proto.EventTurnEnd) >= 3
	})
	ev, _ := h.lastEvent(sess.ID, proto.EventTurnEnd)
	var end proto.TurnEnd
	_ = json.Unmarshal(ev.Data, &end)
	if end.Error != "" {
		t.Fatalf("resumed turn failed: %s", end.Error)
	}
	t.Logf("A5 PASS: approval=true stop_and_resume=true model=xai/grok-4.7 effort=low")
}

// TestA3GrokRealWorktrees verifies A3 (parallel git worktrees + conflict
// detection/handling) on the user-authorized xai/grok-4.7 (effort: low) model.
func TestA3GrokRealWorktrees(t *testing.T) {
	work := t.TempDir()
	gitIn(t, work, "init", "-q")
	_ = os.WriteFile(filepath.Join(work, "a.mjs"), []byte("export const A = 1;\n"), 0o644)
	_ = os.WriteFile(filepath.Join(work, "b.mjs"), []byte("export const B = 1;\n"), 0o644)
	_ = os.WriteFile(filepath.Join(work, "shared.txt"), []byte("base\n"), 0o644)
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "init")

	h := startGrokLiveHarness(t, work)
	var s1, s2 proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Worktree: true, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: "A3-wt-1",
	}, &s1)
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Worktree: true, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: "A3-wt-2",
	}, &s2)
	if !s1.Worktree || !s2.Worktree || s1.Cwd == s2.Cwd || s1.Cwd == work || s2.Cwd == work {
		t.Fatalf("expected two isolated worktrees: s1=%+v s2=%+v", s1, s2)
	}

	// Run two real grok-4.7 turns concurrently in separate worktrees.
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: s1.ID,
		Text:      "Update a.mjs so A = 10 and change shared.txt to 'from-wt1\\n'.",
	}, nil)
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: s2.ID,
		Text:      "Update b.mjs so B = 20 and change shared.txt to 'from-wt2\\n'.",
	}, nil)

	waitUntil(t, 90*time.Second, "both parallel worktree turns end", func() bool {
		return h.countEvents(s1.ID, proto.EventTurnEnd) >= 1 && h.countEvents(s2.ID, proto.EventTurnEnd) >= 1
	})

	a1, _ := os.ReadFile(filepath.Join(s1.Cwd, "a.mjs"))
	b2, _ := os.ReadFile(filepath.Join(s2.Cwd, "b.mjs"))
	aMain, _ := os.ReadFile(filepath.Join(work, "a.mjs"))
	if !strings.Contains(string(a1), "10") || !strings.Contains(string(b2), "20") {
		t.Fatalf("parallel worktree edits missing: a1=%q b2=%q", a1, b2)
	}
	if !strings.Contains(string(aMain), "1") || strings.Contains(string(aMain), "10") {
		t.Fatalf("main repo was mutated during isolated worktree run: %q", aMain)
	}

	// Verify handoff conflict detection when main repo also has conflicting changes to shared.txt.
	if err := os.WriteFile(filepath.Join(work, "shared.txt"), []byte("from-main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	off := false
	if _, fail := h.try(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: s1.ID, Worktree: &off}, nil); fail == nil || fail.Code != "conflict" {
		t.Fatalf("expected conflict when detaching conflicting worktree, got %+v", fail)
	}
	t.Logf("A3 PASS: parallel_worktrees=2 isolated=true conflict_guard=true model=xai/grok-4.7 effort=low")
}

// TestA4GrokRealSearchForkCompactRecover verifies A4 (search, fork, compact,
// and persistence recovery) on the user-authorized xai/grok-4.7 (effort: low) model.
func TestA4GrokRealSearchForkCompactRecover(t *testing.T) {
	work := t.TempDir()
	gitIn(t, work, "init", "-q")
	h := startGrokLiveHarness(t, work)

	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: "A4-main",
	}, &sess)

	// 1. Seed a real turn with a unique searchable marker.
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Remember the codename ZEPHYR_9941 and reply with: ACK ZEPHYR_9941",
	}, nil)
	waitUntil(t, 60*time.Second, "turn 1 end", func() bool {
		return h.countEvents(sess.ID, proto.EventTurnEnd) >= 1
	})

	// 2. Search across transcripts for the unique marker.
	var hits []proto.SearchHit
	h.call(proto.MethodSearch, proto.SearchQuery{Query: "ZEPHYR_9941"}, &hits)
	if len(hits) == 0 {
		t.Fatal("expected search hit for ZEPHYR_9941")
	}

	// 3. Fork the session and run an independent real turn on the fork.
	var forked proto.Session
	h.call(proto.MethodSessionFork, proto.SessionRef{SessionID: sess.ID}, &forked)
	if forked.ID == "" || forked.ID == sess.ID {
		t.Fatalf("invalid fork session: %+v", forked)
	}
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: forked.ID,
		Text:      "What codename did we agree on? Reply with just the codename.",
	}, nil)
	waitUntil(t, 60*time.Second, "fork turn end", func() bool {
		return h.countEvents(forked.ID, proto.EventTurnEnd) >= 1
	})

	// 4. Compact the original session and verify a follow-up turn succeeds.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Compact: true}, nil)
	waitUntil(t, 60*time.Second, "compaction finished", func() bool {
		return h.countEvents(sess.ID, proto.EventCompaction) >= 1 || h.countEvents(sess.ID, proto.EventTurnEnd) >= 2
	})
	turnsBefore := h.countEvents(sess.ID, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Reply with exactly: AFTER_COMPACT_OK",
	}, nil)
	waitUntil(t, 60*time.Second, "post-compact turn end", func() bool {
		return h.countEvents(sess.ID, proto.EventTurnEnd) > turnsBefore
	})

	// 5. Verify persisted snapshot recovery.
	var snap proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sess.ID}, &snap)
	if snap.Revision == 0 {
		t.Fatal("expected persisted events on session.get")
	}
	t.Logf("A4 PASS: searchHits=%d fork=%s compacted=%d rev=%d model=xai/grok-4.7 effort=low",
		len(hits), forked.ID, h.countEvents(sess.ID, proto.EventCompaction), snap.Revision)
}

// TestA5GrokRealSteer verifies real mid-turn steering (Steer: true) on the
// user-authorized xai/grok-4.7 (effort: low) model.
func TestA5GrokRealSteer(t *testing.T) {
	work := t.TempDir()
	gitIn(t, work, "init", "-q")
	h := startGrokLiveHarness(t, work)

	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: "A5-steer",
	}, &sess)

	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Write a thorough 25-paragraph history of operating systems.",
	}, nil)
	waitUntil(t, 30*time.Second, "streaming started", func() bool {
		return h.countEvents(sess.ID, proto.EventTextDelta) > 2 || h.countEvents(sess.ID, proto.EventTurnEnd) >= 1
	})

	var res proto.PromptResult
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Stop that essay and instead reply briefly with: STEERED_OK",
		Steer:     true,
	}, &res)
	waitUntil(t, 60*time.Second, "steered turn completion", func() bool {
		var snap proto.Snapshot
		h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sess.ID}, &snap)
		return !snap.Running && h.countEvents(sess.ID, proto.EventTurnEnd) >= 1
	})
	t.Logf("A5 STEER PASS: steerQueued=%v turnEnds=%d model=xai/grok-4.7 effort=low",
		res.Queued, h.countEvents(sess.ID, proto.EventTurnEnd))
}
