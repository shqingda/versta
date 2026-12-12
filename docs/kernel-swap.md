# 换内核：用 Ogma 取代自带的 Go 内核

日期：2026-12-12。状态：计划，待审。本文不含代码改动。

Versta 通过 ACP v2（客户端库 acp-go）驱动 Ogma，最后删除 `kernel/` 和 `llm/` 里不再用到的部分。

对照的版本：

| 仓库 | 版本 | 说明 |
| --- | --- | --- |
| Versta | `b1f3143` | |
| Ogma | `87922b7` | 工作区里另有未提交的“第三轮”改动（旁问流式、`summarize` 回退、用轻量模型压缩）。下文用到时写“第三轮”，以它提交为前提 |
| acp-go | `148dac5` | 没有 tag |

标“实测”的结论来自本机的临时副本和 Ogma 的离线 fixture 模型，没有登录任何账号。

## 结论

1. **接入点是现成的。** 在 `view.Store.Run` 的管道对面放一个新的 Go 包 `ogma/`，它说 Versta 现有的协议（`proto.Command` / `proto.Frame`），背后用 acp-go 驱动 Ogma。React 不用改，`client/` 和 `view/` 只需少量改动。
2. **Versta 保留自己的会话 ID 和显示记录。** Ogma 负责模型看到的上下文，Versta 的数据库负责界面显示。ACP 回放缺少的时间、用量和回合结果由此补上，搜索和分页也能照旧。
3. **现在还不能替换。** Ogma 要先补 5 项（见 2.3 的 A 组），其中插话、撤回排队消息和会话级权限模式影响日常使用。
4. **App 会大很多。** 从 32 MB 变成约 266 MB，绝大部分是 Node。

## 1. 接入点

### 1.1 现在的依赖

```
React ──绑定方法 / "view" 事件── view ── client ──JSON 行── kernel/rpc.Server ── kernel/session …
                                             ↑
                                    在这里替换（Store.Run）
```

- `view/store.go` 的 `Store.Run(ctx, w, r)` 只要求一条 JSON 行的流：写出 `proto.Command`，读入 `proto.Frame`。`Store.Serve` 用两条 `io.Pipe` 把它接到进程内的 `rpc.Server`。
- `client/` 是没有 I/O 的状态机。它靠 `FrameReady` 里的 `Instance` 判断内核是否换过，换过就重新读快照。内核崩溃重启可以直接用这个机制。
- 绕过管道的直接依赖只有这些：

| 位置 | 依赖 | 处理 |
| --- | --- | --- |
| `view/store.go` | `kernel/rpc` | `Serve` 改收接口 `Serve(ctx, r, w) error` |
| `view/automations.go` | `session.NextCronRun` | 随定时任务移到 `host/` |
| `view/login.go` | `llm/auth` 的 provider 和登录方式 | 改用内核返回的 provider 列表 |
| `view/cost.go` | `llm.FindModel`、价格 | 价格改由模型列表提供 |
| `client/*`、`proto/` | `llm` 的消息、工具调用、用量类型 | 删旧内核前把这几个类型移进 `proto/` |
| `cmd/versta/main.go` | `kernel/boot`、`llm/auth`、演示数据 | 按开关选后端 |
| `cmd/verstad` | 整个内核 | 见问题 8 |

### 1.2 目标结构

```
view ── client ──proto JSON 行──┬─ kernel/rpc.Server        旧内核，对齐后删除
                                └─ ogma.Server              新增，签名与 rpc.Server.Serve 相同
                                     ├─ host/               两边共用，从 kernel/ 拆出
                                     ├─ acp-go state/       按 ID 合并更新
                                     └─ acp.AgentProcess    node ogma.mjs --acp
```

- **`ogma/`**：命令转成 ACP 请求，ACP 更新转成 `proto.Event`。只有这个包导入 acp-go，用架构测试守住。
- **`host/`**：与模型无关、留在 Versta 的功能，包括 git 工作区、文件搜索、定时任务、规则、会话标记、草稿、设置、MCP 列表与信任与 OAuth、插件和预览窗口。旧内核也改用它，所以拆分本身不改变行为。

