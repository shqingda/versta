# Versta 源码导览

这份导览带你从“跑起来看看”走到“能独立改一个功能”。每一站都有要读的文件、要看懂的问题、动手练习和自测。

按 v0.1.7（`2dee147`）编写。文中只写文件和函数名，不写行号，因为行号很快会过期。函数用编辑器搜索就能找到。

**和其他文档的分工**

| 想要什么 | 看哪里 |
|---|---|
| 从头系统地学 | 本文 |
| 架构取舍的简短说明 | [ARCHITECTURE.md](ARCHITECTURE.md) |
| 一条消息跨三个仓库的完整路径 | [r0/README.md](r0/README.md) |
| 练习把设计讲给别人听 | [interview.md](interview.md) |

---

## 目录

- [0. 先建立三个直觉](#0-先建立三个直觉)
- [1. 准备环境，跑起来](#1-准备环境跑起来)
- [2. 代码地图](#2-代码地图)
- [3. 第一站：页面怎样显示](#3-第一站页面怎样显示)
- [4. 第二站：视图层](#4-第二站视图层)
- [5. 第三站：协议和客户端状态机](#5-第三站协议和客户端状态机)
- [6. 第四站：一轮对话](#6-第四站一轮对话)
- [7. 第五站：持久化](#7-第五站持久化)
- [8. 第六站：启动、窗口和后台进程](#8-第六站启动窗口和后台进程)
- [9. 第七站：出错和恢复](#9-第七站出错和恢复)
- [10. 第八站：接入其他智能体](#10-第八站接入其他智能体)
- [11. 专题选读](#11-专题选读)
- [12. 动手改一个功能](#12-动手改一个功能)
- [13. 调试手册](#13-调试手册)
- [14. 学习计划](#14-学习计划)
- [附录 A：术语表](#附录-a术语表)
- [附录 B：自测答案](#附录-b自测答案)
- [附录 C：读的时候会遇到的出入](#附录-c读的时候会遇到的出入)

---

## 0. 先建立三个直觉

Versta 是编程智能体的桌面端。它自己不调用模型，也不执行智能体的工具，这些交给子进程（默认是 Ogma）。它负责管理会话、排队、审批、记录、Git 和界面。

读代码前先记住三句话，后面大部分设计都能从这里推出来。

1. **React 只负责显示，判断都在 Go。** 页面手里是一份视图的副本。用户点了什么就告诉 Go，结果通过差异（Patch）回来。
2. **界面和内核之间永远是一条 JSONL 协议。** 哪怕两者在同一个进程里，也走管道。这样换成后台进程或断线重连时，走的还是同一条路。
3. **结果未知时，不自动重发。** 智能体会改文件、跑命令，重复执行比漏执行更危险。所以有了命令 ID、回执和“未知”状态。

```text
        用户点击                                       屏幕更新
           │                                              ▲
           ▼                                              │
web/     React 组件 ── Versta.submit() ──┐      applyPatch(state, patch)
                                         │                ▲
═══════════════════ MyGo 绑定 ═══════════│════════════════│═══ view 事件
                                         ▼                │
view/    Store 的单线程循环：act → project → differ → Patch
           │ 调用                              ▲ 读取状态
           ▼                                   │
client/  协议状态机（不做 IO）：Prompt() ，Receive(frame)
           │ proto.Command                     ▲ proto.Frame
═══════════│══════ JSONL，进程内管道或 Unix socket ═══│═════
           ▼                                   │
ogma/    Server：回执、排队、审批、开始和结束回合
           │                  │
           │                  └──► host/：SQLite、Git、工作树、设置
           ▼
         子进程：Ogma（ACP v2）、Codex、Claude Code 或其他智能体
```

---

## 1. 准备环境，跑起来

### 1.1 需要什么

- macOS，Go（版本见 [go.mod](../go.mod)）、Bun、ripgrep。
- 相邻目录里的 `../ogma`。要让智能体回话，得先构建它，需要 Node 26.12.1 以上和 pnpm。

```bash
bun install
```

### 1.2 三种运行方式，从轻到重

**方式一：只看页面，不需要 Ogma。** 学前端时最方便。

```bash
bun run dev:web
```

然后在浏览器打开 `http://localhost:5173/?preview=13`。这是一段录制好的会话，数字表示“应用到第几个 Patch”。把它从 `1` 改到 `13`，就能一步步看到会话怎样长出来：

| 地址 | 能看到什么 |
|---|---|
| `?preview=3` | 用户消息出现 |
| `?preview=4` | 助手开口，并调用第一个工具 |
| `?preview=5` | 弹出审批 |
| `?preview=8` | 回复开始出现 |
| `?preview=9` 到 `12` | 每一步只追加一小段文字 |
| `?preview=13` | 回合结束，中间步骤收进折叠组 |

各种状态的画面用 `?scene=名字` 看，例如 `?scene=busy`、`?scene=approvals`、`?scene=done`，英文界面加 `en-` 前缀。它们由 [scenes_test.go](../view/scenes_test.go) 用真实代码生成，`bun run dev:web` 启动时会重做一遍，改了 Go 以后跑 `bun run scenes`（需要 Go）。设置窗口是 `?scene=settings-general&window=settings`。

还有几份手工存下的，用 `?view=palette`、`?view=inspector` 等看，名单在 [state/store.ts](../web/src/state/store.ts) 的 `preview` 里。页面上会出现一条 “mygo: runtime not found”，这是因为不在应用窗口里，属于正常现象。

**方式二：离线演示，完整应用，不花钱。** 学后端时主要用它。

先构建 Ogma。没有 `../ogma/dist/ogma.mjs` 时，窗口能打开，但发消息会失败。

```bash
cd ../ogma && pnpm install && pnpm build
```

如果 Ogma 不在 `~/Projects/ogma`，用环境变量 `VERSTA_E2E_OGMA` 指出 `ogma.mjs` 的位置（见 [main.go](../cmd/versta/main.go) 的 `ogmaCommand`）。

```bash
scripts/demo.sh
```

离线模型按你输入的内容决定做什么，规则写在 [fixture.mjs](../ogma/testdata/fixture.mjs) 开头：

| 输入 | 效果 | 适合学什么 |
|---|---|---|
| `hello` | 分两段回复 | 流式文字 |
| `write note.txt hi` | 请求写文件 | 审批 |
| `slow` | 一直运行 | 取消、排队 |
| `ask` | 反过来问你 | 提问 |
| `fail` | 模型调用失败 | 错误处理 |

**方式三：真实账号。** `scripts/demo.sh --real` 会使用真实账号，可能产生费用。学源码用不到。

### 1.3 跑测试

```bash
go test ./...
```

```bash
bun run test
```

需要真实 Ogma 的端到端测试默认跳过，设了 `VERSTA_E2E_OGMA` 才会运行。名字里带 `live` 的测试会调用真实模型，默认也跳过。

> **读这个仓库的诀窍：测试是最好的说明书。** 测试名就是行为描述，例如 `TestDuplicatesIgnoredGapRereads`、`TestDeletedWorktreeKeepsWork`。不明白一段代码为什么这样写，先搜它的测试。

---

## 2. 代码地图

行数是手写代码的大致规模，不含测试和生成文件。

| 目录 | 行数 | 负责什么 | 不负责什么 |
|---|---:|---|---|
| [proto/](../proto) | 1.8k | 命令、事件、数据类型 | 任何逻辑 |
| [client/](../client) | 3.3k | 协议状态机：发命令、收帧、补齐、回执 | IO、窗口、显示 |
| [view/](../view) | 13.3k | 界面要显示什么，用户操作意味着什么 | 窗口、HTML |
| [web/src/](../web/src) | 11.0k | 渲染、焦点、滚动、动画 | 业务判断 |
| [packages/ui/](../packages/ui) | 1.2k | 按钮、菜单、弹窗等通用控件 | 业务内容 |
| [ogma/](../ogma) | 9.4k | 会话调度、审批、连接各种智能体 | 存储细节 |
| [host/](../host) | 10.2k | 不需要模型的本地能力 | 知道有哪个模型 |
| [daemon/](../daemon) | 1.5k | 后台进程的 socket、终端、空闲退出 | 会话逻辑 |
| [cmd/versta/](../cmd/versta) | 2.4k | 把上面这些接起来，开窗口 | 业务逻辑 |

**生成的文件，不要手改：**

| 文件 | 来源 | 怎样重新生成 |
|---|---|---|
| [web/src/mygo.ts](../web/src/mygo.ts) | `view.Versta` 的方法和 `View` 类型 | `go tool mygo generate` |
| [web/src/locales.ts](../web/src/locales.ts)、[catalog_gen.go](../locales/catalog_gen.go) | [locales/](../locales) 里的 JSON | `go tool mygo generate` |
| [tokens.gen.css](../packages/ui/styles/tokens.gen.css)、[tokens_gen.go](../theme/tokens_gen.go) | [tokens.json](../tokens/tokens.json) | `go generate ./theme` |

`internal/lexers/` 里大多是从 Chroma 生成的语法高亮规则，可以跳过。

**边界靠测试守住。** 三个 `arch_test.go` 会检查依赖方向：

- [ogma/arch_test.go](../ogma/arch_test.go)：只有 `ogma/` 能直接使用 `acp-go`。
- [view/arch_test.go](../view/arch_test.go)：`client/` 不知道 `view/`，`view/` 不使用 MyGo 的窗口能力。
- [host/arch_test.go](../host/arch_test.go)：`host/` 不知道 `client/`、`view/` 和窗口。

`view/` 会直接引用 `host/` 的一部分，例如进程内的终端和技能目录。所以“界面只通过协议和内核说话”适用于会话，不适用于所有本地能力。

---

## 3. 第一站：页面怎样显示

**目标：** 看懂一个 Patch 怎样变成屏幕上的变化。

### 读什么

1. [main.tsx](../web/src/main.tsx) 的 `show`：先等状态读好，再渲染。
2. [state/snapshot.ts](../web/src/state/snapshot.ts) 的 `State`：页面拥有的全部数据。
3. [state/patch.ts](../web/src/state/patch.ts) 的 `applyPatch`：这一站的核心。
4. [state/sync.ts](../web/src/state/sync.ts) 的 `synchronize`：Patch 到得不连续怎么办。
5. [App.tsx](../web/src/App.tsx)：窗口的整体结构。
6. [transcript/Entries.tsx](../web/src/components/transcript/Entries.tsx)：每种条目对应哪个组件。

### 要看懂的点

**状态分两种。** 单例（`app`、`current`、`composer` 等）整个替换。集合（`items`、`sessions` 等）存成 `order` 加 `byId`，按 ID 更新。

**五种操作。** Patch 里只有这些：

| 操作 | 作用 |
|---|---|
| `set` | 替换一个单例 |
| `upsert` | 放入或替换集合里的一项 |
| `remove` | 删除一项 |
| `append` | 给一项的文字追加内容，流式回复用它 |
| `order` | 重排集合 |

**版本号必须连续。** `applyPatch` 有三种结果：旧的直接忽略，正好是下一个就应用，跳号返回 `null`。真正运行时，`synchronize` 会把跳号的 Patch 先存起来，再调用 `Versta.snapshot()` 重读整个视图。

**没变的部分保持同一个引用。** `useView` 基于 `useSyncExternalStore`，引用没变就不重新渲染。流式追加时只有正在写的那条消息更新，[state/stream.ts](../web/src/state/stream.ts) 进一步避免每次都复制整个索引。

**长会话只挂载看得见的部分。** 顶层条目超过 80 条后，[window.ts](../web/src/components/transcript/window.ts) 的 `computeWindow` 才开始计算该挂载哪一段。

**页面自己留什么状态？** 只有影响外观的：折叠组开没开、滚动位置、正在输入的文字、菜单是否打开。

### 动手

1. 依次打开 `?preview=8` 到 `?preview=13`，对照 [testdata/session.json](../web/src/testdata/session.json) 里的 `patches`，说出每一步用了哪些操作。
2. 在 `applyPatch` 开头加一行 `console.log(p.rev, p.ops)`，打开 `?preview=13` 看输出，然后还原。
3. 读 [store.test.ts](../web/src/store.test.ts) 和 [sync.test.ts](../web/src/sync.test.ts)。

### 自测

1. 为什么 `append` 单独作为一种操作，而不是每次 `upsert` 整条消息？
2. 页面收到 `rev` 为 12 的 Patch，但手里是 10，会发生什么？

---

## 4. 第二站：视图层

**目标：** 看懂 Go 怎样决定“屏幕上该有什么”，又怎样只发送变化。

### 读什么

1. [view/model.go](../view/model.go) 开头的包注释和 `View`：页面显示的一切都在这个结构里。
2. [view/service.go](../view/service.go)：页面能调用的入口 `Versta`。它的方法分散在 `service_*.go` 等文件里。
3. [view/store.go](../view/store.go)：整层的核心，重点看 `loop`、`act`、`flush`、`publish`。
4. [view/project.go](../view/project.go) 的 `project`：从客户端状态算出 `View`。
5. [view/patch.go](../view/patch.go) 的 `collOps` 和 `itemCollOps`：和上次发送的内容比较。
6. [view/transcript.go](../view/transcript.go) 的 `items`：把记录整理成条目、折叠组和总结。

### 要看懂的点

**所有状态都在一个循环里改。** `Store` 的字段没有加锁，因为只有 `loop` 会碰它们。别的 goroutine 想读写，要把函数排进 `jobs`：

| 方法 | 用途 | 会等待吗 |
|---|---|---|
| `act` | 用户操作：执行、发送命令、记下错误 | 等执行完 |
| `call` | 在循环里执行任意函数 | 等执行完 |
| `post` | 从后台送回结果，例如收到一帧 | 只等排进去 |

由此得到一条重要规则：**已经在循环里的代码不能再调用 `call` 或 `act`**，否则它会等自己，永远等不到。

**刷新是合并的。** 每次执行完只标记 `dirty`，定时器每 30 毫秒（`frameInterval`）检查一次，再统一 `flush`。模型吐字再快，页面每秒也最多收到三十几个 Patch。

**`flush` 做三件事：**

```text
prepareProjection   需要补读什么？发出对应命令（计划、改动、模型列表……）
project             从 client 的状态算出完整的 View
publish             和上次比较，有变化才发 Patch，并把 Rev 加一
```

页面不需要说“请刷新改动列表”。状态过期了，`follow` 这类函数会自己发现并补读。

**用户的一次输入可能是六种意思。** 看 [view/slash.go](../view/slash.go) 的 `submit`，它按顺序判断：

1. 模型正在提问，就当作回答。
2. 有审批在等，就当作“拒绝并说明理由”。
3. 以 `/` 开头且是已知命令，就执行命令。
4. 以 `!` 开头，就在会话目录里运行命令。
5. 回合进行中，按设置决定插话或排队。
6. 其他情况，就是一次普通提问。

这正是“判断放在 Go”的好处：不开窗口就能测试这六种情况。

### 动手

1. 临时把 `frameInterval` 改成 `500 * time.Millisecond`，用离线演示发 `hello`，感受分批的作用。
2. 在 `itemCollOps` 里把两处 `strings.HasPrefix(it.Text, old.Text)` 都换成 `false`，然后运行下面的测试。它会告诉你 `append` 变成了整条 `upsert`。做完记得还原。

```bash
go test ./view -run TestCollOpsSendsOnlyChanges
```

### 自测

3. 为什么 `Store` 不用锁，而 `ogma.Server` 用锁？
4. 为什么写管道要放在单独的 goroutine 里（见 `connect`）？

---

## 5. 第三站：协议和客户端状态机

**目标：** 看懂界面和内核怎样对话，以及断线后怎样对齐。

### 读什么

1. [proto/proto.go](../proto/proto.go)：先读这个文件的全部。`Command`、`Frame`、`Event`、`Receipt` 是理解后端的钥匙。
2. [proto/turn.go](../proto/turn.go)、[proto/session.go](../proto/session.go)：回合和会话的数据。
3. [client/client.go](../client/client.go) 开头的包注释：把约定逐条写清楚了，建议抄一遍。
4. [client/connection.go](../client/connection.go)：`Receive`、`ready`、`response`、`Disconnected`、`checkUnknown`。
5. [client/sync.go](../client/sync.go)：`bind` 和 `catchUp`。
6. [client/apply.go](../client/apply.go)：`apply` 和 `event`。

### 要看懂的点

**两个方向，三种帧。** 客户端发 `Command`。内核回三种 `Frame`：`ready`（连上了）、`response`（对某个命令的回应）、`event`（发生了某件事）。命令并发处理，所以回应可能乱序，靠 ID 配对。

**事件分两种，这是全仓最重要的区分之一：**

| | 持久事件 | 临时事件 |
|---|---|---|
| `Seq` | 从 1 开始连续递增 | 0 |
| 例子 | `turn.start`、`message`、`turn.end`、`approval.request` | `text.delta`、`thinking.delta`、`queue`、`usage` |
| 存不存 | 存进 SQLite | 不存 |
| 丢了怎么办 | 按 `Seq` 重读 | 不用补，完整内容稍后会以 `message` 到来 |

**`client` 不做 IO。** 它的方法只返回“接下来该发的命令”，由 `Store` 负责写出去。所以测试只要喂进帧、检查返回的命令，不需要真的内核。看 [client_test.go](../client/client_test.go) 的 `connected`，它用十几行就模拟了一次完整握手。

**连接有五个阶段：**

```text
Starting ──ready──► Handshaking ──拿到会话列表──► Syncing ──补齐记录──► Ready
                                                    ▲                    │
                                                    └──── 发现缺事件 ─────┘
任何阶段断线 ──► Disconnected
```

**打开一个会话要拼三块。** `session.get` 给出会话信息和当前版本；`events` 分页给出记录，长会话先只读最近一段（`tailSize`）；读的过程中新到的事件先放进 `buffer`，最多 256 条，读完再接上。

**重复和缺口。** `apply` 的开头值得背下来：序号不大于游标的忽略；正好是下一个就应用；跳号就重新读记录。

**`Client` 的字段按“什么时候作废”分组。** 换会话时 `resetTranscript` 整组清空 `sessionState` 和 `planState`，`catalog` 则留着。新增字段前先想清楚它属于哪一组。

### 动手

在 [apply.go](../client/apply.go) 里把 `if e.Seq != c.cursor+1` 改成 `if false`，运行：

```bash
go test ./client
```

`TestDuplicatesIgnoredGapRereads` 会失败。读它的失败信息，再还原代码。

### 自测

5. 流式文字已经通过 `text.delta` 显示完了，为什么最后还要再来一条完整的 `message`？
6. 补读记录期间到达的事件，为什么不能直接应用？

---

## 6. 第四站：一轮对话

**目标：** 从按下回车，跟到回复写完。这是全仓最值得精读的一站。

### 主线

以空闲会话里发送 `hello` 为例：

| 步骤 | 位置 | 做什么 |
|---:|---|---|
| 1 | [useComposerSubmit.ts](../web/src/components/dock/useComposerSubmit.ts) `send` | 清空输入框，调用 `Versta.submit` |
| 2 | [service_composer.go](../view/service_composer.go) `Submit` → [slash.go](../view/slash.go) `submit` | 判断这是一次提问 |
| 3 | [commands.go](../client/commands.go) `prompt` | 生成带 ID、要回执的 `prompt` 命令 |
| 4 | [server.go](../ogma/server.go) `Serve` | 读出一行，为它开一个 goroutine |
| 5 | [dispatch.go](../ogma/dispatch.go) `keepReceipt`、`handle` | 先记回执 `accepted`，再执行 |
| 6 | [turn.go](../ogma/turn.go) `prompt` | 目录被占用就排队，否则占住会话 |
| 7 | [turn.go](../ogma/turn.go) `dispatchPrompt` | 记下 `turn.start` 和用户消息，再交给智能体 |
| 8 | [updates.go](../ogma/updates.go) `SessionUpdate` | 把 ACP 通知翻译成 Versta 事件 |
| 9 | [updates.go](../ogma/updates.go) `endTurnLocked` | 写下回复和 `turn.end`，放行队列 |
| 10 | 回到第三、二、一站 | `Receive` → `flush` → `applyPatch` |

建议开两个编辑器窗口，一边看这张表，一边逐个打开函数。

### 要看懂的点

**顺序就是正确性。** `dispatchPrompt` 必须先记录提问再发给智能体，否则回复可能排在提问前面。`endTurnLocked` 必须先写 `turn.end` 再放行队列，否则下一轮的 `turn.start` 会插到前面。

**“收下”不等于“做完”。** 有三个不同的时间点：

1. 命令的回应回来：内核处理了这条命令，也可能只是排了队。
2. ACP 的 `session/prompt` 返回：Ogma 已把消息写进会话，模型才刚开始。
3. 收到 `turn.end`：这一轮真正结束。

**同一目录一次只跑一轮。** [queue.go](../ogma/queue.go) 的 `blockerForLocked` 用 `overlaps` 判断两个会话的目录是否相同或互相包含。不同工作树互不影响，这就是工作树能并行干活的原因。回合一结束，`drainAvailable` 在所有会话里挑最早的一条可以开始的提问。

**`Locked` 后缀是约定。** 名字以 `Locked` 结尾的函数，调用时必须持有 `s.mu`。其中 `toolCallLocked`、`endTurnLocked`、`startQueuedLocked` 会自己解锁，注释里都写明了。拿着锁时不能调用 Ogma，也不能等用户，否则所有会话都会卡住。

**审批是一次“等三选一”。** [approvals.go](../ogma/approvals.go) 的 `awaitAnswer` 等用户回答、回合取消或进程退出。谁先把它从 `s.approvals` 里取走，谁负责给出唯一一次回答，所以不会答两次。用户之前允许过的规则在 `RequestPermission` 里就放行了，不会弹卡片。

**取消也要等收尾。** [turn.go](../ogma/turn.go) 的 `cancel` 只发出信号。智能体回到空闲后，才由 `endTurnLocked` 写下 `turn.end`。

**排队的提问先写库再进内存。** 智能体收下之后才从数据库删除。如果刚好在这中间退出，提问可能已经送出却还留在队列里，但不会丢。

### 动手

1. 跑离线演示，发送 `write note.txt hi` 并允许，再看它留下的记录：

   ```bash
   sqlite3 -readonly "${TMPDIR%/}/versta-demo/.versta-offline/versta.db" "SELECT session_id, seq, type, substr(data,1,80) FROM events ORDER BY at DESC, seq DESC LIMIT 20"
   ```

   对照上面的表，说出每一行是哪个函数写的。找找看：为什么里面没有 `text.delta`？

2. 发送 `slow`，趁它运行再发一条 `hello`，看它排队。然后点停止，观察排队的提问变成“暂停”。在代码里找到让它暂停的函数。

3. 构建好 Ogma 后，跑最小的端到端测试：

   ```bash
   VERSTA_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test ./ogma -run TestOgmaMinimalLoopAndRestart -v
   ```

### 自测

7. 为什么 `Serve` 给大多数命令各开一个 goroutine，唯独 `draft.set` 按顺序执行？
8. 停止一轮后，排队的提问为什么不自动开始？

---

## 7. 第五站：持久化

**目标：** 知道什么存在哪里，以及为什么存成事件记录。

### 读什么

1. [host/events.go](../host/events.go)：`Record`（存下并广播）和 `Stream`（只广播）。前面说的两种事件就在这里分开。
2. [host/store/store.go](../host/store/store.go)：先看 `schema`，再看 `Append` 和 `Events`。
3. [host/store/recovery.go](../host/store/recovery.go) 的 `ClaimCommand`：同一个命令 ID 只能领一次。
4. [host/store/queue.go](../host/store/queue.go)：排队的提问。
5. [host/store/lock.go](../host/store/lock.go)：两把文件锁。

### 要看懂的点

**对话是一份只追加的记录。** `events` 表的主键是 `(session_id, seq)`。界面上的对话由记录推算出来，“是否正在运行”也一样：有 `turn.start` 而没有 `turn.end`，就是还在跑。

**主要的表：**

| 表 | 内容 |
|---|---|
| `sessions` | 会话的标题、目录、模型、模式，以及内核那边的会话 ID |
| `events` | 每个会话的事件记录 |
| `queued_prompts` | 还没送出的提问 |
| `receipts`、`command_keys` | 命令回执和去重 |
| `settings` | 键值对：设置、草稿、工作树信息、定时任务等 |

**回执里不存命令正文，只存摘要。** 正文可能有密钥或大附件。摘要足够判断“同一个 ID 是不是同一条命令”。

**两把锁，两个用途。** `LockRuntime` 保证同一份数据只有一个内核在运行。`IfAlone` 用来判断“现在没有别人在用”，这时才能放心修补上次没结束的回合。

**数据在哪里：**

| 路径 | 内容 |
|---|---|
| `~/.versta/versta.db` | 数据库 |
| `~/.versta/ogma/` | Ogma 的数据和登录凭据，不要查看或分享 |
| `~/.versta/worktrees/` | 会话的工作树 |
| `<项目>/.versta/` | 项目自己的设置 |

演示数据在 `$TMPDIR/versta-demo/.versta-offline`。学习时查询演示的数据库，不要动正式的。

### 自测

9. 如果把“是否正在运行”存成 `sessions` 表的一列，会带来什么麻烦？

---

## 8. 第六站：启动、窗口和后台进程

**目标：** 看懂各部分怎样接起来，以及后台模式下退出界面后，任务为什么还能继续。

### 读什么

1. [main.go](../cmd/versta/main.go) 的 `main`：从头读到 `App.Run`。
2. 同一文件的 `startKernel` 和 `startOgma`。
3. [desktop.go](../cmd/versta/desktop.go) 的 `showWhenPainted`：避免启动时闪白。
4. [view/store.go](../view/store.go) 的 `Kernel` 接口和 `Serve`。
5. [daemon/server.go](../daemon/server.go) 的 `handleConn` 和 `SocketKernel`。
6. [cmd/versta/daemon.go](../cmd/versta/daemon.go) 的 `runDaemon` 和 `ensureDaemonRunning`。

### 要看懂的点

**一个很小的接口撑起两种模式。** `view.Kernel` 只有一个方法 `Serve(ctx, r, w)`。

```text
普通模式    Store ◄─ io.Pipe ─► ogma.Server                     同一进程
后台模式    Store ◄─ io.Pipe ─► SocketKernel ◄─ Unix socket ─► 后台进程里的 ogma.Server
```

对 `Store` 来说两者没有区别。这就是进程内也走 JSONL 的回报。

**任务归后台进程，不归连接。** 界面断开只会结束那一次 `Serve`，内置 Ogma 的回合继续跑。外部智能体分两段（见 [external.go](../ogma/external.go) 的 `beginExternal`）：收下提问之前，回合随连接取消，免得旧连接一直等它；收下之后归内核，断线不停，只由 `ls.stop` 结束。把这条 `ctx` 从头跟到尾，是理解 Go 取消机制的好练习。

**启动时能推迟的都推迟。** 窗口和内核同时准备，互不等待。Ogma 子进程在需要时才启动（`ensureAgent`），空闲五分钟后退出。菜单等第一帧画完再装。

**后台进程的安全和去留。** socket 权限是 `0600`，还会用 `verifyPeerUID` 检查对方是不是同一个用户。握手时比较版本，新版本会替换掉空闲的旧后台，正在干活的则先留着（`takeOver`）。什么时候该退出由 [lifecycle.go](../daemon/lifecycle.go) 的 `IdleSupervisor` 判断。

### 动手

按顺序画出 `main` 里发生的事，并标出哪些在主线程，哪些在 goroutine 里。

### 自测

10. `mygo generate` 会把 `main` 执行到 `App.Run` 为止。这对 `main` 的写法有什么要求？

---

## 9. 第七站：出错和恢复

**目标：** 对每一种中断，都能说出“丢了什么、保住了什么、谁来善后”。

### 四种中断

| 发生了什么 | 谁发现 | 怎样善后 |
|---|---|---|
| 界面和内核断线 | [connection.go](../client/connection.go) `Disconnected` | 没回应的修改记为未知，重连后查回执 |
| Ogma 崩溃 | [process.go](../ogma/process.go) `watchCrash` | 取消审批，补 `turn.end`，暂停队列，延迟重启 |
| Versta 自己退出 | [recover.go](../ogma/recover.go) `endInterruptedTurns` | 下次启动时给未完的回合补上结尾 |
| 窗口太慢，读不过来 | [frames.go](../ogma/frames.go) `frameWriter` | 积压超过 16 MB 就断开它，让它重连后补读 |

### 要看懂的点

**回执有四种状态：**

| 状态 | 意思 | 界面怎么做 |
|---|---|---|
| `completed` | 做完了 | 需要时说一声 |
| `failed` | 失败了 | 显示原因 |
| `unknown` | 没有这条回执，通常是没执行 | 告诉用户没收到 |
| `accepted` | 开始了，但不知道结果 | 请用户自己检查 |

`keepReceipt` 里有一处容易忽略：命令因断线而报错时，**不能**记成 `failed`，因为不知道做到了哪一步，所以停在 `accepted`。

**重发靠幂等键保证安全。** 用户命令的 ID 会作为 ACP 的 `idempotencyKey` 交给 Ogma。同一个键已经写入过，Ogma 就返回原来的结果。

**旧连接的迟到消息要丢掉。** `Store.connect` 为每次连接创建一个 `outClosed`，收到帧时先确认它还是当前这次。

**重启也有上限。** 五分钟内崩溃五次就不再自动重启，用户下次发消息时再试。

### 动手

每次只改一处，跑测试看哪个用例失败，再还原：

| 改动 | 运行 | 会失败的测试 |
|---|---|---|
| `Client.Disconnected` 里不再记录 `Unknown` | `go test ./client` | `TestDisconnectThenReceipts`、`TestOutcomesAreTold` |
| 去掉 `keepReceipt` 里 `ctx.Err()` 的判断 | `go test ./ogma` | `TestReceiptsNeverLoseACommand` |
| `endInterruptedTurn` 不再调用 `failOpenCalls` | `go test ./ogma` | `TestServeEndsInterruptedTurns` |

**进阶练习：** 去掉 `Store.connect` 收帧处的 `outClosed` 检查，`go test ./view` 仍然全部通过，说明这一点还没有测试保护。试着写一个会失败的用例。

### 自测

11. Ogma 崩溃时正在执行一条命令，Versta 为什么把它记为失败，而不是重做一遍？

---

## 10. 第八站：接入其他智能体

**目标：** 看懂几种接入方式共用什么，各自管什么。

### 读什么

1. [external.go](../ogma/external.go) 的 `promptSession` 注释：一眼看清三种方式。
2. 同一文件的 `beginExternal`：外部智能体一轮的完整外壳。
3. [acp_client.go](../ogma/acp_client.go)：最短的完整例子，先读它。
4. [codex.go](../ogma/codex.go)：最复杂的例子，支持插话和中断。
5. [claude.go](../ogma/claude.go)、[pi.go](../ogma/pi.go)、[acp_client.go](../ogma/acp_client.go)：其他变体，按兴趣读。

### 对照

| | 内置 Ogma | Codex | 外部 ACP |
|---|---|---|---|
| 进程 | 一个常驻，服务所有会话 | 每轮一个 | 每轮一个 |
| 对方的会话 ID 存在 | `OgmaSession` | `RemoteID` | `RemoteID` |
| 运行中插话 | 支持 | 支持 | 不支持，排到下一轮 |
| 取消 | 协议里的取消 | 先请求中断，超时再结束进程 | 取消 context |
| 界面断开后 | 继续 | 收下提问后继续，见第六站 | 收下提问后继续，见第六站 |
| 账号 | Ogma 管 | 用 CLI 自己的 | 用 CLI 自己的 |

三者共用桌面队列、审批和事件记录。每种方式只需把对方的消息翻译成同一套事件，界面不用知道对面是谁。

**`accepted` 是一条分界线。** 对方收下提问之前失败，算没发出去。收下之后失败，才算这一轮出错。见 `externalTurn` 的注释。

**受保护的 CLI。** `isProtectedCLI` 和 `checkedCLI` 确保 Claude Code 和 Antigravity 不会被自动探测或执行，只有用户启用后才会运行。改这里要格外小心。

### 自测

12. 要接入一个新的命令行智能体，它说 ACP v2，需要写新代码吗？

---

## 11. 专题选读

前八站走完后，按兴趣挑着读。各专题互不依赖。

### 工作树：安全地搬动用户的代码

从 [worktree.go](../host/worktree.go) 的 `EnableWorktree` 读起，注意失败时怎样撤销。再看 `DisableWorktree` 和 `onlyInWorktree`：删除会话时，只要还有独有的内容就保留。测试从 `TestDeletedWorktreeKeepsWork` 看起。[ARCHITECTURE.md](ARCHITECTURE.md) 有这一段的详细导读。

### 审查和撤销改动

[ogma/changes.go](../ogma/changes.go) 把 Ogma 记录的每次编辑连成链，`changesApply` 负责撤销和重做，`changesRevertHunk` 只撤一块。界面侧看 [view/diff.go](../view/diff.go)、[view/myers.go](../view/myers.go) 和 [ChangesReview.tsx](../web/src/components/inspector/ChangesReview.tsx)。

### 后台命令、子任务和清单

agent 留在后台的命令由 [view/jobs.go](../view/jobs.go) 整理成「概览」里的「后台运行」，停止走 `CancelTerminal`。子任务和有先后的任务图在 [view/subtasks.go](../view/subtasks.go) 里合成同一种列表。有后台命令时内核不会因为空闲退出（[ogma/process.go](../ogma/process.go) 的 `maybeStopIdle`）。运行中的输出只推送、不存盘（`host.Stream`）。状态图形都在 [State.tsx](../web/src/components/State.tsx)。

### 终端：不走 Patch 的例外

终端输出量大，也不该混进对话记录。所以页面直接用 `TerminalRead(id, offset)` 按位置读取。链路是 [Terminal.tsx](../web/src/components/Terminal.tsx) → [view/terminal.go](../view/terminal.go) → [host/terminal/pty.go](../host/terminal/pty.go)。后台模式下换成 [terminal_hub.go](../daemon/terminal_hub.go)，关掉窗口后程序还在跑。

### 工具、MCP 和 hooks

- MCP 和技能在每轮开始前同步一次，有变化才发送：[resources.go](../ogma/resources.go) 的 `syncResources`。
- 工具执行前后，由 Ogma 来问 Versta 要不要运行 hooks：[ogma/hooks.go](../ogma/hooks.go) 的 `runToolHooks`，实际执行在 [hooks_run.go](../host/hooks_run.go)。
- 项目自带的 hooks 要用户逐条同意：[host/hooks.go](../host/hooks.go) 的 `hookTrustID`。

### 权限规则

[rules.go](../host/rules.go) 不长，适合练习精读。它决定“以后都允许”具体允许什么。重点看 `CommandPrefix` 怎样只取程序和子命令，以及 `RuleAllows` 为什么拒绝带 `;`、`|`、`$` 等符号的命令行。

### 定时任务

[automations.go](../host/automations.go) 自己解析 cron（`NextCronRun`），每 30 秒检查一次。它通过 `Runner` 接口启动会话，所以 `host/` 不需要知道 Ogma。这是用接口反转依赖的好例子。

### 全文搜索

[search.go](../host/store/search.go)：索引在后台建立，不拖慢启动。太短的查询走 `searchShort`。

### 性能

- [preview_tasks.go](../view/preview_tasks.go)：语法高亮放到后台，过期的结果作废。
- [transcript.go](../view/transcript.go) 的 `madeCall`：避免流式输出时反复计算差异。
- [apply.go](../client/apply.go) 的 `appendDeltaText`：最热的路径上绕开 JSON 解析。
- 对应的测量见 [context-budget.md](context-budget.md) 和 [motion-validation.md](motion-validation.md)。

### 样式和动效

颜色、尺寸、时长都来自 [tokens.json](../tokens/tokens.json)。[styles/index.css](../web/src/styles/index.css) 的导入顺序就是覆盖顺序，不能随便调整。通用控件从 [packages/ui/README.md](../packages/ui/README.md) 读起。

---

## 12. 动手改一个功能

### 12.1 先判断要动哪几层

| 想改什么 | 通常动哪里 |
|---|---|
| 间距、颜色、动画 | `tokens.json` 或 CSS |
| 某个组件的布局 | `web/src/components/` |
| 界面文案 | `locales/zh-Hans.json` 和 `en.json` |
| 什么时候显示、是否可点 | `view/` |
| 新的用户操作，只影响界面 | `view/` 和 `web/` |
| 需要读写本地数据或 Git | 再加 `proto/`、`client/`、`host/` |
| 影响回合或智能体 | 再加 `ogma/` |

### 12.2 增加一条完整的命令

以“给会话加备注”为例，从下往上走：

1. **协议。** 在 `proto/` 定义方法名和参数类型。
2. **存储和执行。** 在 `host/` 实现，在 [host/commands.go](../host/commands.go) 的 `Handle` 登记。需要占住会话或调用智能体的，改放到 [ogma/dispatch.go](../ogma/dispatch.go) 的 `handle`。
3. **通知界面。** 状态变了要 `Record` 一个事件，让所有连着的窗口都知道。
4. **客户端。** 在 `client/` 加方法。会改动数据的用 `mutate`，它会要回执；只读的用 `read`。会改数据的还要在 `actionName` 里起个用户看得懂的名字。
5. **视图。** 在 `View` 的结构里加字段，在投影函数里填值，在 `Versta` 上加方法并用 `act` 执行。
6. **生成绑定。** `go tool mygo generate`。
7. **页面。** 用 `useView` 读字段，用 `act(Versta.xxx())` 调用。
8. **测试。** 每层各测自己的：`client` 喂帧，`view` 查投影，`host` 用临时目录。

### 12.3 适合入门的练习

由易到难：

1. 改一条界面文案，中英文都改，重新生成。
2. 在 [view/project.go](../view/project.go) 的 `ago` 里调整时间的显示方式，先改测试再改代码。
3. 给离线模型 [fixture.mjs](../ogma/testdata/fixture.mjs) 加一个指令，例如 `long`，流式输出很长的回复，用它观察 Patch 和滚动。
4. 给命令面板 [palette.go](../view/palette.go) 加一条命令。
5. 完成第七站里的进阶练习，给 `outClosed` 补一个测试。

### 12.4 提交前检查

```bash
go vet ./...
```

```bash
go test ./...
```

```bash
go test -race ./view ./client
```

```bash
bun run typecheck
```

```bash
bun run test
```

如果改过绑定、文案或设计变量，先重新生成。CI 会检查生成的文件是否最新，见 [ci.yml](../.github/workflows/ci.yml)。

---

## 13. 调试手册

| 现象 | 先看哪里 |
|---|---|
| 点了没反应 | 组件有没有调用 `Versta.xxx`；`Store.act` 有没有返回错误（会显示在 `app.error`） |
| 状态对，界面不对 | 用 `?preview` 看能否重现；检查 `applyPatch` 和组件的 `useView` |
| 界面的数据就不对 | `view/` 里对应的投影函数 |
| 投影没错，源头不对 | `client.event` 有没有处理那种事件 |
| 一直显示“进行中” | 数据库里有没有对应的 `turn.end` |
| 提问一直排队 | `blockerForLocked`：是不是有别的会话占着同一目录 |
| 整个应用卡住 | 是否在循环里调用了 `call`，或拿着 `s.mu` 等待 |
| 刷新后内容消失 | 用了 `Stream`，但它其实该用 `Record` |
| 发消息就失败 | Ogma 有没有构建，`ogmaCommand` 找到了哪个文件 |

**定位问题的窍门：从中间切开。** 先查 `events` 表。记录正确，问题在 `client/`、`view/` 或 `web/`。记录不对，问题在 `ogma/` 或 `host/`。

后台模式的日志在数据目录的 `runtime.log`。查看后台状态（没有后台在运行时会报 `no such file or directory`）：

```bash
go run ./cmd/versta --daemon-status
```

---

## 14. 学习计划

按每天一到两小时估计。跳过不感兴趣的部分完全没问题，但第三、四站建议精读。

| 天 | 内容 | 完成的标志 |
|---|---|---|
| 1 | 第 0 到 2 节 | 三种运行方式试过前两种，能默画总图 |
| 2 | 第一站 | 能解释 `?preview=1` 到 `13` 的每一步 |
| 3 到 4 | 第二站 | 能说清 `act`、`flush`、`publish` 的关系 |
| 5 到 6 | 第三站 | 能不看代码写出两种事件的区别 |
| 7 到 9 | 第四站 | 能照着数据库讲完一轮对话 |
| 10 | 第五站 | 知道每张表给谁用 |
| 11 | 第六站 | 能画出两种模式的进程关系 |
| 12 | 第七站 | 三个“改坏”练习都做完 |
| 13 | 第八站 | 能说清三种接入方式的异同 |
| 14 起 | 专题和 12.3 的练习 | 提交第一个自己的改动 |

读完之后，可以去看相邻的两个仓库：`../ogma/docs/guide.zh-CN.md` 讲模型循环和工具执行，`../acp-go/ARCHITECTURE.zh-CN.md` 讲协议。

**读代码的三条建议：**

- 先读包注释和类型定义，再读函数。这个仓库的注释主要解释“为什么”，很值得看。
- 每一站都从测试反着读：测试怎样调用，就说明这层对外承诺了什么。
- 看不懂就改坏它，看谁会失败。

---

## 附录 A：术语表

| 词 | 意思 |
|---|---|
| 会话（session） | 一段对话，绑定一个目录 |
| 回合（turn） | 一次提问到智能体停下，以 `turn.start` 和 `turn.end` 为界 |
| 内核（kernel） | 实现 `view.Kernel` 的一方，目前就是 `ogma.Server` |
| Ogma | 智能体引擎，独立的程序。仓库里的 `ogma/` 目录是连接它的代码，不是它本身 |
| ACP | Agent Client Protocol，客户端和智能体之间的协议 |
| MyGo | 桌面应用框架，负责窗口和 Go、网页之间的绑定 |
| 视图（View） | 页面要显示的全部数据 |
| 投影（project） | 由状态算出视图 |
| Patch | 两个视图之间的差异 |
| 回执（receipt） | 一条命令后来怎样了的记录 |
| 插话（steer） | 把提问送进正在进行的回合 |
| 旁问（side、`/btw`） | 不打断回合、不进记录的提问 |
| 工作树（worktree） | Git 的独立工作目录，让会话互不干扰 |
| 引擎（engine） | 会话的接入方式，空字符串表示内置 Ogma |

---

## 附录 B：自测答案

<details>
<summary>展开</summary>

1. 回复越长，整条重发越浪费，累计传输量会随长度平方增长。`append` 只传新增的部分，也让其他消息保持不变，不用重新渲染。
2. 跳了一号。`synchronize` 先把它存进队列，再重读整个快照。快照之后的 Patch 接着应用，旧的丢弃。
3. 界面状态互相牵连，排成一队最容易推理，而且每步都很快。`ogma.Server` 要同时服务多个会话，还有数据库和子进程等慢操作，必须能并行。
4. 内核可能暂时没在读管道。如果循环直接写，整个界面都会跟着停下。
5. 增量不保存。完整的 `message` 才是持久记录，用来校正显示，也让重新打开的会话能读到。
6. 它们的序号可能比已读到的位置靠后。先应用会跳过中间的事件，之后读到的反而被当成重复而忽略。
7. 命令之间大多独立，并行才不会互相拖累。草稿则必须按输入的先后保存，而且紧接着的切换会话要能看到刚写的内容。
8. 用户停下通常是因为方向不对，后面的提问很可能也要改。所以留在原处，等用户决定发送还是删除。
9. 要保证那一列和记录永远一致。进程崩溃时列会停在“运行中”，还得另想办法修正。由记录推算就只有一个事实来源。
10. `App.Run` 之前不能有副作用，例如打开数据库或启动内核。所以这些都放在 `WhenReady` 里。
11. 命令可能已经生效了一部分，重做可能重复删除、重复提交。标为失败并说明没有完成，由用户或模型检查后决定。
12. 一般不用。在设置里添加可执行文件和参数就行，走 `default` 分支的 `t.acp`。对方只会 v1 时，会自动换用兼容方式。

</details>

---

## 附录 C：读的时候会遇到的出入

写这份导览时发现几处注释或文档和代码不一致，遇到时以代码为准：

- [README.md](../README.md) 和 `tokens.json` 的说明里，生成的 CSS 位置是 `web/src/styles/tokens.gen.css`。实际在 `packages/ui/styles/tokens.gen.css`，见 [theme/gen.go](../theme/gen.go)。
- [client_test.go](../client/client_test.go) 开头提到 `kernel_test.go`，这个文件已经不在了。真正和内核一起跑的测试在 `ogma/` 里。
- `docs/` 里的交接类文档（例如 [handoff.md](handoff.md)）是当时的记录，适合了解来龙去脉，不适合当作现状。
