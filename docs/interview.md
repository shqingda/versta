# 面试手册

八个主题，每节都是一个真实遇到的问题。先背会“三条主线”，再按岗位挑两三节深讲。

路径以 `ogma:` 开头的在 `../ogma`，以 `acp-go:` 开头的在 `../acp-go`，其余在本仓。

## 先讲清三条主线

能不看稿沿源码讲完这三条，就够应付大部分追问。

**一次发送**

1. [Dock.tsx](../web/src/components/dock/Dock.tsx) 调用 `Versta.submit`。React 不判断能不能发。
2. Go 的 `Store.act` 把操作排进循环，`Client.Prompt` 生成带 ID 的命令，写进管道。
3. [Server.prompt](../ogma/turn.go) 看目录有没有被占用。占用就存进数据库排队，空闲就 `dispatchPrompt`。
4. `dispatchPrompt` 先记 `turn.start` 和用户消息，再发 `session/prompt`，命令 ID 用作幂等键。
5. Ogma 的 `createPromptHandler` 把消息写入会话后才回答，模型这时才开始工作。
6. 更新经 [SessionUpdate](../ogma/updates.go) 变成事件，回到 `Client.Receive`，`flush` 算出差异，React 应用 Patch。

**一次取消**

1. [Server.cancel](../ogma/turn.go) 分两路：外部智能体取消 context，内置 Ogma 发 `session/cancel`。
2. Ogma 的 `Agent.cancel` 只发信号并清空队列。真正的结束由 `run` 收尾：先写 `run.end`，再释放租约。
3. 会话回到 idle，`endTurnLocked` 写下 `turn.end`，`drainNextQueued` 把排队的提问标成暂停。
4. 界面看到 `turn.end` 才停止显示“进行中”。按下停止和真正停下是两个时间点。

**一次重连**

1. `Client.Disconnected` 把没等到回应的修改记为未知，读取类请求直接丢弃。
2. `Store.reconnect` 换新管道，等旧的 `Serve` 退出。旧连接迟到的帧靠 `outClosed` 认出来丢掉。
3. 握手后 `checkUnknown` 按命令 ID 查回执，`bind` 重新打开原会话，`catchUp` 按 `seq` 补事件。
4. 任何一步都不自动重发写操作。

图见[一条消息怎样穿过三个仓库](r0/README.md)。

## 1. Agent：模型循环里谁说了算

**真实问题。** 一个会话可能同时遇到新消息、插话、取消和另一个进程打开它。要保证同一时刻只有一轮在跑，取消后也不会再写出内容。

**源码入口。** `ogma:packages/core/src/index.ts` 的 `Agent`：`enqueuePrompt`、`drain`、`run`、`invoke`、`cancel`。工具登记在 `tool-registry.ts`。

**取舍。** 执行状态只归 `Agent`，别处只读 `snapshot()`，所以这个文件仍有约 1500 行。拆开的是没有自己状态的部分，例如工具登记和流式合并。把状态分散出去，文件会变短，但取消和排队的先后会更难看懂。

**失败场景。** 刚从队列取出一条消息，用户就按了取消。`drain` 取消息前记下 `cancelEpoch`，取出后再比一次，变了就不执行。

**追问**
- *插话和新消息有什么不同？* 插话进入当前这一轮，在下一次请求模型前生效。一批工具里剩下的调用会得到“跳过”的结果，保证每个调用都有对应结果。
- *工具执行到一半怎么取消？* 信号一路传到工具。写文件在提交前再检查一次，已经完成的写入不回滚，由改动记录提供撤销。

## 2. Go 并发：锁里不等人

**真实问题。** 多个会话共用一个 Ogma 进程。如果拿着锁去等用户审批，其他会话就全部卡住。

**源码入口。** [server.go](../ogma/server.go) 的 `Server.mu` 注释、[updates.go](../ogma/updates.go) 的 `toolCallLocked` 和 `endTurnLocked`、[store.go](../view/store.go) 的 `loop`。

**取舍。** 两层用了两种办法。`ogma/` 并发处理命令，用一把锁保护会话状态。`view/` 用单个循环执行所有改动，字段不加锁。界面状态互相牵连，排成一队更容易推理。会话之间基本独立，需要并行。

**失败场景。** `endTurnLocked` 会自己释放锁，因为写数据库可能很慢。代价是函数名必须说明这一点：以 `Locked` 结尾表示调用时持锁。同时需要 `mu` 和 `agentMu` 时，固定先拿 `mu`。