不选的两种做法：

- **在 `client/` 里直接说 ACP**：`client/` 和 `view/` 要重写，新旧内核也无法并存。
- **前端直接连 ACP**：违反“状态和逻辑都在 Go”的规则。

### 1.3 会话 ID 和显示记录

Ogma 的压缩、分叉和回退都返回**新的** `sessionId`，Versta 则是就地修改。ACP 回放不带时间，也不带每轮的结束状态和用量。因此：

- Versta 的会话 ID 不变，数据库加一列 `ogma_session`。压缩或回退后只改这个映射，草稿、置顶、定时任务的引用都不受影响。
- `ogma/` 把收到的更新转成 `proto.Event`，加上时间后写进现有的 `events` 表。历史分页、全文搜索、用时和费用继续读这张表。
- 平时 `session/resume` 不要求回放。只有发现两边不一致时（例如崩溃后）才要求回放，再按 `messageId` 和 `toolCallId` 补上缺的部分。

代价是对话存两份。Ogma 的是模型上下文的依据，Versta 的只用来显示。

### 1.4 React 能不能不改

接上新内核不需要改 React。`web/src` 里没有按工具名写的逻辑，这类逻辑都在 `view/transcript.go`。

工具名和参数由 `ogma/` 换算成现有的，例如 `list_files` → `list_dir`、`subagent` → `task`，`oldText` → `old_text`。有两处换算不够：

- Ogma 的 `edit_file` 一次可带多处修改（`edits`）。`proto.ToolEvent` 加一个可选的 `diff` 字段，放 Ogma 给的 `git_patch`，`view` 优先使用它。
- Ogma 没有的功能（见 2.3 的 C 组）要隐藏入口。`FrameReady` 加一个能力列表，由 `view` 决定显示什么。

## 2. 对照表

“归属”一栏：**Ogma** 表示由 Ogma 执行；**Versta** 表示留在 `host/`；**两边** 表示需要配合。

### 2.0 工具

两边内置工具逐个核对的结果。Versta 取自 `kernel/tools/tools.go` 的 `Default()`，加上 `skill`、`computer` 和 MCP；Ogma 取自所有 `registerTool` 和 `runtime.tools.register`。

| Versta | Ogma | 差别 |
| --- | --- | --- |
| `read_file`、`write_file`、`git_status`、`git_diff` | 同名 | 参数基本相同 |
| `edit_file` | `edit_file` | 参数名不同；一次可带多处修改 |
| `list_dir` | `list_files` | Ogma 按 glob 列文件，不是列一个目录 |
| `search` | `search` | Ogma 没有忽略大小写的参数，要写进 pattern |
| `shell` | `shell` | Ogma 另有后台终端 `terminal_start`、`read`、`send`、`stop` |
| `web_fetch` | 同名 | |
| `web_search` | 同名 | 原来没有，见 A6 |
| `diagnostics`、`lsp` | `lsp` | 诊断是 `lsp` 的一个操作。Ogma 只用明确配置过的语言服务器，Versta 会自己找，见 B8 |
| `task`、`run_tasks` | `subagent`、`task_graph` | 参数名不同 |
| `ask_user` | 同名 | Ogma 一次可问 1–3 个问题 |
| `update_plan` | `submit_plan`、`update_plan_step` | Ogma 的只用于 Plan 模式里批准过的计划。平时没有任务清单，见 B9 |
| `skill` | 没有单独的工具 | Ogma 让模型用 `read_file` 读 `SKILL.md`，功能相同，界面上显示为读文件 |
| `browser`（App 里的预览窗口） | `browser`（Playwright 的独立浏览器） | 同名但不是同一个东西，见 C 组 |
| `memory`、`computer` | 没有 | 见 C 组 |
| `mcp__服务器__工具` | `mcp<序号>_服务器_工具` | 显示时换算 |

