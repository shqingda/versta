package view

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// scenesDir is where the page of `bun run dev:web` finds the scenes, by the
// name in ?scene=. They are made from today's code each time, never kept.
const scenesDir = "../web/src/testdata/scenes"

var sceneNow = time.Date(2026, 12, 26, 15, 42, 10, 0, time.Local)

func js(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

// sc is a store put into a state worth looking at.
type sc struct {
	*Store
	key int
}

func scene(t *testing.T) *sc {
	t.Helper()
	setLanguage("zh")
	s := NewStore("/Users/demo/Projects/shop", nil, func(Patch) {})
	s.now = func() time.Time { return sceneNow }
	s.c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Capabilities: proto.AllCapabilities()})
	s.c.Phase = client.Ready
	s.c.Settings = &proto.Settings{Language: "zh"}
	s.c.Accounts = []proto.Account{{ID: "xai", Name: "xAI"}}
	mk := func(id, title, cwd string, ago time.Duration) proto.Session {
		return proto.Session{ID: id, Title: title, Cwd: cwd, Account: "xai", Model: "grok-5", Mode: "auto", Created: sceneNow.Add(-ago), Updated: sceneNow.Add(-ago)}
	}
	s.c.Sessions = []proto.Session{
		mk("s1", "迁移支付 SDK 并补齐测试", "/Users/demo/Projects/shop", 3*time.Minute),
		mk("s2", "修复登录页在窄屏下的溢出", "/Users/demo/Projects/shop", 12*time.Minute),
		mk("s3", "把构建从 webpack 换成 vite", "/Users/demo/Projects/admin", 40*time.Minute),
		mk("s4", "排查订单重复扣款", "/Users/demo/Projects/shop", 2*time.Hour),
		mk("s5", "整理 API 文档", "/Users/demo/Projects/api", 26*time.Hour),
		mk("s6", "升级 Go 1.27", "/Users/demo/Projects/api", 50*time.Hour),
	}
	s.c.Marks = map[string]string{"s2": "wait", "s3": "run", "s4": "unread", "s5": "fail"}
	s.c.Current = &s.c.Sessions[0]
	s.c.Workspace.Branch = "main"
	s.c.Context = &proto.ContextUsage{Window: 256000, Used: 148000, System: 6000, Tools: 14000, Messages: 128000, CompactAt: 217000}
	s.c.Workspace.Files = []proto.ChangeFile{{Path: "/Users/demo/Projects/shop/src/refund.ts"}, {Path: "/Users/demo/Projects/shop/src/pay.ts"}}
	s.c.Workspace.Added, s.c.Workspace.Removed = 128, 46
	s.c.MCPFor, s.c.MCP = s.c.Current.Cwd, &proto.MCPList{Servers: []proto.MCPServer{{Name: "linear", State: "idle"}, {Name: "sentry", State: "auth"}}}
	s.instr = instructions{cwd: s.c.Current.Cwd, read: sceneNow, rows: []InstructionRow{
		{Path: "/Users/demo/.versta/ogma/AGENTS.md", Name: "AGENTS.md", Folder: "~/.versta/ogma"},
		{Path: s.c.Current.Cwd + "/AGENTS.md", Name: "AGENTS.md"},
	}}
	return &sc{Store: s}
}

func (s *sc) add(e client.Entry) *client.Entry {
	s.key++
	e.Key = s.key
	if e.Role == client.Tool && e.CallID == "" {
		e.CallID = fmt.Sprintf("c%d", s.key)
	}
	p := &e
	s.c.Entries = append(s.c.Entries, p)
	return p
}

func (s *sc) tool(turn int, name, detail string, args any, out string, done bool) *client.Entry {
	return s.add(client.Entry{Role: client.Tool, Text: name, Detail: detail, Args: js(args), Output: out, Done: done, Turn: turn, Began: sceneNow.Add(-192 * time.Second)})
}