**追问**
- *一次审批怎样等待？* 建一个容量为 1 的通道，登记后放锁，再等用户、取消或进程退出。容量为 1 使回答的一方不会被卡住。
- *十个请求同时要启动 Ogma 呢？* `ensureAgent` 用 `agentReady` 通道让后来者等同一次启动。
- *怎么证明没有数据竞争？* 带真实 Ogma 的 `go test -race ./...` 会覆盖审批、取消和排队。它只能发现跑到的竞争，不能证明没有。

## 3. 协议：回应不等于完成

**真实问题。** 发送得到了成功回应，模型却还没开始说话。把回应当成结束，界面就会提前停止。

**源码入口。** [R0 的三个时间点](r0/README.md)、`acp-go:jsonrpc/conn.go` 的 `Call` 和 `readLoop`、`acp-go:acp/patch.go`、`ogma:packages/cli/src/acp-v2-prompt.ts`。

**取舍。** 通知按顺序处理，请求各自并发。读循环不执行业务，直接分发回应，所以通知处理函数里也能再发请求。代价是队列不设上限，处理长期跟不上时会积压内存。

**失败场景。** 更新工具调用时，标题字段缺失、为 `null`、为空字符串是三种意思：不变、清空、设成空。只用普通指针会分不清前两种，所以 SDK 有 `Patch`。

**追问**
- *为什么先登记 pending 再写出去？* 对方可能立刻回应，后登记就找不到等待的人。
- *`$/cancel_request` 和 `session/cancel` 有什么不同？* 前者取消一次请求，后者取消会话当前这一轮。
- *为什么自己写 SDK？* 需要 Go 版 ACP v2，又希望没有第三方运行时依赖。类型由锁定的 Schema 生成，减少手写错误。

## 4. 回执与恢复：不知道结果时怎么办

**真实问题。** 发出“执行命令”后断线。重发可能执行两次，不重发可能一次都没执行。

**源码入口。** [connection.go](../client/connection.go) 的 `Disconnected` 和 `checkUnknown`、[dispatch.go](../ogma/dispatch.go) 的 `keepReceipt`、`ogma:packages/cli/src/rpc-outcome.ts`。

**取舍。** 承认有“未知”这个状态。动手前记 `accepted`，完成后记结果，重连后去查，不自动重发。比假装成功或失败麻烦，但不会悄悄重复写入。

**失败场景。** 写下 `accepted` 之后进程被杀。回执一直停在 `accepted`，只能说明开始过，是否生效要看实际文件。

**告诉用户什么。** 重连后在对话里逐条说明：完成了、失败了、没有执行、不确定。没发出去的消息会带上原文。草稿自动保存和旁问不记，前者界面里还有，后者直接显示连接断开。

**现有缺口，主动说出来。** 待查的列表只在内存里。Versta 自己退出后，重开不会再去查上次的回执。

**追问**
- *能做到恰好一次吗？* 对外部副作用做不到。幂等键保证同一条消息只进入会话一次，文件和命令要靠回执加人工检查。
- *幂等键重启后还有效吗？* 有效。`indexKeys` 从历史事件里重建已经用过的键。

## 5. SQLite：事件是唯一的依据

**真实问题。** 进程可能随时退出，也可能有两个进程打开同一个会话。旧进程恢复后不能再往里写。

**源码入口。** [store.go](../host/store/store.go) 的 `Open` 和 `Append`、`ogma:packages/storage/src/worker.mjs` 的 `append` 和 `acquireLease`、`worker-messages.ts`。

**取舍。** 两边都用 WAL 和只追加的事件表，会话内容由事件重建。Versta 只开一个连接，写入自然排队，同步级别用 `NORMAL`，断电可能丢最后几次提交。Ogma 把数据库放进 Worker，不阻塞主线程，同步级别用 `FULL`，因为它保存的是执行记录。

**失败场景。** 电脑睡眠后旧进程醒来，租约已经过期并被别人接管。租约带递增的 `epoch`，校验和写入在同一个事务里，旧进程的写入会被拒绝。

**追问**
- *租约多久？* 30 秒，每 10 秒续一次。能证明原进程已经退出时，不用等过期。
- *流式文字也逐条落盘吗？* Ogma 把片段合并后写入。Versta 只推给界面，一段回复结束再写成一条消息，所以崩溃会丢掉桌面记录里没写完的那段。

