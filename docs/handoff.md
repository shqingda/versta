# 交接：Versta 换用 Ogma，并降低体积、启动时间和内存

写于 2026-12-12。给接手的编码 agent（Codex、Antigravity 等）。先读完本文，再读 [kernel-swap.md](kernel-swap.md)（换内核的完整计划）和 [design-gaps.md](design-gaps.md)（界面与设计稿的差距）。

## 1. 项目

都在 `~/Projects`，GitHub 上是 `shqingda/<名字>`，Versta 和 Ogma 是公开仓库。

| 目录 | 是什么 |
| --- | --- |
| `versta` | 桌面 agent 应用。Go 后端，TS/React 界面，用 MyGo 的系统 WebView（WKWebView）。现在自带 Go 内核 |
| `ogma` | TS 写的 agent 引擎和终端界面。将通过 ACP v2 成为 Versta 的内核 |
| `acp-go` | ACP v2 的 Go SDK。Versta 用它驱动 Ogma |
| `versta-electron` | 旧的 Electron 版，只作参考。`PORTING.md` 列出以后要移植的功能 |

目标结构：`React 界面 ── Go 后端（窗口、会话记录、git、定时任务、设置） ──ACP── Ogma（模型、工具、审批、沙箱）`。

## 2. 用户定下的规矩

- 用中文回复，写短、说白话。
- **提交和推送前先问用户。** 例外：Versta 每一步可以直接本地提交，但推送要问。Ogma 的改动先不提交，接近完成时再问。
- **不要自己打开或操作真实的 App 窗口**，会抢用户的鼠标和焦点。用无窗口的办法验证，需要看真实窗口时请用户运行 `scripts/demo.sh`。
- 状态和逻辑都放在 Go，React 只管显示，这样以后能换成纯 Go 界面。
- 界面不要装饰性的字母块、图标块。目标设计稿是 `design/redesign-apple.html`。`design/` 下 5 个未提交的 HTML 不要动。
- ACP 用 v2。v1 已有的保留，不新增、不修改。
- 用户会在同一个目录里跑 demo，所以工作区要随时能构建。
- 不编造测试结果。没跑就写没跑。

## 3. 现在的状态

**Versta**：代码到 `9aaeda4`，CI 通过；之后只有文档和测量脚本，都已推送。阶段 1（把与模型无关的功能拆到 `host/`）已完成。玻璃效果用的是系统 Liquid Glass：`cmd/versta/glass_darwin.go` 打开 WebKit 的私有开关，`web/src/styles/glass.css` 使用它。

**Ogma**：`origin/main` = `87922b7`。工作区有一大批**未提交**的改动，不要丢：
- 第三轮：轻量模型压缩、从某条提示回退并总结、流式旁问。
- A1–A5：插话；取消排队消息后不再执行；权限模式按会话生效；审批带回理由和改过的命令；崩溃后立即接管会话。

- A6：`web_search`。

以上代码、测试和文档都已写完（以下是 Ogma 会话的汇报，协调会话没有复核）：
- `pnpm check` 最后一次包含 A1–A6，通过：186 个文件，1200 项测试。
- TCK 在 A1–A5 之后跑过：v2 为 186 PASS / 0 FAIL；v1 为 59 PASS / 2 个已知 FAIL（`ACP-ERROR-003`、`ACP-SESSION-004`）。**加入 A6 后没有跑完。** 两版要依次跑，并行会被系统杀掉。
- 没有验证：与 Versta 的实际对接、真实模型、Linux 上判断进程是否还在。
- 新文件要一起提交：`lease-holder.mjs`、`web-search.ts` 和 3 个测试文件。

Versta 对接时的坑：
- 审批的 `reason` 和 `command` 必须放在 `_meta["dev.ogma/extensions"]` 下。**直接放在 `_meta` 下会被忽略，用户点允许时执行的是原命令**，这是安全问题，Versta 一侧要有测试。
- 权限模式只存在内存里。新建、`session/resume`、分叉、压缩、回退之后都要重新设一次。
- 插话通知可能比响应先到。
- 无法确认原进程已退出时，接管会话仍最长等 30 秒。
- 细节见 Ogma `TODO.md` 的 G25、G26 和 `docs/specs/acp-ogma-extensions.md` 的“运行中的会话”。

**acp-go**：`origin/main` = `148dac5`，CI 通过。没有打 tag，等 Versta 真正用上后再打 `v0.1.0`。

## 4. 用户已经决定的事

1. 继续换成 Ogma。旧内核先保留，用 `VERSTA_KERNEL=go|ogma` 切换。
2. Ogma 加 `web_search`（A6，已写完，待复核）：做法照 `versta/kernel/tools/web.go:96`，抓 DuckDuckGo 结果页，不用 API key。每次搜索都请求审批，并显示搜索词。被限流或页面改版时要报错，不能当成没有结果。测试用本地假页面。同时改掉 Ogma `TODO.md` “不做”一节和 README 里的旧决定。
3. **整个应用要大幅降低体积、启动时间和内存**，包括前端、后端和内核。见第 6 节。