// save projects the scene, in Chinese and in English, and with VERSTA_SCENES
// set writes both for the page to show.
func (s *sc) save(t *testing.T, name string) {
	t.Helper()
	for prefix, lang := range map[string]string{"": "zh", "en-": "en"} {
		setLanguage(lang)
		s.c.Settings.Language = lang
		s.calls = nil // rows are kept by entry, whatever else changed
		v := s.project()
		v.Rev = 1
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("VERSTA_SCENES") == "" {
			continue
		}
		if err := os.WriteFile(filepath.Join(scenesDir, prefix+name+".json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	setLanguage("zh")
}

// scenePlan is a plan of nine steps, as far as statuses say.
func scenePlan(turn int64, statuses ...string) *proto.Plan {
	texts := []string{
		"找出旧 SDK 的全部调用点", "新增 PaymentClient 适配层，保持对外签名不变", "迁移下单与退款流程",
		"迁移 webhook 验签，兼容新旧两种签名头", "迁移后台对账任务", "补单元测试与契约测试", "跑全部用例并修掉失败", "删除旧 SDK 依赖和配置", "更新 README 和升级说明",
	}
	p := &proto.Plan{ID: "p1", Title: "迁移支付 SDK，保持接口兼容", Approved: true, TurnSeq: turn}
	for i, st := range statuses {
		p.Steps = append(p.Steps, proto.PlanStep{Text: texts[i], Status: st})
	}
	return p
}

func (s *sc) opening(turn int) {
	s.add(client.Entry{Role: client.User, Text: "把支付模块从旧 SDK 迁移到新 SDK：对外接口保持不变，补齐测试，跑通全部用例，最后删掉旧依赖。", Turn: turn, Done: true})
	s.add(client.Entry{Role: client.Thinking, Text: "先弄清旧 SDK 的调用点，再决定适配层的边界……", Turn: turn, Done: true, Took: 8 * time.Second})
	s.tool(turn, "search", `"legacy-pay" in **/*.ts`, map[string]string{"pattern": "legacy-pay"}, "src/pay/client.ts:3\nsrc/pay/refund.ts:1", true)
	s.tool(turn, "read_file", "src/pay/client.ts", map[string]string{"path": "src/pay/client.ts"}, "import { Client } from 'legacy-pay'", true)
	s.tool(turn, "read_file", "src/pay/refund.ts", map[string]string{"path": "src/pay/refund.ts"}, "…", true)
	s.add(client.Entry{Role: client.Assistant, Text: "旧 SDK 一共 **14 处**调用，集中在下单、退款、webhook 和对账四块。我先加一层适配，再分块迁移。", Turn: turn, Done: true})
	s.tool(turn, "write_file", "src/pay/adapter.ts", map[string]string{"path": "src/pay/adapter.ts", "content": "export class PaymentClient {\n  constructor(private sdk: Sdk) {}\n}\n"}, "Created src/pay/adapter.ts (72 bytes)", true)
	s.tool(turn, "terminal_start", "", map[string]string{"command": "pnpm dev --port 4010"}, "Terminal 92ad01c8-dc15-466f-be0e-ad401aa4e733 started. Read output with terminal_read; stop it explicitly when finished.", true)
	s.tool(turn, "terminal_read", "", map[string]string{"id": "92ad01c8-dc15-466f-be0e-ad401aa4e733"}, "ready on http://localhost:4010", true)
	s.tool(turn, "tool_search", "", map[string]string{"query": "versta_page"}, "1 tool", true)
	s.tool(turn, "update_plan_step", "", map[string]any{"plan_id": "p1", "step": 3, "status": "in_progress"}, "ok", true)
}

func (s *sc) turns(n int, busy bool) {
	for i := 0; i < n; i++ {
		start := sceneNow.Add(-time.Duration(n-i) * 7 * time.Minute)
		tn := client.Turn{Seq: int64(i*100 + 1), Start: start, End: start.Add(6 * time.Minute), Done: true, StopReason: "end_turn", LastActivity: sceneNow}
		if busy && i == n-1 {
			tn.Done, tn.End, tn.StopReason = false, time.Time{}, ""
		}
		s.c.Turns = append(s.c.Turns, tn)
	}
	s.c.Busy = busy
}

// TestScenes makes the states the interface is checked in, from the code that
// makes the real ones: `bun run scenes`, then ?scene=NAME in `bun run dev:web`.
func TestScenes(t *testing.T) {
	if os.Getenv("VERSTA_SCENES") != "" {
		if err := os.MkdirAll(scenesDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	was := i18n.Locale()
	defer setLanguage(was)
	// A long command at work under a plan, prompts waiting.
	s := scene(t)
	s.turns(1, true)
	s.opening(0)
	s.add(client.Entry{Role: client.Assistant, Text: "适配层写好了，跑一遍支付相关的测试确认没有回归。", Turn: 0, Done: true})
	s.tool(0, "shell", "pnpm test --filter payments -- --run --reporter=verbose", map[string]string{"command": "pnpm test --filter payments -- --run --reporter=verbose"}, "", false).Tail = "✓ order.spec.ts > creates an order (41 ms)\n✓ order.spec.ts > keeps the old signature (12 ms)\n✓ refund.spec.ts > refunds part of an order (38 ms)\n✓ refund.spec.ts > refuses more than was paid (9 ms)\n"
	code := 1
	s.c.Jobs["s1"] = []proto.Job{
		{ID: "92ad01c8-dc15-466f-be0e-ad401aa4e733", Command: "pnpm dev --port 4010", Started: sceneNow.Add(-22 * time.Minute)},
		{ID: "j2", Command: "pnpm tsc --watch", Started: sceneNow.Add(-9 * time.Minute)},
		{ID: "j3", Command: "pnpm e2e --project webkit", Started: sceneNow.Add(-15 * time.Minute), Ended: sceneNow.Add(-11 * time.Minute), ExitCode: &code},
	}
	s.c.Plan = scenePlan(1, "completed", "completed", "in_progress", "pending", "pending", "pending", "pending", "pending", "pending")
	s.c.Accounts[0].Provider = "xai"
	s.c.Accounts[0].Subscription = true
	s.c.Accounts[0].Quota = &proto.AccountQuota{Plan: "Premium", RemainingPct: 72, UpdatedAt: sceneNow, Window: "7d"}
	s.stepTimes = planTiming{session: "s1", plan: s.c.Plan.ID, rows: make([]stepTiming, len(s.c.Plan.Steps))}
	for i, d := range []time.Duration{36 * time.Second, 2*time.Minute + 12*time.Second} {
		s.stepTimes.rows[i] = stepTiming{text: s.c.Plan.Steps[i].Text, elapsed: d}
	}
	s.stepTimes.rows[2] = stepTiming{text: s.c.Plan.Steps[2].Text, start: sceneNow.Add(-192 * time.Second)}
	s.c.Queued = []proto.Queued{{ID: "q1", Text: "顺便把超时时间从 5 秒改成 10 秒"}, {ID: "q2", Text: "完成后写一段给运营看的说明"}}
	s.save(t, "busy")
	s.c.Settings.Overview = true
	s.save(t, "background")

	// A new session.
	s = scene(t)
	s.save(t, "fresh")
	// One without a project, the overview left on: it has nothing to list.
	s.c.Current.Cwd, s.c.Workspace = "", client.Workspace{}
	s.c.Settings.Overview = true
	s.save(t, "no-project")

	// Three sub-agents at once.
	s = scene(t)
	s.turns(1, true)
	s.opening(0)
	s.add(client.Entry{Role: client.Assistant, Text: "下单、退款和 webhook 互不影响，分给三个子任务并行改。", Turn: 0, Done: true})
	for i, d := range []string{"迁移下单流程：src/pay/order.ts 及其调用方", "迁移退款流程：src/pay/refund.ts，注意部分退款", "迁移 webhook 验签：兼容新旧两种签名头"} {
		e := s.tool(0, "task", d, map[string]string{"prompt": d}, "", false)
		e.Steps = []string{"read_file\tsrc/pay/order.ts", []string{"edit_file\tsrc/pay/order.ts", "shell\tpnpm test refund", "search\tsignature"}[i]}
		switch i {
		case 1:
			e.Done, e.Output, e.Ended = true, "退款流程已迁移，部分退款的用例也补上了。", sceneNow.Add(-40*time.Second)
		case 2:
			e.Done, e.Failed, e.Output, e.Ended = true, true, "The sub-agent did not finish: xAI: 502 Bad Gateway\nIt made 6 successful tool calls.", sceneNow.Add(-70*time.Second)
		}
	}
	s.c.Plan = scenePlan(1, "completed", "completed", "in_progress", "pending", "pending", "pending", "pending", "pending", "pending")
	s.save(t, "agents")

	// A task graph.
	s = scene(t)
	s.turns(1, true)
	s.opening(0)
	e := s.tool(0, "run_tasks", "", map[string]any{}, "", false)
	e.Tasks = []*client.GraphTask{
		{ID: "scan", Description: "找出旧 SDK 的全部调用点", State: "done"},
		{ID: "order", Description: "迁移下单流程，保持对外签名不变，并补上失败重试的单元测试", After: []string{"scan"}, State: "run", Began: sceneNow.Add(-83 * time.Second), Steps: []string{"edit_file\tsrc/pay/order.ts"}},
		{ID: "refund", Description: "迁移退款流程", After: []string{"scan"}, State: "fail", Reason: "xAI: 502 Bad Gateway"},
		{ID: "docs", Description: "更新升级说明", After: []string{"order", "refund"}, State: "skip", Reason: "refund"},
		{ID: "accounts", Description: "迁移后台对账任务", After: []string{"order"}, State: ""},
	}
	s.save(t, "graph")

	// Several approvals at once, one from a sub-agent.
	s = scene(t)
	s.turns(1, true)
	s.opening(0)
	s.tool(0, "shell", "pnpm install @newpay/sdk", map[string]string{"command": "pnpm install @newpay/sdk"}, "", false)
	s.c.Plan = scenePlan(1, "completed", "completed", "in_progress", "pending", "pending", "pending", "pending", "pending", "pending")
	s.c.Approvals = []proto.Approval{
		{ID: "a1", CallID: "c12", Tool: "shell", Kind: "exec", Command: "pnpm install @newpay/sdk && pnpm dedupe", Args: js(map[string]string{"command": "x"}), Reason: "It runs without the sandbox: with network and access outside the workspace.", Rule: &proto.Rule{Tool: "shell", Prefix: "pnpm install", Unrestricted: true}},
		{ID: "a2", Tool: "edit_file", Kind: "write", Task: "迁移退款流程：src/pay/refund.ts，注意部分退款", Paths: []string{"src/pay/refund.ts"}, Args: js(map[string]string{"path": "src/pay/refund.ts", "old_text": "a", "new_text": "b"})},
		{ID: "a3", Tool: "shell", Kind: "exec", Command: "rm -rf dist", Args: js(map[string]string{"command": "rm -rf dist"})},
	}
	s.save(t, "approvals")

	// An edit to approve.
	s.c.Approvals = s.c.Approvals[1:]
	s.c.Approvals[0].Args = js(map[string]string{"path": "src/pay/refund.ts",
		"old_text": "import { Client } from 'legacy-pay';\n\nexport async function refund(id: string, cents: number) {\n  const c = new Client(key);\n  return c.refund(id, cents);\n}",
		"new_text": "import type { PaymentClient } from './adapter';\n\nexport async function refund(client: PaymentClient, id: string, cents: number) {\n  if (cents <= 0) throw new RangeError('amount');\n  return client.refund({ payment: id, amount: cents });\n}"})
	s.save(t, "approve-edit")

	// A question with choices.
	s.c.Entries[len(s.c.Entries)-1].Text = "ask_user"
	s.c.Approvals = []proto.Approval{{ID: "q", CallID: "c12", Tool: "ask_user", Kind: "question", Question: "旧签名头要保留多久？这会影响 webhook 的兼容代码要不要做成可关闭的开关。", Options: []string{"保留一个版本，下个版本删除", "一直兼容，做成配置开关", "直接切换，不保留"}}}
	s.save(t, "question")

	// A proposed plan.
	s = scene(t)
	s.turns(1, false)
	s.opening(0)
	s.add(client.Entry{Role: client.Assistant, Text: "计划如下，确认后我开始改。", Turn: 0, Done: true})
	s.c.Plan = scenePlan(1, "pending", "pending", "pending", "pending", "pending", "pending", "pending", "pending", "pending")
	s.c.Plan.Approved = false
	s.c.Current.Agent = proto.AgentPlan
	s.save(t, "plan-review")

	// A failed turn, the plan paused.
	s = scene(t)
	s.turns(1, false)
	s.opening(0)
	s.tool(0, "shell", "pnpm test --filter payments", map[string]string{"command": "pnpm test --filter payments"}, strings.Repeat("✓ order.spec.ts > creates an order\n", 44)+"✗ webhook.spec.ts > accepts the old header\n  AssertionError: expected 401 to be 200", true).Failed = true
	s.add(client.Entry{Role: client.Notice, Note: "retry", Text: "连接断开，正在重试（第 3 次）", Turn: 0, Done: true})
	s.add(client.Entry{Role: client.Notice, Note: "turn_fail", Text: "xAI: 502 Bad Gateway: upstream connect error or disconnect/reset before headers. reset reason: connection termination", Turn: 0, Done: true})
	s.c.Plan = scenePlan(1, "completed", "completed", "in_progress", "pending", "pending", "pending", "pending", "pending", "pending")
	s.c.Plan.Pause = &proto.PlanPause{Kind: "error", StepIndex: 3, Reason: "xAI: 502 Bad Gateway"}
	s.save(t, "failed")

	// The turn ended with only some of the requested work complete.
	s = scene(t)
	s.turns(1, false)
	s.opening(0)
	s.add(client.Entry{Role: client.Assistant, Text: "下单和退款已迁移。旧签名头的兼容测试失败，暂时保留旧 SDK。", Turn: 0, Done: true})
	s.c.Plan = scenePlan(1, "completed", "completed", "completed", "blocked", "skipped")
	s.c.Plan.Validation = "新旧签名头的兼容测试均通过"
	s.c.Plan.Steps[1].Evidence = proto.PlanEvidence{Recorded: 1, Completed: 2}
	s.c.Plan.Steps[3].Evidence = proto.PlanEvidence{Failed: 1}
	s.c.Plan.Steps[3].Note = "旧签名头返回 401"
	s.enginesOf, s.engineRows = s.c.Settings, []EngineRow{{ID: "codex", Enabled: true, Found: true}}
	s.c.Accounts = append(s.c.Accounts, proto.Account{ID: "local", Name: "本机模型"})
	s.c.Settings.Theme = "light"
	s.save(t, "plan-outcome")
	s.c.Settings.Theme = "dark"
	s.save(t, "plan-outcome-dark")

	// Out of steps, no plan.
	s = scene(t)
	s.turns(1, false)
	s.opening(0)
	s.add(client.Entry{Role: client.Notice, Note: "limit", Text: locales.PauseReasonStepLimit(), Turn: 0, Done: true})
	s.save(t, "limit")

	// The work stopped without an answer.
	s = scene(t)
	s.turns(1, false)
	s.opening(0)
	s.save(t, "no-reply")

	// Work done, a long answer.
	s = scene(t)
	s.turns(2, false)
	s.opening(0)
	s.add(client.Entry{Role: client.Assistant, Text: "第一步完成。", Turn: 0, Done: true})
	s.add(client.Entry{Role: client.User, Text: "继续，把剩下的都做完。", Turn: 1, Done: true})
	s.tool(1, "edit_file", "src/pay/order.ts", map[string]string{"path": "src/pay/order.ts", "old_text": "const c = new Client(key);", "new_text": "const c = createClient(key);\nconst o = c.orders;"}, "Updated src/pay/order.ts (1 replacement at line 12)", true)
	s.tool(1, "shell", "pnpm test", map[string]string{"command": "pnpm test"}, strings.Repeat("✓ order.spec.ts > creates an order\n", 90), true)
	s.add(client.Entry{Role: client.Assistant, Turn: 1, Done: true, Text: "# 迁移完成\n\n支付模块已经全部切到新 SDK，对外接口没有变化，**全部 312 个用例通过**。\n\n## 改了什么\n\n- 新增 `PaymentClient` 适配层，旧签名原样保留\n- 下单、退款、webhook、对账四块全部迁移\n- 删除 `legacy-pay` 依赖\n\n## 需要你留意\n\n1. webhook 同时接受新旧两种签名头，建议下个版本删掉旧的\n2. 退款金额现在会校验，小于等于 0 会报错\n\n### 数据对比\n\n| 指标 | 之前 | 之后 |\n| --- | ---: | ---: |\n| 依赖体积 | 1.8 MB | 420 KB |\n| 下单 P95 | 310 ms | 240 ms |\n\n```ts\nconst client = new PaymentClient(createSdk(env.PAY_KEY));\nawait client.refund({ payment: id, amount: 1200 });\n```\n\n如果要灰度，可以先只对 10% 的订单启用。"})
	s.c.Changes.Turns = []proto.ChangeTurn{{TurnSeq: 101, Files: []proto.ChangeFile{{Path: "src/pay/order.ts", Added: 48, Removed: 31}, {Path: "src/pay/refund.ts", Added: 22, Removed: 14}, {Path: "src/pay/webhook.ts", Added: 61, Removed: 12}, {Path: "package.json", Added: 1, Removed: 1}}}}
	s.save(t, "done")
	// Several changes in one edit to approve.
	s = scene(t)
	s.turns(1, true)
	s.opening(0)
	s.c.Approvals = []proto.Approval{{ID: "m1", Tool: "edit_file", Kind: "write", Paths: []string{"src/pay/refund.ts"},
		Args: js(map[string]any{"path": "src/pay/refund.ts", "edits": []map[string]string{{"oldText": "const c = new Client(key);", "newText": "const c = createClient(key);"}, {"oldText": "return c.refund(id, cents);", "newText": "return c.refunds.create({ id, cents });"}}})}}
	s.save(t, "approve-edits")

	// A proposed plan as it really comes: its text in the transcript, and the card.
	s = scene(t)
	s.turns(1, false)
	s.opening(0)
	pl := scenePlan(1, "pending", "pending", "pending", "pending", "pending", "pending", "pending", "pending", "pending")
	var texts []string
	for _, st := range pl.Steps {
		texts = append(texts, st.Text)
	}
	s.tool(0, "submit_plan", "", map[string]any{"title": pl.Title, "steps": texts, "validation": "pnpm test 全部通过；旧 SDK 不再出现在依赖里"}, "ok", true)
	pl.Approved, pl.Validation = false, "pnpm test 全部通过；旧 SDK 不再出现在依赖里"
	s.c.Plan = pl
	s.c.Current.Agent = proto.AgentPlan
	s.save(t, "plan-real")
	// The settings window, one per pane.
	for _, pane := range []string{"engines", "general", "look", "perms", "ext", "keys"} {
		s = scene(t)
		s.version = "0.3.10"
		s.c.Accounts = []proto.Account{{ID: "xai", Name: "xAI"}, {ID: "codex", Name: "ChatGPT", Subscription: true, Email: "me@example.com", Quota: &proto.AccountQuota{RemainingPct: 64, ResetAt: sceneNow.Add(3 * time.Hour)}}}
		s.prefs.open, s.prefs.pane, s.prefs.navigation = true, pane, 7
		s.c.Settings = &proto.Settings{Language: "zh", Account: "xai", Model: "grok-5", Rules: []proto.Rule{{Tool: "shell", Prefix: "pnpm test"}, {Tool: "shell", Prefix: "git status", Unrestricted: true}}}
		s.save(t, "settings-"+pane)
	}

	// The scheduled tasks page over an open session.
	s = scene(t)
	s.turns(1, false)
	s.opening(0)
	s.page = PageAutomations
	s.save(t, "automations")

	// The panel beside a session, with a tab of each kind.
	panel := func(files bool) *sc {
		s := scene(t)
		s.turns(2, false)
		s.opening(0)
		s.add(client.Entry{Role: client.Assistant, Turn: 0, Done: true, Text: "支付模块已经全部切到新 SDK，对外接口没有变化，312 个用例全部通过。"})
		cwd := s.c.Current.Cwd
		w := &s.c.Workspace
		w.Read, w.Base, w.Branch, w.Head, w.Message = 1, "main", "pay-sdk", "aaace7ca01", "迁移支付模块到新 SDK"
		w.MessageRead = 1
		if files {
			w.Diffs = map[string]proto.ChangeDiff{}
			for _, f := range [][3]string{
				{"src/pay/adapter.ts", "", "import { createSdk } from 'pay-sdk'\n\nexport class PaymentClient {\n  constructor(private sdk: Sdk) {}\n\n  async refund(input: Refund) {\n    return this.sdk.refunds.create(input)\n  }\n}\n"},
				{"src/pay/order.ts", "import { Client } from 'legacy-pay'\n\nexport async function placeOrder(input: Order) {\n  const c = new Client(key)\n  const total = sum(input.items)\n  return c.charge(total, input.id)\n}\n", "import { createClient } from './adapter'\n\nexport async function placeOrder(input: Order) {\n  const c = createClient(key)\n  const total = sum(input.items)\n  return c.orders.create({ total, id: input.id })\n}\n"},
				{"src/pay/refund.ts", "export async function refund(id: string, cents: number) {\n  return c.refund(id, cents)\n}\n", "export async function refund(id: string, cents: number) {\n  if (cents <= 0) throw new Error('金额必须大于 0')\n  return c.refunds.create({ id, cents })\n}\n"},
			} {
				d := proto.ChangeDiff{After: &f[2]}
				if f[1] != "" {
					d.Before = &f[1]
				}
				path := filepath.Join(cwd, f[0])
				w.Diffs[path] = d
				w.Files = append(w.Files, proto.ChangeFile{Path: path, Added: strings.Count(f[2], "\n"), Removed: strings.Count(f[1], "\n")})
			}
		}
		s.c.Settings.BrowserTabs = []string{"http://localhost:4010/orders"}
		s.c.Settings.BrowserRecent = []proto.RecentPage{{URL: "http://localhost:4010/orders", Title: "订单管理"}, {URL: "https://docs.pay-sdk.dev/refunds", Title: "退款接口"}}
		s.web.titles = map[string]string{"http://localhost:4010/orders": "订单管理"}
		s.c.Jobs["s1"] = []proto.Job{{ID: "92ad01c8-dc15-466f-be0e-ad401aa4e733", Command: "pnpm dev --port 4010", Started: sceneNow.Add(-22 * time.Minute)}}
		s.terms.shell = "/bin/zsh"
		s.terms.layouts = map[string]*TerminalPane{"s1": {Tabs: []Option{{ID: "1"}}, Active: "1"}}
		s.insp.open, s.insp.scope, s.insp.fileRoot = true, ScopeUncommitted, cwd
		s.insp.fileTabs, s.insp.picked = []string{"src/pay/order.ts"}, "src/pay/order.ts"
		return s
	}
	s = panel(true)
	s.save(t, "panel")
	s.remarks = map[string][]Remark{"s1": {{File: "w:" + filepath.Join(s.c.Current.Cwd, "src/pay/order.ts"), Path: "src/pay/order.ts", Side: "new", Line: 6, Text: "这里把 total 的单位写清楚，是分还是元？"}}}
	s.save(t, "panel-remarks")
	s = panel(true)
	s.c.Workspace.PR = &proto.PullRequest{Number: 128, URL: "https://github.com/shop/shop/pull/128", State: "open", Checks: "fail", Conflict: true,
		Failed: []proto.PRCheck{{Name: "e2e / chromium"}}, Notes: []proto.PRNote{{Author: "lin", Path: "src/pay/refund.ts", Line: 5, Text: "退款失败时要不要重试？"}}}
	s.save(t, "panel-pr")
	s = panel(false)
	s.c.Workspace.Ahead, s.c.Workspace.BaseFiles = 3, []proto.ChangeFile{{Path: "a"}}
	s.save(t, "panel-clean")
	s = panel(true)
	s.insp.tab, s.insp.filesFor, s.insp.filesSession = TabFiles, s.c.Current.Cwd, "s1"
	s.insp.files = &FilesPane{Rows: []FileRow{{Path: "src", Name: "src", Dir: true, Open: true}, {Path: "src/pay", Name: "pay", Dir: true, Open: true, Depth: 1},
		{Path: "src/pay/adapter.ts", Name: "adapter.ts", Icon: "code", Depth: 2}, {Path: "src/pay/order.ts", Name: "order.ts", Icon: "code", Depth: 2}, {Path: "package.json", Name: "package.json", Icon: "data"}, {Path: "README.md", Name: "README.md", Icon: "doc"}},
		File: &FilePreview{Path: "src/pay/order.ts", Lines: strings.Split("import { createClient } from './adapter'\n\nexport async function placeOrder(input: Order) {\n  const c = createClient(key)\n  const total = sum(input.items)\n  return c.orders.create({ total, id: input.id })\n}", "\n")}}
	s.save(t, "panel-file")
	s = panel(true)
	s.insp.tab, s.insp.history = TabTerminal, true
	s.save(t, "panel-terminal")
	s = panel(true)
	s.insp.tab = TabBrowser
	s.save(t, "panel-page")
	s = panel(true)
	s.front(TabNew)
	s.save(t, "panel-new")
}