## 6. React：只应用补丁

**真实问题。** 模型持续输出时，如果每个片段都重画整个会话，长会话会卡顿。

**源码入口。** [patch.go](../view/patch.go) 的 `collOps`、[store.ts](../web/src/store.ts) 的 `applyPatch`、[hooks.ts](../web/src/hooks.ts) 的 `useView`、[window.ts](../web/src/components/transcript/window.ts)。

**取舍。** Go 保存完整视图，最多每 30 ms 发一次差异。文字变长时只发新增部分。没变的对象保持原引用，订阅它的组件不会重画。React 只保留焦点、滚动、展开这类显示状态。

**失败场景。** 漏了一个 Patch。每个 Patch 都有递增的版本号，对不上就重新读取整个视图，不猜缺了什么。

**追问**
- *为什么不用 Redux 或 Zustand？* 状态在 Go，前端只需要一个可订阅的副本，`useSyncExternalStore` 已经够用。
- *弹窗为什么自己写？* 试过 Base UI。要保留现有动画、缩放和网页让位，适配代码并没有变少，见[复评](plans/CLAUDE-R3.1-BASE-UI-REVIEW.md)。组件在 `packages/ui`，不依赖业务。
- *关闭动画进行中又打开呢？* `usePresence` 等真实节点的动画结束，旧动画的回调不能卸载新的弹窗。

## 7. 桌面桥接：一个窗口里的三种界面

**真实问题。** 窗口里有网页界面、系统玻璃效果和真正的浏览器视图。原生浏览器始终画在网页上面，会盖住弹窗。

**源码入口。** [main.go](../cmd/versta/main.go)、[webpane_darwin.go](../cmd/versta/webpane_darwin.go)、[webpane.go](../view/webpane.go)、生成的 [mygo.ts](../web/src/mygo.ts)。

**取舍。** 使用系统 WebView，不自带浏览器内核，安装包更小，但要适应系统 WebKit 的差异。页面调用 Go 走生成的绑定，Go 通知页面只用一个 `view` 事件。`view` 包不依赖窗口，所以能无界面测试。

**失败场景。** 打开菜单时正好盖在网页上。界面检查弹层是否与网页相交，相交就让原生视图先退开。快捷键则关心有没有遮罩。两种判断含义不同，没有合并成一个布尔值。

**追问**
- *为什么不用 Electron？* Go 后端和系统 WebView 已经满足需要。代价是只认真支持 macOS，真实窗口的效果要人工验收。
- *怎样不打开窗口测试？* Go 测视图和补丁，前端用录制数据在无头浏览器里检查。真实 WebView 和输入法仍要人来试。

## 8. 性能与发布：先量，再改

**真实问题。** 想提速时，很容易改掉并不慢的地方，或者用一次偶然的结果说明问题。

**源码入口。** [stream_bench_test.go](../client/stream_bench_test.go)、`ogma:scripts/bench-stream.mjs`、`ogma:packages/core/src/delta-buffer.ts`、[bundle-ogma.sh](../scripts/bundle-ogma.sh)、[release.sh](../scripts/release.sh)。

**取舍。** 合并分三层：Ogma 最多每 12 ms 写一次片段，Go 最多每 30 ms 刷新一次视图，React 只重画变化的部分。界面会晚几十毫秒，换来长输出时稳定。进程内 JSONL 没有换掉，因为没有数据证明它是瓶颈。

**失败场景。** 模型突然停顿，缓冲里还剩几个字。定时器会把它们补写出来。写 `run.end` 之前先等缓冲写完，结尾不会丢字。

**追问**
- *怎么确认重构没有变慢？* 用同一台机器、同一场景，跑带上限的现有检查。P95 比平均值更能说明卡顿。
- *安装包里有什么？* 应用、编译成单文件的 Ogma、两个本地辅助程序和 ripgrep。
- *签名了吗？* 目前是临时签名，没有公证，首次打开要在系统设置里允许。更新文件另有签名。

## 讲的时候注意

- 先说用户会遇到什么，再说代码怎么做。
- 主动说出缺口和没验证的部分，比说“都处理了”可信。
- 说清哪些是自己写的，哪些来自别处。Ogma 的编辑器和排版移植自 `pi-tui`，保留了许可证。
- 不背性能数字。需要时当场跑一次，并说明机器和场景。