`kernel-swap.md` 第 7 节的其他问题按其中的建议做，用户没有反对，也没有逐条确认。

## 5. 接下来做什么

1. **Ogma 收尾**：A6 已写完。依次重跑两版 TCK（`scripts/acp-tck.mjs`，基线见 `docs/validation/acp-tck.md`）。A3、A4 涉及权限，要审一遍“不该放行”的测试。然后问用户能否提交推送。
2. **Ogma 运行时瘦身**（第 6 节的 P1、P2），放在打包之前，因为它决定打包方式。
3. **Versta 阶段 2**：最小闭环，见 `kernel-swap.md` 第 3 节。Ogma 进程在窗口显示之后再启动，不能挡住第一屏。
4. 阶段 3–7，然后打 acp-go `v0.1.0`，再按 `PORTING.md` 移植功能。
5. 界面剩下三项：运行时切换语言、终端页的代码配色、窗口前进后退与“已是最新”提示。

每一步的检查（Versta）：

```sh
bun run build:web && (cd web && bunx vitest run)
go vet ./... && go test ./...
CGO_ENABLED=0 GOOS=linux go build -o /dev/null ./cmd/verstad
```

## 6. 性能

### 6.1 实测

Apple Silicon，macOS 27.2，2026-12-12。内存是 `footprint` 的数值，与“活动监视器”同口径，不能和 `ps` 的 RSS 混着比。

现在的 App（演示数据，空闲）：

| 进程 | 内存 |
| --- | --- |
| Go 主进程（含旧内核） | 47 MB |
| WebKit 页面进程 | 82 MB |
| WebKit GPU 进程 | 21 MB |
| WebKit 网络进程 | 7 MB |
| 合计 | 157 MB |

App 体积 32.1 MB，其中 Go 程序 31.4 MB（已去掉符号表）。前端 JS 467 KB，gzip 后 146 KB。

Ogma 进程（`scripts/bench-ogma.py`，新建会话之后）：

| 运行方式 | 启动 | 内存 | 运行时体积 |
| --- | --- | --- | --- |
| Node（现在） | 0.16–0.18 s | 87 MB | 官方 `bin/node` 147 MB |
| Node `--max-semi-space-size=1` | 0.18–0.20 s | 69 MB | 同上 |
| Node `--optimize-for-size` | 0.24 s | 73 MB | 同上 |
| Node `--jitless` | 0.27 s | 91 MB | 同上，不采用 |
| **Bun 1.4.5** | 0.12–0.28 s | **59 MB** | **87 MB**，gzip 37 MB，xz 25 MB |
| Bun 单文件（`bun build --compile --minify`） | 0.12–0.14 s，第一次 1.0 s | 初始化后 44 MB；新建会话**失败** | 94 MB，已含 JS |

Bun 那一行只证明 `initialize` 和 `session/new` 能用，**没有跑过测试、工具、终端和登录**。单文件失败的原因是找不到 `worker.mjs`。

Electron 45 空壳加示例页面是 274–294 MB，再加 Ogma 53 MB，体积 254 MB 起，所以不换 Electron。

### 6.2 要做的

- **P1 立即可得**：启动 Ogma 时加 `--max-semi-space-size=1`，省约 18 MB。先用 `pnpm bench:harness` 确认长会话没有明显变慢。
- **P2 换成 Bun 运行 Ogma**：收益最大，风险也最大。先判断能不能行：
  - `node-pty`、`@napi-rs/keyring`、`node:sqlite`、`worker_threads`、`fork`、沙箱在 Bun 下逐个验证。
  - 用 Bun 跑两版 TCK 和 ACP 测试，结果必须与 Node 一致。
  - 通过后再做单文件：把 `packages/storage/src/worker.mjs`、`packages/tools/src/codemode-worker.mjs` 作为额外入口打进去。`packages/tools/src/process.ts:41` 和 `terminal.ts:189` 用 `process.execPath` 启动脚本，单文件下会启动 Ogma 自己，需要改。
  - 不行就留在 Node，用 P1 和 P3。
- **P3 减少 Ogma 的附带文件**：不带 Node 时是 86.9 MB。Playwright 占 19.5 MB，改为第一次用浏览器工具时再装，或者用 Versta 自己的预览窗口代替。其余依赖用 esbuild 打进包里，只留原生模块；source map 不随 App 发布。
- **P4 Go 程序**：阶段 7 删掉 `kernel/`、`llm/` 后重新量。再看 `modernc.org/sqlite`、chroma 的全部语言、MyGo 的原生界面包分别占多少。
- **P5 界面**：设置窗口关闭时销毁；长会话只渲染看得见的消息；inspector、设置、代码高亮按需加载。量 1000 条消息的会话，空闲值意义不大。
- **P6 Ogma 进程按需运行**：窗口出现后再启动；所有会话空闲一段时间后可以退出，下次发消息再启动。A5 修好之后才可以这样做。定时任务到点时要能把它拉起来。

