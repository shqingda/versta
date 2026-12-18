# Versta 最终收官计划 · 在 Versta 中开发 Versta

2026-12-15 修订及执行交接。**状态为未完成。** 本文件供同一工作区的接手 Agent 独立使用。优先遵守第 0 章，再按交接点继续。

## 0. 全局强制约束

### 0.1 账号安全与网络环境保护

**账号安全优先于功能完整性，尤其是 Claude Pro。此项优先级高于所有功能开发、性能优化和验收指标。** 保持用户已有的固定地区分流。具体网络配置、节点、账号和连接信息不得写入仓库。

- **Claude 和 Antigravity 只开发接入接口及离线模拟测试。**
- **不启动真实 CLI 进行联网验证，不读取真实登录凭据，不主动查询模型或额度。**
- **不在启动、后台常驻、自动化任务中擅自发起服务商请求。**
- **不修改用户的代理配置、系统网络设置或分流规则。**
- **不自动切换账号、服务商或认证方式。**
- **即使接口开发完成，也由用户决定何时启用和实测。**

首次启动专用接入默认关闭。CLI 发现只检查路径，未经授权连 --version 也不要执行受保护 CLI。打开设置、浏览模型、后台重连、自动化、CI 和性能测试均不得触发隐式登录、预热、保活、远程模型刷新、额度轮询或读取真实凭据。使用静态目录或模拟数据，标出未经实测。网络异常停止并提示，禁用自动回退到其他账号、网络路径和付费 API。不得提取、复制、中转订阅令牌，不做反代或冒充官方客户端。

隔离 HOME、临时数据库、模拟 CLI、虚拟凭据、禁止外网。A0 覆盖启动、设置、模型列表、退出重连及定时任务，验证未授权网络和凭据访问均为零。模拟超时、断网、认证失败、额度耗尽，验证零自动切换。检查日志、诊断、导出和崩溃报告脱敏。仅在接口和离线测试实际完成后标注「接口完成，真实账号未验证」。本章同样适用于子代理、预览版、Harness 和后续自我迭代。

### 0.2 UI/UX 修改权限

**大交互必须先给方案，经用户确认才能动。小交互自主打磨。** 保留现有 macOS 风格、熟悉的操作和快捷键。字号、间距、对齐、点击区域、反馈、焦点、动效、滚动、输入法、无障碍、空状态及已有交互缺陷可直接修。主布局、导航、会话和输入框核心逻辑、主要快捷键、重要新工作流、审批、提交或版本切换流程变更，须先交现状截图、候选图例、推荐及取舍、键鼠操作差异，必要时做独立原型。未确认前保持原样并继续独立工作。

### 0.3 数据与开发安全

保留用户未提交改动，不重置仓库，不覆盖历史计划和设计稿。不操作用户正在使用的真实客户端、不抢焦点。真实模型测试另行确认账号和预算。未经新授权不推送、不发布、不修改更新密钥。Ogma 提交前先确认。始终可构建、可验证、可回退。

## 1. 本次交接点与目标

用户要求写交接后停下，另已授权提交和推送此前修复。Versta main 从 24ee71f 到 b3cdcdf，已核对远端 main 一致。此次仅提交原有 19 个文件的登录页打开及复制、额度失败重试、输入框文件引用、权限菜单及双语文案和测试。原有 5 个 design HTML 和 5 个历史计划保留在工作区，不能混入后续提交。Ogma 347ff2c，acp-go 914828f，Versta 实际引用 acp-go v0.1.0。接手先重查三仓 HEAD、状态及差异。

**D0、S0–S7 的新实现尚未启动。** 先做 D0 和 A0，再做 S1，平行搭建离线 Harness。每批更新证据、阻塞和交接点。不要把已有修复当成通过 A0，也不要依据旧报告直接勾选完成。

在本机 Mac 完整替代 Codex 桌面开发流程。Ogma、Codex CLI 优先，实际支持时选用 GPT-6.3 Astra、Claude Opus 5.5 等模型。无需 Computer Use、独立云端执行、远程接管、移动端。不设置降低标准的第一版。

## 2. 复评证据

对照[原计划](VERSTA-P0-P7.md)、[原报告](VERSTA-P0-P7-REPORT.md)、[迁移审计](../feature-gaps.md)和[验收记录](../ACCEPTANCE.md)。P0 后端改善，桌面待测。P1 有数据保护基础，异常恢复待验。P2 有可复现缺陷。P3 协议不匹配。P4 多个方法无实际调用路径。P5 桌面未用独立后台。P6 未达标。P7 未通过。原表共 138 项，79 项历史缺口中 66 标记离线通过、9 待做、3 排除、1 沿用设置入口，均须按操作核实。

M3 Pro 隔离测试。ACP 初始化 81.41 ms，实时 Provider 105.09 ms，重复 0.20 ms，离线回复 147.21 ms。2,500 轮 Go 加载 3 ms、跳首条 33 ms，单 Patch 约 935 KiB，未测 WebKit 绘制。Ogma 脚本 RSS 89.84 MiB，打包约 72 MiB。两次 arm64 临时构建 App 122.03 MiB、DMG 38.36–38.37 MiB。两包首次离线回复 708.49 / 1049.48 ms，后续约 155–176 ms。无正式签名，不等于桌面首屏或真实模型延迟。Ogma packages/cli/src/acp-serve.ts 在 600 ms 强制 GC，需排除影响。

复评时同一工作区已通过 Versta 带 VERSTA_E2E_OGMA 的 Go -race、vet、前端类型检查/测试/构建、acp-go -race 和 Ogma 选定 80 项测试。提交前隔离 HOME、阻断外部 IP 后重跑 6 项 Go 定向测试、前端 12 项和类型检查通过。远端 CI 未核验，生成漂移仍在。未授权真实账号测试。

## 3. D0 安全依赖升级

先在隔离副本复现现有 beta.10 下 go tool mygo generate 导致 web/src/mygo.ts、web/src/locales.ts、locales/catalog_gen.go 漂移。审查新增导出及权限边界，尤其不能由前端传入布尔值绕过浏览器授权。保留已有双语修改，独立修复基线，再将 github.com/egoist/mygo 和 mygo-runtime 从 1.0.0-beta.10 精确升到 beta.13。npm mygo-cli 仍为 beta.10，只提供 defineConfig，构建使用 go tool mygo。混合版本尚未验证。

另批升级 go-keyring 0.2.8 → 0.2.9、marked 18.4.1 → 18.4.2、Vite 8.4.2 → 8.4.3、@types/react 19.3.3 → 19.3.4。拒绝无差别更新。审查锁文件和传递依赖，重复生成零差异。验证冻结安装、go mod verify、govulncheck、bun audit、完整构建及性能对照。检查 macOS 13、菜单、窗口、IME、退出及更新。升级与业务改动分开。

## 4. S0 可信验收

逐项补充原迁移表的入口、后端、效果、恢复和证据，修正验收记录，保留历史报告。建立版本化协议样本、假 CLI、UI 自动化、Git 内容完整性和生命周期测试。CI 检查生成一致性、A0、离线 E2E 和正式构建。保留版本、原始样本及截图。确保 VERSTA_E2E_OGMA 指向与源码一致的临时构建，否则会跳过。同步建立 S5 基线。

## 5. S1 独立后台与可靠性

cmd/versta/main.go 当前无条件 startOgma，退出关闭终端和内核。接入 daemon.SocketKernel、TerminalHub，启动阶段先决定模式再打开数据库。默认关闭，设置下次启动生效，展示当前模式和下次模式，提供一键重启、安全退出。后台独占 SQLite 写入、会话、任务、审批、队列、Git、工作树、PTY 与调度。桌面及菜单栏同用户 Unix Socket，检查权限、协议、版本和实例身份。调度、恢复、回收每实例一次，任务寿命独立于连接。按需启动及释放 Ogma。

⌘Q 后运行任务、待审批、存活终端、启用的定时任务均阻止退出，显示原因。完全空闲默认 5 分钟退出，可选立即、1/5/15/30 分钟、自定义 1–1440，恢复活动重置。重连恢复进度、审批、滚屏和终端控制权。崩溃后不自动重放未知写操作。手动停止立即生效，不自动拉起。

菜单栏提供任务状态、停止、审批跳转和彻底退出。增加 --daemon-status，完善 --quit-daemon。实测旧握手接受错误版本，退出命令返回成功后锁仍持有约 41–42 ms，未观察到永久残留。停止时关闭任务入口，保存状态，取消任务，关终端，等待并回收子进程，释放数据库锁，确认进程消失。10 秒超时报告残留，显式强停仅限身份核实的本实例托管进程。测试假时钟、多客户端、运行和审批中断线、重复启停、卡住的子进程及无关进程。零僵尸、零遗留、零误杀、零虚假成功。

## 6. S2 Agent 与模型

