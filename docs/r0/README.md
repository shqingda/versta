# R0 · 一条消息怎样穿过三个仓库

2026-12-13，Versta `b911d43`，Ogma `aa7332d`，acp-go `148dac5`。桌面实际依赖 SDK `v0.1.0`，同级 SDK 单独检查。演示修复在 Versta `7e33c2b`。下面以空闲会话发送 `hello ogma` 为例。

```text
React   Dock.send → MyGo Versta.submit
          ↓
Go      Versta.Submit → Store.act → submit → sendPrompt → Client.Prompt
          ↓ prompt 命令，带命令 ID，经进程内 io.Pipe 发送 JSONL
Versta  Server.Serve → keepReceipt → handle → prompt → dispatchPrompt
          ↓ 先记录 turn.start 和用户消息，命令 ID 用作 ACP 幂等键
acp-go  ClientConn.Prompt → jsonrpc.Conn.Call → session/prompt
          ↓ 子进程标准输入输出
Ogma    createAcpV2Agent → 会话已绑定 Runtime.agent → Agent.enqueuePrompt
          ├─ 插入用户消息后返回 messageId
          └─ provider.stream → 会话更新 → session/update
          ↓
Versta  Server.SessionUpdate → acp-go state.Session.Apply → 转换事件
          ├─ Host.Stream → thinking.delta、text.delta 等临时增量
          └─ Host.Record → SQLite 追加助手消息、turn.end，再发布
          ↓
Go      Client.Receive → Store.flush → project → 差异 Patch
          ↓ MyGo 的 view 事件
React   web/src/store.ts → applyPatch → 订阅组件重绘
```

**三个时间点要分清。** 桌面命令回执只反映命令处理结果，繁忙时甚至可能只完成入队。普通直发的 ACP 回执说明用户消息已插入。模型回答结束要看运行后回到 idle 和桌面 `turn.end`。如果收到回执前断线，客户端先标为结果未知，重连后按命令 ID 查 `receipt.get`，不能直接重发。

**从哪里读。** 发送看 [Dock](../../web/src/components/dock/Dock.tsx)、[输入分发](../../view/slash.go)、[一轮的开始](../../ogma/turn.go)、[桌面队列](../../ogma/queue.go)。SDK 看 `acp/client_gen.go` 和 `jsonrpc/conn.go`。Ogma 看 `packages/cli/src/acp-v2.ts`、`packages/runtime/src/index.ts`、`packages/core/src/index.ts`。返回看 [SessionUpdate](../../ogma/updates.go)、[事件落盘](../../host/events.go)、[视图刷新](../../view/store.go)。

## 后续怎么核对

- [最小回路](../../ogma/e2e_test.go)验证回复、写入审批、取消和重启续聊。`slow` 先显示 working，取消后回到 idle。另用临时无头测试经 `startOgma → Submit` 收到 `echo: hello ogma`，重启后恢复同一回复。离线插件未提供真实账号，实测当前模型显示字段为空。
- [计划审批与恢复](../../ogma/turns_e2e_test.go)用计划模式发送 `plan demo`。断线看 `TestDisconnectThenReceipts` 和 `TestReconnectAfterEOF`。比较关键状态前调用 `Snapshot()` 触发刷新，核对消息顺序和内容，忽略 30 ms 分批造成的 Patch 数量差异。
- [22 个工具的原始顺序、描述和参数](ogma-tools.json)取自临时副本中 fixture/m 首次处理 `hello ogma` 时的 `stream({ tools })`。复查时使用空目录、默认权限和相同输入，按数组顺序对比，勿将工具注册表当成实际请求。
- 无头 Chrome，1240 × 800，默认缩放，Vite 预览 `/?preview=0` 使用已有录制数据。[浅色](light.png) · [深色](dark.png)。未打开真实 WebView。

## 检查记录

- Versta 的 main CI `49077105730` 成功。前端 8 项通过，`build:web` 含类型检查。Go vet、构建和带离线 Ogma 的 `go test -race ./...` 通过。演示改动后复跑 Go vet、普通全量测试、默认及 CGO 关闭构建，通过。
- Ogma 在临时 HOME、TERM=dumb、NO_COLOR=1 下运行 `pnpm check`，类型检查和构建通过，Vitest **1207/1210**。换为 xterm-256color 并去掉 NO_COLOR 后两个 Markdown 用例通过。图片路径用例单独恢复系统 HOME 后通过，只比较路径字符串。另跑脚本测试 26/26。未重跑整套。
- acp-go 在 Go 1.27.5 darwin/arm64 下 vet 和全量竞态检查通过，`go generate ./...` 后工作区无差异。下表记录 `go doc -all ./包名` 的 SHA-256，包含注释。若值有变，与 `148dac5` 的输出逐项比较导出签名，单独审阅 GoDoc 改动。

| SDK 基线 | SHA-256 |
|---|---|
| acp | `c31dca8548cc75e77895e096ec2d6b6031caea794275dfeadce167c447c381a8` |
| jsonrpc | `7337d56e29502132e4eea78f393ae01e1ff06164557d09742dad47e384642224` |
| state | `8344b2f83213d0bc6aa757589a33b306f4faf0b60f4018fb40bfa3aa8311a60d` |
| `shasum -a 256 acp/*_gen.go \| shasum -a 256` | `8e6a994a00a442f029d9b402fa4c1f98b633875a1f8a7f7c6e001793a2bca26d` |