### 6.3 目标

以下是目标，不是实测：

| | 现在 | 照原计划换 Ogma（估算） | 目标 |
| --- | --- | --- | --- |
| App 体积 | 32 MB | 266 MB | 150 MB 以内 |
| 空闲内存 | 157 MB | 约 230–245 MB | 200 MB 以内；Ogma 退出后 150 MB 以内 |
| Ogma 启动 | — | 0.2 s | 0.15 s 以内，且不挡窗口 |

带着 JS 引擎，体积不可能回到 32 MB。App 从启动到第一屏的时间还没量过，因为要打开窗口，量之前先问用户。

每次优化都写下改动前后的数字，没有效果就撤回。

## 8. 2026-12-12 补充交接（交回 Claude）

### 当前状态
- 动画取舍、两条 P0 和下面列的 P1 都已做完，分三笔提交：`47ef024`（动画）、`a27578f`（Ogma 对接）、`c37ddaf`（输入框和 `view`）。推送前先问用户。
- **Versta 依赖 Ogma 的新接口**：`_ogma/changes/amend`、`_ogma/session/clear_mode`、`_ogma/session/fork` 的 `cwd`、改动列表里的哈希和时间、配置项 `plan`。Ogma 要先推送，否则 Versta CI 的 `ogma-e2e` 会失败；随 App 带的 Ogma 要重新跑 `scripts/bundle-ogma.sh`。
- **`legacy-go-kernel`** tag 已打在 `85424b3` 并推送；旧 Go 内核（`kernel/`、`llm/`、`cmd/verstad/`）已删除。
- **验证命令**（环境变量要写在同一行，漏了 E2E 会直接跳过）：
  ```sh
  bun run typecheck && bun run test && bun run build:web
  go vet ./... && go build -o /dev/null ./cmd/versta && VERSTA_E2E_OGMA=/Users/shqingda/Projects/ogma/dist/ogma.mjs go test ./...
  ```

### 这一轮定下来的行为
- **工作树**放在 `~/.versta/worktrees`。对话跟着搬过去，原来的文件夹不动。
- **“总是允许”** 只对 Ogma 肯放行的操作有效，沙箱外的命令每次都问。
- **设备码登录没有单独入口**：OpenAI 和 OpenRouter 在 Ogma 里只能走浏览器，xAI 和 Kimi 一律用设备码，没有可选的地方，所以 `q.Device` 不传。
- **图片**总是等下一轮发：Ogma 的插话只收文字。一次最多 10 MB，因为一条消息要装进一行 JSON（`proto.MaxLine`）。
- **计划模式**用会话的 `Agent: "plan"` 表示。Ogma 没有这个配置项时直接报错，不会假装只读。退出计划模式不等于“批准计划”，所以 Ogma 的步骤进度（`update_plan_step`）还用不上。
- **`+` 菜单里没有 Agent**：Ogma 没有可切换的主 Agent，只有子任务角色。

### 新增交互规范（必看）
- **动画要因地制宜**：不该加的地方去掉，适合的地方保留克制、自然、有助于理解空间关系或状态反馈的动效。
  - **去掉动画**：高频点击、需要即时响应的切换操作不要加渐变 / 淡入淡出——例如设置页左侧各个面板按钮点击切换（如 `.pane-in` 淡入）、命令面板（`Palette` / `⌘K` / `⌘⇧P`）里的各个操作。命令面板和 `/`、`@` 列表也不能用系统玻璃：它们边打字边变大小，系统材质每次都会自己渐变。
  - **保留适宜动画**：有明确空间过渡或反馈价值的地方（如侧栏/检查器展开收起、折叠块展开、浮层弹出等）保持合适、不拖沓的动效；排查 `web/src/styles/motion.css` 和 `forms.css` 按场景取舍。

### 还没做
1. 真实窗口里没有试过这一轮的任何改动，只跑过测试和无头浏览器。要用户跑 `scripts/demo.sh`。
2. Ogma 还缺：额度、模型价格（B1；上下文大小已改用 `_ogma/context/usage`）、平时的任务清单（B9）、token 明细和重试通知（B5）、用轻量模型写提交信息（B3）。编号见 [kernel-swap.md](kernel-swap.md) 2.3 节。
3. 排查报告里其余的 P1 和 P2。
4. 和设计稿、Stratum、旧版 Versta 的差距，按优先级列在 [feature-gaps.md](feature-gaps.md)。
