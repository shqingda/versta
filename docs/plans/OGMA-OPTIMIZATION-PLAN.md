# Ogma 内核优化、控制面统一与 Versta 桥接完善计划

## 目标与背景

在 Versta `v0.1.0` 完成 `A0–A13` 收官验收后，本计划聚焦于 **Ogma 内核优化**（主战场），并同步解决 **Ogma TUI 与 ACP v2 的内核一致性分叉** 及 **Ogma ↔ Versta 桥接层的遗留断点**。

通过源码审计（`/Users/shqingda/Projects/ogma` 与 `/Users/shqingda/Projects/versta/ogma`），定位到以下 6 个有明确代码证据的核心问题：

1. **多工作区重复拉起 SQLite Worker 线程**：[`Runtime.open`](file:///Users/shqingda/Projects/ogma/packages/runtime/src/index.ts#L796-L803) 已支持传入共享 `store?: SQLiteStore`，但 [`acp-v2-sessions.ts`](file:///Users/shqingda/Projects/ogma/packages/cli/src/acp-v2-sessions.ts#L86-L108) 的 `runtimeFor(cwd)` 未传该参数，导致每打开一个新项目目录或 `worktree` 都会新建一个独立的 `node:worker_threads` `Worker(worker.mjs)`（Bun/JSC 下每个 Worker 约 `15–20 MiB` 常驻 RSS）去连接同一个 `~/.ogma/sessions.sqlite`，直接造成多任务后 RSS 从 `~71 MiB` 涨至 `95–106 MiB` 并产生 SQLite 锁竞争。
2. **已关闭会话的 `Agent` 与空闲工作区 `Runtime` 永不释放**：[`Runtime.agents`](file:///Users/shqingda/Projects/ogma/packages/runtime/src/index.ts#L196) 仅在 `deleteSession`、`setGoal` 和子任务结束时删除条目；TUI 的 [`session-workspace.ts`](file:///Users/shqingda/Projects/ogma/packages/cli/src/session-workspace.ts#L195-L209) 与 ACP v2 的 [`forget(entry)`](file:///Users/shqingda/Projects/ogma/packages/cli/src/acp-v2-sessions.ts#L282-L296) 在关闭会话时均未释放 `Runtime` 内的 `Agent` 实例，且 `acp-v2-sessions.ts` 的 `runtimes` Map 从不回收已无活跃会话的临时工作树 `Runtime`。
3. **历史变更查询强绑活跃 `TopSession`，阻碍 Versta 调用 `session/close`**：[`acp-v2-ogma.ts`](file:///Users/shqingda/Projects/ogma/packages/cli/src/acp-v2-ogma.ts#L316-L374) 中 `_ogma/changes/*` 要求目标会话必须处于 `top(sessionId)` 打开态；同时 Versta 侧 [`goOn`](file:///Users/shqingda/Projects/versta/ogma/session_ops.go#L40-L71) 在压缩、回退、工作树迁移切换到新会话后，从未对旧会话调用 `session/close`，造成旧会话在 Ogma 内存中永久堆积。
4. **回退总结（Rewind Summarize）双端分叉失步**：Ogma 已在 `_ogma/session/rewind` 原生实现 `action: "summarize"`（使用 `lightModel` 生成续接会话），但 Versta [`rewindSession`](file:///Users/shqingda/Projects/versta/ogma/session_ops.go#L275-L308) 的 `summarize_before` 分支绕过 Ogma 在 Go 侧硬截前 4000 字节写本地事件，导致 Versta 与 Ogma 上下文状态不一致。
5. **TUI `rpc-*.ts` 与 `acp-v2-*.ts` 胶水层重复编排**：资源清单脱敏导出（`_ogma/resources/list` vs `resources.list`）、模型角色配置读写（`_ogma/settings/*` vs RPC 配置）在两套协议入口各自实现，存在行为漂移风险。
6. **桥接体验与可观测性缺口**：
   - Ogma 已实现旁问流式分片通知 `_ogma/session/side_question_chunk`，但 Versta [`side_question`](file:///Users/shqingda/Projects/versta/ogma/session_ops.go#L215-L221) 仍同步等待整段返回且不支持中途取消；
   - Transport 层已统计 `cacheRead` / `cacheWrite`，但 ACP `usage_update` 的 `_meta["dev.ogma/extensions"].tokens` 仅传 `{ input, output }`，导致 Versta 与 S5 Harness 无法观测 Prompt Cache 命中率。

```mermaid
flowchart LR
  subgraph Versta["Versta (Go Desktop / Daemon)"]
    VSession["ogma/sessions.go\nLRU session/close & goOn cleanup"]
    VOps["ogma/session_ops.go\nStreaming /btw + native summarize"]
    VRes["ogma/resources.go & extensions.go\n_ogma/resources/list & cache tokens"]
  end

  subgraph OgmaACP["Ogma CLI Control Planes"]
    ACPv2["acp-v2*.ts\nShared SQLiteStore + Runtime GC\nstored() changes support"]
    TUIRPC["rpc-*.ts / TUI\nworkspace.close -> releaseSession"]
  end

  subgraph OgmaKernel["@ogma/runtime & @ogma/core"]
    Facade["Unified Control Helpers\n(resources / modelRoles / releaseSession)"]
    LazyTools["Lazy Heavy Tool Impls\n(stable schema order for Prompt Cache)"]
    Store["Single Shared SQLiteStore Worker\n(~/.ogma/sessions.sqlite)"]
  end

  VSession <-->|"ACP v2 + _ogma/*"| ACPv2
  VOps <-->|"_ogma/session/side_question_chunk"| ACPv2
  VRes <-->|"usage_update (+cacheRead/Write)"| ACPv2
  ACPv2 --> Facade
  TUIRPC --> Facade
  Facade --> LazyTools
  Facade --> Store
```

---

## User Review Required

> [!IMPORTANT]
> **跨仓库修改与提交边界（遵守 `VERSTA-FINAL.md` §0.1 & §0.3）**
> - 本计划主要修改 `/Users/shqingda/Projects/ogma`（`packages/runtime`、`packages/cli`、`packages/tools`、`packages/core`），随后通过 Versta 的 [`scripts/bundle-ogma.sh`](file:///Users/shqingda/Projects/versta/scripts/bundle-ogma.sh) 重新打包 `resources/darwin-arm64/ogma` 并更新 `/Users/shqingda/Projects/versta/ogma` 桥接层。
> - 按既有约定：**Ogma 仓库仅在本地修改与测试，提交/推送前单独向你确认**；全程在离线隔离环境（`OGMA_OFFLINE=1`、Seatbelt 禁外联、不触碰受保护 CLI 与真实账号凭据）下验证。

---

## Open Questions

> [!NOTE]
> 请确认以下 3 个设计取舍（如无特别要求，我将按推荐默认项执行）：
> 1. **ACP v2 与 TUI `permissions.json` 的关系**：
>    - **推荐（保持隔离）**：ACP v2 继续不自动继承目录级 `permissions.json`（仅在文档与代码中统一权限判定实现），防止用户在 TUI 某次执行 `/permissions full` 后在桌面端无感知放开沙箱；
>    - **备选**：当客户端未调用 `set_config_option(mode)` 时，回退读取目录 `permissions.json`。
> 2. **工作树（Worktree）管理权威源**：
>    - **推荐**：Versta 继续以自身 `host/workspace` 作为唯一工作树权威源（因其还需统一托管 Codex/Grok 等外部引擎工作树），不混调 `_ogma/worktree/create`；Ogma 的 `_ogma/worktree/{list,create}` 保留给 TUI 和 Zed 等标准 ACP 编辑器，并在规范中标明边界。
> 3. **S5 真实模型对比评测（Phase 4）**：
>    - 离线 S5 Harness（6 任务）与内存基准必跑；是否授权在收尾时使用 `VERSTA_LIVE_GROK=1`（`xai/grok-4.7 low`）重跑一次 4 任务真实基线（约 8k input / 1k output tokens），用于验证 Prompt Cache 统计与真实耗时？

---

## Proposed Changes

按依赖顺序分为 4 个阶段，每阶段均可独立编译、测试与回退。

### Phase 1: Ogma 内核内存、Worker 复用与生命周期回收（`@ogma/runtime` + `acp-v2` + `TUI`）

#### [MODIFY] [index.ts](file:///Users/shqingda/Projects/ogma/packages/runtime/src/index.ts)
- **共享 `SQLiteStore` 所有权管理**：
  - 在 `Runtime` 构造函数中记录 `private readonly ownsStore: boolean`（当 `Runtime.open(options, sharedStore)` 传入外部 `store` 时为 `false`）。
  - 在 `shutdown()` 的 `finally` 中仅当 `this.ownsStore === true` 时才调用 `await this.store.close()`，避免单个工作区 `Runtime` 回收时关闭全局数据库连接。
  - 新增可选共享依赖注入 `sharedCatalog?: { credentials: KeychainCredentials; catalog: ProviderCatalog }`，跨工作区复用同一 `home` 的凭据缓存与 `690 KB` `models.json` 索引。
- **会话级内存释放 `releaseSession(sessionId: string): boolean`**：
  - 检查目标会话是否完全空闲（`!agent?.busy && !agent?.pendingPrompts().length && !this.initializingAgents.has(sessionId) && !this.pluginExecution?.current(sessionId)`、无未退出的后台终端、无运行中的子任务）。
  - 空闲时从 `this.agents`、`this.clientSetups`（并卸载会话专属 MCP 工具）、`this.sessionModes`、`this.grants`、`this.goals` 及 `this.planning` 内存缓存中移除（已落盘的 SQLite 事件、变更日志与计划文件完整保留，下次 `session/resume` 可无损恢复）。
  - 新增 `isIdle(): boolean` 方法：判断当前 `Runtime` 是否无忙碌 `Agent`、无活跃终端、无挂起子任务/插件执行、无运行中定时任务。
- **重型内置工具按需懒加载（零顺序变化，保护 Prompt Cache）**：
  - 严守 `Runtime.open` 工具注册顺序不变（保证发给模型的 `tools[]` JSON Schema 字节级一致，不破坏 Prompt Cache 前缀）；将 `web_fetch`、`web_search`、`codemode` 的实际执行依赖改为在工具 `execute()` 首次调用时动态 `import()`。

#### [MODIFY] [acp-v2-sessions.ts](file:///Users/shqingda/Projects/ogma/packages/cli/src/acp-v2-sessions.ts)
- **单进程单 `SQLiteStore` Worker**：
  - 按 `home` 懒初始化唯一一个 `sharedStorePromise: Promise<SQLiteStore>` 及共享 `KeychainCredentials` / `ProviderCatalog`，传给所有 `Runtime.open({ ...options, cwd }, sharedStore)`。
  - 在连接级 `close()` 时先关闭所有 `Runtime`，最后统一 `await sharedStore.close()`。
- **空闲会话与空闲工作区 `Runtime` 自动回收**：
  - 在 `forget(entry)` 中调用 `entry.runtime.releaseSession(entry.view.id)`。
  - 为非默认 `cwd` 的 `Runtime` 增加空闲延迟回收（例如最后一个关联 `TopSession` 关闭后 30 秒，若仍无关联 `tops` 且 `runtime.isIdle()` 为真，则从 `runtimes` 移除并执行 `await runtime.close()`，彻底释放临时 `worktree` 占用的监听器与资源）。

#### [MODIFY] [session-workspace.ts](file:///Users/shqingda/Projects/ogma/packages/cli/src/session-workspace.ts)
- TUI 关闭或 `forget` 后台空闲会话时，同步调用底层 ` releaseSession`，消除 TUI 长开多会话后的内存累积，保持 TUI 与 ACP v2 生命周期行为一致。

#### [MODIFY] [acp-v2-ogma.ts](file:///Users/shqingda/Projects/ogma/packages/cli/src/acp-v2-ogma.ts)
- **`_ogma/changes/*` 与 `_ogma/session/fork_points` 支持已关闭的落盘会话**：
  - 引入 `topOrStored(sessionId)` 辅助函数：若会话在 `tops` 中已打开则直接复用 `TopSession`；若已 `session/close`，则通过 `stored(sessionId)` 定位落盘 `Session` 与对应 `cwd` 的 `Runtime` 直接读取/回退变更，**无需重新创建常驻 `Agent` 和 `SessionView`**。
  - 同步更新 [acp-ogma-extensions.md](file:///Users/shqingda/Projects/ogma/docs/specs/acp-ogma-extensions.md) 规范说明。

---

### Phase 2: 控制面逻辑下沉与 Prompt Cache 可观测性（`@ogma/runtime` + `@ogma/core` + `cli`）

#### [NEW] [control-surface.ts](file:///Users/shqingda/Projects/ogma/packages/runtime/src/control-surface.ts)
- 将散落在 [`acp-v2-ogma.ts`](file:///Users/shqingda/Projects/ogma/packages/cli/src/acp-v2-ogma.ts#L585-L693) 与 [`rpc-commands.ts`](file:///Users/shqingda/Projects/ogma/packages/cli/src/rpc-commands.ts) 中的公共控制面逻辑统一收敛至 `@ogma/runtime`：
  1. `inspectWorkspaceResources(runtime, { home, cwd })`：统一返回 `skills`、`instructions`、`roles`、`promptTemplates`、`hooks` 与**已脱敏**（剥离 `env`/密钥）的 `mcpServers` 摘要；
  2. `readModelRoleSettings(home)` / `writeModelRoleSettings(home, patch, runtimes, signal)`：统一校验并热更新 `subagentModel`、`lightModel`、`fallback`。

#### [MODIFY] [rpc-commands.ts](file:///Users/shqingda/Projects/ogma/packages/cli/src/rpc-commands.ts) & [acp-v2-ogma.ts](file:///Users/shqingda/Projects/ogma/packages/cli/src/acp-v2-ogma.ts)
- 两端改为调用 `@ogma/runtime` 的 `control-surface.ts`，删除重复的 `config.json` 解析与资源组装代码，确保 TUI 与 Versta 行为严格同源。

#### [MODIFY] [index.ts](file:///Users/shqingda/Projects/ogma/packages/core/src/index.ts) & [acp-v2-session.ts](file:///Users/shqingda/Projects/ogma/packages/cli/src/acp-v2-session.ts)
- **透传 Prompt Cache 命中指标**：
  - 在 `Agent` 的 `usage` 累计与 `run.end` 事件中保留 `cacheRead` 与 `cacheWrite` token 计数（底层 `anthropic-messages.ts`、`openai-chat.ts`、`openai-responses.ts`、`google-generative-ai.ts` 均已产出这两个字段）。
  - 在 `acp-v2-session.ts` 发出的 `usage_update` `_meta["dev.ogma/extensions"].tokens` 中扩展为 `{ input, output, cacheRead, cacheWrite }`（向后兼容现有 `{ input, output }` 字段），供 Versta 协议日志、上下文弹窗与 S5 Harness 直接观测缓存命中率。

---

### Phase 3: Ogma ↔ Versta 桥接层完善（`/Users/shqingda/Projects/versta`）

#### [MODIFY] [session_ops.go](file:///Users/shqingda/Projects/versta/ogma/session_ops.go) & [sessions.go](file:///Users/shqingda/Projects/versta/ogma/sessions.go)
1. **统一回退总结（消除 `summarize_before` 假截断）**：
   - 将 `rewindSession` 中的 `summarize_before` 映射为 Ogma 原生 `_ogma/session/rewind`（`action: "summarize"`），复用后续 `goOn` 流程切换到 Ogma 生成的带摘要续接会话，使 Versta 界面历史与 Ogma 模型上下文完全一致（仅外部非 Ogma 引擎保留原外部回退分支）。
2. **闭环调用 `session/close` 释放内存**：
   - 在 `goOn` 切换到 `next` 会话成功后，异步/收尾对旧 `old` 会话调用 `ag.CloseSession(ctx, &acp.CloseSessionRequest{SessionID: old})`（磁盘记录与 `past` 变更链完整保留，配合 Phase 1 的 `topOrStored` 仍可随时查看和回退旧回合文件改动）。
   - 在 `Server` 中对长期空闲的非活跃会话（如打开超过 `8` 个空闲会话时按最近最少使用淘汰，且确认无运行中回合、无待审批、无排队消息）调用 `ag.CloseSession` 并从 `s.byVersta`/`s.byOgma` 卸载内存态，下次访问时由 `ensureLive` 自动无感 `session/resume`。

#### [MODIFY] [proto/turn.go](file:///Users/shqingda/Projects/versta/proto/turn.go), [ogma/updates.go](file:///Users/shqingda/Projects/versta/ogma/updates.go), [client/commands.go](file:///Users/shqingda/Projects/versta/client/commands.go), [view/composer.go](file:///Users/shqingda/Projects/versta/view/composer.go)
- **旁问 `/btw` 实时流式输出与取消**：
  - `ogma/session_ops.go` 调用 `_ogma/session/side_question` 时生成唯一 `questionId` 并传入参数；当用户关闭旁问卡片（`dismissSide`）时同步取消该 RPC `context.Context`（触发 ACP `$/cancel_request`，立即停止模型生成以节省 token）。
  - `ogma/updates.go` 处理 `_ogma/session/side_question_chunk` 通知，向前端流式追加 `SideCard` 文本（界面布局与交互零改动，仅将原本静默等待变为实时流式文字输出）。

#### [MODIFY] [resources.go](file:///Users/shqingda/Projects/versta/ogma/resources.go) & [extensions.go](file:///Users/shqingda/Projects/versta/ogma/extensions.go)
- 接入 `_ogma/resources/list` 与 `_ogma/settings/get` 用于资源重载后的权威状态校验与诊断快照（确保生效的 Skills、Agent Roles、轻量模型设置与界面展示一致）；消费 `tokens.cacheRead` / `tokens.cacheWrite` 记入用量明细。

---

### Phase 4: 重新打包 Ogma 与 S5 / 内存基准对照验证

- 执行 `./scripts/bundle-ogma.sh` 更新 `resources/darwin-arm64/ogma`，并在离线隔离环境下对比优化前后的多工作区 RSS 与 S5 指标：
  - **预期内存收益**：打开 3 个不同工作区/工作树并关闭空闲会话后，消除 2 个多余的 `worker.mjs` 线程与残留 `Agent`，长跑后稳定 RSS 从 `~95–106 MiB` 回落至接近单工作区基线（`~72–78 MiB`）。

---

## Verification Plan

全程在**无窗口、零外联（Seatbelt `sandbox-exec`）、隔离 `HOME`、不触碰任何受保护 CLI 与真实凭据**的条件下执行自动化验证。

### Automated Tests

1. **Ogma 全量类型检查、单元测试与构建**（在 `/Users/shqingda/Projects/ogma`）：
   ```bash
   cd /Users/shqingda/Projects/ogma
   pnpm typecheck
   pnpm build
   pnpm test
   ```
   - 新增专项单测（`tests/acp-v2.test.ts` / `tests/runtime-lifecycle.test.ts`）：
     - 验证同一 ACP 连接打开 3 个不同 `cwd` 会话时仅创建 **1 个** `SQLiteStore` Worker，关闭其中 2 个 `cwd` 的会话后对应 `Runtime` 与 `Agent` 被正常释放且共享数据库仍可读写；
     - 验证 `session/close` 后仍可对该 `sessionId` 调用 `_ogma/changes/list`、`_ogma/changes/diff` 与 `_ogma/changes/rollback`；
     - 验证 `control-surface` 在 RPC 与 ACP v2 下输出完全一致且 `mcpServers` 环境变量已脱敏；
     - 验证 `usage_update` 正确携带 `cacheRead` / `cacheWrite` 且工具 Schema 顺序与改动前逐项一致。

2. **打包同步与 Versta 全量门禁 + A0 安全审计**（在 `/Users/shqingda/Projects/versta`）：
   ```bash
   cd /Users/shqingda/Projects/versta
   ./scripts/bundle-ogma.sh
   ./scripts/verify-s0.sh
   ./scripts/verify-a0.sh
   ```
   - 新增 Versta 桥接单测（`ogma/side_stream_test.go`、`ogma/rewind_summarize_test.go`、`ogma/session_close_lru_test.go`）：
     - 验证 `/btw` 流式收到 `_ogma/session/side_question_chunk` 分片并支持中途 `dismissSide` 取消；
     - 验证 `summarize_before` 走 Ogma 原生 `_ogma/session/rewind (action="summarize")` 且压缩/回退后旧 `ogmaID` 收到 `session/close`，同时历史文件改动仍可查询与回滚；
     - 验证 S5 离线 Harness（6 任务）6/6 通过，采样多工作区任务后的 `ogmaRssSettledMiB` 下降幅度。

3. **桌面安装包重打（无窗口命令行打包）**：
   - 按约定直接重新打包 `build/darwin-arm64/Versta.app` 与 `versta-0.1.0-arm64.dmg` 并完成 `codesign --verify --deep --strict` 校验。

### Manual Verification
- 打开最新打包的 `Versta.app`，在任意会话中输入 `/btw 简述当前项目结构`：
  - 确认输入框上方旁问卡片立即开始流式逐字输出（不再空白等待整段结束），点击右上角关闭按钮可立即中止生成。
- 在同一会话执行一次文件修改后运行 `/compact` 或回退总结，确认右侧检查器「改动」面板仍能正常查看并回退压缩前的文件变更。