只有 Ogma 有的：`codemode`、`index_codebase`、`semantic_search`、`tool_search`、`mcp_connect`、`schedule_task`、`list_jobs`。最后两个和 Versta 的定时任务重复，阶段 4 决定是否关掉。

### 2.1 命令

| Versta 的调用 | ACP v2 / `_ogma/*` | 归属 | 备注 |
| --- | --- | --- | --- |
| `initialize` | `initialize` | 两边 | 检查 `_meta["dev.ogma/extensions"]` 里的方法列表，缺必需方法就报错 |
| `session.create` | `session/new` | Ogma | 带 `cwd` 和 `mcpServers`，再设模型、账号、思考强度、模式 |
| `session.list`、`session.get` | — | Versta | 读自己的库。`session/list` 没有模型和状态，`updatedAt` 实际是创建时间 |
| `session.update` | `session/set_config_option`、`session/set_title` | Ogma | 配置项 `model`、`account`、`thought_level`、`mode`；模式见 A3 |
| `session.delete` | `session/delete` | 两边 | |
| `session.flag`、`draft.set` | — | Versta | |
| `session.fork` | `_ogma/session/fork` | Ogma | 新会话再 `session/resume` |
| `session.retitle` | `_ogma/session/retitle` | Ogma | 自动标题由 `session_info_update` 送来 |
| `prompt` | `session/prompt` | Ogma | 图片用 image 内容块；带 `idempotencyKey` 重发不会重复执行，对应 `receipt.get` |
| `prompt` 带 `Steer` | **没有** | Ogma | A1 |
| `prompt` 带 `Compact` | `_ogma/session/compact` | Ogma | 返回新 ID，更新映射 |
| `queue.edit` | **没有** | Versta | A2 |
| `cancel` | `session/cancel` | Ogma | 会同时丢掉 Ogma 里排队的消息 |
| `side.ask` | `_ogma/session/side_question` | Ogma | 流式输出要第三轮的 `questionId` |
| `approval.respond` | 回答 `session/request_permission` | 两边 | “总是允许”由 Versta 的规则匹配后回 `allow_once`；见 A4 |
| 回答提问（`ask_user`） | 回答 `elicitation/create` | Ogma | 客户端要声明 `elicitation.form` |
| `events`、`search` | — | Versta | 读自己的 `events` 表 |
| `receipt.get` | — | Versta | 记录已确认的 `messageId` |
| `session.rewind` | `_ogma/session/fork_points`、`_ogma/session/rewind` | Ogma | 支持代码、对话、两者；`summarize` 要第三轮；`summarize_before` 没有（C 组） |
| `changes.list`、`diff`、`revert`、`redo` | `_ogma/changes/*` | 两边 | Ogma 按单次修改列出，`ogma/` 用 `runId` 归到回合；整个文件的撤销要倒序回退多次 |
| `changes.revertHunk` | — | Versta | 直接改文件。之后 Ogma 再回退同一文件会报冲突，要写清提示 |
| `accounts.list`、`auth.login`、`auth.cancel`、`auth.logout` | `_ogma/accounts/*` | Ogma | 登录提示走 `_ogma/accounts/prompt` 和 `event`；取消用 `$/cancel_request` |
| `models.list` | 会话的 `configOptions` | 两边 | B1 |
| `settings.get`、`settings.set` | `_ogma/settings/*` | 两边 | 只有子 agent 模型、轻量模型、`fallback` 写给 Ogma，其余留在 Versta |
| `hooks.list`、`hooks.save` | `_ogma/resources/list`、`reload` | 两边 | 事件名不同，编辑 Ogma 的 `config.json` 后 reload |
| `skill.save`、`toggle`、`remove` | `_ogma/resources/reload` | 两边 | 写文件后 reload；目录见 6.3 |
| `mcp.*` | `session/new` / `resume` 的 `mcpServers` | Versta | 列表、信任、登录留在 Versta；见 B4 |
| `plugin.*` | — | Versta | 展开成技能、hooks 和 MCP 后交给 Ogma |
| `automation.*` | `session/new` + `session/prompt` | Versta | 由 `state_update` 判断结果；模式依赖 A3 |
| `shell.run`（`!命令`） | **没有** | 两边 | B2 |
| `files.find` | — | Versta | |
| `workspace.info`、`diff`、`commit`、`push`、`pr`、`checkout`、`discard` | — | Versta | |
| `workspace.message` | **没有** | Ogma | B3 |
| `preview.open`、`preview.state` | — | Versta | agent 用的 `preview` 工具见 C 组 |
| worktree | `_ogma/worktree/create` 可用 | Versta | 沿用现有实现，把路径作为 `cwd` |

