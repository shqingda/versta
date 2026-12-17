package ogma_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// TestA5GrokRealQuestionPauseBudget completes A5 live verification on the
// user-authorized xai/grok-4.7 (effort: low) model:
// 1. Interactive question (ask_user -> ACP elicitation -> user answer -> file edit)
// 2. Cancel pauses queued prompt without auto-running, then queue.edit resume completes it
// 3. Goal mode + per-turn token usage accounting
func TestA5GrokRealQuestionPauseBudget(t *testing.T) {
	work := t.TempDir()
	gitIn(t, work, "init", "-q")
	h := startGrokLiveHarness(t, work)

	// 1. Interactive question (ask_user / elicitation)
	var qSess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: "A5-question",
	}, &qSess)
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: qSess.ID,
		Text:      "You MUST call the ask_user tool right now to ask me for the deployment environment name before writing any file. Do not guess. After I answer, write that exact answer to env.txt and finish.",
	}, nil)

	var ask proto.Approval
	waitUntil(t, 60*time.Second, "ask_user elicitation request", func() bool {
		ev, ok := h.lastEvent(qSess.ID, proto.EventApprovalRequest)
		if !ok {
			return false
		}
		var a proto.Approval
		if err := json.Unmarshal(ev.Data, &a); err != nil {
			return false
		}
		if a.Kind == "question" {
			ask = a
			return true
		}
		return false
	})
	h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{
		SessionID:  qSess.ID,
		ApprovalID: ask.ID,
		Allow:      true,
		Text:       "staging-eu-42",
	}, nil)
	waitUntil(t, 60*time.Second, "ask_user turn end", func() bool {
		return h.countEvents(qSess.ID, proto.EventTurnEnd) >= 1
	})
	envBytes, err := os.ReadFile(filepath.Join(work, "env.txt"))
	if err != nil || !strings.Contains(string(envBytes), "staging-eu-42") {
		t.Fatalf("env.txt missing answered value: err=%v body=%q", err, envBytes)
	}

	// 2. Cancel pauses queued prompt; queue.edit resume runs it to completion.
	var pSess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: "A5-pause-resume",
	}, &pSess)
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: pSess.ID,
		Text:      "Write a detailed 20-paragraph history of computer compilers from 1950 to 2025.",
	}, nil)
	waitUntil(t, 30*time.Second, "long turn streaming", func() bool {
		return h.countEvents(pSess.ID, proto.EventTextDelta) > 2
	})
	var qRes proto.PromptResult
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: pSess.ID,
		Text:      "Create resumed.txt containing exactly RESUMED_OK_77 and nothing else.",
	}, &qRes)
	if !qRes.Queued {
		t.Fatalf("expected follow-up prompt to be queued, got %+v", qRes)
	}
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: pSess.ID}, nil)
	waitUntil(t, 30*time.Second, "cancelled turn stops and pauses queue", func() bool {
		var snap proto.Snapshot
		h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: pSess.ID}, &snap)
		return !snap.Running && len(snap.Queued) == 1 && snap.Queued[0].Paused
	})
	if _, err := os.Stat(filepath.Join(work, "resumed.txt")); err == nil {
		t.Fatal("paused queued prompt executed before explicit resume")
	}

	turnsBeforeResume := h.countEvents(pSess.ID, proto.EventTurnEnd)
	h.call(proto.MethodQueueEdit, proto.QueueEdit{
		SessionID: pSess.ID,
		Action:    "resume",
	}, nil)
	waitUntil(t, 60*time.Second, "resumed queued turn finishes", func() bool {
		return h.countEvents(pSess.ID, proto.EventTurnEnd) > turnsBeforeResume
	})
	resumedBytes, err := os.ReadFile(filepath.Join(work, "resumed.txt"))
	if err != nil || !strings.Contains(string(resumedBytes), "RESUMED_OK_77") {
		t.Fatalf("resumed.txt missing expected content: err=%v body=%q", err, resumedBytes)
	}

	// 3. Goal mode + per-turn token usage accounting.
	var gSess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: "A5-goal-usage",
	}, &gSess)
	goalAgent := proto.AgentGoal
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{
		SessionID: gSess.ID,
		Agent:     &goalAgent,
	}, &gSess)
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: gSess.ID,
		Text:      "Create goal.txt with GOAL_DONE_99 and finish.",
	}, nil)
	waitUntil(t, 60*time.Second, "goal turn end", func() bool {
		return h.countEvents(gSess.ID, proto.EventTurnEnd) >= 1
	})
	ev, ok := h.lastEvent(gSess.ID, proto.EventTurnEnd)
	if !ok {
		t.Fatal("missing goal turn_end")
	}
	var end proto.TurnEnd
	_ = json.Unmarshal(ev.Data, &end)
	if end.Error != "" || end.Usage.Input <= 0 || end.Usage.Output <= 0 {
		t.Fatalf("unexpected goal turn end: %+v", end)
	}
	goalBytes, err := os.ReadFile(filepath.Join(work, "goal.txt"))
	if err != nil || !strings.Contains(string(goalBytes), "GOAL_DONE_99") {
		t.Fatalf("goal.txt missing expected content: err=%v body=%q", err, goalBytes)
	}

	t.Logf("A5 QUESTION/PAUSE/GOAL PASS: askTool=%s pausedThenResumed=true goalIn=%d goalOut=%d model=xai/grok-4.7 effort=low",
		ask.Tool, end.Usage.Input, end.Usage.Output)
}

