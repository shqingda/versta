package ogma_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// TestA2CodexRealPlanDevReviewDeliver verifies A2 (Codex real plan, dev,
// native /review, and commit/testCommit/PR delivery) via the user-authorized
// local Codex CLI. Opt-in only: requires VERSTA_LIVE_CODEX=1 and never runs in
// offline CI/S0.
func TestA2CodexRealPlanDevReviewDeliver(t *testing.T) {
	if os.Getenv("VERSTA_LIVE_CODEX") != "1" {
		t.Skip("set VERSTA_LIVE_CODEX=1 to run authorized real Codex CLI live verification")
	}
	codexBin, err := exec.LookPath("codex")
	if err != nil {
		home, _ := os.UserHomeDir()
		cand := filepath.Join(home, ".local", "bin", "codex")
		if _, statErr := os.Stat(cand); statErr == nil {
			codexBin = cand
		} else {
			t.Fatalf("codex CLI required: %v", err)
		}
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

	work := t.TempDir()
	remote := t.TempDir()
	bin := t.TempDir()

	gitIn(t, remote, "init", "--bare", "-q", "-b", "main")
	gitIn(t, work, "init", "-q", "-b", "main")
	gitIn(t, work, "config", "user.name", "versta-a2")
	gitIn(t, work, "config", "user.email", "versta-a2@example.invalid")
	gitIn(t, work, "remote", "add", "origin", remote)

	initialGreet := "export function greet(name) { return 'hi ' + name; }\n"
	if err := os.WriteFile(filepath.Join(work, "greet.mjs"), []byte(initialGreet), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "test.mjs"), []byte("import assert from 'node:assert/strict';\nimport { greet } from './greet.mjs';\nassert.equal(greet('Versta'), 'Hello, Versta!');\nconsole.log('CODEX_TEST_PASS');\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "init")
	gitIn(t, work, "push", "-q", "-u", "origin", "main")
	gitIn(t, work, "checkout", "-q", "-b", "feat/codex-a2")

	// Local gh shim for delivery verification without mutating any external GitHub repo.
	ghScript := `#!/bin/sh
case "$1 $2" in
  "pr create") exit 0 ;;
  "pr view") echo '{"number":101,"url":"https://example.invalid/pr/101","state":"OPEN","statusCheckRollup":[{"conclusion":"SUCCESS","name":"ci"}]}' ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(ghScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	db := filepath.Join(t.TempDir(), "versta.db")
	h := harnessAt(t, work, []string{bun, "--smol", script}, t.TempDir(), db)
	h.call(proto.MethodSetSettings, proto.Settings{
		External: []proto.ExternalAgent{{ID: "codex", Enabled: true, Path: codexBin}},
	}, nil)

	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd:    work,
		Engine: "codex",
		Mode:   "full",
		Effort: "low",
		Title:  "A2-codex-live",
	}, &sess)

	waitTurn := func(label string, prevEnds int) string {
		t.Helper()
		waitUntil(t, 180*time.Second, label, func() bool {
			return h.countEvents(sess.ID, proto.EventTurnEnd) > prevEnds
		})
		end := lastTurnEnd(t, h, sess.ID)
		if end.Error != "" {
			t.Fatalf("%s failed: %+v", label, end)
		}
		msgs, err := h.st.Events(t.Context(), sess.ID, 0, 0, proto.EventMessage)
		if err != nil || len(msgs) == 0 {
			t.Fatalf("%s missing messages: err=%v len=%d", label, err, len(msgs))
		}
		var m proto.Message
		_ = json.Unmarshal(msgs[len(msgs)-1].Data, &m)
		var sb strings.Builder
		for _, p := range m.Parts {
			sb.WriteString(p.Text)
		}
		return strings.TrimSpace(sb.String())
	}

	// 1. Plan mode (collaborationMode=plan)
	started := time.Now()
	planAgent := proto.AgentPlan
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sess.ID, Agent: &planAgent}, nil)
	ends := h.countEvents(sess.ID, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Inspect greet.mjs and test.mjs and propose a concise 2-step plan to make node test.mjs pass. Do not edit any files yet.",
	}, nil)
	planText := waitTurn("codex plan turn", ends)
	if planText == "" {
		t.Fatal("empty plan response from Codex")
	}
	afterPlan, _ := os.ReadFile(filepath.Join(work, "greet.mjs"))
	if string(afterPlan) != initialGreet {
		t.Fatalf("plan mode mutated greet.mjs unexpectedly:\n%s", afterPlan)
	}

	// 2. Dev mode (implement the fix and verify test.mjs)
	buildAgent := ""
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sess.ID, Agent: &buildAgent}, nil)
	ends = h.countEvents(sess.ID, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "Now implement the fix in greet.mjs so greet(name) returns 'Hello, ' + name + '!' and run `node test.mjs` to confirm it prints CODEX_TEST_PASS.",
	}, nil)
	_ = waitTurn("codex dev turn", ends)

	out, err := exec.Command("node", filepath.Join(work, "test.mjs")).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "CODEX_TEST_PASS") {
		t.Fatalf("independent node test.mjs failed after Codex dev turn: err=%v out=%s", err, out)
	}

	// 3. Native Codex /review (review/start on uncommitted changes)
	ends = h.countEvents(sess.ID, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text:      "/review",
	}, nil)
	reviewText := waitTurn("codex native /review turn", ends)
	if reviewText == "" {
		t.Fatal("empty native /review response from Codex")
	}

	// 4. Deliver: commit, clean-checkout testCommit, push + PR creation
	var committed proto.Workspace
	h.call(proto.MethodCommit, proto.Commit{Cwd: work, Message: "fix greet formatting via codex"}, &committed)
	headBytes, err := exec.Command("git", "-C", work, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(string(headBytes))

	var testRes proto.TestResult
	h.call(proto.MethodTestCommit, proto.CommitTest{Cwd: work, Head: head, Command: "node test.mjs"}, &testRes)
	if !testRes.Passed || !strings.Contains(testRes.Output, "CODEX_TEST_PASS") {
		t.Fatalf("clean-checkout testCommit failed: %+v", testRes)
	}

	var prWS proto.Workspace
	h.call(proto.MethodCreatePR, proto.CreatePR{Cwd: work, Title: "A2 Codex Greet Fix", Head: head}, &prWS)
	if prWS.PR == nil || prWS.PR.Number != 101 || prWS.PR.Checks != "pass" {
		t.Fatalf("unexpected PR result: %+v", prWS.PR)
	}
	remoteHead, err := exec.Command("git", "-C", remote, "rev-parse", "feat/codex-a2").Output()
	if err != nil || strings.TrimSpace(string(remoteHead)) != head {
		t.Fatalf("remote branch mismatch: got=%q want=%q err=%v", remoteHead, head, err)
	}

	t.Logf("A2 CODEX PASS: cli=%s elapsed=%v planLen=%d reviewLen=%d pr=#%d rev=%s",
		codexBin, time.Since(started).Round(time.Millisecond), len(planText), len(reviewText), prWS.PR.Number, head[:8])
	_ = fmt.Sprintf("plan=%d review=%d", len(planText), len(reviewText))
}