### 2.2 事件

| Versta 的事件 | 来源 |
| --- | --- |
| `turn.start` | `user_message` 加 `state_update: running` |
| `turn.end` | `state_update: idle` 加 `stopReason`；费用来自随后的 `usage_update` |
| `text.delta`、`thinking.delta` | `agent_message_chunk`、`agent_thought_chunk` |
| `message` | `agent_message`、`user_message` |
| `tool.start`、`tool.end` | `tool_call_update` 的状态变化 |
| `approval.request`、`approval.resolved` | `session/request_permission` 及其回答或取消 |
| `usage` | `usage_update`，只有总数和美元费用（B5） |
| `fallback` | `_ogma/session/fallback` |
| `compaction` | `compaction_update` |
| 计划（现在是 `update_plan` 工具） | `plan_update`，换算成 `update_plan` 的工具调用 |
| `task.step`、`task.state` | `subagent_update` 和子会话的更新；Ogma 的 `task_graph` 要另做换算 |
| `turn.suggestion` | 回合结束后由 Versta 调 `_ogma/session/suggest` |
| `queue`、`shell`、`shell.start` | Versta 自己产生 |
| `session.updated` | `session_info_update`、`config_option_update` 和 Versta 自己的改动 |
| `auth.progress`、`accounts.updated` | `_ogma/accounts/event` 和登录结果 |
| `automation.done`、`mcp.changed`、`changes.*` | Versta 自己产生 |
| `retry` | **没有**（B5） |

### 2.3 对不上的

**A 组：替换前必须补**

| # | 缺什么 | 现状 | 由谁补 |
| --- | --- | --- | --- |
| A1 | 插话（steer） | Ogma 核心有 `steer()`，ACP 没有暴露 | **Ogma**：`_ogma/session/steer {sessionId, text}`，并通知何时进入对话 |
| A2 | 排队消息的撤回 | 实测：对排队中的 `session/prompt` 发 `$/cancel_request`，客户端收到取消，但 Ogma 随后**仍然执行了**那条消息。`acp-v2.ts` 的处理函数没有看取消信号 | **Versta** 自己管队列，一次只发一条，不依赖它。**Ogma** 仍应修，因为用户会以为已撤回 |
| A3 | 会话级权限模式 | 实测：改会话 A 的模式，同目录的会话 B 也跟着变；目录里有会话在运行时，修改被拒绝。模式还会写进 `permissions.json` | **Ogma**：模式按会话生效，运行中可以改。Versta 不能靠“全用 ask 再自动回答”模拟，因为 `auto` 和 `full` 还影响沙箱 |
| A4 | 审批带回的信息 | 拒绝理由和改过的命令传不回去，Ogma 只得到是或否 | **Ogma**：在权限回答的 `_meta` 里接受 `reason` 和 `command` |
| A5 | 崩溃后会话被锁 | 实测：运行中 `kill -9` 后，新进程能立即 resume 和回放，但发消息一直报 “Session is running elsewhere”，约 31 秒后才成功（租约 30 秒） | **Ogma**：租约记录进程号，原进程已不在就立即接管。没补之前 Versta 显示“正在恢复”并重试 |
| A6 | 网页搜索（`web_search`） | Go 内核有（`kernel/tools/web.go`），Ogma `87922b7` 没有 | **Ogma** 补，用 DuckDuckGo，每次搜索都请求审批。用户已确认 |