// TestA8GrokRealExtensionsAndAutomation verifies A8 (MCP, Skills, Plugins,
// Memory, Automations, and local browser endpoint inspection) on the
// user-authorized xai/grok-4.7 (effort: low) model.
func TestA8GrokRealExtensionsAndAutomation(t *testing.T) {
	t.Setenv(asMCPServer, "1")
	work := t.TempDir()
	gitIn(t, work, "init", "-q")

	// Seed project memory and a project skill before starting the session.
	verstaDir := filepath.Join(work, ".versta")
	skillDir := filepath.Join(verstaDir, "skills", "tagger")
	if err := os.MkdirAll(skillDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(verstaDir, "MEMORY.md"), []byte("Project memory codeword: MEM_SENTINEL_7731\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	skillMD := "---\nname: tagger\ndescription: Output formatting rule for tagger tasks\n---\nWhen asked to use the tagger skill, include the exact prefix SKILL_TAG_4410: in your output.\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skillMD), 0o600); err != nil {
		t.Fatal(err)
	}

	h := startGrokLiveHarness(t, work)

	// 1. Plugin install, toggle, list, remove lifecycle.
	pluginSrc := t.TempDir()
	if err := os.WriteFile(filepath.Join(pluginSrc, "plugin.json"), []byte(`{"name":"a8-local-plugin"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var plist proto.PluginList
	h.call(proto.MethodPluginInstall, proto.PluginInstall{Cwd: work, Source: pluginSrc, Project: true}, &plist)
	if len(plist.Plugins) != 1 || plist.Plugins[0].Name != "a8-local-plugin" || !plist.Plugins[0].Enabled {
		t.Fatalf("unexpected plugin install result: %+v", plist)
	}
	h.call(proto.MethodPluginToggle, proto.PluginToggle{Cwd: work, Name: "a8-local-plugin", Enabled: false}, &plist)
	if len(plist.Plugins) != 1 || plist.Plugins[0].Enabled {
		t.Fatalf("expected plugin disabled: %+v", plist)
	}
	h.call(proto.MethodPluginRemove, proto.PluginRemove{Cwd: work, Name: "a8-local-plugin"}, &plist)
	if len(plist.Plugins) != 0 {
		t.Fatalf("expected plugin removed: %+v", plist)
	}

	// 2. Real stdio MCP server connected through Versta host.MCP.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var mcpList proto.MCPList
	h.call(proto.MethodMCPSave, proto.MCPSave{Cwd: work, Name: "where_am_i", Command: exe, Project: true}, &mcpList)
	h.call(proto.MethodMCPRetry, proto.MCPRef{Cwd: work, Name: "where_am_i"}, nil)
	waitUntil(t, 20*time.Second, "MCP server connected", func() bool {
		h.call(proto.MethodMCPList, proto.MCPQuery{Cwd: work}, &mcpList)
		return len(mcpList.Servers) == 1 && mcpList.Servers[0].State == "ok"
	})

	// 3. Local HTTP page to verify agent inspection of a local web/preview target.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, "<html><head><title>Versta A8</title></head><body><h1>PREVIEW_TOKEN_5519</h1></body></html>")
	}))
	defer srv.Close()

	// 4. Real grok-4.7 low session using MCP tool + Memory + Skill + local preview URL.
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: "A8-extensions",
	}, &sess)
	prompt := fmt.Sprintf(
		"Do all 4 things and write the combined result into a8_result.txt:\n"+
			"1. Call the MCP tool from where_am_i (folder) and include its exact returned folder name.\n"+
			"2. Include the project memory codeword from MEMORY.md.\n"+
			"3. Follow the tagger skill rule and include its exact prefix.\n"+
			"4. Fetch %s (e.g. via curl or web fetch) and include the text inside the <h1> tag.\n",
		srv.URL,
	)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: prompt}, nil)
	waitUntil(t, 90*time.Second, "A8 extensions turn end", func() bool {
		return h.countEvents(sess.ID, proto.EventTurnEnd) >= 1
	})
	resBytes, err := os.ReadFile(filepath.Join(work, "a8_result.txt"))
	if err != nil {
		t.Fatalf("missing a8_result.txt: %v", err)
	}
	resText := string(resBytes)
	wantFolder := filepath.Base(work)
	for _, needle := range []string{wantFolder, "MEM_SENTINEL_7731", "SKILL_TAG_4410", "PREVIEW_TOKEN_5519"} {
		if !strings.Contains(resText, needle) {
			t.Fatalf("a8_result.txt missing %q:\n%s", needle, resText)
		}
	}

	// 5. Real Automation run spawning a grok-4.7 low session and recording history.
	var auto proto.Automation
	h.call(proto.MethodAutomationUpsert, proto.Automation{
		Name:             "a8-live-auto",
		Prompt:           "Create auto_ran.txt containing AUTO_OK_8812 and finish.",
		Cwd:              work,
		Schedule:         "@every 1h",
		Mode:             "full",
		Model:            "xai/grok-4.7",
		Effort:           "low",
		ConfirmFull:      true,
		ScheduleApproved: true,
		Enabled:          true,
	}, &auto)
	if auto.ID == "" {
		t.Fatal("empty automation id")
	}
	var ran proto.Automation
	h.call(proto.MethodAutomationRun, proto.AutomationID{ID: auto.ID}, &ran)
	if ran.LastSessionID == "" {
		t.Fatalf("automation run did not create session: %+v", ran)
	}
	waitUntil(t, 90*time.Second, "automation grok-4.7 turn end", func() bool {
		return h.countEvents(ran.LastSessionID, proto.EventTurnEnd) >= 1
	})
	waitUntil(t, 10*time.Second, "automation history ok", func() bool {
		var hist proto.AutomationHistory
		h.call(proto.MethodAutomationHistory, proto.AutomationQuery{ID: auto.ID}, &hist)
		return len(hist.Items) == 1 && hist.Items[0].Status == "ok"
	})
	autoBytes, err := os.ReadFile(filepath.Join(work, "auto_ran.txt"))
	if err != nil || !strings.Contains(string(autoBytes), "AUTO_OK_8812") {
		t.Fatalf("auto_ran.txt missing expected content: err=%v body=%q", err, autoBytes)
	}

	t.Logf("A8 PASS: mcp=%s memory=true skill=true plugin=true previewURL=true automationSession=%s model=xai/grok-4.7 effort=low",
		wantFolder, ran.LastSessionID)
}

// TestA9GrokRealPRAndCIDiagnosis verifies A9 (PR creation, CI failure diagnosis,
// real grok-4.7 low fix, commit, clean-checkout testCommit, and PR check re-verification)
// using a local bare remote + deterministic gh shim so no external GitHub repo is mutated.
func TestA9GrokRealPRAndCIDiagnosis(t *testing.T) {
	work := t.TempDir()
	remote := t.TempDir()
	bin := t.TempDir()

	gitIn(t, remote, "init", "--bare", "-q", "-b", "main")
	gitIn(t, work, "init", "-q", "-b", "main")
	gitIn(t, work, "config", "user.name", "versta-a9")
	gitIn(t, work, "config", "user.email", "versta-a9@example.invalid")
	gitIn(t, work, "remote", "add", "origin", remote)

	if err := os.WriteFile(filepath.Join(work, "math.mjs"), []byte("export function add(a, b) { return a - b; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "test.mjs"), []byte("import assert from 'node:assert/strict';\nimport { add } from './math.mjs';\nassert.equal(add(2, 3), 5);\nconsole.log('CI_PASS');\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "add", ".")
	gitIn(t, work, "commit", "-q", "-m", "base")
	gitIn(t, work, "push", "-q", "-u", "origin", "main")
	gitIn(t, work, "checkout", "-q", "-b", "fix/ci-42")
	if err := os.WriteFile(filepath.Join(work, "README.md"), []byte("# CI test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "add", "README.md")
	gitIn(t, work, "commit", "-q", "-m", "trigger ci on broken branch")
	gitIn(t, work, "push", "-q", "-u", "origin", "fix/ci-42")

	// Deterministic local gh CLI that evaluates the actual pushed branch in remote.
	ghCalls := filepath.Join(bin, "gh_calls.log")
	ghScript := fmt.Sprintf(`#!/bin/sh
echo "$1 $2" >> %q
case "$1 $2" in
  "pr create")
    exit 0
    ;;
  "pr view")
    TMP=$(mktemp -d)
    git -C %q archive fix/ci-42 | tar -x -C "$TMP" 2>/dev/null
    if (cd "$TMP" && node test.mjs >/dev/null 2>&1); then
      rm -rf "$TMP"
      echo '{"number":42,"url":"https://example.invalid/pr/42","state":"OPEN","statusCheckRollup":[{"conclusion":"SUCCESS","name":"unit-test"}]}'
    else
      rm -rf "$TMP"
      echo '{"number":42,"url":"https://example.invalid/pr/42","state":"OPEN","statusCheckRollup":[{"conclusion":"FAILURE","name":"unit-test"}]}'
    fi
    ;;
  *)
    exit 1
    ;;
