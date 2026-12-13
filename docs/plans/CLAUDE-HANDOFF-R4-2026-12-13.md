# Claude 交接 · R4 完成

Claude Opus 5.5 · 2026-12-13 · 停在 R5 之前

## 进度

R3.1 已结束，`@versta/ui` 保持自研，见 [复评](CLAUDE-R3.1-BASE-UI-REVIEW.md)。R4 已完成，全部只在本地，没有推送。Ogma 和 acp-go 没有改动。

| 提交 | 内容 |
|---|---|
| `2b3bb27` | 前端：Settings、Dock、Inspector、Transcript 各拆成一个目录 |
| `467e661` | View / Client：绑定按功能分文件，状态按生命周期分组 |
| `8cc624b` | Server：进程、分发、审批、队列、插话、事件翻译各一个文件 |
| `8dcc3e4` | Proto：类型按领域分文件，方法表和事件表留在 `proto.go` |

## 从哪里读

- **状态什么时候清空**：[client.go](../../client/client.go) 的 `Client`。换会话清空 `sessionState` 和 `planState`，断线只处理 `connection`。
- **一轮对话**：[turn.go](../../ogma/turn.go) 开始，[updates.go](../../ogma/updates.go) 的 `endTurnLocked` 收尾。
- **三种接入方式**：[external.go](../../ogma/external.go) 的 `promptSession` 是唯一入口，差异写在它的注释里。

**队列为什么有两层。** 桌面队列管还没送出的提问，保证同一目录一次只跑一轮，并存进数据库，退出也不丢。内核队列管已经送达的消息。前者要跨会话、跨接入方式协调，内核看不到这些。

**一次取消怎么走到底。** 内置 Ogma：`cancel` 发 CancelSession，Ogma 回到 idle，`endTurnLocked` 写下 `turn.end`，其余提问暂停，释放会话。等待中的审批由 `awaitAnswer` 取走并记为取消。外部接入：`cancel` 取消 context，子进程结束，由 `beginExternal` 收尾。

## 决策

- `/` 命令和命令面板没有合并。同名命令的启用条件不同，例如 `fork` 在 `/` 里要求空闲。只让权限模式共用一份顺序。
- `host/preview` 按计划没有整理。
- 名字以 `Locked` 结尾的函数要求调用时持有 `s.mu`。其中 `startQueuedLocked`、`toolCallLocked`、`endTurnLocked` 会自己释放它。

## 检查

- 类型检查、前端 10 项测试、构建、Go vet、关闭 CGO 的构建均通过。带离线 Ogma 的 `go test -race ./...` 全部通过，与 R0 一致。
- 生成的前端接口 `web/src/mygo.ts` 没有变化，协议导出内容拆分前后一致。
- 无头 Chrome 新旧对照，界面 DOM、浅深色截图，以及输入、补全、草稿、Esc、长会话滚动和跳转的逐步记录都相同。

## 原有问题，没有混进这次重构

- 两个菜单可以同时打开；项目筛选再点一次关不掉；焦点在菜单容器上按 ↑ 会跳错一项。
- 预览数据缺少语言、回车键和接入方式的选项，`?window=settings` 的“通用”和“接入方式”两页会报错。真实应用由 Go 提供数据，不受影响。对照时在临时副本里补了数据。

## 没有验证

- 真实 WebView、真实输入法、VoiceOver。弹窗和 R4 都需要用户运行 `scripts/demo.sh` 验收。
- 真实账号，以及真实的 Codex 和外部 ACP。

## 待办

1. 用户验收。
2. 推送前要先问用户。
3. R5 需要用户同意再开始。

不要动 `design/` 下的 5 个 HTML，也不要动其他 Agent 的计划文档，它们都还没提交。