A1–A6 已在 Ogma 的工作区里写完，还没有提交。Versta 的阶段 2 直接对着它的 `dist` 开发。

**B 组：先用替代办法，之后再补**

| # | 缺什么 | 替代办法 | 由谁补 |
| --- | --- | --- | --- |
| B1 | 没有会话时拿不到模型列表；也没有上下文大小、价格、是否支持图片 | 用一个隐藏会话读 `configOptions`；缺的信息不显示 | **Ogma**：`_ogma/models/list` |
| B2 | `!命令` 的输出进入对话 | Versta 执行，输出附在下一条消息里 | **Ogma**：向会话追加内容而不触发回合的方法 |
| B3 | 起草提交信息 | 用 `side_question`，缺点是带着整段对话、用主模型 | **Ogma**：一次性文本生成，用轻量模型 |
| B4 | MCP 的连接状态、工具列表和日志；令牌过期 | Versta 自己连一次来显示状态。令牌刷新后用新请求头重新 `session/resume` | **Ogma**：报告每个服务器的状态 |
| B5 | 重试事件；输入、输出、缓存 token 的明细 | 重试时只显示“运行中”；费用直接用 Ogma 给的数 | **Ogma**：在 `usage_update` 的 `_meta` 里给明细，加重试通知 |
| B6 | 额度显示 | 额度接口要 OAuth 令牌，而令牌由 Ogma 保管。两边各存一份会在刷新时互相作废 | **Ogma**：`_ogma/accounts/quota`。这与 `versta-gap.md` 的“留在 Versta”不同，需要改那条决定 |
| B7 | Plan / Build 主 agent | Ogma 运行时有 `setPlanning`，ACP 没有；先隐藏 | **Ogma**：加一个配置项 |
| B8 | 自动找语言服务器 | 没配置就没有 `lsp`。Versta 可以把找到的写进 Ogma 的配置 | **Versta**，阶段 4 |
| B9 | 平时的任务清单（`update_plan`） | 不显示清单 | **Ogma**：加一个不依赖 Plan 模式的清单工具 |

**C 组：Ogma 没有，需要决定要不要**

| 功能 | 建议 |
| --- | --- |
| GitHub Copilot 登录 | 见问题 6 |
| 总结某条提示之前的对话（`summarize_before`） | 去掉入口，用压缩代替 |
| 电脑操作（`computer`）、预览窗口（Versta 的 `browser`）和 `memory` 工具 | 不随第一版提供。以后可由 Versta 作为 MCP 服务器提供 |
| 改文件后自动运行格式化 | 用 Ogma 的 `tool.after` hook |

**acp-go 要补的**：只有打 tag。`v0.1.0` 已经写进 CHANGELOG，但还没有 tag。它没有自动重启，这件事放在 Versta 里做更合适。

## 3. 分阶段步骤

每个阶段结束时都要满足：`go vet ./...`、`go test ./...`、`bun run typecheck`、`bun run test` 通过，默认内核可以正常使用，并在本地提交。

开关是环境变量 `VERSTA_KERNEL=go|ogma`，阶段 5 再加进设置。两个内核不同时运行，切换需要重启 App。

| 阶段 | 内容 | 结束条件 |
| --- | --- | --- |
| **0. 补 Ogma** | A1–A5，提交第三轮；acp-go 打 `v0.1.0`。在各自的仓库做，可与阶段 1 并行 | Ogma 的测试覆盖每一项 |
| **1. 拆分** | 从 `kernel/` 拆出 `host/`；`Store.Serve` 改收接口；加能力列表。旧内核改用 `host/` | 行为不变，现有测试只改 import 就能通过 |
| **2. 最小闭环** | `ogma/`：启动、新建、发消息、流式输出、工具、审批、提问、停止、关闭；会话 ID 映射和显示记录 | 开关打开后，fixture 端到端测试通过；重启后能看到历史 |
| **3. 会话功能** | 排队、插话、模式、分叉、回退、压缩、改动、子 agent、标题、建议、旁问；崩溃恢复 | 2.1 中会话相关的行都有测试 |
| **4. 账号与扩展** | 登录、模型、设置、额度、MCP、技能、hooks、插件、定时任务、`!命令`、提交信息 | 2.1 全部有测试，或在 C 组写明不做 |
| **5. 打包** | 把 Node、Ogma、`rg` 打进 App；设置里加开关，默认仍是旧内核 | 装好的 App 在没有 Node 和 `rg` 的环境里能跑完 fixture |
| **6. 换默认** | 默认改成 Ogma，旧内核保留一个版本作为退路 | 用户用真实账号日常使用一段时间，没有要退回的问题 |
| **7. 删除** | 删 `kernel/`、`llm/`、开关和 `cmd/verstad`；`llm` 的几个类型移进 `proto/` | `go list -deps ./cmd/versta` 里没有 `kernel` 和 `llm` |

