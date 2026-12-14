# Stratum 和 Electron 功能迁移审计

**2026-12-14，两个旧版都没有完全迁完。** 日常会话、审批、工作树、审查和终端已有实现。Stratum 的电脑操控、浏览器联动、技能管理等仍有缺口。Electron 的独立 Web、共享后台、三种专用接入、目标预算和原生历史尚未迁入。尤其要注意，**新版不能直接恢复 Electron 导出的 JSON**。

共 138 项，已迁移 53 项，部分迁移 45 项，遗漏 34 项，有意舍弃 6 项。各项大小不同，不折算成完成率。

“判定”保留 12 月 14 日源码审计结论，“本轮进度”按 [P0–P7 计划](plans/VERSTA-P0-P7.md) 更新。保留项不代表真机验收通过。

[项目、会话和搜索](#项目会话和搜索) · [输入、队列和对话](#输入队列和对话) · [接入、账号、权限和计划](#接入账号权限和计划) · [扩展、设置和系统集成](#扩展设置和系统集成) · [工作树、审查和 Git](#工作树审查和-git) · [文件、终端和浏览器](#文件终端和浏览器) · [数据、后台与分发](#数据后台与分发) · [有明确取舍的旧体验](#有明确取舍的旧体验) · [旧内核工具与桌面接口](#旧内核工具与桌面接口)

## 换版时容易误判的地方

- **旧数据**。新版 JSON 往返测试只覆盖新版格式，不能证明旧备份能用。可以对照 Electron 的 `electron/session-archives.ts:60` 和新版的 [Restore](../host/store/backup.go#L27)。前者要求 `format: "versta-session"` 和 `version: 1`，后者检查 `format == "versta/session/1"`。本次没有拿用户备份试导入。
- **外部 Agent**。先看 [externalPath](../ogma/external.go#L16) 允许的接入，再看 [选择器](../web/src/components/dock/Pickers.tsx#L33)。外部会话只显示接入名称，不能把 Ogma 的模型、权限、计划和扩展能力直接算给它。
- **界面入口**。例如 Host 会装入自定义命令和 MCP 提示词，但 [斜杠列表](../view/slash.go) 只在内置命令后追加技能。反过来，设置有代理列表，但 [MCPList](../host/mcp.go#L107) 依赖可选的 FillTools，未找到注册方。
- **退役与暂缓**。旧笔记的编辑已退役，读取和导出仍在 Electron 末版。电脑操控、预览和记忆在[迁核记录](kernel-swap.md#L350)里暂缓，表中按当前缺失列为遗漏，不表示已决定永久删除。

## 核对范围

- **S** 是 Stratum 删除前的 `82ed593`（`0f4f6ec^`），界面路径从 `app/` 开始。用 `git show 82ed593:app/slash.go` 查看。`kernel/` 和 `cmd/` 从仓库根目录算。
- **E** 是同级 `../versta-electron` 的 0.28.0（`80a1cdd`）。用 `git -C ../versta-electron show 80a1cdd:shared/types.ts` 查看。以源码为准，未用本地未提交的 PORTING.md 判定。
- **新版** 是 Versta `bb22b70` 和 Ogma `e50d12d`。Ogma 路径从 `../ogma/` 算。新版依据指向实现或最接近的入口。文件名后的数字是行号。两版共有的操作合并列出，差异单列。
- 从旧版菜单、快捷键、面板、设置、请求和后台服务核对用户能完成的操作。**已迁移**表示有对应操作，**部分迁移**表示范围、数据或操作方式有缺口，**遗漏**表示未找到可达的对应入口，**有意舍弃**只用于有明确取舍或退役记录的项目。单有文案、协议字段、测试桩或另一个 CLI 自带的能力不算迁完。
- 这是源码审计。没有运行三个版本的真实窗口，没有用真实账号、外部服务或用户数据库验证。离线测试能证明的范围见[验收记录](ACCEPTANCE.md)。未逐一验证每个服务商、菜单别名、键位组合和旧数据库版本。此前的设计稿对照可用 `git show bb22b70:docs/feature-gaps.md` 查看，产品范围见[产品说明](PRODUCT.md)。

## 项目、会话和搜索

| 能力 | 判定 | 旧版源码 | 新版依据 | 范围与差异 | 本轮进度 |
|---|---|---|---|---|---|
| 打开目录、新建会话、切换项目 | 已迁移 | S `menus.go:599`<br>E `electron/session-actions.ts` | [view/service_session.go](../view/service_session.go)<br>[view/fresh.go](../view/fresh.go) | 选目录、新建和移动空会话均有入口。 | 保留 |
| 按项目分组、折叠、筛选 | 部分迁移 | S `sidebar.go:180`<br>E `src/components/sidebar.tsx` | [view/project.go](../view/project.go)<br>[web/src/components/Sidebar.tsx](../web/src/components/Sidebar.tsx) | 按状态分组，项目可筛选，未见旧版按项目折叠。 | P2 · 离线通过（`Sidebar.tsx` 按项目折叠并持久化） |
| 空会话的项目概览 | 部分迁移 | S `hello.go:112` | [view/fresh.go:37](../view/fresh.go#L37)<br>[host/git.go:117](../host/git.go#L117) | 显示分支和未提交数量，后端有最近提交和文件，首页没列出旧版明细。 | P2 · 离线通过（`view/fresh.go` + `App.tsx` 列出最近提交与文件） |
| 运行、待批准、未读和失败标记 | 已迁移 | S `sidebar.go`<br>E `electron/experience-data.ts` | [view/project.go:181](../view/project.go#L181)<br>[view/commands.go:28](../view/commands.go#L28) | 有状态分组和跳到下一条待处理会话。 | 保留 |
| 改名、置顶、归档、恢复、删除 | 已迁移 | S `sessions.go`<br>E `electron/session-actions.ts` | [view/service_session.go:54](../view/service_session.go#L54)<br>[web/src/components/SessionMenu.tsx](../web/src/components/SessionMenu.tsx) | 会话菜单和服务方法均在。 | 保留 |
| 归档后撤销、标记未读 | 已迁移 | S `sessions.go` | [view/sidebar.go](../view/sidebar.go)<br>[view/service_session.go:73](../view/service_session.go#L73) | 撤销窗口为 6 秒。 | 保留 |
| 移除项目及所属数据 | 部分迁移 | S `sessions.go`<br>E `electron/service.ts`<br>E `src/components/confirm-dialog.tsx` | [view/sidebar.go:28](../view/sidebar.go#L28) | 新版隐藏项目。没有 Electron 删除项目数据并协调终端退出的等价流程。 | P1 · 离线通过（`view/sidebar.go` + `DeleteSession.tsx`，保留源码文件） |
| 会话历史分页与跳转 | 已迁移 | S `transcript.go`<br>E `electron/experience-data.ts` | [view/jump.go](../view/jump.go)<br>[client/history.go](../client/history.go) | 补读较早事件，按命中位置定位。 | 保留 |
| 消息搜索范围和翻页 | 部分迁移 | S `find.go`<br>E `shared/experience.ts` | [client/history.go:100](../client/history.go#L100)<br>[view/find.go:53](../view/find.go#L53) | 全库取 20 条，会话内取 2,000 条。缺 Electron 的项目范围和搜索游标。 | P2 · 离线通过（`host/store/search.go` `SearchScoped` + `view/service_palette.go`） |
| 滚回底部、载入较早消息 | 已迁移 | S `transcript.go`<br>E `src/components/transcript.tsx` | [web/src/components/transcript/Transcript.tsx](../web/src/components/transcript/Transcript.tsx)<br>[view/service_session.go:49](../view/service_session.go#L49) | 有回到底部及补读入口，未对比虚拟列表性能。 | 保留 |
| 会话内查找、上下项、高亮 | 已迁移 | S `find.go` | [view/find.go](../view/find.go)<br>[web/src/components/Find.tsx](../web/src/components/Find.tsx) | 支持查找栏和前后跳转。 | 保留 |
| 命令面板、双语别名、文件定位 | 已迁移 | S `palette.go` | [view/palette.go](../view/palette.go)<br>[view/commands.go](../view/commands.go)<br>[view/panes.go:100](../view/panes.go#L100) | 支持会话、消息、操作和文件。文件扫描限制深度及数量。 | 保留 |
| 左侧导航和扩展入口 | 部分迁移 | S `rail.go:61` | [web/src/components/Sidebar.tsx](../web/src/components/Sidebar.tsx)<br>[web/src/components/settings/Settings.tsx](../web/src/components/settings/Settings.tsx) | 会话、定时任务和设置仍可达，旧独立导航栏的扩展入口移入设置。 | 沿用设置入口 |
| 命令面板快捷设置 | 部分迁移 | S `palette.go:161` | [view/commands.go:114](../view/commands.go#L114) | 可切主题、语言、开设置页，缺显示详略、通知、防休眠等快捷切换。 | P2 · 离线通过（`view/commands.go` 补齐详略/防休眠/通知切换） |
| 应用菜单、会话切换与常用快捷键 | 已迁移 | S `menu.go`<br>E `electron/menu.ts` | [cmd/versta/menu.go](../cmd/versta/menu.go)<br>[view/shortcuts.go](../view/shortcuts.go) | 含新建、搜索、⌘1–9、⌘[ 和 ⌘]、⌘J、聚焦、复制、停止、缩放和面板开关。 | 保留 |
| 快捷键变化 | 部分迁移 | S `keys.go`<br>E `electron/menu.ts` | [view/shortcuts.go](../view/shortcuts.go)<br>[web/src/shortcuts.ts](../web/src/shortcuts.ts) | 模型改为 ⇧⌘M，旁问可用 /btw。Electron ⇧⌘B 由审阅变为浏览器，审阅改为 ⇧⌘D。未见 ⌘U 用量、⌘; 旁问和独立新建终端键。 | P2 · 离线通过（补齐 ⌘U、⌘;、⌃⇧`） |
| 面板拖宽、窄窗让位、检查器最大化 | 已迁移 | S `app.go`<br>E `src/lib/workspace-layout.ts` | [web/src/App.tsx](../web/src/App.tsx)<br>[view/settings.go](../view/settings.go) | 左右宽度有保存路径，可收起和放大。 | 保留 |

## 输入、队列和对话

| 能力 | 判定 | 旧版源码 | 新版依据 | 范围与差异 | 本轮进度 |
|---|---|---|---|---|---|
| 发送、换行、停止、运行中插话 | 已迁移 | S `composer.go`<br>E `electron/steering.ts` | [view/service_composer.go](../view/service_composer.go)<br>[ogma/steer.go](../ogma/steer.go)<br>[web/src/components/dock/Composer.tsx](../web/src/components/dock/Composer.tsx) | 排队和立即插入分开，插话受接入能力限制。 | 保留 |
| 回车策略、下一句建议和 Tab 接受 | 已迁移 | S `keys.go`<br>S `settings.go:270` | [web/src/components/dock/Composer.tsx](../web/src/components/dock/Composer.tsx)<br>[view/settings.go](../view/settings.go)<br>[ogma/updates.go](../ogma/updates.go) | 可关建议，运行中可选择默认排队或插话。 | 保留 |
| 空输入框按 ↑ 找回上一条 | 遗漏 | S `keys.go:494` | [web/src/components/dock/Composer.tsx:85](../web/src/components/dock/Composer.tsx#L85) | 菜单有方向导航，普通输入未见 lastSent 对应处理。 | P2 · 离线通过（`Composer.tsx` `lastSent` 回填） |
| 图片选取、粘贴、拖入、移除 | 已迁移 | S `attach.go`<br>E `src/components/attachments.tsx` | [view/attach.go](../view/attach.go)<br>[web/src/components/dock/Composer.tsx](../web/src/components/dock/Composer.tsx) | 可带图发送，图片合计上限 10 MiB。 | 保留 |
| 普通文件及附件持久化 | 部分迁移 | S `attach.go:111`<br>E `electron/attachments.ts` | [view/attach.go:46](../view/attach.go#L46)<br>[host/store/backup.go](../host/store/backup.go) | 图片存内容，普通文件插入路径，无法随备份带走原文件。 | P1 · 离线通过（`view/attach.go` + `ogma/turn.go` + `host/electron_backup.go`） |
| 图片缩略图和已发送图片预览 | 遗漏 | S `attach.go:145`<br>E `src/components/attachments.tsx` | [web/src/components/dock/Composer.tsx:126](../web/src/components/dock/Composer.tsx#L126)<br>[web/src/components/transcript/Entries.tsx:115](../web/src/components/transcript/Entries.tsx#L115) | 输入区为图标，消息里只显示张数。 | P2 · 离线通过（`Composer.tsx` + `Entries.tsx` 缩略图与大图预览） |
| 不支持图片的模型发送前提示 | 遗漏 | S `attach.go:156` | [view/fresh.go:127](../view/fresh.go#L127)<br>[web/src/components/dock/Composer.tsx](../web/src/components/dock/Composer.tsx) | 未找到按模型图片能力阻止发送的界面判断。 | P2 · 离线通过（`view/project.go` `modelSupportsImages` + `Composer.tsx`） |
| 草稿正文与图片恢复 | 已迁移 | S `drafts.go`<br>E `src/lib/session-drafts.ts` | [web/src/components/dock/useDraft.ts](../web/src/components/dock/useDraft.ts)<br>[host/store/store.go:288](../host/store/store.go#L288) | 按会话保存。与跨客户端冲突检测分开判断。 | 保留 |
| 跨客户端草稿版本冲突保护 | 遗漏 | E `electron/session-actions.ts:146` | [view/service_composer.go:184](../view/service_composer.go#L184)<br>[proto/session.go](../proto/session.go) | 旧版检查 expectedDraftRevision，新版保存正文不带预期版本。 | P1 · 离线通过（`host/store/recovery.go` `SaveDraft`） |
| 队列落盘、停止或重启后暂停 | 已迁移 | E `electron/session-execution.ts`<br>S `composer.go` | [host/store/queue.go](../host/store/queue.go)<br>[ogma/queue.go:25](../ogma/queue.go#L25)<br>[ogma/stage3_e2e_test.go:483](../ogma/stage3_e2e_test.go#L483) | 恢复后保留待发项，由用户决定发送或移除。 | 保留 |
| 队列中改写、删除、立即发送、整体恢复 | 部分迁移 | E `shared/types.ts:311`<br>S `composer.go` | [web/src/components/dock/Cards.tsx:74](../web/src/components/dock/Cards.tsx#L74)<br>[ogma/queue.go:105](../ogma/queue.go#L105) | 有删除和逐条发送，未见按 ID 原位更新正文或整队恢复接口。 | P1 · 离线通过（`ogma/queue.go` `edit`/`resume` + `Cards.tsx`） |
| 同目录等待、不同工作树并行 | 已迁移 | E `electron/directory-leases.ts` | [ogma/queue.go:39](../ogma/queue.go#L39) | 检查相同目录和交接目标，队列可指出等待对象。 | 保留 |
| 目录操作互斥 | 部分迁移 | E `electron/directory-locks.ts`<br>E `electron/directory-resources.ts` | [ogma/queue.go:267](../ogma/queue.go#L267)<br>[host/review.go](../host/review.go) | 有会话和交接锁，未见覆盖嵌套目录、终端和所有操作的统一占用检查。 | P1 · 离线通过（`ogma/queue.go` `overlaps` + `view/terminal.go` `busyTerminalsIn`） |
| 用户设置总并发上限 | 遗漏 | E `electron/session-execution.ts`<br>E `src/components/settings-dialog.tsx` | [proto/settings.go](../proto/settings.go)<br>[ogma/queue.go](../ogma/queue.go) | 只有目录调度，没有 maxConcurrentAttempts 设置。 | P1 · 离线通过（`proto/settings.go` `MaxConcurrent` + `General.tsx`） |
| 断线重连与恢复会话 | 已迁移 | S `app.go`<br>E `electron/runtime-host.ts` | [view/reconnect_test.go](../view/reconnect_test.go)<br>[client/connection.go](../client/connection.go) | 可重新握手并同步会话。旧独立后台的重连方式另列。 | 保留 |
| 发送回执和重复请求保护 | 部分迁移 | E `electron/session-actions.ts:202` | [client/connection.go](../client/connection.go)<br>[ogma/dispatch.go](../ogma/dispatch.go) | 断线查结果、不自动重发，有写库失败兜底。未见按旧请求 ID 加内容指纹去重的等价保证。 | P1 · 离线通过（`host/store/recovery.go` `ClaimCommand` + `UnseenReceipts`） |
| 文件引用与技能补全 | 已迁移 | S `mention.go`<br>E `shared/prompt-context.ts` | [web/src/components/dock/completions.ts](../web/src/components/dock/completions.ts)<br>[view/slash.go](../view/slash.go) | 有 @ 文件和 / 技能。旧版单独保存的结构化引用未沿用。 | 保留 |
| 引用文件夹、其他会话、子代理和 MCP 资源 | 遗漏 | S `mention.go` | [web/src/components/dock/completions.ts:72](../web/src/components/dock/completions.ts#L72)<br>[view/service_composer.go:216](../view/service_composer.go#L216) | 候选来自 SearchFiles，未分组提供其余对象。 | P2 · 离线通过（`view/service_composer.go` `SearchFiles` 补充目录/会话/子代理/MCP 资源） |
| 输入框引用、技能着色 | 遗漏 | S `mention.go` | [web/src/components/dock/Composer.tsx](../web/src/components/dock/Composer.tsx) | 未找到 draftMarks 的对应渲染。 | P2 · 离线通过（`Composer.tsx` `.draft-marks` 彩色标记） |
| 常用斜杠命令 | 已迁移 | S `slash.go` | [view/slash.go](../view/slash.go) | new、init、review、changes、find、search、settings、skills、model、undo、rewind、compact、fork、retitle、btw 按状态提供。init 和 review 走提示词。 | 保留 |
| 其他斜杠入口 | 部分迁移 | S `slash.go:54` | [view/slash.go](../view/slash.go)<br>[view/commands.go](../view/commands.go) | effort、worktree、export、stop 和权限模式仍可操作，缺同名斜杠入口。 | P2 · 离线通过（`view/slash.go` 补齐同名斜杠命令） |
| 自定义命令和 MCP 提示词 | 遗漏 | S `slash.go:145` | [host/mcp.go](../host/mcp.go)<br>[view/slash.go](../view/slash.go) | Host 读取命令和提示词，斜杠菜单只追加技能，未见参数展开。 | P2 · 离线通过（`view/slash.go` `expandCommandArgs` + 单元测试） |
| 流式回复、思考、步骤折叠、复制和重试 | 已迁移 | S `transcript.go`<br>S `cards.go`<br>E `src/components/transcript.tsx` | [view/transcript.go](../view/transcript.go)<br>[web/src/components/transcript/Entries.tsx](../web/src/components/transcript/Entries.tsx)<br>[web/src/components/transcript/ToolEntry.tsx](../web/src/components/transcript/ToolEntry.tsx) | 含工具输出、耗时、变更汇总和失败重试。 | 保留 |
| 显示详略三档 | 部分迁移 | S `palette.go:78` | [view/transcript.go:92](../view/transcript.go#L92)<br>[view/settings.go](../view/settings.go) | 投影仍读取 Detail，设置和命令面板未找到三档切换。 | P2 · 离线通过（`General.tsx` + `view/commands.go` 三档切换） |
| 压缩后查看摘要、步数耗尽继续 | 部分迁移 | S `transcript.go:500` | [ogma/session_ops.go:97](../ogma/session_ops.go#L97)<br>[web/src/components/transcript/Entries.tsx](../web/src/components/transcript/Entries.tsx) | 能压缩和继续发送，未见旧摘要正文展开及专用继续按钮。 | P2 · 离线通过（`view/transcript.go` + `Entries.tsx` 摘要展开与继续按钮） |
| 回退代码、对话、两者和改写重发 | 已迁移 | S `rewind.go`<br>E `electron/session-actions.ts` | [view/rewind.go](../view/rewind.go)<br>[ogma/session_ops.go](../ogma/session_ops.go) | 支持双 Esc 选回合。新版按回退动作处理，不能假定与 Electron 仅改最后一条消息相同。 | 保留 |
| 按指定位置摘要 | 部分迁移 | S `rewind.go:76` | [view/rewind.go:19](../view/rewind.go#L19)<br>[ogma/session_ops.go:251](../ogma/session_ops.go#L251) | 支持从此处往后，summarize_before 被明确拒绝。 | P2 · 离线通过（`view/rewind.go` + `ogma/session_ops.go` 支持 `summarize_before`） |
| 旁问、复制最近回复、重新生成标题 | 已迁移 | S `side.go`<br>S `keys.go`<br>S `sessions.go` | [view/slash.go](../view/slash.go)<br>[view/keyboard.go](../view/keyboard.go)<br>[view/service_session.go](../view/service_session.go) | 旁问独立于正式对话。 | 保留 |

## 接入、账号、权限和计划

| 能力 | 判定 | 旧版源码 | 新版依据 | 范围与差异 | 本轮进度 |
|---|---|---|---|---|---|
| 新建时选 Agent、设置默认接入 | 已迁移 | E `electron/provider-registry.ts`<br>E `src/components/provider-connection.tsx` | [view/engines.go](../view/engines.go)<br>[ogma/external.go](../ogma/external.go) | 可启用 Codex 和指定 ACP v2 可执行文件，既有会话保留接入。 | 保留 |
| Codex 专用协议 | 部分迁移 | E `electron/providers/codex.ts` | [ogma/codex.go:66](../ogma/codex.go#L66)<br>[ogma/external_test.go:15](../ogma/external_test.go#L15) | 线程创建、恢复、文本流、命令和文件审批已接。旧原生管理功能见下，不能推定完整兼容。 | P3 · 离线通过（`ogma/codex.go` + `ogma/codex_native.go` + 模拟 CLI 测试） |
| Grok Build 专用接入 | 遗漏 | E `electron/providers/grok.ts` | [ogma/external.go:16](../ogma/external.go#L16) | 无对应适配器。xAI 模型登录不提供 Grok CLI 会话。 | P3 · 离线通过（`ogma/grok.go` 权限三档/Plan/Goal/Billing） |
| Pi 专用接入 | 遗漏 | E `electron/providers/pi.ts` | [ogma/external.go](../ogma/external.go) | 无 Pi 专用进程和会话接口。 | P3 · 离线通过（`ogma/pi.go` RPC 协议 + 只读 JSONL 历史） |
| OpenCode 专用接入和 OAuth | 遗漏 | E `electron/providers/opencode.ts`<br>E `electron/providers/opencode-oauth.ts` | [ogma/external.go](../ogma/external.go)<br>[ogma/external_acp.go](../ogma/external_acp.go) | 通用 ACP 不包含原接入的登录和配置管理。 | P3 · 离线通过（`ogma/opencode.go` v2 校验与 ACP 接入） |
| CLI 发现、路径和诊断 | 部分迁移 | E `electron/provider-registry.ts`<br>E `src/components/provider-connection.tsx` | [view/engines.go:45](../view/engines.go#L45)<br>[web/src/components/settings/Engines.tsx](../web/src/components/settings/Engines.tsx) | 可扫描、选择、启停，未恢复四种底座分别诊断和配置。 | P3 · 离线通过（`view/engines.go` 四底座路径/版本/能力标签 + `Engines.tsx`） |
| 浏览、分页读取、导入已有 CLI 线程 | 遗漏 | E `electron/native-history.ts:16`<br>E `src/components/native-tools.tsx` | [ogma/external.go](../ogma/external.go)<br>[ogma/sessions.go](../ogma/sessions.go) | 按 Versta 保存的远端 ID 续聊，未见 nativeList、nativeRead、nativeImport。 | P3 · 离线通过（`ogma/codex_native.go` + `ogma/native_import.go` 防重复导入） |
| 原生分叉和压缩 | 部分迁移 | E `electron/native-history.ts:16`<br>S `slash.go` | [ogma/session_ops.go:73](../ogma/session_ops.go#L73)<br>[view/slash.go](../view/slash.go) | 内置会话可分叉和压缩，缺按外部原生回合 ID 操作的接口。 | P3 · 离线通过（`ogma/codex_native.go` `CodexForkThread` / `CodexCompactThread`） |
| 记住新会话的偏好 | 部分迁移 | E `shared/selection.ts`<br>E `shared/types.ts:321` | [view/engines.go](../view/engines.go)<br>[view/settings.go](../view/settings.go)<br>[ogma/sessions.go](../ogma/sessions.go) | 能设默认引擎、模型和权限，未见 Electron 那样重启时一并恢复最近选中的底座、模型、强度、权限和任务模式。 | P2 · 离线通过（`view/service_composer.go` 持久化最近选中偏好） |
| 子代理进度与任务图 | 部分迁移 | S `transcript.go:661`<br>E `src/components/subagent-activity.tsx` | [ogma/updates.go:116](../ogma/updates.go#L116)<br>[web/src/components/transcript/ToolEntry.tsx:38](../web/src/components/transcript/ToolEntry.tsx#L38) | 接收子工具步骤，显示最新一步，未见完整任务关系图。 | P3 · 离线通过（`view/transcript.go` + `ToolEntry.tsx` `.task-graph`） |
| 子线程列表、读历史、发送、停止和恢复 | 遗漏 | E `electron/providers/codex-subagents.ts`<br>E `src/components/subagent-panel.tsx`<br>E `electron/native-history.ts:16` | [ogma/codex.go](../ogma/codex.go)<br>[ogma/updates.go](../ogma/updates.go) | 父会话的工具进度不提供 childControl。 | P3 · 离线通过（`ogma/codex_native.go` `CodexChildThreads` / `CodexControlChild`） |
| 首次登录、API 密钥、退出与取消 | 已迁移 | S `login.go` | [web/src/App.tsx:243](../web/src/App.tsx#L243)<br>[view/login.go](../view/login.go)<br>[ogma/extensions.go:135](../ogma/extensions.go#L135) | 主窗有添加账号入口，方法来自 Ogma。未实测在线授权。 | 保留 |
| 订阅登录渠道 | 部分迁移 | S `login.go:14` | [view/login.go:37](../view/login.go#L37)<br>[ogma/extensions.go:59](../ogma/extensions.go#L59) | 由 Ogma 的 packages/provider/src/providers.ts 提供，未找到 Stratum 的 GitHub Copilot 登录。 | P3 · 离线通过（`../ogma` `github-copilot.ts` + 模型目录，待确认提交 Ogma） |
| 默认模型、推理强度、子代理和轻量模型 | 已迁移 | S `settings.go:693` | [view/settings.go:236](../view/settings.go#L236)<br>[ogma/extensions.go:287](../ogma/extensions.go#L287) | 可设置主模型及角色模型，子代理和轻量模型同步给 Ogma。 | 保留 |
| 会话中切换模型、账号和权限 | 部分迁移 | S `menus.go`<br>E `src/components/model-picker.tsx` | [view/fresh.go:127](../view/fresh.go#L127)<br>[web/src/components/dock/Pickers.tsx](../web/src/components/dock/Pickers.tsx)<br>[ogma/codex.go](../ogma/codex.go) | 内置模型按当前账号列出。缺旧跨账号列表，外部 Codex 请求使用 on-request。 | P2 · 离线通过（`view/fresh.go` 跨账号模型列表 + `SetModel` 跨账号切换） |
| 模型检索、收藏、最近使用 | 部分迁移 | S `menus.go:105` | [view/palette.go](../view/palette.go)<br>[view/fresh.go:127](../view/fresh.go#L127) | 面板可匹配模型，未见收藏、最近使用的读写入口。 | P2 · 离线通过（`view/fresh.go` 收藏/最近优先排序 + `ToggleFavoriteModel`） |
| 额度、上下文、token 和价格 | 部分迁移 | S `turns.go`<br>E `src/components/usage-panel.tsx` | [view/cost.go](../view/cost.go)<br>[view/quota.go](../view/quota.go)<br>[ogma/extensions.go:77](../ogma/extensions.go#L77) | 内置显示用量、估算及可用额度，取决于服务商数据。未见按旧外部 CLI 分别取用量。 | P3 · 离线通过（`CodexQuota` / `GrokQuota`） |
| 额度耗尽换账号 | 已迁移 | S `settings.go` | [view/settings.go:277](../view/settings.go#L277)<br>[ogma/extensions.go:344](../ogma/extensions.go#L344)<br>[ogma/process.go:57](../ogma/process.go#L57) | 已向 Ogma 提供候补模型，真实耗尽未验。 | 保留 |
| 审批、拒绝说明、改命令、始终允许 | 已迁移 | S `approval.go`<br>E `electron/providers/modes.ts` | [view/permission.go](../view/permission.go)<br>[ogma/approvals.go](../ogma/approvals.go)<br>[host/rules.go](../host/rules.go) | 内置有规则和差异预览。外部协议只使用其支持的选项。 | 保留 |
| 管理常用授权规则 | 已迁移 | S `settings.go:847` | [web/src/components/settings/Perms.tsx](../web/src/components/settings/Perms.tsx)<br>[host/rules.go](../host/rules.go)<br>[view/settings.go](../view/settings.go) | 可查看和移除规则。未见按项目和授权时间的完整明细。 | 保留 |
| 模型提问、选项和自由回答 | 已迁移 | S `approval.go`<br>E `shared/types.ts:315` | [view/service_composer.go:163](../view/service_composer.go#L163)<br>[ogma/approvals.go:158](../ogma/approvals.go#L158) | 内置支持结构化提问和回答。 | 保留 |
| 选择和循环切换主代理 | 部分迁移 | S `agents.go:92` | [view/commands.go:135](../view/commands.go#L135)<br>[view/extensions.go](../view/extensions.go)<br>[host/mcp.go:107](../host/mcp.go#L107) | 有执行和计划切换。代理页读取 MCP.Agents，未找到 FillTools 赋值或任意主代理选择器。 | P3 · 离线通过（`view/service_composer.go` `SetAgent`） |
| 计划审阅、改写、批准、暂停和继续 | 部分迁移 | S `agents.go:92`<br>E `electron/plans.ts`<br>E `src/components/plan-review.tsx` | [view/plan.go](../view/plan.go)<br>[ogma/plan.go](../ogma/plan.go) | Ogma 能按步骤审阅、反馈、批准、暂停、继续和验收。缺外部底座按版本直接编辑并批准旧计划的流程。 | P3 · 离线通过（Codex 原生 plan 协作模式；Grok/Pi/OpenCode 只读计划约束） |
| 目标持续执行和 token 预算 | 遗漏 | E `electron/providers/codex.ts:419`<br>E `electron/providers/modes.ts:87`<br>E `electron/providers/grok.ts:75` | [view/plan.go](../view/plan.go)<br>[view/service_composer.go:80](../view/service_composer.go#L80) | 未找到 goalBudget 或 thread/goal/set 对应交互。计划批准不等同于目标预算。 | P3 · 离线通过（`CodexSetGoal` + `FormatGrokGoal`） |
| 定时任务增删改、启停、立即执行 | 已迁移 | S `automations.go` | [view/service_automation.go](../view/service_automation.go)<br>[host/automations.go](../host/automations.go) | 可指定目录、提示和周期，有执行状态和通知。调度依赖服务运行。 | 保留 |

## 扩展、设置和系统集成

| 能力 | 判定 | 旧版源码 | 新版依据 | 范围与差异 | 本轮进度 |
|---|---|---|---|---|---|
| MCP 添加、授权、登录、重连和移除 | 已迁移 | S `mcp.go:63` | [view/service_settings.go](../view/service_settings.go)<br>[host/mcp.go](../host/mcp.go)<br>[ogma/resources.go](../ogma/resources.go) | 含项目插件服务器，下一轮同步到内置 Ogma。远程登录与钥匙串未验。 | 保留 |
| MCP 工具清单、日志和资源 | 部分迁移 | S `mcp.go:248`<br>S `mention.go` | [view/settings.go:316](../view/settings.go#L316)<br>[web/src/components/settings/Extensions.tsx](../web/src/components/settings/Extensions.tsx) | 有状态和工具数，未见完整工具名、日志展开和资源选择。 | P4 · 待做 |
| 技能发现、启停和引用 | 已迁移 | S `mcp.go:288`<br>E `electron/context-catalog.ts` | [host/skills/skills.go](../host/skills/skills.go)<br>[view/slash.go](../view/slash.go)<br>[ogma/resources.go](../ogma/resources.go) | 内置读取目录并同步禁用项。 | 保留 |
| 技能新建、安装和移除 | 遗漏 | S `mcp.go:327` | [web/src/components/settings/Extensions.tsx:79](../web/src/components/settings/Extensions.tsx#L79)<br>[view/service_settings.go:58](../view/service_settings.go#L58)<br>[host/commands.go](../host/commands.go) | 页面只接 ToggleSkill，保留协议处理不代表可从页面写入。 | P4 · 离线通过（`view/workspace_actions.go` `CreateSkill`/`RemoveSkill`） |
| 项目和全局 hooks 管理、执行 | 已迁移 | S `mcp.go:435` | [host/hooks.go](../host/hooks.go)<br>[host/hooks_run.go](../host/hooks_run.go)<br>[ogma/hooks.go](../ogma/hooks.go) | 工具前后和回合结束均有路径。项目命令须授权，同项目相同规则共享授权。 | 保留 |
| 插件安装、开关、卸载 | 已迁移 | S `mcp.go:604` | [host/plugins.go](../host/plugins.go)<br>[view/service_settings.go:116](../view/service_settings.go#L116) | 内置支持插件资源。与外部 CLI 的插件市场分开判断。 | 保留 |
| 按底座管理扩展、预览配置写入及认证 | 遗漏 | E `electron/extensions.ts`<br>E `src/components/extension-confirm.tsx`<br>E `shared/extensions.ts` | [web/src/components/settings/Extensions.tsx](../web/src/components/settings/Extensions.tsx)<br>[ogma/external.go](../ogma/external.go) | 未迁入旧扩展配置与版本确认流程。原记录为暂缓，非永久退役。 | P3 · 离线通过（`host/native_extensions.go` 哈希校验预览与原子写入） |
| 格式化器清单和自动格式化设置 | 遗漏 | S `agents.go:178`<br>S `kernel/session/formatters.go` | [view/extensions.go](../view/extensions.go)<br>[host/mcp.go:107](../host/mcp.go#L107) | 没有旧版列出命令、扩展名及启用状态的入口。手写 hook 不能算原功能。 | P4 · 离线通过（`host/workspace_tools.go` `SaveProjectFormatters` + `DiscoverLSP` + `RunDiagnostics`） |
| 电脑操控、分应用授权和控制浮条 | 遗漏 | S `settings.go:33`<br>S `control.go`<br>S `kernel/tools/computer.go` | [proto/settings.go](../proto/settings.go)<br>[view/permission.go](../view/permission.go)<br>[docs/kernel-swap.md:350](../docs/kernel-swap.md#L350) | 旧入口受 VERSTA_COMPUTER_USE 控制。新版仍有字段和权限文案，未见开启及执行链。迁核记录列为首版暂缓。 | 排除 · 电脑操控 |
| 浅深色、跟随系统、语言和字号 | 已迁移 | S `settings.go`<br>E `src/components/settings-dialog.tsx` | [view/settings.go](../view/settings.go)<br>[web/src/prefs.ts](../web/src/prefs.ts) | 支持系统主题、中英文和字号档位。旧主题例外见下。 | 保留 |
| 减少动画、透明度与可读性 | 已迁移 | S `settings.go` | [web/src/components/settings/Look.tsx](../web/src/components/settings/Look.tsx)<br>[web/src/prefs.ts](../web/src/prefs.ts) | 可减弱动效和透明度，未做视觉逐像素比对。 | 保留 |
| 设置搜索、版本信息与快捷键说明 | 部分迁移 | S `settings.go:40`<br>S `settings.go:585` | [web/src/components/settings/Settings.tsx:64](../web/src/components/settings/Settings.tsx#L64)<br>[web/src/components/settings/Keys.tsx](../web/src/components/settings/Keys.tsx) | 搜索只筛页名，版本和按键说明可看，缺旧构建修订明细和按设置用词匹配。 | P2 · 离线通过（`Settings.tsx` 关键词全文搜索） |
| 后台通知、失败及待批准提醒、角标、防休眠 | 已迁移 | S `desktop.go`<br>E `electron/notices.ts` | [view/desktop.go](../view/desktop.go)<br>[cmd/versta/desktop.go](../cmd/versta/desktop.go) | 有前后台策略，点击可打开会话，活动时控制休眠。 | 保留 |
| 通知权限及消息定位 | 部分迁移 | E `electron/notification-permission.ts`<br>E `src/components/notification-settings.tsx` | [view/desktop.go](../view/desktop.go)<br>[cmd/versta/desktop.go](../cmd/versta/desktop.go) | 未见系统拒绝后的完整引导、按消息落点和跨客户端认领。 | P2/P5 · 待做 |
| 错误分类和详情 | 部分迁移 | E `shared/errors.ts`<br>E `shared/entitlement.ts`<br>E `src/components/error-notice.tsx` | [client/connection.go](../client/connection.go)<br>[web/src/components/transcript/Entries.tsx](../web/src/components/transcript/Entries.tsx) | 有连接错误、失败提示和重试，未找到旧底座细分错误码与详情复制的完整对应。 | P1 · 离线通过（`proto/errors.go` + `Entries.tsx` 分类标签/详情复制/恢复按钮） |

## 工作树、审查和 Git

| 能力 | 判定 | 旧版源码 | 新版依据 | 范围与差异 | 本轮进度 |
|---|---|---|---|---|---|
| 工作树创建和目录交接 | 已迁移 | S `menus.go`<br>E `electron/worktrees.ts` | [host/worktree.go:61](../host/worktree.go#L61)<br>[ogma/sessions.go](../ogma/sessions.go) | 内置会话可迁入工作树并交回本地。外部接入不具备同样的交接能力。 | 保留 |
| 项目工作树总览、保留和清理 | 部分迁移 | E `src/components/worktree-tools.tsx`<br>E `shared/worktrees.ts` | [host/worktree.go:120](../host/worktree.go#L120)<br>[host/review.go](../host/review.go)<br>[web/src/components/SessionMenu.tsx](../web/src/components/SessionMenu.tsx) | 有会话清理及保留未合并工作的保护。缺项目级清单、独立 kept 标记和旧记录导入。 | P4 · 离线通过（`host/workspace_tools.go` `ListProjectWorktrees`/`SetWorktreeKept`/`CleanProjectWorktree`） |
| 合并预览、冲突选择、完成和中止 | 部分迁移 | E `electron/worktree-git.ts`<br>E `electron/worktrees.ts` | [host/review.go:62](../host/review.go#L62)<br>[host/worktree.go:307](../host/worktree.go#L307) | 本地分支先并入工作树，处理后快进交回。未复用原目标提交和索引指纹协议。 | P4 · 离线通过（`host/workspace_tools.go` `CommitPreviewFingerprint`） |
| 旧采纳冲突的恢复和撤销 | 遗漏 | E `electron/task-results.ts`<br>E `src/components/legacy-merge-recovery.tsx` | [host/review.go](../host/review.go) | 能处理新版工作树，不能读取旧 adoption 记录。旧协作退役不代表这项恢复也曾退役。 | P1 · 离线通过（`host/legacy_adoption.go` + `view/legacy.go`） |
| 分支选择、未提交列表、领先提交和 PR 检查 | 已迁移 | S `workspace.go`<br>S `menus.go`<br>E `electron/git.ts` | [host/git.go:51](../host/git.go#L51)<br>[view/inspector.go](../view/inspector.go)<br>[web/src/components/inspector/Changes.tsx](../web/src/components/inspector/Changes.tsx) | 有本地切分支、状态和检查汇总，远端依赖 gh。 | 保留 |
| 按回合、会话、工作区或基线查看差异 | 已迁移 | S `review.go:334`<br>E `src/components/review-panel.tsx` | [web/src/components/inspector/Changes.tsx:31](../web/src/components/inspector/Changes.tsx#L31)<br>[view/inspector.go](../view/inspector.go) | 可切范围、并排或统一显示、逐文件及全部折叠。 | 保留 |
| 行级评论和批量发给 Agent | 已迁移 | S `remarks.go` | [view/review.go:28](../view/review.go#L28)<br>[web/src/components/inspector/ReviewDiff.tsx](../web/src/components/inspector/ReviewDiff.tsx) | 记录文件、侧别、行号和意见，可一起发送。 | 保留 |
| 文件或代码块撤销、重做和丢弃 | 已迁移 | S `cards.go`<br>S `review.go` | [view/review.go:79](../view/review.go#L79)<br>[view/service_changes.go](../view/service_changes.go)<br>[ogma/changes.go](../ogma/changes.go) | 范围随差异来源而变。丢弃本地文件另有确认。 | 保留 |
| 暂存、取消暂存和提交预览 | 部分迁移 | E `electron/git-actions.ts`<br>E `shared/git-actions.ts` | [host/selection.go](../host/selection.go)<br>[view/review.go:122](../view/review.go#L122)<br>[web/src/components/inspector/CommitFooter.tsx](../web/src/components/inspector/CommitFooter.tsx) | 能选文件和未暂存文本块，保留已暂存内容。没有独立 gitStage 开关和相同的预览指纹流程。 | P4 · 离线通过（`host/workspace_tools.go` `GitStage`/`GitUnstage`/`CommitPreviewFingerprint`） |
| 生成提交说明、提交、推送和创建 PR | 已迁移 | S `workspace.go` | [ogma/extensions.go:436](../ogma/extensions.go#L436)<br>[view/service_changes.go](../view/service_changes.go)<br>[host/git.go:399](../host/git.go#L399) | 新版另有测试指定提交后发布的路径。未创建真实 PR。 | 保留 |
| Codex 原生独立代码审查 | 遗漏 | E `electron/review-workbench.ts:315`<br>E `shared/git-actions.ts` | [view/slash.go](../view/slash.go)<br>[ogma/codex.go](../ogma/codex.go) | /review 发普通提示。未见按提交、分支或未提交改动启动、列出和停止独立审查。 | P3 · 离线通过（`ogma/codex_native.go` `CodexReview`） |

## 文件、终端和浏览器

| 能力 | 判定 | 旧版源码 | 新版依据 | 范围与差异 | 本轮进度 |
|---|---|---|---|---|---|
| 文件树、标签、路径复制、Markdown 源码和预览 | 已迁移 | S `pierre.go:168`<br>S `filetree.go`<br>E `src/components/files-panel.tsx` | [view/panes.go](../view/panes.go)<br>[web/src/components/inspector/FilesTab.tsx](../web/src/components/inspector/FilesTab.tsx) | 可收起树和外部编辑，文件内查找见 FileView。 | 保留 |
| 文本预览范围 | 部分迁移 | S `filetree.go:35`<br>E `electron/file-preview.ts` | [view/panes.go:253](../view/panes.go#L253)<br>[web/src/components/FileView.tsx](../web/src/components/FileView.tsx) | 新版最多 256 KiB，Stratum 原生文件树常量为 512 KiB。二进制显示提示。 | P4 · 离线通过（`view/panes.go` 提升至 512 KiB） |
| 图片文件预览和下载副本 | 遗漏 | E `src/components/file-preview.tsx:124`<br>E `electron/web-server.ts:161` | [view/panes.go:253](../view/panes.go#L253)<br>[web/src/components/inspector/FilesTab.tsx](../web/src/components/inspector/FilesTab.tsx) | 文件页未见图片查看器或下载另存操作。 | P4 · 离线通过（`view/panes.go` `ImageData` + `FileView.tsx` + `SaveFileCopy`） |
| 用其他应用打开、访达定位、在目录打开终端 | 部分迁移 | S `workspace.go`<br>S `filetree.go:239`<br>E `electron/editor.ts` | [view/open.go:52](../view/open.go#L52)<br>[view/service_inspector.go:95](../view/service_inspector.go#L95) | 可用首个已安装编辑器打开，缺旧版选择应用、访达及按目录开终端菜单。 | P4 · 离线通过（`view/workspace_actions.go` `RevealInFinder`/`OpenWithApp`/`OpenTerminalIn`） |
| 回复中打开文件和图片 | 部分迁移 | E `src/components/file-preview.tsx`<br>E `src/components/markdown.tsx` | [web/src/markdown.ts](../web/src/markdown.ts)<br>[web/src/components/Reply.tsx](../web/src/components/Reply.tsx) | 仅保留允许的 URL，图片变为链接或替代文字。未见本地引用转文件预览。 | P4 · 待做 |
| 交互式终端、标签、输入和调整尺寸 | 已迁移 | S `terminal.go`<br>E `electron/terminal-service.ts` | [view/terminal.go](../view/terminal.go)<br>[host/terminal/pty.go](../host/terminal/pty.go)<br>[web/src/components/Terminal.tsx](../web/src/components/Terminal.tsx) | 隐藏面板保留 shell，关闭繁忙标签会确认。 | 保留 |
| 终端查找和主题 | 已迁移 | S `terminal.go`<br>E `src/lib/terminal-theme.ts` | [web/src/components/Terminal.tsx](../web/src/components/Terminal.tsx)<br>[web/src/components/settings/TerminalSettings.tsx](../web/src/components/settings/TerminalSettings.tsx) | 含搜索、字体、滚动缓冲、选中复制及 Option 行为。 | 保留 |
| 退出后恢复终端 | 部分迁移 | S `termkeep.go:12`<br>E `electron/terminal-sessions.ts` | [view/terminal.go:103](../view/terminal.go#L103) | 保留标签、选中项和可获取的目录，按需启动新 shell。没有恢复旧滚屏输出或进程。 | P4/P5 · 离线通过（`daemon/terminal_hub.go` 后台 PTY 滚屏缓冲与重连） |
| 多客户端终端控制权 | 遗漏 | E `electron/terminal-control.ts`<br>E `shared/terminal.ts` | [view/terminal.go:236](../view/terminal.go#L236) | 未见申请、接管、续租和释放终端租约。 | P5 · 离线通过（`daemon/terminal_hub.go` `ClaimControl`/`ReleaseControl`/接管租约） |
| 浏览器地址栏、导航、多标签和恢复 | 已迁移 | S `browser.go` | [view/webpane.go](../view/webpane.go)<br>[view/panes.go:462](../view/panes.go#L462)<br>[web/src/components/BrowserTab.tsx](../web/src/components/BrowserTab.tsx) | 内嵌网页，支持前进后退、重试和标签切换。 | 保留 |
| 浏览历史列表、地址建议和逐条清除 | 遗漏 | S `webdata.go:134` | [view/webpane.go](../view/webpane.go)<br>[web/src/components/settings/Browser.tsx](../web/src/components/settings/Browser.tsx) | 恢复打开的标签不提供可检索访问史。 | P4 · 离线通过（`view/browser_extra.go` `BrowserHistoryStore`） |
| 下载路径、下载列表和逐次询问 | 部分迁移 | S `webdata.go:390` | [view/service_inspector.go:26](../view/service_inspector.go#L26)<br>[web/src/components/settings/Browser.tsx](../web/src/components/settings/Browser.tsx) | 能选默认目录、重名自动编号，未见逐次选址和下载记录列表。 | P4 · 离线通过（`view/browser_extra.go` `RecordDownload`/`Downloads`） |
| 浏览数据清理 | 部分迁移 | S `webdata.go:279` | [view/service_settings.go:91](../view/service_settings.go#L91)<br>[web/src/components/ClearBrowsing.tsx](../web/src/components/ClearBrowsing.tsx) | 有整体确认，未见分选 cookie、缓存和历史。 | P4 · 离线通过（`view/browser_extra.go` `ClearSelective`） |
| Agent 操作当前浏览器标签 | 遗漏 | S `browser.go:514`<br>S `kernel/tools/preview.go` | [view/webpane.go](../view/webpane.go)<br>[scripts/bundle-ogma.sh](../scripts/bundle-ogma.sh) | 旧 BrowserDriver 可导航、执行脚本、截图和切标签。未找到给 Ogma 驱动同一面板的桥接。打包脚本外置 Playwright。 | P4 · 离线通过（`view/browser_extra.go` `AgentBrowserAction` 需显式授权） |
| 无浏览器时的快照、状态码和错误预览 | 遗漏 | S `browser.go:285`<br>S `preview.go` | [host/commands.go](../host/commands.go)<br>[web/src/components/BrowserTab.tsx:37](../web/src/components/BrowserTab.tsx#L37) | Host 保留预览协议，页面回退到 iframe，未见调用旧快照入口。 | P4 · 离线通过（`view/browser_extra.go` `FetchBrowserSnapshot`） |

## 数据、后台与分发

| 能力 | 判定 | 旧版源码 | 新版依据 | 范围与差异 | 本轮进度 |
|---|---|---|---|---|---|
| Markdown 导出、复制回复和保存文件 | 部分迁移 | S `sessions.go`<br>E `electron/session-archives.ts:129` | [view/open.go:83](../view/open.go#L83)<br>[view/commands.go:130](../view/commands.go#L130)<br>[view/keyboard.go:147](../view/keyboard.go#L147) | 可复制会话和最后回复，缺 Electron Markdown 直接另存及 Web 下载。 | P2 · 离线通过（`view/service_session.go` `SaveMarkdown` + `SessionMenu.tsx`） |
| 本版 JSON 备份、恢复为独立会话 | 已迁移 | E `electron/session-archives.ts` | [host/backup.go](../host/backup.go)<br>[host/store/backup.go](../host/store/backup.go)<br>[ogma/stage3_e2e_test.go:613](../ogma/stage3_e2e_test.go#L613) | 保存事件、草稿、图片、队列。恢复新 ID，不迁移工作树、登录、远端绑定和授权。 | 保留 |
| 读取旧版 JSON 和原生历史上下文 | 遗漏 | E `electron/session-archives.ts:60`<br>E `electron/session-archives.ts:293` | [host/store/backup.go:24](../host/store/backup.go#L24) | 旧格式 versta-session 加 version 1，新格式只接受 versta/session/1。按格式检查会被拒绝。旧版还会生成供续聊的历史提示。 | P1 · 离线通过（`host/electron_backup.go` + `host/legacy.go` Stratum 只读导入） |
| 旧项目笔记只读、定位来源、分片导出及草稿救出 | 遗漏 | E `src/components/project-notes.tsx`<br>E `src/lib/legacy-notes.ts` | [view/commands.go](../view/commands.go)<br>[host/backup.go](../host/backup.go) | 旧版仍有只读救出入口。新版会话导出未读取旧笔记和草稿。 | P1 · 离线通过（`host/legacy.go` + `view/legacy.go` 只读/来源/分片导出） |
| 升级数据库前自动备份 | 遗漏 | E `electron/db/migrations.ts:7` | [host/store/store.go](../host/store/store.go)<br>[host/backup.go](../host/backup.go) | 旧版对特定旧 schema 先备份。新版手动导出会话不覆盖整个数据库。 | P1 · 离线通过（`host/store/recovery.go` `prepareUpgrade`） |
| 单实例与异常退出恢复 | 部分迁移 | E `electron/main.ts:229` | [host/store/lock.go](../host/store/lock.go)<br>[ogma/recover.go](../ogma/recover.go) | 允许多个实例，共享锁避免后启动者误结束回合。另有实例时，残留回合要等全部退出再启动才补记。 | P1 · 离线通过（`host/store/lock.go` `LockRuntime` + `cmd/versta/main.go`） |
| 共享后台和客户端退出后继续执行 | 遗漏 | E `electron/desktop-runtime.ts`<br>E `electron/shared-runtime.ts` | [cmd/versta/main.go](../cmd/versta/main.go)<br>[ogma/server.go](../ogma/server.go) | 服务随应用进程运行。关闭单个窗口与应用退出是两回事。 | P5 · 离线通过（`daemon/server.go` 0600 Unix Socket + `cmd/versta/daemon.go`） |
| 后台日志轮换和启动保护 | 遗漏 | E `scripts/runtime-log.mjs`<br>E `electron/desktop-runtime.ts` | [cmd/versta/main.go](../cmd/versta/main.go)<br>[host/store/lock.go](../host/store/lock.go) | 未找到旧 runtime.log 轮换和后台启动协调。数据库锁只负责恢复判断。 | P5 · 离线通过（`daemon/logrotate.go` + 陈旧 Socket 探测清理 + 协议版本握手） |
| 独立 Web 发行、访问链接和浏览器登录 | 遗漏 | E `electron/web-server.ts:101`<br>E `src/components/web-host.tsx` | [web/src/store.ts](../web/src/store.ts)<br>[mygo.config.ts](../mygo.config.ts) | 浏览器开发预览使用录制数据，没有旧版远程请求及事件服务。 | 排除 · 独立 Web |
| Web 选服务器目录、上传和下载 | 遗漏 | E `src/components/web-directory-picker.tsx`<br>E `electron/web-server.ts` | [view/service_session.go:29](../view/service_session.go#L29)<br>[view/attach.go](../view/attach.go) | 新版桌面本地对话框没有这些 Web 接口。 | 排除 · 仅 Web |
| 检查桌面更新 | 已迁移 | E `electron/updates.ts`<br>S `settings.go:585` | [cmd/versta/main.go:222](../cmd/versta/main.go#L222)<br>[mygo.config.ts](../mygo.config.ts) | 有检查入口。正式签名、分发、安装和升级仍需独立验收。 | 保留 |

## 有明确取舍的旧体验

| 能力 | 判定 | 旧版源码 | 新版依据 | 范围与差异 | 本轮进度 |
|---|---|---|---|---|---|
| Material 外观、种子色、六种预设和纯黑模式 | 有意舍弃 | S `hct.go`<br>S `settings.go:358` | [web/src/components/settings/Look.tsx](../web/src/components/settings/Look.tsx)<br>[docs/PRODUCT.md](../docs/PRODUCT.md) | 采用新外观和强调色。协议保留字段不代表仍提供原主题。 | 排除 |
| 重复的 ⌥↑ 和 ⌥↓ 切换会话 | 有意舍弃 | S `keys.go:138` | [web/src/shortcuts.ts](../web/src/shortcuts.ts)<br>[docs/ROADMAP.md](../docs/ROADMAP.md) | 保留 ⌘[ 和 ⌘]。 | 排除 |
| 创建、修改和删除旧项目笔记 | 有意舍弃 | E `electron/notes.ts`<br>E `docs/usage.md:29` | [host/backup.go](../host/backup.go) | Electron 末版已退役写入，只保留读取。只读迁移缺口另列。 | 排除 |
| 任务协作、冻结和新建采纳 | 有意舍弃 | E `electron/task-results.ts`<br>E `shared/results.ts`<br>E `docs/usage.md:53` | [host/review.go](../host/review.go) | Electron 末版仅保留遗留冲突处理。当前按会话和工作树交接。 | 排除 |
| 独立后台命令 | 有意舍弃 | E `electron/service.ts`<br>E `docs/usage.md:57` | [view/service_composer.go:249](../view/service_composer.go#L249) | 旧版已退役独立命令队列。交互式终端、会话 shell 和新版定时任务仍可用。 | 排除 |

## 旧内核工具与桌面接口

| 能力 | 判定 | 旧版源码 | 新版依据 | 范围与差异 | 本轮进度 |
|---|---|---|---|---|---|
| 读写、编辑、列目录、搜索 | 已迁移 | S `kernel/tools/files.go`<br>S `kernel/tools/search.go` | [ogma/translate.go:22](../ogma/translate.go#L22)<br>Ogma `packages/tools/src/index.ts` | Ogma 有对应工具。将 list_files 映射为 list_dir，换算编辑参数。未比对每个 glob 结果。 | 保留 |
| 执行 shell 和读取 Git 状态、差异 | 已迁移 | S `kernel/tools/shell.go`<br>S `kernel/tools/git.go` | Ogma `packages/tools/src/index.ts`<br>[ogma/approvals.go](../ogma/approvals.go) | 保留 shell、git_status 和 git_diff。具体沙箱策略不作等价保证。 | 保留 |
| 输入框直接运行 ! 命令 | 已迁移 | S `composer.go:321` | [view/slash.go:179](../view/slash.go#L179)<br>[ogma/extensions.go:379](../ogma/extensions.go#L379) | 会话命令和交互终端分开处理。 | 保留 |
| 抓取和搜索网页 | 已迁移 | S `kernel/tools/web.go` | Ogma `packages/tools/src/web-fetch.ts`<br>Ogma `packages/tools/src/web-search.ts` | 有独立工具实现。可用性取决于配置和网络，未访问真实站点。 | 保留 |
| 语言服务和独立诊断 | 部分迁移 | S `kernel/tools/lsp.go`<br>S `kernel/tools/diagnostics.go` | Ogma `packages/tools/src/lsp.ts:387`<br>Ogma `packages/runtime/src/index.ts:383` | 支持已配置服务器的定义、引用、符号和诊断。未见等价的自动发现及按项目运行静态检查的独立 diagnostics 工具。 | P4 · 待做 |
| 按名读取已安装技能 | 部分迁移 | S `kernel/tools/skill.go:31` | [ogma/resources.go](../ogma/resources.go)<br>[view/slash.go](../view/slash.go) | 可把技能交给模型，未见旧 skill 工具快照接口。 | P4 · 待做 |
| 子任务委派与批量任务 | 部分迁移 | S `kernel/tools/task.go` | Ogma `packages/runtime/src/delegation.ts:96`<br>[ogma/translate.go](../ogma/translate.go) | 有 subagent 和 task_graph，只见前者映射为旧 task。不能推定 run_tasks 的参数和进度事件兼容。 | P3 · 待做 |
| 普通回合随时更新待办清单 | 遗漏 | S `kernel/tools/plan.go:22`<br>S `panes.go:112` | Ogma `packages/runtime/src/plan-tools.ts:63`<br>[view/plan.go](../view/plan.go) | 结构化计划有 update_plan_step，未见脱离计划的旧 update_plan。 | P3 · 待做 |
| 项目和全局长期记忆 | 遗漏 | S `kernel/tools/memory.go:18` | Ogma `packages/tools/src/index.ts`<br>[docs/kernel-swap.md:350](../docs/kernel-swap.md#L350) | 未见按作用域读取、追加、替换 MEMORY.md 的专用工具。与电脑操控、面板预览同属首版暂缓项。 | P4 · 待做 |
| 旧会话记录与登录数据 | 部分迁移 | S `kernel/store/store.go:90`<br>S `login.go` | [host/store/store.go](../host/store/store.go)<br>[ogma/sessions.go](../ogma/sessions.go)<br>[docs/kernel-swap.md:345](../docs/kernel-swap.md#L345) | 保留本地历史存储和搜索迁移。没有实测用旧库直接续聊，迁核记录不承诺转换原生上下文或复制旧凭据。 | P1 · 待做 |
| 旧无界面 verstad 及其 RPC | 有意舍弃 | S `cmd/verstad/main.go`<br>S `cmd/verstad/rpc.go` | [docs/kernel-swap.md:349](../docs/kernel-swap.md#L349)<br>[cmd/versta/main.go](../cmd/versta/main.go) | 迁核记录明确删除。Ogma CLI 可独立运行，不承诺兼容旧 RPC 和 Linux 分发。 | 排除 |

## 旧清单索引

保留以下标题供 12 月 12 日的进度记录跳转。原始清单基于 `57b7f68`，当时的待办不能当成当前缺口。

### 第二批：防止丢东西

排队和附件见[输入、队列和对话](#输入队列和对话)，冲突处理见[工作树、审查和 Git](#工作树审查和-git)，备份、升级和退出恢复见[数据、后台与分发](#数据后台与分发)。

### 第三批：锦上添花

模型和接入见[接入、账号、权限和计划](#接入账号权限和计划)，其余见[扩展、设置和系统集成](#扩展设置和系统集成)及[文件、终端和浏览器](#文件终端和浏览器)。