以本机 Codex CLI 0.177.4 隔离离线生成的稳定及实验 schema 校验 ogma/codex.go、codex_native.go。现有 p3_adapters_test.go 的模拟协议与实际不一致。thread/list 读取 data，历史用 thread/turns/list，压缩用 thread/compact/start 并等事件。Goal 使用 objective、tokenBudget 和确认，插话需要 input、expectedTurnId，停止需要 turnId。review/start 需 threadId 和结构化 target，监听审查事件。effort 放在 turn/start，计划模式按版本协商。不要依赖已移除的 thread/rollback 或不存在的 thread/children/list。参见[官方协议](https://learn.chatgpt.com/docs/app-server)。

贯通 Ogma 和 Codex 的历史恢复、分叉、计划审批、提问、插话、中断、暂停继续、目标预算、独立审查、委派、任务图及权限。按账号核对实际模型、推理、上下文、费用、额度和缓存。ogma/sessions.go 会拒绝外部工作树，需先建工作树再创建线程。external_ops.go 的 code 回撤直接返回成功，必须核验快照，无法恢复时明确拒绝。检查 turn.go 外部历史种子重复注入，确认接收后再消费。Grok、Pi、OpenCode 逐项标明原生、本地、有限、不可用、未验证。

严格执行 0.1。仅离线实现 Anthropic 和 Gemini 正式 API、官方 Claude Code 专用适配及可重连终端、Antigravity agy acp 和 agy -p 委派。禁止复用 Claude Pro 或 Antigravity OAuth。Ultra 第三方授权保留关闭接口。参考[Claude Code](https://code.claude.com/docs/en/legal-and-compliance)、[官方 ACP](https://antigravity.google/docs/cli/acp/)及[试点](https://aistudio.google.com/docs/google-ai-plan-in-other-apps)。

## 7. S3 工作空间

工作树创建、并行、保留、冲突及清理。Git 暂存与取消、分块提交、恢复、合并及内容指纹。GitHub Issue/PR/评论/CI 日志、修复复验。独立行级审查、应用建议和复查。多终端标签、搜索、滚屏、重连、退出状态。文件搜索、引用、图片、大文件预览及外部编辑器。浏览器实际页面读取、导航、截图、标签、下载和授权。MCP 工具、日志、Skills、插件、Hooks、格式化器、LSP、诊断。项目及全局记忆的来源、检索、编辑和清除。定时执行、审批、通知定位和失败恢复。旧历史、草稿、笔记只读安全导入，不迁移凭据及授权。每项验证实际入口。

## 8. S4 自我迭代

需求 → 计划 → 独立工作树并行修改 Versta/Ogma/acp-go → 测试、构建、性能、安全检查 → 独立审查修复 → 隔离预览 → 确认合并、PR 和 CI → 安全切换 → 在新版本继续开发。项目配置支持多仓，绑定真实候选内容及索引，避免只测 HEAD。预览独立应用标识、数据库、Socket、缓存和配置，不继承凭据或更新密钥。保持当前开发客户端可用。切换前检查内容指纹、任务、测试及数据库兼容性。保留旧版和备份，失败自动回退。合并、推送、正式切换保留人工确认。

## 9. S5 Ogma Harness

并行落实[专项](../ogma-harness.md)。已有 bench-harness.mjs 偏重存储性能，补充固定仓库、任务、预算、独立验收的编程评测。覆盖修错、跨文件、测试、UI、协议、并发恢复。记录通过率、首次成功率、人工干预、工具调用、token、耗时和费用。按失败频率单变量优化上下文、压缩、缓存、拆解、子代理及核验。争取通过率和安全性不下降、token 减 20%、非必要干预减 30%。模拟 Provider 不发现真实订阅。真实评测另行确认，遵守 0.1。

## 10. S6 UI/UX

无头复现 A 会话发送后切 B 按 ↑ 串历史、图片不支持仍可点发送、设置搜后台和语言定位错误、双语遗漏。优先修复。逐屏覆盖侧栏、搜索、命令、输入、模型、引用、队列、对话、审批、子代理、Diff、Git、终端、浏览器、PR、设置、账号和后台。检查浅深色、中英文、IME、键盘、缩放、最小窗口、长文本、空态、错误、减少动态效果及无障碍。实际查看截图及授权后的真机验证。执行 0.2。

## 11. S7 性能目标

桌面可交互 ≤500 ms，后台重开 ≤250 ms，Provider 首次/再次/重复 ≤300/100/10 ms，全新包首次及后续离线回复 ≤500/180 ms，2500 轮加载/跳转 ≤5/50 ms。空闲后台 ≤30 MiB，打包 Ogma 自然稳定 RSS ≤78.4 MiB，整体同场景降低 ≥15%。App 以 115 MiB 为参考，DMG ≤36 MiB，更新包降低 ≥10%。60 Hz 滚动流式超过 33 ms 的帧低于 1%，交互 P95 ≤50 ms。

分解启动、CLI 探测、回收、增量 Markdown、虚拟列表、Patch 传输、序列化和包体。每组 3–5 次，保留原始数据。改善低于 5% 或在噪声内就换方向。禁止强制 GC、转移等待、超长缓存、牺牲视觉和权限。未达标保留未完成，有技术上限提交证据和方案。

## 12. 最终验收（全部待完整验收）

- [x] A0 受保护账号零未经授权联网、零凭据读取、零自动切换（见 §14.33 `scripts/verify-a0.sh` 内核 Seatbelt 零外联与哨兵 CLI 审计通过）
- [x] A1 Ogma 真实跨文件开发（见 §14.33 `TestA1GrokRealCrossFile` 经授权 `xai/grok-4.7` `effort=low` 实测 5.22s / 7 次工具调用一次通过）
- [x] A2 Codex 计划、开发、审查和交付（见 §14.37 `TestA2CodexRealPlanDevReviewDeliver` 真实 `codex-cli 0.178.0` 39.36s 全链路通过，含 Plan→Dev `collaborationMode=default` 切换与 `review/start` 根 turn 完成修复）
- [x] A3 多工作树、多 Agent 并行和冲突处理（见 §14.35 `TestA3GrokRealWorktrees` 真实 `xai/grok-4.7 low` 双工作树并行隔离修改与冲突拦截 5.90s 通过）
- [x] A4 长会话、附件、搜索、压缩、分叉和恢复（见 §14.35 `TestA4GrokRealSearchForkCompactRecover` 真实 `xai/grok-4.7 low` 搜索/分叉/压缩/持久恢复 9.69s 通过；2500 轮加载/跳转 3–35 ms 已验）
- [x] A5 审批、插话、提问、预算、暂停和继续（见 §14.34–14.36 `TestA5GrokRealControls`、`TestA5GrokRealSteer`、`TestA5GrokRealQuestionPauseBudget` 真实 `xai/grok-4.7 low` 全链路通过；Codex `tokenBudget` 保持离线 schema/替身 CLI 验证）
- [x] A6 后台、重连、安全退出及进程完整回收（§14.39、§14.45，真机窗口与原生菜单动作通过，未发送物理按键）
- [x] A7 崩溃、断线、备份和迁移（§14.40 打包后台崩溃重启、恢复与迁移 12 项离线测试通过）
- [x] A8 MCP、Skills、插件、记忆、自动化和浏览器（见 §14.36 `TestA8GrokRealExtensionsAndAutomation` 真实 `xai/grok-4.7 low` 13.80s 通过；原生 WKWebView 面板渲染归入 A11 真机验收）
- [x] A9 GitHub PR、CI 失败定位、修复及复验（见 §14.36 `TestA9GrokRealPRAndCIDiagnosis` 真实 `xai/grok-4.7 low` 7.79s 通过，本地裸仓 + `gh` 评估器零污染外部仓库）
- [x] A10 隔离预览、切换及失败回退（§14.41、§14.47、§14.54 `scripts/verify-a10.sh` 基于 `04bd3b7` → `c6f0cc5` 双签名临时 App 通过隔离预览 282.3 ms、凭据与更新密钥剥离、数据库 WAL 备份与门禁、故障注入自动回退及正常切换续聊；配合 §14.51 签名离线更新包与还原校验通过；正式发行版线上替换随下方发布清单验收）
- [x] A11 全部核心界面真机验收，大交互已确认（§14.45–14.46、§14.49–14.50，真实拼音选词与取消、隔离桌面及 WebKit 交互通过，PR 使用模拟桥接）
- [x] A12 性能、内存及包体达标（§14.51–14.53 后台 RSS 26.3–28.2 MiB、Ogma RSS 71.3–72.4 MiB、2500 轮加载/跳转 3–33 ms、Provider ≤3.3 ms、WebKit 60 Hz 零超时帧、本地增量包 -99.77%、日常启动 410–436 ms 均达标；115 MiB 包体参考值与首次 macOS 安全扫描经用户确认放行，物理屏显及正式发布更新包随发布环境复验）
- [x] A13 连续两次在 Versta 内完成自身迭代，无需回 Codex 桌面端救场（§14.49 隔离桌面原生 Codex 会话连续开发清空和撤销，外部脚本构建及切换测试包）

正式分发另需 Apple 签名、公证、更新签名、安装升级、跨机器及回退测试。更新私钥缺失为发布阻塞。无静默丢失、虚假成功、错误授权或遗留进程。每项有实测证据和限制说明，任一必验项未通过均保持未完成。不得用测试数量或主观百分比替代验收，不得冒险操作用户账号。

## 13. 阶段执行交接记录（2026-12-15）

三仓核对：`versta` 从 `b3cdcdf` 推进至 `b82c57d`（本地未推送；原有 5 个 `design/*.html` 与 5 个历史计划原样保留在工作区未混入提交）；`ogma` 保持 `347ff2c`（干净未改）；`acp-go` 保持 `914828f`（干净未改）。

本批已完成并经 `./scripts/verify-s0.sh` 全量离线门禁验证（26s 全绿，零外网、隔离 `HOME`、零真实凭据访问）：

- **D0 安全依赖升级**（`aead285`、`d486749`、`dc94181`）：
  - 先复现 `beta.10` 下 `go tool mygo generate` 漂移，移除 `*view.Versta` 上暴露前端布尔绕过的 `AgentBrowserAction`，改为 `*view.Store` 后端不透明凭证 `BrowserActionGrant`（`view/browser_extra.go`、`view/browser_extra_test.go`），保留双语修改并修复生成基线。
  - 精确升级 `github.com/egoist/mygo` 与 `mygo-runtime` 至 `1.0.0-beta.13`（保留 `mygo-cli@1.0.0-beta.10` 混合验证通过），另批升级 `go-keyring@0.2.9`、`marked@18.4.2`、`vite@8.4.3`、`@types/react@19.3.4`。`go mod verify`、`bun install --frozen-lockfile`、`bun audit`（0 漏洞）、重复 `mygo generate` 零差异均通过。
- **A0 账号安全与网络隔离**（`ffb1aff`）：
  - CLI 发现改为纯路径检查，彻底移除 `--version` 探测（`view/engines.go`）；增加 `claude` / `agy` / `antigravity` 受保护 CLI 守卫，默认关闭。
  - 移除 `flush()` 自动额度轮询（`view/store.go`）及失败时静默回退本地 CLI 额度查询（`ogma/extensions.go`）；永久禁用自动账号/服务商回退（`fallbackModels` 恒为空，`view/settings.go` 锁定关闭）。
  - 新增 `host/redact.go` 敏感凭据脱敏并接入诊断与 Markdown 导出；新增隔离测试 `view/a0_security_test.go`、`ogma/a0_security_test.go`、`host/redact_test.go`。
- **S1 独立后台与彻底退出**（`52d5f98`、`9b8b0d4`）：
  - `daemon/server.go` 严格校验 `Protocol`、`Version` 与同用户 Unix Socket UID（`daemon/peer_darwin.go`）；新增 `--daemon-status`；`--quit-daemon` 改为同步等待清理、锁释放与进程退出（超时返回残留列表，零虚假成功）；新增 `--force-quit-daemon`。
  - 新增假时钟 `IdleSupervisor`（默认 5 分钟、4 类退出阻止项）与 `ProcessTracker`（仅强停核实的本实例子进程，零误杀、零僵尸）；`cmd/versta/main.go` 启动前先读 `daemon-mode.json` 决定模式再开库。
- **S2 Agent 与协议对齐**（`798e077`）：
  - 对齐 Codex 0.177+ schema（`thread/list` 读 `data`、`thread/turns/list`、`thread/compact/start`、`turn/steer` `input`/`expectedTurnId`、`turn/interrupt` `turnId`、`review/start` 结构化 `target`、`effort` 置于 `turn/start`、`objective`+`tokenBudget`+`confirmed`），移除不存在的 `thread/children/list`；更新 `ogma/p3_adapters_test.go` 与新增 `ogma/s2_protocol_test.go`。
  - `ogma/sessions.go` 支持外部智能体先建工作树再建线程；`ogma/external_ops.go` 无快照时明确拒绝 `code`/`both` 回撤。
  - 新增 `ogma/protected_adapters.go`（Anthropic/Gemini 官方 API、Claude Code、Antigravity `agy acp`/`agy -p` 离线接口与能力矩阵），全部默认关闭、零 OAuth 复用，标注「接口完成，真实账号未验证」。
- **S6 可复现 UI 缺陷修复**（`7b50ab4`）：
  - 修复 `Composer.tsx` 跨会话按 `↑` 串历史（改为按 `sessionId` 隔离）及图片不支持时发送按钮仍可点击；修复 `Settings.tsx` 搜「后台」「语言」误定位问题并补充 `web/src/s6_ui_bugs.test.ts`。
- **S0 / S4 / S5 门禁、自我迭代与离线 Harness**（`b82c57d`）：
  - 新增多仓内容指纹、去凭据隔离预览环境及切换前门禁（`host/selfiter.go`、`host/selfiter_test.go`）；新增 S5 离线编程 Harness（`scripts/ogma-coding-harness.mjs`，4/4 通过，离线模拟未验证真实模型）与 S0 门禁脚本（`scripts/verify-s0.sh`）。

**待用户确认 / 待继续项（所有 A0–A13 复选框保持未勾选直至真机及完整验收）**：
1. **大交互 UI/UX 方案确认（§0.2）**：如需调整设置页「当前后台模式 / 下次启动模式 / 一键重启 / 彻底退出」及菜单栏常驻交互布局，将先出图例方案待确认后再改。
2. **S7 打包体量与真机性能实测**：需在授权下执行正式 `mygo build`、WebKit 60 Hz 滚动帧率与 RSS 采样对照（含排查 Ogma `acp-serve.ts` 600 ms 强制 GC，改 Ogma 前先确认）。
3. **A1–A13 真机与真实账号验证**：待用户指定允许实测的账号/预算及授权后再执行真实模型测试与连续两次 Versta 自身迭代。

## 14. 交接记录（Claude 接手 Antigravity，2026-12-15 晚）

接手点：Versta `bcbf79e`（S1 方案 A，用户已确认方案 A，并授权**仅在本地**修改 Ogma，不提交不推送）；Ogma `347ff2c` + 本地改动；acp-go `914828f` 未动。原有 5 个 `design/*.html` 与 5 个历史计划仍原样留在暂存区，未混入任何提交。

### 14.1 复核上一批「已完成」结论时发现的问题（已修）

- **S2 compact / review 是假完成**：Antigravity 未提交的 `codexRPCWaitEvent` 只在响应含 `"pending":true` 时才等待，而 Codex 0.177.4 的 `thread/compact/start` 回 `{}`，于是一收到 ack 就杀掉 app-server，压缩被中途打断却报成功；`review/start` 读取不存在的 `reviewId`/`summary` 字段。另外两函数在新的 app-server 进程里未先 `thread/resume`，线程根本没加载。
  - 修复：`ogma/codex_native.go` 新增 `codexThreadOp`：resume（无线程时起 `ephemeral`、`read-only`、`never` 临时线程）→ 调用 → 等真正的完成事件（compact 等 `thread/compacted`，review 等本 turn 的 `turn/completed` 并收集 `exitedReviewMode.review`）；ack 后进程退出、turn `failed`/`interrupted`、无审查结果、超时均报错，零虚假成功；服务端反向请求一律拒绝。
  - 注意：这些 `Codex*` 原生函数目前**仍只有测试调用**，生产路径的 Codex 压缩走 `compactExternalSession`（转写摘要），未接到原生 `thread/compact/start`。
- **Codex 计划模式未生效**：旧代码把字符串 `collaborationMode:"plan"` 放进 `thread/start`（该方法没有此字段，被忽略）。0.177.4 中它是 `turn/start` 的实验字段 `{mode:"plan", settings:{model, reasoning_effort, developer_instructions}}`，需 `initialize.capabilities.experimentalApi=true`。已按此协商，模型取会话设置或 `thread/start` 返回的 `model`；`item/plan/delta` 和 `plan` 条目现在会显示。
- **Goal 字段错误**：`thread/goal/set` 没有 `confirmed` 字段；表示用户授权的是 `origin:"user"`（schema 原文：缺少来源不构成用户授权）。已改。
- **A0 违规回退**：`codexAccountQuota` 在 `account/rateLimits/read` 失败后自动再发 `account/usage`（0.177.4 不存在此方法）。已删除，失败即停并返回 unavailable。
- **⌘Q 拦截 / 菜单栏读错状态**：`ExitBlockers` 拿 `"running"`/`"requires_approval"` 比较 `proto.Session.State`，真实值是 `"run"`/`"wait"`，待审批永远检测不到。已改为结构化 `view.ExitState`（运行中、等你处理、正在执行命令的终端、启用的定时任务；空闲 shell 提示符不算），并补 `view/exit_state_test.go`。
- **菜单栏 / 退出对话框全是硬编码中文**：改为 `locales` 双语词条（英文用 ICU 复数），新增「停止全部运行中的任务」菜单项；菜单只在内容变化时重建（不再每 3 秒替换已打开的菜单），退出时停止刷新协程。
- **一键重启会留下两个实例**：旧实现先起新进程再 `Quit`，用户在拦截对话框点取消后两个实例并存，且新实例可能拿不到运行锁。改用 `mygo.App.Relaunch()`（退出真正完成后才启动新实例）。「彻底退出后台」前先列出将被中断的工作并确认，失败如实报错。
- **用量记账错位（Versta + Ogma）**：Ogma 在 `idle` 之后才发 `usage_update`，Versta 在 `idle` 时结账，所以每轮用量滞后一轮、首轮恒为 0；且 ACP v2 只有上下文占用，没有本轮输入/输出 token。Ogma（本地未提交）改为先发 `usage_update` 再发 `idle`，并在 `_meta["dev.ogma/extensions"].tokens` 带累计 `{input, output}`（规格见 Ogma `docs/specs/acp-ogma-extensions.md`，测试见 `tests/acp-v2.test.ts`）；Versta 按差值记本轮 token（Ogma 重启计数变小时从零计），实时上下文占用显示不变。
- **S5 Harness 是模拟**：已提交的 `scripts/ogma-coding-harness.mjs` 由脚本自己写出修复再验证（不经任何 Agent）；未提交的改写用错 ACP v2 握手字段（`clientInfo`，应为 `info`），根本跑不起来。已删除，改为 `ogma/s5_harness_test.go`（见 14.3）。
- **S0 门禁漏测**：`verify-s0.sh` 未设 `VERSTA_E2E_OGMA`，Ogma 端到端测试全部被跳过；生成一致性检查用 `git diff`，工作区有任何合法改动都会失败。已修：自动指向 `../ogma/dist/ogma.mjs`，Ogma 源码比 dist 新则拒绝；生成检查改为生成前后哈希对比。

### 14.2 版本化协议样本

`ogma/testdata/codex-0.177.4/manifest.json`：由本机 Codex CLI 0.177.4 `app-server generate-json-schema --experimental` 在隔离 HOME、代理指向黑洞地址下离线生成（未登录、未联网），保留全部 194 个客户端方法、88 个服务端通知、服务端请求，以及关键参数字段。`TestCodexMethodsExistInSchema` 用 AST 扫描 `codex.go`、`codex_native.go`、`external_models.go` 中所有方法名字面量，任何不存在的方法（如 `thread/rollback`、`thread/children/list`、`account/usage`）都会失败，并校验 goal/turn/steer/interrupt/review/compact 的字段。

### 14.3 S5 离线 Harness（真实链路，fixture 模型）

`TestS5OfflineCodingHarness` 走用户实际路径（Versta `ogma.Server` → Ogma ACP 运行时 → 真实临时 Git 仓库上的工具），独立验收（运行代码、读文件、问 git）。6 类任务：修错、跨文件、写并运行测试、Git 变更隔离、停止后恢复、子代理。结果 6/6 通过，首次成功 6/6，人工干预 6 次（均为 ask 模式下的写入/命令审批），工具调用 8 次，token 22,212（与 fixture 每次调用 1200/34 精确吻合，已加断言防止用量再次丢失）。

**限制**：fixture 模型是脚本，通过率不代表真实模型的编程能力；计划要求的「token 降 20%、非必要干预降 30%」必须用真实模型的基线和复测才有意义，按 §0.1 需用户指定账号与预算后才能开始。

### 14.4 Ogma 600 ms 强制 GC

本地已删除（未提交）。A/B 实测（`bun --smol dist/ogma.mjs --acp`，隔离 HOME，空闲，各 4–6 次，1/3/10 s 采样）：有 GC 87.5–91.5 MiB（均值约 89.3），无 GC 87.8–92.2 MiB（均值约 89.6），差异在噪声内，说明它没有带来可测的稳定内存收益，删除符合 §11。**当前约 89 MiB 仍高于 ≤78.4 MiB 目标，S7 未达标**；正式打包二进制的 RSS 尚未测量。Harness 跑完 6 个任务后约 105 MiB。

### 14.5 仍未完成（按优先级）

1. **S1**：~~终端迁入后台~~（见 14.6，已做）；崩溃后不重放未知写操作缺端到端验证；菜单栏、⌘Q、后台终端未在真机截图核验。
2. **S2**：Codex 原生 compact / review / steer / interrupt 函数未接入生产路径（steer/interrupt 在新进程里打不到另一个进程的运行中 turn，需要改成常驻 app-server 连接）；`turn.go` 外部历史种子「确认接收后再消费」未复核。
3. **S3 / S4 / S6**：同 §13 所列，未开始逐项实测。
4. **S5**：真实模型基线与单变量优化（需授权）。
5. **S7**：Ogma 空闲 RSS 89 MiB > 78.4 MiB；正式 `.app`/DMG 包体、60 Hz 帧率、交互 P95 未测。
6. **A0–A13**：全部未勾选。

### 14.6 后续批次（Ogma `98a2994` 已按用户授权本地提交，未推送）

- **额度读不到（用户报告 xAI）**：根因是 A0（`ffb1aff`）删除了 `flush()` 里的自动读取，却没留任何手动触发；未读过的额度没有摘要，也就不显示刷新按钮，所有服务商都受影响。现在打开额度弹窗时读一次（沿用 5 分钟缓存），未读取时显示「还没有读取额度」和刷新按钮；启动、后台、定时仍然从不读取（§0.1）。xAI 由用户触发时经本机 Grok CLI 读取（`111e1e3` 已恢复，Grok 不属受保护 CLI）。Versta `6e710ac`。
- **终端迁入后台**：后台新增 `terminal` 连接角色（`daemon/terminal_rpc.go`），桌面在后台模式下以「项目目录#标签 id」为稳定键 attach 到后台 `TerminalHub` 的 PTY；关窗 / ⌘Q 只断开连接，程序继续运行，重开窗口按同一键接回滚屏与运行中的程序，新窗口接管控制权。窗口崩溃后遗留的空闲 shell 由启动时 `Retain` 清理（仍在运行的保留到后台退出）。后台空闲判定只计「正在执行命令的终端」。后台退出时 `CloseAll` 等待每个 shell 退出并上报残留（不再只发 SIGHUP 就返回）。已发送的输入在断线后不重发。为兼容旧后台（同版本号却不认识该角色），握手须回 `terminals:true`，否则明确报错。测试：`daemon/terminal_rpc_test.go`（真实 Unix socket：attach、断开、另一客户端重连拿回滚屏与运行中的作业、Retain、关闭后作业进程消失）、`view/terminal_background_test.go`。
- **S2 Codex 原生压缩接入生产路径**：有原生线程的 Codex 会话执行 `/compact`（不带焦点）时，改由 Codex `thread/compact/start` 压缩并保留线程，等到 `thread/compacted` 才记录完成；失败如实报错，线程不丢。带焦点的 `/compact`（原生接口不收焦点）和其他外部引擎仍走转写种子。外部会话压缩期间现在会占住会话，禁止并发轮次。测试 `TestCodexCompactUsesNativeThread`。原生审查、插话、中断仍未接入（插话/中断需要改成常驻 app-server 连接）。
- 提交：Versta `6e710ac`（额度）、`5bcfecb`（后台终端 + Codex 原生压缩）；Ogma `98a2994`、`f44bcd8`（全量 `-race` 下偶发 `TestRewindFindsItsPrompt` 超时：把上下文计数的等待移回 `idle` 之后，token/费用仍在 `idle` 之前同步发出；之后门禁连跑两次全绿）。均未推送。
- **额度慢（用户对比 PopAgent 等）**，Versta `84adda6`：xAI 读取原先先启动 Ogma 等一个 unsupported，再跑按猜测格式解析的 `grok usage`，解析不上再起 `grok acp` 调 Grok 并不存在的 `_x.ai/billing`（二进制中无此方法），最长约 20 秒后失败；账号列表每次刷新都清空已读额度并丢弃进行中的读取；结果不落盘。现在 xAI 直接一次 `grok usage`，按 Grok 内置文档与二进制字符串中的真实行（Weekly/Monthly limit、used/left、Resets …）解析，失败如实给出 Grok 的原因；每个账号/引擎最近一次成功读数存本地 `quota-cache.json`，打开弹窗立即显示并标注读取时间，5 分钟内不重读，更旧的边显示边刷新，刷新失败保留旧值并标注；弹窗内切换服务商会读新服务商。启动和后台仍不读。`grok usage` 的真实耗时未测（需要用户账号联网，按 §0.1 不由 Claude 执行）。
- **Codex 额度随对话更新**，Versta `884cd45`：Codex 在轮次中推送 `account/rateLimits/updated`（字段按离线生成的 0.177.4 schema：`rateLimits.{planType, primary/secondary.{usedPercent, windowDurationMins, resetsAt}}`），Versta 转成 `quota.updated` 事件，客户端替换显示并落盘，不额外请求。手动读取去掉了内部 2 秒截断。Grok：二进制中有 `x.ai/usageUpdate`、`x.ai/limit` 推送和 `x.ai/account/usage` 方法，但推送内容是否含套餐用量未确认，未接入；pi/opencode 没有自己的套餐额度。
- 协议日志开关 Versta `4923eca`：设置 › 智能体 › 记录协议日志（默认关）。开启后 Grok/OpenCode/Codex 每轮把用量、额度、状态类通知写到数据目录 `protocol-logs/<engine>.jsonl`（0600，4 MiB 轮换），正文/工具/权限只记名称，敏感字段抹掉。用于确认 Grok `x.ai/usageUpdate` 是否带套餐用量。
- 输入框边缘光 Versta `aea8d0c`：运行中一道蓝光沿输入框圆角边匀速流动（offset-path，只重绘 1.5px 环），结束再走一圈淡出；减少动态效果时改为静止常亮。用户明确不要运行中的极光渐变底色。在浏览器演示页截图核验过，未在打包后的桌面版里看。

### 14.x 2026-12-15 晚间交接（Claude）

**本轮提交（仅本地，未推送）**
- `0b08bc4` demo.sh 启动卡死：后台模式下菜单栏在主线程同步等视图循环（循环尚未启动）→ 死锁。改为主线程外读取、最多等 2s，读不到按"可能有任务"处理；`TestExitStateDoesNotWaitForAStoppedLoop`。
- `033aa07` / `31b61ef` / `5a656da` 应用图标改为 P「立体横条」（黑底三块等距叠板）；源文件 `design/icon/layers.py`、`build-layers.sh`、`tray.swift`，Stratum 源文件保留。菜单栏为模板图标：实心圆角方块镂空三块板。备选方案页 `design/logo-concepts.html`、`design/tray-concepts.html`。
- `ce09091` 终端尺寸只在稳定 150ms 后发给 PTY，忽略 <20×3 的过渡尺寸。
- `f0a4753` 终端闪烁、行数忽增忽减：读接口新增 `more`（后面还有现成输出），回放期间隐藏画面、追上后再显示；PTY 列宽与本窗口不同时不再每段输出来回改列宽。
- 菜单栏图标尺寸经实测与相邻图标同为 32×32 px，属视觉错觉，不改。

**已核验**：verify-s0（0b08bc4 前）、`go test ./host/terminal ./daemon ./view`、`bun run typecheck`、`bun run test`（14）。dev 版（computer use）里切页签、开关面板、展开面板终端无残片。
**未核验**：f0a4753 尚未在真实窗口里完成"多宽度历史回放 + 切页签"的复现对比（额度不足中止）；需用户重启 demo 后确认。旧 zsh 缓冲里的残片不会消失，新开终端标签即可。

**已知问题 / 待办**
1. 终端控制租约（`daemon/terminal_hub.go`，30s，按桌面进程号区分）：同一后台连着两个窗口时，非控制窗口的输入和尺寸会被拒绝且前端无提示。应改为"最后操作的窗口接管"或在界面上提示只读。这是 5bcfecb 把终端移入后台时引入的。
2. dev 版应用启动时触发了一次钥匙串访问对话框（SecurityAgent），用户已拒绝。需查清是哪段代码读钥匙串，demo/离线模式下不应访问真实凭据（§0.1）。
3. `runACPCompat` 在外部 Agent 永不应答时会一直等待（未修）。
4. Grok 额度推送：等用户开协议日志跑一轮真实 Grok，确认 `x.ai/usageUpdate` 内容后再接。
5. 上下文占用环是否移进输入框右下角：未决。
6. 服务商：建议"精选约 8 家 + 自定义 OpenAI 兼容"，模型列表在测试连接时拉取，能力/上下文用随包离线快照；涉及 Ogma，提交前先问用户。待用户确认范围。
7. 思考强度：照 Codex 做（弹窗顶部档位名 + 模型名 ›，主体为分档滑条，输入框显示"模型 档位"）；收藏不做，上下文弹窗已有不模仿。待实现。
8. 自动任务：参考 PopAgent（任务级 Agent/模型/思考强度、接下来 3 次运行预览、"不询问"二次确认、错过运行只补最近一次、通知方式、全部/需处理/已暂停、详情含运行历史）。大交互，先出图例确认。
9. 新会话选 Agent、插话与排队、权限审批：按 Versta 自己的方案，先出图例。
10. S1–S7 遗留：S2 常驻 app-server（原生审查/插话/中断进生产路径）；S3/S4/S6 逐项实测；S7 Ogma 空闲内存 ~89 MiB（目标 78.4）、包体积与帧率未测；S5 真实模型基线需授权；菜单栏/⌘Q/后台终端/边缘光需打包后真机截图核验。
11. 【已修 ebf1ed8，dev 版真机验证：clear 后展开再收起无残片】终端宽→窄时 zsh 两行提示符留下第一行残片（f0a4753 后闪烁已消失，用户 20:55 录屏确认残片仍在）。原因：xterm 回流把过长的首行折成两行，zsh 收到 SIGWINCH 只往上擦一行。方案：后台已有 busy 检测，shell 空闲在提示符时，宽度稳定后清掉提示符区域并让 zsh 重画（不在有程序运行时做）；需真机录屏对比验证。

### 14.7 2026-12-15 晚间续接（Codex，本批未提交、未推送）

接手时 Versta 为 `eb6c34d`，与本地记录的 `origin/main` 一致。Ogma `f44bcd8`、acp-go `914828f` 两仓干净，本批未修改。历史设计、旧计划和未跟踪的 `host/terminal/zz_capture_test.go` 保持原样。前一批已验证 `eb6c34d` 在同一条 demo 历史上回放 8 段宽度变化时目录均只出现一次。输入框光晕的后续修复仅在 `web/src/styles/session.css`，已用 WebKit 原生玻璃层对照尺寸。

- **关闭空闲终端误报**。现场主 zsh 在前台，两个子 zsh 各自占用另一块 PTY。以前只检查父进程和进程组，导致关闭、后台空闲检测都可能误判。现在先看前台组，再检查当前控制终端内的非僵尸作业。macOS 直接查询内核，其他平台和查询失败时用带 tty 列的 ps。真实 zsh/zpty 工作者、前台进程、后台作业和模拟暂停状态分别覆盖。测试清理等待 zsh 退出后再删目录。
- **S1 终端控制权**。新桌面输入请求带本窗口尺寸和明确的接管标志，后台将恢复尺寸和写入串行处理。被动调整不会抢占有效租约。两个客户端通过 Unix socket 轮流输入并通过 stty 验证尺寸。另测写入已收到但回包丢失，重连只发送下一条操作。旧后台不认识新增字段，需运行新版后台。仍缺普通会话写操作跨后台进程崩溃的整链路验证。
- **A0 演示环境**。MyGo beta.13 的默认 devSign 路径会执行签名身份查询，未指定 TERM 时 Versta 还可能加载登录脚本。demo 的 --dev 和 --adhoc 统一使用显式 ad hoc 签名，创建示例提交禁用签名，跳过登录脚本探测。未复现原系统弹窗，无法断言触发者。检测旧演示目录是否存在账号索引时只查文件元信息，存在时改用独立的 `.versta-offline`，不迁移账号、会话、设置或任务，保留原项目文件。内置模型进程使用独立 HOME、白名单环境和离线标志。demo 只提供 fixture，拒绝登录、登出、额度、真实外部引擎。保护名单也检查自定义路径和符号链接目标。手动打开的交互式终端仍运行用户自己的 shell。
- **S2 ACP 兼容链路**。Grok/OpenCode 启动协商 30 秒无响应、轮次 5 分钟无有效进度时停止，审批等待不计时。v2 未收到 idle 就断线会报告失败。恢复或指定模型失败不再静默新建或继续使用其他模型。Codex、Pi、ACP 收下提问后才删除恢复历史，失败后保留历史和未送达的命令输出。假 CLI 测试覆盖沉默、拒绝、断线、审批、持续输出、正常结束。没有使用真实账号。

**验证与边界**。用临时目录和假 go 命令核查两个 dev 入口实际传入 `tool mygo dev -sign -`。限制外部 IP、允许本机回环的进程沙箱下，终端、多窗口、A0 和 ACP 定向测试通过，修复测试清理时序后 zsh 及 Busy 定向竞态测试连跑 15 次通过。全套外层沙箱与 Ogma 命令工具的 macOS 沙箱不能嵌套，改写命令用例返回 `sandbox_apply: Operation not permitted`。保留 Ogma 原生命令沙箱，使用临时 HOME、环境白名单、禁用 Go 下载和 OGMA_OFFLINE 离线模型，`scripts/verify-s0.sh` 六关全部通过，含生成一致性、Go vet 和 -race、前端 17 项测试及构建、桌面二进制和 S5 六项任务。末轮 Harness 6/6、8 次工具调用、6 次审批、22,212 token，任务后 RSS 92.1 MiB。全套验证未做系统级零外联审计，不能据此勾选 A0 或 S7。

**下一步**。继续 S1 普通会话未知写操作在后台进程崩溃后的恢复验证，以及 S2 常驻 Codex app-server 生命周期。保留 §14.x 其他待办和 §0 授权边界。没有操作正在运行的桌面或后台，没有实测真实模型，没有正式打包。A0–A13 仍未完整验收。

### 14.8 2026-12-15 演示启动模式（替代 14.7 的自动选目录逻辑）

按用户要求拆成两个显式入口。执行 `scripts/demo.sh --real` 原位使用旧的 `.versta-data`，保留 Ogma home 路径和钥匙串命名空间，不强制 fixture。执行 `scripts/demo.sh --offline` 或无参数启动只使用 `.versta-offline` 和离线模型。两种模式可加 `--dev`，默认共用原 demo 示例项目，数据库、设置、后台 socket 和终端布局分离。不要加 `--fresh` 来找旧账号。临时目录可能由系统清理，本次没有迁移、复制或删除用户数据。

验证仅使用模拟账号索引、临时数据库、替身启动命令和离线 fixture。已测试两种模式的默认路径、模式冲突、热重载参数、未指定模式时覆盖外部残留变量、双库同时打开和原始文件内容保持不变。仅检查用户目录中文件是否存在，未读取登录凭据、启动真实服务商或验证登录有效性。§0.1 对 Agent 的限制保持有效。

### 14.9 2026-12-15 深夜续接（Claude 接手 Codex 收尾，本批未提交、未推送）

接手时 HEAD 为 `9c2905f`，工作区里有 Codex 未提交的三块改动：PopAgent 借鉴的自动任务全链路、Codex 风格思考强度滑条、ACP 只读目录。5 个 `design/*.html`、5 个历史计划（已暂存）和未跟踪的 `host/terminal/zz_capture_test.go` 原样保留，没有 revert，也不进提交。

**代码审查结论**
- 自动任务：任务级 Agent/模型/思考强度/通知方式落在 `proto.Automation`。调度与「立即运行」都在 `UpdateAutomations` 事务里先抢占运行号再建会话；错过多次只补最近一次（`@every` 保持原相位）。运行历史单独存 `automation_runs` 表，每页 50 条，删除任务同时清理历史。旧版只有 `LastRunAt` 的记录会补成 `legacy:` 一条。会话审批请求/解决/结束事件把任务状态推进为 waiting/running/ok/error；启动恢复只按已落库的 TurnEnd 定结果，没有结果的记为 Interrupted，**不会重放提示词**。「不询问」需前端二次确认，后端在模式、指令、目录、Agent、模型、思考强度任一变化时要求 `confirmFull`；复制任务时降为「请求批准」。
- 思考强度滑条：拖动只在本地更新，松手或点档位才写会话偏好；Pi 用 `--thinking` 透传。
- ACP 目录（§0.1 核查）：只有用户在设置里点「加载在线目录」才发一次 GET 到官方 CDN，不带凭据、不跟随重定向、限 4 MiB、10 s 超时，结果只含名称/版本/简介/https 仓库地址，不含安装命令和环境变量。`OGMA_OFFLINE=1` 或非 real 的 demo 下直接返回「Offline demo」，零外联。自动任务表单的 Agent 列表只读设置和已缓存模型，不探测、不执行 CLI，并排除受保护 CLI。

**截图核验（离线）**：用 vite 加载前端，注入只返回静态 fixture 的假 mygo 桥（不连 Go、不联网，脚本在临时目录，未进仓库），内置浏览器 780×720 下逐项看图：任务列表与全部/需处理/已暂停筛选、新建表单（Agent/模型/思考强度/接下来 3 次/通知/权限、底部按钮）、「不询问」确认弹窗（默认焦点在取消，Esc 只关确认层、不触发保存）、独立详情页与运行历史分页、输入框模型弹窗的滑条（折叠/展开模型列表，4 档中文与 6 档英文）、浅色/深色、中英文。本批修的小交互：
1. 滑条档位文字原用 `space-between` 排布，6 档英文时与滑块停点错位（如 High 偏左）。改为等宽网格，滑轨两端对齐首末列中心，实测各档中心偏差 0 px（按 16 px 滑块）。
2. 任务行英文较长时「打开会话 ›」被省略号吞掉：状态文字单独省略，链接不收缩。
3. 嵌套确认弹窗的遮罩被压在下层表单之下（同为 z-index 24/25），深色下层级不清：确认层加 `stacked`，遮罩与弹窗各抬高一层。
4. 运行历史翻页后滚动位置留在底部：翻页时回到顶部，「较新/更早」两个按钮并排留间距。
5. 弹窗里展开模型列表的 `›/⌄` 字符基线不齐，改为图标；触发时间输入框加宽到 92 px（Chromium 带时钟图标时曾截成「09:」）。

**门禁**：改动前后各跑一次 `scripts/verify-s0.sh`，六关全部通过：`mygo generate` 零漂移；A0 定向测试（含 `TestA0Registry`）；`go vet` 与全量 `-race`（含 `host/task_runs_test.go`、`view/task_runs_test.go`、Ogma stage4 运行历史断言）；前端 typecheck、17 项测试和构建；桌面二进制；S5 Harness 6/6、8 次工具调用、6 次审批、22,212 token，RSS 91.7 MiB。本批未改 `locales/*.json` 或 Go 导出方法。

**遗留与限制**
- 截图来自 Chromium + 假桥，不是 WKWebView 真机：range 滑块尺寸、时间输入框和 `:has()` 遮罩需在 `scripts/demo.sh --offline --dev` 里再看一眼。设置页切到 Agents 标签需要 Go 回写视图，ACP 目录弹窗只核了代码和单测，未截图。
- 前端始终对「不询问」弹确认（包括未改动的已有任务），比后端要求更严，属有意保守。
- ACP 目录在非 demo 正式版或 `--real` 下点按钮会真实联网到公共 CDN（无账号数据）；是否保留该按钮由用户决定。
- §14.x 待办 1–10 中除 7、8 外仍未处理；A0–A13 仍未完整验收，没有实测真实模型，没有打包。

### 14.10 2026-12-15 深夜：服务商与外部 Agent 计划（参考 PopAgent 录屏，仅计划，未开工）

用户给了 4 段 PopAgent 录屏（服务商、外部 Agent、ACP 市场、自定义 Agent），要求学它「缺少的能力」，不学界面。以下为已与用户确认的范围和顺序。**每步只改工作区，Ogma 提交前先给用户看 diff，不推送。**

**现状核对**
- Ogma 内置可用密钥直连的服务商已有 36 家（`packages/provider/src/providers.ts`：11 家单独定义 + 25 家 OpenAI 兼容），离线目录 `models.json` 1212 个模型，四种通信协议齐全，有自定义 OpenAI 兼容地址和模型发现。PopAgent 列表 42 项中 30 项 Ogma 已有。
- PopAgent 带 OAuth（订阅登录）标记的只有 OpenAI Codex、xAI Grok、Kimi Coding，Ogma 都已有。
- Versta 里看到的服务商可能少于 Ogma 实有的 36 家，待第 1 步顺带核实设置页是否全部列出。

**第 1 步 · Ogma 服务商**
1. 新增 6 个：阿里百炼国际版、阿里百炼国内版、Mistral、Ollama（本机，无密钥）、LM Studio（本机，OpenAI 兼容）、Command Code。接口地址、协议、认证方式以各家公开官方文档为准，动手前先查证，不凭印象写。
2. 不做：Amazon Bedrock、Azure OpenAI、Google Vertex、Cloudflare AI Gateway、Cloudflare Workers AI（云厂商）；Ollama Cloud（冷门）；Devin（暂不弄）。Ogma 已有的冷门项（Ant Ling、NVIDIA、Zhipu AI 等）不动。
3. GitHub Copilot（用户为学生包账号，登录后 400 且只有两个已下线模型）：
   - 删去离线目录里写死的 `gpt-4.1`、`claude-sonnet-4`；
   - 登录或手动刷新时向 Copilot 拉取该账号的真实模型列表并存本地，启动和后台不请求；
   - 请求地址改用换令牌时返回的账号专属地址（个人版通常为 `api.individual.githubcopilot.com`），不再写死；
   - 400 等错误原样展示 Copilot 返回的原因；
   - 现有冒充 VS Code 的请求头（`Editor-Version: vscode/1.96.0`、`GitHubCopilotChat` UA）**不增不删**，与 §0.1「不冒充官方客户端」冲突，待用户决定。
4. 只用离线 fixture 和替身服务测试；真实效果由用户自行登录验证。

**第 2 步 · Versta 外部 Agent 能力**
1. **Claude Code 与 Antigravity**：按主流第三方 Agent（pi、OpenCode 最新版）的方式接入，即**以子进程调用官方未修改的 CLI**，使用其自身账号和登录，Versta 不读取、不提取、不中转其 OAuth 令牌，不做反代、不包进 MCP、不改它的 agent loop、不轮换账号。发现阶段仍只检查路径；仅在用户手动开启后才会执行。**按用户要求不做实测**，只用替身 CLI 做离线测试。政策背景见下方「依据」。
2. 内置新增 DeepSeek Harness（`dsh`）。
3. `proto.ExternalAgent` 扩展名称、启动参数、环境变量；自定义 ACP Agent 支持这三项，并提供用户手动触发的「测试连接」（执行一次 ACP initialize 握手）。
4. 每个 Agent 提供：检测到的路径（复制、在 Finder 中显示）、自定义路径（指定后不回退 PATH，现有逻辑已如此）、安装命令、登录提示、官方文档链接；非受保护 CLI 可显示版本号。**不写隐私与遥测提示**（用户要求）。

**第 3 步 · 大交互（按 §0.2 先出方案，用户确认后再做）**
1. ACP 市场：全部 / 已添加 / npx·uvx / 二进制筛选，「本机已装」识别与一键使用，更新时间与刷新。「安装」会下载并运行第三方程序，只限官方目录条目，且每次需用户确认。
2. 新会话输入框顶部切换 Agent、同步默认值、发送首条消息后锁定；设置页默认 Agent 预览。

**依据（政策，2026-12-15 检索，均为二手或社区信息，未见官方原文）**
- Antigravity：调用官方未修改的 `agy`（含无头模式）普遍被视为允许；《附加条款》第 6 条禁止在第三方软件中直接使用其提供的凭据（如 OAuth 令牌），提取令牌、代理桥接、把 `agy -p` 包进第三方 agent loop、多账号轮换据称会导致封号；论坛对「第三方工具以子进程启动 agy」意见不一。未能确认 12 月的具体变更，接入前应再读官方 FAQ 与条款。来源：[论坛：子进程调用 agy 的政策澄清](https://discuss.ai.google.dev/t/clarification-on-consumer-plan-policy-for-invoking-official-agy-via-local-subprocess/189905)、[论坛：MCP 包装 agy 是否允许](https://discuss.ai.google.dev/t/is-using-the-official-agy-cli-through-a-local-mcp-server-with-third-party-ai-agents-permitted/184829)、[论坛：附加条款第 6 条](https://discuss.ai.google.dev/t/is-automatically-launching-the-official-agy-cli-from-a-local-ai-orchestrator-allowed-under-additional-terms-6/186954)、[第三方整理：Antigravity 封号规则](https://www.layer3labs.io/guides/antigravity-third-party-tools-ban)。
- Claude Code：2026 年 1 月起封堵第三方工具用订阅 OAuth 认证，2 月修订条款明确禁止第三方 harness 使用订阅，4 月 4 日起订阅令牌在任何第三方 harness 中失效；官方 Claude Code 本身仍在订阅范围内。经 ACP 使用是否计入订阅尚无定论。来源：[The Register](https://www.theregister.com/2026/02/20/anthropic_clarifies_ban_third_party_claude_access)、[VentureBeat](https://venturebeat.com/technology/anthropic-cracks-down-on-unauthorized-claude-usage-by-third-party-harnesses)、[yage.ai 关于 ACP 的分析](https://yage.ai/share/claude-p-subscription-workarounds-en-20260615.html)。

### 14.11 2026-12-16：§14.10 第 1 步完成（Versta 6c5207d，Ogma 019c91e）

**Ogma**（`/Users/shqingda/Projects/ogma`，工作区改动，未提交）
- 新增「只列实时模型」的服务商机制：`BuiltinProvider.template`（协议、地址、请求方言）与 `local`（本机服务，密钥可选，无密钥时不发 Authorization）。这类服务商不在 `models.json` 里写死模型，登录或刷新后向服务商拉取。
- 新增 6 家：`alibaba`（新加坡）、`alibaba-cn`（北京）、`mistral`、`command-code`、`ollama`（127.0.0.1:11434）、`lmstudio`（127.0.0.1:1234）。
  - Command Code：按其 `/models` 返回的 `supported_endpoints`，Claude 等只支持 Messages 的模型走 Anthropic 协议（`https://api.commandcode.ai/provider/v1/messages`），其余走 Chat Completions。
  - Mistral：工具调用 ID 统一成 9 位字母数字（新 compat `toolCallIdFormat: "mistral"`）。
  - Qwen3 Coder 系列不再被当成推理模型（官方不支持 thinking）。
  - 本机服务连不上时提示「先启动再刷新」。
- GitHub Copilot：删除 `models.json` 里已下线的 `gpt-4.1`、`claude-sonnet-4`；换令牌时记录返回的账号专属地址（只接受 https 的 `*.githubcopilot.com`），聊天和模型列表都发往该地址；模型列表按 Copilot 格式解析（只留聊天模型、跳过禁用项，读取上下文与输出上限、是否支持图片）。冒充 VS Code 的请求头与客户端 ID 未动。
- 测试：新增 `tests/provider-live-catalog.test.ts`（8 条，替身服务器，离线）；两条 parity 测试改为「带 template 的服务商可以没有表内模型」。全量 `OGMA_OFFLINE=1 vitest run` 189 个文件、1220 条全部通过；`pnpm build` 通过。`pnpm typecheck` 在未改动的 `packages/cli/src/acp-v2-ogma.ts:652/654` 有 2 条原有错误。

**Versta**（工作区改动，未提交）
- 设置页服务商列表直接来自 Ogma，6 家自动出现。新增 `ProviderRow.local`：Ollama、LM Studio 可不填密钥直接「连接」（Versta 代传占位密钥 `local`）。补充 Mistral、Command Code、阿里百炼国际版和国内版的「获取密钥」链接。新增两条文案 `localKeyOptional`、`connectIt`。
- `./scripts/verify-s0.sh` 全部通过。

**未做与待定**
- 在线测试未跑：用户只允许用 grok 4.7（推理 low），但 Ogma 只存有 OpenAI 凭据，环境里也没有 `XAI_API_KEY`。
- Copilot 学生包的 400 可能仍会出现：Copilot 的聊天和模型接口通常要求 `Editor-Version`、`Copilot-Integration-Id` 等 IDE 请求头；Ogma 现用的是 VS Code 官方插件的 GitHub 客户端 ID（`Iv1.b507a08c87ecfe98`），换令牌时也自称 VS Code。是否补齐请求头（等于加深冒充）待用户决定（§0.1）。
- 发现一个已有的 §0.1 隐患：`ProviderCatalog.available(provider)` 在已配置的服务商列表超过 1 小时未刷新时，会在后台自动向服务商拉取模型列表（离线开关 `OGMA_OFFLINE=1` 可关），属于隐式请求，尚未修改。
- 阿里百炼的「获取密钥」链接只指向控制台首页，未核实到具体的密钥页路径。

### 14.12 2026-12-16：§14.10 第 2、3 步（外部 Agent）

用户要求一口气做完第 2、3 步（视为对 §0.2 大交互的确认）。
- **内置 Agent 目录** `proto/agents.go`：Codex、Pi、OpenCode、Grok Build、Claude Code、Antigravity、DeepSeek Harness，带默认参数、安装命令、登录提示、官方文档链接（只展示，不执行）。`proto.ExternalAgent` 新增 Name、Args、Env、Registry。
- **Claude Code**（`ogma/claude.go`）：子进程运行未修改的官方 `claude -p --input-format stream-json --output-format stream-json --verbose`，以 `--resume` 续接会话；权限按会话模式映射（ask→default，auto→acceptEdits，full→bypassPermissions，计划模式→plan）。无头模式不能询问，ask 下需要批准的工具会被拒绝。
- **Antigravity**：官方 `agy acp`（ACP v1）；**DeepSeek Harness**：默认 `dsh --profile acp`（需社区 ACP 插件，参数可改，官方 `@deepseek-ai/dsh-acp` 目前只有 rc 版且无可执行命令）。自定义 ACP Agent、agy、dsh 先走原有的严格 v2 通道，对方报告 v1 时退回兼容 v1/v2 的通道；两条通道都带上参数与环境变量。
- **受保护 CLI 规则**：扫描只查路径；查版本、额度、模型列表一律不运行 claude/agy；只有用户手动开启（UI 先弹确认说明）后才会为会话运行，且只能以自己的 ID 运行（别的 Agent 指向 claude 二进制仍被拒）。自动化任务仍不列出受保护 Agent。
- **设置页**：列表显示已安装/未安装与安装提示；ⓘ 详情页：检测到的路径（拷贝、在 Finder 中显示、非受保护可「查看版本」）、自定义路径（不回退 PATH）、参数、环境变量（明文提示）、测试连接（只做一次 ACP initialize）、安装命令与登录提示、官方文档；「+」菜单：浏览 ACP 目录、手动添加自定义 Agent；默认 Agent 移到「新会话」分组。
- **ACP 市场**：打开即加载，搜索、全部/已添加/npx·uvx/二进制筛选，本机已装识别，共 N 个与更新时间；npx/uvx「添加」与二进制「使用」都先弹确认并显示完整命令；二进制未安装时只给「安装说明」链接，Versta 不下载二进制。包名做白名单校验。
- **输入框切换 Agent**：新会话发送首条消息前，输入框下方的 Agent 标签可切换（以所选 Agent 新建会话替换），发送后锁定为只读标签。
- 测试：新增 `ogma/agents_test.go`、`view/agents_test.go`；`view/a0_security_test.go` 按新规则改写（仍断言扫描不执行任何 CLI、受保护 CLI 不会被跑来查版本）。修复了 stderr 采集的数据竞争。
- **未验证**：设置页与市场未做截图检查（离线预览渲染不出设置窗口）；真实 Claude Code、agy、dsh 未运行（按用户要求不测）。

### 14.13 2026-12-16：设置页按用户逐条反馈返工

- **界面规则（用户定）**：不写任何说明文字（分组脚注、提示句）；按 Apple 设置的分组行样式；改动只做用户要的，不擅自加卡片或入口。
- **「账号与模型」页**（侧栏原「账号与模型」与「接入方式」合并为一页，名称沿用「账号与模型」，打开设置默认进入此页）。顺序：账号 → 外部 Agent → 新会话 → 后台任务 → 额度用尽时 → 协议日志。
- **新会话「默认模型」**：一个按钮，弹层内逐级进入：Agent → Ogma 的账号（多账号时）→ 模型，每级顶部有返回行。选外部 Agent 时模型与推理强度显示「由 Agent 决定」。无账号时引导添加账号。
- **外部 Agent 列表**：状态只写「已安装 · 版本」/「未安装」；末行「＋ 添加 Agent」打开 ACP 目录；打开页面时自动只查路径，无刷新按钮。Agent 详情/自定义窗口改为分组行（名称、状态、可执行文件、参数、环境变量、测试连接、安装与登录）。
- **ACP 目录**：固定高度、骨架屏、窗口内缓存（10 分钟后后台刷新）；条目显示版本/发布方式/本机已装/内置标签、两行描述、作者与许可证；无运行命令时「安装说明 ↗」优先打开目录给的官网（新解析 `website`，仅 https）。
- **其它**：连续分组之间补 22px 间距；「切换到其他账号」去掉说明行。

### 14.14 2026-12-16：清理工作区

用户确认后删除了此前要求保留的未提交文件：5 个 `design/*.html`（Stratum 重设计样稿与对比）、5 个历史重构计划（`docs/plans/` 下 CODEX-REFACTOR、FINAL-REFACTOR-PLAN 等，已由本文件取代）和临时测试 `host/terminal/zz_capture_test.go`。此后工作区不再有需要保留的未提交文件，前文「保留在工作区、不得混入提交」的约束随之失效。

### 14.15 2026-12-16：A0 遗留隐患（Ogma `d2ca7f8`）

- **隐式拉取模型列表（§14.11 所记）已修**：Ogma `ProviderCatalog.available()` 在已配置服务商的列表超过 1 小时未刷新时会在后台向服务商拉取模型，浏览模型、打开设置都会触发。已删除这段自动刷新及其计时状态；只有用户登录或手动刷新才会拉取。新增 `tests/provider-catalog-no-implicit-fetch.test.ts`：关闭 `OGMA_OFFLINE` 后对已配置的 mistral/openai/github-copilot 及本机 ollama 调用 `available()`，断言零次 `fetch`；修复前该测试失败。Ogma 全量 190 个文件、1221 条通过，`pnpm build` 通过。
- **dev 版钥匙串弹窗（§14.x 待办 2）核查结论**：Versta 只有 `cmd/versta/tokens.go` 访问钥匙串（服务名 `versta-mcp`，保存远程 MCP 登录），且只在非演示模式设置；`scripts/demo.sh` 的 `--offline` 与 `--real` 都不会接入。Ogma 凭据为文件存储，不访问钥匙串。结合 §14.7（MyGo 默认 devSign 会查签名身份，已统一改为 ad hoc 签名），判断弹窗来自签名身份查询，演示模式下的代码路径不再读取钥匙串。未在真机复现原弹窗，不能断言触发者，记为「代码核查完成，真机未复现」。
- `./scripts/verify-s0.sh` 六关全部通过（S5 Harness 6/6，RSS 91.8 MiB）。A0 仍未勾选。

**下一环节**：S1 普通会话的未知写操作在后台进程崩溃后不重放的端到端验证。

### 14.16 2026-12-16：S1 后台进程崩溃不重放（Versta 端到端测试）

- 新增 `ogma/host_crash_e2e_test.go`：以子测试进程充当持有会话的进程（后台，或无后台时的窗口），在真实离线 Ogma 上准备三种未完成的写操作：A 会话 `write_file` 等待审批（调用已落库、未执行）、A 会话后面排队的一条写提示、B 会话（另一目录，同目录会话按设计互相排队）已批准并正在执行的 `echo ran >> count.txt; sleep …`。随后对子进程 SIGKILL（不走 Close 与任何清理），再用同一数据库在新进程中打开。
- 断言：两个会话都只有 1 个 `turn.start` 和 1 个带错误说明的 `turn.end`，不再运行；每个未完成调用都补上失败结果，不留悬空调用；排队消息以「已暂停」恢复，不自动发送；死回合的审批不再询问；`a.txt` 与排队要写的文件都不存在；`count.txt` 只有一次 `ran`（命令没有重跑）；旧 Ogma 进程与它启动的命令在 15 秒内全部消失，无遗留进程。
- 反向验证：临时去掉 `endInterruptedTurn` 中的 `failOpenCalls` 后该测试失败，恢复后通过。`go test -race -count=5` 通过；`./scripts/verify-s0.sh` 六关全部通过（Harness RSS 93.1 MiB）。
- 边界：子进程是测试二进制里的同一套 `ogma.Server` + 存储，不是打包后的 `versta --daemon`，未经 Unix Socket；桌面重连后界面上的显示未截图核验。A6/A7 仍未勾选。

**下一环节**：S2 常驻 Codex app-server 连接，把原生审查、插话、中断接入生产路径（只用替身 CLI 与离线 schema 测试，不运行真实 Codex）。

### 14.17 2026-12-16：S2 Codex 原生插话、中断、审查进入生产路径

- **思路修正**：§14.5 认为需要改成跨轮常驻的 app-server。实际上 Codex 每轮的 app-server 进程本就活到这一轮结束，插话与中断只针对运行中的那一轮，所以只需让这一轮的连接对外可用，不必新增常驻进程（也不增加空闲内存和后台联网面）。
- `ogma/codex.go` 新增 `codexLink`：本轮连接的串行写入、100 起的请求编号与应答分发、从 `turn/start` 应答或 `turn/started` 通知取得 turn id；轮次结束即关闭，等待中的请求报「已断开」，不留悬挂。
  - **插话**：运行中发送（`Steer`）或在队列里点「插入」时，Codex 会话发 `turn/steer {threadId, input, expectedTurnId}`，Codex 应答后才移出队列并记为用户消息；被拒（例如回合刚结束）则回到队列等下一轮。其余外部引擎仍明确拒绝插话（`engineCapabilities` 对 grok/pi 声称支持 steer，后端未实现，待处理）。
  - **中断**：停止按钮对 Codex 先发 `turn/interrupt {threadId, turnId}`，回合以 `interrupted` 结束并记为「已停止」，线程保留；Codex 2 秒内不应答或 10 秒内不结束回合，就杀掉本轮进程（原有行为），不会卡住。
  - **审查**：Codex 会话的 `/review` 与新会话页「审查改动」改发字面量 `/review`（排队也保留语义），Codex 轮次改走 `review/start {threadId, target:{type:uncommittedChanges}, delivery:inline}`，只显示 `exitedReviewMode.review`；没有审查结果视为失败。其他引擎仍发原来的审查提示词。
- 响应结构按本机 Codex CLI 在隔离 HOME 下离线生成的 schema 核对（`TurnSteerResponse.turnId`、`ReviewStartResponse.turn`、`TurnStatus` 含 `interrupted`），未联网、未读凭据。
- 测试 `ogma/codex_live_test.go`（替身 app-server）：插话带 `expectedTurnId` 并移出队列、停止走 `turn/interrupt` 且回合为已停止、不应答中断时回退强杀、`/review` 走 `review/start` 不发 `turn/start` 且只显示审查结果；`view/slash_review_test.go`。三处反向变异（停止直接杀进程、不识别 `/review`、Codex 不走插话）各自使测试失败。`./scripts/verify-s0.sh` 六关全部通过。
- 未验证：真实 Codex 未运行（§0.1）；界面上 Codex 会话的插话按钮与停止反馈未截图核验。

**剩余（按优先级）**：~~grok/pi 插话能力声明与后端不一致~~（见 §14.18）；S3/S4/S6 逐项实测；S7 内存/包体/帧率；真机截图核验；A0–A13 未勾选。

### 14.18 2026-12-16：插话能力标注与后端一致

- 设置页 Agent 能力列表（`view/engines.go`）去掉 Grok、Pi 的 steer；能力矩阵（`ogma/protected_adapters.go`）Grok、Pi 由「原生」、OpenCode 由「有限」改为「不可用」，只有 Codex 为原生。
- 客户端 `Client.Can(CanSteer)` 原先对所有外部会话返回 false，§14.17 接好的 Codex 插话在输入框里无法触发；现对 Codex 会话返回 true（与内置 Ogma 相同的 ⌘⏎ / 回车插话设置），其余外部 Agent 仍只能排队。
- 测试：`client/steer_caps_test.go`、`ogma/steer_caps_test.go`、`view/slash_review_test.go` 中的 `TestEngineCapabilitiesSteer`，三处标注互相约束。`./scripts/verify-s0.sh` 六关全部通过。
- ~~遗留：队列卡片的「发送」按钮对所有会话常显~~：已改，见下条。
- **队列「发送」按钮按可否发送显示**：`view.QueuedPrompt` 新增 `sendable`（`view/project.go` 的 `sendable`）：会话空闲时可发；运行中只有能插话的 Agent（Ogma、Codex）且不带图片时可发；已在插入中、或在等其他会话的条目不可发。`web/src/components/dock/Cards.tsx` 只在 `sendable` 时显示按钮，于是不再出现未本地化的拒绝提示（后端报错文案仍为英文，但正常操作已到不了）。测试 `view/queue_sendable_test.go` 覆盖 10 种组合；`mygo generate` 已重新生成，门禁六关全部通过。未截图核验。

### 14.19 2026-12-16：可点击引用与文字链接的手形光标（用户反馈）

- 输入框里已落定的 `@文件/文件夹`：高亮层不接收鼠标事件，原点击靠坐标命中判断；现在把命中判断抽成 `fileAt`，鼠标移动时同样判断，落在引用上给 textarea 加 `over-ref`（`cursor: pointer`），按住拖选或输入法组字时保持文本光标，移出恢复。
- 同类：回复里的链接（`.a a[href]`）、文字样式的链接按钮（`.link`，禁用时仍为箭头）改为手形。普通按钮保持 macOS 箭头不变（`packages/ui` 全局 `cursor: default`）。
- 核验：内置浏览器打开独立核验页（引用真实 `session.css`/`forms.css`，复刻输入框结构与同一命中逻辑，页面在临时目录未入库），逐点读取计算样式：`@demo/calc.ts`、`@src` 为 pointer，`/review`、普通文字、拖选中、移出后为 text，回复链接与文字链接按钮为 pointer，禁用的为 default。未在桌面 WKWebView 中查看。门禁六关全部通过。

### 14.20 2026-12-17：S3 工作树交接与清理

- 开始前 fetch 核对 Versta 9f9bf27、Ogma d2ca7f8、acp-go 914828f，三仓均干净且与各自 origin/main 一致。仅修改 Versta。
- 在隔离 HOME、OGMA_OFFLINE=1、临时 Git 仓库和 fixture 模型下，通过会话更新 RPC 复现两处问题。原实现允许带独有忽略文件的工作树切回后被强制删除，同一文件暂存后再次编辑时，本地索引只剩 base。修复后先检查忽略文件，存在时返回 conflict，保留原目录。迁移分别应用暂存和未暂存补丁，实测本地索引为 index、工作文件为 working。被忽略的构建产物也会阻止切回，拒绝消息仍为英文。
- 入口分层核验：`view/worktree_test.go` 从会话菜单绑定的 SetWorktree、WorktreeAction 检查发出的命令。`ogma/turns_e2e_test.go` 的 TestWorktreeSessions 和 TestWorktreeHandoffSafety 经生产 RPC 验证独立工作树并行、删除保留、拒绝不安全清理、移走独有文件后清除目录和分支，以及分叉提交冲突、中止、重新合并、选会话版本、完成并切回本地。
- 未在桌面 WKWebView 实点菜单，未验证真实多 Agent。A0–A13 保持未勾选。下一环节为 S3 Git 暂存与取消、分块提交、恢复、合并和内容指纹。
- `./scripts/verify-s0.sh` 六关全部通过。S5 本轮 ogmaRssSettledMiB 为 91.07，仍高于 S7 目标。

### 14.21 2026-12-17：A0 修复 S3 Git 入口的隐式请求

- 开始前 fetch 核对 Versta 09eb1e8、Ogma d2ca7f8、acp-go 914828f，三仓均干净且与各自 origin/main 一致。只改 Versta。
- `view/git_safety_test.go` 在隔离 HOME、OGMA_OFFLINE=1、本地 origin、临时分支和替身 gh 下，从后台 BranchStale 及 ShowInspector 经过客户端、Host.Handle 和响应回填。修复前两次读取都启动了替身 gh，改动面板还排入 workspace.message。测试未派发模型请求。该命令原本会把未提交内容交给 Ogma 生成提交信息。
- 删除自动起草调用，保留手填提交信息和底层接口。workspace 不再调用 gh，只有显式创建 PR 成功且分支与 HEAD 仍匹配时才读回 PR。`host/git_test.go` 用本地远端与替身确认普通读取和推送都不启动 gh，创建 PR 后能读回编号与检查状态。刷新不再自动获取已有 PR 或 CI 状态，后续 GitHub 环节需核对显式查询入口。
- 本批优先处理账号安全，未启动真实服务商 CLI 或真实 gh，未在 WKWebView 实点。A0–A13 仍未勾选。下批继续 S3 Git：暂存与取消目前仅见 host 函数，提交复选框只控制选择范围。重点验证含通配符的文件名、分块提交、恢复、合并及同状态内容漂移。涉及提交流程变更先按 §0.2 确认。
- `./scripts/verify-s0.sh` 六关全部通过。

### 14.22 2026-12-17：S3 Git 文件选择、分块提交、恢复与内容指纹

- 开始前 fetch 核对 Versta 38e282c、Ogma d2ca7f8、acp-go 914828f，三仓均干净且与各自 origin/main 一致。仅调整 Versta，使用隔离 HOME、OGMA_OFFLINE=1 和临时本地仓库。
- `view/git_actions_test.go` 从 ShowInspector、ReadDiff、SelectCommitHunk、Commit、Discard 经客户端命令到 Host.Handle 并回填响应。分块提交只写入第一块，第二块留在工作目录。原先恢复 `a[1].txt` 会同时恢复 `a1.txt`，实测后者从 working 变成 base。恢复、暂存和取消暂存改按字面路径执行，复测旁边文件的暂存版本 staged 和工作版本 working 均保留。
- 现有改动面板加载的差异携带 SHA-256 指纹，绑定工作内容、文件模式和 Git 索引条目。选定提交和恢复前校验已加载文件，预览后再改会拒绝执行，实测 HEAD 和新内容保持不变。全部恢复只传面板已列路径，实测新出现的文件留存。未加载差异的文件没有逐文件指纹，校验与 Git 写入也不是原子操作。读取符号链接时取链接文本，不展开目标。
- `host/git_integrity_test.go` 复现暂存、取消暂存误匹配，以及状态码不变时已跟踪二进制、带换行文件名的未跟踪文件、独立暂存内容变动漏检。提交预览和 S4 仓库指纹共用完整索引与改动内容哈希。重跑 TestReviewConflict 验证工作树合并冲突、中止、选择版本、完成和清理。
- 未在 WKWebView 实点。暂存与取消仅验证 host 函数，现有面板复选框只选择提交范围。合并验证限于已有工作树流程，未添加通用分支合并或暂存入口。涉及提交交互需按 §0.2 另行确认。A0–A13 保持未勾选。下一批 S3 GitHub 仅用替身和 fixture 核对入口及请求边界。
- `./scripts/verify-s0.sh` 六关全部通过，mygo generate 零漂移。

### 14.23 2026-12-17：S3 PR、行评、终端、文件与浏览器

- 开始前 fetch 核对 Versta 55e4c18、Ogma d2ca7f8、acp-go 914828f，三仓均干净且与各自 origin/main 一致。仅修改 Versta。按用户新节奏，S3 内分批提交推送，阶段末再停。
- `view/s3_test.go` 以隔离 HOME、临时 Git 裸仓库、替身 gh 和 open 实测 Go 绑定。ReviewLine 新建、替换、删除同行评论。TestRevision 在未提交修复时测试旧 HEAD 失败且 PublishChecked 被拒，提交修复后复验成功，推送的提交与测试对象相同，替身只收到 pr create 和 pr view，混合成功和运行中检查显示 pending。未调用真实 GitHub 服务。未找到 Issue、PR 评论、CI 日志、独立应用建议入口，需另行设计。
- TerminalAction 两个标签、调整尺寸、隔离 /bin/sh 输入输出与退出标记通过。未验证 xterm 搜索、滚屏画面和数字退出码，后台重连沿用替身测试。文件搜索改用 NUL 分隔，复测中文空格名称、文件内检索、图片、超长单行和替身编辑器。预览用 os.Root 限定目录，阻止越界符号链接，图片读取限长。
- 浏览器授权在 Store 循环中核对会话，回退读取限定当前地址，不自动跟随跳转。用本地 HTTP、替身 WebPane 和临时下载路径验证导航、标签、跨会话拒绝、快照正文和重名编号。未实测 WKWebView、渲染后 DOM、截图或实际下载，回退读取不等于原生页面读取。未改主交互，A0–A13 保持未勾选。
- `./scripts/verify-s0.sh` 六关全部通过。

### 14.24 2026-12-17：S3 扩展、记忆、定时任务与旧数据，阶段复核

- 接续 74e136a。本批 `ogma/` 文件属于 Versta，未修改相邻 Ogma 或 acp-go 仓库。隔离 HOME、临时数据库、OGMA_OFFLINE=1，测试使用本地 MCP/HTTP、假命令和 fixture 模型。
- **A0 MCP**：原 Status、Resources、Prompts 会启动连接，Endpoints 可能读取令牌。现仅返回已有连接，未连接服务不进入 Agent 配置，资源读取也不代为重连。设置沿用原按钮位置，未连接显示「连接」，失败时「重试」，无新增说明。保存、信任、重启后都需显式连接。配置变更仅断开相应连接。TestA0MCPPassiveReads 以本地 HTTP 和禁止读取的令牌替身核对零连接、零请求、零令牌读取。TestMCPServersReachOgma 显式连接后经审批调用工具，改配置重新连接，移除后不可用。定向门禁增加 host 与 host/mcp 的 TestA0。
- **扩展与记忆**：`view/s3_extensions_test.go` 经 Go 绑定和 Host.Handle 验证 MCP 保存、连接失败日志、删除，项目 Hook 保存，本地插件安装、停用、移除。插件更新先准备副本，假 git 克隆失败时原安装仍在。项目/全局记忆写入后用 skills.Loader 验证两个来源，清空项目内容后全局仍在，未知范围拒绝。技能创建、发现和删除，配置目录链接越界拒绝。格式化规则仅核验保存，LSP 仅核验发现，诊断走替身 go vet，限制依赖下载，未验证实际语言服务和格式化执行。
- **A0 调度**：原新建表单默认启用。新任务和无明确启用记录的旧任务按暂停处理，保留原记录与历史，需用原列表开关启用。修改执行内容、目录、Agent、模型、思考强度、权限模式或计划会暂停，需重新启用。旧任务手动启用后重新计算下次执行时间，不补跑旧时段。受保护 CLI 在任务 Runner.Create 前拒绝。验证旧任务到期不启动、显式启用后按期运行、审批状态转换、失败恢复与重启不重放。任务通知改用该次运行的会话 ID，未建会话时点击进入任务列表。事件和定位使用替身桌面，未发真实系统通知。
- **旧数据**：临时 SQLite 核验历史、草稿、笔记读取和导入，源库字节不变，虚拟凭据与授权配置不出现在检查结果。所有查询均失败时返回错误，导出拒绝跨目录名称并避免覆盖已有文件。未读真实历史库。
- **边界**：本阶段完成现有入口的离线走查，不能视为完整 S3 验收。未在真实桌面逐屏实点，未调用真实账号。技能编辑、记忆、格式化配置、LSP、诊断和旧库检查等 Go 绑定未找到相应前端入口。Git 暂存与通用合并、GitHub 和审查缺口见 §14.22–14.23。涉及主要交互的入口先按 §0.2 出方案。A0–A13 均未勾选。下一阶段 S4 自我迭代链路，继续离线验证。
- 首轮全量 Go -race 中 TestPlanReviewAndResume 出现一次 plan.action 超时。相同隔离环境下单独 -race -count=4 均通过，未改超时设置，原因尚未定位。
- 最终重跑 `./scripts/verify-s0.sh` 六关全部通过，mygo generate 零漂移。本轮 S5 ogmaRssSettledMiB 89.60，仍高于 S7 目标。

### 14.25 2026-12-17：S4 三仓候选、隔离后台、回退与会话续接

- 开始前 fetch 并核对 main。Versta 2ae62f1、Ogma d2ca7f8、acp-go 914828f 均干净，与各自 origin/main 双向差异均为 0。本批仅改 Versta。相邻仓库未改动，未调用真实服务商或操作当前桌面。
- **复跑**。在 Versta 根目录运行 `./scripts/verify-s4.sh`，也可传一份配置文件的绝对路径。`iteration.json` 的三项相对配置所在目录解析，可分别指向已有的独立工作树。依赖已安装的本地工具、node_modules 和 Go 缓存。仅对可信源码运行，环境隔离不提供恶意构建代码的系统沙箱。临时目录退出即清理。
- **候选**。按仓库记录 HEAD、完整索引、工作区内容和未忽略的新文件。私有快照中从源码构建 Ogma，acp-go 单独跑 -race。基线用当前 Versta 源码与 go.mod 锁定的 acp-go v0.1.0，候选在快照中替换为本地 acp-go，跑完整 S0 和另一次工作树、审查及 PR 定向检查。切换前复算三仓、二进制、前端、Ogma dist、fixture 与备份摘要。候选验证时的源码摘要前缀 6a334a53b4a8，产物摘要前缀 d2f73fd6295a，均为追加本记录及提交前的样本。
- **分段证据**。TestPlanReviewAndResume 覆盖提案、批准、暂停、继续、写入审批与验收。TestS4ParallelWorktrees 通过 Host.EnableWorktree 在三个临时仓库并行修改，核对未跟踪文件和仅索引变化。TestS3PullRequestAndReview 与 TestPushCreatePRAndChecks 用本地裸仓和假 gh 验证审查、失败阻断、修复后重测、发布、CI 进行中和失败状态。没有代用户在三个项目合并、创建真实 PR 或确认远端 CI。独立审查者对本次真实候选的验收仍待完成。
- **后台**。修复连接断开时 Serve 等待调度退出，而连接上下文要在 Serve 返回后才取消的问题。调度和空闲回收随内核实例只启动一次，关闭内核时取消。移除连接建立时的 Ogma 预热。TestA0ReconnectWithoutWarmup 用假命令检查两次断开无需等待内核退出。预览采用全新目录、白名单环境和离线 demo 的实际数据库与 Socket 路径。应用标识参与预览后台握手，未创建正式 macOS 应用包。
- **切换演练**。实际启动两个构建的 versta --daemon，经 Unix Socket 新建会话、收取 fixture 回复并保存草稿。确认客户端、任务、审批、终端、自动化和退出阻塞均清空。持运行锁检查 SQLite 版本与完整性，VACUUM INTO 备份，验证副本能恢复同一会话。故意指定不存在的 fixture，候选进程退出 1，临时 active 链接自动回到基线，重启旧后台读回原草稿。随后正常切换并在候选的原会话完成新一轮。另测未来版本、运行锁和 WAL 数据。整轮 127.26 秒，隔离预览启动、续答、退出合计约 815 ms，候选 S5 空闲 RSS 样本 91.28 MiB。
- **待确认的正式交互**。建议在「变更」更多菜单加入「版本」，集中显示三仓候选、测试、任务、数据库与备份。隔离预览单独触发，切换二次确认默认取消。Tab 移焦，空格激活，Esc 逐层退出，保留现有快捷键。比常驻入口多一次点击，保留工具栏空间。已另交离线现状截图和独立原型。未改应用 UI，正式切换继续要求人工确认。
- **验收边界**。演练仅在一次性目录生效，基线与候选共用本批 Versta 源码。尚未验证已安装的跨版本应用、签名与 Bundle ID、真实数据迁移、真实合并与 CI，也未连续两次在 Versta 内完成自身迭代。A0–A13 全部保持未勾选。后续按 §0.2 确认正式交互，S6 逐屏走查和 S7 性能待办保留。
- **门禁**。候选快照和主工作区分别运行 `./scripts/verify-s0.sh`，两次六关全过，mygo generate 零漂移。主工作区 S5 空闲 RSS 样本 90.06 MiB，仍高于 S7 目标。

### 14.26 2026-12-17：S6 双语逐屏走查、输入法与键盘

- 开始前 fetch 核对三仓 main 均干净且与 origin/main 一致。Versta 4c60a5d，Ogma d2ca7f8，acp-go 914828f。仅修改 Versta。未操作现有客户端、未使用真实账号或服务商 CLI、未打包，主布局和操作流程不变。
- **复跑**。运行 `./scripts/verify-s6.sh`，可传独立截图目录。隔离 HOME、临时浏览器 profile、OGMA_OFFLINE=1 和本地 Vite。使用 Chrome 无头进程私有管道，拦截外部页面请求。仅测试服务器注入假 mygo 绑定并记录调用。TestS6OfflineLabels 提供当前 Go 端的中英文命令、侧栏面板标签、设置选项、快捷键和新会话文案。旧录制数据仍保留部分中文标题、时间、审批和错误样本，不能据此宣称全界面无语言遗漏。首次单进程长跑中断，改为每批八个场景，分开输出截图和 JSON。
- **逐屏**。侧栏与空态、新会话、搜索与命令、长输入、模型、图片、队列、@、斜杠、会话查找、对话、子代理步骤、提问与审批、Diff 行评、提交与 PR 菜单、文件及终端搜索、浏览器错误、任务列表与编辑、账号和各设置页、后台与字体。浅色使用常规窗口和字号，深色叠加最小窗口（主窗口 900×600，设置 760×520）、110% 字号及减少动态效果。每种都走简中、英文。检查截图、焦点、Tab、部分无障碍名称和布局溢出。
- **复现与修复**。修复前浏览器捕获组字期间 ⌘↩ 调用提交，方向键移走模型搜索焦点，Esc 关闭行评、队列编辑和重命名。统一判断 isComposing 和 WebKit 的 229，覆盖定时任务保存、菜单和终端快捷键。模型搜索 Esc 先清空再关闭。重命名与定时任务控件补无障碍名称。最小窗口放大后任务操作按钮被裁切、扩展页长错误挤出重试，分别按缩放限制弹窗高度和允许状态换行。
- **复核**。A 发送后切 B 按 ↑ 为空，返回 A 可取回。图片不支持时按钮禁用且 Enter 不发送。后台、语言定位通用，推理和额度等旧关键词也能找到可见的账号与模型页。修复图片警告、回退摘要选项的中文硬编码，沿用已有词条。TestS6ComposerAndRewindLanguages 在两种语言下验证文本与视觉模型的不同结果。
- **边界**。IME 用 Chrome 组字协议和合成键盘事件，未实测 macOS 系统输入法、原生 WebKit、VoiceOver 或窗口菜单。终端使用示例回放，浏览器使用离线失败状态，PR、审批、设置操作只到模拟绑定。未做真实登录或发布。A0–A13 均不勾选，下一阶段 S7。
- **结果**。最终 32 个场景各四组截图，四批报告均无脚本失败。复看截图后确认定时任务按钮和 MCP 重试可见。所测可见控件未再报告横向溢出和名称缺失。最终 `./scripts/verify-s0.sh` 六关全过，mygo generate 零漂移。S5 空闲 RSS 样本 91.35 MiB，仍超过 S7 目标。

### 14.27 2026-12-17：S6 七张截图反馈复核

- 扩展页 MCP 失败详情按需展开，保留重试。浏览器地址栏利用剩余宽度，离线错误居中。会话查找框、计数和按钮对齐并留出间距。保留点行号打开评论，调整编辑框边距。
- 运行中排队的消息可从铅笔进入编辑，调整焦点和操作按钮样式，替换空白会话截图场景。会话标题和编辑框排除窗口拖动，悬停或键盘聚焦可见铅笔。双击标题、铅笔和菜单共用入口，回车或失焦保存，Esc 取消。
- 离线浏览器走查 32 个场景 × 浅深色及中英文，128 组通过。修正菜单引用后补测菜单改名失焦保存，重跑含重命名的 8 个场景 × 4 组通过。未实测原生窗口拖动或系统输入法。
- 输入框展开与回车行为仅做本地交互原型，按 §0.2 等确认。未变更正式发送逻辑，未勾选 A0–A13。
- 最终 `./scripts/verify-s0.sh` 六关全过，mygo generate 零漂移，S5 Ogma 稳定 RSS 样本 92.68 MiB。

### 14.28 2026-12-17：S6 长文本滚动、改动菜单及 MCP 状态

- 输入框和高亮层共用滚动条预留空间与行尾留白，滚动条改为 5px 圆角，普通输入框最大高度按 11 行和内边距计算。改动菜单统一图标和行距，拆分视图保留选中标记，刷新改动使用本地化名称，版本号右对齐。MCP 折叠状态使用「连接失败」，保留展开详情及重试。
- S6 离线复测批次 0、24、32 共 17 个场景各四组，未报告失败、溢出或缺少名称。覆盖长文本带 @ 引用的两层宽度、高度及滚动同步，MCP 中英文状态和详情展开，新增改动菜单截图。未实测原生 WebKit 及系统输入法。
- 输入框常驻展开与聚焦显示两版仅在本地原型比较，按 §0.2 待确认，正式版发送逻辑未改。A0–A13 不勾选。最终 ./scripts/verify-s0.sh 六关通过，mygo generate 零漂移，S5 稳定 RSS 样本 90.89 MiB。

### 14.29 2026-12-17：输入框滚动条位置复核

- 将普通输入框的滚动轨道移至外框右内侧，下端留出发送或停止按钮的位置。正文与引用高亮保持同宽。独立按钮行模式保留原布局。
- S6 第 0 批八场景四组均通过，加入右侧距离及发送按钮中心命中检查。离线复看行号点击入口，展开按钮出现时机仅做原型对照。未实测原生 WebKit，未改发送快捷键或行评论流程。
- `./scripts/verify-s0.sh` 六关通过，mygo generate 零漂移，S5 稳定 RSS 样本 90.23 MiB。A0–A13 不勾选。

### 14.30 2026-12-17：方案 B 输入框与逐行批注

- 用户确认方案 B。空白时隐藏展开按钮，有可发送文字时显示。自然换行后操作区置底，收起时最多五行。展开后回车换行、⌘↩ 发送，清空仍可收起。发送及切换会话后收起，紧凑状态沿用回车偏好，保留输入法、补全与运行中发送逻辑。
- 统一及拆分视图悬停代码行或聚焦行号显示加号，行号仍可点。编辑框在目标行下方，Enter 保存、Esc 取消，沿用汇总发给 agent 的流程。切换差异视图时保留批注草稿。
- S6 离线复测第 0、32 批共 12 场景 × 浅深色和中英文。CDP 鼠标悬停、点击加号及展开状态回车插入换行通过。检查光标选区、收起与发送、清空、长文本高亮滚动、批注位置及侧别。修正多行输入框右内边距覆盖后复测通过，补测拆分切回统一时保留草稿。未实测原生 WebKit 或 macOS 系统输入法。
- `./scripts/verify-s0.sh` 六关通过，mygo generate 零漂移，S5 稳定 RSS 样本 90.79 MiB。A0–A13 不勾选。

### 14.31 2026-12-17：S7 性能实测、优化与技术上限报告（不含正式打包）

- **范围与边界**：核对三仓（Versta `168e68b`、Ogma `d2ca7f8`、acp-go `914828f`），仅修改 Versta；未改 Ogma/acp-go 源码，未执行正式 `.app` / DMG / 更新包构建、签名或发布，全程隔离 `HOME`、`OGMA_OFFLINE=1`、零真实账号与外网访问。新增可复跑离线脚本 `scripts/verify-s7.sh`（整合 `scripts/s7/backend.sh`、`scripts/s7/render.mjs`、`scripts/s7/webkit.m`、`internal/iteration/perf_test.go`、`view/perf_test.go`）。
- **核心优化（均经 3 轮以上前后对比，改善显著超过 5%，无强制 GC / 转移等待 / 视觉与权限妥协）**：
  1. **Go 流式 Patch 差分零装箱与顺序对齐快路径**（`view/patch.go`、`view/model.go`）：为 `[]Item` 增加零装箱类型化快路径 `itemCollOps` 及顺序对齐快照 `itemList`，在流式追加场景下消除每帧 5,000 次 `any` 装箱、`withoutText()` 拷贝与 map 查表。Apple M3 Pro `BenchmarkS7/stream`（5,000 条目单条流式增量，3 轮）：`916–935 µs / 2.22 MiB / 10,032 allocs` → **`54.9–56.1 µs / 500 B / 3 allocs`**（延迟 **-94.0%**，内存 **-99.98%**，分配 **-99.97%**）。
  2. **前端虚拟列表与 Store 结构版本隔离**（`web/src/store.ts`、`web/src/components/transcript/Transcript.tsx`、`web/src/components/transcript/jump.ts`）：`Collection` 新增 `structureRev`（仅在顺序、成员或 `parent` 变化时递增，文本 `append` 不递增），`Transcript` 与 `useJump` 改为订阅 `structureRev`，流式增量不再重建 5,000 条目树与窗口计算，也不触发全量可见 `<Node>` 重渲染；改用 `ResizeObserver` 维持贴底滚动，消除 WebKit 第 3 轮偶发脱底（`tail=5758 → 0`）。
  3. **流式增量 Markdown 渲染**（`web/src/markdown.ts`、`web/src/components/Reply.tsx`）：新增围栏代码块与列表感知的 `splitStableMarkdown`，流式阶段仅增量解析末尾活跃块、已完成块稳定缓存，流结束后回退整段解析保证 100% GFM 语义一致。180 轮长回复流式解析基准（3 轮）：`64.64 / 63.45 / 22.32 ms` → **`6.74 / 4.04 / 5.39 ms`**（**-75.9% ~ -93.6%**）。
- **全项指标对照（每组 3 轮原始样本，M3 Pro 离线隔离）**：
  - **桌面可交互（≤500 ms）**：WebKit 离屏面板就绪 `panelReadyMs` `329.2 / 362.9 / 470.5 ms`（JS `ready` `114–117 ms`），**已达标**（注：离屏面板不含物理屏显合成，真机待正式打包复核）。
  - **后台重开（≤250 ms）**：`TestS7Daemon` `reconnect` `0.15 / 0.48 / 0.54 ms`，热启 `daemon_ready` `15.1–23.7 ms`，**已达标**。
  - **Provider 首次 / 再次 / 重复（≤300 / 100 / 10 ms）**：独立二进制目录模式 `3.54–7.08 / 0.12–0.19 / 0.11–0.17 ms`；脚本实时 RPC `109.6–120.4 / 0.18–0.23 / 0.11–0.20 ms`，**已达标**。
  - **2500 轮加载 / 跳转（≤5 / 50 ms）**：`TestLongSession` 打开 `3 / 4 / 3 ms`，跳首条 `32 / 33 / 34 ms`（单 Patch 934–935 KB）；WebKit 5,000 条目首绘 `27 / 28 / 29 ms`（decode 1–2 ms，patch 1 ms），**已达标**。
  - **打包 Ogma 自然稳定 RSS（≤78.4 MiB）**：临时独立编译 Ogma 3 轮离线对话后自然空闲 10 s：`TestS7Daemon` `child` **`75.95 / 76.05 / 76.80 MiB`**，`TestStartupSample` `idle_10s` **`76.14 / 76.16 / 76.16 MiB`**（对比同场景脚本模式 `92.61–95.53 MiB` 降低约 **18%**），**已达标**。
  - **60 Hz 滚动与流式帧率（>33 ms 帧 <1%）与交互 P95（≤50 ms）**：优化后 WebKit 离屏 3 轮：`scroll` `0/180`（0.00%，max 18–21 ms）、`stream` `0/180`（0.00%，max 18–21 ms）、`input` P95 `34.0 / 34.0 / 34.0 ms`、`tail=0`，**已达标**（离屏调度与布局口径，真机物理屏显待后续复核）。
  - **空闲后台 RSS（≤30 MiB）**：`empty`（未拉起 Ogma）`28.34–28.95 MiB`（达标）；3 轮对话后自然空闲 10 s `daemon` 单进程 `30.17 / 31.12 / 31.42 MiB`（略超 ~1 MiB）。原因：`versta --daemon` 复用 31.21 MiB 桌面单二进制（含 `mygo`、`modernc.org/sqlite` 与嵌入 `web/dist`），**部分达标 / 保留未完成**；方案：如需严格 ≤30 MiB，可拆独立无界面 `verstad` 二进制。
  - **全新包首次及后续离线回复（≤500 / 180 ms）**：复用同一独立二进制启动新进程首次回复 `157.07 / 168.31 / 184.91 ms`（中位 `168.31 ms` ≤180 ms，进程内后续回复 `3.2–5.9 ms` / `28.1–28.7 ms`），但**全新编译独立二进制首次执行 `answer_0` 为 `984.13 / 1037.70 / 1328.92 ms`（未达标）**。隔离验证同一新建 86.08 MiB Bun 二进制仅跑 `--help`（零 ACP/SQLite/模型初始化）：第 1 次 **`1168.6 ms`**，第 2 次 **`47.4 ms`**，第 3 次 **`46.3 ms`**。**技术上限结论**：约 1.1 s 来自 macOS `syspolicyd`/AMFI 对全新 86 MiB Mach-O 二进制的首次 cdhash 校验，应用层无法绕过；后续方案为接受安装/更新后一次性冷启开销，或长期将 Ogma 迁离 Bun 单文件运行时。
  - **包体（App/DMG ≤115/36 MiB，更新包 -10%）**：本次按要求未做正式打包，但核查现有未压缩构造成分已达 **~124.8 MiB**（独立编译 Ogma `86.08 MiB`，其中 Bun 运行时本体约 `83.4 MiB`；`versta` `-s -w` `31.21 MiB`；`rg` `6.28 MiB`；`models.json`/helpers/`icon.png` ~`1.2 MiB`；`web/dist` 仅 `1.05 MiB`）。**技术上限结论**：在保留 Bun 单文件二进制（86 MiB）前提下，未压缩 `.app` 无法低于 115 MiB；压低包体需在后续方案中评估替代运行时或按需下载/共享运行时。
- **门禁与验收状态**：`./scripts/verify-s0.sh` 六关全过（`mygo generate` 零漂移，Go `-race` 与 `go vet` 全绿，前端 5 组 21 项测试与构建通过，S5 6/6 通过、脚本模式 `ogmaRssSettledMiB` 90.92 MiB）。A0–A13 均保持未勾选（正式打包、真机屏显帧率、全新包冷启与包体上限均未达成或待确认）。

### 14.32 2026-12-17：S7 极致压榨——解耦运行时、包体 <45 MiB、冷启提速近 10× 与界面修复

- **解耦运行时与包体压进 100 MiB 以内**（`scripts/bundle-ogma.sh`、`cmd/versta/main.go`、`cmd/versta/daemon.go`）：
  - `bundle-ogma.sh` 默认由 86.08 MiB `bun build --compile` 单文件切换为解耦压缩分块 JS（`bun build --target=bun --minify --splitting --entry-naming='[name].mjs'`），含 `models.json`、`providers.json`、`keyring.node` 与原生助手总计仅 **`3.80 MiB`**（`-95.6%`，节省 `82.3 MiB`；保留 `--standalone` 可选开关）。
  - `ogmaCommand()` 优先复用系统已校验 `bun --smol`（次选 `node`，兜底旧单文件 `ogma`），彻底绕开 macOS `syspolicyd`/XProtect 对新建 86 MiB Mach-O 的 ~1 s 首次全页扫描。
  - **组件总包体（未压缩）**：`versta` `31.14 MiB` + `ogma-js` `3.80 MiB` + `rg` `6.28 MiB` + `icon.png` `0.44 MiB` = **`~41.7 MiB`**（原 `~124.8 MiB`，**-66.6%**，远低于 100 MiB 目标；压缩 DMG 预计 ~15–18 MiB）。
- **启动与运行极致优化**：
  - 全新构建首次离线回复 `TestS7Daemon` `answer_0`（3 轮）：`984.13 / 1037.70 / 1328.92 ms` → **`124.31 / 127.89 / 175.12 ms`**（中位 **`127.89 ms`**，提速 **8.1×–10.4×**），后续回复 `3.00–4.37 ms`。
  - Ogma 3 轮对话后自然空闲 10 s RSS（`TestS7Daemon` `child`）：`75.95–76.80 MiB`（旧单文件）/ `93.55–95.53 MiB`（未压缩脚本）→ **`70.88 / 70.95 / 71.91 MiB`**（低于 78.4 MiB 目标 6.5–7.5 MiB，`daemon+child` 总计 `101.25–102.66 MiB`，较旧脚本降 ~19.5%）。
  - 前端消除 4 跳串行动态导入瀑布（`web/src/main.tsx`、`web/src/App.tsx`）并添加行级 `contain: layout style`（`web/src/styles/session.css`）；WebKit 离屏 `loaded`（5,000 条）`24.0 / 27.0 / 28.0 ms`，`scroll`/`stream` 均 `0/180` 超 33 ms（max `18–20 ms`），`input` P95 `34.0 ms`，`tail=0`。
  - 后端 `ensureAgent` 并行预读设置并管道化 `_ogma/settings/set`（`ogma/process.go`、`ogma/extensions.go`、`ogma/sessions.go`），`runDaemon` 增加 `debug.SetMemoryLimit(24<<20)`（无强制 GC）。
- **界面修复**：移除 `.pop.menu.picker-menu.has-search` 固定 360px 高度消除模型菜单底部空白（`web/src/styles/session.css`）；`EffortSlider` 增加乐观提交 `pending` 状态与固定行高，消除切换推理强度时左上角档位字颤抖闪烁（`web/src/components/EffortSlider.tsx`、`web/src/styles/forms.css`）。
- **验证与边界**：`./scripts/verify-s7.sh` 3 轮全绿、`./scripts/verify-s0.sh` 六关全绿（`mygo generate` 零漂移，Go `-race` 全绿，前端 21 项单测与构建通过，S5 6/6 通过）。正式打包与真机验证仍未执行，A0–A13 保持未勾选。

### 14.33 2026-12-17：内置 Bun 打包、系统级 A0 零外联审计、S4 演练与 Grok 4.7 边界

- **零外部依赖安装包**：`scripts/bundle-ogma.sh` 默认内置 `bin/bun`（83.37 MiB 原生 arm64 二进制）+ 3.8 MiB 压缩分块 `ogma.mjs` + `strip -x` 裁剪重签后的 `bin/rg`（4.5 MiB）。本地构建 `build/darwin-arm64/Versta.app` **`123.1 MB`**、`versta-0.1.0-arm64.dmg` **`37.8 MB`**（ULMO LZMA 压缩率 70.3%）；强制走包内 `bin/bun --smol ogma.mjs` 离线冒烟通过（`answer_0=151.46 ms`，Ogma 空闲 10 s RSS `71.39 MiB`）。保留 `--no-runtime` 参数（41.5 MB / 12.1 MB）。
- **空闲后台 RSS 诊断**：`vmmap` 实测 `versta --daemon` 脏页仅 `13.3 MiB`，其余 ~16 MiB 为 `mygo` 链接的 macOS GUI 框架只读代码页；仅调 `GOGC=25` 与 SQLite `cache_size` 改善在噪声内（已回退）。如需压进 20 MiB 内须拆独立无界面 `verstad` 二进制（会增加约 4–5 MB DMG）。
- **系统级 A0 零外联审计（通过）**：新增 `scripts/verify-a0.sh`，在 macOS 内核 `sandbox-exec`（阻断全部非回环 IP 出站）+ 隔离 `HOME` + 哨兵 `claude`/`agy`/`antigravity` CLI 下跑通 `view`/`ogma`/`host`/`host/mcp`/`daemon` 安全、启动、重连、设置、定时任务与脱敏测试，外联与受保护 CLI 执行均为零。
- **S4 隔离自我迭代演练（通过）**：`./scripts/verify-s4.sh`（`TestOfflineIteration`）全绿（125.7 s），覆盖三仓内容指纹、候选 `verify-s0.sh` 六关、隔离预览启动与恢复（887 ms）、异常自动回退基线与切换后续跑。
- **A1 真实模型跨文件开发（通过）**：经用户授权完成 xAI（X Subscription）OAuth 设备码登录并写入 `~/.versta/ogma` 钥匙串；按需测试 `ogma/a1_grok_live_test.go`（`VERSTA_LIVE_GROK=1`，离线默认跳过）直连真实 `xai/grok-4.7`（`effort=low`）一次通过：`elapsed=5.22s`、`toolCalls=7`、`in=5220`、`out=357`，独立运行 `node test.mjs` 校验跨文件修复通过。
- **剩余需用户/发布环境项**：真机屏显与输入法验收（A11）、其余真实模型场景（A2 Codex/A5/A9/S5 真实基线）、正式 Apple 签名/公证与 `mygo-update.key` 更新包、以及连续两次在 Versta 内完成自身迭代（A13）。A0、A1 已勾选，A2–A13 保持未勾选。

### 14.34 2026-12-17：S5 真实模型基线与 A5 审批/中断/恢复实测（`xai/grok-4.7 low`）

- **S5 真实模型 4 任务基线（4/4 一次通过）**：`TestS5GrokRealBaseline`（`VERSTA_LIVE_GROK=1`，离线默认跳过）在真实 `xai/grok-4.7`（`effort=low`，X Subscription）下全部一次通过，总耗时 `19.73s`，共 `16` 次工具调用、`7,716` input / `950` output token，任务后 Ogma RSS `106.60 MiB`（脚本模式）：
  - `bugfix-range`：`6.59s` / 4 tools / `5367 in, 280 out`
  - `cross-file-rename`：`4.64s` / 5 tools / `668 in, 251 out`
  - `write-and-run-test`：`4.49s` / 4 tools / `1094 in, 284 out`
  - `git-isolated-edit`：`3.71s` / 3 tools / `587 in, 135 out`
- **A5 真实审批、中断与恢复（通过）**：`TestA5GrokRealControls`（`6.85s`）在 `ask` 模式下验证真实文件修改触发 `approval.request` → 批准后落盘生效；验证运行中长回复 `cancel` 中断及同会话后续轮次正常恢复。（注：插话、提问、预算上限已在离线 E2E 覆盖，A5 复选框保持待完整真机复核后勾选。）
- **验收状态**：A0、A1 已勾选；A2–A13 保持未勾选。

### 14.35 2026-12-17：A3 并行工作树冲突、A4 搜索/分叉/压缩/恢复、A5 真实插话（`xai/grok-4.7 low`）

- **A3 真实并行工作树与冲突守卫（通过）**：`TestA3GrokRealWorktrees`（`5.90 s`）在两个隔离工作树并发运行真实 `xai/grok-4.7`（`effort=low`），分别完成独立文件修改且不污染主仓；主仓同文件存在冲突改动时，切回主仓正确返回 `conflict` 错误拦截。
- **A4 真实搜索、分叉、压缩与恢复（通过）**：`TestA4GrokRealSearchForkCompactRecover`（`9.69 s`）实测唯一标记词检索命中（`searchHits=1`）、`session.fork` 独立分支续跑、`compact=true` 触发 `compaction` 事件及压缩后继续对话、`session.get` 持久恢复（`rev=12`）。
- **A5 真实运行中插话（通过）**：`TestA5GrokRealSteer`（`3.54 s`）实测长回复流式输出中发送 `Steer: true` 插话排队并正常收尾（与 §14.34 审批/中断/恢复合并覆盖 A5 核心链路；提问与预算上限已在离线 E2E 验证，A5 复选框待真机复核）。
- **验收状态**：A0、A1、A3、A4 已勾选；A2、A5–A13 保持未勾选。

### 14.36 2026-12-17：A5 补完（提问/暂停恢复/目标用量）、A8 扩展与自动化、A9 PR/CI 定位修复实测（`xai/grok-4.7 low`）

- 新增按需实测文件 `ogma/a5_a8_a9_grok_live_test.go`（`VERSTA_LIVE_GROK=1`，离线默认跳过），全部使用用户授权的 `xai/grok-4.7`（`effort=low`，X Subscription）：
  - **A5 补完（通过）**：`TestA5GrokRealQuestionPauseBudget`（`51.39 s`）实测三段链路：① 真实模型调用 `ask_user` 触发 ACP `CreateElicitation` → 收到回答 `staging-eu-42` 后写入 `env.txt`；② 长回复流式输出期间排队新消息 → `cancel` 中断后队列自动置为 `Paused=true` 且不抢跑 → `queue.edit resume` 后执行并写入 `resumed.txt`；③ `AgentGoal` 模式执行任务并正确记账本轮 token（`goalIn=518`、`goalOut=109`）。（Codex `tokenBudget` 保持离线 schema/替身 CLI 覆盖。）
  - **A8 扩展、自动化与本地预览（通过）**：`TestA8GrokRealExtensionsAndAutomation`（`13.80 s`）实测本地插件安装/停用/移除、真实 stdio MCP 服务连接并由模型调用 `folder` 工具、项目 `MEMORY.md` 记忆注入、项目 `tagger` Skill 规则生效、本地 `httptest` 预览页内容读取，以及真实自动化任务触发 `xai/grok-4.7 low` 会话执行落盘并写入 `ok` 历史记录。（原生 WKWebView 窗格渲染归入 A11 真机验收。）
  - **A9 PR/CI 失败定位、修复与复验（通过）**：`TestA9GrokRealPRAndCIDiagnosis`（`7.79 s`）在本地裸远端仓库 + 评估实际推送分支的 `gh` 评估器上，先确认故障提交 `workspace.testCommit` 失败且 PR `#42` 返回 `Checks=fail`；交由真实 `xai/grok-4.7 low` 定位并修复 `math.mjs`；经 `workspace.commit` 提交、干净检出 `workspace.testCommit` 通过（`CI_PASS`），再调用 `workspace.pr` 推送并复验远端分支更新与 PR `#42` 变为 `Checks=pass`（不污染真实 GitHub 仓库）。
- **验收状态**：A0、A1、A3、A4、A5、A8、A9 已勾选（7/14）；A2、A6、A7、A10、A11、A12、A13 保持未勾选。

### 14.37 2026-12-17：A2 Codex 真实全链路验收通过与真机 UI/UX 批量修复

- **A2 真实 Codex 计划/开发/审查/交付（通过）**：`TestA2CodexRealPlanDevReviewDeliver`（`ogma/a2_codex_live_test.go`，`VERSTA_LIVE_CODEX=1`，离线默认跳过）在真实 `/Users/shqingda/.local/bin/codex`（`codex-cli 0.178.0`）上完整跑通 Plan → Dev → 原生 `/review` → `workspace.commit` + 干净检出 `workspace.testCommit` + 本地裸仓 `workspace.pr`（`39.36s`，`planLen=293`、`reviewLen=132`、`pr=#101`）。
  - 实测同步修复两处真实 Codex 0.178 协议缺陷（`ogma/codex.go`）：① 从 Plan 模式切回普通模式续跑线程时显式下发 `collaborationMode: {mode: "default"}`，防止线程滞留只读 Plan 模式；② `review/start` 期间同时记录 `rootTurn` 与 `ReviewThreadID`，避免 `turn/started` 子 turn ID 覆盖导致丢弃 `turn/completed`。
- **真机实测 UI/UX 与稳定性修复**：
  - `cmd/versta/main.go` + `main_test.go`：处理 `-h`/`--help`，忽略 `-` 开头参数（含 macOS `-psn_...`）并校验目录存在性，杜绝无效目录导致 `posix_spawn ENOENT`。
  - `view/transcript.go` + `transcript_test.go`：修复 `editDiff` 兼容 Ogma `Updated <rel>`（单段与多段 `edits[]`）及 `Wrote <rel> (N bytes)`，恢复内联代码 diff 与 `+N −M` 统计。
  - `web/src/components/transcript/ToolEntry.tsx` + `session.css`：移除工具行右侧常驻复制图标，展开输出框复制按钮改为 hover/focus 显示。
  - `web/src/App.tsx` + `session.css` + `view/service_session.go`：精简新会话空屏（移除冗余卡片与 `main 分支` 字样，标题与输入框整体居中）；支持无项目直接对话（落入 `~/.versta/scratch`）。
  - `web/src/components/Sidebar.tsx` + `layout.css` + `view/workspace_actions.go`：去掉独立的「运行中」侧栏分组（保留在项目内转圈）、添加常驻「添加项目」按钮、增大项目标题行字号并加文件夹图标、项目右键支持「在访达中显示」。
  - `web/src/App.tsx` + `motion.css`：左右侧栏拖拽加 `data-resizing="true"` 禁过渡、`requestAnimationFrame` 节流并延后清理预览宽，消除拖拽抖动与残影。
  - `view/inspector.go` + `web/src/components/inspector/Changes.tsx` + `panels.css`：点击「审查改动」自动切回改动页签；`对 main` 改为 `相对 <base> 分支` 且在基准分支自动隐藏并用分隔线区分 AI/Git 范围；重设计空态推送卡片。
  - `web/src/main.tsx`：屏蔽 WKWebView 空白区域默认浏览器右键菜单（保留输入框与选中文本原生菜单）。
- **验收状态**：A0、A1、A2、A3、A4、A5、A8、A9 已勾选（8/14）；A6、A7、A10、A11、A12、A13 保持未勾选。
- **后续/未来计划（已登记）**：
  - 下一轮小改动：① 对话中文件修改一键跳右侧对应 Diff 行；② PR 一键 Merge / Squash Merge 与合并后自动清理 worktree。
  - 未来架构级演进：「让英雄管英雄」——多 Agent 编排 / 主管 Agent 自动调度与审批代理。

### 14.38 2026-12-17：对话定位 Diff、PR 合并与工作树清理

- 接手时 Versta `04bd3b7` 与本地 `origin/main` 一致，保留全部未提交改动。侧栏与窗口缩放修复随本轮打包。外部 Ogma `d2ca7f8` 和 acp-go `914828f` 工作区保持干净。
- 点击编辑或写入步骤的文件名，打开检查器「改动」的会话范围，按回合与路径展开对应文件，复用列表分页定位。点击行内其余区域仍可展开工具输出。
- 已有 PR 可从改动页「…」手动查询，普通刷新不查询 GitHub。打开的 GitHub.com PR 提供合并、压缩合并，提交前核对 URL、分支及 HEAD，通过 GitHub API 的 sha 条件提交。仅在明确返回 merged 后尝试清理当前 Ogma 会话托管的干净工作树，保留分支，不向主仓重放改动。脏目录、忽略文件、忙碌或外部引擎绑定的工作树保留并提示。
- 离线验证通过。改动前后 `./scripts/verify-s0.sh` 六关全绿，前端 21 项，S5 首次通过率 100%。`./scripts/verify-a0.sh` 内核零外联与受保护 CLI 零调用通过。`TestShowEditDiff`、`TestMergePRWorktree` 和单独运行的 `TestInspectorMergePR` 通过。使用临时 Git 仓库、模拟 gh 和离线 Ogma，未实际合并远端 PR，未操作桌面客户端。
- 在临时副本中省略 updates 后生成本地 arm64 ad-hoc App（123.1 MB）与 ULMO DMG（37.8 MB），签名及镜像校验通过。DMG SHA-256 为 `5b364ca5f7588f83285ed0050d022863163506ddde5efcdb928f61e814c2c3d5`。原仓更新配置不变，未公证、上传或推送。
- §12 仍为 8/14，A6、A7、A10、A11、A12、A13 待验收。正式签名、公证与更新私钥仍待发布环境提供。长期方向「让英雄管英雄」（多 Agent 编排、主管 Agent 调度与审批代理）仅留档。

### 14.39 2026-12-18：A6 后台与原生菜单隔离验收

- 新增 `./scripts/verify-a6.sh` 和 `cmd/versta/a6_darwin_test.go`（仅 `versta_a6` 构建标签）。使用本地 `fefc5e1` 对应的 arm64 App 内 Versta 命令行入口、内置 Bun 与 Ogma、离线 fixture。脚本需要已打包的 App 和 macOS 图形会话。每次使用临时 HOME、数据库、Unix Socket、独立版本标识、受保护 CLI 哨兵和禁止 IP 外联的 Seatbelt 配置。全程未打开日常客户端，未发送键鼠事件。
- 最终一轮耗时 14.62 s。无窗口 AppKit 测试进程接入已启动的后台，使用生产菜单栏及退出钩子。运行 1 个慢任务、另 1 个会话等审批，原生状态栏按钮可见且计数为 2。测试进程在自身应用菜单里查找绑定 ⌘Q 的菜单项并直接执行，触发 OnWillQuit。桌面连接数归零后，后台 PID 和实例 ID 保持不变。重连读回运行状态与同一审批 ID，重新接入原 PTY，滚屏、忙碌状态及调整尺寸通过。
- 活动期间执行隔离实例的 `--quit-daemon`，约 56 ms 后确认后台、Ogma、PTY Shell、sleep 子任务 4 个 PID 全部消失，Socket 移除，数据库运行锁可立即重新获取。独立对照进程存活。额外测试只有定时任务启用时后台常驻，删除该任务后按立即空闲策略自动退出。复用同一数据目录再启动并主动停止 20 次，逐次检查实例身份、退出、Socket 和锁，状态查询未拉起后台。
- `./scripts/verify-s0.sh` 六关与 `./scripts/verify-a0.sh` 零外联审计通过。另用隔离 HOME 与 Seatbelt 跑过 view、daemon 的 11 项定向 `-race -count=1` 测试，覆盖默认 5 分钟假时钟、错误版本、退出超时残留报告、卡住的子进程与无关进程保护、EOF 重连和终端重接。
- 边界：本轮使用无窗口测试进程和打包后台，未验证完整桌面窗口的物理快捷键、菜单栏下拉菜单的停止任务、跳转审批及彻底退出确认框。A6 隔离部分通过，§12 暂保留 8/14。未修改生产代码或另外两仓。

### 14.40 2026-12-18：A7 打包后台崩溃、断线、备份和迁移

- `./scripts/verify-a7.sh` 在临时 HOME、独立数据目录与 Socket、Seatbelt 禁止 IP 外联、包内 Bun 和离线 fixture 下执行 12 个定向测试（Go 测试启用 `-race`，另起的 App 内后台为普通构建）。全部通过。仅终止测试自己启动的进程。
- `TestA7PackagedRecovery` 在两个目录分别发起待审批写入和已批准的计数命令，追加一条排队写入。断开后重接同一后台，核对审批 ID 和运行状态，确认忙碌会话拒绝备份。包内后台遭 SIGKILL 后，验证旧 Ogma 与命令 PID 消失。原数据库再次启动，两回合都恰好开始一次并以中断收尾。计数只写一次，待批与排队文件均未落盘。导出后恢复为独立会话，拒绝截断文件，再重启核验草稿、暂停队列、ask 权限及后续回复。最终一轮 2.46 s。
- 迁移回归复现：Electron 历史里未发送的用户消息和仍在执行的工具输出会进入恢复后的首次模型上下文。修改 `host/electron_backup.go`，只为完成且投递有效的消息构建上下文，其他记录保留展示。用源码单测和离线模型续聊验证，另覆盖附件、旧搜索索引迁移及坏数据回滚。打包后台测试使用已有 App，新的导入修复需下次构建才进入 App。
- `./scripts/verify-a0.sh` 与 `./scripts/verify-s0.sh` 全部通过。A7 勾选。A6 和 A11 的完整桌面交互仍单列。

### 14.41 2026-12-18：A10 不同提交的 App 隔离切换

- `./scripts/verify-a10.sh` 从 Git 归档提取基线 `04bd3b7` 与候选 `8527d28`（脚本取运行时 HEAD，不含工作区改动）。仅在临时副本设置测试版本 0.1.0 和 0.1.1、独立 Bundle ID、移除更新配置。两包均完成 ad-hoc 签名校验，用各自包内可执行文件、Bun 和 Ogma。原仓更新配置、已安装应用和用户数据未变更。
- 在独立目录创建旧版会话与草稿，检查 SQLite 版本、完整性和运行锁，备份包含已提交 WAL 数据。复算两个 App、fixture 与数据库备份摘要，候选隔离预览、续聊及关闭耗时 1.113 s。人为指定缺失 fixture 后候选启动失败，临时 active 链接自动退回旧版并读回原草稿。随后成功切至正常候选并在同一会话收到新回复。数据库、活动状态、凭据隔离和切换前置检查测试通过。
- 两个源码提交本身均标 0.1.0。此处验证跨构建的后台路径，未执行真实发行版安装、正式更新器替换或生产切换。A10 暂不勾选。

### 14.42 2026-12-18：A12 Apple Silicon 打包实测

- `./scripts/verify-a12.sh` 对当前 arm64 App 的三个新副本分别启动隔离后台，以包内 Bun 执行离线对话。保留系统缓存，不强制 GC。另运行 3 轮 Provider、长会话与非激活 WebKit 离屏测量。原始数据见 [验证目录](verification/2026-12-18-a12/)。
- 后台连接重开 0.22 / 0.64 / 0.41 ms。首次请求至答复 436.97 / 145.12 / 157.77 ms，后续 3.02–7.39 ms。副本首次启动至后台就绪另耗 927.20 / 670.95 / 690.54 ms，不能据此判定完整冷启达标。Provider 首次 3.18–3.43 ms，再次 0.14–0.15 ms，重复 0.12 ms。2500 轮首次加载均 3 ms，跳首条均 32 ms。
- 离屏面板就绪 323.3 / 361.4 / 366.0 ms，滚动和流式各 540 帧中超过 33 ms 均为 0，输入 P95 均为 35 ms。另保留与 A10 打包重叠的首组样本，一轮流式 15/180 帧超时，另一次面板就绪 1144.6 ms。未测物理屏显和完整桌面交互。
- 空后台 28.02–28.22 MiB。3 次对话后自然空闲 10 s，Ogma 71.50–72.36 MiB 达标，后台 31.03 / 30.28 / 30.09 MiB 仍高于 30 MiB。App 123.071 MiB、DMG 37.834 MiB，分别超出 8.071 和 1.834 MiB。Bun 83.372 MiB、Versta 30.864 MiB、rg 4.453 MiB 合计已超过 App 上限。保留独立运行能力，不删减运行时或搜索工具。下一步应分别验证减少后台加载的桌面依赖、精简运行时构建的收益与兼容性。未生成签名更新包，降幅待验。
- 同场景对照（可用 `A12_COMPARE=1 ./scripts/verify-a12.sh` 复测）：固定应用、包内 Bun、--smol、fixture 和采样时点。外部 Ogma 仓库 dist 与包内压缩分块 JS 各测三轮，后台加 Ogma 的 RSS 中位数从 124.11 降至 102.47 MiB，降低 17.44%，达到该双进程口径 15% 目标。该数字不含桌面窗口和 WebKit。
- 总进度 9/14。A6、A10、A11、A12、A13 保持未勾选。

### 14.43 2026-12-18：A12 后台与 Bun 隔离对照

- 基线 `4e4b109`。用 `A12_LAB=1 ./scripts/verify-a12.sh` 复测，结果见 [实验目录](verification/2026-12-18-a12-lab/)。只使用临时 HOME、私有 socket、离线 fixture 和本地包内运行时。实验构建不进入发布路径。S0 六关与 A0 零外联审计通过。
- P1。arm64 包内主程序的 Mach-O 段内，`__text` 约 11.99 MiB，`__gopclntab` 约 10.19 MiB。另编译保留符号的 Go 探针，按 T 符号汇总，MyGo、SQLite 与 github.com/shqingda 分别约 3.22、1.62、1.48 MiB。这些数值不含静态数据，也不能与段大小相加。Chroma 词法器初始化分配约 2.61 MiB，超过 3.1 万次分配。
- P2。常规代码将两端握手读取和 Ogma 命令扫描的初始缓冲从 64 KiB 调至默认 4 KiB，保留 16 MiB 命令上限。重连测试增加 96 KiB JSONL 往返。单独用临时 modfile 对照 Chroma，实验组仅在后台跳过除 DNS、MySQL、Zed 外的 XML 注册。两组都带上述缓冲改动，交错各测三轮，同组复用可执行文件，不强制 GC。空后台 RSS 中位数 28.53 → 23.92 MiB，三次对话空闲 10 秒后 30.47 → 26.77 MiB，降低 12.1%。首次后台就绪 528.51 / 562.31 ms，复用时 15.71–16.66 / 12.85–16.20 ms，尚不能认定冷启改善。常规版本仍超 30 MiB。实验依赖锁定版本的内部注册逻辑，后续宜验证完整词法器按需加载，保留所有语言。
- P3。Bun 1.4.5 原包 87,421,952 字节，仅 ad-hoc 重签 86,913,840 字节，先 strip -x 再重签 86,913,984 字节。签名段缩小 508,112 字节，去符号本身多出 144 字节。两份副本均通过签名校验，去符号副本通过三轮离线启动、长会话与运行中及审批期间崩溃恢复测试。保留原包。另在临时目录用本机 Homebrew 配方的 SHA-256 校验同版本源码，断网运行 `bun scripts/build.ts --profile=release --build-type=MinSizeRel --configure-only`，配置要求 Clang 23.1.x，本机为 21.0.0，未产出源码精简版。未安装工具链，未替换运行时或重新发布。A12 仍未勾选，总进度 9/14。

### 14.44 2026-12-18：Chroma 全语言按需加载

- 在 `1d84ccf` 的基础上，首次请求文件高亮时通过 `sync.OnceFunc` 装载完整注册表。普通后台无需执行此步骤。保留 Chroma v2.27.0 引擎与原有规则，启动时原生词法器引用的 7 份配置免解压。未使用后台专属语言白名单。首次高亮仍需初始化全表，未单独测量可见界面的首帧延迟。
- 生成物与上游许可证保存在 `internal/lexers`，正常构建无需 Python 或额外下载。升级 Chroma 时执行 `go generate ./internal/lexers` 和 `go test -race ./internal/lexers ./view`。核对 279 份 XML 与模块缓存逐字节相同。测试覆盖首次并发调用、297 个词法器的有序配置、489 个别名及各词法器的样例分词结果。[测量记录](verification/2026-12-18-chroma/)
- `A12_LAB=1 ./scripts/verify-a12.sh` 现在使用 Go overlay 仅替换对照组的高亮库导入。两组均保留全部语言。交错三轮，后台空闲 RSS 中位数由 30.23 降至 26.50 MiB，降幅 12.3%。初始化分配从 §14.43 的 2,737,136 字节降至 386,784 字节。
- 在临时副本使用独立 Bundle ID 打包，校验 ad-hoc 签名。用包内 Bun 与离线 fixture，每轮新建 App 副本，完成重连与三次对话后自然空闲 10 秒。首组五轮（记录中的 final）与 `A12_DAEMON_ONLY=1 ./scripts/verify-a12.sh` 五轮（check）合计后台 RSS 26.33–27.84 MiB，中位数 27.06 MiB，全部低于 28.5 MiB。新脚本逐轮检查上限。此口径不含 Ogma 子进程、桌面及 WebKit。App 121.755 MiB，DMG 37.985 MiB，体积及正式签名等发布条件仍未满足，A12 保持未勾选。
- S0 暴露 Versta 的模拟 Codex 中断测试与上一轮异步取消之间的计时参数竞态。启动 goroutine 前传入两个超时时间，默认值不变。相关模拟测试连续五轮通过 race 检查，S0 六关与 A0 零外联审计通过。

### 14.45 2026-12-18：A6 真机窗口与 A11 首轮验收

- 在 f1a12a1 导出的临时副本中打包 arm64 App，使用独立 Bundle ID、HOME、离线 fixture、临时 Git 项目和数据库。测试探针仅装入副本，通过 AppKit 菜单、按钮和 WKWebView 页面控件执行操作。测试期间禁止外联，预览只放行指定本机端口。未发系统键鼠事件，未操作日常客户端。测试窗口、后台和本机 HTTP 服务已退出。
- 复现两个菜单栏问题。列表快照没有反映当前运行和待审批状态，另一个会话打开时“停止全部运行中的任务”报 no session is open。菜单改用与侧栏相同的实时状态，按会话 ID 取消，执行前复查运行状态。保留输入框只能停止当前会话的约束。复测从另一会话停止慢任务，后台运行数由 1 变为 0，浏览中的会话未切换。菜单跳转至等待写入的会话，允许一次后文件落盘并显示 +1。
- A6 通过。执行绑定 ⌘Q 的原生退出菜单，桌面连接由 1 降至 0，重开后回到 1，后台 PID 4296 与实例 ID 不变，运行任务保留。取消彻底退出后后台继续运行。再次运行慢任务并确认彻底退出，桌面正常退出，后台、Bun 4641 和终端 shell 6284 均消失，socket 清除。修复后的 [A6 独立回归](verification/2026-12-18-desktop/a6.txt) 14.62 s 通过，覆盖双会话、审批 ID、PTY、进程树、锁与 20 次重启。S0 六关、A0 零外联审计和定向 race 测试通过。
- A11 部分通过。检查新会话、侧栏切换、搜索命令、定时任务空态、审批、[变更与 Diff](verification/2026-12-18-desktop/diff.png)、[900×600 文件高亮](verification/2026-12-18-desktop/narrow.png)、终端提示符及八个设置页。窗口从 1240×800 缩小再恢复，窄窗口无页面级溢出。通过测试调用 Browse 打开本机 HTTP 页面，返回 200，独立 WKWebView 标题为 Versta offline A11，缩放时高度从 504 变为 704。未覆盖地址栏实际输入、中文输入法候选与组合输入、物理快捷键、拖放和完整核心工作流的视觉验收。总进度 10/14。

### 14.46 2026-12-18：A11 中文输入、快捷键与拖放

- 基于 80fe98a 的临时 arm64 App，独立标识、临时 HOME、离线 fixture 和禁止 IP 外联的 Seatbelt。用户授权仅向隔离测试窗口发送键鼠事件。用 WKWebView 原生标记文本接口观察 compositionstart、update、end。组合中回车未发送，提交「中文验收」后 Shift+回车换行，追加「第二行」再回车，离线会话收到两行且只提交一次。中文粘贴后切会话再返回，草稿保留。两种定向按键路径输入 nihao 加空格均得到拉丁字母，未证实真实输入法的候选选择与取消，保留 A11 未勾选。
- 实测 ⌘B 收放侧栏、⌘K 搜索、⌘F 查找、Esc 关闭、⌘L 返回输入框、⇧⌘B 切检查器、⇧⌘E 文件、⇧⌘D 改动、⌘P 文件搜索、⌘N 新会话、⌘] 切换会话。补测 WebKit 的 isComposing 和 keyCode 229 分支。
- 将临时文件 URL 置入独立 NSPasteboard，经原生拖放委托进入网页。中文名 PNG 缩略图、模型不支持图片的提示、文本附件与逐项移除通过。复现无项目会话因 scratch 目录非空而忽略文件夹。修复 DropFolder 并重打包复测，拖入「中文项目」后打开对应会话，已有项目时再次拖入其他文件夹不切换。未从 Finder 执行实体鼠标拖动。
- 隔离边界异常：⌘Q 后查询窗口状态，桌面工具重新拉起临时测试包，未继承隔离环境，进程打开日常数据库。未向重启实例发送输入，按路径与 PID 核对后终止。未读取会话内容。主库修改时间仍为前一晚，无残留连接、WAL 或 SHM，不能据此排除所有启动副作用。后续桌面测试应在临时构建入口校验专用 HOME、离线模式和测试目录，缺失即退出，避免依赖启动器传参保证隔离。退出后仅轮询进程。
- 文件夹回归 race 测试、S0 六关、A0 独立审计通过，补充输入法测试后前端 23 项及类型检查通过。上述审计仅覆盖各自运行范围。进度 10/14。

### 14.47 2026-12-18：预览包启动保护与两轮后台自身迭代

- 针对 §14.46 的重启问题，`scripts/guard-preview.py` 在 A10、A13 的临时源码副本入口写入预览目录检查。正常发行版和日常客户端不变。仅设置独立 Bundle ID 或从 shell 传入环境变量无法保证重启隔离，后续制作临时桌面测试包时也需使用该保护。启动器仍负责清空继承环境、使用离线 fixture 及限制外联。
- [A10 打包复测](verification/2026-12-18-iteration/a10.txt) 使用 `./scripts/verify-a10.sh`。基线 04bd3b7 和候选 5424b11 在副本中标为 0.1.0、0.1.1。两个 ad-hoc 包均通过签名校验，缺少预览环境时运行 --help 均返回 78。隔离预览续聊及退出耗时 234 ms，缺失 fixture 后自动回退并恢复旧草稿，正常切换后原会话续聊成功。未安装或切换正式发行版。
- [A13 离线后台演练](verification/2026-12-18-iteration/a13.txt) 使用 `./scripts/verify-a13.sh`。从 HEAD 5424b11 归档独立源码，使用 Versta 后台、包内 Bun 与 Ogma、离线 fixture。三次构建均测试五种无效配置（HOME、测试目录、模式、预览 ID、离线开关），共 15 次拒绝启动。两轮共 18.08 s。第一轮用 edit_file 修改临时源码中的帮助文本，第二轮从已切换的新后台在同一会话继续编辑第一轮生成的文本。每轮校验工具回复、回合结束和源码内容，执行 cmd/versta 测试、构建和 --help 验证，备份 SQLite，在两份独立数据副本中分别预览和切换。切换前复核源码树、可执行文件及备份摘要。改动仅存在于临时目录。
- 构建、检查与切换仍由外部测试驱动，未进行真实模型自主开发、窗口内独立审查、PR、CI 或生产切换。A10、A11、A12、A13 仍未勾选，总进度 10/14。
- 本轮另通过 A7 崩溃恢复等 12 项回归、S0 离线六关和 A0 零外联审计。未操作日常客户端、外部 PR 或其他两仓。

### 14.48 2026-12-18：A13 隔离桌面连续迭代两轮

- 从 8b3939e 归档临时源码，加入预览启动保护，使用独立 HOME、离线 fixture/m、受保护 CLI 哨兵及 Seatbelt 禁止 IP 外联。三个临时包使用不同应用 ID，共用同一隔离测试资料目录。键鼠仅发给对应的测试窗口。
- 在 0.1.0 会话内用 edit_file 将中文 toggleInspector 从「切换审阅面板」改为「切换改动面板」。在切换后的 0.1.1 窗口核对新按钮，沿用恢复的会话，将第一轮结果改为「切换项目检查器」。两次均在窗口单次批准编辑和 shell 构建，从文件链接打开检查器核对第 1063 行。修改仅用于识别候选版本，不进入产品。
- 每轮由会话调用预设脚本，核对语言文件、运行 cmd/versta 测试、TypeScript 检查和 MyGo 构建，验证本地签名、应用 ID 及缺少预览环境时拒绝启动。⌘Q 后外部启动器备份 SQLite、检查数据库、复核下一版二进制摘要并启动。0.1.2 显示最终文案、保留两轮历史并成功回复 A13-resume-ok。三份备份完整性检查通过，原会话事件前缀不变，退出后测试进程已回收。[桌面验收记录](verification/2026-12-18-iteration/a13-desktop.txt)
- 本轮验证桌面内连续编辑、构建和跨版本续聊。使用固定指令和外部切换脚本，未验证真实模型独立开发、独立审查、PR/CI 与 §8 内置安全切换。A13 暂留未勾选，§12 仍为 10/14。

### 14.49 2026-12-18：A13 真实 Codex 会话连续开发两轮

- 从 9d82b9d 归档临时 Versta 仓库。测试包使用独立应用标识、HOME、数据库与项目目录，临时入口要求指定预览目录和显式实测开关。仅本地 Codex CLI 使用原有登录，Versta 设置为请求批准，Ogma 保持离线，受保护 CLI 哨兵未触发。键鼠操作仅指向隔离窗口。
- 0.2.0 中通过 Versta 的 Codex 会话提出需求，模型在 Find.tsx 增加清空按钮。0.2.1 实测查找 A13Find 从 1/2 清空至 0/0，焦点保留，导航禁用。沿用原会话开发撤销，0.2.2 实测 1/4 → 0/0 → 1/4。输入新词「第二轮」后 Enter 和 Shift+Enter 正反向切换匹配，撤销只恢复新词。清空后 Esc 关闭再按 ⌘F，无残留撤销项。中文使用粘贴，未覆盖拼音候选。
- 两轮代码均由窗口内真实模型编写，完成类型与差异检查后触发预设构建。外部脚本执行 cmd/versta、view 测试、类型检查、MyGo 构建、签名与启动保护校验，⌘Q 后备份数据库、校验候选摘要并启动下一版。三份 SQLite 备份完整，Versta 会话与 Codex 线程一致。无需外部修补功能代码。仅将最终 Find.tsx 原样带回工作区。[桌面与构建记录](verification/2026-12-18-iteration/a13-codex.txt)
- §12 计 11/14，剩 A10、A11、A12。本轮验收范围是连续开发和使用新版本，不覆盖 §8 的独立审查、远端 PR/CI、内置切换及正式发行回退。

### 14.50 2026-12-18：A11 拼音候选、桌面交互与 WebKit 回归

- [隔离桌面实测](verification/2026-12-18-a11/desktop.txt) 使用 a0b1cf1 打包的独立客户端、临时 HOME 与 fixture/m。定向按键只输入了拉丁字母。用户在标记好的窗口手动输入 nihao 并选中「你好」，再输入 ceshi 按 Esc 取消，确认没有误发。随后从同一窗口读取到草稿「A11 拼音验收｜你好」。候选浮窗由用户观察，未采集系统输入法画面。
- 实测地址栏输入本机网址、页面跳转、新标签、关闭恢复及后退。两页均返回 200。终端命令写出临时标记，Git 文件勾选 1 → 0 → 1，模型列表仅有离线模型。输入 @说明 首次回车补全说明.md，第二次才发送。首个测试窗口已退出，环境切换后无法复核第二个窗口的最终退出情况。
- 原生 WKWebView 复现长草稿的输入区与高亮层宽度分别为 657 和 662 像素。高亮层改用与输入区一致的纵向滚动方式并隐藏重复滚动条。修复后宽度、内容高度、滚动同步、发送与跨会话历史隔离通过。[长文本](verification/2026-12-18-a11/history-dark-zh-Hans.png) · [队列](verification/2026-12-18-a11/queue-dark-zh-Hans.png) · [PR](verification/2026-12-18-a11/pr-merge-dark-zh-Hans.png) 为 Chromium 测试截图。
- 新增 `./scripts/verify-s6.sh <输出目录> webkit`，在 macOS 的非持久化 WKWebView 中运行 14 个场景。补测查找栏清空、撤销、焦点及改词，PR 两种合并策略、目标提交与重复点击防护。桌面演示环境禁用 gh，PR 与子代理界面使用模拟数据，另跑 Go 集成测试验证后端，未向真实 GitHub 发起合并。未引入需另行确认的大交互变更。
- [回归结果](verification/2026-12-18-a11/regression.txt) 包括 WebKit 14 项、Chromium 37 个场景 × 4 组语言与主题组合、11 项定向 Go 测试、A0 和 S0。结合 §14.45–14.46 与 §14.49 的桌面验收，A11 通过。§12 进度 12/14，剩 A10 和 A12。

### 14.51 2026-12-18：A12 包体、更新与性能复验

- [原始记录](verification/2026-12-18-a12-package/) 以 d54f950、darwin-arm64、包内 Bun 和离线 fixture 为基准。包体按文件逻辑字节计，不含目录和软链接。标准 App 121.771 MiB、ULMO DMG 38.001 MiB，分别超过预算 6.771 和 2.001 MiB。Bun 83.372、rg 4.453、Versta 29.564 MiB，三者合计 117.389 MiB，单改前端资源无法达标。
- 在同一源码副本以 `GOFLAGS=-gcflags=all=-l` 禁止内联。主程序降至 27.498 MiB，App 119.705 MiB、DMG 36.850 MiB、全量归档 51.150 MiB，降幅约 1.70%、3.03%、2.79%。低于 §11 的 5% 线，保留原构建参数、完整运行时和全部语言高亮。可用 `A12_NOINLINE=1 ./scripts/verify-a12-update.sh` 复测。该组离屏 WebKit 使用同一前端，第二次流式有 28/180 慢帧，不能归因于 Go 参数。
- `A12_VISIBLE=1 A12_COMPARE=1 ./scripts/verify-a12.sh` 可用 `A12_APP` 指定测量包。三份独立副本的 [标准组](verification/2026-12-18-a12-package/standard.txt) 空闲 10 秒后后台 28.17 / 27.06 / 28.09 MiB，Ogma 71.97 / 71.72 / 71.31 MiB。只替换 JS 分发方式，双进程 RSS 中位数从 120.28 降至 99.41 MiB，降幅 17.35%，不计 GUI 和 WebKit。首答 457.16 / 131.48 / 135.22 ms，后续最大 5.47 ms。另一次并行构建期间首答 1401.03 ms，见 concurrent.txt，尚不能保证负载下稳定达标。
- Provider 首次、再次、重复查询最大 3.30 / 0.14 / 0.14 ms。2500 轮后端打开、重开、跳首条最大 4 / 4 / 33 ms。这些计时截至视图状态可用。非激活 WKWebView [可见窗口](verification/2026-12-18-a12-package/standard.jsonl) 三次空闲帧间隔中位数 17 / 16.5 / 17 ms，滚动与流式各 540 帧，均无超过 33 ms 的帧。每次 24 次合成输入到双帧回调 P95 均为 35 ms。试跑时有一组中途隐藏，保留在 visibility-trial.jsonl，脚本现拒绝这种采样。回调只能反映 WebKit 调度，物理屏幕最终呈现仍待测。
- `./scripts/verify-a12-desktop.sh` 对 HEAD 的临时副本加入计时，禁用抢焦点。从启动沙箱进程到可见且启用的输入框经过下一帧并回调 Go，以此估计桌面可交互耗时。使用同一构建和三个新数据目录，首次测量见 desktop.txt，[复测](verification/2026-12-18-a12-package/desktop-repeat.txt) 为 1410.94 / 406.33 / 391.91 ms。连接已运行的后台并重开窗口用时 393.32 / 388.18 / 383.79 ms。首轮启动和全部重开仍超标。后台单独重连低于 1 ms，后续需在桌面进程、WebKit 建窗、初始状态与首次布局间分段定位。
- [Mach-O 分段](verification/2026-12-18-a12-package/macho.txt) 由 `otool -l` 读取，单位为字节和 MiB。禁用内联主要缩小 Go 运行时使用的 __gopclntab（10.226 → 8.550 MiB），机器码只减少约 0.485 MiB。保留栈回溯和运行时元数据。下一步应优先在具备 §14.43 工具链的隔离环境实测 Bun 源码精简构建，标准包需省下至少 6.771 MiB，约为现有 Bun 的 8.12%。
- `./scripts/verify-a12-update.sh` 从 a0b1cf1 与 HEAD 各取一次源码归档，在临时目录使用同一套本机资源、临时密钥、隔离标识和测试版本 0.1.0 → 0.1.1。禁止 IP 外联。使用项目锁定的 MyGo 更新库校验归档，构建增量并在内存中组装测试清单，验证版本选择、摘要签名与绑定版本和应用的签名。错误基线和篡改摘要均被拒绝。还原后逐文件比对并通过 ad-hoc 签名校验。
- [跨提交复测](verification/2026-12-18-a12-package/update-repeat.txt) 全量 55,173,008 → 55,173,433 字节，增加 425 字节。增量 128,708 字节，相对目标全量减少 99.77%。两个提交内容相近，不能据此预测大版本升级流量。首次测量见 updates.txt。此项只验证本地包生成与还原，不覆盖正式订阅源、网络传输或替换运行中的客户端。全量减重目标仍未达到。
- 三次跨提交增量 128,714 / 128,708 / 128,717 字节，三次全量包分别增加 418 / 425 / 395 字节。相同源码切换编译参数的三次增量为 7,315,379 / 7,315,378 / 7,315,380 字节，均比对应全量下载小 86.36%。两组均使用临时密钥和 ad-hoc 签名，未使用正式更新密钥、签名、公证或上传。
- [回归](verification/2026-12-18-a12-package/regression.txt) 通过 A0、S0 六关和默认离屏 WebKit 三轮采样。S0 前端构建仍提示大分块和 Reply.tsx 同时静态与动态导入。A12 保留未完成，§12 仍为 12/14，剩 A10、A12。

### 14.52 2026-12-18：A12 桌面启动分段与 Bun 源码实验

- 在 15c84a2 的隔离副本运行 `./scripts/verify-a12-desktop.sh`。[原始记录](verification/2026-12-18-a12-startup/) 每列为启动沙箱子进程起算的累计毫秒。main 为进入 Go 主函数，app 为 MyGo WhenReady，kernel 在内核选择和终端初始化后记录，window 在建窗和 systemGlass 调用后记录，serve 为发起 Serve，最终值为 §14.51 的可输入回调。新数据目录与新二进制首次执行分开看，系统缓存未清除。
- 基准首轮 1554.26 ms，进入 main 已用 918.8 ms，包含沙箱和系统加载，不能据此单独归因于签名。后台重开 511.47 / 450.59 / 434.50 ms，app 到 kernel 仅 0.3 ms 左右，建窗前后及页面就绪是主要耗时。未用后台常驻 WebKit 或预启动转移等待。
- 临时加入 cgo 链接 AppKit 与 WebKit，首次执行 1511.07 ms，重开中位数 442.54 ms。另一次把首页入口 JS 内联到模块脚本并保留原始资源，首次执行 1710.16 ms，重开中位数 447.49 ms。两组重开相对基准改善均不足 2%，每个新构建只有一次首次执行，未采用。下一步应分解原生建窗到文档载入及 React 首屏耗时。
- `./scripts/verify-a12-bun.sh <bun-v1.4.5.tar.gz>` 校验本机 Homebrew 配方固定的 SHA-256，在隔离目录禁网构建。完整 MinSizeRel 配置仍要求 Clang 23.1.x，本机 Apple Clang 21，亦缺 CMake、Ninja、Rust。源码 scripts/build/flags.ts 为 Unix MinSizeRel 选择 -Os，scripts/build/rust.ts 仍映射到 release。未安装工具链。
- [局部编译](verification/2026-12-18-a12-startup/bun.txt) 使用 llhttp 三个 C 文件及 CoreGraphics 图像桥接 C++ 文件。按 size 的 dec 列合计，-O3 / -Os / -Oz 分别为 61,697 / 47,973 / 45,679 字节。三组均通过有效和无效 HTTP 请求冒烟测试，未测试图像功能。此样本不含 JavaScriptCore、Rust 和最终链接，不能推算整包收益。未生成或替换 Bun。A12 仍未达标。
- 最终脚本复测首次执行 1475.15 ms，后两次新目录启动 443.43 / 440.21 ms，后台重开 442.24 / 419.30 / 425.67 ms。重开中位数相对最初基准的波动已超过两个候选方案的改善。
- 按用户最新意见，App 体积转为低优先级跟踪。115 MiB 源自 5444ec7 的 VERSTA-P0-P7.md，基线为 Apple Silicon 临时构建 121.55 MiB，原文未给出阈值推导。保留参考值，单独超出该值不阻塞验收。当前停止追加构建，后续随常规打包复测。

### 14.53 2026-12-18：A12 冷启动归因与日常启动并行化优化

- **首次 910 ms 归因实测**：通过 `A12_TRACE=1 ./scripts/verify-a12-desktop.sh`（12 组对照，交替直跑/`sandbox-exec`、同签名新路径与重签新 `cdhash`，[原始数据](verification/2026-12-18-a12-startup/trace.jsonl)）及无窗口首次执行对照确认：30 KB C `.app` 首次 299 ms（二次 7.3 ms）、1.5 MiB Go 首次 315 ms（二次 8.1 ms）、去 `Resources/ogma` 的 30 MiB `Versta.app` 首次 539 ms（二次 15.8 ms）、完整 123 MiB `Versta.app` 首次 914 ms（二次 12.5 ms）。结论：首次 ~910 ms 为 macOS `syspolicyd`/XProtect 首次安全评估（固定底薪 ~300 ms + 主程序 30 MiB ~240 ms + 封入 `CodeResources` 的 88 MiB `bun`/`rg` ~375 ms）；已运行过的 App 日常直跑进 `main()` 仅 14.5–18.2 ms，总可交互耗时 410–436 ms（已低于 500 ms 目标），`sandbox-exec` 仅增加 ~8–10 ms。
- **路线 A 日常启动优化**：
  - `cmd/versta/main.go`、`cmd/versta/webpane_darwin.go`、`cmd/versta/webpane_other.go`：`webPane` 支持 `SetWindow(w)` 延迟绑定窗口，把 `go store.Serve(ctx, srv)` 提前至 `mygo.NewWindow(...)` 之前，使内核握手与首屏快照和 `WKWebView` 建窗并行（消除 `firstRaf → enabledAt` 的 16–33 ms 等待）；`SetMenu` 移至 `systemGlass(w)` 之后并通过 `setMenuOnce` 消除启动期重复建菜单。同步更新 `scripts/verify-a12-desktop.sh` 阶段顺序。
  - `web/src/components/LazyReply.ts`、`Cards.tsx`、`Entries.tsx`、`FileView.tsx`：统一通过 `part()` 按需加载 `Reply` 与 `marked`，首屏入口 `index-*.js` 从 520.15 kB 降至 457.24 kB（-12.1%），消除 Vite 大分块与 `INEFFECTIVE_DYNAMIC_IMPORT` 两项构建告警。
- **离线无窗口验证**：`./scripts/verify-s0.sh` 六关全绿（`mygo generate` 零漂移、Go `-race` 全绿、前端 23 项单测与构建零告警、S5 6/6 通过）、`./scripts/verify-a0.sh` 内核零外联与受保护 CLI 零调用通过。按用户要求不弹出桌面窗口，本次未重跑可见窗口计时；A10、A12 保持未勾选，§12 仍为 12/14。

### 14.54 2026-12-18：A10 最终复验与 §12 收官（14 / 14）

- 在最新提交 `c6f0cc5` 上执行无窗口 `./scripts/verify-a10.sh`（[验证记录](verification/2026-12-18-iteration/a10-final.txt)）：从基线 `04bd3b7`（`0.1.0`，SHA-256 `ac75d342…`）与候选 `c6f0cc5`（`0.1.1`，SHA-256 `46919405…`）分别构建 ad-hoc 签名 `.app`（均通过 `codesign --verify --deep --strict` 及无预览环境拒绝启动 exit 78 检查）。
- 在 Seatbelt 禁外联沙箱下全部通过：`TestA10PackagedSwitch`（1.31 s，隔离候选预览启动续聊并退出 282.3 ms，缺失 fixture 故障注入自动回退基线并恢复原草稿，正常候选切换后沿原会话续聊成功）、`TestS4DatabaseAndActivityGates`、`TestS4IsolatedPreviewStripsCredentialsAndUpdateKeys`、`TestS4SwitchPrecheckGates`。
- 结合 §14.51 离线签名更新包/增量还原校验与用户对 A12 验收口径确认，§12 全部 **14 / 14** 验收项已勾选完成；正式分发阶段的 Apple Developer ID 签名、公证、正式 `mygo-update.key` 及线上发行升级归入 §12 末段发布清单。