阶段 2 可以在 A 组补完之前开始，但阶段 3 需要 A1–A5。

## 4. 测试办法

- **端到端**：启动真实的 Ogma 进程，用 acp-go 的 `examples/chat/testdata/ogma-fixture.mjs` 作模型。临时的 `--home` 里放 `config.json` 和 fixture，参数是 `--provider fixture --model m`，不需要登录，也不联网。
  - 测试从 `view.Store` 开始，断言 patch，沿用 `view/kernel_test.go` 的写法。这样连同 `client/` 和 `ogma/` 一起覆盖。
  - 用环境变量 `VERSTA_E2E_OGMA` 指向 `ogma.mjs`，没有设置就跳过。CI 里必须设置，跳过算失败。
- **同一组用例跑两个内核**：把 `view/kernel_test.go` 的场景参数化，各跑一遍，作为功能对齐的依据。
- **fixture 要扩充**：现有标记只有 `write`、`[slow]`、`[fail]`、`[terminal]`、`[subagent]`。需要加提问、插话、多处修改、思考内容和非零用量。放在 Versta 自己的 `testdata/`。
- **转换的单元测试**：录下 ACP 更新的 JSON，断言转成的 `proto.Event`，不需要 Node，每次 `go test` 都跑。
- **必须有的异常用例**：运行中杀掉进程、审批时杀掉进程、撤回排队消息、退出时没有残留的子进程。
- **CI**：macOS 的 job 加一步，按固定的 Ogma 提交构建并缓存，参考 acp-go 的 CI。那边设了 `continue-on-error`，Versta 不设。
- **覆盖不到的**：真实 provider 的登录、额度、限流和模型切换。这些只能由用户用自己的账号试。

## 5. 打包

### 5.1 体积

在临时目录里构建了 Ogma `87922b7` 和 Versta `b1f3143`，并把 Ogma 打进 App 试跑。

| 项目 | 大小 | 来源 |
| --- | --- | --- |
| 现在的 `Versta.app` | 32.1 MB | 实测 |
| 现在的 DMG | 15.1 MB | 实测 |
| 带 Ogma、不带 Node 的 `Versta.app` | 119.1 MB（+86.9） | 实测 |
| 带 Ogma、不带 Node 的 DMG | 40.8 MB（+25.7） | 实测 |
| 去掉 Playwright 能省 | 19.5 MB，压缩后约 4.2 MB | 实测 |
| Node 26.12.1 的 `bin/node` | 147.3 MB | npm 包 `node-bin-darwin-arm64@26.12.1` 的文件清单，**没有下载** |
| Node 官方压缩包 | 58.3 MB（gz），30.7 MB（xz） | nodejs.org 的 `Content-Length`，包含 npm 和头文件 |
| ripgrep 16.0.0 压缩包 | 1.8 MB | GitHub Releases 的文件大小 |

把各项相加，装好的 App 约 **266 MB**，另加 `rg`。DMG 预计不超过 **101 MB**：这里把整个 Node 压缩包都算了进去。这两个合计值是加出来的，阶段 5 要对成品再量一次。

上面的 Ogma 已去掉 source map 和其他平台的 `node-pty` 文件。删除旧内核能减少的体积没有量。

