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

func TestOgmaStage4AccountsModelsShellCommitAutomation(t *testing.T) {
	work := t.TempDir()
	// Init a git repo in work so workspace.message has a real diff.
	git := func(args ...string) {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = work
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("config", "user.email", "test@example.com")
	git("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(work, "hello.txt"), []byte("v1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "hello.txt")
	git("commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(work, "hello.txt"), []byte("v2\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	h := startHarness(t, work)

	// 1. accounts.list & models.list
	var accounts []proto.Account
	h.call(proto.MethodAccounts, nil, &accounts)

	var models []proto.Model
	h.call(proto.MethodModels, proto.ModelsQuery{}, &models)
	foundFixture := false
	for _, m := range models {
		if m.ID == "fixture/m" || strings.HasSuffix(m.ID, "/m") {
			foundFixture = true
			break
		}
	}
	if !foundFixture {
		t.Fatalf("expected fixture model in models.list, got %+v", models)
	}

	// 2. settings.set & settings.get
	var saved proto.Settings
	h.call(proto.MethodSetSettings, proto.Settings{
		Mode:  "ask",
		Light: &proto.ModelRef{Account: "fixture", Model: "m"},
	}, &saved)
	if saved.Light == nil || saved.Light.Model != "m" {
		t.Fatalf("unexpected saved settings: %+v", saved)
	}

	// 3. !command (shell.run) + output attached to next prompt
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work}, &sess)
	sid := sess.ID

	h.call(proto.MethodShell, proto.ShellRun{SessionID: sid, Command: "echo shell-magic-42"}, nil)
	waitUntil(t, 5*time.Second, "shell event recorded", func() bool {
		return h.countEvents(sid, proto.EventShell) >= 1
	})
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "saw it?"}, nil)
	waitUntil(t, 15*time.Second, "prompt after shell finished", func() bool {
		return h.countEvents(sid, proto.EventTurnEnd) >= 1
	})
	var page proto.EventPage
	h.call(proto.MethodEvents, proto.EventsQuery{SessionID: sid}, &page)
	allJSON, _ := json.Marshal(page.Events)
	if !strings.Contains(string(allJSON), "shell-magic-42") {
		t.Fatalf("expected shell output in conversation, events: %s", allJSON)
	}

	// 4. workspace.message (commit message drafting)
	// 仅新文件名就超过 side_question 的上限，仍应能生成提交说明。
	for i := range 90 {
		name := fmt.Sprintf("%03d-%s", i, strings.Repeat("x", 180))
		if err := os.WriteFile(filepath.Join(work, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var cm proto.CommitMessage
	h.call(proto.MethodCommitMessage, proto.CommitMessageQuery{SessionID: sid, Cwd: work}, &cm)
	if strings.TrimSpace(cm.Message) == "" {
		t.Fatalf("expected non-empty drafted commit message")
	}
	cm = proto.CommitMessage{}
	h.call(proto.MethodCommitMessage, proto.CommitMessageQuery{SessionID: sid, Cwd: work, PR: true}, &cm)
	if cm.Message == "" || strings.Contains(cm.Message, "\n") || cm.Body == "" {
		t.Fatalf("drafted pull request: %+v", cm)
	}

	// 5. Automations: upsert + run now (uses host.Runner = ogma.Server)
	var auto proto.Automation
	h.call(proto.MethodAutomationUpsert, proto.Automation{
		Name:     "nightly check",
		Prompt:   "hello automation",
		Cwd:      work,
		Schedule: "0 9 * * *",
		Mode:     "ask",
		Enabled:  true,
	}, &auto)
	if auto.ID == "" {
		t.Fatalf("expected automation ID")
	}
	var ran proto.Automation
	h.call(proto.MethodAutomationRun, proto.AutomationID{ID: auto.ID}, &ran)
	if ran.LastSessionID == "" {
		t.Fatalf("expected automation run to create a session, got %+v", ran)
	}
	waitUntil(t, 15*time.Second, "automation session turn ended", func() bool {
		return h.countEvents(ran.LastSessionID, proto.EventTurnEnd) >= 1
	})

	waitUntil(t, 5*time.Second, "automation history committed", func() bool {
		var history proto.AutomationHistory
		h.call(proto.MethodAutomationHistory, proto.AutomationQuery{ID: auto.ID}, &history)
		return len(history.Items) == 1 && history.Items[0].Session == ran.LastSessionID && history.Items[0].Status == "ok"
	})

	// 6. Host extension queries (hooks.list, plugin.list, mcp.list)
	var hooks proto.HooksList
	h.call(proto.MethodHooksList, proto.HooksQuery{Cwd: work}, &hooks)
	var plugins proto.PluginList
	h.call(proto.MethodPluginList, proto.HooksQuery{Cwd: work}, &plugins)
	var mcps proto.MCPList
	h.call(proto.MethodMCPList, proto.MCPQuery{Cwd: work}, &mcps)
}

// The fixture has no billing endpoint. A missing extension on older builds
// must not result in "0% remaining" either.
func TestOgmaQuotaOffline(t *testing.T) {
	h := startHarness(t, t.TempDir())
	var q proto.AccountQuota
	h.call(proto.MethodQuota, proto.AccountRef{Account: "fixture"}, &q)
	if q.RemainingPct != -1 || q.Remaining != nil || (q.Status != "unsupported" && q.Status != "unavailable") {
		t.Fatal(q)
	}
	t.Logf("fixture quota: %s", q.Status)
}

func TestXAIQuotaRetry(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	grok := filepath.Join(dir, "grok")
	writeCLI := func(script string) {
		t.Helper()
		if err := os.WriteFile(grok, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeCLI("exit 1")
	h := startHarness(t, t.TempDir())
	var failed proto.AccountQuota
	h.call(proto.MethodQuota, proto.AccountRef{Account: "xai"}, &failed)
	if failed.Status != "unavailable" || failed.RemainingPct != -1 {
		t.Fatalf("expected a retryable failure, got %+v", failed)
	}

	// A slow usage read used to exceed the six-second CLI deadline.
	writeCLI(`[ "$1" = usage ] || exit 1
sleep 7
echo 'Plan: Premium'
echo 'Weekly limit: 2%'`)
	var q proto.AccountQuota
	h.call(proto.MethodQuota, proto.AccountRef{Account: "xai"}, &q)
	if q.Status != "" || q.Plan != "Premium" || q.RemainingPct != 98 || q.Window != "7d" {
		t.Fatalf("unexpected quota after retry: %+v", q)
	}
}