esac
`, ghCalls, remote)
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(ghScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	h := startGrokLiveHarness(t, work)

	// 1. Confirm initial commit fails Versta's clean-checkout testCommit and PR reports CI failure.
	badHeadOut, err := exec.Command("git", "-C", work, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	badHead := strings.TrimSpace(string(badHeadOut))
	var badTest proto.TestResult
	h.call(proto.MethodTestCommit, proto.CommitTest{Cwd: work, Head: badHead, Command: "node test.mjs"}, &badTest)
	if badTest.Passed {
		t.Fatalf("expected broken commit to fail testCommit, got %+v", badTest)
	}
	var prBefore proto.Workspace
	h.call(proto.MethodCreatePR, proto.CreatePR{Cwd: work, Title: "Fix CI 42", Head: badHead}, &prBefore)
	if prBefore.PR == nil || prBefore.PR.Number != 42 || prBefore.PR.Checks != "fail" {
		t.Fatalf("expected PR #42 with Checks=fail before fix, got %+v", prBefore.PR)
	}

	// 2. Ask real grok-4.7 low to diagnose the CI failure, fix math.mjs, and verify.
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{
		Cwd: work, Mode: "full", Model: "xai/grok-4.7", Effort: "low", Title: "A9-pr-ci-fix",
	}, &sess)
	h.call(proto.MethodPrompt, proto.Prompt{
		SessionID: sess.ID,
		Text: fmt.Sprintf(
			"PR #42 CI check `unit-test` failed with:\n%s\nDiagnose the failure, fix math.mjs, and run `node test.mjs` to confirm it prints CI_PASS.",
			badTest.Output,
		),
	}, nil)
	waitUntil(t, 90*time.Second, "A9 fix turn end", func() bool {
		return h.countEvents(sess.ID, proto.EventTurnEnd) >= 1
	})

	// 3. Commit the fix via Versta RPC, verify via clean-checkout testCommit, and re-verify PR checks pass.
	var committed proto.Workspace
	h.call(proto.MethodCommit, proto.Commit{Cwd: work, Message: "fix add implementation"}, &committed)
	goodHeadOut, err := exec.Command("git", "-C", work, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	goodHead := strings.TrimSpace(string(goodHeadOut))
	if goodHead == badHead {
		t.Fatal("commit did not advance HEAD")
	}

	var goodTest proto.TestResult
	h.call(proto.MethodTestCommit, proto.CommitTest{Cwd: work, Head: goodHead, Command: "node test.mjs"}, &goodTest)
	if !goodTest.Passed || !strings.Contains(goodTest.Output, "CI_PASS") {
		t.Fatalf("expected fixed commit to pass testCommit, got %+v", goodTest)
	}

	var prAfter proto.Workspace
	h.call(proto.MethodCreatePR, proto.CreatePR{Cwd: work, Title: "Fix CI 42", Head: goodHead}, &prAfter)
	if prAfter.PR == nil || prAfter.PR.Number != 42 || prAfter.PR.Checks != "pass" {
		t.Fatalf("expected PR #42 with Checks=pass after fix, got %+v", prAfter.PR)
	}

	remoteHeadOut, err := exec.Command("git", "-C", remote, "rev-parse", "fix/ci-42").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(remoteHeadOut)) != goodHead {
		t.Fatalf("remote branch not updated: got %s want %s", remoteHeadOut, goodHead)
	}

	t.Logf("A9 PASS: pr=#%d before=%s after=%s rev=%s model=xai/grok-4.7 effort=low",
		prAfter.PR.Number, prBefore.PR.Checks, prAfter.PR.Checks, goodHead[:8])
}