### 5.2 要不要带 Node

**建议带。** Ogma 要求 Node ≥ 26.12.1，多数用户没有。本机的 Homebrew 版本会自动升级，`node-pty` 这类原生模块可能随之失效。

不建议首次启动时下载：要处理断网、校验和签名，用户第一次打开还要等。

### 5.3 放进 App

- 放在 `resources/darwin-arm64/ogma/`，MyGo 会复制到 `Contents/Resources/`。实测：MyGo 为未签名的程序补上签名，`codesign --verify --deep --strict` 通过，从 App 里启动后跑通了 fixture。
- **依赖必须平铺安装。** 实测：pnpm 的 `node_modules/.pnpm` 是隐藏目录，MyGo 不复制，结果 App 能构建、签名也通过，但 Ogma 启动就报找不到 `@modelcontextprotocol/sdk`。应使用 Ogma 的 `scripts/package-cli.mjs`（npm 平铺安装）的产物。
- 我的试验把 pnpm 目录手工展平，有一个包（`content-type`）的两个版本冲突，只留了一个。正式打包不能这样做。
- `rg` 也要带上。Ogma 的搜索工具从 `PATH` 找它，而从 Finder 打开的 App 的 `PATH` 里没有 Homebrew。
- 现在是临时签名（ad hoc）。以后用 Developer ID 时，要确认 Node 的 JIT 权限保留下来，并能加载签名不同的 `.node` 文件（`keyring` 带的是自己的 Team ID）。
- Versta 的最低系统是 macOS 13.0。Node 26.12.1 的最低版本没有查，阶段 5 用 `otool -l` 确认，必要时提高 Versta 的要求。
- 版本固定：仓库里记下 Ogma 的提交、Node 版本和各自的 SHA-256，构建脚本校验后才使用。Ogma 随 Versta 一起更新，不单独更新。
- Ogma 的公开发布仓库 `shqingda/ogma-releases` 目前查不到，Versta 的构建要么从源码打包，要么等 Ogma 先发布。

### 5.4 启动

```
<Resources>/ogma/runtime/bin/node <Resources>/ogma/app/…/dist/ogma.mjs --acp --home <数据目录> --cwd <用户目录>
```

- 实测：进程启动到 `initialize` 返回为 0.19–0.35 秒，首个 `session/new` 约 0.25 秒，内存约 115–130 MB。用的是本机的 Node 26.15.0。
- App 打开后在后台启动，不挡窗口。整个 App 只用一个 Ogma 进程，各会话用自己的 `cwd`。
- `PATH` 取用户登录 shell 的值，再把自带的 `rg` 放在最后。
- stderr 写进日志文件并限制大小，不能混进界面。

### 5.5 崩溃后重启

1. `AgentProcess.Exited()` 触发后，正在运行的回合记为“中断”，等待中的审批作废。
2. 按 0.5、1、2、4、8 秒的间隔重启。5 分钟内崩溃 5 次就停下，显示错误、日志入口和“重试”按钮。
3. 换一个新的 `Instance`，`client/` 随之重新读快照。
4. 只恢复用户正在看的会话，其余等打开时再 `session/resume`。
5. 用回放补上显示记录里缺的部分。
6. **不自动重发**中断的消息，因为命令可能已经执行过。由用户决定是否继续。
7. 会话仍被锁时显示“正在恢复”并重试（见 A5）。

退出 App 时先关 stdin，acp-go 等 5 秒后强制结束。Ogma 的命令在单独的进程组里运行，强制结束 Ogma 可能留下子进程，阶段 3 要测。

## 6. 已有的会话、账号和设置

### 6.1 会话

- 旧会话留在 `~/.versta/versta.db`，**不转换成 Ogma 会话**。两边的消息格式、工具名和思考签名都不同，转换后的上下文不可靠。
- 旧会话仍可查看和搜索，因为显示记录用的是同一张 `events` 表。发送消息的位置换成“在新会话里继续”，把旧会话的总结作为第一条消息的上下文。
- 迁移前把 `versta.db` 复制一份。表结构只加列，旧内核仍能打开。
- 本机目前没有 `~/.versta` 目录，所以这里没有要迁移的会话。

### 6.2 账号

- **需要重新登录。** 凭据分别存在钥匙串的 `versta` 和 `ogma.providers` 里，格式和登录客户端不同。OAuth 刷新令牌只能用一次，复制过去会让其中一边失效。
- API key 理论上可以复制，但要为此读出密钥再写进另一个应用的条目。数量少，不值得做。
- 旧凭据在阶段 7 之前不删，退回旧内核时还能用。之后提供一个“删除旧凭据”的按钮。

### 6.3 设置和扩展

| 内容 | 处理 |
| --- | --- |
| 主题、语言、规则、定时任务、会话标记、草稿 | 不变 |
| 子 agent 模型、轻量模型、备用模型 | 首次用新内核时写给 Ogma 一次；模型在 Ogma 里不存在就留空并提示 |
| MCP 配置、信任和登录 | 不变，仍在 `~/.versta/mcp.json` 和钥匙串 `versta-mcp` |
| 技能 | Versta 读 `.versta`、`.claude` 和 `.agents` 三处。Ogma 读 `.ogma/skills` 和 `config.json` 里登记的路径，由 Versta 把启用的技能登记进去 |
| hooks | `PreToolUse` → `tool.before`，`PostToolUse` → `tool.after`，`Stop` → `run.end`。工具名也要换算，换算不了的列出来让用户改 |
| agent 定义、自定义命令 | 阶段 4 逐项核对字段后再定 |

## 7. 需要用户决定的问题

- **第 1 题用户已决定**：接受自带 Node，安装包体积不是问题，Playwright 也不用为省体积去掉。
- **网页搜索用户已决定**：由 Ogma 补（A6）。
- **第 2–9 题按建议执行，用户未单独确认。**
- 用户另外要求整个应用降低体积、启动时间和内存。Ogma 进程在窗口显示之后才在后台启动。

| # | 问题 | 建议（第 1 题为用户的决定） |
| --- | --- | --- |
| 1 | App 从 32 MB 变成约 266 MB，是否接受自带 Node？ | **接受，Playwright 保留。** 用户装好就能用 |
| 2 | 数据目录和 Ogma TUI 共用 `~/.ogma`，还是用单独的 `~/.versta/ogma`？ | **单独。** 登记技能和改 hooks 不会动到 TUI 的配置，两边也不会抢同一个会话。代价是 TUI 和 Versta 要各登录一次，会话互相看不到 |
| 3 | 账号是否重新登录？ | **重新登录**，不复制旧凭据（原因见 6.2） |
| 4 | 旧会话只读加“在新会话里继续”，是否够用？ | **够用**，不做转换 |
| 5 | 权限模式是否必须按会话？ | **必须**，由 Ogma 补（A3）。否则定时任务改模式会影响同一目录里正在用的会话 |
| 6 | 是否还要 GitHub Copilot 登录？ | 在用就由 Ogma 补，并排在阶段 6 之前；**没在用就去掉** |
| 7 | 额度显示改由 Ogma 提供，是否同意？ | **同意。** 令牌只由一边保管和刷新 |
| 8 | `cmd/verstad`（无界面内核，含 Linux 构建）要不要保留？ | **随旧内核删除**，由 Ogma 的 CLI 代替。Ogma 目前只打包 Apple 芯片的 Mac，Linux 上会暂时没有替代 |
| 9 | 电脑操作、`preview` 和 `memory` 工具第一版不提供，是否可以？ | **可以**，以后由 Versta 作为 MCP 服务器提供 |

## 8. 没有验证的

- 真实账号的登录、额度、限流切换和 token 刷新。
- 带 Node 的完整 App：Node 没有下载，合计体积是相加的结果。
- Developer ID 签名和公证。
- 长会话的回放速度、很多会话同时打开时的内存。
- Ogma 第三轮的改动。它还没有提交，这里只看了接口文档和代码差异。
